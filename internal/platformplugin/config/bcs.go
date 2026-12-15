package config

import (
	"fmt"
	"time"

	"github.com/spf13/viper"
)

// BCSConfig BCS API 配置
type BCSConfig struct {
	// GatewayHost BCS Gateway 地址，用于直连 K8s API
	GatewayHost string `mapstructure:"gateway_host"`
	// APIURL BCS API 地址，用于获取集群信息等
	APIURL string `mapstructure:"api_url"`
	// InsecureSkipVerify 是否跳过 TLS 证书校验（仅建议开发/排障环境使用）
	InsecureSkipVerify bool `mapstructure:"insecure_skip_verify"`
	// Token 认证 Token
	Token string `mapstructure:"token"`
	// Timeout HTTP 请求超时时间
	Timeout time.Duration `mapstructure:"timeout"`
	// QPS K8s 客户端 QPS 限制
	QPS float32 `mapstructure:"qps"`
	// Burst K8s 客户端 Burst 限制
	Burst int `mapstructure:"burst"`
	// AllowSharedClusterIDs 允许创建 Namespace 的共享集群 ID，为 BCS 全部共享集群的子集。
	AllowSharedClusterIDs []string `mapstructure:"allow_shared_cluster_ids"`
}

func setBCSDefaults(v *viper.Viper) {
	v.SetDefault("bcs.timeout", "30s")
	v.SetDefault("bcs.qps", 100)
	v.SetDefault("bcs.burst", 100)
	v.SetDefault("bcs.insecure_skip_verify", false)
}

func validateBCS(cfg BCSConfig) error {
	if cfg.GatewayHost == "" {
		return fmt.Errorf("bcs.gateway_host is required")
	}
	if cfg.APIURL == "" {
		return fmt.Errorf("bcs.api_url is required")
	}
	if cfg.Token == "" {
		return fmt.Errorf("bcs.token is required")
	}
	return nil
}
