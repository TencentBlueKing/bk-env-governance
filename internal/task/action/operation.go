package action

import (
	"encoding/json"
	"fmt"
	"maps"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/task/actionctx"
	"github.com/Tencent/bk-env-governance/pkg/lock"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	operationLockKeyPrefix = "component-action/"
	outputKeyActiveAction  = "_active_action"
)

// runOperation 执行组件自定义动作：以 _custom_action 调用插件，未就绪时以 Get 轮询至终态。
// 不经过 HasPendingChanges 判定，只回写组件输出；不修改声明配置、待发布标记与组件状态，失败也不标记组件失败。
// 首次输出（含外部事务标识）在轮询前落库，任务重试时插件据此只推进、不重复提单。
// 同一组件同一时刻只允许一个自定义动作执行：通过 TryLocker 非阻塞抢锁，未抢到直接报错且不清除进行中标记。
func (a *ComponentInstanceAction) runOperation(ctx actionctx.ExecuteContext, p *ComponentInstanceParams) error {
	if err := p.Validate(); err != nil {
		return fmt.Errorf("parameter validation failed: %w", err)
	}
	if a.componentStore == nil {
		return fmt.Errorf("component store is required for custom action %s", p.Operation)
	}

	if a.hostLocker != nil {
		lockKey := operationLockKeyPrefix + p.ComponentID
		if tryLocker, ok := a.hostLocker.(lock.TryLocker); ok {
			unlock, acquired, lockErr := tryLocker.TryLock(ctx.Context(), lockKey)
			if lockErr != nil {
				return fmt.Errorf("获取自定义动作互斥锁失败: %w", lockErr)
			}
			if !acquired {
				return fmt.Errorf("组件 %s 已有正在执行的自定义动作，请等待当前操作完成后重试", p.ComponentID)
			}
			defer unlock()
		} else {
			unlock, lockErr := a.hostLocker.Lock(ctx.Context(), lockKey)
			if lockErr != nil {
				return fmt.Errorf("获取自定义动作互斥锁失败: %w", lockErr)
			}
			defer unlock()
		}
	}
	// 仅在持有组件操作锁后注册清理，确保并发被拒绝的任务不会误删正在执行任务的 _active_action。
	workflowID := ctx.BaseParam().WorkflowID
	defer a.clearActiveAction(ctx, p.ComponentID, workflowID)

	inst, err := a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID)
	if err != nil {
		return fmt.Errorf("failed to get component instance %s: %w", p.ComponentID, err)
	}
	injectActorContext(p, inst)

	config := maps.Clone(p.Config)
	if config == nil {
		config = make(map[string]any, 3)
	}
	// 步骤参数中的输出是建任务时的快照；以执行时最新持久化的输出覆盖，
	// 插件才能据 pending_tasks 识别重试与并发操作，不重复提单。
	if len(inst.OutputValues) > 0 {
		var latest map[string]any
		if err := json.Unmarshal(inst.OutputValues, &latest); err != nil {
			return fmt.Errorf("failed to parse output_values of %s: %w", p.ComponentID, err)
		}
		maps.Copy(config, latest)
	}
	if p.ProviderType != "" {
		config["provider"] = p.ProviderType
	}
	config["component_type"] = p.ComponentType
	if err := a.injectDynamicContext(ctx, inst, p, config); err != nil {
		return err
	}
	pollConfig, err := a.pluginRequestConfig(config)
	if err != nil {
		return fmt.Errorf("failed to convert config: %w", err)
	}
	actionCtx, err := toMap(plugin.CustomActionContext{
		Name:           p.Operation,
		TaskID:         workflowID,
		StepKey:        p.ComponentRef,
		LegacyJobNames: !p.ScopedExternalJobs,
		Params:         p.ActionParams,
	})
	if err != nil {
		return err
	}
	config[plugin.ConfigKeyCustomAction] = actionCtx
	configStruct, err := a.pluginRequestConfig(config)
	if err != nil {
		return fmt.Errorf("failed to convert config: %w", err)
	}

	req := &plugin.ExecuteComponentRequest{
		Action:        plugin.ActionCustomAction,
		PluginService: p.PluginService,
		ProviderType:  p.ProviderType,
		ComponentID:   p.ComponentID,
		ComponentType: p.ComponentType,
		Config:        configStruct,
		Context:       p.Context,
		TaskID:        workflowID,
		Timeout:       p.Timeout,
		InstanceType:  p.InstanceType,
	}
	resp, err := a.pluginClient.ExecuteComponent(ctx.Context(), req)
	if err != nil {
		return fmt.Errorf("自定义动作 %s 执行失败: %w", p.Operation, err)
	}
	var stepResult any
	if resp != nil && resp.Output != nil {
		stepResult = resp.Output.AsMap()[plugin.OutputKeyStepResult]
	}
	a.persistPartialOutput(ctx, inst, p, resp)
	defer a.publishOperationOutput(ctx, p, inst, stepResult)
	if !resp.Success {
		return fmt.Errorf("自定义动作 %s 执行失败: %s (code: %s)", p.Operation, resp.ErrorMessage, resp.ErrorCode)
	}

	if !resp.ComponentReady {
		pollReq := *req
		pollReq.Config = pollConfig
		a.mergePollConfig(&pollReq, resp)
		if _, err := a.pollForCompletion(ctx, inst, &pollReq, p); err != nil {
			return fmt.Errorf("自定义动作 %s 未成功完成: %w", p.Operation, err)
		}
	}

	if a.logger != nil {
		a.logger.Info("Component custom action succeeded",
			zap.String("component_id", p.ComponentID),
			zap.String("operation", p.Operation),
		)
	}
	return nil
}

