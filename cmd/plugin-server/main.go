// Package main provides the plugin server entrypoint.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go-micro.dev/v5"
	microserver "go-micro.dev/v5/server"
	microgrpc "go-micro.dev/v5/server/grpc"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	hookexecutor "github.com/Tencent/bk-env-governance/internal/hook/executor"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	tcaplusplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/tcaplus"
	"github.com/Tencent/bk-env-governance/internal/plugin"
	pluginbksops "github.com/Tencent/bk-env-governance/internal/plugin/bksops"
	"github.com/Tencent/bk-env-governance/internal/plugin/cloudresource"
	plugincmdb "github.com/Tencent/bk-env-governance/internal/plugin/cmdb"
	pluginresource "github.com/Tencent/bk-env-governance/internal/plugin/resource"
	"github.com/Tencent/bk-env-governance/internal/plugin/tcaplusschema"
	"github.com/Tencent/bk-env-governance/internal/plugin/tcapluszone"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bksops"
	"github.com/Tencent/bk-env-governance/pkg/extapi/cmdb"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/registry"
	"github.com/Tencent/bk-env-governance/pkg/resolver"
	"github.com/Tencent/bk-env-governance/pkg/server"
	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
	pluginstore "github.com/Tencent/bk-env-governance/pkg/store/plugin"
)

var (
	configPath = flag.String("config", "configs/plugin-server.yaml", "path to config file")
)

