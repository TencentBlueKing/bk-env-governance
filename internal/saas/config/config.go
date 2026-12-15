// Package config 提供 UI 专属后端（saas-server）的配置加载与校验能力。
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	pkgcfg "github.com/Tencent/bk-env-governance/pkg/config"
)

const (
	// UpstreamModeDirect 表示直连 bkenv 平台网关（cmd/gateway）。
	UpstreamModeDirect = "direct"
	// UpstreamModeAPIGW 表示经蓝鲸 API 网关转发至 bkenv 平台网关。
	UpstreamModeAPIGW = "apigw"

	// CredentialNone 表示出站请求不携带任何用户凭证（外部服务默认值）。
	CredentialNone = "none"
	// CredentialTicket 表示出站请求只携带用户登录票据（bk_ticket / bk_token），不转发其他 Cookie 与 Authorization。
	CredentialTicket = "bk_ticket"
	// CredentialForward 表示原样转发用户 Cookie 与 Authorization，并注入 bkenv 专用凭证透传头。
	// 仅限 bkenv 主上游内部使用，禁止配置给外部服务。
	CredentialForward = "forward"

	defaultServerAddress   = "0.0.0.0"
	defaultServerPort      = 3000
	defaultReadTimeout     = 30 * time.Second
	defaultWriteTimeout    = 120 * time.Second
	defaultIdleTimeout     = 120 * time.Second
	defaultShutdownTimeout = 30 * time.Second

	defaultStaticDir       = "./dist"
	defaultStaticIndexFile = "index.html"

	defaultBkenvEndpoint      = "http://gateway:8080"
	defaultUpstreamTimeout    = 60 * time.Second
	defaultProxyFlushInterval = 100 * time.Millisecond

	defaultDBPort                 = 3306
	defaultDBCharset              = "utf8mb4"
	defaultDBMaxIdleConns         = 10
	defaultDBMaxOpenConns         = 50
	defaultDBConnMaxLifetime      = time.Hour
	defaultDBConnectRetries       = 3
	defaultDBConnectRetryInterval = 2 * time.Second
	defaultDBPingTimeout          = 2 * time.Second

	defaultCSRFCookieName = "bkenv_csrftoken"
	defaultCSRFHeaderName = "X-CSRFToken"
	defaultAuthzCacheTTL  = 30 * time.Second
)

// Config 定义 saas-server 的完整运行配置。
type Config struct {
	Service     ServiceConfig     `yaml:"service"`
	Server      ServerConfig      `yaml:"server"`
	Static      StaticConfig      `yaml:"static"`
	FrontendEnv FrontendEnvConfig `yaml:"frontend_env"`
	Upstream    UpstreamConfig    `yaml:"upstream"`
	Database    DatabaseConfig    `yaml:"database"`
	Auth        AuthConfig        `yaml:"auth"`
	Authz       AuthzConfig       `yaml:"authz"`
	Log         pkgcfg.LogConfig  `yaml:"log"`
	Metadata    map[string]string `yaml:"metadata"`
}

// ServiceConfig 定义服务基础信息。
type ServiceConfig struct {
	Name    string `yaml:"name"`
	Version string `yaml:"version"`
}

// ServerConfig 定义 HTTP 服务监听与超时配置。
type ServerConfig struct {
	Address         string        `yaml:"address"`
	Port            int           `yaml:"port"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
	IdleTimeout     time.Duration `yaml:"idle_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
}

// StaticConfig 定义前端静态资源托管配置。
type StaticConfig struct {
	Dir       string `yaml:"dir"`
	IndexFile string `yaml:"index_file"`
}

// FrontendEnvConfig 定义下发给浏览器 window.__ENV__ 的运行时参数。
type FrontendEnvConfig struct {
	BKAPIURL           string `yaml:"bk_api_url"`
	BKLoginURL         string `yaml:"bk_login_url"`
	BKLoginCallbackURL string `yaml:"bk_login_callback_url"`
	BKEnableLogin      string `yaml:"bk_enable_login"`
	BKUserWebURL       string `yaml:"bk_user_web_url"`
}

// UpstreamConfig 定义上游服务集合：默认包含 bkenv 主上游，并支持扩展第三方或其他蓝鲸网关服务。
type UpstreamConfig struct {
	Bkenv    BkenvUpstreamConfig              `yaml:"bkenv"`
	Services map[string]ExternalServiceConfig `yaml:"services"`
}

