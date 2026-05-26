// Package platformplugin implements the platform plugin for managing K8S resources.
package platformplugin

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"

	"github.com/Tencent/bk-env-governance/pkg/config"
)

// BCSConfig BCS API 配置
type BCSConfig struct {
	// GatewayHost BCS Gateway 地址，用于直连 K8s API
	GatewayHost string `mapstructure:"gateway_host"`
	// APIURL BCS API 地址，用于获取集群信息等
	APIURL string `mapstructure:"api_url"`
	// InsecureSkipVerify 是否跳过 TLS 证书校验（仅建议开发/排障环境使用）
	InsecureSkipVerify bool `mapstructure:"insecure_skip_verify"`
	// Token 认证 Token
	Token string `mapstructure:"token"`
	// Timeout HTTP 请求超时时间
	Timeout time.Duration `mapstructure:"timeout"`
	// QPS K8s 客户端 QPS 限制
	QPS float32 `mapstructure:"qps"`
	// Burst K8s 客户端 Burst 限制
	Burst int `mapstructure:"burst"`
}

// DBMConfig DBM API 公共配置 + 按组件类型分组的子配置。
type DBMConfig struct {
	// ── 公共字段 ──
	APIURL       string        `mapstructure:"api_url"`
	AppCode      string        `mapstructure:"app_code"`
	AppSecret    string        `mapstructure:"app_secret"`
	BkUsername   string        `mapstructure:"bk_username"`
	Timeout      time.Duration `mapstructure:"timeout"`
	PollInterval time.Duration `mapstructure:"poll_interval"`
	PollTimeout  time.Duration `mapstructure:"poll_timeout"`
	TicketHost   string        `mapstructure:"ticket_host"`

	// ── 按组件类型分组 ──
	MySQL DBMMySQLConfig `mapstructure:"mysql"`
	Redis DBMRedisConfig `mapstructure:"redis"`
	Kafka DBMKafkaConfig `mapstructure:"kafka"`
}

// DBMMySQLConfig MySQL 专属配置。
type DBMMySQLConfig struct {
	SpecPresets map[string]DBMSpecPreset `mapstructure:"spec_presets"`
	Defaults    DBMDefaults              `mapstructure:"defaults"`
}

// DBMRedisConfig Redis 专属配置。
type DBMRedisConfig struct {
	SpecPresets map[string]RedisSpecPreset `mapstructure:"spec_presets"`
	Defaults    RedisDefaults              `mapstructure:"defaults"`
}

// RedisSpecPreset 单个 Redis 规格预设，按部署模式拆分。
type RedisSpecPreset struct {
	MasterSlave map[string]any `mapstructure:"master_slave"`
	Cluster     map[string]any `mapstructure:"cluster"`
}

// RedisDefaults Redis 建单默认值。
type RedisDefaults struct {
	DBVersion              string `mapstructure:"db_version"`
	IPSource               string `mapstructure:"ip_source"`
	DisasterToleranceLevel string `mapstructure:"disaster_tolerance_level"`
	ProxyPort              int    `mapstructure:"proxy_port"`
	Port                   int    `mapstructure:"port"`
	IgnoreDuplication      bool   `mapstructure:"ignore_duplication"`
}

// DBMKafkaConfig Kafka 专属配置。
type DBMKafkaConfig struct {
	SpecPresets map[string]KafkaSpecPreset `mapstructure:"spec_presets"`
	Defaults    KafkaDefaults              `mapstructure:"defaults"`
}

// DBMSpecPreset 单个规格预设，按部署模式拆分。
type DBMSpecPreset struct {
	Single map[string]any `mapstructure:"single"`
	HA     map[string]any `mapstructure:"ha"`
}

// DBMDefaults MySQL 建单默认值。
type DBMDefaults struct {
	ClusterCount           int    `mapstructure:"cluster_count"`
	InstNum                int    `mapstructure:"inst_num"`
	Charset                string `mapstructure:"charset"`
	IPSource               string `mapstructure:"ip_source"`
	IgnoreDuplication      bool   `mapstructure:"ignore_duplication"`
	DisasterToleranceLevel string `mapstructure:"disaster_tolerance_level"`
	StartMySQLPortSingle   int    `mapstructure:"start_mysql_port_single"`
	StartMySQLPortHA       int    `mapstructure:"start_mysql_port_ha"`
	StartProxyPort         int    `mapstructure:"start_proxy_port"`
}

// KafkaSpecPreset 单个 Kafka 规格预设，包含 zookeeper 和 broker 的资源规格。
type KafkaSpecPreset struct {
	Zookeeper map[string]any `mapstructure:"zookeeper"`
	Broker    map[string]any `mapstructure:"broker"`
}

