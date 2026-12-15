package iam

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"

	iambackend "github.com/TencentBlueKing/iam-go-sdk/client"
	"github.com/TencentBlueKing/iam-go-sdk/iammigrate"
	migratev4 "github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// MigrateVars 渲染迁移 JSON 模板并构造 IAM backend 客户端。
type MigrateVars struct {
	GatewayURL string
	SystemID   string
	AppCode    string
	AppSecret  string
	// Host 写入 provider_config.host，来自 extapi.iam.provider_host，权限中心必填。
	Host string
}

// Migrate 用 iam-go-sdk 按嵌入的 JSON 向权限中心应用系统模型迁移。
// 版本记在 MySQL 表 iam_schema_migrations；已应用的版本不会再打权限中心。
func Migrate(ctx context.Context, db *sql.DB, vars MigrateVars) error {
	if vars.GatewayURL == "" {
		return fmt.Errorf("iam: gateway url is required")
	}
	if vars.SystemID == "" {
		return fmt.Errorf("iam: system_id is required")
	}
	if vars.AppCode == "" {
		return fmt.Errorf("iam: app_code is required")
	}
	if vars.AppSecret == "" {
		return fmt.Errorf("iam: app_secret is required")
	}
	if strings.TrimSpace(vars.Host) == "" {
		return fmt.Errorf("iam: provider_host is required")
	}

	cli := iambackend.NewIAMBackendClient(vars.GatewayURL, vars.SystemID, vars.AppCode, vars.AppSecret)
	d, err := iammigrate.WithInstance(db, &iammigrate.Config{MigrationsTable: "iam_schema_migrations"}, cli)
	if err != nil {
		return fmt.Errorf("iam: open migrations table: %w", err)
	}
	return applyIAMMigrations(ctx, d, vars)
}

func applyIAMMigrations(ctx context.Context, d database.Driver, vars MigrateVars) error {
	source, err := iofs.New(migrationFS, "migrate")
	if err != nil {
		return fmt.Errorf("iam: open migration files: %w", err)
	}
	m, err := migratev4.NewWithInstance("iofs", source, "mysql", &iamDriver{
		Driver: d,
		ctx:    ctx,
		vars:   vars,
	})
	if err != nil {
		return fmt.Errorf("iam: init migrate: %w", err)
	}
	defer func() {
		_, _ = m.Close()
	}()
	if err := m.Up(); err != nil && !errors.Is(err, migratev4.ErrNoChange) {
		return fmt.Errorf("iam: migrate: %w", err)
	}
	return nil
}

type iamDriver struct {
	database.Driver
	// ctx 存在结构体里是因为 golang-migrate 的 database.Driver.Run 没有 context 参数。
	ctx  context.Context
	vars MigrateVars
}

func (d *iamDriver) Run(migration io.Reader) error {
	raw, err := io.ReadAll(migration)
	if err != nil {
		return fmt.Errorf("iam: read migration: %w", err)
	}
	version, _, err := d.Version()
	if err != nil {
		return fmt.Errorf("iam: read migration version: %w", err)
	}
	if version == database.NilVersion {
		version = 0
	}
	cli := iambackend.NewIAMBackendClient(d.vars.GatewayURL, d.vars.SystemID, d.vars.AppCode, d.vars.AppSecret)
	if err := iammigrate.DoMigate(d.ctx, cli, raw, d.vars, version); err != nil {
		return fmt.Errorf("iam: migrate system: %w", err)
	}
	return nil
}
