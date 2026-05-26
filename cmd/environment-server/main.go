// Package main provides the environment server entrypoint.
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
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	auditpb "github.com/Tencent/bk-env-governance/api/proto/audit"
	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	credentialpb "github.com/Tencent/bk-env-governance/api/proto/credential"
	dependencypb "github.com/Tencent/bk-env-governance/api/proto/dependency"
	environmentpb "github.com/Tencent/bk-env-governance/api/proto/environment"
	memberpb "github.com/Tencent/bk-env-governance/api/proto/member"
	pluginpb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	spacepb "github.com/Tencent/bk-env-governance/api/proto/space"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	variablepb "github.com/Tencent/bk-env-governance/api/proto/variable"
	"github.com/Tencent/bk-env-governance/internal/component"
	"github.com/Tencent/bk-env-governance/internal/credential"
	"github.com/Tencent/bk-env-governance/internal/dependency"
	"github.com/Tencent/bk-env-governance/internal/environment"
	"github.com/Tencent/bk-env-governance/internal/member"
	"github.com/Tencent/bk-env-governance/internal/space"
	"github.com/Tencent/bk-env-governance/internal/variable"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/registry"
	"github.com/Tencent/bk-env-governance/pkg/resolver"
	"github.com/Tencent/bk-env-governance/pkg/server"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	credentialstore "github.com/Tencent/bk-env-governance/pkg/store/credential"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	variablestore "github.com/Tencent/bk-env-governance/pkg/store/variable"
)

var (
	configPath = flag.String("config", "configs/environment-server.yaml", "path to config file")
)

