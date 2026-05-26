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
	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/plugin"
	"github.com/Tencent/bk-env-governance/internal/plugin/cloudresource"
	plugincmdb "github.com/Tencent/bk-env-governance/internal/plugin/cmdb"
	pluginresource "github.com/Tencent/bk-env-governance/internal/plugin/resource"
	"github.com/Tencent/bk-env-governance/pkg/component/cmdb"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/registry"
	"github.com/Tencent/bk-env-governance/pkg/server"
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

	resourceHandler := pluginresource.NewHandler(
		cloudresource.NewHandler(hcmClient, logger.Underlying()),
		plugincmdb.NewHandler(cmdbClient, bkcmdbClient, logger.Underlying()),
	)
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
