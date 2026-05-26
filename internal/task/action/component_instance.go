// Package action provides FastFlow action implementations for task execution.
package action

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/task/actionctx"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/templateengine"
	"github.com/Tencent/bk-env-governance/pkg/templateutil"
)

// ActionCreate, ActionUpdate, ActionDelete, ActionGet, and ActionHealthCheck
// match plugin ExecuteComponent action values.
const (
	ActionCreate      = "create"
	ActionUpdate      = "update"
	ActionDelete      = "delete"
	ActionGet         = "get"
	ActionHealthCheck = "health_check"
)

// 轮询配置默认值（组件 create/update 后等待就绪时使用）。
// 轮询间隔不宜过短，否则短时间内多次调用 plugin 易触发 plugin-server
// 熔断（默认连续 5 次失败即熔断，恢复 30s）。
const (
	defaultPollInterval = 10 * time.Second
	defaultPollTimeout  = 10 * time.Minute
)

// 插件返回的资源不存在错误码，用于删除幂等：已删除时 Get 返回此码视为成功。
const errorCodeResourceNotFound = "RESOURCE_NOT_FOUND"

// 插件返回的操作不支持错误码：插件生命周期不支持该操作时跳过，不视为失败。
const errorCodeOperationNotSupported = "OPERATION_NOT_SUPPORTED"

// 插件返回的资源已存在错误码，用于 create 幂等恢复。
const errorCodeResourceExists = "RESOURCE_EXISTS"

type pollDecision string

const (
	pollDecisionRetry   pollDecision = "retry"
	pollDecisionSuccess pollDecision = "success"
	pollDecisionFailed  pollDecision = "failed"
)

// ComponentInstanceAction executes actions on component instances via plugin service.
// It implements the FastFlow Action interface.
type ComponentInstanceAction struct {
	pluginClient   plugin.Client
	componentStore componentstore.ComponentInstanceStore
	logger         *zap.Logger
}

// NewComponentInstanceAction creates a new component instance action.
func NewComponentInstanceAction(
	pluginClient plugin.Client,
	componentStore componentstore.ComponentInstanceStore,
) *ComponentInstanceAction {
	// Create a default logger if needed
	logger, err := zap.NewProduction()
	if err != nil {
		logger = zap.NewNop()
	}
	return &ComponentInstanceAction{
		pluginClient:   pluginClient,
		componentStore: componentStore,
		logger:         logger,
	}
}

// NewComponentInstanceActionWithLogger creates a new component instance action with custom logger.
func NewComponentInstanceActionWithLogger(
	pluginClient plugin.Client,
	componentStore componentstore.ComponentInstanceStore,
	logger *zap.Logger,
) *ComponentInstanceAction {
	return &ComponentInstanceAction{
		pluginClient:   pluginClient,
		componentStore: componentStore,
		logger:         logger,
	}
}

// Name returns the action name for FastFlow registration.
func (a *ComponentInstanceAction) Name() string {
	return "ComponentInstance"
}

// ParameterNew creates a new parameter instance for this action.
// This is called by FastFlow to deserialize parameters.
func (a *ComponentInstanceAction) ParameterNew() any {
	return &ComponentInstanceParams{}
}

// ComponentInstanceParams contains parameters for component instance execution.
type ComponentInstanceParams struct {
	// InstanceID is the unique identifier for this component instance
	InstanceID string `json:"instance_id"`

	// ComponentRef is the variable namespace = step_key (e.g., "mysql")
	// Used as the ShareData key for storing outputs and for template references
	ComponentRef string `json:"component_ref"`

	// ComponentID is the component definition identifier
	ComponentID string `json:"component_id"`

	// ComponentType specifies the type of component (e.g., "mysql", "redis")
	ComponentType string `json:"component_type"`

	// Action is the operation to perform (create, update, delete, etc.)
	Action string `json:"action"`

	// PluginService identifies which plugin service to use (e.g., "platform-plugin")
	PluginService string `json:"plugin_service"`

	// ProviderType identifies the business provider (e.g., "tencentcloud-mysql")
	ProviderType string `json:"provider_type,omitempty"`

	// Config contains component configuration
	Config map[string]any `json:"config"`

	// Context provides additional execution context
	Context map[string]string `json:"context"`

	// Dependencies lists upstream step_keys for variable rendering
	Dependencies []string `json:"dependencies,omitempty"`

	// RenderDependencies lists all reachable upstream step_keys for variable rendering.
	RenderDependencies []string `json:"render_dependencies,omitempty"`

	// RenderData carries persisted dependency context for template rendering.
	// ShareData values from the current workflow take precedence when present.
	RenderData map[string]any `json:"render_data,omitempty"`

	// Timeout specifies maximum execution time in seconds
	Timeout int32 `json:"timeout,omitempty"`

	// InstanceType specifies how the instance was created (managed/imported/derived)
	InstanceType string `json:"instance_type,omitempty"`
}

// Validate checks if the parameters are valid.
func (p *ComponentInstanceParams) Validate() error {
	if p.InstanceID == "" {
		return fmt.Errorf("InstanceID is required")
	}
	if p.ComponentID == "" {
		return fmt.Errorf("ComponentID is required")
	}
	if p.ComponentType == "" {
		return fmt.Errorf("componentType is required")
	}
	if p.Action == "" {
		return fmt.Errorf("action is required")
	}
	return nil
}

