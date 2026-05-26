// Package e2e provides shared setup and configuration for end-to-end tests.
package e2e

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/spf13/viper"
)

// TestConfig 包含所有 e2e 测试需要的配置参数。
// 配置来源优先级：环境变量（E2E_ 前缀）> 代码默认值
type TestConfig struct {
	BaseURL            string     `mapstructure:"base_url"`
	PlatformPluginGRPC string     `mapstructure:"platform_plugin_grpc"`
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
	testCfgOnce sync.Once
)

// Config 返回全局 e2e 测试配置（单例，首次调用时加载）
func Config() *TestConfig {
	testCfgOnce.Do(func() {
		testCfg = loadConfig()
	})
	return testCfg
}

// defaultConfigPaths 保留为空，E2E 不再从单独配置文件加载参数。
// 所有默认值在代码中定义，仅允许通过 E2E_* 环境变量覆盖。
func defaultConfigPaths() []string {
	return nil
}

func loadConfig() *TestConfig {
	v := viper.New()

	// 环境变量绑定：E2E_BCS_CLUSTER_ID → bcs.cluster_id
	v.SetEnvPrefix("E2E")
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// 默认全部在测试代码里跑；仅在显式设置 E2E_BASE_URL 时才连接外部网关。
	v.SetDefault("base_url", "")
	// 该字段暂未在 tests/e2e 中使用，保留为空以避免默认走外部直连模式。
	v.SetDefault("platform_plugin_grpc", "")
	// 为需要外部依赖的用例保留代码默认值，必要时可通过环境变量覆盖。
	v.SetDefault("bcs.cluster_id", "BCS-K8S-00000")
	v.SetDefault("helm.project_code", "testprojectliu")
	v.SetDefault("helm.repository", "testprojectliu")
	v.SetDefault("helm.chart", "mysql")
	v.SetDefault("helm.version", "9.6.0")

	cfg := &TestConfig{}
	if err := v.Unmarshal(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "e2e: failed to unmarshal config: %v\n", err)
	}

	return cfg
}
