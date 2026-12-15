// Package model 定义 SaaS 独立数据库的数据模型（统一以 saas_ 前缀命名，严格独立于 bkenv 数据库）。
package model

import "time"

const (
	// ReservationStatusReserved 表示区表已保留、等待重建复用。
	ReservationStatusReserved = "reserved"
	// ReservationStatusClaimed 表示区表已被新环境认领复用。
	ReservationStatusClaimed = "claimed"
	// ReservationStatusReleased 表示区表已被主动释放。
	ReservationStatusReleased = "released"
	// ReservationStatusExpired 表示区表已超过保留到期时间。
	ReservationStatusExpired = "expired"
)

// ScenePack 对应 saas_scene_packs 表，定义不同业务形态的场景配置包。
type ScenePack struct {
	ID          uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	PackID      string    `gorm:"column:pack_id;type:varchar(64);not null;uniqueIndex:uk_pack_id" json:"pack_id"`
	Code        string    `gorm:"column:code;type:varchar(64);not null;uniqueIndex:uk_code" json:"code"`
	Name        string    `gorm:"column:name;type:varchar(128);not null" json:"name"`
	Category    string    `gorm:"column:category;type:varchar(64);not null" json:"category"`
	DefaultView string    `gorm:"column:default_view;type:varchar(32);not null;default:workbench" json:"default_view"`
	SpecJSON    string    `gorm:"column:spec_json;type:mediumtext;not null" json:"spec_json"`
	Version     int       `gorm:"column:version;not null;default:1" json:"version"`
	Enabled     bool      `gorm:"column:enabled;not null;default:true" json:"enabled"`
	CreatedBy   string    `gorm:"column:created_by;type:varchar(64);not null;default:''" json:"created_by"`
	UpdatedBy   string    `gorm:"column:updated_by;type:varchar(64);not null;default:''" json:"updated_by"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime;not null" json:"created_at"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime;not null" json:"updated_at"`
}

// TableName 指定 ScenePack 的物理表名。
func (ScenePack) TableName() string {
	return "saas_scene_packs"
}

// SpaceSceneBinding 对应 saas_space_scene_bindings 表，记录空间与场景配置包的绑定关系。
type SpaceSceneBinding struct {
	ID         uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	SpaceID    string    `gorm:"column:space_id;type:varchar(64);not null;uniqueIndex:uk_space_pack,priority:1;index:idx_space_id" json:"space_id"` //nolint:lll
	PackID     string    `gorm:"column:pack_id;type:varchar(64);not null;uniqueIndex:uk_space_pack,priority:2" json:"pack_id"`                      //nolint:lll
	IsDefault  bool      `gorm:"column:is_default;not null;default:false" json:"is_default"`
	ConfigJSON string    `gorm:"column:config_json;type:mediumtext;not null" json:"config_json"`
	UpdatedBy  string    `gorm:"column:updated_by;type:varchar(64);not null;default:''" json:"updated_by"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime;not null" json:"created_at"`
	UpdatedAt  time.Time `gorm:"column:updated_at;autoUpdateTime;not null" json:"updated_at"`
}

// TableName 指定 SpaceSceneBinding 的物理表名。
func (SpaceSceneBinding) TableName() string {
	return "saas_space_scene_bindings"
}