// Run executes the component instance action.
func (a *ComponentInstanceAction) Run(ctx actionctx.ExecuteContext, params any) error {
	// Type assert parameters
	p, ok := params.(*ComponentInstanceParams)
	if !ok {
		return fmt.Errorf("invalid parameter type, expected *ComponentInstanceParams")
	}

	// Validate parameters
	if err := p.Validate(); err != nil {
		return fmt.Errorf("parameter validation failed: %w", err)
	}

	var inst *storemodel.ComponentInstance

	// Check HasPendingChanges: if the component has no pending changes, skip execution
	// but still publish existing OutputValues to ShareData for downstream dependencies.
	if a.componentStore != nil {
		var err error
		inst, err = a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID)
		if err != nil {
			return fmt.Errorf("failed to get component instance %s: %w", p.ComponentID, err)
		}

		if !inst.HasPendingChanges {
			if a.logger != nil {
				a.logger.Info("Component has no pending changes, skipping execution; publishing existing output",
					zap.String("component_id", p.ComponentID),
					zap.String("component_ref", p.ComponentRef),
				)
			}
			return a.publishExistingOutput(ctx, p, inst)
		}

		// 有待部署变更时，先标记为 deploying，避免 UI 长时间停留旧状态。
		inst.Status = storemodel.StatusDeploying
		if err := a.componentStore.Update(ctx.Context(), inst); err != nil && a.logger != nil {
			a.logger.Warn("Failed to set component status to deploying",
				zap.String("component_id", p.ComponentID),
				zap.Error(err),
			)
		}
	}

	// Inject component creator into execution context so downstream plugins
	// can use it for owner/manager fields (e.g. COS manager, CLB applicant).
	if inst != nil && inst.CreatedBy != "" {
		if p.Context == nil {
			p.Context = make(map[string]string)
		}
		p.Context["created_by"] = inst.CreatedBy
	}
	// For update/delete, the persisted last editor is the most reliable operator
	// when the actual deploy task may be started later or by another actor.
	if inst != nil &&
		(p.Action == ActionUpdate || p.Action == ActionDelete) &&
		strings.TrimSpace(inst.LastEditedBy) != "" {
		if p.Context == nil {
			p.Context = make(map[string]string)
		}
		p.Context[auth.ExecutionContextUsername] = inst.LastEditedBy
		p.Context[auth.ExecutionContextLastEditedBy] = inst.LastEditedBy
	}

	if a.logger != nil {
		a.logger.Info("Executing component instance",
			zap.String("instance_id", p.InstanceID),
			zap.String("component_ref", p.ComponentRef),
			zap.String("component_id", p.ComponentID),
			zap.String("component_type", p.ComponentType),
			zap.String("action", p.Action),
			zap.String("plugin_service", p.PluginService),
		)
	}

	// Inject routing fields into config for platform-plugin Handler routing via (provider, component_type).
	if p.Config == nil {
		p.Config = make(map[string]any)
	}
	if err := a.mergePersistedOutputIntoParamConfig(ctx, inst, p); err != nil && a.logger != nil {
		a.logger.Warn("Failed to merge persisted output into plugin config",
			zap.String("component_id", p.ComponentID),
			zap.Error(err),
		)
	}
	if p.ProviderType != "" {
		p.Config["provider"] = p.ProviderType
	}
	p.Config["component_type"] = p.ComponentType

	// Convert config to structpb
	configStruct, err := structpb.NewStruct(p.Config)
	if err != nil {
		if a.logger != nil {
			a.logger.Error("Failed to convert config",
				zap.String("instance_id", p.InstanceID),
				zap.Error(err),
			)
		}
		a.markFailed(ctx, inst, p.ComponentID, err.Error())
		return fmt.Errorf("failed to convert config: %w", err)
	}

	// Prepare plugin execution request
	pluginReq := &plugin.ExecuteComponentRequest{
		Action:        p.Action,
		PluginService: p.PluginService,
		ProviderType:  p.ProviderType,
		ComponentID:   p.ComponentID,
		ComponentType: p.ComponentType,
		Config:        configStruct,
		Context:       p.Context,
		TaskID:        ctx.BaseParam().WorkflowID,
		Timeout:       p.Timeout,
		InstanceType:  p.InstanceType,
	}

	if a.logger != nil {
		a.logger.Debug("Calling plugin service",
			zap.String("instance_id", p.InstanceID),
			zap.String("plugin_service", p.PluginService),
			zap.String("action", p.Action),
		)
	}

	resp, err := a.pluginClient.ExecuteComponent(ctx.Context(), pluginReq)
	if err != nil {
		// If the plugin does not support this action (PLG-VAL-005), treat it as a no-op:
		// skip execution and publish existing output so downstream steps are unblocked.
		if isActionNotSupportedError(err) {
			if a.logger != nil {
				a.logger.Info("Plugin does not support action, skipping execution; publishing existing output",
					zap.String("component_id", p.ComponentID),
					zap.String("component_ref", p.ComponentRef),
					zap.String("action", p.Action),
					zap.String("plugin_service", p.PluginService),
				)
			}
			return a.publishExistingOutput(ctx, p, inst)
		}
		if a.logger != nil {
			a.logger.Error("Plugin execution failed",
				zap.String("instance_id", p.InstanceID),
				zap.String("plugin_service", p.PluginService),
				zap.Error(err),
			)
		}
		a.markFailed(ctx, inst, p.ComponentID, err.Error())
		return fmt.Errorf("plugin execution failed: %w", err)
	}

	// Check if the API call itself failed (e.g., network error, invalid request)
	if !resp.Success {
		// 删除幂等：组件已删除时插件返回 RESOURCE_NOT_FOUND，视为成功
		if p.Action == ActionDelete && resp.ErrorCode == errorCodeResourceNotFound {
			if a.logger != nil {
				a.logger.Info("Component already deleted (idempotent delete), treating as success",
					zap.String("instance_id", p.InstanceID),
					zap.String("component_id", p.ComponentID),
				)
			}
			return nil
		}
		// 插件生命周期不支持该操作时跳过，不视为失败（如 cluster 类型不支持 update）
		// 但需要获取当前组件状态并写入 ShareData，以便 RunAfter 可以写入 OutputValues。
		if resp.ErrorCode == errorCodeOperationNotSupported {
			if a.logger != nil {
				a.logger.Info("Operation not supported by plugin lifecycle, falling back to get",
					zap.String("instance_id", p.InstanceID),
					zap.String("component_id", p.ComponentID),
					zap.String("component_type", p.ComponentType),
					zap.String("action", p.Action),
				)
			}
			// Try to fetch current state via Get action and store in ShareData
			getReq := &plugin.ExecuteComponentRequest{
				Action:        ActionGet,
				PluginService: pluginReq.PluginService,
				ProviderType:  pluginReq.ProviderType,
				PluginID:      pluginReq.PluginID,
				ComponentID:   pluginReq.ComponentID,
				ComponentType: pluginReq.ComponentType,
				Config:        pluginReq.Config,
				Credentials:   pluginReq.Credentials,
				Context:       pluginReq.Context,
				TaskID:        pluginReq.TaskID,
				Timeout:       pluginReq.Timeout,
				InstanceType:  pluginReq.InstanceType,
			}
			if mergedConfig, mergeErr := a.mergePersistedOutputIntoConfig(ctx, inst, p, getReq.Config); mergeErr == nil {
				getReq.Config = mergedConfig
			} else if a.logger != nil {
				a.logger.Warn("Failed to merge persisted output into fallback get config",
					zap.String("component_id", p.ComponentID),
					zap.Error(mergeErr),
				)
			}
			getResp, getErr := a.pluginClient.ExecuteComponent(ctx.Context(), getReq)
			if getErr == nil && getResp != nil && getResp.Success && getResp.Output != nil {
				outputJSON, marshalErr := json.Marshal(getResp.Output.AsMap())
				if marshalErr == nil {
					taskKey := p.ComponentRef
					if taskKey == "" {
						taskKey = p.InstanceID
					}
					_ = ctx.ShareData().Set(ctx.Context(), taskKey, string(outputJSON))
					if a.logger != nil {
						a.logger.Info("Stored fallback get output in ShareData",
							zap.String("component_id", p.ComponentID),
							zap.String("task_key", taskKey),
						)
					}
				}
			} else if a.logger != nil {
				a.logger.Warn("Fallback get also failed or returned no output",
					zap.String("component_id", p.ComponentID),
					zap.Error(getErr),
				)
			}
			return nil
		}
		if p.Action == ActionCreate && resp.ErrorCode == errorCodeResourceExists && inst != nil && inst.GetCreateCommitted() {
			if a.logger != nil {
				a.logger.Info("Resource already exists and create_committed=true, recovering via Get",
					zap.String("component_id", p.ComponentID),
				)
			}
			getReq := *pluginReq
			getReq.Action = ActionGet
			getResp, getErr := a.pluginClient.ExecuteComponent(ctx.Context(), &getReq)
			if getErr == nil && getResp != nil && getResp.Success {
				resp = getResp
				goto recovered
			}
			if a.logger != nil {
				a.logger.Warn("RESOURCE_EXISTS recovery via Get failed, falling through to error path",
					zap.String("component_id", p.ComponentID),
					zap.Error(getErr),
				)
			}
		}
		if a.logger != nil {
			a.logger.Error("Plugin API call failed",
				zap.String("instance_id", p.InstanceID),
				zap.String("error_code", resp.ErrorCode),
				zap.String("error_message", resp.ErrorMessage),
			)
		}
		// Persist partial output (e.g., DBM ticket_id) even on failure so that
		// retry can recover the ticket instead of creating a new one.
		a.persistPartialOutput(ctx, inst, p, resp)
		a.markFailed(ctx, inst, p.ComponentID, resp.ErrorMessage)
		return fmt.Errorf("plugin API call failed: %s (code: %s)", resp.ErrorMessage, resp.ErrorCode)
	}

