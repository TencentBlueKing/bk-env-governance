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
	// Edition 部署版本：te（内部版）或 ce（社区版）。仅内部版支持新建 BCS 项目。
	Edition string `mapstructure:"edition" yaml:"edition"`
}

const (
	// EditionCE 社区版。
	EditionCE = "ce"
	// EditionTE 内部版。
	EditionTE = "te"
)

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
	BaseConfig   `mapstructure:",squash" yaml:",inline"`
	BkRepo       BkRepoConfig       `mapstructure:"bkrepo" yaml:"bkrepo"`
	SandboxFiles SandboxFilesConfig `mapstructure:"sandbox_files" yaml:"sandbox_files"`
	// Deprecated: use service discovery.
	Endpoints []GatewayEndpoint `mapstructure:"endpoints" yaml:"endpoints,omitempty"`
	// ServiceNames stores the gateway service-name mapping used by discovery.
	ServiceNames map[string]string `mapstructure:"service_names" yaml:"service_names,omitempty"`
	Login        LoginConfig       `mapstructure:"login" yaml:"login"`
	Cors         CorsConfig        `mapstructure:"cors" yaml:"cors"`
	JWT          JWTConfig         `mapstructure:"jwt" yaml:"jwt"`
	ApigwJWT     ApigwJWTConfig    `mapstructure:"apigw_jwt" yaml:"apigw_jwt"`
}

// SandboxFilesE2BConfig 沙箱文件浏览器的 E2B 数据面接入配置。
type SandboxFilesE2BConfig struct {
	APIURL     string `mapstructure:"api_url" yaml:"api_url"`
	SandboxURL string `mapstructure:"sandbox_url" yaml:"sandbox_url"`
	APIKey     string `mapstructure:"api_key" yaml:"api_key"`
}

// Enabled 三项均已配置时视为启用 E2B 通道。
func (c SandboxFilesE2BConfig) Enabled() bool {
	return strings.TrimSpace(c.APIURL) != "" &&
		strings.TrimSpace(c.SandboxURL) != "" &&
		strings.TrimSpace(c.APIKey) != ""
}

// SandboxFilesConfig 指定文件浏览器接入沙箱数据面的配置（经 E2B/envd 通道）。
// 后续如扩展多集群路由，可在此结构体下按集群名称补充覆盖项。
type SandboxFilesConfig struct {
	E2B SandboxFilesE2BConfig `mapstructure:"e2b" yaml:"e2b"`
}

// ExtAPIConfig 出网调用配置。url_tmpl 与凭证由各 APIGW 客户端共用。
type ExtAPIConfig struct {
	BkAPIGW BkAPIGWConfig      `mapstructure:"bk_apigw" yaml:"bk_apigw"`
	BKCC    ExtAPIGatewayStage `mapstructure:"bkcc" yaml:"bkcc"`
	BCS     ExtAPIGatewayStage `mapstructure:"bcs" yaml:"bcs"`
	BKCI    ExtAPIGatewayStage `mapstructure:"bkci" yaml:"bkci"`
	BKSops  ExtAPIGatewayStage `mapstructure:"bksops" yaml:"bksops"`
	// JOB 作业平台（jobv3-cloud）网关覆盖，binary-app 的 cvm 载体使用
	JOB ExtAPIGatewayStage `mapstructure:"job" yaml:"job"`
	// TOF 组织架构（ESB compapi）。Endpoint 为空时 te 新建省略组织字段。
	TOF TOFConfig `mapstructure:"tof" yaml:"tof"`
	// TxCMDB 二级业务与运营产品。未配置时 te 新建省略产品字段。
	TxCMDB TxCMDBConfig `mapstructure:"txcmdb" yaml:"txcmdb"`
	// IAM 权限中心。system_id 与 bcs_system_id 均必填。
	IAM IAMConfig `mapstructure:"iam" yaml:"iam"`
}

// ExtAPIGatewayStage 单个 APIGW 网关的覆盖配置。各字段为空表示未配置，沿用 BkAPIGW 对应值。
type ExtAPIGatewayStage struct {
	Stage string `mapstructure:"stage" yaml:"stage"`
	// AppCode / AppSecret 须成对配置，仅配一个时不覆盖。
	AppCode   string `mapstructure:"app_code" yaml:"app_code"`
	AppSecret string `mapstructure:"app_secret" yaml:"app_secret"`
}

// IAMConfig 本平台与 BCS 在权限中心的系统 ID。
type IAMConfig struct {
	// Stage 该网关的 stage。空值表示未配置，未配置时使用 BkAPIGW.Stage。
	Stage string `mapstructure:"stage" yaml:"stage"`
	// SystemID 本平台 upsert_system 使用的系统 ID。
	SystemID string `mapstructure:"system_id" yaml:"system_id"`
	// BCSSystemID BCS 在权限中心的系统 ID，渲染内建项目授权 scope。
	BCSSystemID string `mapstructure:"bcs_system_id" yaml:"bcs_system_id"`
	// ProviderHost 权限中心回调本平台的可达地址，写入 provider_config.host；iam-migrate 必填。
	// SDK 用 html/template 渲染，值里不要带 & < >。
	ProviderHost string `mapstructure:"provider_host" yaml:"provider_host"`
}

