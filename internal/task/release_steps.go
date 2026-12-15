package task

import (
	"context"
	"fmt"
	"strings"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/internal/task/action"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	stepParamConfig           = "config"
	resourceTypeReleaseStep   = "release_step"
	defaultReleaseStepTimeout = int32(600)
)

// expandReleaseSteps 将声明了有序发布步骤的应用宿主步骤展开为：
//
//	[beforeXxx hooks] → release step 1 → … → release step N → 宿主步骤 → [afterXxx hooks]
//
// 每个发布步骤是独立的任务步骤，单独记录状态；任一步骤失败时后续步骤与宿主步骤均不执行，应用标记失败。
// 宿主步骤不调用生命周期操作，只汇总各步骤产物、校验运行端点并提升生效配置。
// 宿主步骤未被标记为 noop（后置 Hook 重试）时展开：
//   - 静态发布步骤（application.releaseSteps）仅 create / update；
//   - 动态发布步骤（application.dynamicReleaseSteps）经插件保留动作 _release_plan 按实例配置规划，含 delete；
//     平台不解析应用流程配置；delete 的宿主步骤不汇总发布步骤产物，继续走插件 Delete 与组件记录清理。
func expandReleaseSteps(
	ctx context.Context,
	planner releasePlanner,
	inst *model.ComponentInstance,
	tmpl *model.ComponentTemplate,
	pluginAction string,
	hostSpec *taskservice.StepSpec,
	expanded []*taskservice.StepSpec,
) ([]*taskservice.StepSpec, error) {
	if noop, _ := hostSpec.Params["noop"].(bool); noop {
		return expanded, nil
	}
	def, err := application.Definition(tmpl)
	if err != nil {
		return nil, fmt.Errorf("component %s: %w", inst.ComponentID, err)
	}
	steps, err := releaseStepsFor(ctx, planner, inst, def, pluginAction, hostSpec)
	if err != nil {
		return nil, fmt.Errorf("component %s: %w", inst.ComponentID, err)
	}
	if len(steps) == 0 {
		return expanded, nil
	}

	stepRef := hostSpec.StepKey
	targetName := inst.DisplayName
	if strings.TrimSpace(targetName) == "" {
		targetName = inst.Name
	}
	deps := hostSpec.Dependencies
	releaseSpecs := make([]*taskservice.StepSpec, 0, len(steps))
	keys := make([]string, 0, len(steps))
	for _, step := range steps {
		timeout := step.GetTimeoutSeconds()
		if timeout == 0 {
			timeout = defaultReleaseStepTimeout
		}
		title := strings.TrimSpace(step.GetTitle())
		if title == "" {
			title = step.GetName()
		}
		params := map[string]any{
			stepParamConfig: hostSpec.Params[stepParamConfig],
			"release_step":  step.GetName(),
			"timeout":       timeout,
		}
		for _, key := range []string{"context", "render_dependencies", "render_data"} {
			if v, ok := hostSpec.Params[key]; ok {
				params[key] = v
			}
		}
		key := action.ReleaseStepKey(stepRef, step.GetName())
		releaseSpecs = append(releaseSpecs, &taskservice.StepSpec{
			StepKey:    key,
			Name:       fmt.Sprintf("%s-release-%s", targetName, title),
			ActionType: taskservice.ActionTypeComponentInstance,
			Action:     pluginAction,
			Target: &taskservice.StepTarget{
				ResourceType:  resourceTypeReleaseStep,
				ResourceID:    inst.ComponentID,
				ResourceName:  targetName,
				ComponentType: inst.ComponentType,
				PluginService: hostSpec.Target.PluginService,
				ProviderType:  hostSpec.Target.ProviderType,
				InstanceType:  hostSpec.Target.InstanceType,
			},
			Params:       params,
			Dependencies: deps,
			Timeout:      timeout,
		})
		keys = append(keys, key)
		deps = []string{key}
	}

	hostSpec.Dependencies = deps
	if pluginAction != pluginActionDelete {
		hostSpec.Params["release_steps"] = keys
	}
	for _, spec := range releaseSpecs {
		spec.Params["release_steps"] = keys
	}

	result := make([]*taskservice.StepSpec, 0, len(expanded)+len(releaseSpecs))
	for _, spec := range expanded {
		if spec == hostSpec {
			result = append(result, releaseSpecs...)
		}
		result = append(result, spec)
	}
	return result, nil
}

// releasePlanner 经插件规划动态应用的发布步骤（由 plugin.ClientApplication 实现）。
type releasePlanner interface {
	PlanReleaseSteps(
		ctx context.Context, target plugin.ApplicationTarget, action string, config map[string]any,
	) ([]plugin.ReleaseStepPlan, error)
}

// releasePlanTimeoutSeconds 规划发布步骤是纯计算，插件调用超时取较短值。
const releasePlanTimeoutSeconds = int32(30)

// releaseStepsFor 返回本次操作需要展开的发布步骤；非应用模板或无需展开时返回空。
func releaseStepsFor(
	ctx context.Context,
	planner releasePlanner,
	inst *model.ComponentInstance,
	def *componentpb.ApplicationDefinition,
	pluginAction string,
	hostSpec *taskservice.StepSpec,
) ([]*componentpb.ReleaseStepDefinition, error) {
	if def == nil {
		return nil, nil
	}
	if !application.IsDynamic(def) {
		if pluginAction != pluginActionCreate && pluginAction != pluginActionUpdate {
			return nil, nil
		}
		return def.GetReleaseSteps(), nil
	}
	if pluginAction != pluginActionCreate && pluginAction != pluginActionUpdate && pluginAction != pluginActionDelete {
		return nil, nil
	}
	if planner == nil {
		return nil, fmt.Errorf("未配置插件客户端，无法规划发布步骤")
	}
	config, _ := hostSpec.Params[stepParamConfig].(map[string]any)
	planned, err := planner.PlanReleaseSteps(ctx, plugin.ApplicationTarget{
		PluginService: hostSpec.Target.PluginService,
		Provider:      hostSpec.Target.ProviderType,
		ComponentType: inst.ComponentType,
		ComponentID:   inst.ComponentID,
		InstanceType:  hostSpec.Target.InstanceType,
		Timeout:       releasePlanTimeoutSeconds,
	}, pluginAction, config)
	if err != nil {
		return nil, fmt.Errorf("规划发布步骤失败: %w", err)
	}
	steps := make([]*componentpb.ReleaseStepDefinition, 0, len(planned))
	for _, p := range planned {
		steps = append(steps, &componentpb.ReleaseStepDefinition{Name: p.Name, TimeoutSeconds: p.TimeoutSeconds})
	}
	return steps, nil
}

// releasePlanner 返回规划动态应用发布步骤的插件调用方。
func (s *Service) releasePlanner() releasePlanner {
	if s.appPlanner != nil {
		return s.appPlanner
	}
	if s.pluginClient == nil {
		return nil
	}
	return plugin.ClientApplication{Client: s.pluginClient}
}
