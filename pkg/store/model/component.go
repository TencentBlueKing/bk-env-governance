// Package model defines database models for the application.
package model

import (
	"encoding/json"
	"time"
)

const (
	metadataKeyRetryControl        = "retry_control"
	metadataKeyCreateCommitted     = "create_committed"
	metadataKeyAfterHookPendingEvt = "after_hook_pending_event"
)

// 空间级组件单步任务的任务类型（写入任务变量 task_type），task-server 按此分派任务结束回调。
const (
	TaskTypeSpaceScopedDeploy  = "space_scoped_deploy"
	TaskTypeSpaceScopedDestroy = "space_scoped_destroy"
	// TaskVarSpaceScopedComponentID 空间级组件任务变量中的组件 ID，供任务结束回调定位组件。
	TaskVarSpaceScopedComponentID = "space_scoped_component_id"
)

// ComponentTemplate represents a component template definition.
type ComponentTemplate struct {
	BaseModel
	AuditFields

	// TemplateID is the business ID (globally unique)
	TemplateID string `gorm:"size:64;uniqueIndex;not null" json:"template_id"`
	// SpaceID is the space business ID (same as Space.SpaceID, e.g. space-{uuid})
	SpaceID string `gorm:"size:64;index" json:"space_id"`
	// Name is the template name
	Name string `gorm:"size:128;index;not null" json:"name"`
	// DisplayName is the human-readable name
	DisplayName string `gorm:"size:256" json:"display_name"`
	// Description describes the template
	Description string `gorm:"type:text" json:"description"`
	// Version is the template version
	Version string `gorm:"size:32;not null" json:"version"`

	// Category classifies the component type.
	// infrastructure, middleware, config, access, observability, application
	Category string `gorm:"size:64;index" json:"category"`
	// Provider identifies the component provider (system/DBM/Tencent)
	Provider string `gorm:"size:64;index" json:"provider"`
	// ComponentType identifies the type of component (e.g., mysql, redis)
	ComponentType string `gorm:"size:64;index" json:"component_type"`
	// Icon is the URL to the component icon
	Icon string `gorm:"size:512" json:"icon,omitempty"`

	// Schema definitions
	InputSchema  JSON `gorm:"type:json" json:"input_schema,omitempty"`
	OutputSchema JSON `gorm:"type:json" json:"output_schema,omitempty"`
	// Lifecycle defines the component lifecycle operations
	Lifecycle JSON `gorm:"type:json" json:"lifecycle,omitempty"`

	// Status indicates if the template is usable
	Status string `gorm:"size:32;default:'draft'" json:"status"` // draft, published, deprecated
	// Enabled indicates if the template is enabled
	Enabled bool `gorm:"default:true" json:"enabled"`

	// Tags for categorization
	Tags StringSlice `gorm:"type:json" json:"tags,omitempty"`
	// Metadata stores additional information
	Metadata JSON `gorm:"type:json" json:"metadata,omitempty"`

	// Derivation capability configuration
	AllowDerivation          bool `gorm:"default:false" json:"allow_derivation"` // Whether to allow derivation
	DerivationSchema         JSON `gorm:"type:json" json:"derivation_schema,omitempty"`
	DerivationOutputMappings JSON `gorm:"type:json" json:"derivation_output_mappings,omitempty"`
	DerivationLifecycle      JSON `gorm:"type:json" json:"derivation_lifecycle,omitempty"`

	// ComponentTypeDependencies defines which component types this template can depend on
	// Deprecated: 类型约束已移除，该字段保留仅用于向后兼容，不再参与业务逻辑
	ComponentTypeDependencies StringSlice `gorm:"type:json" json:"component_type_dependencies,omitempty"`

	// InstanceTypes defines lifecycle actions per instance type (managed/imported/derived)
	InstanceTypes JSON `gorm:"type:json" json:"instance_types,omitempty"`

	// Layer 模板层级：resource / component / application，空表示存量模板未声明
	Layer string `gorm:"size:32" json:"layer,omitempty"`
	// SubResourceTypes 子资源类型声明（JSON 数组，元素为 proto SubResourceTypeDefinition 的 camelCase 形式）
	SubResourceTypes JSON `gorm:"type:json" json:"sub_resource_types,omitempty"`
	// PolicyContracts 策略契约声明（JSON 数组，元素为 proto PolicyContractDefinition 的 camelCase 形式）
	PolicyContracts JSON `gorm:"type:json" json:"policy_contracts,omitempty"`
	// Application 应用定义（仅 layer=application，JSON 对象，为 proto ApplicationDefinition 的 camelCase 形式）
	Application JSON `gorm:"type:json" json:"application,omitempty"`
}

