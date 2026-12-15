// Package store 管理 saas-server 独立 MySQL 连接、重试、健康探活与幂等表结构迁移。
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/model"
	"github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
)

type dbConnector func(cfg config.DatabaseConfig) (*gorm.DB, error)

// Store 封装 SaaS 独立数据库句柄与基础运维操作。
type Store struct {
	db *gorm.DB
}

// Open 按配置建立 SaaS 独立 MySQL 连接，内置连接重试与连通性验证。
func Open(ctx context.Context, cfg config.DatabaseConfig, logger log.Logger) (*Store, error) {
	if err := cfg.Validate(true); err != nil {
		return nil, fmt.Errorf("invalid database config: %w", err)
	}

	connector := func(c config.DatabaseConfig) (*gorm.DB, error) {
		client, err := mysql.New(c.ToPkgDatabaseConfig(), &mysql.Options{
			LogLevel: gormlogger.Warn,
		})
		if err != nil {
			return nil, err
		}
		return client.DB(), nil
	}

	return openWithConnector(ctx, cfg, logger, connector)
}

func openWithConnector(
	ctx context.Context,
	cfg config.DatabaseConfig,
	logger log.Logger,
	connect dbConnector,
) (*Store, error) {
	if connect == nil {
		return nil, errors.New("database connector must not be nil")
	}

	maxAttempts := cfg.ConnectRetries + 1
	if maxAttempts < 1 {
		maxAttempts = 1
	}

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("connect database aborted: %w", err)
		}

		db, err := connect(cfg)
		if err == nil {
			st := &Store{db: db}
			pingTimeout := cfg.PingTimeout
			if pingTimeout <= 0 {
				pingTimeout = 2 * time.Second
			}
			pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
			pingErr := st.Ping(pingCtx)
			cancel()
			if pingErr == nil {
				return st, nil
			}
			_ = st.Close()
			err = fmt.Errorf("ping database failed: %w", pingErr)
		}

		lastErr = err
		if logger != nil {
			logger.Warn("failed to connect saas database, retrying",
				log.Int("attempt", attempt),
				log.Int("max_attempts", maxAttempts),
				log.String("host", cfg.Host),
				log.Int("port", cfg.Port),
				log.String("database", cfg.Database),
				log.Error(err),
			)
		}

		if attempt < maxAttempts && cfg.ConnectRetryInterval > 0 {
			timer := time.NewTimer(cfg.ConnectRetryInterval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, fmt.Errorf("connect database cancelled while waiting retry: %w", ctx.Err())
			case <-timer.C:
			}
		}
	}

	return nil, fmt.Errorf("connect saas database %s:%d/%s failed after %d attempts: %w",
		cfg.Host, cfg.Port, cfg.Database, maxAttempts, lastErr)
}

// NewWithDB 基于已有 *gorm.DB 创建 Store（主要用于单元测试注入内存数据库）。
func NewWithDB(db *gorm.DB) (*Store, error) {
	if db == nil {
		return nil, errors.New("gorm db must not be nil")
	}
	return &Store{db: db}, nil
}

// DB 返回底层 *gorm.DB 实例。
func (s *Store) DB() *gorm.DB {
	return s.db
}

// Ping 检查数据库连通性（支持超时与上下文取消）。
func (s *Store) Ping(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("database store is not initialized")
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		return fmt.Errorf("get underlying sql.DB: %w", err)
	}
	return sqlDB.PingContext(ctx)
}

// Close 关闭底层数据库连接池。
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	sqlDB, err := s.db.DB()
	if err != nil {
		return fmt.Errorf("get underlying sql.DB: %w", err)
	}
	return sqlDB.Close()
}

// Transaction 在事务中执行回调，自动处理提交与回滚。
func (s *Store) Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error {
	if s == nil || s.db == nil {
		return errors.New("database store is not initialized")
	}
	return s.db.WithContext(ctx).Transaction(fn)
}

// Migrate 幂等执行 SaaS 独立库表结构创建与增量演进（适配 BkApp preRelease 钩子）。
func (s *Store) Migrate(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("database store is not initialized")
	}
	err := s.db.WithContext(ctx).AutoMigrate(model.AllModels()...)
	if err != nil {
		// MySQL Error 1050 (Table already exists) 在幂等重跑场景下安全忽略。
		if strings.Contains(err.Error(), "1050") {
			return nil
		}
		return fmt.Errorf("auto migrate saas models: %w", err)
	}
	return nil
}
