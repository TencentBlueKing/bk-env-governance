package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadDefaultsAndEnvOverrides(t *testing.T) {
	t.Setenv("SAAS_SERVER_ADDRESS", "127.0.0.1")
	t.Setenv("PORT", "5000")
	t.Setenv("SAAS_STATIC_DIR", "/srv/dist")
	t.Setenv("SAAS_BKENV_ENDPOINT", "http://127.0.0.1:8080")
	t.Setenv("SAAS_LOG_LEVEL", "debug")
	t.Setenv("SAAS_LOG_FORMAT", "console")
	t.Setenv("BK_API_URL", "")
	t.Setenv("BK_ENABLE_LOGIN", "true")
	t.Setenv("BK_LOGIN_URL", "https://login.example.com")
	t.Setenv("BK_LOGIN_CALLBACK_URL", "https://ui.example.com/callback")
	t.Setenv("BK_USER_WEB_URL", "https://user.example.com")

	cfg, err := Load(filepath.Join(t.TempDir(), "not-exist.yaml"), true)
	require.NoError(t, err)

	assert.Equal(t, 5000, cfg.Server.Port)
	assert.Equal(t, "127.0.0.1:5000", cfg.ListenAddr())
	assert.Equal(t, "/srv/dist", cfg.Static.Dir)
	assert.Equal(t, UpstreamModeDirect, cfg.Upstream.Bkenv.Mode)
	assert.Equal(t, "http://127.0.0.1:8080", cfg.Upstream.Bkenv.Endpoint)
	assert.Equal(t, "debug", cfg.Log.Level)
	assert.Equal(t, "console", cfg.Log.Format)
	assert.Equal(t, "true", cfg.FrontendEnv.BKEnableLogin)
	assert.Equal(t, "https://login.example.com", cfg.FrontendEnv.BKLoginURL)
	assert.Equal(t, "https://ui.example.com/callback", cfg.FrontendEnv.BKLoginCallbackURL)
	assert.Equal(t, "https://user.example.com", cfg.FrontendEnv.BKUserWebURL)
	assert.Equal(t, "", cfg.FrontendEnv.BKAPIURL)
}

func TestLoadAPIGWModeEnvOverrides(t *testing.T) {
	t.Setenv("SAAS_BKENV_MODE", "apigw")
	t.Setenv("SAAS_BKENV_ENDPOINT", "https://apigw.example.com/api/bk-env/stag")
	t.Setenv("BKPAAS_APP_ID", "bkenv-saas")
	t.Setenv("BKPAAS_APP_SECRET", "secret-123")
	t.Setenv("SAAS_APIGW_NAME", "bk-env")
	t.Setenv("SAAS_APIGW_STAGE", "stag")

	cfg, err := Load("", true)
	require.NoError(t, err)
	assert.Equal(t, UpstreamModeAPIGW, cfg.Upstream.Bkenv.Mode)
	assert.Equal(t, "bkenv-saas", cfg.Upstream.Bkenv.APIGW.AppCode)
	assert.Equal(t, "secret-123", cfg.Upstream.Bkenv.APIGW.AppSecret)
	assert.Equal(t, "bk-env", cfg.Upstream.Bkenv.APIGW.GatewayName)
	assert.Equal(t, "stag", cfg.Upstream.Bkenv.APIGW.Stage)
}

func TestApplyDefaultsFillsZeroConfig(t *testing.T) {
	cfg := &Config{}
	applyDefaults(cfg)
	require.NoError(t, cfg.Validate())
	assert.Equal(t, defaultServerPort, cfg.Server.Port)
	assert.Equal(t, UpstreamModeDirect, cfg.Upstream.Bkenv.Mode)
}

func TestLoadFromYAMLFile(t *testing.T) {
	dir := t.TempDir()
	cfgFile := filepath.Join(dir, "saas-server.yaml")
	content := `
service:
  name: custom-saas
  version: v2.0.0
server:
  port: 3001
upstream:
  bkenv:
    mode: direct
    endpoint: http://bkenv-gw:8080
  services:
    bk_sops:
      mode: apigw
      endpoint: https://apigw.example.com/api/bk-sops/prod
`
	require.NoError(t, os.WriteFile(cfgFile, []byte(content), 0o600))

	cfg, err := Load(cfgFile, false)
	require.NoError(t, err)

	assert.Equal(t, "custom-saas", cfg.Service.Name)
	assert.Equal(t, "v2.0.0", cfg.Service.Version)
	assert.Equal(t, 3001, cfg.Server.Port)
	assert.Equal(t, "http://bkenv-gw:8080", cfg.Upstream.Bkenv.Endpoint)
	assert.Contains(t, cfg.Upstream.Services, "bk_sops")
}

