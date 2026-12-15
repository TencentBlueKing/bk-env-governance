package config

import (
	"time"

	"github.com/spf13/viper"

	redisdbmplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/redisdbm"
)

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
	ES    DBMESConfig    `mapstructure:"es"`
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
	MasterSlave redisdbmplugin.ModeSpec `mapstructure:"master_slave"`
	Cluster     redisdbmplugin.ModeSpec `mapstructure:"cluster"`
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
// 已取消 kafka.spec_presets：用户通过扁平字段指定 ZK/Broker 规格。
type DBMKafkaConfig struct {
	Defaults KafkaDefaults `mapstructure:"defaults"`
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
	// ZookeeperCount ZK 节点数，由平台配置强制注入，不暴露给用户。
	ZookeeperCount int `mapstructure:"zookeeper_count"`
}

// DBMESConfig ES 专属配置。
type DBMESConfig struct {
	SpecPresets map[string]ESSpecPreset `mapstructure:"spec_presets"`
	Defaults    ESDefaults              `mapstructure:"defaults"`
}

// ESSpecPreset 单个 ES 规格预设，按节点角色组织资源规格。
type ESSpecPreset struct {
	Name        string         `mapstructure:"name"`
	Description string         `mapstructure:"description"`
	Master      map[string]any `mapstructure:"master"`
	Hot         map[string]any `mapstructure:"hot"`
	Cold        map[string]any `mapstructure:"cold"`
	Client      map[string]any `mapstructure:"client"`
}

// ESDefaults ES 建单默认值。
type ESDefaults struct {
	HTTPPort          int    `mapstructure:"http_port"`
	IPSource          string `mapstructure:"ip_source"`
	IgnoreDuplication bool   `mapstructure:"ignore_duplication"`
}

func setDBMDefaults(v *viper.Viper) {
	v.SetDefault("dbm.timeout", "30s")
	v.SetDefault("dbm.poll_interval", "10s")
	v.SetDefault("dbm.poll_timeout", "1800s")
	v.SetDefault("dbm.ticket_host", "https://dbm.example.com")

	v.SetDefault("dbm.mysql.defaults.cluster_count", 1)
	v.SetDefault("dbm.mysql.defaults.inst_num", 1)
	v.SetDefault("dbm.mysql.defaults.charset", "utf8mb4")
	v.SetDefault("dbm.mysql.defaults.ip_source", "resource_pool")
	v.SetDefault("dbm.mysql.defaults.ignore_duplication", false)
	v.SetDefault("dbm.mysql.defaults.disaster_tolerance_level", "NONE")
	v.SetDefault("dbm.mysql.defaults.start_mysql_port_single", 20000)
	v.SetDefault("dbm.mysql.defaults.start_mysql_port_ha", 30000)
	v.SetDefault("dbm.mysql.defaults.start_proxy_port", 50000)

	v.SetDefault("dbm.redis.defaults.port", 30000)
	v.SetDefault("dbm.kafka.defaults.port", 9200)
	v.SetDefault("dbm.kafka.defaults.ip_source", "resource_pool")
	v.SetDefault("dbm.kafka.defaults.replication_num", 2)
	v.SetDefault("dbm.kafka.defaults.partition_num", 4)
	v.SetDefault("dbm.kafka.defaults.retention_hours", 168)
	v.SetDefault("dbm.kafka.defaults.retention_bytes", -1)
	v.SetDefault("dbm.kafka.defaults.no_security", 0)
	v.SetDefault("dbm.kafka.defaults.ignore_duplication", false)
	v.SetDefault("dbm.kafka.defaults.zookeeper_count", 3)

	v.SetDefault("dbm.es.defaults.http_port", 9200)
	v.SetDefault("dbm.es.defaults.ip_source", "resource_pool")
	v.SetDefault("dbm.es.defaults.ignore_duplication", false)
}