// TableName returns the table name for ComponentTemplate.
func (ComponentTemplate) TableName() string {
	return "component_templates"
}

// IsPublished returns true if the template is published and enabled.
func (t *ComponentTemplate) IsPublished() bool {
	return t.Status == StatusPublished && t.Enabled
}

// AllowsNewInstance 是 SaveCanvas 与 CLI apply 共用的模板新建校验：
// 只有 published 模板允许创建实例；deprecated 模板仅保留存量实例。
// enabled 由模板解析层（ListTemplateCandidates）另行把关，此处保持状态口径单一。
func (t *ComponentTemplate) AllowsNewInstance() bool {
	return t.Status == StatusPublished
}

// SupportsExistingInstance 表示模板仍可用于存量实例的查看、修改与删除。
// deprecated 模板的存量实例不能被保存编排或 apply 连带阻断。
func (t *ComponentTemplate) SupportsExistingInstance() bool {
	return t.Enabled && (t.Status == StatusPublished || t.Status == StatusDeprecated)
}

// PluginService 返回承载该模板的插件服务名：模板注册时写入 metadata["source"]，缺省为 platform-plugin。
// 用于尚未创建实例（如画布保存中的新组件）时的插件路由。
func (t *ComponentTemplate) PluginService() string {
	return pluginServiceFromMetadata(t.Metadata)
}

func pluginServiceFromMetadata(raw JSON) string {
	if len(raw) > 0 {
		var meta map[string]any
		if err := json.Unmarshal(raw, &meta); err == nil {
			if src, ok := meta["source"].(string); ok && src != "" {
				return src
			}
		}
	}
	return "platform-plugin"
}

// PendingChangeType constants define the types of pending changes.
const (
	// PendingChangeTypeConfigUpdate indicates the component config has been updated (not yet deployed).
	PendingChangeTypeConfigUpdate = "config_update"
	// PendingChangeTypeAdd indicates a new component to be added (not yet deployed).
	PendingChangeTypeAdd = "add"
	// PendingChangeTypeRemove indicates a component to be removed (not yet deployed).
	PendingChangeTypeRemove = "remove"
)