func TestLoadMissingFileDisallowed(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "missing.yaml"), false)
	require.Error(t, err)
}

func TestValidateErrors(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Config)
	}{
		{
			name:   "invalid port",
			mutate: func(c *Config) { c.Server.Port = 70000 },
		},
		{
			name:   "unsupported mode",
			mutate: func(c *Config) { c.Upstream.Bkenv.Mode = "grpc" },
		},
		{
			name:   "invalid direct endpoint",
			mutate: func(c *Config) { c.Upstream.Bkenv.Endpoint = "not-a-url" },
		},
		{
			name: "apigw missing app_code",
			mutate: func(c *Config) {
				c.Upstream.Bkenv.Mode = UpstreamModeAPIGW
				c.Upstream.Bkenv.Endpoint = "https://apigw.example.com"
				c.Upstream.Bkenv.APIGW.AppSecret = "sec"
			},
		},
		{
			name: "apigw missing app_secret",
			mutate: func(c *Config) {
				c.Upstream.Bkenv.Mode = UpstreamModeAPIGW
				c.Upstream.Bkenv.Endpoint = "https://apigw.example.com"
				c.Upstream.Bkenv.APIGW.AppCode = "bkenv-saas"
			},
		},
		{
			name: "invalid external service endpoint",
			mutate: func(c *Config) {
				c.Upstream.Services["bad"] = ExternalServiceConfig{Endpoint: "ftp://invalid"}
			},
		},
		{
			// forward 会原样转发用户 Cookie，只允许 bkenv 主上游使用，外部服务配置必须拒绝。
			name: "external service forward credential rejected",
			mutate: func(c *Config) {
				c.Upstream.Services["cmdb"] = ExternalServiceConfig{
					Endpoint:   "https://cmdb.example.com",
					Credential: CredentialForward,
				}
			},
		},
		{
			name: "external service unknown credential",
			mutate: func(c *Config) {
				c.Upstream.Services["cmdb"] = ExternalServiceConfig{
					Endpoint:   "https://cmdb.example.com",
					Credential: "cookie",
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Default()
			tc.mutate(cfg)
			require.Error(t, cfg.Validate())
		})
	}
}

func TestDatabaseEnvOverridesPaasMySQL(t *testing.T) {
	t.Setenv("MYSQL_HOST", "10.0.0.10")
	t.Setenv("MYSQL_PORT", "3307")
	t.Setenv("MYSQL_USER", "saas_user")
	t.Setenv("MYSQL_PASSWORD", "saas_pass")
	t.Setenv("MYSQL_NAME", "bkenv_saas")
	t.Setenv("SAAS_DB_CONNECT_RETRIES", "5")
	t.Setenv("SAAS_DB_CONNECT_RETRY_INTERVAL", "500ms")
	t.Setenv("SAAS_DB_PING_TIMEOUT", "3s")

	cfg, err := Load("", true)
	require.NoError(t, err)
	assert.True(t, cfg.Database.Enabled)
	assert.Equal(t, "10.0.0.10", cfg.Database.Host)
	assert.Equal(t, 3307, cfg.Database.Port)
	assert.Equal(t, "saas_user", cfg.Database.Username)
	assert.Equal(t, "saas_pass", cfg.Database.Password)
	assert.Equal(t, "bkenv_saas", cfg.Database.Database)
	assert.Equal(t, 5, cfg.Database.ConnectRetries)
	assert.Equal(t, 500*time.Millisecond, cfg.Database.ConnectRetryInterval)
	assert.Equal(t, 3*time.Second, cfg.Database.PingTimeout)

	pkgCfg := cfg.Database.ToPkgDatabaseConfig()
	assert.Equal(t, "mysql", pkgCfg.Driver)
	assert.Equal(t, "10.0.0.10", pkgCfg.Host)
	assert.Equal(t, 3307, pkgCfg.Port)
	assert.Equal(t, "bkenv_saas", pkgCfg.Database)
	assert.Contains(t, pkgCfg.DSN(), "saas_user:saas_pass@tcp(10.0.0.10:3307)/bkenv_saas")
}