// BkenvUpstreamConfig 定义 bkenv 主上游的连接与传输模式。
type BkenvUpstreamConfig struct {
	Mode          string        `yaml:"mode"`
	Endpoint      string        `yaml:"endpoint"`
	Timeout       time.Duration `yaml:"timeout"`
	FlushInterval time.Duration `yaml:"flush_interval"`
	APIGW         APIGWConfig   `yaml:"apigw"`
}

// APIGWConfig 预留蓝鲸 API 网关调用配置（后置切换 apigw 模式时启用）。
type APIGWConfig struct {
	AppCode     string `yaml:"app_code"`
	AppSecret   string `yaml:"app_secret"`
	GatewayName string `yaml:"gateway_name"`
	Stage       string `yaml:"stage"`
	URLTemplate string `yaml:"url_template"`
}

// ExternalServiceConfig 定义其他第三方平台或蓝鲸网关服务的扩展配置。
type ExternalServiceConfig struct {
	Mode     string            `yaml:"mode"`
	Endpoint string            `yaml:"endpoint"`
	Timeout  time.Duration     `yaml:"timeout"`
	Headers  map[string]string `yaml:"headers"`
	// Credential 定义调用该服务时携带的用户凭证：none（默认，不携带）或 bk_ticket（只携带登录票据）。
	Credential string `yaml:"credential"`
}

// NormalizeExternalCredential 规范化外部服务的用户凭证策略；空值视为 none，非法值返回错误。
func NormalizeExternalCredential(raw string) (string, error) {
	switch v := strings.ToLower(strings.TrimSpace(raw)); v {
	case "", CredentialNone:
		return CredentialNone, nil
	case CredentialTicket:
		return CredentialTicket, nil
	default:
		return "", fmt.Errorf("unsupported credential %q (want %q or %q)", raw, CredentialNone, CredentialTicket)
	}
}

// DatabaseConfig 定义 SaaS 独立 MySQL 数据库配置（严格不与 bkenv 共享数据库）。
type DatabaseConfig struct {
	Enabled              bool          `yaml:"enabled"`
	Host                 string        `yaml:"host"`
	Port                 int           `yaml:"port"`
	Username             string        `yaml:"username"`
	Password             string        `yaml:"password"`
	Database             string        `yaml:"database"`
	Charset              string        `yaml:"charset"`
	MaxIdleConns         int           `yaml:"max_idle_conns"`
	MaxOpenConns         int           `yaml:"max_open_conns"`
	ConnMaxLifetime      time.Duration `yaml:"conn_max_lifetime"`
	ConnectRetries       int           `yaml:"connect_retries"`
	ConnectRetryInterval time.Duration `yaml:"connect_retry_interval"`
	PingTimeout          time.Duration `yaml:"ping_timeout"`
}

// ToPkgDatabaseConfig 转换为 pkg/store/mysql 所需的公共数据库配置结构。
func (d DatabaseConfig) ToPkgDatabaseConfig() *pkgcfg.DatabaseConfig {
	return &pkgcfg.DatabaseConfig{
		Driver:          "mysql",
		Host:            d.Host,
		Port:            d.Port,
		Username:        d.Username,
		Password:        d.Password,
		Database:        d.Database,
		Charset:         d.Charset,
		MaxIdleConns:    d.MaxIdleConns,
		MaxOpenConns:    d.MaxOpenConns,
		ConnMaxLifetime: d.ConnMaxLifetime,
	}
}

// Validate 校验数据库配置合法性；当 requireConnection 为 true 时强制要求连接参数完整。
func (d DatabaseConfig) Validate(requireConnection bool) error {
	if !d.Enabled && !requireConnection {
		return nil
	}
	if strings.TrimSpace(d.Host) == "" {
		return errors.New("database.host is required when database is enabled")
	}
	if d.Port <= 0 || d.Port > 65535 {
		return fmt.Errorf("invalid database.port: %d", d.Port)
	}
	if strings.TrimSpace(d.Username) == "" {
		return errors.New("database.username is required when database is enabled")
	}
	if strings.TrimSpace(d.Database) == "" {
		return errors.New("database.database is required when database is enabled")
	}
	if d.MaxIdleConns < 0 {
		return fmt.Errorf("invalid database.max_idle_conns: %d", d.MaxIdleConns)
	}
	if d.MaxOpenConns < 0 {
		return fmt.Errorf("invalid database.max_open_conns: %d", d.MaxOpenConns)
	}
	if d.ConnectRetries < 0 {
		return fmt.Errorf("invalid database.connect_retries: %d", d.ConnectRetries)
	}
	if d.ConnectRetryInterval < 0 {
		return fmt.Errorf("invalid database.connect_retry_interval: %s", d.ConnectRetryInterval)
	}
	if d.PingTimeout <= 0 {
		return fmt.Errorf("invalid database.ping_timeout: %s", d.PingTimeout)
	}
	return nil
}

