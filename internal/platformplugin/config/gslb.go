package config

import (
	"fmt"
	"time"

	"github.com/spf13/viper"
)

// ZoneConfig GSLB Zone 配置
type ZoneConfig struct {
	Name       string `mapstructure:"name"`
	ID         int    `mapstructure:"id"`
	BaseDomain string `mapstructure:"base_domain"`
}

// GSLBServiceConfig GSLB 公网域名服务配置
type GSLBServiceConfig struct {
	APIURL             string        `mapstructure:"api_url"`
	SysId              int           `mapstructure:"sys_id"`
	DefaultProposer    string        `mapstructure:"default_proposer"`
	DefaultIdcId       int           `mapstructure:"default_idc_id"` // CNAME 类型创建域名时使用的占位 IDC ID
	Timeout            time.Duration `mapstructure:"timeout"`
	Zones              []ZoneConfig  `mapstructure:"zones"`
	EnableCountryBlock bool          `mapstructure:"enable_country_block"`
}

func setGSLBDefaults(v *viper.Viper) {
	v.SetDefault("gslb.timeout", "60s")
	v.SetDefault("gslb.enable_country_block", true)
}

func validateGSLB(cfg GSLBServiceConfig) error {
	if cfg.APIURL == "" {
		return fmt.Errorf("gslb.api_url is required")
	}
	if cfg.SysId <= 0 {
		return fmt.Errorf("gslb.sys_id must be greater than 0")
	}
	if len(cfg.Zones) == 0 {
		return fmt.Errorf("gslb.zones must contain at least one zone")
	}
	for i, z := range cfg.Zones {
		if z.Name == "" {
			return fmt.Errorf("gslb.zones[%d].name is required", i)
		}
		if z.ID <= 0 {
			return fmt.Errorf("gslb.zones[%d].id must be greater than 0", i)
		}
		if z.BaseDomain == "" {
			return fmt.Errorf("gslb.zones[%d].base_domain is required", i)
		}
	}
	return nil
}
