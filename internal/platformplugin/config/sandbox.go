package config

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	pkgconfig "github.com/Tencent/bk-env-governance/pkg/config"
)

// 沙箱底层固定常量。
const (
	SandboxRuntime          = "cube"
	SandboxStorageClass     = "cbs"
	SandboxNetworkMode      = "direct-cni"
	SandboxDiskReserveRatio = 0.1
	SandboxMaxReplicas      = 20

	// SandboxPodNetwork 实例使用 VPC 弹性网卡（route-eni）分配可达内网 IP，避免回退至集群桥接网络 tke-bridge。
	SandboxPodNetwork = "tke-route-eni"
	// SandboxIPClaimDeletePolicy 默认保留 ENI IP Claim，确保扩盘/改规格等原地重启场景 IP 不变。
	SandboxIPClaimDeletePolicy = "Never"
	SandboxNodeSelectorKey     = "advanced.bkbcs.tencent.com/cube-enabled"
	SandboxNodeSelectorValue   = "true"

	SandboxDeliveryScope   = "project"
	SandboxDeliverySource  = "business"
	SandboxDeliveryTimeout = 30 * time.Minute

	// WebConsole 会话与空闲超时默认值与硬上限（分钟）。
	DefaultWebConsoleSessionTimeoutMinutes  int64 = 5
	MaxWebConsoleSessionTimeoutMinutes      int64 = 15
	DefaultWebConsoleConnIdleTimeoutMinutes int64 = 30
	MaxWebConsoleConnIdleTimeoutMinutes     int64 = 120
)

// SandboxCommand 沙箱主容器默认启动命令：guest 内以 /sbin/init 作为 1 号进程。
var SandboxCommand = []string{"/sbin/init"}

// SandboxNFSMountOptions 静态 NFS PV 默认挂载参数（CFS 推荐的 NFS v3 参数）。
var SandboxNFSMountOptions = []string{"vers=3", "nolock", "proto=tcp", "noresvport"}

// SandboxConfig 沙箱（PVM）资源层配置：平台管理员在此登记可用的沙箱集群与标准交付参数。
//
// 集群与命名空间仅在平台服务端配置与插件内部使用，不在组件 InputSchema 或 OutputValues 中对用户暴露。
type SandboxConfig struct {
	Clusters []SandboxClusterConfig `mapstructure:"clusters" yaml:"clusters"`
	// Delivery 沙箱标准交付配置，登记集群时必须提供。
	Delivery SandboxDeliveryConfig `mapstructure:"delivery" yaml:"delivery"`
	// WebConsole 沙箱实例 WebConsole 直连配置（可选；未启用时拒绝打开终端）。
	WebConsole SandboxWebConsoleConfig `mapstructure:"webconsole" yaml:"webconsole"`
}

// SandboxClusterConfig 单个沙箱集群的登记信息（仅服务端内部使用，不对用户暴露）。
type SandboxClusterConfig struct {
	// Name 平台内集群标识
	Name string `mapstructure:"name" yaml:"name"`
	// ClusterID BCS 集群 ID，经 BCS 网关获取 K8s 客户端
	ClusterID string `mapstructure:"cluster_id" yaml:"cluster_id"`
	// ProjectID BCS 项目 ID 或 Code，调用 BCS WebConsole Portal 接口时作为路径参数
	ProjectID string `mapstructure:"project_id" yaml:"project_id"`
	// Namespace 仅兼容旧配置，实际命名空间统一按空间派生。
	Namespace string `mapstructure:"namespace" yaml:"namespace"`
	// Default 新沙箱落在默认集群；登记多个集群时必须且只能有一个默认集群
	Default bool `mapstructure:"default" yaml:"default"`
	// E2B 集群 E2B 接入；全部为空表示未接入，沙箱载体上的二进制应用不可执行
	E2B SandboxE2BConfig `mapstructure:"e2b" yaml:"e2b"`
}

