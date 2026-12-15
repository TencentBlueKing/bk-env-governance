// Package e2e provides shared setup and configuration for end-to-end tests.
package e2e

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
)

const (
	// E2EAdminUserID is the synthetic admin user for automatic E2E JWT auth.
	E2EAdminUserID = "e2e-user"
	// E2EViewerUserID is the synthetic viewer user for automatic E2E JWT auth.
	E2EViewerUserID = "e2e-viewer"

	e2eJWTAccessExpiry  = 2 * time.Hour
	e2eJWTRefreshExpiry = 24 * time.Hour
)

// TestConfig 包含所有 e2e 测试需要的配置参数。
// 配置来源优先级：环境变量（E2E_ 前缀）> 代码默认值
type TestConfig struct {
	BaseURL            string     `mapstructure:"base_url"`
	PlatformPluginGRPC string     `mapstructure:"platform_plugin_grpc"`
	Token              string     `mapstructure:"token"`
	ViewerToken        string     `mapstructure:"viewer_token"`
	ReadonlyDSN        string     `mapstructure:"readonly_dsn"`
	ReadonlyExternal   bool       `mapstructure:"readonly_external"`
	BCS                BCSConfig  `mapstructure:"bcs"`
	Helm               HelmConfig `mapstructure:"helm"`
}

// BCSConfig BCS 集群相关配置
type BCSConfig struct {
	ClusterID string `mapstructure:"cluster_id"`
}

// HelmConfig Helm Release 测试配置
type HelmConfig struct {
	ProjectCode string `mapstructure:"project_code"`
	Repository  string `mapstructure:"repository"`
	Chart       string `mapstructure:"chart"`
	Version     string `mapstructure:"version"`
}

var (
	testCfg     *TestConfig
	testCfgErr  error
	testCfgOnce sync.Once
)

// Config 返回全局 e2e 测试配置（单例，首次调用时加载）
func Config() *TestConfig {
	testCfgOnce.Do(func() {
		testCfg, testCfgErr = loadConfigWithEnv(os.Getenv)
	})
	return testCfg
}

// ConfigError returns the explicit external-mode token gate error, if any.
func ConfigError() error {
	_ = Config()
	return testCfgErr
}

// defaultConfigPaths 保留为空，E2E 不再从单独配置文件加载参数。
// 所有默认值在代码中定义，仅允许通过 E2E_* 环境变量覆盖。
func defaultConfigPaths() []string {
	return nil
}

func loadConfig() *TestConfig {
	cfg, err := loadConfigWithEnv(os.Getenv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "e2e: invalid configuration: %v\n", err)
	}
	return cfg
}

func loadConfigWithEnv(getenv func(string) string) (*TestConfig, error) {
	valueOrDefault := func(key, fallback string) string {
		if value := strings.TrimSpace(getenv(key)); value != "" {
			return value
		}
		return fallback
	}
	cfg := &TestConfig{
		BaseURL:            strings.TrimSpace(getenv("E2E_BASE_URL")),
		PlatformPluginGRPC: strings.TrimSpace(getenv("E2E_PLATFORM_PLUGIN_GRPC")),
		ReadonlyDSN:        strings.TrimSpace(getenv("COMPONENT_READONLY_DSN")),
		BCS: BCSConfig{
			ClusterID: valueOrDefault("E2E_BCS_CLUSTER_ID", "BCS-K8S-00000"),
		},
		Helm: HelmConfig{
			ProjectCode: valueOrDefault("E2E_HELM_PROJECT_CODE", "testprojectliu"),
			Repository:  valueOrDefault("E2E_HELM_REPOSITORY", "testprojectliu"),
			Chart:       valueOrDefault("E2E_HELM_CHART", "mysql"),
			Version:     valueOrDefault("E2E_HELM_VERSION", "9.6.0"),
		},
	}
	profile := strings.TrimSpace(getenv("E2E_REPORT_PROFILE"))
	readonlyRequested := cfg.ReadonlyDSN != "" ||
		profile == "production-readonly" ||
		profile == "old-stack-readonly"
	if readonlyRequested {
		cfg.ReadonlyExternal = true
		cfg.Token = strings.TrimSpace(getenv("E2E_TOKEN"))
		cfg.ViewerToken = strings.TrimSpace(getenv("E2E_VIEWER_TOKEN"))
		var missing []string
		if cfg.BaseURL == "" {
			missing = append(missing, "E2E_BASE_URL")
		}
		if cfg.Token == "" {
			missing = append(missing, "E2E_TOKEN")
		}
		if cfg.ViewerToken == "" {
			missing = append(missing, "E2E_VIEWER_TOKEN")
		}
		if cfg.ReadonlyDSN == "" {
			missing = append(missing, "COMPONENT_READONLY_DSN")
		}
		if len(missing) > 0 {
			return cfg, fmt.Errorf(
				"readonly external E2E mode requires %s; local stack auto-start is forbidden",
				strings.Join(missing, ", "),
			)
		}
		return cfg, nil
	}
	if cfg.BaseURL != "" {
		cfg.Token = strings.TrimSpace(getenv("E2E_TOKEN"))
		cfg.ViewerToken = strings.TrimSpace(getenv("E2E_VIEWER_TOKEN"))
		var missing []string
		if cfg.Token == "" {
			missing = append(missing, "E2E_TOKEN")
		}
		if cfg.ViewerToken == "" {
			missing = append(missing, "E2E_VIEWER_TOKEN")
		}
		if len(missing) > 0 {
			return cfg, fmt.Errorf(
				"external E2E mode requires %s; anonymous fallback is forbidden",
				strings.Join(missing, " and "),
			)
		}
		return cfg, nil
	}

	var err error
	cfg.Token, err = middleware.GenerateAccessToken(E2EJWTConfig(), &bklogin.UserInfo{
		BkUID:       E2EAdminUserID,
		Username:    E2EAdminUserID,
		DisplayName: "E2E Admin",
	})
	if err != nil {
		return cfg, fmt.Errorf("generate E2E admin token: %w", err)
	}
	cfg.ViewerToken, err = middleware.GenerateAccessToken(E2EJWTConfig(), &bklogin.UserInfo{
		BkUID:       E2EViewerUserID,
		Username:    E2EViewerUserID,
		DisplayName: "E2E Viewer",
	})
	if err != nil {
		return cfg, fmt.Errorf("generate E2E viewer token: %w", err)
	}
	return cfg, nil
}

// E2EJWTConfig is shared by token generation and the automatically started gateway.
func E2EJWTConfig() config.JWTConfig {
	return config.JWTConfig{
		Enabled:       true,
		SecretKey:     "bk-env-governance-e2e-only-fixed-jwt-secret",
		Issuer:        "bk-env-governance-e2e",
		AccessExpiry:  e2eJWTAccessExpiry,
		RefreshExpiry: e2eJWTRefreshExpiry,
	}
}
