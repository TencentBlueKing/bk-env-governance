// Package main provides the HTTP gateway service entrypoint.
package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"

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
	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/internal/plugin/cloudresource"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/credential"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
	pkgregistry "github.com/Tencent/bk-env-governance/pkg/registry"
	"github.com/Tencent/bk-env-governance/pkg/resolver"
	"github.com/Tencent/bk-env-governance/pkg/server"
)

var (
	configPath = flag.String("config", "configs/gateway.yaml", "path to config file")
)

func main() {
	flag.Parse()

	// Load configuration
	cfg, err := config.LoadGatewayConfig(*configPath)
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

	logger.Info("starting gateway",
		log.String("service", cfg.Service.Name),
		log.String("version", cfg.Service.Version),
	)

	// Initialize service registry for service discovery
	reg, err := pkgregistry.NewRegistry(&cfg.Registry, logger)
	if err != nil {
		logger.Fatal("failed to initialize registry", log.Error(err))
	}

	// Register the custom resolver with gRPC
	resolver.RegisterBuilder(reg, logger)

	logger.Info("registry initialized, starting service discovery")

	ctx := context.Background()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var loginClient bklogin.ClientInterface
	if cfg.Login.Enabled {
		loginClient, err = bklogin.NewClient(cfg.Login)
		if err != nil {
			logger.Fatal("failed to initialize bk login client", log.Error(err))
		}
	}

	if err := middleware.ValidateApigwJWTConfig(cfg.ApigwJWT); err != nil {
		logger.Fatal("invalid apigw_jwt configuration", log.Error(err))
	}

	// Create gRPC-Gateway mux with custom header matcher, error handler, and data wrapper
	// This allows user info HTTP headers to be passed as gRPC metadata
	// and properly maps gRPC error codes to HTTP status codes
	credTypeKey := strings.ToLower(middleware.HeaderUserCredentialType)
	credValueKey := strings.ToLower(middleware.HeaderUserCredentialValue)
	mux := runtime.NewServeMux(
		runtime.WithIncomingHeaderMatcher(func(key string) (string, bool) {
			switch strings.ToLower(key) {
			case "x-user-id":
				return "x-user-id", true
			case "x-user-name":
				return "x-user-name", true
			case "x-user-display-name":
				return "x-user-display-name", true
			case credTypeKey:
				return credTypeKey, true
			case credValueKey:
				return credValueKey, true
			case "x-forwarded-user-agent":
				return "x-forwarded-user-agent", true
			default:
				return runtime.DefaultHeaderMatcher(key)
			}
		}),
		runtime.WithMetadata(func(_ context.Context, r *http.Request) metadata.MD {
			pairs := []string{
				"x-request-start-ms", strconv.FormatInt(time.Now().UnixMilli(), 10),
			}
			if ua := r.Header.Get("User-Agent"); ua != "" {
				pairs = append(pairs, "x-forwarded-user-agent", ua)
			}
			return metadata.Pairs(pairs...)
		}),
		runtime.WithErrorHandler(server.CustomErrorHandler),
		runtime.WithMarshalerOption(runtime.MIMEWildcard, server.NewDataWrapperMarshaler()),
		runtime.WithForwardResponseOption(func(_ context.Context, w http.ResponseWriter, m proto.Message) error {
			// WebConsole 临时会话链接含短效票据，禁止浏览器与中间代理缓存。
			if _, ok := m.(*componentpb.CreateConsoleSessionResponse); ok {
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Pragma", "no-cache")
			}
			return nil
		}),
	)

	// Health handler (process liveness only)
	healthHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"data":{"status":"ok"}}`))
	})

	rootMux := http.NewServeMux()
	rootMux.Handle("/health", healthHandler)
	registerAuthRoutes(rootMux, cfg.Login, cfg.JWT)

	// gRPC dial options with round-robin load balancing
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(`{"loadBalancingPolicy":"round_robin"}`),
	}

	// Get service names from config or use defaults
	serviceNames := cfg.ServiceNames
	if serviceNames == nil {
		serviceNames = map[string]string{
			"environment": "bk-env-governance.environment",
			"task":        "bk-env-governance.task",
			"audit":       "bk-env-governance.audit",
			"plugin":      "bk-env-governance.plugin",
		}
	}

	// Store connections for cleanup
	var conns []*grpc.ClientConn

	// Create connection to environment-server using registry resolver
	environmentTarget := resolver.BuildTarget(serviceNames["environment"])
	logger.Info("connecting to environment-server", log.String("target", environmentTarget))

	environmentConn, err := grpc.NewClient(environmentTarget, opts...)
	if err != nil {
		logger.Fatal("failed to create environment-server connection", log.Error(err))
	}
	conns = append(conns, environmentConn)

	// Register environment-server services
	if err := spacepb.RegisterSpaceServiceGw(ctx, mux, environmentConn); err != nil {
		logger.Fatal("failed to register SpaceService gateway", log.Error(err))
	}
	if err := memberpb.RegisterMemberServiceGw(ctx, mux, environmentConn); err != nil {
		logger.Fatal("failed to register MemberService gateway", log.Error(err))
	}
	if err := environmentpb.RegisterEnvironmentServiceGw(ctx, mux, environmentConn); err != nil {
		logger.Fatal("failed to register EnvironmentService gateway", log.Error(err))
	}
	if err := environmentpb.RegisterConfigSetServiceGw(ctx, mux, environmentConn); err != nil {
		logger.Fatal("failed to register ConfigSetService gateway", log.Error(err))
	}
	if err := componentpb.RegisterComponentServiceGw(ctx, mux, environmentConn); err != nil {
		logger.Fatal("failed to register ComponentService gateway", log.Error(err))
	}
	if err := dependencypb.RegisterDependencyServiceGw(ctx, mux, environmentConn); err != nil {
		logger.Fatal("failed to register DependencyService gateway", log.Error(err))
	}
	if err := variablepb.RegisterVariableServiceGw(ctx, mux, environmentConn); err != nil {
		logger.Fatal("failed to register VariableService gateway", log.Error(err))
	}
	if err := credentialpb.RegisterCredentialServiceGw(ctx, mux, environmentConn); err != nil {
		logger.Fatal("failed to register CredentialService gateway", log.Error(err))
	}

	// Create connection to task-server using registry resolver
	taskTarget := resolver.BuildTarget(serviceNames["task"])
	logger.Info("connecting to task-server", log.String("target", taskTarget))

	taskConn, err := grpc.NewClient(taskTarget, opts...)
	if err != nil {
		logger.Fatal("failed to create task-server connection", log.Error(err))
	}
	conns = append(conns, taskConn)

	// Register task-server services
	if err := taskpb.RegisterTaskServiceGw(ctx, mux, taskConn); err != nil {
		logger.Fatal("failed to register TaskService gateway", log.Error(err))
	}

	// Create connection to audit-server using registry resolver
	auditTarget := resolver.BuildTarget(serviceNames["audit"])
	logger.Info("connecting to audit-server", log.String("target", auditTarget))

	auditConn, err := grpc.NewClient(auditTarget, opts...)
	if err != nil {
		logger.Fatal("failed to create audit-server connection", log.Error(err))
	}
	conns = append(conns, auditConn)

	// Register audit-server services
	if err := auditpb.RegisterAuditServiceGw(ctx, mux, auditConn); err != nil {
		logger.Fatal("failed to register AuditService gateway", log.Error(err))
	}

	// Create connection to plugin-server using registry resolver
	pluginTarget := resolver.BuildTarget(serviceNames["plugin"])
	logger.Info("connecting to plugin-server", log.String("target", pluginTarget))

	pluginConn, err := grpc.NewClient(pluginTarget, opts...)
	if err != nil {
		logger.Fatal("failed to create plugin-server connection", log.Error(err))
	}
	conns = append(conns, pluginConn)

	// Register plugin-server services
	if err := pluginpb.RegisterPluginManagerServiceGw(ctx, mux, pluginConn); err != nil {
		logger.Fatal("failed to register PluginManagerService gateway", log.Error(err))
	}
	if err := pluginpb.RegisterPluginResourceServiceGw(ctx, mux, pluginConn); err != nil {
		logger.Fatal("failed to register PluginResourceService gateway", log.Error(err))
	}

	// Register bkui-form select datasource endpoints (bypass dataWrapperMarshaler)
	selectHandlers := cloudresource.NewSelectHandlers(
		pluginpb.NewPluginResourceServiceClient(pluginConn),
		spacepb.NewSpaceServiceClient(environmentConn),
		logger.Underlying(),
	).WithComponentClient(componentpb.NewComponentServiceClient(environmentConn))
	selectHandlers.RegisterRoutes(rootMux)
	var bkrepoReadOnly *bkrepo.ReadOnlyClient
	if cfg.BkRepo.APIURL != "" {
		bkrepoReadOnly, err = bkrepo.NewReadOnlyClient(cfg.BkRepo.APIURL, cfg.BkRepo.Timeout, logger.Underlying())
		if err != nil {
			logger.Fatal("初始化 BKRepo 只读客户端失败", log.Error(err))
		}
	}
	credentials := credential.NewClient(credentialpb.NewCredentialServiceClient(environmentConn), logger)
	selectHandlers.RegisterBkRepoReadOnly(rootMux, bkrepoReadOnly, credentials)
	files := &instanceFileHandler{
		targets: componentpb.NewComponentServiceClient(environmentConn),
		audit:   auditpb.NewAuditServiceClient(auditConn),
		run:     newSandboxFileRunner(cfg.SandboxFiles, logger.Underlying()),
		logger:  logger.Underlying(),
	}
	files.register(rootMux)
	rootMux.Handle("/", mux)

	// Build middleware chain: CORS → Auth → handler
	// CORS must be outermost so that preflight OPTIONS requests are handled
	// before the auth middleware rejects them for missing credentials.
	var handler http.Handler = rootMux
	handler = middleware.AuthMiddleware(cfg.Login, cfg.JWT, cfg.ApigwJWT, loginClient)(handler)
	if cfg.Cors.Enabled {
		handler = middleware.CorsMiddleware(cfg.Cors)(handler)
	}

	// Create HTTP server
	httpAddr := cfg.GetHTTPAddress()
	server := &http.Server{
		Addr:        httpAddr,
		Handler:     handler,
		ReadTimeout: 30 * time.Second,
		// 须长于前端创建空间 110s 超时，避免 HTTP 层先断开导致浏览器 (canceled)。
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	logger.Info("gateway initialized", log.String("http_address", httpAddr))

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		logger.Info("received shutdown signal", log.String("signal", sig.String()))

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer shutdownCancel()

		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("failed to shutdown server gracefully", log.Error(err))
		}

		// Close all gRPC connections
		for _, conn := range conns {
			if err := conn.Close(); err != nil {
				logger.Error("failed to close gRPC connection", log.Error(err))
			}
		}
	}()

	// Start HTTP server
	logger.Info("starting HTTP gateway server", log.String("address", httpAddr))
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Fatal("failed to serve", log.Error(err))
	}

	logger.Info("gateway stopped")
}
