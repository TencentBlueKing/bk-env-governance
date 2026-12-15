// Package types provides type definitions for the platform plugin.
//
// 本插件是 platform 类型插件，作为 plugin-manager 的扩展插件运行。
// 管理以下资源对象：
//   - Cluster: BCS 集群资源（导入已有集群）
//   - Namespace: K8S 原生命名空间资源
//   - MySQL: 依托 K8S 集群的 Percona XtraDB Cluster CR 资源
package types

import pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"

// ComponentType 组件类型常量
type ComponentType string

const (
	// ComponentTypeCluster BCS 集群资源（导入已有集群）
	ComponentTypeCluster ComponentType = "cluster"
	// ComponentTypeNamespace K8S Namespace 组件
	ComponentTypeNamespace ComponentType = "namespace"
	// ComponentTypeEtcd Etcd 集群组件（基于 K8S StatefulSet）
	ComponentTypeEtcd ComponentType = "etcd"
	// ComponentTypeMySQL MySQL 组件（基于 Percona XtraDB Cluster Operator）
	ComponentTypeMySQL ComponentType = "mysql"
	// ComponentTypeHelmRelease Helm Release 组件（基于 BCS Helm Manager）
	ComponentTypeHelmRelease ComponentType = "helm_release"
	// ComponentTypeUDNS UDNS 域名组件（基于 UDNS OpenAPI）
	ComponentTypeUDNS ComponentType = "udns"
	// ComponentTypeCLB 腾讯云负载均衡组件（基于 bk-hcm）
	ComponentTypeCLB ComponentType = "clb"
	// ComponentTypeCOS 腾讯云对象存储组件（基于 bk-hcm，同步接口）
	ComponentTypeCOS ComponentType = "cos"
	// ComponentTypeGSLB GSLB 公网域名组件（基于 GSLB HTTP API）
	ComponentTypeGSLB ComponentType = "gslb"
	// ComponentTypeRedis Redis 组件（基于蓝鲸 DBM）
	ComponentTypeRedis ComponentType = "redis"
	// ComponentTypeKafka Kafka 组件（基于蓝鲸 DBM）
	ComponentTypeKafka ComponentType = "kafka"
	// ComponentTypeCVM 腾讯云虚拟机组件（基于 bk-hcm，异步工单模式）
	ComponentTypeCVM ComponentType = "cvm"
	// ComponentTypeTargetGroup CLB 目标组组件（基于 bk-hcm）
	ComponentTypeTargetGroup ComponentType = "target_group"
	// ComponentTypeListener CLB 监听器组件（基于 bk-hcm）
	ComponentTypeListener ComponentType = "listener"
	// ComponentTypeTcaplus Tcaplus 区表组件（基于 bkrepo 表结构包与 Tcaplus OMS）
	ComponentTypeTcaplus ComponentType = "tcaplus"
	// ComponentTypeSandbox 沙箱（PVM MicroVM）组件（基于 BCS SandboxInstance CRD）
	ComponentTypeSandbox ComponentType = "sandbox"
	// ComponentTypeBinaryApp 二进制应用组件（部署在 cvm / sandbox 载体上）
	ComponentTypeBinaryApp ComponentType = "binary_app"
)

// SupportedComponents 支持的组件列表
var SupportedComponents = []ComponentType{
	ComponentTypeCluster,
	ComponentTypeNamespace,
	ComponentTypeEtcd,
	ComponentTypeMySQL,
	ComponentTypeHelmRelease,
	ComponentTypeUDNS,
	ComponentTypeCLB,
	ComponentTypeCOS,
	ComponentTypeGSLB,
	ComponentTypeRedis,
	ComponentTypeKafka,
	ComponentTypeES,
	ComponentTypeCVM,
	ComponentTypeTargetGroup,
	ComponentTypeListener,
	ComponentTypeTcaplus,
	ComponentTypeRainbowApp,
	ComponentTypeRainbowEnv,
	ComponentTypeMySQLAccount,
	ComponentTypeSandbox,
	ComponentTypeBinaryApp,
}

// ActionType 操作类型常量
type ActionType string

const (
	// ActionCreate 创建操作
	ActionCreate ActionType = "create"
	// ActionUpdate 更新操作
	ActionUpdate ActionType = "update"
	// ActionDelete 删除操作
	ActionDelete ActionType = "delete"
	// ActionGet 获取操作
	ActionGet ActionType = "get"
	// ActionHealthCheck 健康检查操作
	ActionHealthCheck ActionType = "health_check"
)

// StandardActions 标准操作列表（五种）
var StandardActions = []ActionType{
	ActionCreate,
	ActionUpdate,
	ActionDelete,
	ActionGet,
	ActionHealthCheck,
}

// InstanceType 实例类型
// 平台自动化创建并全生命周期管理，删除时销毁实际资源
// 纳管已存在外部资源，仅做状态监控，删除时解除纳管
// 从共享组件派生的实例，拥有独立的隔离配置，共享物理资源
type InstanceType string

const (
	// InstanceTypeManaged 平台自动化创建并全生命周期管理，删除时销毁实际资源
	InstanceTypeManaged InstanceType = "managed"
	// InstanceTypeImported 纳管已存在外部资源，仅做状态监控，删除时解除纳管
	InstanceTypeImported InstanceType = "imported"
	// InstanceTypeDerived 从共享组件派生的实例，拥有独立的隔离配置，共享物理资源
	InstanceTypeDerived InstanceType = "derived"
	// InstanceTypeReference 环境引用实例：绑定同空间的空间级公共组件，共享其云资源，只管理本实例声明的策略
	InstanceTypeReference InstanceType = "reference"
)

// ProviderType 组件提供者类型。
// 插件路由键为 (provider, component_type)；同一 component_type 可有多种 provider 实现。
type ProviderType string

