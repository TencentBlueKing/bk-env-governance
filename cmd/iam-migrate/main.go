// Package main 按嵌入的 JSON 将本平台 IAM 系统模型迁移到蓝鲸权限中心。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	"github.com/Tencent/bk-env-governance/pkg/extapi/iam"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
)

func main() {
	configPath := flag.String("config", "configs/environment-server.yaml", "environment-server 配置文件")
	flag.Parse()

	cfg, err := config.LoadEnvironmentServerConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(1)
	}

	if cfg.ExtAPI.IAM.SystemID == "" {
		fmt.Fprintln(os.Stderr, "iam migrate: system_id 未配置")
		os.Exit(1)
	}
	if cfg.ExtAPI.IAM.BCSSystemID == "" {
		fmt.Fprintln(os.Stderr, "iam migrate: bcs_system_id 未配置")
		os.Exit(1)
	}
	if cfg.ExtAPI.IAM.ProviderHost == "" {
		fmt.Fprintln(os.Stderr, "iam migrate: provider_host 未配置")
		os.Exit(1)
	}

	gw, err := gateway.NewFromConfig(cfg.ExtAPI.BkAPIGW, iam.APIName, zap.NewNop())
	if err != nil {
		fmt.Fprintf(os.Stderr, "iam gateway: %v\n", err)
		os.Exit(1)
	}

	db, err := mysql.New(&cfg.Database, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "mysql: %v\n", err)
		os.Exit(1)
	}
	defer func() { _ = db.Close() }()

	sqlDB, err := db.SqlDB()
	if err != nil {
		fmt.Fprintf(os.Stderr, "mysql: %v\n", err)
		os.Exit(1)
	}

	if err := iam.Migrate(context.Background(), sqlDB, iam.MigrateVars{
		GatewayURL: gw.BaseURL(),
		SystemID:   cfg.ExtAPI.IAM.SystemID,
		AppCode:    cfg.ExtAPI.BkAPIGW.AppCode,
		AppSecret:  cfg.ExtAPI.BkAPIGW.AppSecret,
		Host:       cfg.ExtAPI.IAM.ProviderHost,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "iam migrate: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("iam migrate ok")
}
