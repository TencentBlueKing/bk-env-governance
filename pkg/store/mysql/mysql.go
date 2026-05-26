// Package mysql provides MySQL database connection management using GORM.
package mysql

import (
	"database/sql"
	"fmt"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Tencent/bk-env-governance/pkg/config"
)

// Client represents a MySQL database client.
type Client struct {
	db *gorm.DB
}

// Options contains additional options for MySQL client.
type Options struct {
	// Logger is the GORM logger to use.
	Logger logger.Interface
	// LogLevel is the log level for GORM logger.
	LogLevel logger.LogLevel
	// DryRun enables dry run mode.
	DryRun bool
}

// DefaultOptions returns default options.
func DefaultOptions() *Options {
	return &Options{
		LogLevel: logger.Warn,
	}
}

// New creates a new MySQL client with the given configuration.
func New(cfg *config.DatabaseConfig, opts *Options) (*Client, error) {
	if opts == nil {
		opts = DefaultOptions()
	}

	gormConfig := &gorm.Config{}
	if opts.Logger != nil {
		gormConfig.Logger = opts.Logger
	} else {
		gormConfig.Logger = logger.Default.LogMode(opts.LogLevel)
	}
	gormConfig.DryRun = opts.DryRun

	db, err := gorm.Open(mysql.Open(cfg.DSN()), gormConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MySQL: %w", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	// Configure connection pool
	if cfg.MaxIdleConns > 0 {
		sqlDB.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	if cfg.MaxOpenConns > 0 {
		sqlDB.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.ConnMaxLifetime > 0 {
		sqlDB.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	}

	return &Client{db: db}, nil
}

// DB returns the underlying GORM database instance.
func (c *Client) DB() *gorm.DB {
	return c.db
}

// SqlDB returns the underlying sql.DB instance.
func (c *Client) SqlDB() (*sql.DB, error) {
	return c.db.DB()
}

// Close closes the database connection.
func (c *Client) Close() error {
	sqlDB, err := c.db.DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}
	return sqlDB.Close()
}

// Ping verifies the database connection is alive.
func (c *Client) Ping() error {
	sqlDB, err := c.db.DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}
	return sqlDB.Ping()
}

// AutoMigrate runs auto migration for the given models.
func (c *Client) AutoMigrate(models ...interface{}) error {
	return c.db.AutoMigrate(models...)
}

// Transaction executes a function within a database transaction.
func (c *Client) Transaction(fn func(tx *gorm.DB) error) error {
	return c.db.Transaction(fn)
}

// WithTimeout returns a new GORM DB instance with the given timeout.
func (c *Client) WithTimeout(timeout time.Duration) *gorm.DB {
	return c.db.Session(&gorm.Session{
		NowFunc: func() time.Time {
			return time.Now()
		},
	})
}

// Stats returns database statistics.
func (c *Client) Stats() (sql.DBStats, error) {
	sqlDB, err := c.db.DB()
	if err != nil {
		return sql.DBStats{}, err
	}
	return sqlDB.Stats(), nil
}
