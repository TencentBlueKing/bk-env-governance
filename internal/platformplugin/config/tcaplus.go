package config

import (
	"time"

	"github.com/spf13/viper"
)

// TcaplusConfig Tcaplus 插件配置。
type TcaplusConfig struct {
	OMS          TcaplusOMSConfig          `mapstructure:"oms"`
	SchemaSource TcaplusSchemaSourceConfig `mapstructure:"schema_source"`
	Defaults     TcaplusDefaultsConfig     `mapstructure:"defaults"`
}

// TcaplusOMSConfig Tcaplus OMS 网关配置。
// OMS 密钥按 App 授权，不在平台配置；签名密钥取自组件选择的空间级 generic 凭证。
type TcaplusOMSConfig struct {
	APIURL  string            `mapstructure:"api_url"`
	Timeout time.Duration     `mapstructure:"timeout"`
	Poll    TcaplusPollConfig `mapstructure:"poll"`
}

// TcaplusPollConfig Tcaplus 异步事务配置。
// 事务轮询节奏与超时由任务层统一负责，插件只保留重建成功后到清档之间的等待时长。
type TcaplusPollConfig struct {
	PostRebuildWait time.Duration `mapstructure:"post_rebuild_wait"`
}

// TcaplusSchemaSourceConfig Tcaplus 表结构来源配置。
type TcaplusSchemaSourceConfig struct {
	Backend           string        `mapstructure:"backend"`
	Project           string        `mapstructure:"project"`
	Repo              string        `mapstructure:"repo"`
	TopPrefix         string        `mapstructure:"top_prefix"`
	SegmentPattern    string        `mapstructure:"segment_pattern"`
	AllowedExtensions []string      `mapstructure:"allowed_extensions"`
	MaxPackageSize    int64         `mapstructure:"max_package_size"`
	MaxFileCount      int           `mapstructure:"max_file_count"`
	MaxSingleFileSize int64         `mapstructure:"max_single_file_size"`
	DownloadTimeout   time.Duration `mapstructure:"download_timeout"`
	RuntimeDir        string        `mapstructure:"runtime_dir"`
}

// TcaplusDefaultsConfig Tcaplus 输入默认值配置。
type TcaplusDefaultsConfig struct {
	KeepData bool `mapstructure:"keep_data"`
}

func setTcaplusDefaults(v *viper.Viper) {
	v.SetDefault("tcaplus.oms.timeout", "30s")
	v.SetDefault("tcaplus.oms.poll.post_rebuild_wait", "180s")
	v.SetDefault("tcaplus.schema_source.backend", "bkrepo")
	v.SetDefault("tcaplus.schema_source.project", "bkenv")
	v.SetDefault("tcaplus.schema_source.repo", "custom")
	v.SetDefault("tcaplus.schema_source.top_prefix", "tcaplus")
	v.SetDefault("tcaplus.schema_source.segment_pattern", "^[a-zA-Z0-9._-]{1,64}$")
	v.SetDefault("tcaplus.schema_source.allowed_extensions", []string{".tgz", ".tar.gz", ".zip"})
	v.SetDefault("tcaplus.schema_source.max_package_size", 52428800)
	v.SetDefault("tcaplus.schema_source.max_file_count", 1000)
	v.SetDefault("tcaplus.schema_source.max_single_file_size", 5242880)
	v.SetDefault("tcaplus.schema_source.download_timeout", "60s")
	v.SetDefault("tcaplus.schema_source.runtime_dir", "/var/lib/bkenv/runtime")
	v.SetDefault("tcaplus.defaults.keep_data", true)
}