func main() {
	flag.Parse()

	// Load configuration
	cfg, err := config.LoadEnvironmentServerConfig(*configPath)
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

	logger.Info("starting environment-server",
		log.String("service", cfg.Service.Name),
		log.String("version", cfg.Service.Version),
	)

	// Initialize MySQL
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

	logger.Info("MySQL connected",
		log.String("database", cfg.Database.Database),
	)

	// Create stores
	spaceStore := spacestore.NewMySQLStore(mysqlClient.DB())
	memberStore := memberstore.NewMySQLMemberStore(mysqlClient.DB())
	roleStore := memberstore.NewMySQLRoleStore(mysqlClient.DB())
	envStore := environmentstore.NewMySQLEnvironmentStore(mysqlClient.DB())
	componentTemplateStore := componentstore.NewMySQLComponentTemplateStore(mysqlClient.DB())
	componentInstanceStore := componentstore.NewMySQLComponentInstanceStore(mysqlClient.DB())
	variableStore := variablestore.NewMySQLVariableStore(mysqlClient.DB())
	variableHistoryStore := variablestore.NewMySQLVariableHistoryStore(mysqlClient.DB())
	credentialStore := credentialstore.NewMySQLCredentialStore(mysqlClient.DB())
	credentialTypeStore := credentialstore.NewMySQLCredentialTypeStore(mysqlClient.DB())
	credentialUsageLogStore := credentialstore.NewMySQLCredentialUsageLogStore(mysqlClient.DB())
	encryptionSvc := crypto.NewSimpleEncryption()

	// Create authorizer for unified permission checking
	globalAdminChecker := auth.NewStaticGlobalAdminChecker(cfg.SpaceAuth.GlobalAdminUserIDs)
	authorizer := auth.NewStoreAuthorizer(
		auth.WithMemberStore(memberStore),
		auth.WithRoleStore(roleStore),
		auth.WithSpaceStore(spaceStore),
		auth.WithGlobalAdminChecker(globalAdminChecker),
		auth.WithBuiltinRoles(member.BuiltinRoleDefs()),
	)

	permissions := auth.DefaultPermissions()
	skipMethods := auth.DefaultSkipMethods()

	// Initialize service registry
	reg, err := registry.NewRegistry(&cfg.Registry, logger)
	if err != nil {
		logger.Fatal("failed to initialize registry", log.Error(err))
	}

	// Create gRPC server with registry, address and auth middleware
	grpcServer := microgrpc.NewServer(
		microserver.Name(cfg.Service.Name),
		microserver.Version(cfg.Service.Version),
		microserver.Address(cfg.GetGRPCAddress()),
		microserver.Registry(reg),
		microserver.WrapHandler(auth.AuthWrapper(authorizer, permissions, skipMethods)),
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

	// Create native gRPC connection to task-server via etcd service discovery
	taskTarget := resolver.BuildTarget("bk-env-governance.task")
	taskConn, err := grpc.NewClient(taskTarget,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(`{"loadBalancingPolicy":"round_robin"}`),
	)
	if err != nil {
		logger.Fatal("failed to create task-server gRPC connection", log.Error(err))
	}
	defer func() {
		if err := taskConn.Close(); err != nil {
			logger.Error("failed to close task-server connection", log.Error(err))
		}
	}()
	taskClient := taskpb.NewTaskServiceClient(taskConn)

	pluginTarget := resolver.BuildTarget("bk-env-governance.plugin")
	pluginConn, err := grpc.NewClient(pluginTarget,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(`{"loadBalancingPolicy":"round_robin"}`),
	)
	if err != nil {
		logger.Fatal("failed to create plugin-server gRPC connection", log.Error(err))
	}
	defer func() {
		if err := pluginConn.Close(); err != nil {
			logger.Error("failed to close plugin-server connection", log.Error(err))
		}
	}()
	pluginClient := pluginpb.NewPluginResourceServiceClient(pluginConn)

	auditTarget := resolver.BuildTarget("bk-env-governance.audit")
	auditConn, err := grpc.NewClient(auditTarget,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(`{"loadBalancingPolicy":"round_robin"}`),
	)
	if err != nil {
		logger.Fatal("failed to create audit-server gRPC connection", log.Error(err))
	}
	defer func() {
		if err := auditConn.Close(); err != nil {
			logger.Error("failed to close audit-server connection", log.Error(err))
		}
	}()
	auditHelper := audithelper.NewHelper(auditpb.NewAuditServiceClient(auditConn), logger)

	// Register all handlers
	if err := spacepb.RegisterSpaceServiceHandler(service.Server(),
		space.NewHandler(
			spaceStore, space.WithHandlerEnvironmentStore(envStore),
			space.WithHandlerAuthorizer(authorizer),
			space.WithHandlerComponentInstanceStore(componentInstanceStore),
			space.WithHandlerMemberStore(memberStore),
			space.WithHandlerBusinessClient(space.NewPluginBusinessClient(pluginClient)),
			space.WithHandlerBusinessAuthBypass(cfg.SpaceAuth.BypassBusinessRoleCheck),
			space.WithHandlerAuditHelper(auditHelper),
		)); err != nil {
		logger.Fatal("failed to register SpaceService handler", log.Error(err))
	}

	if err := memberpb.RegisterMemberServiceHandler(
		service.Server(),
		member.NewHandler(
			memberStore,
			roleStore,
			spaceStore,
			envStore,
			componentInstanceStore,
			member.WithAuthorizer(authorizer),
			member.WithHandlerAuditHelper(auditHelper),
		),
	); err != nil {
		logger.Fatal("failed to register MemberService handler", log.Error(err))
	}

	if err := environmentpb.RegisterEnvironmentServiceHandler(service.Server(), environment.NewHandler(
		envStore,
		spaceStore,
		componentInstanceStore,
		environment.WithHandlerComponentTemplateStore(componentTemplateStore),
		environment.WithHandlerTaskClient(taskClient),
		environment.WithHandlerAuditHelper(auditHelper),
	)); err != nil {
		logger.Fatal("failed to register EnvironmentService handler", log.Error(err))
	}

	if err := componentpb.RegisterComponentServiceHandler(
		service.Server(),
		component.NewHandler(
			componentTemplateStore,
			componentInstanceStore,
			spaceStore,
			envStore,
		),
	); err != nil {
		logger.Fatal("failed to register ComponentService handler", log.Error(err))
	}

	if err := dependencypb.RegisterDependencyServiceHandler(service.Server(), dependency.NewHandler()); err != nil {
		logger.Fatal("failed to register DependencyService handler", log.Error(err))
	}

	if err := variablepb.RegisterVariableServiceHandler(
		service.Server(),
		variable.NewHandler(variableStore, variableHistoryStore, encryptionSvc),
	); err != nil {
		logger.Fatal("failed to register VariableService handler", log.Error(err))
	}

	if err := credentialpb.RegisterCredentialServiceHandler(
		service.Server(),
		credential.NewHandler(
			credentialStore,
			credentialTypeStore,
			credentialUsageLogStore,
			encryptionSvc,
		),
	); err != nil {
		logger.Fatal("failed to register CredentialService handler", log.Error(err))
	}

	logger.Info("environment-server gRPC handlers registered",
		log.String("grpc_address", cfg.GetGRPCAddress()),
	)

	// Start HTTP Gateway server
	httpAddr := cfg.GetHTTPAddress()
	grpcAddr := cfg.GetGRPCAddress()

	// Register all gRPC-Gateway handlers
	registerFuncs := []server.GatewayRegisterFunc{
		spacepb.RegisterSpaceServiceGwFromEndpoint,
		memberpb.RegisterMemberServiceGwFromEndpoint,
		environmentpb.RegisterEnvironmentServiceGwFromEndpoint,
		componentpb.RegisterComponentServiceGwFromEndpoint,
		dependencypb.RegisterDependencyServiceGwFromEndpoint,
		variablepb.RegisterVariableServiceGwFromEndpoint,
		credentialpb.RegisterCredentialServiceGwFromEndpoint,
	}

	httpShutdown, err := server.StartHTTPGateway(ctx, httpAddr, grpcAddr, registerFuncs, logger)
	if err != nil {
		logger.Fatal("failed to start HTTP gateway", log.Error(err))
	}

	logger.Info("environment-server initialized",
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
	}()

	// Run gRPC service
	if err := service.Run(); err != nil {
		logger.Fatal("failed to run service", log.Error(err))
	}
}