// clearActiveAction 清理组件 OutputValues 中属于本次任务的 _active_action 标记。
func (a *ComponentInstanceAction) clearActiveAction(
	ctx actionctx.ExecuteContext,
	componentID string,
	workflowID string,
) {
	if a.componentStore == nil || componentID == "" || workflowID == "" {
		return
	}
	latest, err := a.componentStore.GetByComponentID(persistContext(ctx), componentID)
	if err != nil || latest == nil || len(latest.OutputValues) == 0 {
		return
	}
	var outputMap map[string]any
	if err := json.Unmarshal(latest.OutputValues, &outputMap); err != nil || outputMap == nil {
		return
	}
	active, ok := outputMap[outputKeyActiveAction].(map[string]any)
	if !ok {
		return
	}
	if activeID, _ := active["task_id"].(string); activeID != workflowID {
		return
	}
	delete(outputMap, outputKeyActiveAction)
	encoded, err := json.Marshal(outputMap)
	if err != nil {
		return
	}
	if err := a.componentStore.UpdateOutputValues(persistContext(ctx), latest.ID, storemodel.JSON(encoded)); err != nil {
		if a.logger != nil {
			a.logger.Warn("Failed to clear active custom action marker",
				zap.String("component_id", componentID),
				zap.String("task_id", workflowID),
				zap.Error(err),
			)
		}
	}
}

// publishOperationOutput 把组件当前输出及步骤专有结果（_step_result）写入 ShareData，作为任务详情中的步骤结果。
// inst.OutputValues 已由 persistPartialOutput 逐轮合并，且已剥离 _step_result 与 _active_action 避免污染输出。
func (a *ComponentInstanceAction) publishOperationOutput(
	ctx actionctx.ExecuteContext,
	p *ComponentInstanceParams,
	inst *storemodel.ComponentInstance,
	stepResult any,
) {
	merged := map[string]any{}
	if inst != nil && len(inst.OutputValues) > 0 {
		if err := json.Unmarshal(inst.OutputValues, &merged); err != nil || merged == nil {
			merged = map[string]any{}
		}
		delete(merged, outputKeyActiveAction)
	}
	if stepResult != nil {
		merged[plugin.OutputKeyStepResult] = stepResult
	}
	if len(merged) == 0 {
		return
	}
	encoded, err := json.Marshal(merged)
	if err != nil {
		return
	}
	if err := ctx.ShareData().Set(ctx.Context(), p.ComponentRef, string(encoded)); err != nil && a.logger != nil {
		a.logger.Warn("Failed to publish custom action output",
			zap.String("component_id", p.ComponentID),
			zap.Error(err),
		)
	}
}