// AuthConfig 定义 saas-server 入口登录态校验、本地认证接口与 CSRF 防护配置。
type AuthConfig struct {
	Enabled        bool   `yaml:"enabled"`
	LocalRoutes    bool   `yaml:"local_routes"`
	LoginHost      string `yaml:"login_host"`
	LoginInnerHost string `yaml:"login_inner_host"`
	UserInfoPath   string `yaml:"user_info_path"`
	CSRFEnabled    bool   `yaml:"csrf_enabled"`
	CSRFCookieName string `yaml:"csrf_cookie_name"`
	CSRFHeaderName string `yaml:"csrf_header_name"`
}

// Validate 校验认证与 CSRF 配置。
func (a AuthConfig) Validate() error {
	if a.Enabled && strings.TrimSpace(a.LoginHost) == "" && strings.TrimSpace(a.LoginInnerHost) == "" {
		return errors.New("auth.login_host or auth.login_inner_host is required when auth.enabled is true")
	}
	if a.CSRFEnabled {
		if strings.TrimSpace(a.CSRFCookieName) == "" {
			return errors.New("auth.csrf_cookie_name is required when auth.csrf_enabled is true")
		}
		if strings.TrimSpace(a.CSRFHeaderName) == "" {
			return errors.New("auth.csrf_header_name is required when auth.csrf_enabled is true")
		}
	}
	return nil
}

// AuthzConfig 定义 SaaS 权限检查与短时缓存配置。
type AuthzConfig struct {
	CacheTTL time.Duration `yaml:"cache_ttl"`
}

// Validate 校验权限配置。
func (a AuthzConfig) Validate() error {
	if a.CacheTTL < 0 {
		return fmt.Errorf("invalid authz.cache_ttl: %s", a.CacheTTL)
	}
	return nil
}

// Default 返回带合理默认值的配置实例。
func Default() *Config {
	return &Config{
		Service: ServiceConfig{
			Name:    "bkenv-saas",
			Version: "v1.0.0",
		},
		Server: ServerConfig{
			Address:         defaultServerAddress,
			Port:            defaultServerPort,
			ReadTimeout:     defaultReadTimeout,
			WriteTimeout:    defaultWriteTimeout,
			IdleTimeout:     defaultIdleTimeout,
			ShutdownTimeout: defaultShutdownTimeout,
		},
		Static: StaticConfig{
			Dir:       defaultStaticDir,
			IndexFile: defaultStaticIndexFile,
		},
		Upstream: UpstreamConfig{
			Bkenv: BkenvUpstreamConfig{
				Mode:          UpstreamModeDirect,
				Endpoint:      defaultBkenvEndpoint,
				Timeout:       defaultUpstreamTimeout,
				FlushInterval: defaultProxyFlushInterval,
			},
			Services: map[string]ExternalServiceConfig{},
		},
		Database: DatabaseConfig{
			Enabled:              false,
			Port:                 defaultDBPort,
			Charset:              defaultDBCharset,
			MaxIdleConns:         defaultDBMaxIdleConns,
			MaxOpenConns:         defaultDBMaxOpenConns,
			ConnMaxLifetime:      defaultDBConnMaxLifetime,
			ConnectRetries:       defaultDBConnectRetries,
			ConnectRetryInterval: defaultDBConnectRetryInterval,
			PingTimeout:          defaultDBPingTimeout,
		},
		Auth: AuthConfig{
			Enabled:        false,
			LocalRoutes:    false,
			CSRFEnabled:    false,
			CSRFCookieName: defaultCSRFCookieName,
			CSRFHeaderName: defaultCSRFHeaderName,
		},
		Authz: AuthzConfig{
			CacheTTL: defaultAuthzCacheTTL,
		},
		Log: pkgcfg.LogConfig{
			Level:        "info",
			Format:       "json",
			Output:       "stdout",
			EnableCaller: true,
		},
		Metadata: map[string]string{},
	}
}

