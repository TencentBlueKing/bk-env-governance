package model

import "time"

// 子资源状态取值。
const (
	SubResourceStatusCreating = "creating"
	SubResourceStatusRunning  = "running"
	SubResourceStatusUpdating = "updating"
	SubResourceStatusDeleting = "deleting"
	SubResourceStatusFailed   = "failed"
)

// ComponentSubResource 记录父组件内部由策略展开出的子资源（如 CLB 的 listener/rule/rs、MySQL 的 account）。
// 子资源不作为环境 DAG 节点；表由平台统一读写，插件不直接访问。
// Spec 是上次执行成功、外部已确认的配置，作为子资源比对的唯一基准。
// 删除子资源为物理删除，避免软删除残留行占用 (parent_component_id, sub_type, slot_key) 唯一键。
//
// 子资源按两个维度归属：ParentComponentID 是持有云资源的物理宿主组件，OwnerComponentID 是声明策略并负责
// 该子资源生命周期的策略归属组件。多个组件共用同一物理宿主时，各自只比对、回收自己归属的子资源。
type ComponentSubResource struct {
	ID                string `gorm:"primaryKey;size:64" json:"id"`
	ParentComponentID string `gorm:"size:64;not null;uniqueIndex:uk_parent_type_key,priority:1;uniqueIndex:uk_parent_pool_value,priority:1" json:"parent_component_id"` //nolint:lll // gorm 多索引标签不可拆行
	// OwnerComponentID 策略归属组件 ID；独立组件与物理宿主相同
	OwnerComponentID string `gorm:"size:64;not null;default:'';index" json:"owner_component_id"`
	// AllocPool 独占值所属分配池，由插件定义（如 CLB 监听器端口的 port/tcp）；不占用独占值时为空
	AllocPool string `gorm:"size:32;uniqueIndex:uk_parent_pool_value,priority:2" json:"alloc_pool,omitempty"`
	// AllocValue 子资源在分配池中实际占用的值，指定值与平台分配值都写入；不占用独占值时为空
	AllocValue *int `gorm:"uniqueIndex:uk_parent_pool_value,priority:3" json:"alloc_value,omitempty"`
	// ParentSubID 上级子资源 ID，如 rule 所属的 listener、rs 所属的 target_group；直接挂在父组件下时为空
	ParentSubID string `gorm:"size:64;index" json:"parent_sub_id,omitempty"`
	SubType     string `gorm:"size:64;not null;uniqueIndex:uk_parent_type_key,priority:2" json:"sub_type"`
	// SlotKey 子资源身份键，如 listener 的 "HTTP-80"、rs 的 "tg1/ins-a:8080"
	SlotKey string `gorm:"size:255;not null;uniqueIndex:uk_parent_type_key,priority:3" json:"slot_key"`
	// PolicyKey 产生该子资源的单条策略 key（每个子资源只来自一条策略）
	PolicyKey string `gorm:"size:255;not null;index" json:"policy_key"`
	// Spec 上次执行成功、外部已确认的配置；首次创建尚未成功时为空
	Spec JSON `gorm:"type:json" json:"spec,omitempty"`
	// Observed 插件返回的实际状态，含云上资源 ID
	Observed JSON `gorm:"type:json" json:"observed,omitempty"`
	// Status creating / running / updating / deleting / failed
	Status string `gorm:"size:32" json:"status"`
	// Pending 未完成的外部异步工单，结构见 SubResourcePending
	Pending       JSON      `gorm:"type:json" json:"pending,omitempty"`
	StatusMessage string    `gorm:"type:text" json:"status_message,omitempty"`
	CreatedAt     time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt     time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

// TableName returns the table name for ComponentSubResource.
func (ComponentSubResource) TableName() string {
	return "component_sub_resources"
}

// Owner 返回策略归属组件 ID；未记录归属时视为物理宿主自身。
func (s *ComponentSubResource) Owner() string {
	if s.OwnerComponentID != "" {
		return s.OwnerComponentID
	}
	return s.ParentComponentID
}

// SubResourcePending 描述子资源未完成的外部异步工单，存于 ComponentSubResource.Pending。
type SubResourcePending struct {
	Op        string         `json:"op"`
	Ticket    string         `json:"ticket"`
	Spec      map[string]any `json:"spec,omitempty"`
	StartedAt time.Time      `json:"started_at"`
}
