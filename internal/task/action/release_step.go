package action

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/internal/task/actionctx"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

const releaseStepKeySep = "#release#"

// ReleaseStepKey 返回应用发布步骤的 step key：<宿主 step key>#release#<步骤名>。
func ReleaseStepKey(hostKey, stepName string) string {
	return hostKey + releaseStepKeySep + stepName
}

func releaseStepName(stepKey string) string {
	if i := strings.LastIndex(stepKey, releaseStepKeySep); i >= 0 {
		return stepKey[i+len(releaseStepKeySep):]
	}
	return stepKey
}

// readStepOutput 读取本任务内某步骤写入 ShareData 的输出。
func readStepOutput(ctx actionctx.ExecuteContext, stepKey string) map[string]any {
	raw, ok := ctx.ShareData().GetString(stepKey)
	if !ok || raw == "" {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

// runReleaseStep 执行应用的单个发布步骤：以保留动作 _release_step 调用插件，产物写入本步骤的 ShareData。
// create / update 在应用没有待部署变更时跳过，与宿主步骤一致；delete 总要执行。
// 动态发布步骤额外注入部署载体上下文与应用已生效输出。
// 失败时应用标记为失败并返回错误，任务引擎不再调度后续步骤与宿主步骤。
func (a *ComponentInstanceAction) runReleaseStep(ctx actionctx.ExecuteContext, p *ComponentInstanceParams) error {
	index := slices.Index(p.ReleaseSteps, p.ComponentRef)
	if index < 0 {
		return fmt.Errorf("发布步骤 %s 不在应用的发布步骤列表中", p.ComponentRef)
	}
	isDelete := p.Action == ActionDelete
	var inst *storemodel.ComponentInstance
	if a.componentStore != nil && p.ComponentID != "" {
		var err error
		inst, err = a.componentStore.GetByComponentID(ctx.Context(), p.ComponentID)
		if err != nil {
			return fmt.Errorf("failed to get component instance %s: %w", p.ComponentID, err)
		}
		if inst != nil && !inst.HasPendingChanges && !isDelete && !p.OrderedRelease {
			if a.logger != nil {
				a.logger.Info("Component has no pending changes, skipping release step",
					zap.String("component_id", p.ComponentID),
					zap.String("step", p.ReleaseStep),
				)
			}
			return nil
		}
		if inst != nil && index == 0 && !isDelete {
			inst.Status = storemodel.StatusDeploying
			inst.StatusMessage = ""
			if err := a.componentStore.Update(ctx.Context(), inst); err != nil && a.logger != nil {
				a.logger.Warn("Failed to set component status to deploying", zap.Error(err))
			}
		}
	}

	previous := map[string]map[string]any{}
	for _, key := range p.ReleaseSteps[:index] {
		if out := readStepOutput(ctx, key); out != nil {
			previous[releaseStepName(key)] = out
		}
	}
	config := make(map[string]any, len(p.Config)+3)
	for k, v := range p.Config {
		config[k] = v
	}
	if p.ProviderType != "" {
		config["provider"] = p.ProviderType
	}
	config["component_type"] = p.ComponentType
	injectActorContext(p, inst)
	if err := a.injectDynamicContext(ctx, inst, p, config); err != nil {
		reason := fmt.Sprintf("发布步骤 %s 失败：%v", p.ReleaseStep, err)
		a.markFailed(ctx, inst, p.ComponentID, reason)
		return fmt.Errorf("%s", reason)
	}
	stepCtx, err := toMap(plugin.ReleaseStepContext{
		Step: p.ReleaseStep, Index: index, Action: p.Action, TaskID: ctx.BaseParam().WorkflowID,
		StepKey: p.ComponentRef, LegacyJobNames: !p.ScopedExternalJobs, Previous: previous,
	})
	if err != nil {
		return err
	}
	config[plugin.ConfigKeyReleaseStep] = stepCtx
	configStruct, err := structpb.NewStruct(config)
	if err != nil {
		reason := fmt.Sprintf("发布步骤 %s 配置无效：%v", p.ReleaseStep, err)
		a.markFailed(ctx, inst, p.ComponentID, reason)
		return fmt.Errorf("%s", reason)
	}

	resp, err := a.pluginClient.ExecuteComponent(ctx.Context(), &plugin.ExecuteComponentRequest{
		Action:        plugin.ActionReleaseStep,
		PluginService: p.PluginService,
		ProviderType:  p.ProviderType,
		ComponentID:   p.ComponentID,
		ComponentType: p.ComponentType,
		Config:        configStruct,
		Context:       p.Context,
		TaskID:        ctx.BaseParam().WorkflowID,
		Timeout:       p.Timeout,
		InstanceType:  p.InstanceType,
	})
	if err == nil && !resp.Success {
		err = fmt.Errorf("%s (code: %s)", resp.ErrorMessage, resp.ErrorCode)
	}
	if err != nil {
		reason := fmt.Sprintf("发布步骤 %s 失败：%v", p.ReleaseStep, err)
		a.markFailed(ctx, inst, p.ComponentID, reason)
		return fmt.Errorf("%s", reason)
	}

	output := map[string]any{}
	if resp.Output != nil {
		output = resp.Output.AsMap()
	}
	data, err := json.Marshal(output)
	if err != nil {
		return fmt.Errorf("failed to serialize release step output: %w", err)
	}
	if err := ctx.ShareData().Set(ctx.Context(), p.ComponentRef, string(data)); err != nil {
		return fmt.Errorf("failed to store release step output: %w", err)
	}
	if a.logger != nil {
		a.logger.Info("Release step succeeded",
			zap.String("component_id", p.ComponentID),
			zap.String("step", p.ReleaseStep),
		)
	}
	return nil
}

// ContextKeyComponentName 动态发布步骤透传给插件的应用组件名（执行上下文字段）。
const ContextKeyComponentName = "component_name"

// injectDynamicContext 为动态发布步骤注入 _carrier 与 _applied_output，并在执行上下文中透传组件名；静态发布步骤不注入。
// 载体输出依次取本任务上游产出、宿主步骤渲染上下文、环境内同名实例（含待删除）的已持久化输出。
// 载体查不到时 create / update 报错；delete 注入 missing 由插件跳过主机操作。
func (a *ComponentInstanceAction) injectDynamicContext(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	config map[string]any,
) error {
	if inst == nil || a.templateStore == nil {
		return nil
	}
	tpl, err := a.templateStore.GetByTemplateID(ctx.Context(), inst.TemplateID)
	if err != nil || tpl == nil {
		return nil
	}
	def, err := application.Definition(tpl)
	if err != nil {
		return err
	}
	if !application.IsDynamic(def) {
		return nil
	}
	carrier, err := application.CarrierOf(p.Config)
	if err != nil {
		return err
	}
	output, err := a.carrierOutput(ctx, inst, p, carrier.Name)
	if err != nil {
		return err
	}
	switch {
	case output != nil:
		config[plugin.ConfigKeyCarrier] = application.CarrierContext(carrier, output)
	case p.Action == ActionDelete:
		config[plugin.ConfigKeyCarrier] = map[string]any{
			"type": carrier.Type, "name": carrier.Name, "hosts": []any{}, "missing": true,
		}
	default:
		return fmt.Errorf("部署载体 %s 不存在或尚无输出", carrier.Name)
	}
	applied, err := decodeJSONObject(inst.OutputValues)
	if err != nil {
		return fmt.Errorf("应用已生效输出无效：%w", err)
	}
	config[plugin.ConfigKeyAppliedOutput] = applied
	if p.Context == nil {
		p.Context = make(map[string]string, 1)
	}
	p.Context[ContextKeyComponentName] = inst.Name
	return nil
}

func (a *ComponentInstanceAction) carrierOutput(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	name string,
) (map[string]any, error) {
	if out := readStepOutput(ctx, name); out != nil {
		return out, nil
	}
	if out, ok := p.RenderData[name].(map[string]any); ok {
		return out, nil
	}
	if inst.EnvironmentID == nil {
		return nil, nil
	}
	instances, _, err := a.componentStore.ListByEnvironment(ctx.Context(), *inst.EnvironmentID,
		&componentstore.ListOptions{Page: 1, PageSize: 10000})
	if err != nil {
		return nil, fmt.Errorf("查询部署载体 %s 失败：%w", name, err)
	}
	for _, candidate := range instances {
		if candidate.Name != name || len(candidate.OutputValues) == 0 {
			continue
		}
		out, err := decodeJSONObject(candidate.OutputValues)
		if err != nil {
			return nil, fmt.Errorf("部署载体 %s 输出无效：%w", name, err)
		}
		return out, nil
	}
	return nil, nil
}

func decodeJSONObject(raw storemodel.JSON) (map[string]any, error) {
	out := map[string]any{}
	if len(raw) == 0 || string(raw) == "null" {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{}
	}
	return out, nil
}

// completeRelease 是声明了发布步骤的应用宿主步骤：不调用生命周期操作，按顺序合并各步骤产物
// （以已持久化输出为基线），校验运行端点后发布到 ShareData，由 RunAfter 提升生效配置与输出。
func (a *ComponentInstanceAction) completeRelease(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
) error {
	merged, err := a.buildDownstreamOutputMap(ctx, inst, p, nil)
	if err != nil {
		merged = map[string]any{}
	}
	for _, key := range p.ReleaseSteps {
		for k, v := range readStepOutput(ctx, key) {
			merged[k] = v
		}
	}
	if err := a.finalizeApplicationOutput(ctx, inst, p, merged); err != nil {
		a.markFailed(ctx, inst, p.ComponentID, err.Error())
		return err
	}
	data, err := json.Marshal(merged)
	if err != nil {
		return fmt.Errorf("failed to serialize release output: %w", err)
	}
	if err := ctx.ShareData().Set(ctx.Context(), p.ComponentRef, string(data)); err != nil {
		a.markFailed(ctx, inst, p.ComponentID, err.Error())
		return fmt.Errorf("failed to store release output: %w", err)
	}
	return nil
}

// finalizeApplicationOutput 校验应用层组件输出中的运行端点，并就地写入对应的字符串输出；非应用组件直接通过。
// 删除产出不再对外提供运行端点，不校验。
func (a *ComponentInstanceAction) finalizeApplicationOutput(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	output map[string]any,
) error {
	if inst == nil || a.templateStore == nil || p.Action == ActionDelete {
		return nil
	}
	tpl, err := a.templateStore.GetByTemplateID(ctx.Context(), inst.TemplateID)
	if err != nil || tpl == nil {
		return nil
	}
	def, err := application.Definition(tpl)
	if err != nil {
		return err
	}
	if err := application.ValidateEndpoints(def, output); err != nil {
		return fmt.Errorf("运行端点校验失败：%w", err)
	}
	application.FlattenEndpoints(def, output)
	return nil
}

func toMap(v any) (map[string]any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}