const (
	// ProviderSystem 平台内置组件（platform-plugin 默认实现，未指定 provider 时回退到此值）
	ProviderSystem ProviderType = "system"
	// ProviderDBM 蓝鲸 DBM 托管的数据库组件。
	// 与 ProviderSystem 下同名 component_type（如 mysql、redis、kafka）并列存在：
	// system 版走 K8s Operator 等自建渠道，dbm 版走 DBM 工单 API，生命周期与依赖完全不同，
	// 故单独拆分 provider，而非归入 ProviderSystem。
	ProviderDBM ProviderType = "dbm"
	// ProviderLocal 本地集群（通过 kubeconfig 直连，与 BCS 托管的 cluster+system 并列）
	ProviderLocal ProviderType = "local"
)

// ClusterConfig BCS集群配置
type ClusterConfig struct {
	InstanceType InstanceType `json:"instance_type" mapstructure:"instance_type"`
	// ClusterID BCS 集群 ID，用于导入已有集群
	ClusterID string `json:"cluster_id" mapstructure:"cluster_id"`
	// ClusterName BCS 集群名称
	ClusterName string `json:"cluster_name" mapstructure:"cluster_name"`
	// Provider BCS 集群提供商
	Provider string `json:"provider" mapstructure:"provider"`
	// Region BCS 集群区域
	Region string `json:"region" mapstructure:"region"`
	// VpcId BCS 集群VPC ID
	VpcId string `json:"vpc_id" mapstructure:"vpc_id"`
	// Status BCS 集群状态
	Status string `json:"status" mapstructure:"status"`
}

// LocalClusterConfig 本地集群配置
// 通过 kubeconfig 内容直接连接本地 K8s 集群
type LocalClusterConfig struct {
	InstanceType InstanceType `json:"instance_type" mapstructure:"instance_type"`
	// KubeConfig K8s kubeconfig 文件内容（YAML 字符串）
	KubeConfig string `json:"kubeconfig" mapstructure:"kubeconfig" validate:"required"`
	// ClusterName 集群名称（可选，为空时从 kubeconfig current-context 推导）
	ClusterName string `json:"cluster_name,omitempty" mapstructure:"cluster_name"`
}

const (
	// ClusterModeIndependent 独立集群
	ClusterModeIndependent = "independent"
	// ClusterModeShared 共享集群
	ClusterModeShared = "shared"
)

// NamespaceConfig 命名空间配置
// K8S 原生 Namespace 资源的创建/管理配置
type NamespaceConfig struct {
	// ClusterID BCS 集群 ID，用于获取集群连接信息
	ClusterID string `json:"cluster_id" mapstructure:"cluster_id" validate:"required"`
	// Name 命名空间名称，需符合 DNS-1123 规范
	Name string `json:"name" mapstructure:"name" validate:"required"`
	// ClusterMode 集群模式
	ClusterMode string `json:"cluster_mode" mapstructure:"cluster_mode"`
	// BcsProjectCode BCS 项目标识
	BcsProjectCode string `json:"bcs_project_code,omitempty" mapstructure:"bcs_project_code"`
	// Creator 组件创建人
	Creator string `json:"creator,omitempty" mapstructure:"creator"`
	// Labels 命名空间标签
	Labels map[string]string `json:"labels,omitempty" mapstructure:"labels"`
	// Annotations 命名空间注解
	Annotations map[string]string `json:"annotations,omitempty" mapstructure:"annotations"`
}

// EtcdConfig Etcd 配置
// 基于 K8S 原生 Service + StatefulSet 的 etcd 集群配置
type EtcdConfig struct {
	// ClusterID BCS 集群 ID
	ClusterID string `json:"cluster_id" mapstructure:"cluster_id" validate:"required"`
	// Namespace 目标命名空间
	Namespace string `json:"namespace" mapstructure:"namespace" validate:"required"`
	// Name etcd 集群名称
	Name string `json:"name" mapstructure:"name" validate:"required"`
	// Replicas 副本数，首版仅支持 1/3/5
	Replicas int32 `json:"replicas" mapstructure:"replicas" validate:"required"`
	// StorageSize 存储大小，如 1Gi
	StorageSize string `json:"storage_size" mapstructure:"storage_size" validate:"required"`
	// Image etcd 容器镜像
	Image string `json:"image" mapstructure:"image" validate:"required"`
	// Resources 容器资源配置
	Resources *ResourceConfig `json:"resources,omitempty" mapstructure:"resources"`
	// StorageClassName 存储类名称，为空时使用集群默认 StorageClass
	StorageClassName string `json:"storage_class_name,omitempty" mapstructure:"storage_class_name"`
}

// MySQLConfig MySQL 配置
// 基于 K8S 原生 Service + StatefulSet 的 MySQL 单实例部署
type MySQLConfig struct {
	// ClusterID BCS 集群 ID
	ClusterID string `json:"cluster_id" mapstructure:"cluster_id" validate:"required"`
	// Namespace 目标命名空间
	Namespace string `json:"namespace" mapstructure:"namespace" validate:"required"`
	// Name MySQL 实例名称
	Name string `json:"name" mapstructure:"name" validate:"required"`
	// Architecture 部署架构，目前仅支持 "standalone"（默认）
	Architecture string `json:"architecture,omitempty" mapstructure:"architecture"`
	// Username 数据库用户名
	Username string `json:"username" mapstructure:"username" validate:"required"`
	// Password 数据库密码
	Password string `json:"password" mapstructure:"password" validate:"required"`
	// Database 数据库名
	Database string `json:"database" mapstructure:"database" validate:"required"`
	// Port 数据库端口，默认 3306
	Port int32 `json:"port,omitempty" mapstructure:"port"`
	// StorageSize 存储大小，如 "20Gi"
	StorageSize string `json:"storage_size" mapstructure:"storage_size" validate:"required"`
	// Image MySQL 容器镜像，默认 mysql:8.0
	Image string `json:"image" mapstructure:"image" validate:"required"`
	// Resources 资源配置
	Resources *ResourceConfig `json:"resources,omitempty" mapstructure:"resources"`
	// StorageClassName 存储类名称，为空时使用集群默认 StorageClass
	StorageClassName string `json:"storage_class_name,omitempty" mapstructure:"storage_class_name"`
}