// ComponentInstance represents a deployed component instance.
type ComponentInstance struct {
	BaseModel
	AuditFields

	// ComponentID is the business ID (globally unique)
	ComponentID string `gorm:"size:64;uniqueIndex;not null" json:"component_id"`
	// SpaceID is the space business ID (same as Space.SpaceID, e.g. space-{uuid})
	SpaceID string `gorm:"size:64;index;not null" json:"space_id"`
	// EnvironmentID is the ID of the environment (null for shared components)
	EnvironmentID *uint64 `gorm:"index" json:"environment_id,omitempty"`

	// Template reference
	TemplateID      string `gorm:"size:64;index" json:"template_id"`
	TemplateVersion string `gorm:"size:32" json:"template_version"`

	// Name is the instance name
	Name string `gorm:"size:128;index;not null" json:"name"`
	// DisplayName is the human-readable name
	DisplayName string `gorm:"size:256" json:"display_name"`
	// Description describes the component
	Description string `gorm:"type:text" json:"description,omitempty"`

	// InstanceType indicates how the instance was created
	InstanceType string `gorm:"size:32;default:'managed'" json:"instance_type"` // managed, imported, derived, reference
	// SourceComponentID 环境引用实例绑定的空间级公共组件 ID（instance_type=reference 时有值），引用关系按此列实时查询
	SourceComponentID string `gorm:"size:64;index" json:"source_component_id,omitempty"`
	// Category is inherited from template
	Category string `gorm:"size:64;index" json:"category"`
	// Provider is inherited from template (system/DBM/Tencent)
	Provider string `gorm:"size:64;index" json:"provider"`
	// ComponentType is inherited from template (e.g., mysql, redis)
	ComponentType string `gorm:"size:64;index" json:"component_type"`

	// Configuration - Dual-state storage for draft support
	InputConfig   JSON `gorm:"type:json" json:"input_config,omitempty"`   // 已部署配置（当前生效）
	DesiredConfig JSON `gorm:"type:json" json:"desired_config,omitempty"` // 期望配置（待部署草稿）
	OutputValues  JSON `gorm:"type:json" json:"output_values,omitempty"`
	// 自定义属性，与 input_config / desired_config 完全分离；不复用 metadata（其 retry_control 命名空间由 task 层独占写入）。
	CustomAttributes JSON `gorm:"type:json" json:"custom_attributes,omitempty"`

	// Pending change tracking
	HasPendingChanges bool `gorm:"default:false;index:idx_env_pending;index:idx_space_pending" json:"has_pending_changes"`
	// config_update/add/remove
	PendingChangeType string `gorm:"size:32" json:"pending_change_type,omitempty"`
	// LastEditedAt is the last edit time.
	LastEditedAt *time.Time `json:"last_edited_at,omitempty"`
	// LastEditedBy is the last editor.
	LastEditedBy string `gorm:"size:64" json:"last_edited_by,omitempty"`
	// SpecVersion 草稿乐观锁版本号，每次保存或放弃草稿加一
	SpecVersion int64 `gorm:"default:0;not null" json:"spec_version"`

	// Status tracking
	// creating, running, updating, stopped, failed, deleting, degraded
	Status string `gorm:"size:32;default:'creating';index" json:"status"`
	// StatusMessage records the latest status description.
	StatusMessage string `gorm:"type:text" json:"status_message,omitempty"`
	HealthStatus  string `gorm:"size:32;default:'unknown'" json:"health_status"` // healthy, unhealthy, unknown
	HealthMessage string `gorm:"type:text" json:"health_message,omitempty"`

	// Health check tracking
	LastHealthCheckAt *time.Time `json:"last_health_check_at,omitempty"`

	// ExternalInfo stores additional resource information (e.g., resource_id, provider, region, endpoint)
	ExternalInfo JSON `gorm:"type:json" json:"external_info,omitempty"`

	// Dependencies (JSON array of ComponentDependency)
	Dependencies JSON `gorm:"type:json" json:"dependencies,omitempty"`
	// SharedRefs stores environment IDs that reference this shared component
	SharedRefs StringSlice `gorm:"type:json" json:"shared_refs,omitempty"`

	// Derivation fields (for derived instances)
	Derivation       JSON `gorm:"type:json" json:"derivation,omitempty"` // DerivationInfo for instance_type=derived
	DerivedInstances JSON `gorm:"type:json" json:"derived_instances,omitempty"`

	// Metadata stores additional information
	Metadata JSON `gorm:"type:json" json:"metadata,omitempty"`

	// ConfigSetRefs 生效配置（input_config）发布时使用的配置集文件版本；删除组件时按此版本展开引用
	ConfigSetRefs ConfigSetRefs `gorm:"column:configset_refs;type:json" json:"configset_refs,omitempty"`
}

// TableName returns the table name for ComponentInstance.
func (ComponentInstance) TableName() string {
	return "component_instances"
}

// IsHealthy returns true if the component is healthy.
func (c *ComponentInstance) IsHealthy() bool {
	return c.HealthStatus == HealthStatusHealthy
}

// IsRunning returns true if the component is running.
func (c *ComponentInstance) IsRunning() bool {
	return c.Status == StatusRunning
}

// IsSpaceScoped returns true if the component belongs to a space and is not
// bound to any environment (environment_id is nil). nil receiver returns false.
func (c *ComponentInstance) IsSpaceScoped() bool {
	return c != nil && c.EnvironmentID == nil
}

// ComponentDependency represents a dependency between components.
// This is stored as JSON in ComponentInstance.Dependencies.
//
// Mappings 最初设计为依赖边上的 output→input 映射
// （见 docs/services/05-dependency-service.md、DAG FR-011 / UI 00007 §2.7）。
// 该路径从未落地：画布/运行时不消费 Mappings；
// 实际传值写在 input_config / desired_config 的 Go 模板引用中
// （如 "{{ .mysql.host }}"）；CanvasDependency 无 mappings 字段；
// specToModelDeps 与 dependenciesToProto 会丢弃 Mappings。
// 倾向删除 Mappings（及 DependencyMapping），保持单一真相源——
// 不要在 input_config 模板之外再复活第二套传值机制。
type ComponentDependency struct {
	ComponentID  string `json:"component_id"`
	ComponentRef string `json:"component_ref"`
	IsRequired   bool   `json:"is_required"`
	// Deprecated：倾向删除。有设计未使用，见上方类型注释。
	Mappings []DependencyMapping `json:"mappings,omitempty"`
}

