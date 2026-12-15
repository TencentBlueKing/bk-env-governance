// Package hcm provides a client for the bk-hcm (BlueKing Hybrid Cloud Management) API gateway.
package hcm

import "encoding/json"

// CreateCLBApplicationReq 创建 CLB 申请请求（支持 INTERNAL / OPEN）
// 对应 bk-hcm 的 create_biz_application_for_create_load_balancer API
type CreateCLBApplicationReq struct {
	AccountID                string   `json:"account_id"`
	Applicant                string   `json:"applicant"`
	BkBizID                  int64    `json:"bk_biz_id"`
	Region                   string   `json:"region"`
	Name                     string   `json:"name"`
	LoadBalancerType         string   `json:"load_balancer_type"`
	CloudVpcID               string   `json:"cloud_vpc_id"`
	CloudSubnetID            string   `json:"cloud_subnet_id,omitempty"`
	Zones                    []string `json:"zones,omitempty"`
	BackupZones              []string `json:"backup_zones,omitempty"`
	LoadBalancerPassToTarget bool     `json:"load_balancer_pass_to_target"`
	SLAType                  string   `json:"sla_type,omitempty"`
	RequireCount             int      `json:"require_count"`
	Memo                     string   `json:"memo,omitempty"`
	Remark                   string   `json:"remark,omitempty"`
	AutoRenew                bool     `json:"auto_renew,omitempty"`
	TGWGroupName             string   `json:"tgw_group_name,omitempty"`
	// 公网 CLB 专属字段
	AddressIPVersion        string `json:"address_ip_version,omitempty"`
	VipIsp                  string `json:"vip_isp,omitempty"`
	InternetChargeType      string `json:"internet_charge_type,omitempty"`
	InternetMaxBandwidthOut int    `json:"internet_max_bandwidth_out,omitempty"`
	BandwidthPackageID      string `json:"bandwidth_package_id,omitempty"`
	BandwidthpkgSubType     string `json:"bandwidthpkg_sub_type,omitempty"`
	Vip                     string `json:"vip,omitempty"`
	CloudEipID              string `json:"cloud_eip_id,omitempty"`
	ZhiTong                 bool   `json:"zhi_tong,omitempty"`
}

// BatchDeleteLoadBalancerReq 批量删除负载均衡请求
type BatchDeleteLoadBalancerReq struct {
	IDs []string `json:"ids"`
}

// BatchDeleteLoadBalancerResp 批量删除负载均衡响应
type BatchDeleteLoadBalancerResp struct {
	Code    int32  `json:"code"`
	Message string `json:"message"`
}

// CreateApplicationResp 创建申请响应
type CreateApplicationResp struct {
	Code    int32                      `json:"code"`
	Message string                     `json:"message"`
	Data    *CreateApplicationRespData `json:"data"`
}

// CreateApplicationRespData 创建申请响应数据
type CreateApplicationRespData struct {
	ID string `json:"id"`
}

// GetApplicationResp 查询申请响应
type GetApplicationResp struct {
	Code    int32              `json:"code"`
	Message string             `json:"message"`
	Data    *ApplicationDetail `json:"data"`
}

// ApplicationDetail 申请详情
type ApplicationDetail struct {
	ID             string          `json:"id"`
	Status         string          `json:"status"`
	DeliveryDetail json.RawMessage `json:"delivery_detail"`
}

// DeliveryDetailSuccess 交付成功时的 delivery_detail 结构
type DeliveryDetailSuccess struct {
	LoadBalancerID []string `json:"load_balancer_id"`
}

// DeliveryDetailError 交付失败时的 delivery_detail 结构
type DeliveryDetailError struct {
	Error string `json:"error"`
}

// ===================== 云资源查询通用结构 =====================

