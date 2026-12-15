// Package main provides the task server entrypoint.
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

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/internal/member"
	"github.com/Tencent/bk-env-governance/internal/task"
	"github.com/Tencent/bk-env-governance/internal/task/callback/componentinstance"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/lock"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/registry"
	"github.com/Tencent/bk-env-governance/pkg/resolver"
	"github.com/Tencent/bk-env-governance/pkg/server"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	configsetstore "github.com/Tencent/bk-env-governance/pkg/store/configset"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	taskenginestore "github.com/Tencent/bk-env-governance/pkg/store/taskengine"
)

var (
	configPath = flag.String("config", "configs/task-server.yaml", "path to config file")
)

func main() {
	flag.Parse()

	// Load configuration
	cfg, err := config.LoadTaskServerConfig(*configPath)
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

	logger.Info("starting task-server",
		log.String("service", cfg.Service.Name),
		log.String("version", cfg.Service.Version),
	)

	// Initialize MySQL (shared connection for FastFlow and component store)
	ctx := context.Background()

	mysqlClient, err := mysql.New(&cfg.Database, nil)
	if err != nil {
		logger.Fatal("failed to initialize MySQL", log.Error(err))
	}
	defer func() {
		if err := mysqlClient.Close(); err != nil {
			logger.Error("failed to close MySQL connection", log.Error(err))
		}
	}()

	// Create component instance store for resolving task steps
	componentInstanceStore := componentstore.NewMySQLComponentInstanceStore(mysqlClient.DB())
	componentTemplateStore := componentstore.NewMySQLComponentTemplateStore(mysqlClient.DB())
	// Environment store for workflow-end callback (update env status when task completes)
	envStore := environmentstore.NewMySQLEnvironmentStore(mysqlClient.DB())
	envNumberingStore := environmentstore.NewMySQLEnvironmentNumberingStore(mysqlClient.DB())
	// Space store for teardown callback to adjust environment_count
	spaceStore := spacestore.NewMySQLStore(mysqlClient.DB())
	componentinstance.OptionalSpaceCounter = spaceStore
	componentinstance.OptionalSpaceComponentCounter = spaceStore
	componentinstance.OptionalNumberingReleaser = envNumberingStore

	// Initialize service registry
	reg, err := registry.NewRegistry(&cfg.Registry, logger)
	if err != nil {
		logger.Fatal("failed to initialize registry", log.Error(err))
	}

	// 物理宿主级锁：同一台 CLB 等外部资源上的子资源操作跨 task-server 实例串行执行
	etcdClient, err := registry.NewEtcdClient(&cfg.Registry.Etcd)
	if err != nil {
		logger.Fatal("failed to initialize etcd client for host lock", log.Error(err))
	}
	defer func() {
		if err := etcdClient.Close(); err != nil {
			logger.Error("failed to close etcd client", log.Error(err))
		}
	}()
	hostLocker := lock.NewEtcd(etcdClient, "/bkenv/locks/")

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

	// Register gRPC resolver for service discovery via etcd
	resolver.RegisterBuilder(reg, logger)

	// Initialize plugin client：由配置决定使用 etcd 发现或 mock（e2e 可配 plugin_client.mode: mock）
	var pluginClient plugin.Client
	if cfg.PluginClient.Mode == "mock" {
		pluginClient = plugin.NewMockClient()
		logger.Info("plugin client mode: mock (no real gRPC calls)")
	} else {
		grpcCfg := plugin.DefaultGRPCClientConfig()
		if cfg.PluginClient.Target != "" {
			grpcCfg.Target = cfg.PluginClient.Target
		}
		if cfg.PluginClient.Timeout > 0 {
			grpcCfg.Timeout = cfg.PluginClient.Timeout
		}
		grpcPlugin, err := plugin.NewGRPCClient(grpcCfg, logger.Underlying())
		if err != nil {
			logger.Fatal("failed to initialize plugin client", log.Error(err))
		}
		pluginClient = grpcPlugin
		defer func() {
			if err := grpcPlugin.Close(); err != nil {
				logger.Error("failed to close plugin client", log.Error(err))
			}
		}()
	}

	// 策略 x-secret 字段解密，encrypt 配置须与 environment-server 一致
	secretCipher, err := crypto.NewEncryptionFromConfig(cfg.Encrypt)
	if err != nil {
		logger.Fatal("failed to initialize secret encryption", log.Error(err))
	}

	// 空间/环境级权限校验器（用于 ListTasks 等查询接口的租户隔离）
	memberStore := memberstore.NewMySQLMemberStore(mysqlClient.DB())
	roleStore := memberstore.NewMySQLRoleStore(mysqlClient.DB())
	globalAdminChecker := auth.NewStaticGlobalAdminChecker(cfg.SpaceAuth.GlobalAdminUserIDs)
	authorizer := auth.NewStoreAuthorizer(
		auth.WithMemberStore(memberStore),
		auth.WithRoleStore(roleStore),
		auth.WithSpaceStore(spaceStore),
		auth.WithGlobalAdminChecker(globalAdminChecker),
		auth.WithBuiltinRoles(member.BuiltinRoleDefs()),
	)
	taskMetadataStore := taskenginestore.NewMySQLMetadataStore(mysqlClient.DB())

	// Register handler
	handler := task.NewHandler(
		task.WithLogger(logger.Underlying()),
		task.WithDatabaseDSN(cfg.Database.DSN()),
		task.WithPluginClient(pluginClient),
		task.WithComponentStore(componentInstanceStore),
		task.WithComponentTemplateStore(componentTemplateStore),
		task.WithComponentSubResourceStore(componentstore.NewMySQLComponentSubResourceStore(mysqlClient.DB())),
		task.WithEnvironmentStore(envStore),
		task.WithEnvironmentNumberingStore(envNumberingStore),
		task.WithSecretCipher(secretCipher),
		task.WithHostLocker(hostLocker),
		task.WithConfigSetSource(configsetstore.NewMySQLStore(mysqlClient.DB())),
		task.WithTaskMetadataStore(taskMetadataStore),
		task.WithAuthorizer(authorizer),
	)
	if err := handler.InitError(); err != nil {
		logger.Fatal("failed to initialize task handler", log.Error(err))
	}

	if err := pb.RegisterTaskServiceHandler(service.Server(), handler); err != nil {
		logger.Fatal("failed to register TaskService handler", log.Error(err))
	}

	logger.Info("task-server gRPC handlers registered",
		log.String("grpc_address", cfg.GetGRPCAddress()),
	)

	// Start HTTP Gateway server
	httpAddr := cfg.GetHTTPAddress()
	grpcAddr := cfg.GetGRPCAddress()

	// Register gRPC-Gateway handlers
	registerFuncs := []server.GatewayRegisterFunc{
		pb.RegisterTaskServiceGwFromEndpoint,
	}

	httpShutdown, err := server.StartHTTPGateway(ctx, httpAddr, grpcAddr, registerFuncs, logger)
	if err != nil {
		logger.Fatal("failed to start HTTP gateway", log.Error(err))
	}

	logger.Info("task-server initialized",
		log.String("grpc_address", grpcAddr),
		log.String("http_address", httpAddr),
	)

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		logger.Info("received shutdown signal", log.String("signal", sig.String()))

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

		if err := handler.Close(shutdownCtx); err != nil {
			logger.Error("failed to close task handler (develop engine)", log.Error(err))
		}
	}()

	// Run gRPC service
	if err := service.Run(); err != nil {
		logger.Fatal("failed to run service", log.Error(err))
	}
}