// UDNSConfig UDNS 域名配置
type UDNSConfig struct {
	BaseDomain       string             `json:"base_domain" mapstructure:"base_domain"`
	SubDomain        string             `json:"sub_domain" mapstructure:"sub_domain"`
	FullDomain       string             `json:"full_domain" mapstructure:"full_domain"`
	Owner            string             `json:"owner" mapstructure:"owner"`
	Description      string             `json:"description,omitempty" mapstructure:"description"`
	UTTL             int                `json:"uttl,omitempty" mapstructure:"uttl"`
	Operator         string             `json:"operator,omitempty" mapstructure:"operator"`
	Config           []UDNSDomainConfig `json:"config,omitempty" mapstructure:"config"`
	RecordType       int                `json:"record_type,omitempty" mapstructure:"record_type"`
	Cname            string             `json:"cname,omitempty" mapstructure:"cname"`
	BusinessName     string             `json:"business_name,omitempty" mapstructure:"business_name"`
	BusinessGroup    string             `json:"business_group,omitempty" mapstructure:"business_group"`
	BelongProduction string             `json:"belong_production,omitempty" mapstructure:"belong_production"`
	Environment      string             `json:"environment,omitempty" mapstructure:"environment"`
}

// UDNSDomainConfig UDNS 域名解析配置
type UDNSDomainConfig struct {
	Content string `json:"content" mapstructure:"content"`
	Route   string `json:"route" mapstructure:"route"`
	UType   int    `json:"uType" mapstructure:"uType"`
}

// GSLBConfig GSLB 公网域名配置
type GSLBConfig struct {
	ZoneName        string          `json:"zone_name" mapstructure:"zone_name"`
	SubDomain       string          `json:"sub_domain" mapstructure:"sub_domain"`
	DomainName      string          `json:"domain_name" mapstructure:"domain_name"`
	Proposer        string          `json:"proposer" mapstructure:"proposer"`
	Owner           string          `json:"owner" mapstructure:"owner"`
	Respon          string          `json:"respon,omitempty" mapstructure:"respon"`
	TTL             int             `json:"ttl" mapstructure:"ttl"`
	Country         string          `json:"country" mapstructure:"country"`
	ISP             string          `json:"isp" mapstructure:"isp"`
	Department      string          `json:"department,omitempty" mapstructure:"department"`
	Business1       string          `json:"business1,omitempty" mapstructure:"business1"`
	Business2       string          `json:"business2,omitempty" mapstructure:"business2"`
	Remark          string          `json:"remark,omitempty" mapstructure:"remark"`
	Comment         string          `json:"comment,omitempty" mapstructure:"comment"`
	CooperationFlag int             `json:"cooperation_flag,omitempty" mapstructure:"cooperation_flag"`
	RecordType      int             `json:"record_type,omitempty" mapstructure:"record_type"`
	Cname           string          `json:"cname,omitempty" mapstructure:"cname"`
	IdcList         []GSLBIdcConfig `json:"idc_list" mapstructure:"idc_list"`
	RRList          []GSLBRRConfig  `json:"rr_list" mapstructure:"rr_list"`
	// EnableCountryBlock 是否自动补齐制裁国家封禁解析。
	// 指针类型用于区分「未填」（nil，回退平台开关）与「显式关闭」（false）。
	EnableCountryBlock *bool `json:"enable_country_block,omitempty" mapstructure:"enable_country_block"`
}

// GSLBIdcConfig GSLB IDC 配置
type GSLBIdcConfig struct {
	UIdcId   int    `json:"uIdcId" mapstructure:"uIdcId"`
	UIdcFlag int    `json:"uIdcFlag" mapstructure:"uIdcFlag"`
	SIPList  string `json:"sIPList" mapstructure:"sIPList"`
}

// GSLBRRConfig GSLB RR（Resource Record）配置
type GSLBRRConfig struct {
	UCountry     int    `json:"uCountry" mapstructure:"uCountry"`
	UISP         int    `json:"uISP" mapstructure:"uISP"`
	UProvince    int    `json:"uProvince" mapstructure:"uProvince"`
	UTTL         int    `json:"uTTL" mapstructure:"uTTL"`
	UType        int    `json:"uType" mapstructure:"uType"`
	SLocalDns    string `json:"sLocalDns" mapstructure:"sLocalDns"`
	SMasterIDCID string `json:"sMasterIDCID" mapstructure:"sMasterIDCID"`
	SMasterList  string `json:"sMasterList" mapstructure:"sMasterList"`
	SSlaveIDCID  string `json:"sSlaveIDCID" mapstructure:"sSlaveIDCID"`
	SSlaveList   string `json:"sSlaveList" mapstructure:"sSlaveList"`
	UFlag        int    `json:"uFlag" mapstructure:"uFlag"`
	// IP 新表单字段：单个 IPv4 地址，对应旧 sMasterList（Create/Update 时使用）
	IP string `json:"ip,omitempty" mapstructure:"ip"`
}

// HelmReleaseConfig Helm Release 配置
// 基于 BCS Helm Manager 的 Helm Release 管理配置
type HelmReleaseConfig struct {
	// ProjectCode BCS 项目代码，用于调用 BCS Helm Manager API
	ProjectCode string `json:"project_code" mapstructure:"project_code" validate:"required"`
	// ClusterID BCS 集群 ID
	ClusterID string `json:"cluster_id" mapstructure:"cluster_id" validate:"required"`
	// Namespace 目标命名空间
	Namespace string `json:"namespace" mapstructure:"namespace" validate:"required"`
	// ReleaseName Helm Release 名称，需符合 DNS-1123 规范
	ReleaseName string `json:"release_name" mapstructure:"release_name" validate:"required"`
	// Repository Chart 所属仓库名称
	Repository string `json:"repository" mapstructure:"repository" validate:"required"`
	// Chart Chart 名称
	Chart string `json:"chart" mapstructure:"chart" validate:"required"`
	// Version Chart 版本，不指定时使用仓库最新版本
	Version string `json:"version,omitempty" mapstructure:"version"`
	// Values YAML 格式的配置内容
	Values string `json:"values,omitempty" mapstructure:"values"`
	// Args 额外的 Helm 命令行参数
	Args []string `json:"args,omitempty" mapstructure:"args"`
	// Operator 操作者标识
	Operator string `json:"operator,omitempty" mapstructure:"operator"`
}