func main() {
	flag.Parse()

	// Load configuration
	cfg, err := config.LoadPluginServerConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	logger, err := log.New(&cfg.Log)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to initialize logger: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		if err := logger.Sync(); err != nil {
			fmt.Fprintf(os.Stderr, "failed to sync logger: %v\n", err)
		}
	}()

	logger.Info("starting plugin-server",
		log.String("service", cfg.Service.Name),
		log.String("version", cfg.Service.Version),
	)

	// Initialize service registry
	reg, err := registry.NewRegistry(&cfg.Registry, logger)
	if err != nil {
		logger.Fatal("failed to initialize registry", log.Error(err))
	}
	resolver.RegisterBuilder(reg, logger)

	// Create gRPC server with registry and address options
	grpcServer := microgrpc.NewServer(
		microserver.Name(cfg.Service.Name),
		microserver.Version(cfg.Service.Version),
		microserver.Address(cfg.GetGRPCAddress()),
		microserver.Registry(reg),
	)

	// Create service
	service := micro.NewService()

	// Initialize service with options (must be in Init to avoid being overwritten)
	service.Init(
		micro.Name(cfg.Service.Name),
		micro.Version(cfg.Service.Version),
		micro.Registry(reg),
		micro.Server(grpcServer),
	)

	// Initialize database connection
	dbClient, err := mysql.New(&cfg.Database, nil)
	if err != nil {
		logger.Fatal("failed to connect to database", log.Error(err))
	}
	defer func() {
		if err := dbClient.Close(); err != nil {
			logger.Error("failed to close database connection", log.Error(err))
		}
	}()

	// Verify database connection
	if err := dbClient.Ping(); err != nil {
		logger.Fatal("failed to ping database", log.Error(err))
	}
	logger.Info("database connection established")

	// Initialize stores
	pluginStore := pluginstore.NewMySQLPluginStore(dbClient.DB())
	instanceStore := pluginstore.NewMySQLPluginInstanceStore(dbClient.DB())
	callLogStore := pluginstore.NewMySQLPluginCallLogStore(dbClient.DB())
	hookLogStore := hookexecution.NewMySQLStore(dbClient.DB())

	// Create handler with store dependencies
	handler := plugin.NewHandlerWithStores(
		pluginStore,
		instanceStore,
		callLogStore,
		logger.Underlying(),
	)

	// Initialize Prometheus metrics and set to handler
	metrics := plugin.NewMetrics()
	handler.SetMetrics(metrics)
	logger.Info("prometheus metrics initialized")

	hookTemplateRegistry := hooktemplate.NewRegistry()
	if err := hooktemplate.RegisterBuiltins(hookTemplateRegistry); err != nil {
		logger.Fatal("failed to register builtin hook templates", log.Error(err))
	}
	hookImplRegistry := hookexecutor.NewRegistry()
	hookImplRegistry.Register(hookexecutor.NewBuiltinHTTP())

	// bksops(标准运维) Hook 实现按配置装配；未配置时跳过，bksops-hook 将因实现缺失而在执行期报错。
	var bksopsClient bksops.Client
	if cfg.BKSops.APIURL != "" {
		bksopsClient = bksops.NewClientFromConfig(cfg.BKSops, logger.Underlying())
		hookImplRegistry.Register(hookexecutor.NewBuiltinBKSops(bksopsClient))
		logger.Info("bksops lifecycle hook implementation registered")
	} else {
		logger.Warn("bksops not configured: bksops-hook execution and template lookup will be unavailable")
	}

	handler.SetHookRuntime(hookexecutor.New(hookTemplateRegistry, hookImplRegistry), hookLogStore)
	logger.Info("lifecycle hook runtime initialized")

	// Register handler
	if err := pb.RegisterPluginManagerServiceHandler(service.Server(), handler); err != nil {
		logger.Fatal("failed to register PluginManagerService handler", log.Error(err))
	}

	// PluginResourceService：HCM / CMDB 可选；公共静态编码表不依赖外部服务
	var hcmClient hcm.Client
	if cfg.HCM.APIURL != "" {
		hcmClient = hcm.NewClientFromConfig(cfg.HCM, logger.Underlying())
		logger.Info("HCM client initialized for PluginResourceService")
	} else {
		logger.Warn("HCM not configured: ListRegions/ListSubnets will return Unavailable")
	}

	var cmdbClient cmdb.Client
	if cfg.CMDB.APIURL != "" {
		cmdbClient = cmdb.NewClientFromPluginConfig(cfg.CMDB, logger.Underlying())
		logger.Info("CMDB client initialized for PluginResourceService")
	} else {
		logger.Warn("CMDB not configured: CMDB query RPCs will return Unavailable")
	}

	var bkcmdbClient cmdb.BKCMDBBusinessClient
	if cfg.BKCMDB.APIURL != "" {
		bkcmdbClient = cmdb.NewBKCMDBClientFromPluginConfig(cfg.BKCMDB, logger.Underlying())
		logger.Info("BK CMDB client initialized for PluginResourceService")
	} else {
		logger.Warn("BK CMDB not configured: business search RPC will return Unavailable")
	}

	credCli, closeCred := newCredentialClient(logger)
	defer closeCred()

	var tcaplusSchemaHandler *tcaplusschema.Handler
	if cfg.BkRepo.Token == "" {
		logger.Warn("BKRepo token not configured: Tcaplus schema query RPCs will return Unavailable")
	} else {
		tcaplusResolver, err := bkrepo.NewResolver(bkrepo.Config{
			APIURL:             cfg.BkRepo.APIURL,
			Username:           cfg.BkRepo.Username,
			Token:              cfg.BkRepo.Token,
			InsecureSkipVerify: cfg.BkRepo.InsecureSkipVerify,
			Project:            cfg.Tcaplus.SchemaSource.Project,
			Repo:               cfg.Tcaplus.SchemaSource.Repo,
			TopPrefix:          cfg.Tcaplus.SchemaSource.TopPrefix,
			SegmentPattern:     cfg.Tcaplus.SchemaSource.SegmentPattern,
			AllowedExtensions:  cfg.Tcaplus.SchemaSource.AllowedExtensions,
			MaxPackageSize:     cfg.Tcaplus.SchemaSource.MaxPackageSize,
			MaxFileCount:       cfg.Tcaplus.SchemaSource.MaxFileCount,
			MaxSingleFileSize:  cfg.Tcaplus.SchemaSource.MaxSingleFileSize,
			DownloadTimeout:    cfg.Tcaplus.SchemaSource.DownloadTimeout,
		}, logger.Underlying())
		if err != nil {
			logger.Fatal("failed to initialize BKRepo resolver for Tcaplus schema", log.Error(err))
		}
		tcaplusSchemaHandler = tcaplusschema.NewHandler(tcaplusResolver, logger.Underlying()).
			WithCredentialResolver(credCli)
		logger.Info("Tcaplus schema backend initialized for PluginResourceService")
	}

	resourceHandler := pluginresource.NewHandler(
		cloudresource.NewHandler(hcmClient, logger.Underlying()),
		plugincmdb.NewHandler(cmdbClient, bkcmdbClient, logger.Underlying()),
		tcaplusSchemaHandler,
	)

	// bksops 模板/常量动态查询：复用 Hook 实现所用的 bksops 客户端。
	if bksopsClient != nil {
		resourceHandler.WithBKSopsHandler(pluginbksops.NewHandler(bksopsClient, logger.Underlying()))
		logger.Info("bksops resource handler registered for PluginResourceService")
	} else {
		logger.Warn("bksops not configured: bksops template/constant lookup will return Unavailable")
	}

	// 初始化 Tcaplus OMS 客户端，用于 set_id 下拉查询；签名密钥按请求携带的空间级凭证解析
	if cfg.Tcaplus.OMS.APIURL != "" {
		omsClient, omsErr := tcaplusplugin.NewHTTPOMSClient(tcaplusplugin.OMSConfig{
			APIURL:  cfg.Tcaplus.OMS.APIURL,
			Timeout: cfg.Tcaplus.OMS.Timeout,
		}, logger.Underlying())
		if omsErr != nil {
			logger.Warn("failed to initialize Tcaplus OMS client: ListTcaplusSets will return Unavailable",
				log.Error(omsErr))
		} else {
			resourceHandler.WithTcaplusZoneHandler(
				tcapluszone.NewHandler(tcapluszone.NewOMSAdapter(omsClient), logger.Underlying()).
					WithCredentialResolver(credCli),
			)
			logger.Info("Tcaplus OMS client initialized for ListTcaplusSets")
		}
	} else {
		logger.Warn("Tcaplus OMS not configured: ListTcaplusSets will return Unavailable")
	}

	if err := pb.RegisterPluginResourceServiceHandler(service.Server(), resourceHandler); err != nil {
		logger.Fatal("failed to register PluginResourceService handler", log.Error(err))
	}
	logger.Info("PluginResourceService registered")

	logger.Info("plugin-server gRPC handlers registered",
		log.String("grpc_address", cfg.GetGRPCAddress()),
	)

	// Start HTTP Gateway server
	ctx := context.Background()
	httpAddr := cfg.GetHTTPAddress()
	grpcAddr := cfg.GetGRPCAddress()

	// Register gRPC-Gateway handlers
	registerFuncs := []server.GatewayRegisterFunc{
		pb.RegisterPluginManagerServiceGwFromEndpoint,
		pb.RegisterPluginResourceServiceGwFromEndpoint,
	}

	httpShutdown, err := server.StartHTTPGateway(ctx, httpAddr, grpcAddr, registerFuncs, logger)
	if err != nil {
		logger.Fatal("failed to start HTTP gateway", log.Error(err))
	}

	logger.Info("plugin-server initialized",
		log.String("grpc_address", grpcAddr),
		log.String("http_address", httpAddr),
	)

	// Initialize and start health checker
	healthChecker := plugin.NewHealthChecker(nil, pluginStore, instanceStore, logger.Underlying())
	healthCheckCtx, healthCheckCancel := context.WithCancel(context.Background())
	go func() {
		if err := healthChecker.RunPeriodicCheck(healthCheckCtx); err != nil && err != context.Canceled {
			logger.Error("health checker stopped with error", log.Error(err))
		}
	}()
	logger.Info("health checker started")

	// Start metrics updater goroutine
	metricsCtx, metricsCancel := context.WithCancel(context.Background())
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()

		// 启动时立即更新一次
		if err := handler.UpdatePluginMetrics(metricsCtx); err != nil {
			logger.Error("failed to update plugin metrics", log.Error(err))
		}

		for {
			select {
			case <-metricsCtx.Done():
				return
			case <-ticker.C:
				if err := handler.UpdatePluginMetrics(metricsCtx); err != nil {
					logger.Error("failed to update plugin metrics", log.Error(err))
				}
			}
		}
	}()
	logger.Info("metrics updater started")

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		logger.Info("received shutdown signal", log.String("signal", sig.String()))

		// Stop metrics updater
		metricsCancel()
		logger.Info("metrics updater stopped")

		// Stop health checker
		healthCheckCancel()
		healthChecker.Stop()
		logger.Info("health checker stopped")

		// Shutdown HTTP server first
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer shutdownCancel()

		if err := httpShutdown(shutdownCtx); err != nil {
			logger.Error("failed to shutdown HTTP server", log.Error(err))
		}

		// Stop gRPC server
		if err := service.Server().Stop(); err != nil {
			logger.Error("failed to stop gRPC server", log.Error(err))
		}
	}()

	// Run gRPC service
	if err := service.Run(); err != nil {
		logger.Fatal("failed to run service", log.Error(err))
	}
}