// Load 从 YAML 文件加载配置并应用环境变量覆盖。
// 若 path 为空或文件不存在（allowMissing=true），则仅使用默认值与环境变量。
func Load(path string, allowMissing bool) (*Config, error) {
	cfg := Default()

	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			if !allowMissing || !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("read config file %q: %w", path, err)
			}
		} else if len(strings.TrimSpace(string(data))) > 0 {
			if err := yaml.Unmarshal(data, cfg); err != nil {
				return nil, fmt.Errorf("parse config file %q: %w", path, err)
			}
		}
	}

	applyDefaults(cfg)
	applyEnvOverrides(cfg)

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Validate 校验配置合法性。
func (c *Config) Validate() error {
	if c.Server.Port <= 0 || c.Server.Port > 65535 {
		return fmt.Errorf("invalid server.port: %d", c.Server.Port)
	}

	mode := strings.ToLower(strings.TrimSpace(c.Upstream.Bkenv.Mode))
	switch mode {
	case UpstreamModeDirect:
		if err := validateHTTPURL("upstream.bkenv.endpoint", c.Upstream.Bkenv.Endpoint); err != nil {
			return err
		}
	case UpstreamModeAPIGW:
		if strings.TrimSpace(c.Upstream.Bkenv.Endpoint) == "" {
			return errors.New("upstream.bkenv.endpoint is required in apigw mode")
		}
		if err := validateHTTPURL("upstream.bkenv.endpoint", c.Upstream.Bkenv.Endpoint); err != nil {
			return err
		}
		if strings.TrimSpace(c.Upstream.Bkenv.APIGW.AppCode) == "" {
			return errors.New("upstream.bkenv.apigw.app_code is required in apigw mode")
		}
		if strings.TrimSpace(c.Upstream.Bkenv.APIGW.AppSecret) == "" {
			return errors.New("upstream.bkenv.apigw.app_secret is required in apigw mode")
		}
	default:
		return fmt.Errorf("unsupported upstream.bkenv.mode: %q (want %q or %q)",
			c.Upstream.Bkenv.Mode, UpstreamModeDirect, UpstreamModeAPIGW)
	}
	c.Upstream.Bkenv.Mode = mode

	for name, svc := range c.Upstream.Services {
		if strings.TrimSpace(name) == "" {
			return errors.New("upstream.services contains empty service name")
		}
		if err := validateHTTPURL("upstream.services."+name+".endpoint", svc.Endpoint); err != nil {
			return err
		}
		if _, err := NormalizeExternalCredential(svc.Credential); err != nil {
			return fmt.Errorf("upstream.services.%s.credential: %w", name, err)
		}
	}

	if err := c.Database.Validate(false); err != nil {
		return err
	}
	if err := c.Auth.Validate(); err != nil {
		return err
	}
	if err := c.Authz.Validate(); err != nil {
		return err
	}

	return nil
}

// ListenAddr 返回形如 "0.0.0.0:3000" 的监听地址。
func (c *Config) ListenAddr() string {
	return fmt.Sprintf("%s:%d", c.Server.Address, c.Server.Port)
}