// ResourceConfig 资源配置
type ResourceConfig struct {
	Requests ResourceList `json:"requests,omitempty" mapstructure:"requests"`
	Limits   ResourceList `json:"limits,omitempty" mapstructure:"limits"`
}

// ResourceList 资源列表
type ResourceList struct {
	CPU    string `json:"cpu,omitempty" mapstructure:"cpu"`
	Memory string `json:"memory,omitempty" mapstructure:"memory"`
}

// PortConfig 端口配置
type PortConfig struct {
	ContainerPort int32  `json:"containerPort" mapstructure:"containerPort"`
	Protocol      string `json:"protocol,omitempty" mapstructure:"protocol"`
	Name          string `json:"name,omitempty" mapstructure:"name"`
}

// EnvConfig 环境变量配置
type EnvConfig struct {
	Name  string `json:"name" mapstructure:"name"`
	Value string `json:"value" mapstructure:"value"`
}

// LabelConfig 标签配置
type LabelConfig struct {
	Key   string `json:"key" mapstructure:"key"`
	Value string `json:"value" mapstructure:"value"`
}

// CLBConfig CLB 创建配置（对应 InputSchema，支持 INTERNAL / OPEN）
type CLBConfig struct {
	BkBizID                  int64    `json:"bk_biz_id" mapstructure:"bk_biz_id" validate:"required"`
	Applicant                string   `json:"applicant,omitempty" mapstructure:"applicant"`
	Region                   string   `json:"region" mapstructure:"region" validate:"required"`
	Name                     string   `json:"name" mapstructure:"name" validate:"required,max=60"`
	LoadBalancerType         string   `json:"load_balancer_type,omitempty" mapstructure:"load_balancer_type"`
	CloudVpcID               string   `json:"cloud_vpc_id" mapstructure:"cloud_vpc_id" validate:"required"`
	CloudSubnetID            string   `json:"cloud_subnet_id,omitempty" mapstructure:"cloud_subnet_id"`
	Zones                    []string `json:"zones,omitempty" mapstructure:"zones"`
	BackupZones              []string `json:"backup_zones,omitempty" mapstructure:"backup_zones"`
	LoadBalancerPassToTarget bool     `json:"load_balancer_pass_to_target" mapstructure:"load_balancer_pass_to_target"`
	SLAType                  string   `json:"sla_type,omitempty" mapstructure:"sla_type"`
	RequireCount             int      `json:"require_count" mapstructure:"require_count"`
	Memo                     string   `json:"memo,omitempty" mapstructure:"memo" validate:"max=255"`
	Remark                   string   `json:"remark,omitempty" mapstructure:"remark" validate:"max=255"`
	AutoRenew                bool     `json:"auto_renew,omitempty" mapstructure:"auto_renew"`
	TGWGroupName             string   `json:"tgw_group_name,omitempty" mapstructure:"tgw_group_name"`
	// 公网 CLB 专属字段
	AddressIPVersion    string `json:"address_ip_version,omitempty" mapstructure:"address_ip_version"`
	VipIsp              string `json:"vip_isp,omitempty" mapstructure:"vip_isp"`
	InternetChargeType  string `json:"internet_charge_type,omitempty" mapstructure:"internet_charge_type"`
	BandwidthPackageID  string `json:"bandwidth_package_id,omitempty" mapstructure:"bandwidth_package_id"`
	BandwidthpkgSubType string `json:"bandwidthpkg_sub_type,omitempty" mapstructure:"bandwidthpkg_sub_type"`
	Vip                 string `json:"vip,omitempty" mapstructure:"vip"`
	CloudEipID          string `json:"cloud_eip_id,omitempty" mapstructure:"cloud_eip_id"`
	ZhiTong             bool   `json:"zhi_tong,omitempty" mapstructure:"zhi_tong"`
	// 通用字段（公网/内网均适用）
	InternetMaxBandwidthOut int `json:"internet_max_bandwidth_out,omitempty" mapstructure:"internet_max_bandwidth_out"`
}

// CLBOutput CLB 输出（对应 OutputSchema）
type CLBOutput struct {
	ApplicationID      string        `json:"application_id"`
	ApplicationStatus  string        `json:"application_status"`
	LoadBalancerID     string        `json:"load_balancer_id,omitempty"`
	HCMLBID            string        `json:"hcm_lb_id,omitempty"`
	PrivateIPv4Address string        `json:"private_ipv4_address,omitempty"`
	PublicIPv4Address  string        `json:"public_ipv4_address,omitempty"`
	Error              string        `json:"error,omitempty"`
	Status             UnifiedStatus `json:"status"`
	// SubResults 子资源逐项执行结果（经 _sub_results 保留字段透传给平台）
	SubResults []pkgplugin.SubResult `json:"_sub_results,omitempty"`
}

// COSConfig COS Bucket 创建配置（对应 InputSchema）
// 通过 bk-hcm 异步接口创建，Create 返回 cloud_name，通过 List 轮询确认就绪
type COSConfig struct {
	BkBizID        int64  `json:"bk_biz_id" mapstructure:"bk_biz_id" validate:"required"`
	Region         string `json:"region" mapstructure:"region" validate:"required"`
	Name           string `json:"name" mapstructure:"name" validate:"required"`
	AccountID      string `json:"account_id,omitempty" mapstructure:"account_id"`
	Manager        string `json:"manager" mapstructure:"manager"`
	BakManager     string `json:"bak_manager" mapstructure:"bak_manager"`
	BucketAZConfig string `json:"bucket_az_config,omitempty" mapstructure:"bucket_az_config"`
}

// COSOutput COS Bucket 输出（对应 OutputSchema）
type COSOutput struct {
	CloudName string        `json:"cloud_name"`
	Region    string        `json:"region"`
	AccountID string        `json:"account_id,omitempty"`
	Status    UnifiedStatus `json:"status"`
}