recovered:
	if p.Action == ActionCreate {
		a.markCreateCommitted(ctx, inst, p.ComponentID)
	}

	// Delete 有回收工单时才进入 Get 轮询；没有 recycle_order_id 时直接完成。
	if shouldAwaitAsyncComponent(p, resp) {
		resp, err = a.awaitAsyncComponent(ctx, inst, p, pluginReq, resp)
		if err != nil {
			return err
		}
	}

	if a.logger != nil {
		a.logger.Info("Component executed successfully",
			zap.String("instance_id", p.InstanceID),
			zap.Int32("duration_ms", resp.DurationMS),
		)
	}

	// Store output in ShareData for use by dependent tasks.
	// For create/update/get, downstream should see a complete context:
	// persisted historical output as baseline + latest plugin output overlay.
	outputMap, mergeErr := a.buildDownstreamOutputMap(ctx, inst, p, resp.Output)
	if mergeErr != nil && a.logger != nil {
		a.logger.Warn("Failed to merge persisted output into ShareData payload",
			zap.String("instance_id", p.InstanceID),
			zap.String("component_id", p.ComponentID),
			zap.Error(mergeErr),
		)
	}
	if len(outputMap) > 0 {
		outputJSON, err := json.Marshal(outputMap)
		if err != nil {
			if a.logger != nil {
				a.logger.Error("Failed to serialize output",
					zap.String("instance_id", p.InstanceID),
					zap.Error(err),
				)
			}
			return fmt.Errorf("failed to serialize output: %w", err)
		}

		// Use ComponentRef as the ShareData key (step_key, e.g., "mysql")
		taskKey := p.ComponentRef
		if taskKey == "" {
			taskKey = p.InstanceID
		}
		if err := ctx.ShareData().Set(ctx.Context(), taskKey, string(outputJSON)); err != nil {
			if a.logger != nil {
				a.logger.Error("Failed to store output in ShareData",
					zap.String("instance_id", p.InstanceID),
					zap.String("task_key", taskKey),
					zap.Error(err),
				)
			}
			a.markFailed(ctx, inst, p.ComponentID, err.Error())
			return fmt.Errorf("failed to store output in ShareData: %w", err)
		}

		if a.logger != nil {
			a.logger.Debug("Output stored in ShareData",
				zap.String("instance_id", p.InstanceID),
				zap.String("task_key", taskKey),
			)
		}
	}

	return nil
}

