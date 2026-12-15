package config

import "fmt"

// RainbowDefaultCredential 七彩石系统默认凭证（鉴权敏感信息，非业务默认参数）。
type RainbowDefaultCredential struct {
	UserID  string `mapstructure:"user_id"`
	UserKey string `mapstructure:"user_key"`
}

// RainbowConfig 七彩石组件平台侧配置。
//
// 一个 platform-plugin 部署实例固定服务大陆或新加坡其中一个区域，因此只有
// 一个接入地址 Endpoint，不需要区域字段参与选址。
type RainbowConfig struct {
	Credential RainbowDefaultCredential `mapstructure:"credential"`
	Endpoint   string                   `mapstructure:"endpoint"`
}

// IsRainbowComponentEnabled 返回七彩石组开关（"system.rainbow"）是否启用。
// rainbow_app / rainbow_env 两个插件共享此开关。
func (c *Config) IsRainbowComponentEnabled() bool {
	return c.IsComponentEnabled("system", "rainbow")
}

func validateRainbow(cfg RainbowConfig) error {
	if cfg.Credential.UserID == "" {
		return fmt.Errorf("rainbow.credential.user_id is required when rainbow component is enabled")
	}
	if cfg.Credential.UserKey == "" {
		return fmt.Errorf("rainbow.credential.user_key is required when rainbow component is enabled")
	}
	if cfg.Endpoint == "" {
		return fmt.Errorf("rainbow.endpoint is required when rainbow component is enabled")
	}
	return nil
}