// TargetGroupConfig CLB 目标组配置。
type TargetGroupConfig struct {
	BkBizID    int64                 `json:"bk_biz_id" mapstructure:"bk_biz_id"`
	Name       string                `json:"name" mapstructure:"name"`
	Protocol   string                `json:"protocol" mapstructure:"protocol"`
	Port       int                   `json:"port" mapstructure:"port"`
	Region     string                `json:"region" mapstructure:"region"`
	CloudVpcID string                `json:"cloud_vpc_id" mapstructure:"cloud_vpc_id"`
	Memo       string                `json:"memo,omitempty" mapstructure:"memo"`
	RSList     []TargetGroupRSConfig `json:"rs_list,omitempty" mapstructure:"rs_list"`
}

// TargetGroupRSConfig 目标组中的 RS 配置。
type TargetGroupRSConfig struct {
	InstType    string `json:"inst_type" mapstructure:"inst_type"`
	CloudInstID string `json:"cloud_inst_id" mapstructure:"cloud_inst_id"`
	IP          string `json:"ip,omitempty" mapstructure:"ip"`
	Port        int    `json:"port" mapstructure:"port"`
	Weight      int    `json:"weight" mapstructure:"weight"`
}

// TargetGroupOutput 目标组输出。
type TargetGroupOutput struct {
	TargetGroupID      string        `json:"target_group_id"`
	CloudTargetGroupID string        `json:"cloud_target_group_id,omitempty"`
	Name               string        `json:"name"`
	Protocol           string        `json:"protocol"`
	Port               int           `json:"port"`
	RSCount            int           `json:"rs_count"`
	FlowID             string        `json:"flow_id,omitempty"`
	Status             UnifiedStatus `json:"status"`
}

// ListenerConfig CLB 监听器配置。
type ListenerConfig struct {
	BkBizID       int64                `json:"bk_biz_id" mapstructure:"bk_biz_id"`
	HCMLBID       string               `json:"hcm_lb_id" mapstructure:"hcm_lb_id"`
	Name          string               `json:"name" mapstructure:"name"`
	Protocol      string               `json:"protocol" mapstructure:"protocol"`
	Port          int                  `json:"port" mapstructure:"port"`
	EndPort       int                  `json:"end_port,omitempty" mapstructure:"end_port"`
	Scheduler     string               `json:"scheduler" mapstructure:"scheduler"`
	SessionType   string               `json:"session_type" mapstructure:"session_type"`
	SessionExpire int                  `json:"session_expire" mapstructure:"session_expire"`
	TargetGroupID string               `json:"target_group_id" mapstructure:"target_group_id"`
	DefaultDomain string               `json:"default_domain,omitempty" mapstructure:"default_domain"`
	DefaultURL    string               `json:"default_url,omitempty" mapstructure:"default_url"`
	SniSwitch     int                  `json:"sni_switch,omitempty" mapstructure:"sni_switch"`
	Certificate   *ListenerCertConfig  `json:"certificate,omitempty" mapstructure:"certificate"`
	Rules         []ListenerRuleConfig `json:"rules,omitempty" mapstructure:"rules"`
}

// ListenerCertConfig 监听器证书配置。
type ListenerCertConfig struct {
	SSLMode      string   `json:"ssl_mode" mapstructure:"ssl_mode"`
	CACloudID    string   `json:"ca_cloud_id,omitempty" mapstructure:"ca_cloud_id"`
	CertCloudIDs []string `json:"cert_cloud_ids" mapstructure:"cert_cloud_ids"`
}

// ListenerRuleConfig 监听器规则配置。
type ListenerRuleConfig struct {
	Domain    string `json:"domain" mapstructure:"domain"`
	URL       string `json:"url" mapstructure:"url"`
	Scheduler string `json:"scheduler,omitempty" mapstructure:"scheduler"`
}

// ListenerOutput 监听器输出。
type ListenerOutput struct {
	ListenerID    string        `json:"listener_id"`
	CloudID       string        `json:"cloud_id,omitempty"`
	Name          string        `json:"name"`
	Protocol      string        `json:"protocol"`
	Port          int           `json:"port"`
	TargetGroupID string        `json:"target_group_id"`
	BindingStatus string        `json:"binding_status,omitempty"`
	RuleCount     int           `json:"rule_count"`
	Status        UnifiedStatus `json:"status"`
}

// ==================== 输出结构 ====================

// UnifiedStatus 统一状态结构
// 所有组件 Output 中嵌入此结构，上层只需判断 Ready 字段即可确定组件是否就绪
type UnifiedStatus struct {
	// Ready 资源是否就绪（上层只需判断此字段）
	// true: 组件正常运行，可以使用
	// false: 组件未就绪或异常
	Ready bool `json:"ready"`
	// Phase 原生状态值（保留组件原始语义）
	// Cluster: running/stopped/error/unknown
	// Namespace: Active/Terminating
	// MySQL: initializing/ready/error
	Phase string `json:"phase"`
	// Message 状态描述信息
	Message string `json:"message,omitempty"`
	// Reason 状态原因（可选，用于调试）
	Reason string `json:"reason,omitempty"`
}

// ClusterOutput 集群输出
// 包含 BCS 集群信息和连接状态
type ClusterOutput struct {
	ClusterID   string        `json:"cluster_id"`
	ClusterName string        `json:"cluster_name"`
	Provider    string        `json:"-"` // 内部字段，不对外暴露到 output_values
	Region      string        `json:"region"`
	VpcID       string        `json:"vpc_id,omitempty"`
	ProjectID   string        `json:"project_id,omitempty"`
	BusinessID  string        `json:"business_id,omitempty"`
	ManageType  string        `json:"-"` // 内部字段，不对外暴露到 output_values
	TaskID      string        `json:"task_id,omitempty"`
	TaskStatus  string        `json:"-"`      // 内部字段，不对外暴露到 output_values
	Status      UnifiedStatus `json:"status"` // 统一状态
}

// NamespaceOutput 命名空间输出
type NamespaceOutput struct {
	Name              string        `json:"name"`
	CreationTimestamp string        `json:"creation_timestamp"`
	Status            UnifiedStatus `json:"status"` // 统一状态
}