// SandboxWebConsoleConfig 沙箱实例对接现网 BCS WebConsole OpenAPI 的服务端配置。
// 凭证与超时均锁定在服务端，不向前端暴露。
type SandboxWebConsoleConfig struct {
	// Enabled 是否启用沙箱实例 WebConsole 直连。
	Enabled bool `mapstructure:"enabled" yaml:"enabled"`
	// APIURL 可选，显式指定网关根地址（含 stage，如 https://bcs-api-gateway.apigw.example.com/prod）；
	// 留空时默认复用 extapi.bk_apigw（apiName="bcs-api-gateway"）与 stage。
	APIURL string `mapstructure:"api_url" yaml:"api_url"`
	// Stage 可选，未配置 APIURL 时覆盖 extapi.bcs / extapi.bk_apigw 的 stage（默认 prod）。
	Stage string `mapstructure:"stage" yaml:"stage"`
	// AppCode / AppSecret 可选，成对配置时覆盖 extapi.bcs / extapi.bk_apigw 的应用凭证。
	AppCode   string `mapstructure:"app_code" yaml:"app_code"`
	AppSecret string `mapstructure:"app_secret" yaml:"app_secret"`
	// SessionTimeoutMinutes Portal session_id 换票有效期（分钟，默认 5，硬上限 15）。
	SessionTimeoutMinutes int64 `mapstructure:"session_timeout_minutes" yaml:"session_timeout_minutes"`
	// ConnIdleTimeoutMinutes 终端空闲断开时长（分钟，默认 30，硬上限 120）。
	ConnIdleTimeoutMinutes int64 `mapstructure:"conn_idle_timeout_minutes" yaml:"conn_idle_timeout_minutes"`
	// DefaultCommand 可选，默认留空交由 BCS WebConsole 默认进入 shell。
	DefaultCommand string `mapstructure:"default_command" yaml:"default_command"`
	// AllowedURLHosts 可选，限制上游返回的 web_console_url 域名白名单，防止开放重定向。
	AllowedURLHosts []string `mapstructure:"allowed_url_hosts" yaml:"allowed_url_hosts"`
}

// SandboxWebConsoleGateway 按公共网关、BCS、WebConsole 的顺序合并配置，供校验和客户端共用。
func (c *Config) SandboxWebConsoleGateway() pkgconfig.BkAPIGWConfig {
	w := c.Sandbox.WebConsole
	gw := c.ExtAPI.BkAPIGW.WithGateway(c.ExtAPI.BCS).WithGateway(pkgconfig.ExtAPIGatewayStage{
		Stage: w.Stage, AppCode: w.AppCode, AppSecret: w.AppSecret,
	})
	if w.APIURL != "" {
		gw.URLTmpl = w.APIURL
	}
	return gw
}

func (w *SandboxWebConsoleConfig) normalize() {
	w.APIURL = strings.TrimRight(strings.TrimSpace(w.APIURL), "/")
	w.Stage = strings.TrimSpace(w.Stage)
	w.AppCode = strings.TrimSpace(w.AppCode)
	w.AppSecret = strings.TrimSpace(w.AppSecret)
	w.DefaultCommand = strings.TrimSpace(w.DefaultCommand)
	if w.SessionTimeoutMinutes <= 0 {
		w.SessionTimeoutMinutes = DefaultWebConsoleSessionTimeoutMinutes
	}
	if w.ConnIdleTimeoutMinutes <= 0 {
		w.ConnIdleTimeoutMinutes = DefaultWebConsoleConnIdleTimeoutMinutes
	}
	if len(w.AllowedURLHosts) > 0 {
		cleaned := make([]string, 0, len(w.AllowedURLHosts))
		for _, host := range w.AllowedURLHosts {
			h := strings.ToLower(strings.TrimSpace(host))
			if h != "" {
				cleaned = append(cleaned, h)
			}
		}
		w.AllowedURLHosts = cleaned
	}
}

