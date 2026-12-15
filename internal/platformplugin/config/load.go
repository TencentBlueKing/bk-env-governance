package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// LoadConfig 加载 Custom 插件配置
func LoadConfig(configPath string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(configPath)
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	// 敏感凭证没有默认值，需显式绑定环境变量才能参与 Unmarshal。
	_ = v.BindEnv("bkrepo.token", "BKREPO_TOKEN")
	_ = v.BindEnv("extapi.bk_apigw.app_secret", "EXTAPI_BK_APIGW_APP_SECRET")
	_ = v.BindEnv("extapi.txcmdb.app_key", "EXTAPI_TXCMDB_APP_KEY")
	_ = v.BindEnv("sandbox.webconsole.app_secret", "SANDBOX_WEBCONSOLE_APP_SECRET")

	setDefaults(v)

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	if err := validateConfig(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("service.name", "bk-env-governance.platform-plugin")
	v.SetDefault("service.version", "v1.0.0")

	v.SetDefault("server.grpc.address", "0.0.0.0")
	v.SetDefault("server.grpc.port", 9090)
	v.SetDefault("server.grpc.client_dial_timeout", "5s")
	v.SetDefault("server.grpc.client_timeout", "30s")
	v.SetDefault("server.http.address", "0.0.0.0")
	v.SetDefault("server.http.port", 8080)
	v.SetDefault("server.http.metric_port", 8082)

	setBCSDefaults(v)
	setUDNSDefaults(v)
	setDBMDefaults(v)
	setGSLBDefaults(v)
	setBkRepoDefaults(v)
	setTcaplusDefaults(v)
	setPluginDefaults(v)
	setBinaryAppDefaults(v)

	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "json")
	v.SetDefault("log.output", "stdout")
	v.SetDefault("log.enable_caller", true)
	v.SetDefault("log.enable_stacktrace", false)

	v.SetDefault("trace.enabled", false)
}

func validateConfig(cfg *Config) error {
	if err := validateBCS(cfg.BCS); err != nil {
		return err
	}
	if err := validateUDNS(cfg.UDNS); err != nil {
		return err
	}
	if err := validateGSLB(cfg.GSLB); err != nil {
		return err
	}
	if cfg.EnvironmentServerGRPCAddress() == "" {
		return fmt.Errorf("environment_server.address (or legacy component_service.address) is required")
	}
	if cfg.IsRainbowComponentEnabled() {
		if err := validateRainbow(cfg.Rainbow); err != nil {
			return err
		}
	}
	cfg.Sandbox.Normalize()
	if err := cfg.Sandbox.Validate(); err != nil {
		return err
	}
	if len(cfg.Sandbox.Clusters) > 0 {
		if cfg.ExtAPI.BkAPIGW.URLTmpl == "" || cfg.ExtAPI.BkAPIGW.AppCode == "" || cfg.ExtAPI.BkAPIGW.AppSecret == "" {
			return fmt.Errorf("sandbox delivery 需要 extapi.bk_apigw 地址与应用凭证")
		}
		if cfg.ExtAPI.TxCMDB.BaseURL == "" || cfg.ExtAPI.TxCMDB.AppID == "" || cfg.ExtAPI.TxCMDB.AppKey == "" {
			return fmt.Errorf("sandbox delivery 需要 extapi.txcmdb 地址与签名凭证")
		}
	}
	if cfg.Sandbox.WebConsole.Enabled {
		gw := cfg.SandboxWebConsoleGateway()
		if gw.URLTmpl == "" {
			return fmt.Errorf("sandbox.webconsole 启用时需配置 sandbox.webconsole.api_url 或 extapi.bk_apigw.url_tmpl")
		}
		if gw.AppCode == "" || gw.AppSecret == "" {
			return fmt.Errorf("sandbox.webconsole 启用时需提供有效的应用凭证（app_code / app_secret）")
		}
	}
	cfg.BinaryApp.Normalize()
	if err := cfg.BinaryApp.Validate(); err != nil {
		return err
	}
	return nil
}
