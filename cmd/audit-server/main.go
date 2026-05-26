// Package main provides the audit server entrypoint.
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

	pb "github.com/Tencent/bk-env-governance/api/proto/audit"
	memberpb "github.com/Tencent/bk-env-governance/api/proto/member"
	"github.com/Tencent/bk-env-governance/internal/audit"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/registry"
	"github.com/Tencent/bk-env-governance/pkg/resolver"
	"github.com/Tencent/bk-env-governance/pkg/server"
	auditstore "github.com/Tencent/bk-env-governance/pkg/store/audit"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
)

var (
	configPath = flag.String("config", "configs/audit-server.yaml", "path to config file")
)

func main() {
	flag.Parse()

	// Load configuration
	cfg, err := config.LoadAuditServerConfig(*configPath)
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

	logger.Info("starting audit-server",
		log.String("service", cfg.Service.Name),
		log.String("version", cfg.Service.Version),
	)

	// Initialize MySQL
	ctx := context.Background()
	mysqlClient, err := connectMySQLWithRetry(ctx, &cfg.Database, logger)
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
	logStore := auditstore.NewMySQLAuditLogStore(mysqlClient.DB())
	ruleStore := auditstore.NewMySQLAlertRuleStore(mysqlClient.DB())
	alertStore := auditstore.NewMySQLAlertStore(mysqlClient.DB())

	// Initialize service registry
	reg, err := registry.NewRegistry(&cfg.Registry, logger)
	if err != nil {
		logger.Fatal("failed to initialize registry", log.Error(err))
	}

	resolver.RegisterBuilder(reg, logger)

	envTarget := resolver.BuildTarget("bk-env-governance.environment")
	envConn, err := grpc.NewClient(envTarget,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(`{"loadBalancingPolicy":"round_robin"}`),
	)
	if err != nil {
		logger.Fatal("failed to create environment-server gRPC connection", log.Error(err))
	}
	defer func() {
		if err := envConn.Close(); err != nil {
			logger.Error("failed to close environment-server gRPC connection", log.Error(err))
		}
	}()
	memberCli := memberpb.NewMemberServiceClient(envConn)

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

	// Register handler
	if err := pb.RegisterAuditServiceHandler(
		service.Server(),
		audit.NewHandler(
			logStore,
			ruleStore,
			alertStore,
			audit.WithMemberClient(memberCli),
		),
	); err != nil {
		logger.Fatal("failed to register AuditService handler", log.Error(err))
	}

	logger.Info("audit-server gRPC handlers registered",
		log.String("grpc_address", cfg.GetGRPCAddress()),
	)

	// Start HTTP Gateway server
	httpAddr := cfg.GetHTTPAddress()
	grpcAddr := cfg.GetGRPCAddress()

	// Register gRPC-Gateway handlers
	registerFuncs := []server.GatewayRegisterFunc{
		pb.RegisterAuditServiceGwFromEndpoint,
	}

	httpShutdown, err := server.StartHTTPGateway(ctx, httpAddr, grpcAddr, registerFuncs, logger)
	if err != nil {
		logger.Fatal("failed to start HTTP gateway", log.Error(err))
	}

	logger.Info("audit-server initialized",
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

func connectMySQLWithRetry(ctx context.Context, cfg *config.DatabaseConfig, logger log.Logger) (*mysql.Client, error) {
	var lastErr error
	deadline := time.Now().Add(30 * time.Second)
	for attempt := 1; time.Now().Before(deadline); attempt++ {
		client, err := mysql.New(cfg, nil)
		if err == nil {
			return client, nil
		}
		lastErr = err
		logger.Warn("failed to connect to MySQL, retrying",
			log.Int("attempt", attempt),
			log.Error(err),
		)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1 * time.Second):
		}
	}
	return nil, lastErr
}
