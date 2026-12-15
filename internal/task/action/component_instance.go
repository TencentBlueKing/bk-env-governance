// Package action provides FastFlow action implementations for task execution.
package action

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/internal/task/actionctx"
	"github.com/Tencent/bk-env-governance/internal/task/rendermerge"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/lock"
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

// OrderedDeploySnapshotParam 是持久化给宿主步骤的声明配置快照，不用于模板渲染。
const OrderedDeploySnapshotParam = "ordered_deploy_snapshot"

type orderedDeploySnapshot struct {
	SpecVersion string `json:"spec_version"`
	Draft       string `json:"draft"`
	HookRetry   bool   `json:"hook_retry"`
}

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
	pluginClient     plugin.Client
	componentStore   componentstore.ComponentInstanceStore
	subResourceStore componentstore.ComponentSubResourceStore
	templateStore    componentstore.ComponentTemplateStore
	expander         subresource.Expander
	secretCipher     subresource.SecretCipher
	hostLocker       lock.Locker
	logger           *zap.Logger
	// subPollInterval / subPollTimeout 为子资源轮询间隔与超时，零值使用默认配置
	subPollInterval time.Duration
	subPollTimeout  time.Duration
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

	// PollRequestTimeout 轮询期间单次 Get 调用的超时（秒），取自模板 get 动作。
	// 与 Timeout 分开是因为异步动作的 Timeout 覆盖整个等待就绪过程，
	// 直接用作单次 Get 的 deadline 会让一次挂起的调用吃掉整轮轮询预算、错过重试。
	PollRequestTimeout int32 `json:"poll_request_timeout,omitempty"`

	// InstanceType specifies how the instance was created (managed/imported/derived)
	InstanceType string `json:"instance_type,omitempty"`

	// --- Lifecycle-hook step params (set by Task 6 orchestrator) ---

	// Noop=true: publish existing output and succeed immediately.
	// Used when a host component step has no changes but hooks differ.
	Noop bool `json:"noop,omitempty"`

	// IdempotentSkip=true: skip pluginClient.ExecuteComponent and succeed.
	// Used when retrying afterDelete with required=true failures.
	IdempotentSkip bool `json:"idempotent_skip,omitempty"`

	// RowCleanup=true: delete the ComponentInstance DB row.
	// This is the terminal sub-action at the end of the afterDelete chain.
	RowCleanup bool `json:"row_cleanup,omitempty"`

	// AwaitRowCleanup=true: on successful host delete step, defer ClearPendingChanges and
	// undeployed status until row_cleanup (afterDelete hook chain).
	AwaitRowCleanup bool `json:"await_row_cleanup,omitempty"`

	// HookName is the stable name of the lifecycle hook being executed.
	HookName string `json:"name,omitempty"`

	// HookEvent is the event triggering this hook (e.g. "afterCreate").
	HookEvent string `json:"hook_event,omitempty"`

	// TemplateRef is the hook template name (e.g. "http-hook").
	TemplateRef string `json:"template_ref,omitempty"`

	// Required indicates whether hook failure should fail the overall step.
	Required bool `json:"required,omitempty"`

	// --- Application release-step params ---

	// ReleaseStep 非空表示本步骤是应用的一个发布步骤（步骤名）。
	ReleaseStep string `json:"release_step,omitempty"`

	// ReleaseSteps 为应用全部发布步骤的 step key（按顺序）；宿主步骤据此汇总产物，发布步骤据此确定序号并取前序产物。
	ReleaseSteps []string `json:"release_steps,omitempty"`

	// ScopedExternalJobs 在建单时固化 JOB 与沙箱状态命名方案，历史任务缺少此字段时沿用旧名。
	ScopedExternalJobs bool `json:"scoped_external_jobs,omitempty"`

	// Operation 非空表示本步骤执行组件自定义动作（动作名）：只回写输出，不改组件声明、待发布标记与状态。
	Operation string `json:"operation,omitempty"`

	// ActionParams 自定义动作的输入参数（配合 Operation 使用）。
	ActionParams map[string]any `json:"action_params,omitempty"`

	// ConfigSetRefs 创建任务时展开草稿配置所用的配置集文件版本；发布成功后随生效配置写入 configset_refs。
	// 为空表示本次配置未引用配置集，提升时清空记录。
	ConfigSetRefs         storemodel.ConfigSetRefs `json:"configset_refs,omitempty"`
	OrderedDeploySnapshot *orderedDeploySnapshot   `json:"ordered_deploy_snapshot,omitempty"`
	OrderedRelease        bool                     `json:"ordered_release,omitempty"`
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

	// noop=true: publish existing output and succeed immediately.
	// This is checked before Validate() because hook-only-diff host steps
	// may not have a full ComponentInstanceParams populated.
	if p.Noop {
		if a.componentStore != nil && p.ComponentID != "" {
			inst, err := a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID)
			if err == nil && inst != nil {
				return a.publishExistingOutput(ctx, p, inst)
			}
		}
		return nil
	}

	// idempotent_skip=true: skip plugin execution, succeed immediately.
	// Used by afterDelete retry scenarios where required=true hook failed.
	if p.IdempotentSkip {
		return nil
	}

	// row_cleanup=true: delete the ComponentInstance DB row (terminal afterDelete sub-action).
	// Must be checked before lifecycle-hook routing because row_cleanup steps also carry
	// PluginService="lifecycle-hook" but must not execute any hook template.
	if p.RowCleanup {
		return a.runRowCleanup(ctx, p)
	}

	// lifecycle-hook routing: delegate to HookExecutor.
	if p.PluginService == "lifecycle-hook" {
		return a.runHook(ctx, p)
	}

	if p.ReleaseStep != "" {
		return a.runReleaseStep(ctx, p)
	}

	if p.Operation != "" {
		return a.runOperation(ctx, p)
	}

	// Validate parameters (standard plugin steps only)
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

		unlock, err := a.lockSubResourceHost(ctx, inst)
		if err != nil {
			a.markFailed(ctx, inst, p.ComponentID, err.Error())
			return err
		}
		defer unlock()
		if err := a.mergeReferenceSource(ctx, inst, p); err != nil {
			a.markFailed(ctx, inst, p.ComponentID, err.Error())
			return err
		}

		if !inst.HasPendingChanges && p.OrderedDeploySnapshot == nil {
			replanned, err := a.replanUnchangedComponent(ctx, inst, p)
			if err != nil {
				a.markFailed(ctx, inst, p.ComponentID, err.Error())
				return err
			}
			if !replanned {
				if a.logger != nil {
					a.logger.Info("Component has no pending changes, skipping execution; publishing existing output",
						zap.String("component_id", p.ComponentID),
						zap.String("component_ref", p.ComponentRef),
					)
				}
				return a.publishExistingOutput(ctx, p, inst)
			}
		} else {
			// 有待部署变更时，先标记为 deploying，避免 UI 长时间停留旧状态。
			inst.Status = storemodel.StatusDeploying
			if err := a.componentStore.Update(ctx.Context(), inst); err != nil && a.logger != nil {
				a.logger.Warn("Failed to set component status to deploying",
					zap.String("component_id", p.ComponentID),
					zap.Error(err),
				)
			}
		}
	}

	injectActorContext(p, inst)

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

	if len(p.ReleaseSteps) > 0 {
		return a.completeRelease(ctx, inst, p)
	}

	if err := a.planSubResources(ctx, inst, p); err != nil {
		a.markFailed(ctx, inst, p.ComponentID, err.Error())
		return err
	}

	// Convert config to structpb
	configStruct, err := a.pluginRequestConfig(p.Config)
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
		// 插件生命周期不支持该操作时跳过，不视为失败（如 cluster 类型不支持 update）。
		// Delete 除外：不支持删除意味着后台资源仍在，跳过会让平台误删实例记录。
		if resp.ErrorCode == errorCodeOperationNotSupported && p.Action != ActionDelete {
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

	resp, roundErr := a.awaitSubResources(ctx, inst, p, pluginReq, resp)
	if err := a.applySubResourceResults(ctx, inst, p, resp); err != nil {
		return err
	}
	if roundErr != nil {
		a.persistPartialOutput(ctx, inst, p, resp)
		a.markFailed(ctx, inst, p.ComponentID, roundErr.Error())
		return roundErr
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
	if err := a.finalizeApplicationOutput(ctx, inst, p, outputMap); err != nil {
		a.markFailed(ctx, inst, p.ComponentID, err.Error())
		return err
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

	// cluster_id 平铺回注（历史契约）：现有 dbm 集群类插件在 get/delete 时从顶层配置读取
	// cluster_id，此处保持不变，避免回归。
	if clusterID := strings.TrimSpace(asString(outputMap["cluster_id"])); clusterID != "" {
		if existing, ok := p.Config["cluster_id"].(string); !ok || strings.TrimSpace(existing) == "" {
			p.Config["cluster_id"] = clusterID
		}
	}

	// 通用只读通道：把上次执行持久化的完整 output 放到独立的 output_values 命名空间，
	// 供组件服务/插件读取原有产物（如 account_id）以便重试幂等。
	// 用独立命名空间而非平铺，避免覆盖用户在 update 时编辑的同名配置字段。
	if _, exists := p.Config["output_values"]; !exists {
		p.Config["output_values"] = outputMap
	}

	return nil
}

// asString 尽力把 output 值转为字符串（cluster_id 历史上以 string 存储）。
func asString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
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
	subresource.InjectPolicyOutputsForRender(result)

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
	// 子资源逐项结果由 applySubResourceResults 写回子资源表，步骤详情专有结果由 ShareData 承载，均不进入组件输出。
	delete(outputMap, plugin.OutputKeySubResults)
	delete(outputMap, plugin.OutputKeyStepResult)
	if len(outputMap) == 0 {
		return
	}

	target := inst
	if target == nil {
		var err error
		target, err = a.componentStore.GetByComponentID(persistContext(ctx), p.ComponentID)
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
	// 自定义动作只写输出列：动作可能持续数十分钟，整行回写会用开始时的快照覆盖期间编辑的草稿。
	var updateErr error
	if p.Operation != "" {
		updateErr = a.componentStore.UpdateOutputValues(persistContext(ctx), target.ID, target.OutputValues)
	} else {
		updateErr = a.componentStore.Update(persistContext(ctx), target)
	}
	if updateErr != nil {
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

// markAfterHookFailed is called when a required afterCreate/afterUpdate lifecycle hook fails
// (in RunBefore template rendering or runHook execution).
// It records the original hook event in metadata so the next deploy retries the correct hook chain
// (e.g. afterCreate) rather than treating the component as a config_update → afterUpdate.
//
// Scope: afterCreate and afterUpdate only. afterDelete failures are handled by the await_row_cleanup
// mechanism: the component stays in "deleting" state until row_cleanup runs, and retrying the delete
// task re-uses the idempotent_skip path. Mixing afterDelete into this path would corrupt
// pending_change_type (remove → config_update), which must never happen.
func (a *ComponentInstanceAction) markAfterHookFailed(ctx actionctx.ExecuteContext, p *ComponentInstanceParams) {
	if a.componentStore == nil || p.ComponentID == "" || !p.Required {
		return
	}
	if p.HookEvent != storemodel.HookEventAfterCreate && p.HookEvent != storemodel.HookEventAfterUpdate {
		return
	}
	inst, err := a.componentStore.GetByComponentID(persistContext(ctx), p.ComponentID)
	if err != nil || inst == nil {
		return
	}
	inst.SetAfterHookPendingEvent(p.HookEvent)
	inst.HasPendingChanges = true
	inst.PendingChangeType = storemodel.PendingChangeTypeConfigUpdate
	inst.Status = storemodel.StatusFailed
	if updateErr := a.componentStore.Update(persistContext(ctx), inst); updateErr != nil && a.logger != nil {
		a.logger.Warn("markAfterHookFailed: failed to persist state",
			zap.String("component_id", p.ComponentID),
			zap.String("hook_event", p.HookEvent),
			zap.Error(updateErr),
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
		target, err = a.componentStore.GetByComponentID(persistContext(ctx), componentID)
		if err != nil || target == nil {
			return
		}
	}
	target.Status = storemodel.StatusFailed
	target.StatusMessage = reason
	if err := a.componentStore.Update(persistContext(ctx), target); err != nil && a.logger != nil {
		a.logger.Warn("Failed to set component status to failed",
			zap.String("component_id", componentID),
			zap.Error(err),
		)
	}
}

// persistContext 返回保留 value、但不受取消影响的 context。
// FastFlow 步骤超时会取消执行 ctx；组件状态落库仍须成功，避免卡在中间态。
func persistContext(ctx actionctx.ExecuteContext) context.Context {
	if ctx == nil {
		return context.Background()
	}
	c := ctx.Context()
	if c == nil {
		return context.Background()
	}
	return context.WithoutCancel(c)
}

// resolvePollTimeout 解析异步轮询等待就绪的总时长。
// 优先取步骤 ctx 剩余 deadline 的 90%，留约 10% 余量，使业务侧先超时并返回
// 「component execution timed out」类错误，避免与 FastFlow 步骤超时抢跑导致仅看到 context cancelled。
// 无 deadline 时回退到插件 Timeout，再回退到默认值。
func resolvePollTimeout(ctx context.Context, p *ComponentInstanceParams) time.Duration {
	if ctx != nil {
		if deadline, ok := ctx.Deadline(); ok {
			remaining := time.Until(deadline)
			if remaining > 0 {
				return remaining * 90 / 100
			}
		}
	}
	if p != nil && p.Timeout > 0 {
		return time.Duration(p.Timeout) * time.Second
	}
	return defaultPollTimeout
}

// resolvePollRequestTimeout 返回轮询期间单次 Get 调用的超时（秒）。
// 优先取模板 get 动作超时；模板未声明时回退到原动作超时，保持既有行为。
func resolvePollRequestTimeout(
	p *ComponentInstanceParams, origReq *plugin.ExecuteComponentRequest,
) int32 {
	if p != nil && p.PollRequestTimeout > 0 {
		return p.PollRequestTimeout
	}
	if origReq == nil {
		return 0
	}
	return origReq.Timeout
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
		return p.ComponentType == "sandbox" && resp.ComponentPhase != "Deleted" && resp.Output != nil &&
			resp.Output.GetFields()["sandbox_operation"].GetStringValue() == "delete"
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
		if isPollConfigRoutingField(k) || k == "status" || k == plugin.OutputKeySubResults {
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
		// 单次 Get 超时：优先取模板 get 动作超时，避免直接复用 create/update/delete 的 Timeout。
		Timeout:      resolvePollRequestTimeout(p, origReq),
		InstanceType: origReq.InstanceType,
	}

	timeout := resolvePollTimeout(ctx.Context(), p)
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
		a.mergePollConfig(pollReq, resp)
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
	configStruct, err := a.pluginRequestConfig(p.Config)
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

	// 还原提交 FastFlow 前转义的模板载荷字段（\{\{ → {{）。
	// 必须在任何提前返回之前执行：无依赖步骤同样不能把 \{\{ 残留透传给插件。
	unescapeEngineEscapedParams(p)

	renderDeps := p.RenderDependencies
	// 串行任务用显式空列表区分“没有渲染依赖”和“按旧行为使用调度依赖”。
	if renderDeps == nil {
		renderDeps = p.Dependencies
	}

	isHookStep := p.PluginService == "lifecycle-hook"
	hasEnvRef := depgraph.HasEnvBuiltinRef(p.Config)
	scriptContent, hasResolvedScript := resolvedOperationScriptContent(p.ActionParams)
	hasScriptTemplate := hasResolvedScript && strings.Contains(scriptContent, "{{")
	hasScriptEnvRef := hasScriptTemplate && depgraph.HasEnvBuiltinRef(map[string]any{"script": scriptContent})

	// No dependencies/context or no config to render, skip. Lifecycle-hook steps
	// and steps referencing .__env still render so unresolved references fail fast
	// instead of being passed through to the executor.
	if (p.Config == nil && !hasScriptTemplate) ||
		(!isHookStep && !hasEnvRef && !hasScriptTemplate && len(renderDeps) == 0 && len(p.RenderData) == 0) {
		return nil
	}

	// 1. Build template data from persisted dependency context, then merge
	// current workflow ShareData per dependency key. Deep-merge nested maps so
	// runtime fields (e.g. message from plugin output) overlay frozen snapshot
	// without dropping snapshot-only keys (e.g. cluster_id from desired config
	// when ShareData only carries a thinner JSON object).
	data := cloneTemplateData(p.RenderData)
	depgraph.NormalizeEnvRenderData(data)
	for key, shareVal := range a.buildTemplateData(ctx, renderDeps) {
		// 禁止上游组件输出或任务 ShareData 覆盖平台内置的 __env 命名空间
		if key == depgraph.ReservedEnvNamespace {
			continue
		}
		data[key] = rendermerge.MergeDependencyValue(data[key], shareVal)
	}
	if hasEnvRef || hasScriptEnvRef {
		envCheckTarget := p.Config
		if hasScriptEnvRef {
			envCheckTarget = map[string]any{"config": p.Config, "script": scriptContent}
		}
		if envErr := depgraph.ValidateEnvRenderDataForConfig(envCheckTarget, data); envErr != nil {
			err := fmt.Errorf("组件 [%s] %w", p.ComponentRef, envErr)
			if a.componentStore != nil && !isHookStep && p.Operation == "" {
				a.markFailed(ctx, nil, p.ComponentID, err.Error())
			}
			if p.Operation != "" {
				a.clearActiveAction(ctx, p.ComponentID, ctx.BaseParam().WorkflowID)
			}
			if isHookStep && p.Required {
				a.markAfterHookFailed(ctx, p)
			}
			return err
		}
	}
	// 渲染前解密上游 __policies 中的密文输出
	data, revealErr := subresource.RevealPolicyOutputs(data, a.secretCipher)
	if revealErr != nil {
		err := fmt.Errorf("%w%s", revealErr, secretCipherHint)
		if a.componentStore != nil && !isHookStep && p.Operation == "" {
			a.markFailed(ctx, nil, p.ComponentID, err.Error())
		}
		if p.Operation != "" {
			a.clearActiveAction(ctx, p.ComponentID, ctx.BaseParam().WorkflowID)
		}
		return err
	}

	// 2. Render Config using templateengine. Missing dependency refs must fail fast
	// so users can see the exact unresolved variable in component status.
	engine := templateengine.New()
	if p.Config != nil && (isHookStep || hasEnvRef || len(renderDeps) > 0 || len(p.RenderData) > 0) {
		var rendered map[string]any
		var err error
		if isHookStep {
			rendered, err = renderHookInputConfigForAction(engine, p.Config, data, p)
		} else {
			rendered, err = renderConfigForAction(engine, p.Config, data, p.Action)
		}
		if err != nil {
			if a.componentStore != nil && !isHookStep && p.Operation == "" {
				a.markFailed(ctx, nil, p.ComponentID, err.Error())
			}
			if p.Operation != "" {
				a.clearActiveAction(ctx, p.ComponentID, ctx.BaseParam().WorkflowID)
			}
			// Required afterXxx hook rendering failure: record pending event so the next
			// deploy retries the correct hook chain instead of treating it as config_update.
			if isHookStep && p.Required {
				a.markAfterHookFailed(ctx, p)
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
	}
	if hasScriptTemplate {
		renderedScript, err := engine.RenderMapWithMissingKeyError(map[string]any{"script": scriptContent}, data)
		if err != nil {
			if p.Operation != "" {
				a.clearActiveAction(ctx, p.ComponentID, ctx.BaseParam().WorkflowID)
			}
			return fmt.Errorf("自定义脚本模板渲染失败: %w", err)
		}
		if rs, ok := p.ActionParams["_resolved_script"].(map[string]any); ok {
			rs["content"] = renderedScript["script"]
		}
	}

	if a.logger != nil {
		a.logger.Debug("Variable rendering completed",
			zap.String("component_ref", p.ComponentRef),
			zap.Int("upstream_count", len(data)),
		)
	}
	return nil
}

// unescapeEngineEscapedParams 还原提交 FastFlow 前转义的模板载荷字段。
func unescapeEngineEscapedParams(p *ComponentInstanceParams) {
	p.Config = templateutil.UnescapeTemplateDelimiters(p.Config)
	p.RenderData = templateutil.UnescapeTemplateDelimiters(p.RenderData)
	p.ActionParams = templateutil.UnescapeTemplateDelimiters(p.ActionParams)
	p.Context = templateutil.UnescapeStringMap(p.Context)
}

func resolvedOperationScriptContent(actionParams map[string]any) (string, bool) {
	if len(actionParams) == 0 {
		return "", false
	}
	rs, ok := actionParams["_resolved_script"].(map[string]any)
	if !ok {
		return "", false
	}
	content, ok := rs["content"].(string)
	return content, ok && content != ""
}

func renderConfigForAction(
	engine *templateengine.Engine,
	config map[string]any,
	data map[string]any,
	action string,
) (map[string]any, error) {
	if action != ActionDelete {
		return renderComponentConfigMap(engine, config, data)
	}

	result := make(map[string]any, len(config))
	for key, value := range config {
		if shouldSkipComponentConfigRenderField(key) {
			result[key] = value
			continue
		}
		renderedField, err := engine.RenderMapWithMissingKeyError(map[string]any{key: value}, data)
		if err != nil {
			// 引用 .__env 的字段在删除路径同样不允许吞错，防止将未渲染模板或空值发往外部系统
			if depgraph.HasEnvBuiltinRef(value) {
				return nil, err
			}
			result[key] = value
			continue
		}
		result[key] = renderedField[key]
	}
	return result, nil
}

func renderComponentConfigMap(
	engine *templateengine.Engine,
	config map[string]any,
	data map[string]any,
) (map[string]any, error) {
	result := make(map[string]any, len(config))
	for key, value := range config {
		if shouldSkipComponentConfigRenderField(key) {
			result[key] = value
			continue
		}
		renderedField, err := engine.RenderMapWithMissingKeyError(map[string]any{key: value}, data)
		if err != nil {
			return nil, err
		}
		result[key] = renderedField[key]
	}
	return result, nil
}

func shouldSkipComponentConfigRenderField(key string) bool {
	return key == "hooks"
}

func renderHookInputConfigForAction(
	engine *templateengine.Engine,
	config map[string]any,
	data map[string]any,
	p *ComponentInstanceParams,
) (map[string]any, error) {
	rendered, err := engine.RenderMapWithMissingKeyError(config, data)
	if err != nil {
		return nil, fmt.Errorf("%s 输入配置渲染失败: %w", hookRenderErrorSubject(p), err)
	}
	return rendered, nil
}

func hookRenderErrorSubject(p *ComponentInstanceParams) string {
	if p.HookName != "" {
		return fmt.Sprintf("Hook %s", p.HookName)
	}
	if p.TemplateRef != "" {
		return fmt.Sprintf("Hook template %s", p.TemplateRef)
	}
	return "Hook"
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
		subresource.InjectPolicyOutputsForRender(output)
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

	// Hook steps must not touch component state in RunAfter. Their ShareData key holds
	// hook executor output (HTTP response, etc.), not the component's plugin output.
	// Writing it here would:
	//   - Overwrite OutputValues with hook response, losing cluster_id/cluster_name/etc.
	//   - Prematurely clear HasPendingChanges, causing the host step's Run() to skip
	//     actual plugin execution (taking the publishExistingOutput early-exit path).
	// All state transitions (config flush, OutputValues, HasPendingChanges, Status) belong
	// exclusively to the host (plugin) step's RunAfter.
	if p.PluginService == "lifecycle-hook" || p.ReleaseStep != "" || p.Operation != "" {
		return nil
	}

	if p.OrderedDeploySnapshot != nil {
		// 用与组件草稿修改相同的行锁处理快照提交，避免覆盖建单后写入的新草稿。
		if tx, ok := a.componentStore.(componentstore.ComponentUpdateTransactionStore); ok {
			inst, err := a.componentStore.GetByComponentID(persistContext(ctx), p.ComponentID)
			if err != nil {
				return fmt.Errorf("加载待提交的组件 %s: %w", p.ComponentID, err)
			}
			if inst == nil {
				return fmt.Errorf("待提交的组件 %s 不存在", p.ComponentID)
			}
			flush := func(store componentstore.ComponentInstanceStore) error {
				return a.flushComponentStep(ctx, p, store)
			}
			return tx.WithUpdateTransaction(persistContext(ctx), []uint64{inst.ID}, flush)
		}
	}
	return a.flushComponentStep(ctx, p, a.componentStore)
}

func (a *ComponentInstanceAction) flushComponentStep(
	ctx actionctx.ExecuteContext, p *ComponentInstanceParams, store componentstore.ComponentInstanceStore,
) error {
	// 1. Get the ComponentInstance from store
	inst, err := store.GetByComponentID(persistContext(ctx), p.ComponentID)
	if err != nil {
		if a.logger != nil {
			a.logger.Error("RunAfter: failed to get component instance",
				zap.String("component_id", p.ComponentID),
				zap.Error(err),
			)
		}
		return fmt.Errorf("RunAfter: failed to get component instance %s: %w", p.ComponentID, err)
	}
	if inst == nil {
		if p.RowCleanup {
			// row_cleanup Run() already soft-deleted the row; nothing to flush.
			return nil
		}
		return fmt.Errorf("RunAfter: component instance not found: %s", p.ComponentID)
	}
	hadPendingChanges := inst.HasPendingChanges
	preserveDraft := false

	// 2. Flush declared config into InputConfig only when this run actually applied
	// pending changes. Execution config may contain recovery fields merged from
	// outputValues and must never be written back into input_config.
	//
	// 空 DesiredConfig 的成功提交（含 hooks-only/noop 宿主 create）也必须落盘
	// InputConfig={}。否则后续仅改 hooks 时 SaveCanvas 仍见 nil InputConfig，会把
	// PendingChangeType 判成 Add，错误展开 afterCreate 而非 afterUpdate。
	if snapshot := p.OrderedDeploySnapshot; snapshot != nil {
		draft, err := base64.StdEncoding.DecodeString(snapshot.Draft)
		if err != nil {
			return fmt.Errorf("任务中组件 %s 的声明配置快照编码无效", p.ComponentID)
		}
		preserveDraft = inst.HasPendingChanges &&
			(strconv.FormatInt(inst.SpecVersion, 10) != snapshot.SpecVersion || !bytes.Equal(inst.DesiredConfig, draft))
		if !snapshot.HookRetry && len(draft) > 0 {
			if !json.Valid(draft) {
				return fmt.Errorf("任务中组件 %s 的声明配置快照不是合法 JSON", p.ComponentID)
			}
			inst.InputConfig = storemodel.JSON(draft)
			inst.ConfigSetRefs = p.ConfigSetRefs
		}
		hadPendingChanges = true
	} else if hadPendingChanges && p.Action != ActionDelete {
		switch {
		case len(inst.DesiredConfig) > 0:
			inst.InputConfig = inst.DesiredConfig
			// 生效配置保存原始引用，同时记录本次展开使用的配置集文件版本，供删除时按版本展开
			inst.ConfigSetRefs = p.ConfigSetRefs
		case len(inst.InputConfig) == 0:
			inst.InputConfig = storemodel.JSON(`{}`)
			inst.ConfigSetRefs = nil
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
			applyConfigWriteback(a.logger, inst, outputMap)
			delete(outputMap, subresource.NamespacePolicies)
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

	// 4–5. Delete + afterDelete hooks: keep pending remove until row_cleanup so failed workflows
	// are not cleaned up as "undeployed orphans" while the hook chain is still active.
	if hadPendingChanges && p.Action == ActionDelete && p.AwaitRowCleanup {
		inst.Status = storemodel.ComponentStatusDeleting
		inst.StatusMessage = ""
		if err := store.Update(persistContext(ctx), inst); err != nil {
			if a.logger != nil {
				a.logger.Error("RunAfter: failed to update component instance (await_row_cleanup)",
					zap.String("component_id", p.ComponentID),
					zap.Error(err),
				)
			}
			return fmt.Errorf("RunAfter: failed to update component instance %s: %w", p.ComponentID, err)
		}
		if a.logger != nil {
			a.logger.Info("RunAfter: deferred pending clear until row_cleanup",
				zap.String("component_id", p.ComponentID),
				zap.String("component_ref", p.ComponentRef),
			)
		}
		return nil
	}

	// 4. Clear pending changes
	if !preserveDraft {
		inst.ClearPendingChanges()
	}

	// 5. 更新组件实例状态（仅在本次确实有待部署变更时更新）。
	if hadPendingChanges {
		switch p.Action {
		case ActionDelete:
			inst.Status = storemodel.StatusUndeployed
		default:
			inst.Status = storemodel.StatusRunning
			// Clear the after-hook retry marker only when we know the current deploy cycle
			// is genuinely committing a new deploy (hadPendingChanges=true, non-delete).
			// This is the earliest "commit point" in the chain; if an afterXxx hook later
			// fails, markAfterHookFailed will re-set the marker.
			inst.ClearAfterHookPendingEvent()
		}
		inst.StatusMessage = "" // 成功后清空状态描述
	}

	// 6. Persist
	if err := store.Update(persistContext(ctx), inst); err != nil {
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

// applyConfigWriteback 消费插件输出中的 plugin.OutputKeyConfigWriteback 保留字段，
// 把插件规范化后的配置项合并回 InputConfig——它既是查询返回的生效配置，也是 SaveCanvas
// 计算 diff 的基线，不合并会让下次保存冒出一次并不存在的变更。合并后该字段从 output
// 移除，不落 OutputValues。
func applyConfigWriteback(logger *zap.Logger, inst *storemodel.ComponentInstance, output map[string]any) {
	raw, exists := output[plugin.OutputKeyConfigWriteback]
	if !exists {
		return
	}
	delete(output, plugin.OutputKeyConfigWriteback)

	writeback, ok := raw.(map[string]any)
	if inst == nil || !ok || len(writeback) == 0 {
		return
	}
	writeback = preserveConfigSetRefs(inst.InputConfig, writeback)
	merged, applied := mergeJSONFields(inst.InputConfig, writeback)
	if !applied && logger != nil {
		logger.Warn("RunAfter: skip config writeback, input_config is invalid JSON")
	}
	inst.InputConfig = merged
}

// preserveConfigSetRefs 插件回写配置时跳过原始值为配置集引用表达式的字段，避免引用被展开后的正文覆盖。
func preserveConfigSetRefs(raw storemodel.JSON, writeback map[string]any) map[string]any {
	if len(raw) == 0 {
		return writeback
	}
	var original map[string]any
	if err := json.Unmarshal(raw, &original); err != nil || !configsetref.HasRefs(original) {
		return writeback
	}
	out := make(map[string]any, len(writeback))
	for k, v := range writeback {
		if prev, ok := original[k]; ok {
			out[k] = configsetref.PreserveRefs(prev, v)
		} else {
			out[k] = v
		}
	}
	return out
}

func mergeJSONFields(raw storemodel.JSON, fields map[string]any) (storemodel.JSON, bool) {
	data := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &data); err != nil || data == nil {
			return raw, false
		}
	}
	maps.Copy(data, fields)
	out, err := json.Marshal(data)
	if err != nil {
		return raw, false
	}
	return storemodel.JSON(out), true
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

// publishHookShareData 将 Hook 输出写入 ShareData（name 与步骤 step_key），供任务步骤 outputResult 展示。
func (a *ComponentInstanceAction) publishHookShareData(
	ctx actionctx.ExecuteContext,
	p *ComponentInstanceParams,
	out map[string]any,
) {
	if len(out) == 0 {
		return
	}
	b, marshalErr := json.Marshal(out)
	if marshalErr != nil {
		if a.logger != nil {
			a.logger.Warn("failed to marshal hook output for ShareData",
				zap.String("hook_name", p.HookName),
				zap.Error(marshalErr),
			)
		}
		return
	}
	output := string(b)
	if p.HookName != "" {
		_ = ctx.ShareData().Set(ctx.Context(), p.HookName, output)
	}
	taskKey := p.ComponentRef
	if taskKey == "" {
		taskKey = p.InstanceID
	}
	if taskKey != "" && taskKey != p.HookName {
		_ = ctx.ShareData().Set(ctx.Context(), taskKey, output)
	}
}

// injectActorContext 把组件持久化的创建人、空间、组件名与最后编辑人写入执行上下文，供插件还原真实操作人
// （异步任务里运行时 operator 兜底为 system）及填写负责人等字段。普通组件步骤与应用发布步骤共用。
func injectActorContext(p *ComponentInstanceParams, inst *storemodel.ComponentInstance) {
	if inst == nil {
		return
	}
	set := func(key, value string) {
		if p.Context == nil {
			p.Context = make(map[string]string)
		}
		p.Context[key] = value
	}
	// Inject component creator so downstream plugins can use it for owner/manager fields
	// (e.g. COS manager, CLB applicant).
	if inst.CreatedBy != "" {
		set("created_by", inst.CreatedBy)
	}
	if inst.SpaceID != "" {
		set("space_id", inst.SpaceID)
	}
	if name := strings.TrimSpace(inst.Name); name != "" {
		set("component_name", name)
	}
	// For update/delete, the persisted last editor is the most reliable operator
	// when the actual deploy task may be started later or by another actor.
	if (p.Action == ActionUpdate || p.Action == ActionDelete) && strings.TrimSpace(inst.LastEditedBy) != "" {
		set(auth.ExecutionContextUsername, inst.LastEditedBy)
		set(auth.ExecutionContextLastEditedBy, inst.LastEditedBy)
	}
}

// resolveHookOperator 解析 Hook 执行时的真实操作人。
//
// 背景：Hook 作为独立 DAG 步骤执行，走的是 Run() 早期分支（在组件创建/编辑人注入之前），
// 且异步任务链路里运行时上下文常无真实登录用户，ctx.BaseParam().Operator 会兜底成 "system"，
// 导致下游（如 bksops）以 system 调用触发 IAM 鉴权失败。
//
// 参考 internal/platformplugin.resolveActionOperator 的取值优先级，回落到组件持久化的
// 创建人/最后编辑人，尽量还原真实操作人：
//  1. 上下文显式透传的最后编辑人 / 登录名
//  2. 运行时真实登录用户（排除 "system" 兜底）
//  3. 组件持久化字段：更新/删除类事件取 LastEditedBy，否则取 CreatedBy
//  4. 上下文里的 created_by
//  5. 最终兜底为 ctx 的 operator（可能是 "system"）
func (a *ComponentInstanceAction) resolveHookOperator(ctx actionctx.ExecuteContext, p *ComponentInstanceParams) string {
	if p.Context != nil {
		if v := strings.TrimSpace(p.Context[auth.ExecutionContextLastEditedBy]); v != "" {
			return v
		}
		if v := strings.TrimSpace(p.Context[auth.ExecutionContextUsername]); v != "" {
			return v
		}
	}

	if op := strings.TrimSpace(ctx.BaseParam().Operator); op != "" && op != auth.SystemOperator {
		return op
	}

	if a.componentStore != nil && p.ComponentID != "" {
		if inst, err := a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID); err == nil && inst != nil {
			if isUpdateOrDeleteHookEvent(p.HookEvent) {
				if v := strings.TrimSpace(inst.LastEditedBy); v != "" {
					return v
				}
			}
			if v := strings.TrimSpace(inst.CreatedBy); v != "" {
				return v
			}
		}
	}

	if p.Context != nil {
		if v := strings.TrimSpace(p.Context["created_by"]); v != "" {
			return v
		}
	}

	return ctx.BaseParam().Operator
}

// isUpdateOrDeleteHookEvent 判断 Hook 事件是否属于更新/删除类（此时最后编辑人比创建人更可靠）。
func isUpdateOrDeleteHookEvent(event string) bool {
	switch event {
	case storemodel.HookEventBeforeUpdate, storemodel.HookEventAfterUpdate,
		storemodel.HookEventBeforeDelete, storemodel.HookEventAfterDelete:
		return true
	default:
		return false
	}
}

// runHook delegates execution to plugin-server's lifecycle-hook runtime.
func (a *ComponentInstanceAction) runHook(ctx actionctx.ExecuteContext, p *ComponentInstanceParams) error {
	if a.pluginClient == nil {
		return fmt.Errorf("plugin client not configured")
	}

	var envID uint64
	// RenderData may contain environment_id as float64 from JSON.
	if rd, ok := p.RenderData["environment_id"]; ok {
		envID = toUint64(rd)
	}

	hookConfig := map[string]any{
		"input": p.Config,
		"context": map[string]any{
			"componentName":  p.ComponentRef,
			"environmentId":  envID,
			"name":           p.HookName,
			"hookEvent":      p.HookEvent,
			"templateRef":    p.TemplateRef,
			"required":       p.Required,
			"operator":       a.resolveHookOperator(ctx, p),
			"stepKey":        p.ComponentRef,
			"idempotentSkip": p.IdempotentSkip,
		},
	}
	configStruct, err := structpb.NewStruct(hookConfig)
	if err != nil {
		return fmt.Errorf("failed to convert hook config: %w", err)
	}

	resp, err := a.pluginClient.ExecuteComponent(ctx.Context(), &plugin.ExecuteComponentRequest{
		Action:        "execute",
		PluginService: "lifecycle-hook",
		ComponentID:   p.ComponentID,
		ComponentType: p.ComponentType,
		Config:        configStruct,
		Context:       p.Context,
		TaskID:        ctx.BaseParam().WorkflowID,
		Timeout:       p.Timeout,
		InstanceType:  p.InstanceType,
	})
	if err != nil {
		if !p.Required {
			a.publishHookShareData(ctx, p, map[string]any{
				"bk_hook_failed":   true,
				"bk_hook_required": false,
				"bk_hook_error":    err.Error(),
			})
			return nil
		}
		a.markAfterHookFailed(ctx, p)
		return fmt.Errorf("execute lifecycle hook: %w", err)
	}
	if resp == nil || !resp.Success {
		if !p.Required {
			msg := "lifecycle hook returned failure"
			if resp != nil && resp.ErrorMessage != "" {
				msg = resp.ErrorMessage
			}
			a.publishHookShareData(ctx, p, map[string]any{
				"bk_hook_failed":   true,
				"bk_hook_required": false,
				"bk_hook_error":    msg,
			})
			return nil
		}
		a.markAfterHookFailed(ctx, p)
		if resp != nil && resp.ErrorMessage != "" {
			return fmt.Errorf("execute lifecycle hook: %s", resp.ErrorMessage)
		}
		return fmt.Errorf("execute lifecycle hook failed")
	}

	out := map[string]any{}
	if resp.Output != nil {
		out = resp.Output.AsMap()
	}

	a.publishHookShareData(ctx, p, out)
	return nil
}

// runRowCleanup deletes the ComponentInstance DB row.
// It is the terminal sub-action in the afterDelete hook chain.
func (a *ComponentInstanceAction) runRowCleanup(ctx actionctx.ExecuteContext, p *ComponentInstanceParams) error {
	if a.componentStore == nil {
		return nil
	}
	if p.ComponentID == "" {
		return fmt.Errorf("row_cleanup: component_id is required")
	}
	inst, err := a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID)
	if err != nil {
		if a.logger != nil {
			a.logger.Warn("row_cleanup: component instance not found, treating as already deleted",
				zap.String("component_id", p.ComponentID),
				zap.Error(err),
			)
		}
		return nil
	}
	if err := a.componentStore.Delete(ctx.Context(), inst.ID); err != nil {
		if a.logger != nil {
			a.logger.Error("row_cleanup: failed to delete component instance",
				zap.String("component_id", p.ComponentID),
				zap.Error(err),
			)
		}
		return fmt.Errorf("row_cleanup: failed to delete component instance %s: %w", p.ComponentID, err)
	}
	if a.logger != nil {
		a.logger.Info("row_cleanup: component instance deleted",
			zap.String("component_id", p.ComponentID),
		)
	}
	return nil
}

// toUint64 converts common numeric types to uint64.
func toUint64(v any) uint64 {
	if v == nil {
		return 0
	}
	switch n := v.(type) {
	case uint64:
		return n
	case int:
		return uint64(n)
	case int64:
		return uint64(n)
	case float64:
		return uint64(n)
	case float32:
		return uint64(n)
	}
	return 0
}
