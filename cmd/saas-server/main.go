// Package main 提供 UI 专属后端（saas-server）的启动与数据库迁移入口。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/server"
	"github.com/Tencent/bk-env-governance/internal/saas/store"
	"github.com/Tencent/bk-env-governance/pkg/log"
)

const defaultMigrateTimeout = 2 * time.Minute

var (
	// Version 由编译期 ldflags 注入。
	Version = "dev"
	// BuildTime 由编译期 ldflags 注入。
	BuildTime = "unknown"
	// GitHash 由编译期 ldflags 注入。
	GitHash = "unknown"
)

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "version":
			fmt.Printf("saas-server version=%s build_time=%s git_hash=%s\n", Version, BuildTime, GitHash)
			return
		case "migrate":
			if err := runMigrate(args[1:]); err != nil {
				fmt.Fprintf(os.Stderr, "saas-server migrate failed: %v\n", err)
				os.Exit(1)
			}
			return
		case "serve":
			args = args[1:]
		}
	}

	if err := runServe(args); err != nil {
		fmt.Fprintf(os.Stderr, "saas-server exited with error: %v\n", err)
		os.Exit(1)
	}
}

func loadConfigAndLogger(name string, args []string) (*config.Config, log.Logger, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	configPath := fs.String("config", "configs/saas-server.yaml", "path to config file")
	if err := fs.Parse(args); err != nil {
		return nil, nil, fmt.Errorf("parse flags: %w", err)
	}

	cfg, err := config.Load(*configPath, true)
	if err != nil {
		return nil, nil, fmt.Errorf("load config: %w", err)
	}
	if Version != "" && Version != "dev" {
		cfg.Service.Version = Version
	}

	logger, err := log.New(&cfg.Log)
	if err != nil {
		return nil, nil, fmt.Errorf("initialize logger: %w", err)
	}
	return cfg, logger, nil
}

func runMigrate(args []string) error {
	cfg, logger, err := loadConfigAndLogger("saas-server migrate", args)
	if err != nil {
		return err
	}
	defer func() {
		_ = logger.Sync()
	}()

	if err := cfg.Database.Validate(true); err != nil {
		return fmt.Errorf("database config required for migrate: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	migrateCtx, cancel := context.WithTimeout(ctx, defaultMigrateTimeout)
	defer cancel()

	logger.Info("connecting to saas database for migration",
		log.String("host", cfg.Database.Host),
		log.Int("port", cfg.Database.Port),
		log.String("database", cfg.Database.Database),
	)

	st, err := store.Open(migrateCtx, cfg.Database, logger)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := st.Close(); closeErr != nil {
			logger.Warn("failed to close saas database", log.Error(closeErr))
		}
	}()

	if err := st.Migrate(migrateCtx); err != nil {
		return err
	}

	logger.Info("saas database migration completed successfully",
		log.String("database", cfg.Database.Database),
	)
	return nil
}

func runServe(args []string) error {
	cfg, logger, err := loadConfigAndLogger("saas-server", args)
	if err != nil {
		return err
	}
	defer func() {
		_ = logger.Sync()
	}()

	var opts []server.Option
	if cfg.Database.Enabled {
		initCtx, cancel := context.WithTimeout(context.Background(), defaultMigrateTimeout)
		st, err := store.Open(initCtx, cfg.Database, logger)
		if err != nil {
			cancel()
			return fmt.Errorf("initialize saas database: %w", err)
		}
		if migrateErr := st.Migrate(initCtx); migrateErr != nil {
			cancel()
			_ = st.Close()
			return fmt.Errorf("migrate saas database on startup: %w", migrateErr)
		}
		cancel()
		defer func() {
			if closeErr := st.Close(); closeErr != nil {
				logger.Warn("failed to close saas database", log.Error(closeErr))
			}
		}()
		opts = append(opts, server.WithStore(st))
		logger.Info("saas database connected",
			log.String("host", cfg.Database.Host),
			log.Int("port", cfg.Database.Port),
			log.String("database", cfg.Database.Database),
		)
	}

	srv, err := server.New(cfg, logger, opts...)
	if err != nil {
		return fmt.Errorf("create saas server: %w", err)
	}

	httpServer := srv.HTTPServer()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting saas-server",
			log.String("service", cfg.Service.Name),
			log.String("version", cfg.Service.Version),
			log.String("addr", httpServer.Addr),
			log.String("static_dir", cfg.Static.Dir),
			log.String("bkenv_mode", cfg.Upstream.Bkenv.Mode),
			log.String("bkenv_endpoint", cfg.Upstream.Bkenv.Endpoint),
			log.Bool("database_enabled", cfg.Database.Enabled),
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil {
			return fmt.Errorf("http server exited: %w", err)
		}
	case sig := <-sigCh:
		logger.Info("received shutdown signal", log.String("signal", sig.String()))
		ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
		defer cancel()
		if err := httpServer.Shutdown(ctx); err != nil {
			logger.Error("graceful shutdown failed", log.Error(err))
		}
	}
	return nil
}