// EtcdOutput Etcd 输出
type EtcdOutput struct {
	Name               string        `json:"name"`
	Namespace          string        `json:"namespace"`
	ServiceName        string        `json:"service_name"`
	HeadlessServiceDNS string        `json:"headless_service_dns"`
	ClientPort         int32         `json:"client_port"`
	PeerPort           int32         `json:"peer_port"`
	MetricsPort        int32         `json:"metrics_port"`
	Replicas           int32         `json:"replicas"`
	ReadyReplicas      int32         `json:"ready_replicas"`
	MemberEndpoints    []string      `json:"member_endpoints,omitempty"`
	Status             UnifiedStatus `json:"status"`
}

// MySQLOutput MySQL 输出
type MySQLOutput struct {
	Name          string        `json:"name"`
	Namespace     string        `json:"namespace"`
	Host          string        `json:"host"`
	ServiceName   string        `json:"service_name"`
	ServiceDNS    string        `json:"service_dns"`
	Port          int32         `json:"port"`
	Replicas      int32         `json:"replicas"`
	ReadyReplicas int32         `json:"ready_replicas"`
	Status        UnifiedStatus `json:"status"`
}

// UDNSOutput UDNS 域名输出
type UDNSOutput struct {
	Domain           string             `json:"domain"`
	FullDomain       string             `json:"full_domain"`
	Owner            string             `json:"owner"`
	Operator         string             `json:"operator,omitempty"`
	UTTL             int                `json:"uttl"`
	Description      string             `json:"description,omitempty"`
	Config           []UDNSDomainConfig `json:"config,omitempty"`
	BusinessName     string             `json:"business_name,omitempty"`
	BusinessGroup    string             `json:"business_group,omitempty"`
	BelongProduction string             `json:"belong_production,omitempty"`
	Environment      string             `json:"environment,omitempty"`
	Status           UnifiedStatus      `json:"status"`
}

// GSLBOutput GSLB 公网域名输出
type GSLBOutput struct {
	Domain     string          `json:"domain"`
	DomainID   int             `json:"domain_id"`
	DomainName string          `json:"domain_name"`
	ZoneID     int             `json:"zone_id"`
	ZoneName   string          `json:"zone_name"`
	TTL        int             `json:"ttl"`
	Country    string          `json:"country"`
	ISP        string          `json:"isp"`
	Comment    string          `json:"comment,omitempty"`
	IdcCount   int             `json:"idc_count"`
	RRCount    int             `json:"rr_count"`
	IdcList    []GSLBIdcConfig `json:"idc_list,omitempty"`
	RRList     []GSLBRRConfig  `json:"rr_list,omitempty"`
	Status     UnifiedStatus   `json:"status"`
}

// HelmReleaseOutput Helm Release 输出
type HelmReleaseOutput struct {
	// ReleaseName Helm Release 名称
	ReleaseName string `json:"release_name"`
	// Namespace 所在命名空间
	Namespace string `json:"namespace"`
	// Revision 当前 Release 版本号
	Revision int64 `json:"revision"`
	// Chart Chart 名称
	Chart string `json:"chart"`
	// ChartVersion Chart 版本
	ChartVersion string `json:"chart_version"`
	// AppVersion 应用版本
	AppVersion string `json:"app_version"`
	// Repo Chart 所属仓库
	Repo string `json:"repo,omitempty"`
	// Description Release 描述信息
	Description string `json:"description,omitempty"`
	// Notes Release NOTES.txt 输出
	Notes string `json:"notes,omitempty"`
	// UpdateTime 最近更新时间
	UpdateTime string `json:"update_time,omitempty"`
	// Status 统一状态
	Status UnifiedStatus `json:"status"`
}

// Condition 状态条件
type Condition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// HealthCheckResult 健康检查结果
type HealthCheckResult struct {
	Healthy bool              `json:"healthy"`
	Status  string            `json:"status"`  // healthy/unhealthy/error
	Message string            `json:"message"` // 状态描述
	Details map[string]string `json:"details,omitempty"`
}

// ==================== 兼容类型（保持向后兼容）====================

// MySQLDeriveConfig MySQL 派生配置（在 derived instance_type 的 create/delete 中使用）
type MySQLDeriveConfig struct {
	// ClusterID BCS 集群 ID
	ClusterID string `json:"cluster_id" mapstructure:"cluster_id" validate:"required"`
	// Namespace 父 MySQL 集群所在命名空间
	Namespace string `json:"namespace" mapstructure:"namespace" validate:"required"`
	// ParentName 父 MySQL 集群名称
	ParentName string `json:"parent_name" mapstructure:"parent_name" validate:"required"`
	// DatabaseName 派生的数据库名称
	DatabaseName string `json:"database_name" mapstructure:"database_name" validate:"required"`
	// Username 派生的用户名
	Username string `json:"username" mapstructure:"username" validate:"required"`
	// Password 派生的密码（可选，为空时自动生成）
	Password string `json:"password,omitempty" mapstructure:"password"`
}

// ResourceQuotaConfig 资源配额配置（在环境服务中使用，保留）
type ResourceQuotaConfig struct {
	CPU        string `json:"cpu,omitempty" mapstructure:"cpu"`
	Memory     string `json:"memory,omitempty" mapstructure:"memory"`
	Pods       string `json:"pods,omitempty" mapstructure:"pods"`
	Storage    string `json:"storage,omitempty" mapstructure:"storage"`
	PVCs       string `json:"pvcs,omitempty" mapstructure:"pvcs"`
	Services   string `json:"services,omitempty" mapstructure:"services"`
	Secrets    string `json:"secrets,omitempty" mapstructure:"secrets"`
	ConfigMaps string `json:"config_maps,omitempty" mapstructure:"config_maps"`
}

// ResourceType 资源类型（已废弃，请使用 ComponentType）
// Deprecated: Use ComponentType instead
type ResourceType = ComponentType