func applyDefaults(cfg *Config) {
	if cfg.Service.Name == "" {
		cfg.Service.Name = "bkenv-saas"
	}
	if cfg.Server.Address == "" {
		cfg.Server.Address = defaultServerAddress
	}
	if cfg.Server.Port == 0 {
		cfg.Server.Port = defaultServerPort
	}
	if cfg.Server.ReadTimeout <= 0 {
		cfg.Server.ReadTimeout = defaultReadTimeout
	}
	if cfg.Server.WriteTimeout <= 0 {
		cfg.Server.WriteTimeout = defaultWriteTimeout
	}
	if cfg.Server.IdleTimeout <= 0 {
		cfg.Server.IdleTimeout = defaultIdleTimeout
	}
	if cfg.Server.ShutdownTimeout <= 0 {
		cfg.Server.ShutdownTimeout = defaultShutdownTimeout
	}
	if cfg.Static.Dir == "" {
		cfg.Static.Dir = defaultStaticDir
	}
	if cfg.Static.IndexFile == "" {
		cfg.Static.IndexFile = defaultStaticIndexFile
	}
	if cfg.Upstream.Bkenv.Mode == "" {
		cfg.Upstream.Bkenv.Mode = UpstreamModeDirect
	}
	if cfg.Upstream.Bkenv.Endpoint == "" {
		cfg.Upstream.Bkenv.Endpoint = defaultBkenvEndpoint
	}
	if cfg.Upstream.Bkenv.Timeout <= 0 {
		cfg.Upstream.Bkenv.Timeout = defaultUpstreamTimeout
	}
	if cfg.Upstream.Bkenv.FlushInterval == 0 {
		cfg.Upstream.Bkenv.FlushInterval = defaultProxyFlushInterval
	}
	if cfg.Upstream.Services == nil {
		cfg.Upstream.Services = map[string]ExternalServiceConfig{}
	}
	if cfg.Database.Port == 0 {
		cfg.Database.Port = defaultDBPort
	}
	if cfg.Database.Charset == "" {
		cfg.Database.Charset = defaultDBCharset
	}
	if cfg.Database.MaxIdleConns == 0 {
		cfg.Database.MaxIdleConns = defaultDBMaxIdleConns
	}
	if cfg.Database.MaxOpenConns == 0 {
		cfg.Database.MaxOpenConns = defaultDBMaxOpenConns
	}
	if cfg.Database.ConnMaxLifetime <= 0 {
		cfg.Database.ConnMaxLifetime = defaultDBConnMaxLifetime
	}
	if cfg.Database.ConnectRetryInterval <= 0 {
		cfg.Database.ConnectRetryInterval = defaultDBConnectRetryInterval
	}
	if cfg.Database.PingTimeout <= 0 {
		cfg.Database.PingTimeout = defaultDBPingTimeout
	}
	if cfg.Auth.CSRFCookieName == "" {
		cfg.Auth.CSRFCookieName = defaultCSRFCookieName
	}
	if cfg.Auth.CSRFHeaderName == "" {
		cfg.Auth.CSRFHeaderName = defaultCSRFHeaderName
	}
	if cfg.Authz.CacheTTL == 0 {
		cfg.Authz.CacheTTL = defaultAuthzCacheTTL
	}
	if cfg.Log.Level == "" {
		cfg.Log.Level = "info"
	}
	if cfg.Log.Format == "" {
		cfg.Log.Format = "json"
	}
	if cfg.Log.Output == "" {
		cfg.Log.Output = "stdout"
	}
}

func applyEnvOverrides(cfg *Config) {
	if v := strings.TrimSpace(os.Getenv("SAAS_SERVER_ADDRESS")); v != "" {
		cfg.Server.Address = v
	}
	// 优先兼容蓝鲸 PaaS / 容器标准 PORT 环境变量，其次 SAAS_SERVER_PORT。
	if v := firstNonEmptyEnv("SAAS_SERVER_PORT", "PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.Server.Port = port
		}
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_STATIC_DIR")); v != "" {
		cfg.Static.Dir = v
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_BKENV_MODE")); v != "" {
		cfg.Upstream.Bkenv.Mode = v
	}
	if v := firstNonEmptyEnv("SAAS_BKENV_ENDPOINT", "BKENV_GATEWAY_URL"); v != "" {
		cfg.Upstream.Bkenv.Endpoint = v
	}
	if v := firstNonEmptyEnv("BKPAAS_APP_ID", "SAAS_APIGW_APP_CODE"); v != "" {
		cfg.Upstream.Bkenv.APIGW.AppCode = v
	}
	if v := firstNonEmptyEnv("BKPAAS_APP_SECRET", "SAAS_APIGW_APP_SECRET"); v != "" {
		cfg.Upstream.Bkenv.APIGW.AppSecret = v
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_APIGW_NAME")); v != "" {
		cfg.Upstream.Bkenv.APIGW.GatewayName = v
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_APIGW_STAGE")); v != "" {
		cfg.Upstream.Bkenv.APIGW.Stage = v
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_LOG_LEVEL")); v != "" {
		cfg.Log.Level = v
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_LOG_FORMAT")); v != "" {
		cfg.Log.Format = v
	}

	// 兼容现有 UI 容器环境变量，动态渲染至 /__env.js。
	if v, ok := os.LookupEnv("BK_API_URL"); ok {
		cfg.FrontendEnv.BKAPIURL = v
	}
	if v, ok := os.LookupEnv("BK_LOGIN_URL"); ok {
		cfg.FrontendEnv.BKLoginURL = v
	}
	if v, ok := os.LookupEnv("BK_LOGIN_CALLBACK_URL"); ok {
		cfg.FrontendEnv.BKLoginCallbackURL = v
	}
	if v, ok := os.LookupEnv("BK_ENABLE_LOGIN"); ok {
		cfg.FrontendEnv.BKEnableLogin = v
	}
	if v, ok := os.LookupEnv("BK_USER_WEB_URL"); ok {
		cfg.FrontendEnv.BKUserWebURL = v
	}

	applyDatabaseEnvOverrides(&cfg.Database)
	applyAuthEnvOverrides(&cfg.Auth, &cfg.Authz, cfg.FrontendEnv.BKLoginURL)
}