func (a *ComponentInstanceAction) mergePersistedOutputIntoConfig(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	configStruct *structpb.Struct,
) (*structpb.Struct, error) {
	configMap := map[string]any{}
	if configStruct != nil {
		configMap = configStruct.AsMap()
	}

	target := inst
	if target == nil && a.componentStore != nil && p != nil && p.ComponentID != "" {
		var err error
		target, err = a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID)
		if err != nil {
			return nil, err
		}
	}
	if target == nil || len(target.OutputValues) == 0 {
		return structpb.NewStruct(configMap)
	}

	var outputMap map[string]any
	if err := json.Unmarshal(target.OutputValues, &outputMap); err != nil {
		return nil, err
	}
	for k, v := range outputMap {
		if _, exists := configMap[k]; !exists {
			configMap[k] = v
		}
	}
	if _, exists := configMap["output_values"]; !exists {
		configMap["output_values"] = outputMap
	}

	return structpb.NewStruct(configMap)
}

func (a *ComponentInstanceAction) mergePersistedOutputIntoParamConfig(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
) error {
	if p == nil {
		return nil
	}
	if p.Config == nil {
		p.Config = make(map[string]any)
	}

	target := inst
	if target == nil && a.componentStore != nil && p.ComponentID != "" {
		var err error
		target, err = a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID)
		if err != nil {
			return err
		}
	}
	if target == nil || len(target.OutputValues) == 0 {
		return nil
	}

	var outputMap map[string]any
	if err := json.Unmarshal(target.OutputValues, &outputMap); err != nil {
		return err
	}

	clusterID, _ := outputMap["cluster_id"].(string)
	clusterID = strings.TrimSpace(clusterID)
	if clusterID == "" {
		return nil
	}
	if existing, ok := p.Config["cluster_id"].(string); !ok || strings.TrimSpace(existing) == "" {
		p.Config["cluster_id"] = clusterID
	}

	return nil
}

func (a *ComponentInstanceAction) buildDownstreamOutputMap(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	output *structpb.Struct,
) (map[string]any, error) {
	result := map[string]any{}

	if shouldCarryPersistedOutput(p) {
		target := inst
		if target == nil && a.componentStore != nil && p != nil && p.ComponentID != "" {
			var err error
			target, err = a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID)
			if err != nil {
				return nil, err
			}
		}
		if target != nil && len(target.OutputValues) > 0 {
			if err := json.Unmarshal(target.OutputValues, &result); err != nil {
				return nil, err
			}
		}
	}

	if output != nil {
		for k, v := range output.AsMap() {
			result[k] = v
		}
	}

	return result, nil
}

func shouldCarryPersistedOutput(p *ComponentInstanceParams) bool {
	if p == nil {
		return false
	}
	switch p.Action {
	case ActionCreate, ActionUpdate, ActionGet:
		return true
	default:
		return false
	}
}

// persistPartialOutput saves partial output (e.g., DBM ticket_id or CVM order status)
// to ComponentInstance.OutputValues so retry and UI can recover/display current progress.
func (a *ComponentInstanceAction) persistPartialOutput(
	ctx actionctx.ExecuteContext, inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams, resp *plugin.ExecuteComponentResponse,
) {
	if a.componentStore == nil || resp == nil || resp.Output == nil {
		return
	}
	outputMap := resp.Output.AsMap()
	if len(outputMap) == 0 {
		return
	}

	target := inst
	if target == nil {
		var err error
		target, err = a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID)
		if err != nil || target == nil {
			return
		}
	}

	mergedOutput := map[string]any{}
	if len(target.OutputValues) > 0 {
		if err := json.Unmarshal(target.OutputValues, &mergedOutput); err != nil {
			if a.logger != nil {
				a.logger.Warn("Failed to parse existing output values before partial persist",
					zap.String("component_id", p.ComponentID),
					zap.Error(err),
				)
			}
			mergedOutput = map[string]any{}
		}
	}
	for k, v := range outputMap {
		mergedOutput[k] = v
	}

	outputJSON, err := json.Marshal(mergedOutput)
	if err != nil {
		return
	}
	target.OutputValues = storemodel.JSON(outputJSON)
	if updateErr := a.componentStore.Update(ctx.Context(), target); updateErr != nil {
		if a.logger != nil {
			a.logger.Warn("Failed to persist partial output",
				zap.String("component_id", p.ComponentID),
				zap.Error(updateErr),
			)
		}
	} else if a.logger != nil {
		a.logger.Info("Persisted partial output for retry recovery",
			zap.String("component_id", p.ComponentID),
		)
	}
}