const (
	// ResourceTypeCluster 已废弃，请使用 ComponentTypeCluster
	ResourceTypeCluster = ComponentTypeCluster
	// ResourceTypeNamespace 已废弃，请使用 ComponentTypeNamespace
	ResourceTypeNamespace = ComponentTypeNamespace
	// ResourceTypeEtcd 已废弃，请使用 ComponentTypeEtcd
	ResourceTypeEtcd = ComponentTypeEtcd
	// ResourceTypeMySQL 已废弃，请使用 ComponentTypeMySQL
	ResourceTypeMySQL = ComponentTypeMySQL
	// ResourceTypeHelmRelease 已废弃，请使用 ComponentTypeHelmRelease
	ResourceTypeHelmRelease = ComponentTypeHelmRelease
	// ResourceTypeUDNS 已废弃，请使用 ComponentTypeUDNS
	ResourceTypeUDNS = ComponentTypeUDNS
)

// ==================== DBM MySQL 类型 ====================

// DBMDomainKey DBM 域名关键字配置（用于运行时 cluster 定位）。
type DBMDomainKey struct {
	Key string `json:"key" mapstructure:"key"`
}

// DBMMySQLConfig 用户面对的 managed 创建输入。
// 服务端翻译层将其转换为 DBM API 原始参数（CreateMySQLParams）。
type DBMMySQLConfig struct {
	// BkBizID 蓝鲸业务 ID
	BkBizID int `json:"bk_biz_id" mapstructure:"bk_biz_id" validate:"required"`
	// DeploymentMode 部署模式：single（单节点）/ ha（高可用）
	DeploymentMode string `json:"deployment_mode" mapstructure:"deployment_mode" validate:"required,oneof=single ha"`
	// DBModuleID DBM 数据库模块 ID
	DBModuleID int `json:"db_module_id" mapstructure:"db_module_id" validate:"required"`
	// ClusterName 集群名称（域名关键字），需唯一
	ClusterName string `json:"cluster_name" mapstructure:"cluster_name" validate:"required"`
	// Spec 规格预设名称（standard/medium/large），映射到配置文件 spec_presets
	Spec string `json:"spec,omitempty" mapstructure:"spec"`
	// City 地域编码，默认 "default"
	City string `json:"city,omitempty" mapstructure:"city"`
	// BkCloudID 云区域 ID，默认 0
	BkCloudID int `json:"bk_cloud_id,omitempty" mapstructure:"bk_cloud_id"`
	// Port 自定义访问端口（可选）：single 模式为 MySQL 端口，HA 模式为 Proxy 端口；未设置时使用配置默认值。
	Port int `json:"port,omitempty" mapstructure:"port" validate:"omitempty,min=1024,max=65535"`
	// DisasterToleranceLevel 容灾级别（可选）；缺省回退平台 defaults，再回退 NONE。
	DisasterToleranceLevel string `json:"disaster_tolerance_level,omitempty" mapstructure:"disaster_tolerance_level"`
	// SubZoneIDs 园区 ID 列表；SAME_SUBZONE / SAME_SUBZONE_CROSS_SWTICH 时必填。
	SubZoneIDs []int `json:"sub_zone_ids,omitempty" mapstructure:"sub_zone_ids"`
	// MySQLPort HA 后端 MySQL 起始端口（可选）；single 模式忽略。
	MySQLPort int `json:"mysql_port,omitempty" mapstructure:"mysql_port"`
}

// DBMMySQLImportConfig DBM MySQL imported 实例导入配置
type DBMMySQLImportConfig struct {
	// ClusterID DBM 集群 ID
	ClusterID string `json:"cluster_id" mapstructure:"cluster_id" validate:"required"`
	// ClusterType 集群类型（tendbha 或空）
	ClusterType string `json:"cluster_type" mapstructure:"cluster_type" validate:"required"`
	// BkBizID 当前业务 ID（由框架注入），非零时校验集群归属业务，存量实例缺失则跳过校验
	BkBizID int `json:"bk_biz_id" mapstructure:"bk_biz_id"`
}

// DBMMySQLOutput DBM MySQL 输出
type DBMMySQLOutput struct {
	// ClusterID DBM 集群 ID
	ClusterID string `json:"cluster_id"`
	// Domain 访问域名
	Domain string `json:"domain"`
	// Port 访问端口
	Port int32 `json:"port"`
	// Version MySQL 版本
	Version string `json:"version"`
	// BkBizID 所属业务 ID
	BkBizID int `json:"bk_biz_id"`
	// CreateTime 创建时间
	CreateTime string `json:"create_time"`
	// TicketID 关联工单 ID，仅用于可观测性
	TicketID string `json:"ticket_id,omitempty"`
	// TicketURL DBM 单据详情链接
	TicketURL string `json:"ticket_url,omitempty"`
	// DisableTicketID 禁用单据 ID
	DisableTicketID string `json:"disable_ticket_id,omitempty"`
	// DisableTicketURL 禁用单据详情链接
	DisableTicketURL string `json:"disable_ticket_url,omitempty"`
	// DeleteTicketID 删除单据 ID
	DeleteTicketID string `json:"delete_ticket_id,omitempty"`
	// DeleteTicketURL 删除单据详情链接
	DeleteTicketURL string `json:"delete_ticket_url,omitempty"`
	// Status 统一状态
	Status UnifiedStatus `json:"status"`
	// SubResults 子资源逐项执行结果（经 _sub_results 保留字段透传给平台）
	SubResults []pkgplugin.SubResult `json:"_sub_results,omitempty"`
}

// ==================== DBM Redis 类型 ====================

