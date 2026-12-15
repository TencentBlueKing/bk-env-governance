// Package config 定义 platform-plugin 与平台的接入配置（不包括各个资源组件的配置）。
//
//   - plugin / plugin_manager：本进程在 plugin-manager 的身份与注册、心跳
//   - environment_server：environment-server 服务 gRPC 地址
//   - component_service：组件模版自注册行为（超时、重试、开关空间等）
//   - components：按 provider + component_type 控制哪些模板对外暴露
package config

import (
	"time"

	"github.com/spf13/viper"
)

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

// EnvironmentServerConfig environment-server 服务 gRPC 地址。
// 该进程内嵌 component-service、credential-service、space-service 等，共享同一 gRPC 端口。
type EnvironmentServerConfig struct {
	Address string `mapstructure:"address"`
}

// ComponentServiceConfig 组件模版自注册行为配置。
type ComponentServiceConfig struct {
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

	// Address 待废弃，建议使用 environment_server.address；仅作向后兼容 fallback。
	Address string `mapstructure:"address"`
}

// PluginInfoConfig 插件信息配置
type PluginInfoConfig struct {
	Name        string `mapstructure:"name"`
	DisplayName string `mapstructure:"display_name"`
	Description string `mapstructure:"description"`
	Type        string `mapstructure:"type"`
	Version     string `mapstructure:"version"`
}

// ComponentSwitchConfig 组件模板暴露开关配置。
type ComponentSwitchConfig struct {
	Enabled bool `mapstructure:"enabled"`
}

// ComponentSwitches 按 provider + component_type 组织的组件开关。
type ComponentSwitches map[string]map[string]ComponentSwitchConfig

func setPluginDefaults(v *viper.Viper) {
	v.SetDefault("plugin_manager.heartbeat_interval", "30s")
	v.SetDefault("plugin_manager.register_on_start", true)

	v.SetDefault("environment_server.address", "")
	v.SetDefault("component_service.address", "")
	v.SetDefault("component_service.system_space_id", "-")
	v.SetDefault("component_service.register_on_start", true)
	v.SetDefault("component_service.timeout", "30s")
	v.SetDefault("component_service.max_retries", 6)
	v.SetDefault("component_service.retry_interval", "15s")

	v.SetDefault("plugin.name", "platform-plugin")
	v.SetDefault("plugin.display_name", "Custom Plugin")
	v.SetDefault("plugin.description", "管理 K8S 资源（Namespace/Etcd/MySQL）的 Custom 类型插件")
	v.SetDefault("plugin.type", "custom")
	v.SetDefault("plugin.version", "v1.0.0")
}
