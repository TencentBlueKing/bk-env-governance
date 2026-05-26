// Package config provides configuration management using Viper.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// ServerTLS represents server TLS settings
type ServerTLS struct {
	CertFile string `mapstructure:"cert_file"`
	KeyFile  string `mapstructure:"key_file"`
	CAFile   string `mapstructure:"ca_file"`
}

// ClientTLS represents client TLS settings
type ClientTLS struct {
	CertFile string `mapstructure:"cert_file"`
	KeyFile  string `mapstructure:"key_file"`
	CAFile   string `mapstructure:"ca_file"`
}

// HTTPConfig represents HTTP server settings
type HTTPConfig struct {
	Address    string    `mapstructure:"address"`
	Port       uint      `mapstructure:"port"`
	MetricPort uint      `mapstructure:"metric_port"`
	ServerTLS  ServerTLS `mapstructure:"server_tls"`
	ClientTLS  ClientTLS `mapstructure:"client_tls"`
}

// GRPCConfig represents gRPC server settings
type GRPCConfig struct {
	Address           string        `mapstructure:"address"`
	Port              uint          `mapstructure:"port"`
	ClientDialTimeout time.Duration `mapstructure:"client_dial_timeout"`
	ClientTimeout     time.Duration `mapstructure:"client_timeout"`
	ServerTLS         ServerTLS     `mapstructure:"server_tls"`
	ClientTLS         ClientTLS     `mapstructure:"client_tls"`
}

// ServerConfig represents server settings
type ServerConfig struct {
	HTTP HTTPConfig `mapstructure:"http"`
	GRPC GRPCConfig `mapstructure:"grpc"`
}