// markFailed attempts to persist failed status for component instance, but
// never overrides original error flow.
func (a *ComponentInstanceAction) markFailed(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	componentID string,
	reason string,
) {
	if a.componentStore == nil {
		return
	}
	target := inst
	if target == nil {
		var err error
		target, err = a.componentStore.GetByComponentID(ctx.Context(), componentID)
		if err != nil || target == nil {
			return
		}
	}
	target.Status = storemodel.StatusFailed
	target.StatusMessage = reason
	if err := a.componentStore.Update(ctx.Context(), target); err != nil && a.logger != nil {
		a.logger.Warn("Failed to set component status to failed",
			zap.String("component_id", componentID),
			zap.Error(err),
		)
	}
}

func (a *ComponentInstanceAction) markCreateCommitted(
	ctx actionctx.ExecuteContext, inst *storemodel.ComponentInstance, componentID string,
) {
	if a.componentStore == nil || inst == nil {
		return
	}

	inst.SetCreateCommitted(true)
	if err := a.componentStore.UpdateMetadata(ctx.Context(), inst.ID, inst.Metadata); err != nil && a.logger != nil {
		a.logger.Warn("Failed to mark create_committed",
			zap.String("component_id", componentID),
			zap.Error(err),
		)
	}
}

func shouldAwaitAsyncComponent(p *ComponentInstanceParams, resp *plugin.ExecuteComponentResponse) bool {
	if resp == nil || resp.ComponentReady {
		return false
	}
	if p != nil && p.Action == ActionDelete && !hasOutputField(resp, "recycle_order_id") {
		return false
	}
	return true
}

func hasOutputField(resp *plugin.ExecuteComponentResponse, field string) bool {
	if resp == nil || resp.Output == nil {
		return false
	}
	_, ok := resp.Output.GetFields()[field]
	return ok
}

func (a *ComponentInstanceAction) awaitAsyncComponent(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	pluginReq *plugin.ExecuteComponentRequest,
	initialResp *plugin.ExecuteComponentResponse,
) (*plugin.ExecuteComponentResponse, error) {
	a.mergePollConfig(pluginReq, initialResp)

	// Persist initial output (e.g., DBM ticket_id/ticket_url) immediately
	// so the frontend can display ticket info while polling is in progress.
	a.persistPartialOutput(ctx, inst, p, initialResp)

	polledResp, pollErr := a.pollForCompletion(ctx, inst, pluginReq, p)
	if pollErr != nil {
		if polledResp != nil {
			a.persistPartialOutput(ctx, inst, p, polledResp)
		}
		a.markFailed(ctx, inst, p.ComponentID, pollErr.Error())
		return nil, pollErr
	}

	return polledResp, nil
}

func (a *ComponentInstanceAction) mergePollConfig(
	pluginReq *plugin.ExecuteComponentRequest,
	resp *plugin.ExecuteComponentResponse,
) {
	if pluginReq == nil || pluginReq.Config == nil || resp == nil || resp.Output == nil {
		return
	}
	if pluginReq.Config.Fields == nil {
		pluginReq.Config.Fields = make(map[string]*structpb.Value)
	}
	for k, v := range resp.Output.GetFields() {
		if isPollConfigRoutingField(k) || k == "status" {
			continue
		}
		pluginReq.Config.Fields[k] = v
	}
}

// isPollConfigRoutingField returns true for fields that are used by the
// plugin-server to route requests to the correct plugin instance. These must
// not be overwritten by output values during poll config merge; otherwise the
// poll Get request may be routed to the wrong plugin (e.g., provider
// "tencentCloud" from BCS output overwrites the original "system" provider).
func isPollConfigRoutingField(field string) bool {
	switch field {
	case "provider", "component_type", "resource_type":
		return true
	default:
		return false
	}
}

// pollForCompletion polls the plugin with ActionGet until the component reports Success or the timeout expires.
func (a *ComponentInstanceAction) pollForCompletion(
	ctx actionctx.ExecuteContext, inst *storemodel.ComponentInstance,
	origReq *plugin.ExecuteComponentRequest, p *ComponentInstanceParams,
) (*plugin.ExecuteComponentResponse, error) {
	pollReq := &plugin.ExecuteComponentRequest{
		Action:        ActionGet,
		PluginService: origReq.PluginService,
		ProviderType:  origReq.ProviderType,
		PluginID:      origReq.PluginID,
		ComponentID:   origReq.ComponentID,
		ComponentType: origReq.ComponentType,
		Config:        origReq.Config,
		Credentials:   origReq.Credentials,
		Context:       origReq.Context,
		TaskID:        origReq.TaskID,
		Timeout:       origReq.Timeout,
		InstanceType:  origReq.InstanceType,
	}

	timeout := defaultPollTimeout
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(defaultPollInterval)
	defer ticker.Stop()

	if a.logger != nil {
		a.logger.Info("Polling for component completion",
			zap.String("instance_id", p.InstanceID),
			zap.String("component_id", p.ComponentID),
			zap.Duration("poll_interval", defaultPollInterval),
			zap.Duration("poll_timeout", timeout),
		)
	}

	if resp, done, err := a.pollOnce(ctx, inst, p, pollReq); done || err != nil {
		return resp, err
	}

	for {
		select {
		case <-ctx.Context().Done():
			return nil, fmt.Errorf("context cancelled while polling component %s: %w", p.ComponentID, ctx.Context().Err())
		case <-ticker.C:
			if time.Now().After(deadline) {
				return nil, fmt.Errorf("component execution timed out after %s: component_id=%s", timeout, p.ComponentID)
			}

			if resp, done, err := a.pollOnce(ctx, inst, p, pollReq); done || err != nil {
				return resp, err
			}
		}
	}
}