// hcmListResp bk-hcm 列表查询通用响应
type hcmListResp struct {
	Code    int32           `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// hcmListData bk-hcm 列表查询 data 部分
type hcmListData struct {
	Count   int             `json:"count"`
	Details json.RawMessage `json:"details"`
}

// filterExpression bk-hcm 通用过滤条件
type filterExpression struct {
	Op    string       `json:"op"`
	Rules []filterRule `json:"rules"`
}

// filterRule bk-hcm 过滤规则
type filterRule struct {
	Field string      `json:"field"`
	Op    string      `json:"op"`
	Value interface{} `json:"value"`
}

// listRequestBody bk-hcm 列表查询通用请求体
type listRequestBody struct {
	Filter *filterExpression `json:"filter"`
	Page   *listPage         `json:"page"`
}

// listPage bk-hcm 分页参数
type listPage struct {
	Count bool   `json:"count"`
	Start uint32 `json:"start"`
	Limit uint   `json:"limit"`
	Sort  string `json:"sort,omitempty"`
	Order string `json:"order,omitempty"`
}

// ===================== Region =====================

// RegionInfo 区域信息（简化自 bk-hcm TCloudRegion）
type RegionInfo struct {
	RegionID   string `json:"region_id"`
	RegionName string `json:"region_name"`
	Status     string `json:"status"`
}

// ===================== Subnet =====================

// ListSubnetsReq 查询子网请求参数
type ListSubnetsReq struct {
	BkBizID    int64
	Region     string
	CloudVpcID string
	Zone       string
}

// SubnetInfo 子网信息（简化自 bk-hcm BaseSubnet）
type SubnetInfo struct {
	CloudID    string   `json:"cloud_id"`
	Name       string   `json:"name"`
	CloudVpcID string   `json:"cloud_vpc_id"`
	Region     string   `json:"region"`
	Zone       string   `json:"zone"`
	Ipv4Cidr   []string `json:"ipv4_cidr,omitempty"`
	Memo       *string  `json:"memo,omitempty"`
}

// ===================== VPC =====================

// ListVpcsReq 查询 VPC 列表请求参数
type ListVpcsReq struct {
	BkBizID int64
	Region  string
}

// VpcInfo VPC 信息（简化自 bk-hcm Vpc）
type VpcInfo struct {
	CloudID string `json:"cloud_id"`
	Name    string `json:"name"`
	Region  string `json:"region"`
}

// ===================== Load Balancer =====================

// LoadBalancerInfo 负载均衡实例信息（bk-hcm load_balancers/list 返回）
type LoadBalancerInfo struct {
	ID                   string   `json:"id"`
	CloudID              string   `json:"cloud_id"`
	Name                 string   `json:"name"`
	Vendor               string   `json:"vendor"`
	AccountID            string   `json:"account_id"`
	BkBizID              int64    `json:"bk_biz_id"`
	LBType               string   `json:"lb_type"`
	Region               string   `json:"region"`
	Zones                []string `json:"zones,omitempty"`
	CloudVpcID           string   `json:"cloud_vpc_id"`
	CloudSubnetID        string   `json:"cloud_subnet_id"`
	PrivateIPv4Addresses []string `json:"private_ipv4_addresses,omitempty"`
	PrivateIPv6Addresses []string `json:"private_ipv6_addresses,omitempty"`
	PublicIPv4Addresses  []string `json:"public_ipv4_addresses,omitempty"`
	PublicIPv6Addresses  []string `json:"public_ipv6_addresses,omitempty"`
	Status               string   `json:"status"`
}

// ===================== Target Group =====================

// CreateTargetGroupReq 创建目标组请求
type CreateTargetGroupReq struct {
	AccountID   string                `json:"account_id"`
	Name        string                `json:"name"`
	Protocol    string                `json:"protocol"`
	Port        int                   `json:"port"`
	Region      string                `json:"region"`
	CloudVpcID  string                `json:"cloud_vpc_id"`
	Memo        string                `json:"memo,omitempty"`
	RSList      []CreateTargetGroupRS `json:"rs_list,omitempty"`
	HealthCheck map[string]any        `json:"health_check,omitempty"`
}

// CreateTargetGroupRS 创建目标组时携带的 RS 定义
type CreateTargetGroupRS struct {
	InstType    string `json:"inst_type"`
	CloudInstID string `json:"cloud_inst_id"`
	IP          string `json:"ip,omitempty"`
	Port        int    `json:"port"`
	Weight      int    `json:"weight"`
}

// CreateTargetGroupResp 创建目标组响应
type CreateTargetGroupResp struct {
	Code    int32                      `json:"code"`
	Message string                     `json:"message"`
	Data    *CreateTargetGroupRespData `json:"data"`
}

// CreateTargetGroupRespData 创建目标组响应数据
type CreateTargetGroupRespData struct {
	IDs []string `json:"ids"`
}

// UpdateTargetGroupReq 更新目标组请求
type UpdateTargetGroupReq struct {
	AccountID  string   `json:"account_id,omitempty"`
	Name       string   `json:"name"`
	Protocol   string   `json:"protocol"`
	Port       int      `json:"port"`
	Region     string   `json:"region"`
	CloudVpcID []string `json:"cloud_vpc_id"`
	Memo       string   `json:"memo,omitempty"`
}

// TargetGroupDetail 目标组详情
type TargetGroupDetail struct {
	ID              string              `json:"id"`
	CloudID         string              `json:"cloud_id"`
	Name            string              `json:"name"`
	Vendor          string              `json:"vendor"`
	AccountID       string              `json:"account_id"`
	BkBizID         int64               `json:"bk_biz_id"`
	TargetGroupType string              `json:"target_group_type"`
	Region          string              `json:"region"`
	Protocol        string              `json:"protocol"`
	Port            int                 `json:"port"`
	Weight          int                 `json:"weight"`
	CloudVpcID      string              `json:"cloud_vpc_id"`
	TargetList      []TargetGroupTarget `json:"target_list"`
	Memo            string              `json:"memo"`
}

// TargetGroupTarget 目标组中的目标实例
type TargetGroupTarget struct {
	ID                 string   `json:"id"`
	AccountID          string   `json:"account_id"`
	InstID             string   `json:"inst_id"`
	InstName           string   `json:"inst_name"`
	CloudInstID        string   `json:"cloud_inst_id"`
	InstType           string   `json:"inst_type"`
	TargetGroupID      string   `json:"target_group_id"`
	CloudTargetGroupID string   `json:"cloud_target_group_id"`
	IP                 string   `json:"ip"` // ENI 后端只回填 ip（private_ip_address 为空）
	Port               int      `json:"port"`
	Weight             int      `json:"weight"`
	PrivateIPAddress   []string `json:"private_ip_address"`
	PublicIPAddress    []string `json:"public_ip_address"`
	Zone               string   `json:"zone"`
}

// GetTargetGroupResp 查询目标组响应
type GetTargetGroupResp struct {
	Code    int32              `json:"code"`
	Message string             `json:"message"`
	Data    *TargetGroupDetail `json:"data"`
}

// TargetGroupInfo 目标组列表项
type TargetGroupInfo struct {
	ID              string `json:"id"`
	CloudID         string `json:"cloud_id"`
	Name            string `json:"name"`
	Vendor          string `json:"vendor"`
	AccountID       string `json:"account_id"`
	BkBizID         int64  `json:"bk_biz_id"`
	TargetGroupType string `json:"target_group_type"`
	Region          string `json:"region"`
	Protocol        string `json:"protocol"`
	Port            int    `json:"port"`
	Weight          int    `json:"weight"`
	Memo            string `json:"memo"`
	LBID            string `json:"lb_id"`
	LBName          string `json:"lb_name"`
	CloudLBID       string `json:"cloud_lb_id"`
	ListenerNum     int    `json:"listener_num"`
}

// BatchDeleteTargetGroupReq 批量删除目标组请求
type BatchDeleteTargetGroupReq struct {
	IDs []string `json:"ids"`
}

// BatchDeleteTargetGroupResp 批量删除目标组响应
type BatchDeleteTargetGroupResp struct {
	Code    int32  `json:"code"`
	Message string `json:"message"`
}

// BatchCreateTargetGroupRSReq 批量创建 RS 请求
type BatchCreateTargetGroupRSReq struct {
	AccountID    string                `json:"account_id"`
	TargetGroups []CreateRSTargetGroup `json:"target_groups"`
}

// CreateRSTargetGroup 批量创建 RS 的目标组分组
type CreateRSTargetGroup struct {
	TargetGroupID string           `json:"target_group_id"`
	Targets       []CreateRSTarget `json:"targets"`
}

// CreateRSTarget 批量创建 RS 的单个目标
type CreateRSTarget struct {
	InstType    string `json:"inst_type"`
	CloudInstID string `json:"cloud_inst_id"`
	IP          string `json:"ip,omitempty"`
	Port        int    `json:"port"`
	Weight      int    `json:"weight"`
}

// BatchCreateRSResp 批量创建 RS 响应
type BatchCreateRSResp struct {
	Code    int32                  `json:"code"`
	Message string                 `json:"message"`
	Data    *BatchCreateRSRespData `json:"data"`
}

// BatchCreateRSRespData 批量创建 RS 响应数据
type BatchCreateRSRespData struct {
	FlowID           string `json:"flow_id"`
	TaskManagementID string `json:"task_management_id"`
}

// BatchDeleteRSReq 批量删除 RS 请求
type BatchDeleteRSReq struct {
	AccountID string   `json:"account_id"`
	TargetIDs []string `json:"target_ids"`
}

// BatchDeleteRSResp 批量删除 RS 响应
type BatchDeleteRSResp struct {
	Code    int32                  `json:"code"`
	Message string                 `json:"message"`
	Data    *BatchDeleteRSRespData `json:"data"`
}

// BatchDeleteRSRespData 批量删除 RS 响应数据
type BatchDeleteRSRespData struct {
	TaskManagementID string `json:"task_management_id"`
}

// UpdateRSPortReq 更新 RS 端口请求
type UpdateRSPortReq struct {
	TargetIDs []string `json:"target_ids"`
	NewPort   int      `json:"new_port"`
}

// UpdateRSPortResp 更新 RS 端口响应
type UpdateRSPortResp struct {
	Code    int32                  `json:"code"`
	Message string                 `json:"message"`
	Data    *BatchCreateRSRespData `json:"data"`
}

// UpdateRSWeightReq 更新 RS 权重请求
type UpdateRSWeightReq struct {
	AccountID string   `json:"account_id"`
	TargetIDs []string `json:"target_ids"`
	NewWeight int      `json:"new_weight"`
}

// UpdateRSWeightResp 更新 RS 权重响应
type UpdateRSWeightResp struct {
	Code    int32                  `json:"code"`
	Message string                 `json:"message"`
	Data    *BatchDeleteRSRespData `json:"data"`
}

// ===================== Listener =====================

// CreateListenerReq 创建监听器请求
type CreateListenerReq struct {
	AccountID     string          `json:"account_id"`
	LBID          string          `json:"lb_id"`
	Name          string          `json:"name"`
	Protocol      string          `json:"protocol"`
	Port          int             `json:"port"`
	Scheduler     string          `json:"scheduler"`
	SessionType   string          `json:"session_type"`
	SessionExpire int             `json:"session_expire"`
	TargetGroupID string          `json:"target_group_id"`
	Domain        string          `json:"domain,omitempty"`
	URL           string          `json:"url,omitempty"`
	SniSwitch     int             `json:"sni_switch,omitempty"`
	Certificate   *CertificateReq `json:"certificate,omitempty"`
	EndPort       int             `json:"end_port,omitempty"`
}

// CertificateReq 监听器证书请求
type CertificateReq struct {
	SSLMode      string   `json:"ssl_mode"`
	CACloudID    string   `json:"ca_cloud_id,omitempty"`
	CertCloudIDs []string `json:"cert_cloud_ids"`
}

// CreateListenerResp 创建监听器响应
type CreateListenerResp struct {
	Code    int32                   `json:"code"`
	Message string                  `json:"message"`
	Data    *CreateListenerRespData `json:"data"`
}

// CreateListenerRespData 创建监听器响应数据
type CreateListenerRespData struct {
	IDs []string `json:"ids"`
}

// UpdateListenerReq 更新监听器请求
type UpdateListenerReq struct {
	AccountID string                `json:"account_id"`
	Name      string                `json:"name"`
	Extension *UpdateListenerExtReq `json:"extension,omitempty"`
}

// UpdateListenerExtReq 更新监听器扩展配置
type UpdateListenerExtReq struct {
	Certificate *CertificateReq `json:"certificate,omitempty"`
}

// ListenerDetail 监听器详情
type ListenerDetail struct {
	ID              string          `json:"id"`
	Name            string          `json:"name"`
	CloudID         string          `json:"cloud_id"`
	Vendor          string          `json:"vendor"`
	AccountID       string          `json:"account_id"`
	BkBizID         int64           `json:"bk_biz_id"`
	LBID            string          `json:"lb_id"`
	CloudLBID       string          `json:"cloud_lb_id"`
	Protocol        string          `json:"protocol"`
	Port            int             `json:"port"`
	EndPort         int             `json:"end_port"`
	Scheduler       string          `json:"scheduler"`
	SessionType     string          `json:"session_type"`
	SessionExpire   int             `json:"session_expire"`
	TargetGroupID   string          `json:"target_group_id"`
	TargetGroupName string          `json:"target_group_name"`
	BindingStatus   string          `json:"binding_status"`
	Domain          string          `json:"domain"`
	URL             string          `json:"url"`
	SniSwitch       int             `json:"sni_switch"`
	Certificate     *CertificateReq `json:"certificate,omitempty"`
}

// GetListenerResp 查询监听器响应
type GetListenerResp struct {
	Code    int32           `json:"code"`
	Message string          `json:"message"`
	Data    *ListenerDetail `json:"data"`
}

// ListenerInfo 监听器列表项
type ListenerInfo struct {
	ID            string `json:"id"`
	CloudID       string `json:"cloud_id"`
	Name          string `json:"name"`
	Protocol      string `json:"protocol"`
	Port          int    `json:"port"`
	EndPort       int    `json:"end_port"`
	Scheduler     string `json:"scheduler"`
	TargetGroupID string `json:"target_group_id"`
	BindingStatus string `json:"binding_status"`
}

// BatchDeleteListenerReq 批量删除监听器请求
type BatchDeleteListenerReq struct {
	AccountID string   `json:"account_id"`
	IDs       []string `json:"ids"`
}

// BatchDeleteListenerResp 批量删除监听器响应
type BatchDeleteListenerResp struct {
	Code    int32  `json:"code"`
	Message string `json:"message"`
	Data    *struct {
		TaskManagementID string `json:"task_management_id"`
	} `json:"data"`
}

// ===================== TCloud Rules =====================

// CreateRuleItem 创建规则请求项
type CreateRuleItem struct {
	URL           string   `json:"url"`
	Domains       []string `json:"domains"`
	TargetGroupID string   `json:"target_group_id"`
	Scheduler     string   `json:"scheduler,omitempty"`
}

// BatchCreateRulesReq 批量创建规则请求
type BatchCreateRulesReq struct {
	Rules []CreateRuleItem `json:"rules"`
}

// BatchCreateRulesResp 创建规则响应
type BatchCreateRulesResp struct {
	Code    int32  `json:"code"`
	Message string `json:"message"`
}

// UpdateRuleReq 更新规则请求
type UpdateRuleReq struct {
	AccountID  string `json:"account_id,omitempty"`
	Scheduler  string `json:"scheduler,omitempty"`
	URL        string `json:"url,omitempty"`
	Domain     string `json:"domain,omitempty"`
	DomainRule string `json:"domain_rule,omitempty"`
}

// ListenerRuleInfo 监听器规则信息
type ListenerRuleInfo struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	CloudID            string   `json:"cloud_id"`
	LblID              string   `json:"lbl_id"`
	TargetGroupID      string   `json:"target_group_id"`
	CloudTargetGroupID string   `json:"cloud_target_group_id"`
	Domain             string   `json:"domain"`
	URL                string   `json:"url"`
	Scheduler          string   `json:"scheduler"`
	Domains            []string `json:"domains"`
}

// BatchDeleteRuleReq 批量删除规则请求
type BatchDeleteRuleReq struct {
	IDs []string `json:"rule_ids"`
}

// BatchDeleteRuleResp 批量删除规则响应
type BatchDeleteRuleResp struct {
	Code    int32  `json:"code"`
	Message string `json:"message"`
}

// ===================== Zone =====================

// ZoneInfo 可用区信息
type ZoneInfo struct {
	Name   string `json:"name"`
	NameCN string `json:"name_cn"`
	State  string `json:"state"`
	Region string `json:"region"`
}

// ===================== COS Bucket =====================

// CreateCOSBucketReq COS Bucket 创建请求
type CreateCOSBucketReq struct {
	BkBizID                   int64                      `json:"-"`
	AccountID                 string                     `json:"account_id"`
	Region                    string                     `json:"region"`
	Name                      string                     `json:"name"`
	Manager                   string                     `json:"manager"`
	BakManager                string                     `json:"bak_manager"`
	CreateBucketConfiguration *CreateBucketConfiguration `json:"create_bucket_configuration,omitempty"`
}

// CreateBucketConfiguration COS Bucket 配置
type CreateBucketConfiguration struct {
	BucketAZConfig string `json:"bucket_az_config,omitempty"`
}

// CreateCOSBucketResp COS Bucket 创建响应
type CreateCOSBucketResp struct {
	Result  bool                     `json:"result"`
	Code    int32                    `json:"code"`
	Message string                   `json:"message"`
	Data    *CreateCOSBucketRespData `json:"data"`
}

// CreateCOSBucketRespData COS Bucket 创建响应数据
type CreateCOSBucketRespData struct {
	CloudName string `json:"cloud_name"`
}

// ListCOSBucketsReq COS Bucket 列表查询请求
type ListCOSBucketsReq struct {
	BkBizID   int64  `json:"-"`
	AccountID string `json:"account_id"`
	Region    string `json:"region"`
}

// ListCOSBucketsResp COS Bucket 列表查询响应
type ListCOSBucketsResp struct {
	Result  bool                    `json:"result"`
	Code    int32                   `json:"code"`
	Message string                  `json:"message"`
	Data    *ListCOSBucketsRespData `json:"data"`
}

// ListCOSBucketsRespData COS Bucket 列表响应数据
type ListCOSBucketsRespData struct {
	Buckets []COSBucketInfo `json:"buckets"`
}

// COSBucketInfo COS Bucket 信息
type COSBucketInfo struct {
	CloudName    string `json:"cloud_name"`
	Region       string `json:"region"`
	CreationDate string `json:"creation_date"`
	BucketType   string `json:"bucket_type"`
}

// DeleteCOSBucketReq COS Bucket 删除请求
type DeleteCOSBucketReq struct {
	BkBizID   int64  `json:"-"`
	AccountID string `json:"account_id"`
	Region    string `json:"region"`
	CloudName string `json:"cloud_name"`
}

// HCMSimpleResp bk-hcm 简单响应（使用 result 字段判断成功）
type HCMSimpleResp struct {
	Result  bool        `json:"result"`
	Code    int32       `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

// ===================== 云账号 =====================

// ListAccountsReq 按业务查询云账号列表请求
// 对应 bk-hcm 的 list_account_by_bk_biz_id：GET /api/v1/cloud/accounts/bizs/{bk_biz_id}
type ListAccountsReq struct {
	BkBizID     int64  `json:"-"`
	AccountType string `json:"account_type,omitempty"`
}

// ListAccountsResp 云账号列表响应（data 为账号数组）
type ListAccountsResp struct {
	Result  bool          `json:"result"`
	Code    int32         `json:"code"`
	Message string        `json:"message"`
	Data    []AccountInfo `json:"data"`
}

// AccountInfo 云账号信息（仅保留下拉与联动所需字段，其余按需忽略）
type AccountInfo struct {
	ID     string `json:"id"`
	Vendor string `json:"vendor"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Site   string `json:"site"` // 站点：china=中国站、international=国际站
	// BkBizID 为账号主属业务（共享账号为 -1）；与业务的关联关系另见 RelUsageBizID
	BkBizID int64 `json:"bk_biz_id"`
	// RelUsageBizID 为账号关联使用的业务，业务维度查询时该字段才等于目标业务
	RelUsageBizID int64  `json:"rel_usage_biz_id"`
	Memo          string `json:"memo"` // 账号备注
}

// ==================== WOA CVM ====================

// CreateCVMApplyOrderReq WOA 申领请求
type CreateCVMApplyOrderReq struct {
	BkUsername   string        `json:"bk_username"`
	Follower     []string      `json:"follower,omitempty"`
	EnableNotice bool          `json:"enable_notice"`
	RequireType  int           `json:"require_type"`
	ExpectTime   string        `json:"expect_time"`
	Remark       string        `json:"remark,omitempty"`
	Suborders    []CVMSuborder `json:"suborders"`
}

// CVMSuborder WOA 申领子工单（单次仅支持 QCLOUDCVM）
type CVMSuborder struct {
	ResourceType      string  `json:"resource_type"` // 固定 "QCLOUDCVM"
	Replicas          int     `json:"replicas"`
	AntiAffinityLevel string  `json:"anti_affinity_level,omitempty"`
	EnableDiskCheck   bool    `json:"enable_disk_check,omitempty"`
	Remark            string  `json:"remark,omitempty"`
	Spec              CVMSpec `json:"spec"`
}

// CVMSpec QCLOUDCVM 规格
type CVMSpec struct {
	Region       string       `json:"region"`
	DeviceType   string       `json:"device_type,omitempty"`
	ImageID      string       `json:"image_id"`
	NetworkType  string       `json:"network_type"`
	VPC          string       `json:"vpc,omitempty"`
	Subnet       string       `json:"subnet,omitempty"`
	ChargeType   string       `json:"charge_type,omitempty"`
	ChargeMonths int          `json:"charge_months,omitempty"`
	SystemDisk   DiskObject   `json:"system_disk"`
	DataDisk     []DiskObject `json:"data_disk,omitempty"`
	Zones        []string     `json:"zones,omitempty"`
	ResAssign    int          `json:"res_assign,omitempty"`
}

// DiskObject 磁盘配置
type DiskObject struct {
	DiskType string `json:"disk_type"`
	DiskSize int    `json:"disk_size"`
	DiskNum  int    `json:"disk_num"`
}

// CreateCVMApplyOrderResp WOA 申领响应
type CreateCVMApplyOrderResp struct {
	Code    int32                        `json:"code"`
	Message string                       `json:"message"`
	Data    *CreateCVMApplyOrderRespData `json:"data"`
}

// CreateCVMApplyOrderRespData WOA 申领响应数据
type CreateCVMApplyOrderRespData struct {
	OrderID int `json:"order_id"`
}

// ListBizApplyOrdersReq WOA 业务资源申请单据列表查询请求
type ListBizApplyOrdersReq struct {
	OrderIDs     []int                  `json:"order_id,omitempty"`
	SuborderIDs  []string               `json:"suborder_id,omitempty"`
	BkUsernames  []string               `json:"bk_username,omitempty"`
	RequireTypes []int                  `json:"require_type,omitempty"`
	Stages       []string               `json:"stage,omitempty"`
	StartDate    string                 `json:"start,omitempty"`
	EndDate      string                 `json:"end,omitempty"`
	Page         ListBizApplyOrdersPage `json:"page"`
	GetProduct   bool                   `json:"get_product,omitempty"`
	Source       []string               `json:"source,omitempty"`
	ProductType  []string               `json:"product_type,omitempty"`
}

// ListBizApplyOrdersPage WOA 单据查询分页参数
type ListBizApplyOrdersPage struct {
	Start int `json:"start"`
	Limit int `json:"limit"`
}

// ListBizApplyOrdersResp WOA 业务资源申请单据列表查询响应
type ListBizApplyOrdersResp struct {
	Result  bool                    `json:"result"`
	Code    int32                   `json:"code"`
	Message string                  `json:"message"`
	Data    *ListBizApplyOrdersData `json:"data"`
}

// ListBizApplyOrdersData WOA 业务资源申请单据列表查询数据
type ListBizApplyOrdersData struct {
	Count int                 `json:"count"`
	Info  []BizApplyOrderInfo `json:"info"`
}

// BizApplyOrderInfo WOA 业务资源申请单据详情
type BizApplyOrderInfo struct {
	OrderID           int               `json:"order_id"`
	SuborderID        string            `json:"suborder_id"`
	BkBizID           int64             `json:"bk_biz_id"`
	BkUsername        string            `json:"bk_username"`
	RequireType       int               `json:"require_type"`
	ResourceType      string            `json:"resource_type"`
	ExpectTime        string            `json:"expect_time"`
	Remark            string            `json:"remark"`
	Source            string            `json:"source"`
	Spec              BizApplyOrderSpec `json:"spec"`
	AntiAffinityLevel string            `json:"anti_affinity_level"`
	Stage             string            `json:"stage"`
	Status            string            `json:"status"`
	OriginNum         int               `json:"origin_num"`
	TotalNum          int               `json:"total_num"`
	SuccessNum        int               `json:"success_num"`
	PendingNum        int               `json:"pending_num"`
	ProductNum        int               `json:"product_num"`
	CreateAt          string            `json:"create_at"`
	UpdateAt          string            `json:"update_at"`
	StartAt           string            `json:"start_at"`
	EndAt             string            `json:"end_at"`
}

// BizApplyOrderSpec WOA 业务资源申请单据规格详情
type BizApplyOrderSpec struct {
	Region      string `json:"region"`
	Zone        string `json:"zone"`
	DeviceGroup string `json:"device_group"`
	DeviceType  string `json:"device_type"`
	CPU         string `json:"cpu"`
	Mem         string `json:"mem"`
	Disk        string `json:"disk"`
	ImageID     string `json:"image_id"`
	Image       string `json:"image"`
	DiskSize    int    `json:"disk_size"`
	DiskType    string `json:"disk_type"`
	Network     string `json:"network"`
	NetworkType string `json:"network_type"`
	VPC         string `json:"vpc"`
	Subnet      string `json:"subnet"`
	OSType      string `json:"os_type"`
	RaidType    string `json:"raid_type"`
	ISP         string `json:"isp"`
	MountPath   string `json:"mount_path"`
	CPUProvider string `json:"cpu_provider"`
	Kernel      string `json:"kernel"`
	BkAssetID   string `json:"bk_asset_id"`
}

// ListDeviceApplyReq WOA 设备申请结果查询请求
type ListDeviceApplyReq struct {
	Filter filterExpression `json:"filter"`
	Page   listPage         `json:"page"`
}

// CVMInfo bk-hcm 业务下虚拟机信息（get_biz_cvm / list_biz_cvm 返回）
type CVMInfo struct {
	ID                   string   `json:"id"`
	CloudID              string   `json:"cloud_id"`
	Name                 string   `json:"name"`
	Vendor               string   `json:"vendor"`
	BkBizID              int64    `json:"bk_biz_id"`
	AccountID            string   `json:"account_id"`
	Region               string   `json:"region"`
	Zone                 string   `json:"zone"`
	Status               string   `json:"status"`
	MachineType          string   `json:"machine_type"`
	OSName               string   `json:"os_name"`
	PrivateIPv4Addresses []string `json:"private_ipv4_addresses,omitempty"`
	PrivateIPv6Addresses []string `json:"private_ipv6_addresses,omitempty"`
	PublicIPv4Addresses  []string `json:"public_ipv4_addresses,omitempty"`
	PublicIPv6Addresses  []string `json:"public_ipv6_addresses,omitempty"`
	RecycleStatus        string   `json:"recycle_status"`
	BkCloudID            int64    `json:"bk_cloud_id"`
	BkHostID             int64    `json:"bk_host_id"`
}

// getBizCvmResp get_biz_cvm 响应
type getBizCvmResp struct {
	Code    int32    `json:"code"`
	Message string   `json:"message"`
	Data    *CVMInfo `json:"data"`
}

// ListBizCvmsReq 业务下 CVM 列表查询条件（按 cloud_id / 内网 IP / 云账号反查，用于 CVM 导入纳管）
// CloudIDs 与 IP 至少提供一项；同时提供时按 and 语义过滤
type ListBizCvmsReq struct {
	CloudIDs  []string
	IP        string
	AccountID string
}

// ListDeviceApplyResp WOA 设备申请结果查询响应
type ListDeviceApplyResp struct {
	Result  bool                 `json:"result"`
	Code    int32                `json:"code"`
	Message string               `json:"message"`
	Data    *ListDeviceApplyData `json:"data"`
}

// ListDeviceApplyData WOA 设备申请结果查询数据
type ListDeviceApplyData struct {
	Count int               `json:"count"`
	Info  []DeviceApplyInfo `json:"info"`
}

// DeviceApplyInfo WOA 设备申请结果详情
type DeviceApplyInfo struct {
	OrderID      int    `json:"order_id"`
	SuborderID   string `json:"suborder_id"`
	GenerateID   string `json:"generate_id"`
	BkBizID      int64  `json:"bk_biz_id"`
	BkUsername   string `json:"bk_username"`
	BkHostID     int64  `json:"bk_host_id"`
	IP           string `json:"ip"`
	AssetID      string `json:"asset_id"`
	InstanceID   string `json:"instance_id"`
	RequireType  int    `json:"require_type"`
	ResourceType string `json:"resource_type"`
	DeviceType   string `json:"device_type"`
	ZoneName     string `json:"zone_name"`
	ZoneID       int64  `json:"zone_id"`
	CloudZone    string `json:"cloud_zone"`
	CloudRegion  string `json:"cloud_region"`
	ModuleName   string `json:"module_name"`
	RackID       string `json:"rack_id"`
	IsDelivered  bool   `json:"is_delivered"`
	OwnerIP      string `json:"owner_ip"`
	CreateAt     string `json:"create_at"`
	UpdateAt     string `json:"update_at"`
}

// CreateCVMRecycleOrderReq WOA 回收请求
type CreateCVMRecycleOrderReq struct {
	AssetIDs            []string `json:"asset_ids,omitempty"`
	BkHostIDs           []int64  `json:"bk_host_ids,omitempty"`
	IPs                 []string `json:"ips,omitempty"`
	RecycleTypeSequence []int    `json:"recycle_type_sequence,omitempty"`
	Remark              string   `json:"remark,omitempty"`
}

// CreateCVMRecycleOrderResp WOA 回收响应
type CreateCVMRecycleOrderResp struct {
	Code    int32                          `json:"code"`
	Message string                         `json:"message"`
	Data    *CreateCVMRecycleOrderRespData `json:"data"`
}

// CreateCVMRecycleOrderRespData WOA 回收响应数据
type CreateCVMRecycleOrderRespData struct {
	OrderID int `json:"order_id"`
}

// ===================== Task Management =====================

// 任务管理状态（异步任务终态之外均视为执行中）。
const (
	TaskManagementSuccess        = "success"
	TaskManagementFailed         = "failed"
	TaskManagementDeliverPartial = "deliver_partial"
	TaskManagementCancel         = "cancel"
)

// TaskManagementState 任务管理单状态
type TaskManagementState struct {
	ID    string `json:"id"`
	State string `json:"state"`
}