// DatabaseConfig represents database settings
type DatabaseConfig struct {
	Driver          string        `mapstructure:"driver"`
	Host            string        `mapstructure:"host"`
	Port            int           `mapstructure:"port"`
	Username        string        `mapstructure:"username"`
	Password        string        `mapstructure:"password"`
	Database        string        `mapstructure:"database"`
	Charset         string        `mapstructure:"charset"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns"`
	MaxOpenConns    int           `mapstructure:"max_open_conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
}

// DSN returns the database connection string
func (d *DatabaseConfig) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=%s&parseTime=True&loc=Local",
		d.Username,
		d.Password,
		d.Host,
		d.Port,
		d.Database,
		d.Charset,
	)
}

// LogConfig represents logging settings
type LogConfig struct {
	Level            string `mapstructure:"level"`
	Format           string `mapstructure:"format"`
	Output           string `mapstructure:"output"`
	EnableCaller     bool   `mapstructure:"enable_caller"`
	EnableStacktrace bool   `mapstructure:"enable_stacktrace"`
}

// TraceConfig represents tracing settings
type TraceConfig struct {
	Enabled  bool   `mapstructure:"enabled"`
	Endpoint string `mapstructure:"endpoint"`
	Token    string `mapstructure:"token"`
}

// LoginConfig represents login settings
type LoginConfig struct {
	Enabled      bool     `mapstructure:"enabled"`
	Host         string   `mapstructure:"host"`
	InnerHost    string   `mapstructure:"inner_host"`
	UserInfoPath string   `mapstructure:"user_info_path"`
	AppCode      string   `mapstructure:"app_code"`
	AppSecret    string   `mapstructure:"app_secret"`
	PublicPaths  []string `mapstructure:"public_paths"`
}

// JWTConfig represents JWT authentication settings
type JWTConfig struct {
	Enabled       bool          `mapstructure:"enabled"`
	SecretKey     string        `mapstructure:"secret_key"`
	Issuer        string        `mapstructure:"issuer"`
	AccessExpiry  time.Duration `mapstructure:"access_expiry"`
	RefreshExpiry time.Duration `mapstructure:"refresh_expiry"`
}

// CorsConfig represents CORS settings
type CorsConfig struct {
	Enabled        bool     `mapstructure:"enabled"`
	AllowedOrigins []string `mapstructure:"allowed_origins"`
	AllowedMethods []string `mapstructure:"allowed_methods"`
	AllowedHeaders []string `mapstructure:"allowed_headers"`
	ExposedHeaders []string `mapstructure:"exposed_headers"`
	AllowCreds     bool     `mapstructure:"allow_credentials"`
	MaxAge         int      `mapstructure:"max_age"`
}

// EtcdConfig represents etcd settings
type EtcdConfig struct {
	Endpoints   []string      `mapstructure:"endpoints"`
	DialTimeout time.Duration `mapstructure:"dial_timeout"`
	Username    string        `mapstructure:"username"`
	Password    string        `mapstructure:"password"`
	ClientTLS   ClientTLS     `mapstructure:"client_tls"`
}

// RegistryConfig represents service registry settings
type RegistryConfig struct {
	Type string     `mapstructure:"type"`
	Etcd EtcdConfig `mapstructure:"etcd"`
}

// HCMConfig bk-hcm API 网关配置（共享，可被多个服务使用）
type HCMConfig struct {
	APIURL     string        `mapstructure:"api_url"`
	AppCode    string        `mapstructure:"app_code"`
	AppSecret  string        `mapstructure:"app_secret"`
	BkUsername string        `mapstructure:"bk_username"`
	AccountID  string        `mapstructure:"account_id"`
	Vendor     string        `mapstructure:"vendor"`
	Timeout    time.Duration `mapstructure:"timeout"`
}

// SpaceAuthConfig represents space creation auth settings.
type SpaceAuthConfig struct {
	BypassBusinessRoleCheck bool     `mapstructure:"bypass_business_role_check" yaml:"bypass_business_role_check"`
	GlobalAdminUserIDs      []string `mapstructure:"global_admin_user_ids" yaml:"global_admin_user_ids"`
}

// ServiceInfo represents service metadata
type ServiceInfo struct {
	Name    string `mapstructure:"name" yaml:"name"`
	Version string `mapstructure:"version" yaml:"version"`
}

// BaseConfig represents the base application configuration
type BaseConfig struct {
	Service  ServiceInfo    `mapstructure:"service"`
	Server   ServerConfig   `mapstructure:"server"`
	Registry RegistryConfig `mapstructure:"registry"`
	Log      LogConfig      `mapstructure:"log"`
	Trace    TraceConfig    `mapstructure:"trace"`
}

// GatewayEndpoint represents a backend service endpoint for gateway (deprecated, use service discovery)
type GatewayEndpoint struct {
	Name    string `mapstructure:"name"`
	Address string `mapstructure:"address"`
}

// ApigwJWTConfig represents Blueking API Gateway JWT authentication settings.
// The gateway forwards X-Bkapi-JWT (RS512-signed) after verifying X-Bkapi-Authorization.
// Copy the public key PEM from the gateway console "API 公钥" page.
type ApigwJWTConfig struct {
	Enabled bool `mapstructure:"enabled" yaml:"enabled"`

	// PublicKeyPEM is the RSA public key in PEM format from the gateway console.
	// Multi-line PEM is supported via YAML block scalar.
	PublicKeyPEM string `mapstructure:"public_key_pem" yaml:"public_key_pem"`

	// Issuer is the expected "iss" claim value (default: "APIGW").
	Issuer string `mapstructure:"issuer" yaml:"issuer"`

	// UserIDFromApigw selects which JWT user field maps to the internal user ID.
	// Supported values: "username" (default), "bk_username".
	// Must match the primary key stored in the member table.
	UserIDFromApigw string `mapstructure:"user_id_from_apigw" yaml:"user_id_from_apigw"`
}

// GatewayConfig represents gateway-specific configuration
type GatewayConfig struct {
	BaseConfig `mapstructure:",squash" yaml:",inline"`
	// Deprecated: use service discovery.
	Endpoints []GatewayEndpoint `mapstructure:"endpoints" yaml:"endpoints,omitempty"`
	// ServiceNames stores the gateway service-name mapping used by discovery.
	ServiceNames map[string]string `mapstructure:"service_names" yaml:"service_names,omitempty"`
	Login        LoginConfig       `mapstructure:"login" yaml:"login"`
	Cors         CorsConfig        `mapstructure:"cors" yaml:"cors"`
	JWT          JWTConfig         `mapstructure:"jwt" yaml:"jwt"`
	ApigwJWT     ApigwJWTConfig    `mapstructure:"apigw_jwt" yaml:"apigw_jwt"`
}

// EnvironmentServerConfig represents environment-server configuration
type EnvironmentServerConfig struct {
	BaseConfig `mapstructure:",squash" yaml:",inline"`
	Database   DatabaseConfig  `mapstructure:"database" yaml:"database"`
	SpaceAuth  SpaceAuthConfig `mapstructure:"space_auth" yaml:"space_auth"`
}

// PluginClientConfig 配置 task-server 使用的 plugin 客户端（便于 e2e 使用 mock）
type PluginClientConfig struct {
	// Mode: "etcd" 通过 etcd 发现 plugin-server；
	// "mock" 使用内存 Mock，不发起真实 gRPC 调用（e2e 常用）。
	Mode string `mapstructure:"mode" yaml:"mode"`
	// Target 仅 mode=etcd 时有效；空则使用默认服务名解析
	Target string `mapstructure:"target" yaml:"target"`
	// Timeout 仅 mode=etcd 时有效，请求超时
	Timeout time.Duration `mapstructure:"timeout" yaml:"timeout"`
}

// TaskServerConfig represents task-server configuration
type TaskServerConfig struct {
	BaseConfig   `mapstructure:",squash" yaml:",inline"`
	Database     DatabaseConfig     `mapstructure:"database" yaml:"database"`
	PluginClient PluginClientConfig `mapstructure:"plugin_client" yaml:"plugin_client"`
}

// AuditServerConfig represents audit-server configuration
type AuditServerConfig struct {
	BaseConfig `mapstructure:",squash" yaml:",inline"`
	Database   DatabaseConfig `mapstructure:"database" yaml:"database"`
}

// CMDBConfig CMDB 统一查询平台
type CMDBConfig struct {
	APIURL  string        `mapstructure:"api_url" yaml:"api_url"`
	AppID   string        `mapstructure:"app_id" yaml:"app_id"`
	AppKey  string        `mapstructure:"app_key" yaml:"app_key"`
	Timeout time.Duration `mapstructure:"timeout" yaml:"timeout"`
}

// BKCMDBConfig 蓝鲸 CMDB 开放接口配置。
type BKCMDBConfig struct {
	APIURL            string        `mapstructure:"api_url" yaml:"api_url"`
	AppCode           string        `mapstructure:"app_code" yaml:"app_code"`
	AppSecret         string        `mapstructure:"app_secret" yaml:"app_secret"`
	BkUsername        string        `mapstructure:"bk_username" yaml:"bk_username"`
	BkSupplierAccount string        `mapstructure:"bk_supplier_account" yaml:"bk_supplier_account"`
	Timeout           time.Duration `mapstructure:"timeout" yaml:"timeout"`
}

// PluginServerConfig represents plugin-server configuration
type PluginServerConfig struct {
	BaseConfig `mapstructure:",squash" yaml:",inline"`
	Database   DatabaseConfig `mapstructure:"database" yaml:"database"`
	HCM        HCMConfig      `mapstructure:"hcm" yaml:"hcm"`
	CMDB       CMDBConfig     `mapstructure:"cmdb" yaml:"cmdb"`
	BKCMDB     BKCMDBConfig   `mapstructure:"bk_cmdb" yaml:"bk_cmdb"`
}

// setDefaults sets default configuration values
func setDefaults(v *viper.Viper) {
	// Service defaults
	v.SetDefault("service.name", "bk-env-governance")
	v.SetDefault("service.version", "v1.0.0")

	// Server defaults
	v.SetDefault("server.grpc.address", "0.0.0.0")
	v.SetDefault("server.grpc.port", 9000)
	v.SetDefault("server.grpc.client_dial_timeout", "5s")
	v.SetDefault("server.grpc.client_timeout", "30s")
	v.SetDefault("server.http.address", "0.0.0.0")
	v.SetDefault("server.http.port", 8080)
	v.SetDefault("server.http.metric_port", 8081)

	// Registry defaults
	v.SetDefault("registry.type", "etcd")
	v.SetDefault("registry.etcd.endpoints", []string{"localhost:2379"})
	v.SetDefault("registry.etcd.dial_timeout", "5s")

	// Log defaults
	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "json")
	v.SetDefault("log.output", "stdout")
	v.SetDefault("log.enable_caller", true)
	v.SetDefault("log.enable_stacktrace", false)

	// Trace defaults
	v.SetDefault("trace.enabled", false)

	// Login defaults
	v.SetDefault("login.enabled", false)
	v.SetDefault("login.user_info_path", "/user/is_login/")
	v.SetDefault("login.public_paths", []string{
		"/health",
		"/api/v1/auth/loginUrl",
		"/api/v1/auth/logout",
		"/api/v1/auth/token/refresh",
	})

	// JWT defaults
	v.SetDefault("jwt.enabled", false)
	v.SetDefault("jwt.issuer", "bk-env-governance")
	v.SetDefault("jwt.access_expiry", "2h")
	v.SetDefault("jwt.refresh_expiry", "168h")

	// Apigw JWT defaults
	v.SetDefault("apigw_jwt.enabled", false)
	v.SetDefault("apigw_jwt.issuer", "APIGW")
	v.SetDefault("apigw_jwt.user_id_from_apigw", "username")

	// CORS defaults
	v.SetDefault("cors.enabled", false)
	v.SetDefault("cors.allowed_origins", []string{"*"})
	v.SetDefault("cors.allowed_methods", []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"})
	v.SetDefault("cors.allowed_headers", []string{
		"Origin",
		"Content-Type",
		"Accept",
		"Authorization",
		"X-User-Id",
		"X-Requested-With",
	})
	v.SetDefault("cors.exposed_headers", []string{})
	v.SetDefault("cors.allow_credentials", false)
	v.SetDefault("cors.max_age", 86400)

	// Database defaults
	v.SetDefault("database.driver", "mysql")
	v.SetDefault("database.port", 3306)
	v.SetDefault("database.charset", "utf8mb4")
	v.SetDefault("database.max_idle_conns", 10)
	v.SetDefault("database.max_open_conns", 100)
	v.SetDefault("database.conn_max_lifetime", "1h")

	// Plugin client (task-server): etcd = 通过 etcd 发现；mock = 使用 MockClient（e2e 可配）
	v.SetDefault("plugin_client.mode", "etcd")
	v.SetDefault("plugin_client.timeout", "30s")

	// Space auth defaults
	v.SetDefault("space_auth.bypass_business_role_check", false)
	v.SetDefault("space_auth.global_admin_user_ids", []string{})
}

// Load loads configuration from file and environment variables
func Load[T any](configPath string) (*T, error) {
	v := viper.New()
	v.SetConfigFile(configPath)
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	setDefaults(v)

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg T
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &cfg, nil
}

// LoadBaseConfig loads base configuration
func LoadBaseConfig(configPath string) (*BaseConfig, error) {
	return Load[BaseConfig](configPath)
}

// LoadGatewayConfig loads gateway configuration
func LoadGatewayConfig(configPath string) (*GatewayConfig, error) {
	return Load[GatewayConfig](configPath)
}

// LoadEnvironmentServerConfig loads environment-server configuration
func LoadEnvironmentServerConfig(configPath string) (*EnvironmentServerConfig, error) {
	cfg, err := Load[EnvironmentServerConfig](configPath)
	if err != nil {
		return nil, err
	}
	if raw := strings.TrimSpace(os.Getenv("SPACE_AUTH_GLOBAL_ADMIN_USER_IDS")); raw != "" {
		parts := strings.Split(raw, ",")
		userIDs := make([]string, 0, len(parts))
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			userIDs = append(userIDs, part)
		}
		cfg.SpaceAuth.GlobalAdminUserIDs = userIDs
	}
	return cfg, nil
}

// LoadTaskServerConfig loads task-server configuration
func LoadTaskServerConfig(configPath string) (*TaskServerConfig, error) {
	return Load[TaskServerConfig](configPath)
}

// LoadAuditServerConfig loads audit-server configuration
func LoadAuditServerConfig(configPath string) (*AuditServerConfig, error) {
	return Load[AuditServerConfig](configPath)
}

// LoadPluginServerConfig loads plugin-server configuration
func LoadPluginServerConfig(configPath string) (*PluginServerConfig, error) {
	return Load[PluginServerConfig](configPath)
}

// GetGRPCAddress returns the full gRPC address string
func (c *BaseConfig) GetGRPCAddress() string {
	return fmt.Sprintf("%s:%d", c.Server.GRPC.Address, c.Server.GRPC.Port)
}

// GetHTTPAddress returns the full HTTP address string
func (c *BaseConfig) GetHTTPAddress() string {
	return fmt.Sprintf("%s:%d", c.Server.HTTP.Address, c.Server.HTTP.Port)
}

// GetMetricAddress returns the full metric address string
func (c *BaseConfig) GetMetricAddress() string {
	return fmt.Sprintf("%s:%d", c.Server.HTTP.Address, c.Server.HTTP.MetricPort)
}