func (w SandboxWebConsoleConfig) validate() error {
	if (w.AppCode == "") != (w.AppSecret == "") {
		return fmt.Errorf("sandbox.webconsole 的 app_code 与 app_secret 需成对配置或同时留空")
	}
	if w.SessionTimeoutMinutes < 1 || w.SessionTimeoutMinutes > MaxWebConsoleSessionTimeoutMinutes {
		return fmt.Errorf("sandbox.webconsole.session_timeout_minutes 须在 1~%d 分钟范围内",
			MaxWebConsoleSessionTimeoutMinutes)
	}
	if w.ConnIdleTimeoutMinutes < 1 || w.ConnIdleTimeoutMinutes > MaxWebConsoleConnIdleTimeoutMinutes {
		return fmt.Errorf("sandbox.webconsole.conn_idle_timeout_minutes 须在 1~%d 分钟范围内",
			MaxWebConsoleConnIdleTimeoutMinutes)
	}
	if !w.Enabled {
		return nil
	}
	if w.APIURL != "" {
		u, err := url.Parse(w.APIURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("sandbox.webconsole.api_url 必须为合法的 http/https 地址")
		}
	}
	return nil
}

// SandboxE2BConfig 沙箱集群的 E2B 接入配置：一把平台级 API Key 授权全部沙箱命名空间。
type SandboxE2BConfig struct {
	// APIURL 控制面地址（E2B_API_URL）
	APIURL string `mapstructure:"api_url" yaml:"api_url"`
	// SandboxURL 数据面地址（E2B_SANDBOX_URL）
	SandboxURL string `mapstructure:"sandbox_url" yaml:"sandbox_url"`
	// APIKey 平台级 API Key（E2B_API_KEY）
	APIKey string `mapstructure:"api_key" yaml:"api_key"`
}

// Enabled 三项均已配置时视为已接入 E2B。
func (c SandboxE2BConfig) Enabled() bool {
	return c.APIURL != "" && c.SandboxURL != "" && c.APIKey != ""
}

func (c *SandboxE2BConfig) normalize() {
	c.APIURL = strings.TrimSpace(c.APIURL)
	c.SandboxURL = strings.TrimSpace(c.SandboxURL)
	c.APIKey = strings.TrimSpace(c.APIKey)
}

func (c SandboxE2BConfig) validate(prefix string) error {
	if c.APIURL == "" && c.SandboxURL == "" && c.APIKey == "" {
		return nil
	}
	if c.Enabled() {
		return nil
	}
	return fmt.Errorf("%s.e2b 的 api_url、sandbox_url、api_key 需同时配置或同时留空", prefix)
}

// SandboxDeliveryConfig 模板执行定位与资产归属由平台维护，不进入组件表单。
type SandboxDeliveryConfig struct {
	TemplateID              string `mapstructure:"template_id" yaml:"template_id"`
	TemplateScopeID         string `mapstructure:"template_scope_id" yaml:"template_scope_id"`
	BusinessLevel3ID        int64  `mapstructure:"business_level3_id" yaml:"business_level3_id"`
	MaintenanceDepartmentID int    `mapstructure:"maintenance_department_id" yaml:"maintenance_department_id"`

	// InitialPassword 沙箱镜像固定初始密码，仅用于首次 SSH 安装；标准运维流程随后会重置为随机密码。
	InitialPassword string `mapstructure:"initial_password" yaml:"initial_password"`
	// OSName / OSKernelVersion 沙箱镜像的系统信息，登记内部 CMDB 资产时使用。
	OSName          string `mapstructure:"os_name" yaml:"os_name"`
	OSKernelVersion string `mapstructure:"os_kernel_version" yaml:"os_kernel_version"`
}

func (d *SandboxDeliveryConfig) normalize() {
	if d.TemplateID == "" {
		d.TemplateID = "80337"
	}
	if d.TemplateScopeID == "" {
		d.TemplateScopeID = "5001454"
	}
}

