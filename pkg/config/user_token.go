package config

import (
	"errors"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// UserTokenConfig environment-server 托管用户 access_token（auth_api）的配置。
// app_code / app_secret 复用 extapi.bk_apigw。
type UserTokenConfig struct {
	// Enabled 总开关：关闭时不观察登录、不刷新，内部接口返回 NotFound
	Enabled    bool   `mapstructure:"enabled" yaml:"enabled"`
	AuthAPIURL string `mapstructure:"auth_api_url" yaml:"auth_api_url"`
	EnvName    string `mapstructure:"env_name" yaml:"env_name"`
	// ObserveThrottle 同一副本内同一用户的登录观察间隔
	ObserveThrottle time.Duration `mapstructure:"observe_throttle" yaml:"observe_throttle"`
	// RefreshEnabled 后台续期开关；与生产共用 app_code 的环境必须关闭，否则会作废生产保存的令牌
	RefreshEnabled     bool          `mapstructure:"refresh_enabled" yaml:"refresh_enabled"`
	RefreshInterval    time.Duration `mapstructure:"refresh_interval" yaml:"refresh_interval"`
	RefreshBefore      time.Duration `mapstructure:"refresh_before" yaml:"refresh_before"`
	IdleTTL            time.Duration `mapstructure:"idle_ttl" yaml:"idle_ttl"`
	MaxRefreshFailures int           `mapstructure:"max_refresh_failures" yaml:"max_refresh_failures"`
	Lease              time.Duration `mapstructure:"lease" yaml:"lease"`
}

func setUserTokenDefaults(v *viper.Viper) {
	v.SetDefault("user_token.enabled", false)
	v.SetDefault("user_token.auth_api_url", "http://apigw.example.com/auth_api")
	v.SetDefault("user_token.env_name", "prod")
	v.SetDefault("user_token.observe_throttle", "5m")
	v.SetDefault("user_token.refresh_enabled", true)
	v.SetDefault("user_token.refresh_interval", "1h")
	v.SetDefault("user_token.refresh_before", "168h")
	v.SetDefault("user_token.idle_ttl", "2160h")
	v.SetDefault("user_token.max_refresh_failures", 3)
	v.SetDefault("user_token.lease", "2m")
}

// validateUserToken 开启时要求 auth_api 地址与应用凭证。
func validateUserToken(cfg *EnvironmentServerConfig) error {
	if !cfg.UserToken.Enabled {
		return nil
	}
	if strings.TrimSpace(cfg.UserToken.AuthAPIURL) == "" {
		return errors.New("config: user_token.auth_api_url is required when user_token.enabled")
	}
	if cfg.ExtAPI.BkAPIGW.AppCode == "" || cfg.ExtAPI.BkAPIGW.AppSecret == "" {
		return errors.New("config: user_token requires extapi.bk_apigw.app_code and app_secret")
	}
	if cfg.UserToken.ObserveThrottle <= 0 || cfg.UserToken.RefreshInterval <= 0 || cfg.UserToken.Lease <= 0 {
		return errors.New("config: user_token observe_throttle, refresh_interval and lease must be positive")
	}
	if cfg.UserToken.MaxRefreshFailures < 1 {
		return errors.New("config: user_token.max_refresh_failures must be at least 1")
	}
	return nil
}
