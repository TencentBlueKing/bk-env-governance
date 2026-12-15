package task

import (
	"context"
	"encoding/base64"
	"fmt"
	"slices"
	"strconv"
	"strings"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/internal/task/action"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// buildSequentialPlan 逐项展开步骤，用本项最后一步串联下一项。
func (s *Service) buildSequentialPlan(ctx context.Context, steps []*pb.TaskStepSpec,
	resolution *componentStepResolution) ([]*taskservice.StepSpec, error) {
	var err error
	deployments := make(map[string]int, len(steps))
	for i, step := range steps {
		inst := resolution.instanceMap[step.ResourceId]
		if inst == nil {
			return nil, status.Errorf(codes.NotFound, "component instance not found: %s", step.ResourceId)
		}
		if step.Operation != "" {
			continue
		}
		ref := componentNamespace(inst)
		if previous, ok := deployments[ref]; ok {
			if steps[previous].ResourceId == step.ResourceId {
				return nil, status.Errorf(codes.InvalidArgument, "组件 %s 在同一次串行任务中最多部署一次", step.ResourceId)
			}
			return nil, status.Errorf(codes.InvalidArgument, "任务内存在重复的步骤 ID: %q", ref)
		}
		if err := validateSequentialDeployment(inst, step); err != nil {
			return nil, err
		}
		deployments[ref] = i
	}

	result := make([]*taskservice.StepSpec, 0, len(steps))
	stepOwners := make(map[string]string, len(steps))
	for i, step := range steps {
		inst := resolution.instanceMap[step.ResourceId]
		ref := componentNamespace(inst)
		var expanded []*taskservice.StepSpec
		if step.Operation != "" {
			op, err := s.resolveOperationStep(ctx, resolution, inst, step)
			if err != nil {
				return nil, err
			}
			op.StepKey = fmt.Sprintf("%s#op#%02d#%s", ref, i+1, step.Operation)
			expanded = []*taskservice.StepSpec{op}
		} else {
			upstreams := s.resolveRenderDependencies(ctx, inst.ComponentID, resolution.instanceMap, resolution.idToRef)
			for _, upstream := range upstreams {
				if publishAt, ok := deployments[upstream]; ok && publishAt > i {
					return nil, status.Errorf(codes.FailedPrecondition, "组件 %s 必须先于依赖它的组件 %s 部署", upstream, ref)
				}
			}
			expanded, err = s.buildDeploymentSteps(ctx, resolution, inst, step, pluginActionUpdate, nil, nil)
			if err != nil {
				return nil, err
			}

			// 宿主回写与插件执行使用同一份建单快照，后置 Hook 重试不提交新的草稿。
			hookRetry := inst.GetAfterHookPendingEvent() == model.HookEventAfterUpdate
			draft := resolution.declaredDrafts[inst.ComponentID]
			for _, built := range expanded {
				if built.Target.ResourceType == resourceTypeReleaseStep {
					built.Params["ordered_release"] = true
				} else if built.StepKey == ref && built.Target.ResourceType == "component" {
					built.Params[action.OrderedDeploySnapshotParam] = map[string]any{
						"spec_version": strconv.FormatInt(inst.SpecVersion, 10),
						"draft":        base64.StdEncoding.EncodeToString(draft),
						"hook_retry":   hookRetry,
					}
				}
			}
			next := *inst
			next.Status = model.StatusRunning
			if !hookRetry && len(inst.DesiredConfig) > 0 {
				next.InputConfig = inst.DesiredConfig
			}
			resolution.instanceMap[inst.ComponentID] = &next
		}
		if len(expanded) == 0 {
			return nil, status.Errorf(codes.Internal, "组件 %s 未生成任何串行步骤", ref)
		}
		for localIndex, built := range expanded {
			configureSequentialRenderDependencies(built, ref, i, deployments)
			if owner, duplicate := stepOwners[built.StepKey]; duplicate {
				return nil, status.Errorf(codes.InvalidArgument, "任务内存在重复的步骤 ID %q（组件 %s 和 %s）",
					built.StepKey, owner, ref)
			}
			stepOwners[built.StepKey] = ref
			if localIndex == 0 {
				if len(built.Dependencies) != 0 {
					return nil, status.Errorf(codes.Internal, "串行步骤 %s 的段首存在意外依赖", built.StepKey)
				}
			} else if !slices.Equal(built.Dependencies, []string{expanded[localIndex-1].StepKey}) {
				return nil, status.Errorf(codes.Internal, "串行步骤 %s 的展开结果不是线性链", built.StepKey)
			}
			if localIndex == 0 && len(result) > 0 {
				built.Dependencies = []string{result[len(result)-1].StepKey}
			}
			result = append(result, built)
		}
	}
	return result, nil
}

// 动作项只使用生效配置；本次不会发布的草稿不应参与依赖推导或阻断建单。
func sequentialConfigSources(
	instances []*model.ComponentInstance, steps []*pb.TaskStepSpec,
) []*model.ComponentInstance {
	publishes := make(map[string]bool)
	for _, step := range steps {
		if step.GetOperation() == "" {
			publishes[step.GetResourceId()] = true
		}
	}
	result := slices.Clone(instances)
	for i, inst := range result {
		if inst != nil && (!publishes[inst.ComponentID] || inst.GetAfterHookPendingEvent() == model.HookEventAfterUpdate) {
			applied := *inst
			applied.DesiredConfig = nil
			result[i] = &applied
		}
	}
	return result
}

func (s *Service) sequentialRenderInstances(
	ctx context.Context, selected []*model.ComponentInstance, vars map[string]any,
) ([]*model.ComponentInstance, error) {
	if err := validateSingleEnvironment(selected); err != nil {
		return nil, err
	}
	first := slices.IndexFunc(selected, func(inst *model.ComponentInstance) bool { return inst != nil })
	if first < 0 {
		return mergeDerivedDependencies(selected, false)
	}
	anchor := selected[first]
	envID := *anchor.EnvironmentID
	if expected := stringFromAny(vars["environment_id"]); expected != "" && s.envStore != nil {
		env, err := s.envStore.Get(ctx, envID)
		if err != nil {
			return nil, fmt.Errorf("failed to load sequential task environment: %w", err)
		}
		if env == nil || env.EnvironmentID != expected || env.SpaceID != anchor.SpaceID {
			return nil, status.Error(codes.FailedPrecondition, "串行任务的组件已不属于请求环境")
		}
	}
	all, _, err := s.componentStore.ListByEnvironment(ctx, envID, &componentstore.ListOptions{Page: 1, PageSize: 10000})
	if err != nil {
		return nil, fmt.Errorf("failed to list components for sequential rendering: %w", err)
	}
	seen := make(map[string]bool, len(selected))
	for _, inst := range selected {
		if inst != nil {
			seen[inst.ComponentID] = true
		}
	}
	sources := slices.Clone(selected)
	for _, external := range all {
		if external != nil && !seen[external.ComponentID] && external.SpaceID == anchor.SpaceID {
			applied := *external
			applied.DesiredConfig = nil
			sources = append(sources, &applied)
		}
	}
	// 不因与计划无关的组件草稿成环而拒绝任务；环境入口已检查发布项可达的依赖。
	return mergeDerivedDependencies(sources, false)
}

func validateSequentialDeployment(inst *model.ComponentInstance, step *pb.TaskStepSpec) error {
	action, _, err := resolvePluginAction(inst)
	if err != nil {
		return status.Errorf(codes.FailedPrecondition, "组件 %s 无法确定部署动作: %v", inst.ComponentID, err)
	}
	if action != pluginActionUpdate {
		return status.Errorf(codes.FailedPrecondition, "组件 %s 的串行部署动作必须为 update，实际为 %s", inst.ComponentID, action)
	}
	if err := validateExpectedAction(step, action); err != nil {
		return err
	}
	version := step.GetExpectedSpecVersion()
	if version < 0 {
		return status.Errorf(codes.InvalidArgument, "组件 %s 的预期草稿版本不能为负数", inst.ComponentID)
	}
	if version != 0 && version != inst.SpecVersion {
		return status.Errorf(codes.Aborted, "组件 %s 草稿版本不匹配：expected=%d，actual=%d",
			inst.ComponentID, version, inst.SpecVersion)
	}
	return nil
}

// configureSequentialRenderDependencies 区分调度边和渲染边：只有本任务已部署的真实依赖
// 提供工作流输出，外部或尚未部署的组件使用建单时的 render_data。
func configureSequentialRenderDependencies(
	step *taskservice.StepSpec, ref string, index int, deployments map[string]int,
) {
	deps := []string{} // 明确禁用从调度前驱推导渲染依赖的旧行为。
	for _, dep := range stringSliceFromParam(step.Params["render_dependencies"]) {
		if publishAt, ok := deployments[dep]; ok && publishAt < index && !slices.Contains(deps, dep) {
			deps = append(deps, dep)
		}
	}
	publishAt, hasDeployment := deployments[ref]
	event, _ := step.Params["hook_event"].(string)
	if (hasDeployment && publishAt < index) || strings.HasPrefix(event, "after") {
		if !slices.Contains(deps, ref) {
			deps = append(deps, ref)
		}
	}
	step.Params["render_dependencies"] = deps
}

// validateSingleEnvironment 有序任务仅允许同一空间下同一环境内的组件。
func validateSingleEnvironment(instances []*model.ComponentInstance) error {
	var first *model.ComponentInstance
	for _, inst := range instances {
		if inst == nil {
			continue
		}
		if inst.EnvironmentID == nil {
			return status.Errorf(codes.InvalidArgument, "有序任务不支持空间级组件 %s", inst.ComponentID)
		}
		if first == nil {
			first = inst
		} else if inst.SpaceID != first.SpaceID || *inst.EnvironmentID != *first.EnvironmentID {
			return status.Errorf(codes.InvalidArgument, "任务包含跨环境组件 %s", inst.ComponentID)
		}
	}
	return nil
}