func applyAuthEnvOverrides(authCfg *AuthConfig, authzCfg *AuthzConfig, fallbackLoginURL string) {
	if v, ok := os.LookupEnv("SAAS_AUTH_ENABLED"); ok {
		if enabled, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			authCfg.Enabled = enabled
		}
	}
	if v, ok := os.LookupEnv("SAAS_AUTH_LOCAL_ROUTES"); ok {
		if localRoutes, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			authCfg.LocalRoutes = localRoutes
		}
	}
	if v := firstNonEmptyEnv("SAAS_LOGIN_HOST"); v != "" {
		authCfg.LoginHost = v
	} else if authCfg.LoginHost == "" && strings.TrimSpace(fallbackLoginURL) != "" {
		authCfg.LoginHost = strings.TrimSpace(fallbackLoginURL)
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_LOGIN_INNER_HOST")); v != "" {
		authCfg.LoginInnerHost = v
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_LOGIN_USER_INFO_PATH")); v != "" {
		authCfg.UserInfoPath = v
	}
	if v, ok := os.LookupEnv("SAAS_CSRF_ENABLED"); ok {
		if enabled, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			authCfg.CSRFEnabled = enabled
		}
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_CSRF_COOKIE_NAME")); v != "" {
		authCfg.CSRFCookieName = v
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_CSRF_HEADER_NAME")); v != "" {
		authCfg.CSRFHeaderName = v
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_AUTHZ_CACHE_TTL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			authzCfg.CacheTTL = d
		}
	}
}

func applyDatabaseEnvOverrides(db *DatabaseConfig) {
	// 优先读取 SAAS_DB_*，同时兼容蓝鲸开发者中心 MySQL 增强服务标准环境变量 MYSQL_*。
	if v := firstNonEmptyEnv("SAAS_DB_HOST", "MYSQL_HOST"); v != "" {
		db.Host = v
	}
	if v := firstNonEmptyEnv("SAAS_DB_PORT", "MYSQL_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			db.Port = port
		}
	}
	if v := firstNonEmptyEnv("SAAS_DB_USER", "MYSQL_USER"); v != "" {
		db.Username = v
	}
	if v := firstNonEmptyEnv("SAAS_DB_PASSWORD", "MYSQL_PASSWORD"); v != "" {
		db.Password = v
	}
	if v := firstNonEmptyEnv("SAAS_DB_NAME", "MYSQL_NAME", "MYSQL_DATABASE"); v != "" {
		db.Database = v
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_DB_CHARSET")); v != "" {
		db.Charset = v
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_DB_CONNECT_RETRIES")); v != "" {
		if retries, err := strconv.Atoi(v); err == nil {
			db.ConnectRetries = retries
		}
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_DB_CONNECT_RETRY_INTERVAL")); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			db.ConnectRetryInterval = d
		}
	}
	if v := strings.TrimSpace(os.Getenv("SAAS_DB_PING_TIMEOUT")); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			db.PingTimeout = d
		}
	}

	if v, ok := os.LookupEnv("SAAS_DB_ENABLED"); ok {
		if enabled, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			db.Enabled = enabled
		}
	} else if firstNonEmptyEnv("SAAS_DB_HOST", "MYSQL_HOST") != "" {
		// 注入了 MySQL 主机环境变量且未显式禁用时，自动启用独立数据库。
		db.Enabled = true
	}
}

func firstNonEmptyEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func validateHTTPURL(field, raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fmt.Errorf("%s must not be empty", field)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid %s %q: %w", field, raw, err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid %s %q: must be http or https URL with host", field, raw)
	}
	return nil
}
