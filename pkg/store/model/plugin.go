// Package model defines database models for the application.
package model

import "time"

// PluginHealth 插件健康状态
type PluginHealth struct {
	Status          string     `gorm:"size:32;default:'unknown'" json:"status"` // healthy, unhealthy, unknown
	Message         string     `gorm:"type:text" json:"message,omitempty"`
	LastCheckAt     *time.Time `json:"last_check_at,omitempty"`
	LastHeartbeatAt *time.Time `json:"last_heartbeat_at,omitempty"`
	FailureCount    int        `gorm:"default:0" json:"failure_count"`
}

// PluginCapabilities 插件能力声明
type PluginCapabilities struct {
	// create, update, delete, health_check, derive, underive
	StandardActions     StringSlice `gorm:"type:json" json:"standard_actions,omitempty"`
	CustomActions       JSON        `gorm:"type:json" json:"custom_actions,omitempty"` // custom action definitions
	SupportedComponents StringSlice `gorm:"type:json" json:"supported_components,omitempty"`
}

// PluginConfig 插件配置
type PluginConfig struct {
	Timeout                 int  `gorm:"default:30" json:"timeout"` // seconds
	RetryCount              int  `gorm:"default:3" json:"retry_count"`
	CircuitBreakerEnabled   bool `gorm:"default:true" json:"circuit_breaker_enabled"`
	CircuitBreakerThreshold int  `gorm:"default:5" json:"circuit_breaker_threshold"`
	CircuitBreakerRecovery  int  `gorm:"default:60" json:"circuit_breaker_recovery"` // seconds
}

// PluginMetadata 插件元数据
type PluginMetadata struct {
	BuildTime string `gorm:"size:64" json:"build_time,omitempty"`
	GitCommit string `gorm:"size:64" json:"git_commit,omitempty"`
	GoVersion string `gorm:"size:32" json:"go_version,omitempty"`
}

// Plugin represents a plugin entity.
type Plugin struct {
	BaseModel
	AuditFields

	// Name is the unique plugin name
	Name string `gorm:"size:128;uniqueIndex;not null" json:"name"`
	// DisplayName is the human-readable name
	DisplayName string `gorm:"size:256" json:"display_name"`
	// Description describes the plugin
	Description string `gorm:"type:text" json:"description,omitempty"`

	// Type classifies the plugin
	Type string `gorm:"size:64;index;not null" json:"type"`
	// Category classifies the plugin category
	Category string `gorm:"size:64;index" json:"category,omitempty"`
	// Version is the plugin version
	Version string `gorm:"size:32" json:"version"`
	// Endpoint is the plugin service endpoint
	Endpoint string `gorm:"size:512;not null" json:"endpoint"`
	// Protocol is the communication protocol
	Protocol string `gorm:"size:32;default:'grpc'" json:"protocol"` // grpc, http

	// Status indicates if the plugin is usable
	Status string `gorm:"size:32;default:'active';index" json:"status"` // active, disabled, deprecated

	// Health stores health status
	Health PluginHealth `gorm:"embedded;embeddedPrefix:health_" json:"health"`

	// Capabilities stores plugin capabilities
	Capabilities PluginCapabilities `gorm:"embedded;embeddedPrefix:capabilities_" json:"capabilities"`

	// SupportsDerivation indicates whether this plugin supports derivation
	SupportsDerivation bool `gorm:"default:false" json:"supports_derivation"`

	// Config stores plugin configuration
	Config PluginConfig `gorm:"embedded;embeddedPrefix:config_" json:"config"`

	// Metadata stores plugin metadata
	Metadata PluginMetadata `gorm:"embedded;embeddedPrefix:metadata_" json:"metadata"`

	// Labels for filtering
	Labels StringMap `gorm:"type:json" json:"labels,omitempty"`
}

// TableName returns the table name for Plugin.
func (Plugin) TableName() string {
	return "plugins"
}

// IsHealthy returns true if the plugin is healthy.
func (p *Plugin) IsHealthy() bool {
	return p.Health.Status == HealthStatusHealthy
}

