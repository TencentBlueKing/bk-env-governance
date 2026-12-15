package types

// ComponentTypeMySQLAccount DBM MySQL 账号授权组件（基于蓝鲸 DBM 账号/授权接口）。
const ComponentTypeMySQLAccount ComponentType = "mysql_account"

// DBMSourceIP 机器授权来源机器信息。
type DBMSourceIP struct {
	// IP 来源机器 IP
	IP string `json:"ip" mapstructure:"ip"`
	// BkHostID CMDB 主机 ID
	BkHostID int `json:"bk_host_id,omitempty" mapstructure:"bk_host_id"`
}

// DBMMySQLAccountSection 账号信息分段（对应 DBM「新建账号」）。
type DBMMySQLAccountSection struct {
	// AccountUser 账号名
	AccountUser string `json:"account_user" mapstructure:"account_user"`
	// AccountPassword 账号密码（支持明文或国密加密密文）
	AccountPassword string `json:"account_password" mapstructure:"account_password"`
}

// DBMMySQLRuleSection 授权规则分段（对应 DBM「授权规则」：访问 DB + 权限）。
type DBMMySQLRuleSection struct {
	// AccessDB 访问 DB，% 代表全部
	AccessDB string `json:"access_db" mapstructure:"access_db"`
	// PrivDML DML 权限，逗号分隔，如 select,insert,update,delete
	PrivDML string `json:"priv_dml,omitempty" mapstructure:"priv_dml"`
	// PrivDDL DDL 权限，逗号分隔，如 create,alter,drop
	PrivDDL string `json:"priv_ddl,omitempty" mapstructure:"priv_ddl"`
	// PrivGlob 全局权限，逗号分隔，如 file,trigger,event
	PrivGlob string `json:"priv_glob,omitempty" mapstructure:"priv_glob"`
}

// DBMMySQLAuthorizeSection 集群授权分段（对应 DBM「添加授权」：来源机器授权到目标集群）。
type DBMMySQLAuthorizeSection struct {
	// ClusterType 目标集群类型（如 tendbha / tendbsingle）
	ClusterType string `json:"cluster_type,omitempty" mapstructure:"cluster_type"`
	// ClusterIDs 目标 DBM 集群 ID 列表
	ClusterIDs []int `json:"cluster_ids,omitempty" mapstructure:"cluster_ids"`
	// TargetInstances 目标实例域名列表
	TargetInstances []string `json:"target_instances,omitempty" mapstructure:"target_instances"`
	// SourceIPs 来源机器列表
	SourceIPs []DBMSourceIP `json:"source_ips,omitempty" mapstructure:"source_ips"`
}

// DBMMySQLAccountConfig 用户面对的 MySQL 账号授权 managed 创建输入。
//
// 分三段（与 DBM 原生操作一致）：
//   - account：创建账号（create_account）
//   - rule：授权规则（add_account_rule，访问 DB + 权限）
//   - authorize：集群授权（MYSQL_AUTHORIZE_RULES，可选，异步工单）
type DBMMySQLAccountConfig struct {
	// BkBizID 蓝鲸业务 ID
	BkBizID int `json:"bk_biz_id" mapstructure:"bk_biz_id" validate:"required"`
	// Account 账号信息
	Account DBMMySQLAccountSection `json:"account" mapstructure:"account"`
	// Rule 授权规则
	Rule DBMMySQLRuleSection `json:"rule" mapstructure:"rule"`
	// Authorize 集群授权（可选）
	Authorize DBMMySQLAuthorizeSection `json:"authorize" mapstructure:"authorize"`
}

// DBMMySQLAccountOutput DBM MySQL 账号授权输出。
type DBMMySQLAccountOutput struct {
	// AccountID 账号 ID
	AccountID int `json:"account_id,omitempty"`
	// AccountUser 账号名
	AccountUser string `json:"account_user,omitempty"`
	// AccessDB 访问 DB
	AccessDB string `json:"access_db,omitempty"`
	// RuleIDs 授权规则 ID 列表（删除时需要）
	RuleIDs []int `json:"rule_ids,omitempty"`
	// AuthorizeTicketID 机器授权工单 ID
	AuthorizeTicketID string `json:"authorize_ticket_id,omitempty"`
	// AuthorizeTicketURL 机器授权工单详情链接
	AuthorizeTicketURL string `json:"authorize_ticket_url,omitempty"`
	// Status 统一状态
	Status UnifiedStatus `json:"status"`
}