func (a *ComponentInstanceAction) pollOnce(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	pollReq *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, bool, error) {
	resp, err := a.pluginClient.ExecuteComponent(ctx.Context(), pollReq)
	if err == nil && resp != nil {
		a.persistPartialOutput(ctx, inst, p, resp)
	}
	decision, decisionErr := classifyPollResponse(p.ComponentID, resp, err)

	switch decision {
	case pollDecisionRetry:
		if a.logger != nil {
			if err != nil {
				a.logger.Warn("Poll request failed, will retry",
					zap.String("instance_id", p.InstanceID),
					zap.Error(err),
				)
			} else {
				a.logger.Warn("Poll API call failed, will retry",
					zap.String("instance_id", p.InstanceID),
					zap.String("error_code", resp.ErrorCode),
					zap.String("error_message", resp.ErrorMessage),
				)
			}
		}
		return nil, false, nil
	case pollDecisionSuccess:
		if a.logger != nil {
			a.logger.Info("Component completed after polling",
				zap.String("instance_id", p.InstanceID),
				zap.String("component_id", p.ComponentID),
				zap.String("component_phase", resp.ComponentPhase),
			)
		}
		return resp, true, nil
	case pollDecisionFailed:
		if a.logger != nil {
			a.logger.Warn("Component polling reached failed terminal phase",
				zap.String("instance_id", p.InstanceID),
				zap.String("component_id", p.ComponentID),
				zap.String("component_phase", resp.ComponentPhase),
				zap.String("component_message", resp.ComponentMessage),
			)
		}
		return resp, true, decisionErr
	default:
		if a.logger != nil {
			a.logger.Debug("Component not yet ready, continuing poll",
				zap.String("instance_id", p.InstanceID),
				zap.String("component_phase", resp.ComponentPhase),
				zap.String("component_message", resp.ComponentMessage),
			)
		}
	}

	// 终态检测：Phase 为不可恢复的终态时，立即返回失败，不再继续轮询
	if isTerminalPhase(resp.ComponentPhase) {
		if a.logger != nil {
			a.logger.Warn("Component reached terminal failure phase, stopping poll",
				zap.String("instance_id", p.InstanceID),
				zap.String("component_id", p.ComponentID),
				zap.String("component_phase", resp.ComponentPhase),
				zap.String("component_message", resp.ComponentMessage),
			)
		}
		return nil, true, fmt.Errorf("component %s reached terminal failure phase %s: %s",
			p.ComponentID, resp.ComponentPhase, resp.ComponentMessage)
	}

	return nil, false, nil
}

func classifyPollResponse(
	componentID string,
	resp *plugin.ExecuteComponentResponse,
	execErr error,
) (pollDecision, error) {
	if execErr != nil {
		return pollDecisionRetry, nil
	}
	if resp == nil {
		return pollDecisionRetry, nil
	}
	if resp.ComponentPhase == "Deleted" {
		// CVM 回收工单完成：Delete 异步任务以 Deleted 作为终止态（而非 ComponentReady=true）。
		return pollDecisionSuccess, nil
	}
	if isFailedComponentPhase(resp.ComponentPhase) {
		message := resp.ComponentMessage
		if message == "" {
			message = resp.ErrorMessage
		}
		return pollDecisionFailed, fmt.Errorf("component %s entered failed phase %s: %s",
			componentID, resp.ComponentPhase, message)
	}
	if !resp.Success {
		return pollDecisionRetry, nil
	}
	if resp.ComponentReady {
		return pollDecisionSuccess, nil
	}
	return "", nil
}

func isFailedComponentPhase(phase string) bool {
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "failed", "failure", "create-failure", "error", "cancelled", "canceled", "rejected", "terminated":
		return true
	default:
		return false
	}
}

// isTerminalPhase 判断组件阶段是否为不可恢复的终态
// 终态意味着组件已无法自动恢复到 Ready，继续轮询无意义
func isTerminalPhase(phase string) bool {
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "failed", "failure", "create-failure", "superseded":
		return true
	default:
		return false
	}
}

// publishExistingOutput reads the component's stored OutputValues from DB and
// writes them to ShareData so downstream dependencies can reference them.
// This is used when HasPendingChanges=false (no plugin execution needed).
func (a *ComponentInstanceAction) publishExistingOutput(
	ctx actionctx.ExecuteContext,
	p *ComponentInstanceParams,
	inst *storemodel.ComponentInstance,
) error {
	if len(inst.OutputValues) == 0 {
		return nil
	}

	taskKey := p.ComponentRef
	if taskKey == "" {
		taskKey = p.InstanceID
	}

	if err := ctx.ShareData().Set(ctx.Context(), taskKey, string(inst.OutputValues)); err != nil {
		if a.logger != nil {
			a.logger.Error("Failed to publish existing output to ShareData",
				zap.String("component_id", p.ComponentID),
				zap.String("task_key", taskKey),
				zap.Error(err),
			)
		}
		return fmt.Errorf("failed to publish existing output to ShareData: %w", err)
	}

	if a.logger != nil {
		a.logger.Debug("Existing output published to ShareData",
			zap.String("component_id", p.ComponentID),
			zap.String("task_key", taskKey),
		)
	}
	return nil
}