// DBMRedisConfig DBM Redis managed 实例创建配置（翻译层输入）。
// 用户提供简化参数，插件通过 translateConfig 映射为 DBM API 原始参数。
type DBMRedisConfig struct {
	BkBizID        int    `json:"bk_biz_id" mapstructure:"bk_biz_id" validate:"required"`
	DeploymentMode string `json:"deployment_mode" mapstructure:"deployment_mode" validate:"required"`
	DBAppAbbr      string `json:"db_app_abbr" mapstructure:"db_app_abbr" validate:"required"`
	ClusterName    string `json:"cluster_name" mapstructure:"cluster_name" validate:"required"`
	DBVersion      string `json:"db_version,omitempty" mapstructure:"db_version"`
	Spec           string `json:"spec,omitempty" mapstructure:"spec"`
	BkCloudID      int    `json:"bk_cloud_id,omitempty" mapstructure:"bk_cloud_id"`
	CityCode       string `json:"city_code,omitempty" mapstructure:"city_code"`
	ProxyPwd       string `json:"proxy_pwd,omitempty" mapstructure:"proxy_pwd"`
	Remark         string `json:"remark" mapstructure:"remark" validate:"required"`
	// DisasterToleranceLevel 容灾等级；可选，缺省时插件回退为 CROS_SUBZONE（跨园区，园区由 DBM 随机分配）。
	DisasterToleranceLevel string `json:"disaster_tolerance_level,omitempty" mapstructure:"disaster_tolerance_level"`
	// ClusterShardNum 仅对 cluster 部署模式生效；未指定时插件在 cluster 模式下回退到默认 3。
	ClusterShardNum int `json:"cluster_shard_num,omitempty" mapstructure:"cluster_shard_num"`
	// Databases 主从模式库数量；默认 2，范围 2–16；cluster 模式忽略。
	Databases int `json:"databases,omitempty" mapstructure:"databases"`
}

// DBMRedisImportConfig DBM Redis imported 实例导入配置
type DBMRedisImportConfig struct {
	ClusterID   string `json:"cluster_id" mapstructure:"cluster_id" validate:"required"`
	ClusterType string `json:"cluster_type" mapstructure:"cluster_type" validate:"required"`
	// BkBizID 当前业务 ID（由框架注入），非零时校验集群归属业务，存量实例缺失则跳过校验
	BkBizID int `json:"bk_biz_id" mapstructure:"bk_biz_id"`
}

// DBMRedisOutput DBM Redis 输出
type DBMRedisOutput struct {
	ClusterID        string `json:"cluster_id"`
	Domain           string `json:"domain"`
	Port             int32  `json:"port"`
	Version          string `json:"version"`
	BkBizID          int    `json:"bk_biz_id"`
	CreateTime       string `json:"create_time"`
	TicketID         string `json:"ticket_id,omitempty"`
	TicketURL        string `json:"ticket_url,omitempty"`
	DisableTicketID  string `json:"disable_ticket_id,omitempty"`
	DisableTicketURL string `json:"disable_ticket_url,omitempty"`
	DeleteTicketID   string `json:"delete_ticket_id,omitempty"`
	DeleteTicketURL  string `json:"delete_ticket_url,omitempty"`
	// Remark 用户在建单时填写的备注，透传给 DBM 工单，同时在此回显方便前端展示。
	Remark string        `json:"remark,omitempty"`
	Status UnifiedStatus `json:"status"`
}

// ==================== DBM Kafka 类型 ====================

// DBMKafkaConfig DBM Kafka managed 实例创建配置（翻译层输入）。
// 用户提供简化参数，插件通过 translateConfig 映射为 DBM API 原始参数。
type DBMKafkaConfig struct {
	BkBizID     int    `json:"bk_biz_id" mapstructure:"bk_biz_id" validate:"required"`
	DBAppAbbr   string `json:"db_app_abbr" mapstructure:"db_app_abbr" validate:"required"`
	ClusterName string `json:"cluster_name" mapstructure:"cluster_name" validate:"required"`
	DBVersion   string `json:"db_version,omitempty" mapstructure:"db_version"`
	// Spec 旧字段：仅用于检测破坏性兼容（非空则创建校验失败）；新建勿使用。
	Spec           string `json:"spec,omitempty" mapstructure:"spec"`
	BkCloudID      int    `json:"bk_cloud_id,omitempty" mapstructure:"bk_cloud_id"`
	CityCode       string `json:"city_code,omitempty" mapstructure:"city_code"`
	ReplicationNum int    `json:"replication_num,omitempty" mapstructure:"replication_num"`
	PartitionNum   int    `json:"partition_num,omitempty" mapstructure:"partition_num"`
	RetentionHours int    `json:"retention_hours,omitempty" mapstructure:"retention_hours"`
	RetentionBytes int    `json:"retention_bytes,omitempty" mapstructure:"retention_bytes"`
	NoSecurity     int    `json:"no_security,omitempty" mapstructure:"no_security"`
	// ZookeeperSpecID ZK 规格 ID（必填）。
	ZookeeperSpecID int `json:"zookeeper_spec_id,omitempty" mapstructure:"zookeeper_spec_id"`
	// BrokerSpecID Broker 规格 ID（必填）。
	BrokerSpecID int `json:"broker_spec_id,omitempty" mapstructure:"broker_spec_id"`
	// BrokerCount Broker 节点数；可选，默认 2；须 ≥ replication_num。
	BrokerCount int `json:"broker_count,omitempty" mapstructure:"broker_count"`
}

// DBMKafkaImportConfig DBM Kafka imported 实例导入配置
type DBMKafkaImportConfig struct {
	ClusterID   string `json:"cluster_id" mapstructure:"cluster_id" validate:"required"`
	ClusterType string `json:"cluster_type" mapstructure:"cluster_type" validate:"required"`
	// BkBizID 当前业务 ID（由框架注入），非零时校验集群归属业务，存量实例缺失则跳过校验
	BkBizID int `json:"bk_biz_id" mapstructure:"bk_biz_id"`
}

// DBMKafkaOutput DBM Kafka 输出
type DBMKafkaOutput struct {
	ClusterID        string        `json:"cluster_id"`
	Domain           string        `json:"domain"`
	Port             int32         `json:"port"`
	Version          string        `json:"version"`
	BkBizID          int           `json:"bk_biz_id"`
	CreateTime       string        `json:"create_time"`
	TicketID         string        `json:"ticket_id,omitempty"`
	TicketURL        string        `json:"ticket_url,omitempty"`
	DisableTicketID  string        `json:"disable_ticket_id,omitempty"`
	DisableTicketURL string        `json:"disable_ticket_url,omitempty"`
	DeleteTicketID   string        `json:"delete_ticket_id,omitempty"`
	DeleteTicketURL  string        `json:"delete_ticket_url,omitempty"`
	Status           UnifiedStatus `json:"status"`
}
