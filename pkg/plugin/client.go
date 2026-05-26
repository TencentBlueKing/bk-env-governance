// Package plugin provides plugin service client interfaces and implementations.
package plugin

import (
	"context"

	"google.golang.org/protobuf/types/known/structpb"

	pluginpb "github.com/Tencent/bk-env-governance/api/proto/plugin"
)

// Client defines the interface for interacting with plugin services.
// This interface abstracts the plugin service operations needed by the task service.
type Client interface {
	// ExecuteComponent executes an action on a component via the plugin service.
	// This is the primary method used by task execution to interact with plugins.
	ExecuteComponent(ctx context.Context, req *ExecuteComponentRequest) (*ExecuteComponentResponse, error)
}

// ExecuteComponentRequest contains parameters for component execution.
type ExecuteComponentRequest struct {
	// Action specifies the operation to perform (get,create, update, delete, etc.)
	Action string

	// PluginService identifies the plugin service to use (e.g., "platform-plugin")
	PluginService string

	// ProviderType identifies the business provider (e.g., "tencentcloud-mysql")
	ProviderType string

	// PluginID is the plugin's unique identifier (optional, derived from PluginService)
	PluginID string

	// ComponentID is the component instance identifier
	ComponentID string

	// ComponentType specifies the type of component (e.g., "mysql", "redis")
	ComponentType string

	// Config contains the component configuration
	Config *structpb.Struct

	// Credentials contains authentication information
	Credentials *structpb.Struct

	// Context provides additional execution context
	Context map[string]string

	// TaskID links this execution to a task
	TaskID string

	// Timeout specifies maximum execution time in seconds
	Timeout int32

	// InstanceType specifies how the instance was created (managed/imported/derived)
	InstanceType string
}

// ExecuteComponentResponse contains the result of component execution.
type ExecuteComponentResponse struct {
	// Success indicates whether the operation succeeded
	Success bool

	// Output contains the execution results and output values
	Output *structpb.Struct

	// ErrorCode provides a structured error identifier
	ErrorCode string

	// ErrorMessage describes the error if any
	ErrorMessage string

	// DurationMS records execution time in milliseconds
	DurationMS int32

	// InstanceID identifies which plugin instance handled the request
	InstanceID string

	// Component status fields (extracted from output.status for easy access)
	// 组件状态字段（从 output.status 提取，便于上层直接判断）

	// ComponentReady indicates whether the component is ready
	// 组件是否就绪，上层可直接判断此字段而无需解析 Output
	ComponentReady bool

	// ComponentPhase is the native status value (e.g., Available, Active, ready)
	// 组件原生状态值
	ComponentPhase string

	// ComponentMessage provides status description
	// 组件状态描述
	ComponentMessage string
}

// ToProtoExecuteActionRequest converts ExecuteComponentRequest to proto message.
func (r *ExecuteComponentRequest) ToProtoExecuteActionRequest() *pluginpb.ExecuteActionRequest {
	return &pluginpb.ExecuteActionRequest{
		Action:        r.Action,
		PluginService: r.PluginService,
		PluginId:      r.PluginID,
		ComponentId:   r.ComponentID,
		ComponentType: r.ComponentType,
		Config:        r.Config,
		Credentials:   r.Credentials,
		Context:       r.Context,
		TaskId:        r.TaskID,
		Timeout:       r.Timeout,
		InstanceType:  r.InstanceType,
		Provider:      r.ProviderType,
	}
}

// FromProtoExecuteActionResponse converts proto response to ExecuteComponentResponse.
func FromProtoExecuteActionResponse(resp *pluginpb.ExecuteActionResponse) *ExecuteComponentResponse {
	return &ExecuteComponentResponse{
		Success:          resp.Success,
		Output:           resp.Output,
		ErrorCode:        resp.ErrorCode,
		ErrorMessage:     resp.ErrorMessage,
		DurationMS:       resp.DurationMs,
		InstanceID:       resp.InstanceId,
		ComponentReady:   resp.ComponentReady,
		ComponentPhase:   resp.ComponentPhase,
		ComponentMessage: resp.ComponentMessage,
	}
}