// Rollback performs rollback operation for the component instance.
func (a *ComponentInstanceAction) Rollback(ctx actionctx.ExecuteContext, params any) error {
	// Type assert parameters
	p, ok := params.(*ComponentInstanceParams)
	if !ok {
		return fmt.Errorf("invalid parameter type, expected *ComponentInstanceParams")
	}

	// Validate parameters
	if err := p.Validate(); err != nil {
		return fmt.Errorf("parameter validation failed: %w", err)
	}

	if a.logger != nil {
		a.logger.Info("Rolling back component instance",
			zap.String("instance_id", p.InstanceID),
			zap.String("component_id", p.ComponentID),
			zap.String("component_type", p.ComponentType),
			zap.String("plugin_service", p.PluginService),
		)
	}

	// Convert config to structpb
	configStruct, err := structpb.NewStruct(p.Config)
	if err != nil {
		if a.logger != nil {
			a.logger.Error("Failed to convert config for rollback",
				zap.String("instance_id", p.InstanceID),
				zap.Error(err),
			)
		}
		return fmt.Errorf("failed to convert config: %w", err)
	}

	// Prepare rollback request (rollback is implemented as ExecuteComponent with action delete)
	execReq := &plugin.ExecuteComponentRequest{
		Action:        ActionDelete,
		PluginService: p.PluginService,
		ProviderType:  p.ProviderType,
		ComponentID:   p.ComponentID,
		ComponentType: p.ComponentType,
		Config:        configStruct,
		Context:       p.Context,
		TaskID:        ctx.BaseParam().WorkflowID,
		Timeout:       p.Timeout,
	}

	if a.logger != nil {
		a.logger.Debug("Calling plugin rollback service",
			zap.String("instance_id", p.InstanceID),
			zap.String("plugin_service", p.PluginService),
		)
	}

	resp, err := a.pluginClient.ExecuteComponent(ctx.Context(), execReq)
	if err != nil {
		if a.logger != nil {
			a.logger.Error("Plugin rollback failed",
				zap.String("instance_id", p.InstanceID),
				zap.String("plugin_service", p.PluginService),
				zap.Error(err),
			)
		}
		return fmt.Errorf("plugin rollback failed: %w", err)
	}

	// Check rollback result
	if !resp.Success {
		// 插件生命周期不支持回滚操作时跳过，不视为失败
		if resp.ErrorCode == errorCodeOperationNotSupported {
			if a.logger != nil {
				a.logger.Info("Rollback not supported by plugin lifecycle, skipping",
					zap.String("instance_id", p.InstanceID),
					zap.String("component_id", p.ComponentID),
					zap.String("component_type", p.ComponentType),
				)
			}
			return nil
		}
		if a.logger != nil {
			a.logger.Error("Component rollback failed",
				zap.String("instance_id", p.InstanceID),
				zap.String("error_code", resp.ErrorCode),
				zap.String("error_message", resp.ErrorMessage),
			)
		}
		return fmt.Errorf("component rollback failed: %s (code: %s)", resp.ErrorMessage, resp.ErrorCode)
	}

	if a.logger != nil {
		a.logger.Info("Component rolled back successfully",
			zap.String("instance_id", p.InstanceID),
			zap.Int32("duration_ms", resp.DurationMS),
		)
	}

	return nil
}

// RunBefore executes before the main Run method.
// It performs variable rendering: reads upstream step outputs from ShareData,
// unescapes template delimiters, and uses templateengine to render Config/Credentials.
func (a *ComponentInstanceAction) RunBefore(ctx actionctx.ExecuteContext, params any) error {
	p, ok := params.(*ComponentInstanceParams)
	if !ok || p == nil {
		return nil
	}

	renderDeps := p.RenderDependencies
	if len(renderDeps) == 0 {
		renderDeps = p.Dependencies
	}

	// No dependencies/context or no config to render, skip
	if p.Config == nil || (len(renderDeps) == 0 && len(p.RenderData) == 0) {
		return nil
	}

	// 1. Build template data from persisted dependency context, then overlay
	// current workflow ShareData so fresh upstream outputs always win.
	data := cloneTemplateData(p.RenderData)
	for key, value := range a.buildTemplateData(ctx, renderDeps) {
		data[key] = value
	}

	// 2. Unescape template delimiters (\{\{ → {{, \}\} → }})
	config := templateutil.UnescapeTemplateDelimiters(p.Config)

	// 3. Render Config using templateengine. Missing dependency refs must fail fast
	// so users can see the exact unresolved variable in component status.
	engine := templateengine.New()
	rendered, err := renderConfigForAction(engine, config, data, p.Action)
	if err != nil {
		if a.componentStore != nil {
			a.markFailed(ctx, nil, p.ComponentID, err.Error())
		}
		if a.logger != nil {
			a.logger.Warn("Variable rendering failed",
				zap.String("component_ref", p.ComponentRef),
				zap.Strings("render_dependencies", renderDeps),
				zap.Error(err),
			)
		}
		return err
	}
	p.Config = rendered

	if a.logger != nil {
		a.logger.Debug("Variable rendering completed",
			zap.String("component_ref", p.ComponentRef),
			zap.Int("upstream_count", len(data)),
		)
	}
	return nil
}