// KafkaDefaults Kafka 建单默认值。
type KafkaDefaults struct {
	Port              int    `mapstructure:"port"`
	IPSource          string `mapstructure:"ip_source"`
	ReplicationNum    int    `mapstructure:"replication_num"`
	PartitionNum      int    `mapstructure:"partition_num"`
	RetentionHours    int    `mapstructure:"retention_hours"`
	RetentionBytes    int    `mapstructure:"retention_bytes"`
	NoSecurity        int    `mapstructure:"no_security"`
	IgnoreDuplication bool   `mapstructure:"ignore_duplication"`
}

// PluginManagerConfig 插件管理器配置
type PluginManagerConfig struct {
	Address           string        `mapstructure:"address"`
	HeartbeatInterval time.Duration `mapstructure:"heartbeat_interval"`
	RegisterOnStart   bool          `mapstructure:"register_on_start"`
	// EndpointOverride 注册时上报的 gRPC 地址，为空则用本机 IP:Port。
	// Docker/K8s 部署时建议设为服务名:端口（如 platform-plugin:8081），
	// 以便 plugin-server 可解析。
	EndpointOverride string `mapstructure:"endpoint_override"`
}

// ComponentServiceConfig 组件服务配置（用于模版自注册）
type ComponentServiceConfig struct {
	// Address component-service 的 gRPC 地址
	Address string `mapstructure:"address"`
	// SystemSpaceID 系统级公共空间 ID，模版注册到该空间
	SystemSpaceID string `mapstructure:"system_space_id"`
	// RegisterOnStart 是否在启动时自动注册组件模版
	RegisterOnStart bool `mapstructure:"register_on_start"`
	// Timeout 单次请求超时时间
	Timeout time.Duration `mapstructure:"timeout"`
	// MaxRetries 单个模版注册失败时的最大重试次数
	MaxRetries int `mapstructure:"max_retries"`
	// RetryInterval 重试间隔
	RetryInterval time.Duration `mapstructure:"retry_interval"`
}

// PluginInfoConfig 插件信息配置
type PluginInfoConfig struct {
	Name        string `mapstructure:"name"`
	DisplayName string `mapstructure:"display_name"`
	Description string `mapstructure:"description"`
	Type        string `mapstructure:"type"`
	Version     string `mapstructure:"version"`
}

// ZoneConfig GSLB Zone 配置
type ZoneConfig struct {
	Name       string `mapstructure:"name"`
	ID         int    `mapstructure:"id"`
	BaseDomain string `mapstructure:"base_domain"`
}

// GSLBServiceConfig GSLB 公网域名服务配置
type GSLBServiceConfig struct {
	APIURL          string        `mapstructure:"api_url"`
	SysId           int           `mapstructure:"sys_id"`
	DefaultProposer string        `mapstructure:"default_proposer"`
	DefaultIdcId    int           `mapstructure:"default_idc_id"` // CNAME 类型创建域名时使用的占位 IDC ID
	Timeout         time.Duration `mapstructure:"timeout"`
	Zones           []ZoneConfig  `mapstructure:"zones"`
}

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

// ComponentSwitchConfig 组件模板暴露开关配置。
type ComponentSwitchConfig struct {
	Enabled bool `mapstructure:"enabled"`
}

// ComponentSwitches 按 provider + component_type 组织的组件开关。
type ComponentSwitches map[string]map[string]ComponentSwitchConfig

// Config Custom 插件配置
type Config struct {
	Service          config.ServiceInfo     `mapstructure:"service"`
	Server           config.ServerConfig    `mapstructure:"server"`
	BCS              BCSConfig              `mapstructure:"bcs"`
	UDNS             UDNSServiceConfig      `mapstructure:"udns"`
	HCM              config.HCMConfig       `mapstructure:"hcm" yaml:"hcm"`
	GSLB             GSLBServiceConfig      `mapstructure:"gslb"`
	DBM              DBMConfig              `mapstructure:"dbm"`
	Components       ComponentSwitches      `mapstructure:"components"`
	PluginManager    PluginManagerConfig    `mapstructure:"plugin_manager"`
	Plugin           PluginInfoConfig       `mapstructure:"plugin"`
	ComponentService ComponentServiceConfig `mapstructure:"component_service"`
	Database         config.DatabaseConfig  `mapstructure:"database"`
	Log              config.LogConfig       `mapstructure:"log"`
	Trace            config.TraceConfig     `mapstructure:"trace"`
}

// GetGRPCAddress 返回 gRPC 服务地址
func (c *Config) GetGRPCAddress() string {
	return fmt.Sprintf("%s:%d", c.Server.GRPC.Address, c.Server.GRPC.Port)
}

// IsComponentEnabled 返回指定 provider + component_type 是否显式开启。
// 未配置的组件默认视为关闭。
func (c *Config) IsComponentEnabled(provider, componentType string) bool {
	if c == nil {
		return false
	}
	providerItems, ok := c.Components[provider]
	if !ok {
		return false
	}
	componentCfg, ok := providerItems[componentType]
	if !ok {
		return false
	}
	return componentCfg.Enabled
}