// IsActive returns true if the plugin is active.
func (p *Plugin) IsActive() bool {
	return p.Status == StatusActive
}

// SupportsComponent returns true if the plugin supports the given component type.
func (p *Plugin) SupportsComponent(componentType string) bool {
	for _, ct := range p.Capabilities.SupportedComponents {
		if ct == componentType {
			return true
		}
	}
	return false
}

// PluginInstanceHealth 插件实例健康状态
type PluginInstanceHealth struct {
	Status          string     `gorm:"size:32;default:'unknown'" json:"status"`
	LastHeartbeatAt *time.Time `json:"last_heartbeat_at,omitempty"`
	FailureCount    int        `gorm:"default:0" json:"failure_count"`
}

// PluginInstanceMetadata 插件实例元数据
type PluginInstanceMetadata struct {
	Host string `gorm:"size:256" json:"host,omitempty"`
	IP   string `gorm:"size:64" json:"ip,omitempty"`
	Zone string `gorm:"size:64" json:"zone,omitempty"`
}

// PluginInstance represents a plugin instance (for load balancing).
type PluginInstance struct {
	BaseModel

	// PluginID is the parent plugin ID
	PluginID uint64 `gorm:"index;not null" json:"plugin_id"`
	// InstanceID is the unique instance identifier
	InstanceID string `gorm:"size:64;uniqueIndex;not null" json:"instance_id"`

	// Endpoint is the instance endpoint
	Endpoint string `gorm:"size:512;not null" json:"endpoint"`
	// Weight for load balancing
	Weight int `gorm:"default:100" json:"weight"`
	// Status indicates the instance state
	Status string `gorm:"size:32;default:'active'" json:"status"` // active, draining, down

	// Health stores health status
	Health PluginInstanceHealth `gorm:"embedded;embeddedPrefix:health_" json:"health"`

	// Metadata stores instance metadata
	Metadata PluginInstanceMetadata `gorm:"embedded;embeddedPrefix:metadata_" json:"metadata"`

	// Registration time
	RegisteredAt time.Time `gorm:"autoCreateTime" json:"registered_at"`
}

// TableName returns the table name for PluginInstance.
func (PluginInstance) TableName() string {
	return "plugin_instances"
}

// IsAvailable returns true if the instance is available for requests.
func (i *PluginInstance) IsAvailable() bool {
	return i.Status == StatusActive && i.Health.Status == HealthStatusHealthy
}

// PluginCallLog represents a plugin call log entry.
type PluginCallLog struct {
	BaseModel

	// Plugin information
	PluginID      uint64 `gorm:"index;not null" json:"plugin_id"`
	PluginService string `gorm:"column:plugin_name;size:128;index" json:"plugin_service"`
	InstanceID    string `gorm:"size:64;index" json:"instance_id,omitempty"`

	// Action performed
	Action string `gorm:"size:64;index;not null" json:"action"`

	// Target information
	ComponentID   string `gorm:"size:64;index" json:"component_id,omitempty"`
	ComponentType string `gorm:"size:64" json:"component_type,omitempty"`
	TaskID        string `gorm:"size:64;index" json:"task_id,omitempty"`
	RequestID     string `gorm:"size:64;index" json:"request_id,omitempty"`

	// Result information
	Status       string `gorm:"size:32;index" json:"status"` // success, failed, timeout
	ErrorCode    string `gorm:"size:64" json:"error_code,omitempty"`
	ErrorMessage string `gorm:"type:text" json:"error_message,omitempty"`

	// Performance
	DurationMS int64 `gorm:"default:0" json:"duration_ms"`
	RetryCount int   `gorm:"default:0" json:"retry_count"`
}

// TableName returns the table name for PluginCallLog.
func (PluginCallLog) TableName() string {
	return "plugin_call_logs"
}

// IsSuccess returns true if the call was successful.
func (l *PluginCallLog) IsSuccess() bool {
	return l.Status == "success"
}