func renderConfigForAction(
	engine *templateengine.Engine,
	config map[string]any,
	data map[string]any,
	action string,
) (map[string]any, error) {
	if action != ActionDelete {
		return engine.RenderMapWithMissingKeyError(config, data)
	}

	result := make(map[string]any, len(config))
	for key, value := range config {
		renderedField, err := engine.RenderMapWithMissingKeyError(map[string]any{key: value}, data)
		if err != nil {
			result[key] = value
			continue
		}
		result[key] = renderedField[key]
	}
	return result, nil
}

// buildTemplateData reads upstream step outputs from ShareData and builds a nested map.
// For example, Dependencies=["mysql"], ShareData["mysql"]='{"host":"mysql-svc","port":3306}'
// Returns {"mysql": {"host": "mysql-svc", "port": 3306}}
func (a *ComponentInstanceAction) buildTemplateData(
	ctx actionctx.ExecuteContext, deps []string,
) map[string]any {
	data := make(map[string]any)
	for _, dep := range deps {
		raw, ok := ctx.ShareData().GetString(dep)
		if !ok || raw == "" {
			continue
		}
		// Try to deserialize JSON string to nested map
		var output map[string]any
		if err := json.Unmarshal([]byte(raw), &output); err != nil {
			// If not a JSON object, use as raw string value
			data[dep] = raw
			continue
		}
		data[dep] = output
	}
	return data
}

func cloneTemplateData(src map[string]any) map[string]any {
	if len(src) == 0 {
		return make(map[string]any)
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// RunAfter executes after the main Run method completes successfully.
// It flushes component state: DesiredConfig → InputConfig, writes OutputValues,
// and clears pending changes so the component reflects the deployed state.
func (a *ComponentInstanceAction) RunAfter(ctx actionctx.ExecuteContext, params any) error {
	p, ok := params.(*ComponentInstanceParams)
	if !ok || p == nil {
		return nil
	}

	if a.componentStore == nil {
		if a.logger != nil {
			a.logger.Debug("No componentStore configured, skipping RunAfter flush",
				zap.String("component_id", p.ComponentID),
			)
		}
		return nil
	}

	// 1. Get the ComponentInstance from store
	inst, err := a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID)
	if err != nil {
		if a.logger != nil {
			a.logger.Error("RunAfter: failed to get component instance",
				zap.String("component_id", p.ComponentID),
				zap.Error(err),
			)
		}
		return fmt.Errorf("RunAfter: failed to get component instance %s: %w", p.ComponentID, err)
	}
	hadPendingChanges := inst.HasPendingChanges

	// 2. Flush declared config into InputConfig only when this run actually applied
	// pending changes. Execution config may contain recovery fields merged from
	// outputValues and must never be written back into input_config.
	if hadPendingChanges && p.Action != ActionDelete {
		if len(inst.DesiredConfig) > 0 {
			inst.InputConfig = inst.DesiredConfig
		}
	}

	// 3. Read plugin output from ShareData and write to OutputValues
	taskKey := p.ComponentRef
	if taskKey == "" {
		taskKey = p.InstanceID
	}
	if a.logger != nil {
		a.logger.Info("RunAfter: reading ShareData",
			zap.String("component_id", p.ComponentID),
			zap.String("task_key", taskKey),
		)
	}
	if raw, exists := ctx.ShareData().GetString(taskKey); exists && raw != "" {
		if a.logger != nil {
			a.logger.Info("RunAfter: found output in ShareData",
				zap.String("component_id", p.ComponentID),
				zap.String("task_key", taskKey),
				zap.Int("raw_len", len(raw)),
			)
		}
		var outputMap map[string]any
		if err := json.Unmarshal([]byte(raw), &outputMap); err == nil && len(outputMap) > 0 {
			outputJSON, err := json.Marshal(outputMap)
			if err == nil {
				inst.OutputValues = storemodel.JSON(outputJSON)
			}
		}
	} else {
		if a.logger != nil {
			a.logger.Warn("RunAfter: no output found in ShareData",
				zap.String("component_id", p.ComponentID),
				zap.String("task_key", taskKey),
				zap.Bool("exists", exists),
			)
		}
	}

	// 4. Clear pending changes
	inst.ClearPendingChanges()

	// 5. 更新组件实例状态（仅在本次确实有待部署变更时更新）。
	if hadPendingChanges {
		switch p.Action {
		case ActionDelete:
			inst.Status = storemodel.StatusUndeployed
		default:
			inst.Status = storemodel.StatusRunning
		}
		inst.StatusMessage = "" // 成功后清空状态描述
	}

	// 6. Persist
	if err := a.componentStore.Update(ctx.Context(), inst); err != nil {
		if a.logger != nil {
			a.logger.Error("RunAfter: failed to update component instance",
				zap.String("component_id", p.ComponentID),
				zap.Error(err),
			)
		}
		return fmt.Errorf("RunAfter: failed to update component instance %s: %w", p.ComponentID, err)
	}

	if a.logger != nil {
		a.logger.Info("RunAfter: component instance flushed",
			zap.String("component_id", p.ComponentID),
			zap.String("component_ref", p.ComponentRef),
		)
	}

	return nil
}

// isActionNotSupportedError reports whether err is a gRPC error indicating the plugin
// does not support the requested action (error code PLG-VAL-005 / codes.InvalidArgument).
func isActionNotSupportedError(err error) bool {
	if err == nil {
		return false
	}
	st, ok := status.FromError(err)
	if !ok {
		return false
	}
	return st.Code() == codes.InvalidArgument && strings.Contains(st.Message(), "PLG-VAL-005")
}