// TOFConfig 企业组织架构 ESB 地址。应用凭证复用 bk_apigw.app_code / app_secret。
type TOFConfig struct {
	Endpoint string `mapstructure:"endpoint" yaml:"endpoint"`
}

// TxCMDBConfig 腾讯 CMDB 签名客户端。
type TxCMDBConfig struct {
	BaseURL string `mapstructure:"base_url" yaml:"base_url"`
	AppID   string `mapstructure:"app_id" yaml:"app_id"`
	AppKey  string `mapstructure:"app_key" yaml:"app_key"`
}

// BkAPIGWConfig 蓝鲸 APIGW 地址模板与应用凭证。url_tmpl 与凭证由 BCS / 蓝盾 / CC / IAM 共用。
type BkAPIGWConfig struct {
	// URLTmpl Jinja 模板，变量 apiName 与 stage。
	// 形如 http://bkapi.example.com/api/{{ apiName }}/{{ stage }}
	// 或 http://{{ apiName }}.example.com/{{ stage }}
	URLTmpl string `mapstructure:"url_tmpl" yaml:"url_tmpl"`
	// Stage 网关环境，对应 APIGW_ENVIRONMENT，默认 prod。
	Stage     string `mapstructure:"stage" yaml:"stage"`
	AppCode   string `mapstructure:"app_code" yaml:"app_code"`
	AppSecret string `mapstructure:"app_secret" yaml:"app_secret"`
}

// WithStage 在 stage 非空时覆盖 Stage，返回修改后的副本。
func (c BkAPIGWConfig) WithStage(stage string) BkAPIGWConfig {
	if stage != "" {
		c.Stage = stage
	}
	return c
}

// WithGateway 按单个网关的覆盖配置合并 stage 与应用凭证，返回修改后的副本。
func (c BkAPIGWConfig) WithGateway(gw ExtAPIGatewayStage) BkAPIGWConfig {
	c = c.WithStage(gw.Stage)
	if gw.AppCode != "" && gw.AppSecret != "" {
		c.AppCode, c.AppSecret = gw.AppCode, gw.AppSecret
	}
	return c
}

// EnvironmentServerConfig represents environment-server configuration
type EnvironmentServerConfig struct {
	BaseConfig `mapstructure:",squash" yaml:",inline"`
	Database   DatabaseConfig  `mapstructure:"database" yaml:"database"`
	SpaceAuth  SpaceAuthConfig `mapstructure:"space_auth" yaml:"space_auth"`
	Encrypt    EncryptConfig   `mapstructure:"encrypt" yaml:"encrypt"`
	ExtAPI     ExtAPIConfig    `mapstructure:"extapi" yaml:"extapi"`
	// UserToken 托管用户 access_token（auth_api），供需要用户态的网关调用
	UserToken UserTokenConfig `mapstructure:"user_token" yaml:"user_token"`
}