func (d SandboxDeliveryConfig) validate() error {
	if d.BusinessLevel3ID <= 0 || d.MaintenanceDepartmentID <= 0 {
		return fmt.Errorf("delivery 三级业务与维护部门必须配置")
	}
	if d.InitialPassword == "" || d.OSName == "" || d.OSKernelVersion == "" {
		return fmt.Errorf("delivery 须配置 initial_password、os_name 与 os_kernel_version")
	}
	return nil
}

// Normalize 补齐沙箱集群配置默认值（就地修改）。
func (c *SandboxConfig) Normalize() {
	for i := range c.Clusters {
		c.Clusters[i].normalize()
	}
	c.Delivery.normalize()
	c.WebConsole.normalize()
}

func (c *SandboxClusterConfig) normalize() {
	c.Name = strings.TrimSpace(c.Name)
	c.ClusterID = strings.TrimSpace(c.ClusterID)
	c.ProjectID = strings.TrimSpace(c.ProjectID)
	c.Namespace = strings.TrimSpace(c.Namespace)
	c.E2B.normalize()
}

// Validate 校验沙箱集群配置；需在 Normalize 之后调用。
func (c *SandboxConfig) Validate() error {
	if err := c.WebConsole.validate(); err != nil {
		return err
	}
	if len(c.Clusters) == 0 {
		return nil
	}
	names := make(map[string]struct{}, len(c.Clusters))
	defaults := 0
	for i := range c.Clusters {
		cluster := &c.Clusters[i]
		if err := cluster.validate(i); err != nil {
			return err
		}
		if c.WebConsole.Enabled && cluster.ProjectID == "" {
			return fmt.Errorf("sandbox.clusters[%d].project_id is required when sandbox.webconsole.enabled is true", i)
		}
		if _, dup := names[cluster.Name]; dup {
			return fmt.Errorf("sandbox.clusters[%d].name %q 重复", i, cluster.Name)
		}
		names[cluster.Name] = struct{}{}
		if cluster.Default {
			defaults++
		}
	}
	if defaults > 1 {
		return fmt.Errorf("sandbox.clusters 最多只能有一个 default 集群，当前 %d 个", defaults)
	}
	// 用户不选择集群，沙箱一律落在默认集群；登记多个集群时必须指明默认集群
	if len(c.Clusters) > 1 && defaults == 0 {
		return fmt.Errorf("sandbox.clusters 登记了 %d 个集群，必须将其中一个设为 default", len(c.Clusters))
	}
	return c.Delivery.validate()
}

func (c *SandboxClusterConfig) validate(index int) error {
	prefix := fmt.Sprintf("sandbox.clusters[%d]", index)
	if c.Name == "" {
		return fmt.Errorf("%s.name is required", prefix)
	}
	if c.ClusterID == "" {
		return fmt.Errorf("%s.cluster_id is required", prefix)
	}
	return c.E2B.validate(prefix)
}

// FindCluster 按平台内集群名查找；name 为空时返回默认集群（未设置默认且仅登记一个集群时返回该集群）。
func (c *SandboxConfig) FindCluster(name string) (*SandboxClusterConfig, error) {
	name = strings.TrimSpace(name)
	if len(c.Clusters) == 0 {
		return nil, fmt.Errorf("平台未登记任何沙箱集群（sandbox.clusters 为空）")
	}
	if name != "" {
		for i := range c.Clusters {
			if c.Clusters[i].Name == name {
				return &c.Clusters[i], nil
			}
		}
		return nil, fmt.Errorf("沙箱集群 %q 未在平台配置中登记", name)
	}
	for i := range c.Clusters {
		if c.Clusters[i].Default {
			return &c.Clusters[i], nil
		}
	}
	if len(c.Clusters) == 1 {
		return &c.Clusters[0], nil
	}
	return nil, fmt.Errorf("平台登记了多个沙箱集群但未设置默认集群，请联系平台管理员在 sandbox.clusters 中设置 default")
}