// TcaplusZoneReservation 对应 saas_tcaplus_zone_reservations 表，记录销毁保留的 Tcaplus 区表信息。
type TcaplusZoneReservation struct {
	ID            uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	ReservationID string    `gorm:"column:reservation_id;type:varchar(64);not null;uniqueIndex:uk_reservation_id" json:"reservation_id"`        //nolint:lll
	SpaceID       string    `gorm:"column:space_id;type:varchar(64);not null;index:idx_space_biz_key_status,priority:1" json:"space_id"`        //nolint:lll
	BizEnvKey     string    `gorm:"column:biz_env_key;type:varchar(128);not null;index:idx_space_biz_key_status,priority:2" json:"biz_env_key"` //nolint:lll
	SourceEnvID   string    `gorm:"column:source_env_id;type:varchar(64);not null" json:"source_env_id"`
	AppID         int64     `gorm:"column:app_id;not null;index:idx_zone_lookup,priority:1" json:"app_id"`
	SetID         int64     `gorm:"column:set_id;not null;index:idx_zone_lookup,priority:2" json:"set_id"`
	ZoneID        int       `gorm:"column:zone_id;not null;index:idx_zone_lookup,priority:3" json:"zone_id"`
	SchemaMeta    string    `gorm:"column:schema_meta;type:text" json:"schema_meta"`
	Status        string    `gorm:"column:status;type:varchar(32);not null;index:idx_space_biz_key_status,priority:3;index:idx_zone_lookup,priority:4" json:"status"` //nolint:lll
	ClaimedEnvID  string    `gorm:"column:claimed_env_id;type:varchar(64);not null;default:''" json:"claimed_env_id"`
	ExpireAt      time.Time `gorm:"column:expire_at;not null" json:"expire_at"`
	CreatedBy     string    `gorm:"column:created_by;type:varchar(64);not null;default:''" json:"created_by"`
	CreatedAt     time.Time `gorm:"column:created_at;autoCreateTime;not null" json:"created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at;autoUpdateTime;not null" json:"updated_at"`
}

// TableName 指定 TcaplusZoneReservation 的物理表名。
func (TcaplusZoneReservation) TableName() string {
	return "saas_tcaplus_zone_reservations"
}

// EnvExtension 对应 saas_env_extensions 表，存储环境业务侧扩展元数据（不复制底层资源状态）。
type EnvExtension struct {
	ID             uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	SpaceID        string    `gorm:"column:space_id;type:varchar(64);not null;index:idx_space_pack,priority:1" json:"space_id"` //nolint:lll
	EnvID          string    `gorm:"column:env_id;type:varchar(64);not null;uniqueIndex:uk_env_id" json:"env_id"`
	PackID         string    `gorm:"column:pack_id;type:varchar(64);not null;default:'';index:idx_space_pack,priority:2" json:"pack_id"` //nolint:lll
	BizEnvKey      string    `gorm:"column:biz_env_key;type:varchar(128);not null;default:''" json:"biz_env_key"`
	CurrentVerLine string    `gorm:"column:current_ver_line;type:varchar(255);not null;default:''" json:"current_ver_line"`
	CurrentBuild   string    `gorm:"type:varchar(255);not null;default:''" json:"current_build"`
	TargetBranch   string    `gorm:"type:varchar(255);not null;default:''" json:"target_branch"`
	TargetVersion  string    `gorm:"type:varchar(255);not null;default:''" json:"target_version"`
	ReleaseTaskID  string    `gorm:"type:varchar(64);not null;default:''" json:"release_task_id"`
	ReleaseStatus  string    `gorm:"type:varchar(32);not null;default:''" json:"release_status"`
	LastTaskID     string    `gorm:"column:last_task_id;type:varchar(64);not null;default:''" json:"last_task_id"`
	TagsJSON       string    `gorm:"column:tags_json;type:text" json:"tags_json"`
	UpdatedBy      string    `gorm:"column:updated_by;type:varchar(64);not null;default:''" json:"updated_by"`
	CreatedAt      time.Time `gorm:"column:created_at;autoCreateTime;not null" json:"created_at"`
	UpdatedAt      time.Time `gorm:"column:updated_at;autoUpdateTime;not null" json:"updated_at"`
}

// 发布状态由已有任务详情对账，成功时同步最后生效的版本线与构建。
const (
	ReleaseRunning   = "running"
	ReleaseSucceeded = "succeeded"
	ReleaseFailed    = "failed"
	ReleaseCancelled = "cancelled"
)

// TableName 指定 EnvExtension 的物理表名。
func (EnvExtension) TableName() string {
	return "saas_env_extensions"
}

// AllModels 返回 SaaS 独立库中需要由 AutoMigrate 管理的全部表模型。
func AllModels() []any {
	return []any{
		&ScenePack{},
		&SpaceSceneBinding{},
		&TcaplusZoneReservation{},
		&EnvExtension{},
	}
}
