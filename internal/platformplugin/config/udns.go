package config

import (
	"fmt"
	"time"

	"github.com/spf13/viper"
)

// UDNSServiceConfig UDNS 域名服务配置
type UDNSServiceConfig struct {
	APIURL   string `mapstructure:"api_url"`
	AppName  string `mapstructure:"app_name"`
	AppToken string `mapstructure:"app_token"`
	// TestOwner 仅用于用户未登录的测试场景；
	// 正式环境应由创建环境/组件的用户作为 owner，不配置此项。
	TestOwner          string        `mapstructure:"test_owner"`
	InsecureSkipVerify bool          `mapstructure:"insecure_skip_verify"`
	Timeout            time.Duration `mapstructure:"timeout"`
	// BaseDomains 泛域名后缀列表，用于创建域名时的下拉选择
	BaseDomains []string `mapstructure:"base_domains"`
}

func setUDNSDefaults(v *viper.Viper) {
	v.SetDefault("udns.timeout", "30s")
}

func validateUDNS(cfg UDNSServiceConfig) error {
	if cfg.APIURL == "" {
		return fmt.Errorf("udns.api_url is required")
	}
	if cfg.AppName == "" {
		return fmt.Errorf("udns.app_name is required")
	}
	if cfg.AppToken == "" {
		return fmt.Errorf("udns.app_token is required")
	}
	return nil
}