// DependencyMapping 将上游输出表达式映射到下游输入字段。
// Deprecated：倾向与 ComponentDependency.Mappings 一并删除（双真相源风险）。
type DependencyMapping struct {
	TargetField      string `json:"target_field"`
	SourceExpression string `json:"source_expression"`
	DefaultValue     string `json:"default_value,omitempty"`
}

// DerivationInfo contains information about a derived instance.
// This is stored as JSON in ComponentInstance.Derivation
type DerivationInfo struct {
	SourceComponentID string     `json:"source_component_id"` // Source shared component ID
	Config            JSON       `json:"config,omitempty"`    // Derivation config (isolation parameters)
	DerivedAt         *time.Time `json:"derived_at,omitempty"`
}

// DerivedInstanceRef references a derived instance.
// This is stored as JSON array in ComponentInstance.DerivedInstances
type DerivedInstanceRef struct {
	ComponentID      string     `json:"component_id"`                // Derived instance component ID
	EnvironmentID    string     `json:"environment_id"`              // Derived instance environment ID
	DerivationConfig JSON       `json:"derivation_config,omitempty"` // Derivation config
	DerivedAt        *time.Time `json:"derived_at,omitempty"`
}

// DerivationLifecycle defines the lifecycle actions for derivation.
type DerivationLifecycle struct {
	Derive   *ActionDefinition `json:"derive,omitempty"`   // Action to execute when creating derived instance
	Underive *ActionDefinition `json:"underive,omitempty"` // Action to execute when deleting derived instance
}

