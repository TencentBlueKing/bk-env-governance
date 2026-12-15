package types

const (
	// ComponentTypeES Elasticsearch 组件（基于蓝鲸 DBM）
	ComponentTypeES ComponentType = "es"
)

// DBMESConfig DBM ES managed 实例创建配置（翻译层输入）。
type DBMESConfig struct {
	BkBizID      int    `json:"bk_biz_id" mapstructure:"bk_biz_id" validate:"required"`
	DBAppAbbr    string `json:"db_app_abbr" mapstructure:"db_app_abbr" validate:"required"`
	ClusterName  string `json:"cluster_name" mapstructure:"cluster_name" validate:"required"`
	DBVersion    string `json:"db_version,omitempty" mapstructure:"db_version"`
	Spec         string `json:"spec,omitempty" mapstructure:"spec"`
	BkCloudID    int    `json:"bk_cloud_id,omitempty" mapstructure:"bk_cloud_id"`
	CityCode     string `json:"city_code,omitempty" mapstructure:"city_code"`
	Remark       string `json:"remark,omitempty" mapstructure:"remark"`
	MasterSpecID int    `json:"master_spec_id,omitempty" mapstructure:"master_spec_id"`
	MasterCount  int    `json:"master_count,omitempty" mapstructure:"master_count"`
	HotSpecID    int    `json:"hot_spec_id,omitempty" mapstructure:"hot_spec_id"`
	HotCount     int    `json:"hot_count,omitempty" mapstructure:"hot_count"`
	ColdSpecID   int    `json:"cold_spec_id,omitempty" mapstructure:"cold_spec_id"`
	ColdCount    int    `json:"cold_count,omitempty" mapstructure:"cold_count"`
	ClientSpecID int    `json:"client_spec_id,omitempty" mapstructure:"client_spec_id"`
	ClientCount  int    `json:"client_count,omitempty" mapstructure:"client_count"`
}

// DBMESOutput DBM ES 输出。
type DBMESOutput struct {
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
	Remark           string        `json:"remark,omitempty"`
	Status           UnifiedStatus `json:"status"`
}
