package config

import (
	"time"

	"github.com/spf13/viper"
)

// BkRepoConfig bkrepo 制品库公共配置。
type BkRepoConfig struct {
	// APIURL bkrepo API 地址。
	APIURL string `mapstructure:"api_url"`
	// Username HTTP Basic Auth 用户名。
	Username string `mapstructure:"username"`
	// Token HTTP Basic Auth 凭证，优先由 BKREPO_TOKEN 环境变量注入。
	Token string `mapstructure:"token"`
	// InsecureSkipVerify 是否跳过 TLS 校验，仅用于开发或排障。
	InsecureSkipVerify bool `mapstructure:"insecure_skip_verify"`
	// Timeout HTTP 请求超时时间。
	Timeout time.Duration `mapstructure:"timeout"`
}

func setBkRepoDefaults(v *viper.Viper) {
	v.SetDefault("bkrepo.api_url", "https://bkrepo.example.com")
	v.SetDefault("bkrepo.username", "bk-env-governance")
	v.SetDefault("bkrepo.timeout", "60s")
	v.SetDefault("bkrepo.insecure_skip_verify", false)
}