// setDefaults 设置 Custom 插件默认配置
func setDefaults(v *viper.Viper) {
	// Service defaults
	v.SetDefault("service.name", "bk-env-governance.platform-plugin")
	v.SetDefault("service.version", "v1.0.0")

	// Server defaults
	v.SetDefault("server.grpc.address", "0.0.0.0")
	v.SetDefault("server.grpc.port", 9090)
	v.SetDefault("server.grpc.client_dial_timeout", "5s")
	v.SetDefault("server.grpc.client_timeout", "30s")
	v.SetDefault("server.http.address", "0.0.0.0")
	v.SetDefault("server.http.port", 8080)
	v.SetDefault("server.http.metric_port", 8082)

	// BCS defaults
	v.SetDefault("bcs.timeout", "30s")
	v.SetDefault("bcs.qps", 100)
	v.SetDefault("bcs.burst", 100)
	v.SetDefault("bcs.insecure_skip_verify", false)

	// UDNS defaults
	v.SetDefault("udns.timeout", "30s")
	// DBM defaults
	v.SetDefault("dbm.timeout", "30s")
	v.SetDefault("dbm.poll_interval", "10s")
	v.SetDefault("dbm.poll_timeout", "1800s")
	v.SetDefault("dbm.ticket_host", "https://tickets.example.com")

	// DBM MySQL defaults
	v.SetDefault("dbm.mysql.defaults.cluster_count", 1)
	v.SetDefault("dbm.mysql.defaults.inst_num", 1)
	v.SetDefault("dbm.mysql.defaults.charset", "utf8mb4")
	v.SetDefault("dbm.mysql.defaults.ip_source", "resource_pool")
	v.SetDefault("dbm.mysql.defaults.ignore_duplication", false)
	v.SetDefault("dbm.mysql.defaults.disaster_tolerance_level", "NONE")
	v.SetDefault("dbm.mysql.defaults.start_mysql_port_single", 20000)
	v.SetDefault("dbm.mysql.defaults.start_mysql_port_ha", 30000)
	v.SetDefault("dbm.mysql.defaults.start_proxy_port", 50000)

	// DBM Kafka defaults
	v.SetDefault("dbm.kafka.defaults.port", 9200)
	v.SetDefault("dbm.kafka.defaults.ip_source", "resource_pool")
	v.SetDefault("dbm.kafka.defaults.replication_num", 2)
	v.SetDefault("dbm.kafka.defaults.partition_num", 4)
	v.SetDefault("dbm.kafka.defaults.retention_hours", 168)
	v.SetDefault("dbm.kafka.defaults.retention_bytes", -1)
	v.SetDefault("dbm.kafka.defaults.no_security", 0)
	v.SetDefault("dbm.kafka.defaults.ignore_duplication", false)

	// GSLB defaults
	v.SetDefault("gslb.timeout", "60s")

	// Plugin Manager defaults
	v.SetDefault("plugin_manager.heartbeat_interval", "30s")
	v.SetDefault("plugin_manager.register_on_start", true)

	// Component Service defaults
	v.SetDefault("component_service.address", "")
	v.SetDefault("component_service.system_space_id", "-")
	v.SetDefault("component_service.register_on_start", true)
	v.SetDefault("component_service.timeout", "30s")
	v.SetDefault("component_service.max_retries", 6)
	v.SetDefault("component_service.retry_interval", "15s")

	// Plugin info defaults
	v.SetDefault("plugin.name", "platform-plugin")
	v.SetDefault("plugin.display_name", "Custom Plugin")
	v.SetDefault("plugin.description", "管理 K8S 资源（Namespace/Etcd/MySQL）的 Custom 类型插件")
	v.SetDefault("plugin.type", "custom")
	v.SetDefault("plugin.version", "v1.0.0")

	// Log defaults
	v.SetDefault("log.level", "info")
	v.SetDefault("log.format", "json")
	v.SetDefault("log.output", "stdout")
	v.SetDefault("log.enable_caller", true)
	v.SetDefault("log.enable_stacktrace", false)

	// Trace defaults
	v.SetDefault("trace.enabled", false)
}

// LoadConfig 加载 Custom 插件配置
func LoadConfig(configPath string) (*Config, error) {
	v := viper.New()
	v.SetConfigFile(configPath)
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))

	setDefaults(v)

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// 验证必要配置
	if err := validateConfig(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// validateConfig 验证配置
func validateConfig(cfg *Config) error {
	if cfg.BCS.GatewayHost == "" {
		return fmt.Errorf("bcs.gateway_host is required")
	}
	if cfg.BCS.APIURL == "" {
		return fmt.Errorf("bcs.api_url is required")
	}
	if cfg.BCS.Token == "" {
		return fmt.Errorf("bcs.token is required")
	}
	return nil
}
