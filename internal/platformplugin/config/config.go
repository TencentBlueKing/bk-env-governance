// Package config holds platform-plugin service configuration.
package config

import (
	"fmt"

	pkgconfig "github.com/Tencent/bk-env-governance/pkg/config"
)

// Config Custom 插件配置
type Config struct {
	Service pkgconfig.ServiceInfo  `mapstructure:"service"`
	Server  pkgconfig.ServerConfig `mapstructure:"server"`
	BCS     BCSConfig              `mapstructure:"bcs"`
	ExtAPI  pkgconfig.ExtAPIConfig `mapstructure:"extapi"`
	BkRepo  BkRepoConfig           `mapstructure:"bkrepo"`
	UDNS    UDNSServiceConfig      `mapstructure:"udns"`
	HCM     pkgconfig.HCMConfig    `mapstructure:"hcm" yaml:"hcm"`
	GSLB    GSLBServiceConfig      `mapstructure:"gslb"`
	Rainbow RainbowConfig          `mapstructure:"rainbow"`
	DBM     DBMConfig              `mapstructure:"dbm"`
	Tcaplus TcaplusConfig          `mapstructure:"tcaplus"`
	// Sandbox 沙箱（PVM）资源层集群登记
	Sandbox SandboxConfig `mapstructure:"sandbox"`
	// BinaryApp 二进制应用插件（JOB / E2B 执行通道）
	BinaryApp     BinaryAppConfig     `mapstructure:"binary_app"`
	Components    ComponentSwitches   `mapstructure:"components"`
	PluginManager PluginManagerConfig `mapstructure:"plugin_manager"`
	Plugin        PluginInfoConfig    `mapstructure:"plugin"`
	// EnvironmentServer environment-server 服务 gRPC 地址。
	EnvironmentServer EnvironmentServerConfig `mapstructure:"environment_server"`
	// ComponentService 组件模版自注册（registrar）行为配置：目标空间、启动开关、超时与重试等。
	ComponentService ComponentServiceConfig   `mapstructure:"component_service"`
	Database         pkgconfig.DatabaseConfig `mapstructure:"database"`
	Log              pkgconfig.LogConfig      `mapstructure:"log"`
	Trace            pkgconfig.TraceConfig    `mapstructure:"trace"`
}

// GetGRPCAddress 返回 gRPC 服务地址
func (c *Config) GetGRPCAddress() string {
	return fmt.Sprintf("%s:%d", c.Server.GRPC.Address, c.Server.GRPC.Port)
}

// EnvironmentServerGRPCAddress 返回 platform-plugin 访问 environment-server 的 gRPC 地址。
// 目前，environment-server 已内嵌 component-service、credential-service 等服务，因此统一地址配置。
// 优先 environment_server.address，兼容旧版 component_service.address。
func (c *Config) EnvironmentServerGRPCAddress() string {
	if c == nil {
		return ""
	}
	if c.EnvironmentServer.Address != "" {
		return c.EnvironmentServer.Address
	}
	return c.ComponentService.Address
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