// EncryptConfig controls credential encryption.
// Empty/simple algorithm uses SimpleEncryption; SM4/AES-GCM/Normal use encryptv2.
// Key is the only secret material: Sm4Conf.Key / AesGcmConf.Key / NormalConf.PriKey.
// IV/Nonce are never configured — encryptv2 generates a random value per encrypt
// and prepends it to the ciphertext (avoids deterministic ciphertext under a fixed IV).
type EncryptConfig struct {
	Algorithm string `mapstructure:"algorithm" yaml:"algorithm"`
	Key       string `mapstructure:"key" yaml:"key"`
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
	// Encrypt 策略 x-secret 字段解密配置，须与 environment-server 一致
	Encrypt EncryptConfig `mapstructure:"encrypt" yaml:"encrypt"`
	// SpaceAuth 空间级权限配置（含全局管理员名单）
	SpaceAuth SpaceAuthConfig `mapstructure:"space_auth" yaml:"space_auth"`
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

// BKSopsConfig 蓝鲸标准运维(bksops) 开放接口配置（APIGW 网关）。
// 网关鉴权所需的操作人（bk_username）由调用方在运行时按真实用户传入，不在此处配置默认值。
type BKSopsConfig struct {
	// APIURL APIGW 网关地址，形如 https://bkapi.example.com/api/bk-sops/prod
	APIURL    string        `mapstructure:"api_url" yaml:"api_url"`
	AppCode   string        `mapstructure:"app_code" yaml:"app_code"`
	AppSecret string        `mapstructure:"app_secret" yaml:"app_secret"`
	Timeout   time.Duration `mapstructure:"timeout" yaml:"timeout"`
	// CreateTaskQPS 创建任务接口的进程内令牌桶速率，用于规避 bksops 资源策略限流。
	// <=0 时取默认值 2。
	CreateTaskQPS float64 `mapstructure:"create_task_qps" yaml:"create_task_qps"`
}

// BkRepoConfig bkrepo 只读访问配置。
type BkRepoConfig struct {
	APIURL             string        `mapstructure:"api_url" yaml:"api_url"`
	Username           string        `mapstructure:"username" yaml:"username"`
	Token              string        `mapstructure:"token" yaml:"token"`
	InsecureSkipVerify bool          `mapstructure:"insecure_skip_verify" yaml:"insecure_skip_verify"`
	Timeout            time.Duration `mapstructure:"timeout" yaml:"timeout"`
}

// TcaplusSchemaSourceConfig Tcaplus 表结构来源配置。
type TcaplusSchemaSourceConfig struct {
	Project           string        `mapstructure:"project" yaml:"project"`
	Repo              string        `mapstructure:"repo" yaml:"repo"`
	TopPrefix         string        `mapstructure:"top_prefix" yaml:"top_prefix"`
	SegmentPattern    string        `mapstructure:"segment_pattern" yaml:"segment_pattern"`
	AllowedExtensions []string      `mapstructure:"allowed_extensions" yaml:"allowed_extensions"`
	MaxPackageSize    int64         `mapstructure:"max_package_size" yaml:"max_package_size"`
	MaxFileCount      int           `mapstructure:"max_file_count" yaml:"max_file_count"`
	MaxSingleFileSize int64         `mapstructure:"max_single_file_size" yaml:"max_single_file_size"`
	DownloadTimeout   time.Duration `mapstructure:"download_timeout" yaml:"download_timeout"`
}

// TcaplusOMSAccessConfig Tcaplus OMS 网关基础连接配置（plugin-server 只需要查询集群列表，不需要事务相关配置）。
type TcaplusOMSAccessConfig struct {
	APIURL    string        `mapstructure:"api_url" yaml:"api_url"`
	SecretID  string        `mapstructure:"secret_id" yaml:"secret_id"`
	SecretKey string        `mapstructure:"secret_key" yaml:"secret_key"`
	Timeout   time.Duration `mapstructure:"timeout" yaml:"timeout"`
}

// TcaplusConfig Tcaplus 资源查询配置。
type TcaplusConfig struct {
	SchemaSource TcaplusSchemaSourceConfig `mapstructure:"schema_source" yaml:"schema_source"`
	OMS          TcaplusOMSAccessConfig    `mapstructure:"oms" yaml:"oms"`
}

// PluginServerConfig represents plugin-server configuration
type PluginServerConfig struct {
	BaseConfig `mapstructure:",squash" yaml:",inline"`
	Database   DatabaseConfig `mapstructure:"database" yaml:"database"`
	HCM        HCMConfig      `mapstructure:"hcm" yaml:"hcm"`
	CMDB       CMDBConfig     `mapstructure:"cmdb" yaml:"cmdb"`
	BKCMDB     BKCMDBConfig   `mapstructure:"bk_cmdb" yaml:"bk_cmdb"`
	BkRepo     BkRepoConfig   `mapstructure:"bkrepo" yaml:"bkrepo"`
	Tcaplus    TcaplusConfig  `mapstructure:"tcaplus" yaml:"tcaplus"`
	BKSops     BKSopsConfig   `mapstructure:"bksops" yaml:"bksops"`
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

	// Credential encrypt defaults (algorithm 为空串时，使用 SimpleEncryption)
	v.SetDefault("encrypt.algorithm", "")
	v.SetDefault("encrypt.key", "")

	v.SetDefault("extapi.bk_apigw.stage", "prod")

	setUserTokenDefaults(v)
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

// EnvSrv 是当前进程的 environment-server 配置，由 LoadEnvironmentServerConfig 写入。
// 稳定且进程内唯一的配置项（如 extapi.iam.bcs_system_id）由业务包直接读取，
// 不再逐层经 Option 传递；随请求变化或测试需替换的依赖仍走构造注入。
var EnvSrv *EnvironmentServerConfig

// LoadEnvironmentServerConfig loads environment-server configuration
func LoadEnvironmentServerConfig(configPath string) (*EnvironmentServerConfig, error) {
	cfg, err := Load[EnvironmentServerConfig](configPath)
	if err != nil {
		return nil, err
	}

	edition, err := NormalizeEdition(cfg.Edition)
	if err != nil {
		return nil, err
	}
	cfg.Edition = edition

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

	if err := validateUserToken(cfg); err != nil {
		return nil, err
	}

	EnvSrv = cfg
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

// NormalizeEdition 校验并规范化 edition：空视为 ce，仅允许 te/ce。
func NormalizeEdition(raw string) (string, error) {
	switch v := strings.ToLower(raw); v {
	case "", EditionCE:
		return EditionCE, nil
	case EditionTE:
		return EditionTE, nil
	default:
		return "", fmt.Errorf("config: edition must be %q or %q, got %q", EditionTE, EditionCE, raw)
	}
}

// IsTE 是否内部版。
func IsTE(edition string) bool {
	return strings.EqualFold(edition, EditionTE)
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