// ActionDefinition defines an action configuration.
type ActionDefinition struct {
	Action         string `json:"action"`
	Config         JSON   `json:"config,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
	RetryCount     int    `json:"retry_count,omitempty"`
}

// IsDerived returns true if the component is a derived instance.
func (c *ComponentInstance) IsDerived() bool {
	return c.InstanceType == InstanceTypeDerived
}

// IsReference 判断是否为环境引用实例。
func (c *ComponentInstance) IsReference() bool {
	return c.InstanceType == InstanceTypeReference
}

// IsPendingAdd returns true if the component is pending to be added.
func (c *ComponentInstance) IsPendingAdd() bool {
	return c.HasPendingChanges && c.PendingChangeType == PendingChangeTypeAdd
}

// IsPendingRemove returns true if the component is pending to be removed.
func (c *ComponentInstance) IsPendingRemove() bool {
	return c.HasPendingChanges && c.PendingChangeType == PendingChangeTypeRemove
}

// IsPendingConfigUpdate returns true if the component has pending config updates.
func (c *ComponentInstance) IsPendingConfigUpdate() bool {
	return c.HasPendingChanges && c.PendingChangeType == PendingChangeTypeConfigUpdate
}

// ClearPendingChanges clears all pending change fields.
func (c *ComponentInstance) ClearPendingChanges() {
	c.HasPendingChanges = false
	c.PendingChangeType = ""
	c.DesiredConfig = JSON(nil)
	c.LastEditedAt = nil
	c.LastEditedBy = ""
}

// GetDesiredHooks returns the lifecycle hooks defined in DesiredConfig.
func (c *ComponentInstance) GetDesiredHooks() []ComponentHook {
	return hooksFromConfig(c.DesiredConfig)
}

// GetInputHooks returns the lifecycle hooks defined in InputConfig.
func (c *ComponentInstance) GetInputHooks() []ComponentHook {
	return hooksFromConfig(c.InputConfig)
}

// GetEffectiveHooks returns hooks from the effective draft configuration.
func (c *ComponentInstance) GetEffectiveHooks() []ComponentHook {
	return hooksFromConfig(c.GetEffectiveConfig())
}

// GetDependencies 解析 Dependencies（JSON 数组）为 []ComponentDependency。
// Dependencies 恒由本服务对已校验的依赖执行 json.Marshal 写入，因此解析失败意味着
// 数据损坏；此处返回 error 交由调用方按内部错误处理。
func (c *ComponentInstance) GetDependencies() ([]ComponentDependency, error) {
	if len(c.Dependencies) == 0 {
		return nil, nil
	}
	var deps []ComponentDependency
	if err := json.Unmarshal(c.Dependencies, &deps); err != nil {
		return nil, err
	}
	return deps, nil
}

// hooksFromConfig parses the "hooks" field from a JSON config blob into []ComponentHook.
func hooksFromConfig(data JSON) []ComponentHook {
	if len(data) == 0 {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil
	}
	raw, ok := m["hooks"]
	if !ok || raw == nil {
		return nil
	}
	b, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var hooks []ComponentHook
	if err := json.Unmarshal(b, &hooks); err != nil {
		return nil
	}
	return hooks
}

// GetEffectiveConfig returns the effective configuration for display.
// If there's a pending change, returns DesiredConfig; otherwise returns InputConfig.
func (c *ComponentInstance) GetEffectiveConfig() JSON {
	if c.HasPendingChanges && len(c.DesiredConfig) > 0 {
		return c.DesiredConfig
	}
	return c.InputConfig
}

// PluginService 返回执行该组件的插件服务名：模板注册时写入 metadata["source"]，缺省为 platform-plugin。
func (c *ComponentInstance) PluginService() string {
	return pluginServiceFromMetadata(c.Metadata)
}

// GetCreateCommitted 返回 task 层是否已成功发出 create 请求。
func (c *ComponentInstance) GetCreateCommitted() bool {
	if len(c.Metadata) == 0 {
		return false
	}

	var metadata map[string]any
	if err := json.Unmarshal(c.Metadata, &metadata); err != nil {
		return false
	}

	retryControl, ok := metadata[metadataKeyRetryControl].(map[string]any)
	if !ok {
		return false
	}

	committed, ok := retryControl[metadataKeyCreateCommitted].(bool)
	if !ok {
		return false
	}

	return committed
}

// SetCreateCommitted updates metadata.retry_control.create_committed.
// retry_control 命名空间仅允许 task 层写入。
func (c *ComponentInstance) SetCreateCommitted(v bool) {
	metadata := make(map[string]any)
	if len(c.Metadata) > 0 {
		_ = json.Unmarshal(c.Metadata, &metadata)
	}

	retryControl, _ := metadata[metadataKeyRetryControl].(map[string]any)
	if retryControl == nil {
		retryControl = make(map[string]any)
	}
	retryControl[metadataKeyCreateCommitted] = v
	metadata[metadataKeyRetryControl] = retryControl

	bytes, err := json.Marshal(metadata)
	if err != nil {
		return
	}
	c.Metadata = JSON(bytes)
}

// GetAfterHookPendingEvent 返回上次部署中因 required 后置 Hook 失败而记录的原始 hookEvent（如 "afterCreate"）。
// 当此值非空时，说明该组件的宿主 step 已成功但后置 Hook 失败，需要按原 hookEvent 重试。
func (c *ComponentInstance) GetAfterHookPendingEvent() string {
	if len(c.Metadata) == 0 {
		return ""
	}
	var metadata map[string]any
	if err := json.Unmarshal(c.Metadata, &metadata); err != nil {
		return ""
	}
	retryControl, ok := metadata[metadataKeyRetryControl].(map[string]any)
	if !ok {
		return ""
	}
	v, _ := retryControl[metadataKeyAfterHookPendingEvt].(string)
	return v
}

// SetAfterHookPendingEvent 在 metadata.retry_control.after_hook_pending_event 中记录失败的后置 Hook 事件类型。
// 仅允许 task 层在 required 后置 Hook 失败时调用。
func (c *ComponentInstance) SetAfterHookPendingEvent(hookEvent string) {
	metadata := make(map[string]any)
	if len(c.Metadata) > 0 {
		_ = json.Unmarshal(c.Metadata, &metadata)
	}
	retryControl, _ := metadata[metadataKeyRetryControl].(map[string]any)
	if retryControl == nil {
		retryControl = make(map[string]any)
	}
	retryControl[metadataKeyAfterHookPendingEvt] = hookEvent
	metadata[metadataKeyRetryControl] = retryControl
	bytes, err := json.Marshal(metadata)
	if err != nil {
		return
	}
	c.Metadata = JSON(bytes)
}

// ClearAfterHookPendingEvent 清除 after_hook_pending_event 标记，在部署成功后调用。
func (c *ComponentInstance) ClearAfterHookPendingEvent() {
	if len(c.Metadata) == 0 {
		return
	}
	var metadata map[string]any
	if err := json.Unmarshal(c.Metadata, &metadata); err != nil {
		return
	}
	retryControl, ok := metadata[metadataKeyRetryControl].(map[string]any)
	if !ok {
		return
	}
	delete(retryControl, metadataKeyAfterHookPendingEvt)
	if len(retryControl) == 0 {
		delete(metadata, metadataKeyRetryControl)
	} else {
		metadata[metadataKeyRetryControl] = retryControl
	}
	bytes, err := json.Marshal(metadata)
	if err != nil {
		return
	}
	c.Metadata = JSON(bytes)
}