func TestDatabaseEnvExplicitDisableOverridesMySQLHost(t *testing.T) {
	t.Setenv("MYSQL_HOST", "10.0.0.10")
	t.Setenv("SAAS_DB_ENABLED", "false")

	cfg, err := Load("", true)
	require.NoError(t, err)
	assert.False(t, cfg.Database.Enabled)
}

func TestDatabaseValidate(t *testing.T) {
	validDB := func() DatabaseConfig {
		cfg := Default().Database
		cfg.Enabled = true
		cfg.Host = "127.0.0.1"
		cfg.Username = "root"
		cfg.Database = "bkenv_saas"
		return cfg
	}

	require.NoError(t, validDB().Validate(true))
	require.NoError(t, Default().Database.Validate(false))
	require.Error(t, Default().Database.Validate(true))

	cases := []struct {
		name   string
		mutate func(*DatabaseConfig)
	}{
		{name: "missing host", mutate: func(d *DatabaseConfig) { d.Host = "" }},
		{name: "invalid port", mutate: func(d *DatabaseConfig) { d.Port = 70000 }},
		{name: "missing username", mutate: func(d *DatabaseConfig) { d.Username = "" }},
		{name: "missing database", mutate: func(d *DatabaseConfig) { d.Database = "" }},
		{name: "negative max idle", mutate: func(d *DatabaseConfig) { d.MaxIdleConns = -1 }},
		{name: "negative max open", mutate: func(d *DatabaseConfig) { d.MaxOpenConns = -1 }},
		{name: "negative retries", mutate: func(d *DatabaseConfig) { d.ConnectRetries = -1 }},
		{name: "negative retry interval", mutate: func(d *DatabaseConfig) { d.ConnectRetryInterval = -time.Second }},
		{name: "zero ping timeout", mutate: func(d *DatabaseConfig) { d.PingTimeout = 0 }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := validDB()
			tc.mutate(&d)
			require.Error(t, d.Validate(false))
		})
	}
}

func TestAuthAndAuthzEnvOverridesAndValidate(t *testing.T) {
	t.Setenv("SAAS_AUTH_ENABLED", "true")
	t.Setenv("SAAS_AUTH_LOCAL_ROUTES", "true")
	t.Setenv("SAAS_LOGIN_HOST", "https://login.example.com")
	t.Setenv("SAAS_LOGIN_INNER_HOST", "http://login-inner:8000")
	t.Setenv("SAAS_LOGIN_USER_INFO_PATH", "/user/is_login/")
	t.Setenv("SAAS_CSRF_ENABLED", "true")
	t.Setenv("SAAS_CSRF_COOKIE_NAME", "custom_csrf")
	t.Setenv("SAAS_CSRF_HEADER_NAME", "X-Custom-CSRF")
	t.Setenv("SAAS_AUTHZ_CACHE_TTL", "45s")

	cfg, err := Load("", true)
	require.NoError(t, err)
	assert.True(t, cfg.Auth.Enabled)
	assert.True(t, cfg.Auth.LocalRoutes)
	assert.Equal(t, "https://login.example.com", cfg.Auth.LoginHost)
	assert.Equal(t, "http://login-inner:8000", cfg.Auth.LoginInnerHost)
	assert.Equal(t, "/user/is_login/", cfg.Auth.UserInfoPath)
	assert.True(t, cfg.Auth.CSRFEnabled)
	assert.Equal(t, "custom_csrf", cfg.Auth.CSRFCookieName)
	assert.Equal(t, "X-Custom-CSRF", cfg.Auth.CSRFHeaderName)
	assert.Equal(t, 45*time.Second, cfg.Authz.CacheTTL)

	badAuth := Default().Auth
	badAuth.Enabled = true
	require.Error(t, badAuth.Validate())

	badCSRF := Default().Auth
	badCSRF.CSRFEnabled = true
	badCSRF.CSRFCookieName = ""
	require.Error(t, badCSRF.Validate())

	badAuthz := AuthzConfig{CacheTTL: -time.Second}
	require.Error(t, badAuthz.Validate())
}
