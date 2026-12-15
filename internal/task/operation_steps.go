package task

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	"github.com/Tencent/bk-env-governance/pkg/customaction"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func (s *Service) resolveOperationStep(
	ctx context.Context,
	resolution *componentStepResolution,
	inst *model.ComponentInstance,
	step *pb.TaskStepSpec,
) (*taskservice.StepSpec, error) {
	if step.OverrideParams != nil {
		return nil, status.Errorf(codes.InvalidArgument, "组件 %s 的自定义动作 %s 不支持 overrideParams",
			inst.ComponentID, step.Operation)
	}
	if err := validateExpectedAction(step, "custom_action"); err != nil {
		return nil, err
	}
	tmpl := resolution.templates[inst.TemplateID]
	if err := s.validateCustomActionStep(inst, tmpl, step); err != nil {
		return nil, err
	}
	return s.buildOperationStep(ctx, inst, tmpl, step,
		resolution.operatorContext, resolution.instanceMap, resolution.idToRef, resolution.envNumberingCache)
}

// validateCustomActionStep 校验模板声明、适用状态与输入参数。
func (s *Service) validateCustomActionStep(
	inst *model.ComponentInstance, tmpl *model.ComponentTemplate, step *pb.TaskStepSpec,
) error {
	if tmpl == nil {
		if s.templateStore != nil {
			return status.Errorf(codes.FailedPrecondition, "组件 %s 绑定的模板 %s 不存在，无法执行自定义动作 %s",
				inst.ComponentID, inst.TemplateID, step.Operation)
		}
		return nil
	}
	actionDef, err := customaction.FindInTemplate(tmpl, inst.InstanceType, step.Operation)
	if errors.Is(err, customaction.ErrActionNotDeclared) {
		return status.Errorf(codes.InvalidArgument, "组件 %s: %v", inst.ComponentID, err)
	}
	if err != nil {
		return fmt.Errorf("component %s: %w", inst.ComponentID, err)
	}
	if err := customaction.ValidateApplicable(inst, actionDef); err != nil {
		if errors.Is(err, customaction.ErrActionNotApplicable) {
			return status.Errorf(codes.FailedPrecondition, "组件 %s: %v", inst.ComponentID, err)
		}
		return fmt.Errorf("component %s: %w", inst.ComponentID, err)
	}
	if _, err := customaction.ValidateInputParams(actionDef, step.GetActionParams()); err != nil {
		if errors.Is(err, customaction.ErrActionParamsNotSupported) || errors.Is(err, customaction.ErrActionParamsInvalid) {
			return status.Errorf(codes.InvalidArgument, "组件 %s 动作 %s: %v", inst.ComponentID, step.Operation, err)
		}
		return fmt.Errorf("component %s action %s: %w", inst.ComponentID, step.Operation, err)
	}
	return nil
}

// buildOperationStep 构建执行组件自定义动作的单步步骤。
// 与发布步骤不同：插件动作固定为 _custom_action，配置取已发布的 InputConfig（不取草稿），
// 并按 Get 的规则合并已有输出；不展开生命周期 Hook 与发布步骤。
func (s *Service) buildOperationStep(
	ctx context.Context,
	inst *model.ComponentInstance,
	tmpl *model.ComponentTemplate,
	protoStep *pb.TaskStepSpec,
	operatorContext map[string]string,
	instanceMap map[string]*model.ComponentInstance,
	idToRef map[string]string,
	envNumberingCache map[uint64]*resolvedEnvNumbering,
) (*taskservice.StepSpec, error) {
	if len(inst.InputConfig) == 0 {
		return nil, fmt.Errorf("component %s has no deployed config; custom action %s requires a deployed component",
			inst.ComponentID, protoStep.Operation)
	}
	config, err := jsonToMap(inst.InputConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to parse input_config for %s: %w", inst.ComponentID, err)
	}
	if len(inst.OutputValues) > 0 {
		if outputMap, outErr := jsonToMap(inst.OutputValues); outErr == nil {
			mergeOutputIntoConfig(config, outputMap, pluginActionGet)
		}
	}
	if inst.Provider != "" {
		config["provider"] = inst.Provider
	}

	actionParams, resolvedContent, err := s.resolveOperationActionParams(ctx, inst, protoStep)
	if err != nil {
		return nil, err
	}

	stepParams := map[string]any{
		stepParamConfig: config,
		"operation":     protoStep.Operation,
	}
	if len(actionParams) > 0 {
		stepParams["action_params"] = actionParams
	}
	if stepContext := componentStepContext(operatorContext, inst); len(stepContext) > 0 {
		stepParams["context"] = stepContext
	}
	if renderDeps := s.resolveRenderDependencies(ctx, inst.ComponentID, instanceMap, idToRef); len(renderDeps) > 0 {
		stepParams["render_dependencies"] = renderDeps
	}
	renderData := s.buildRenderData(ctx, inst.ComponentID, instanceMap, idToRef)
	if strings.Contains(resolvedContent, "{{") {
		renderData = s.mergeEnvironmentRenderData(ctx, inst, renderData)
		if err := validateScriptEnvRefs(inst, resolvedContent); err != nil {
			return nil, err
		}
	}
	renderData, err = s.attachAndValidateEnvNumbering(ctx, inst, config, renderData, envNumberingCache)
	if err != nil {
		return nil, err
	}
	if len(renderData) > 0 {
		stepParams["render_data"] = renderData
	}

	requestedTimeout := protoStep.TimeoutSeconds
	if requestedTimeout == 0 && tmpl != nil {
		if actionDef, findErr := customaction.FindInTemplate(tmpl, inst.InstanceType, protoStep.Operation); findErr == nil {
			requestedTimeout = customaction.ResolveTaskTimeout(
				actionDef, actionParams, customaction.DefaultStepTimeoutSlackSeconds,
			)
		}
	}
	timeout := resolveComponentStepTimeouts(inst, tmpl, plugin.ActionCustomAction, requestedTimeout, stepParams)
	return &taskservice.StepSpec{
		StepKey:    componentNamespace(inst),
		Name:       inst.DisplayName,
		ActionType: taskservice.ActionTypeComponentInstance,
		Action:     plugin.ActionCustomAction,
		Target: &taskservice.StepTarget{
			ResourceType:  "component",
			ResourceID:    inst.ComponentID,
			ResourceName:  inst.Name,
			ComponentType: inst.ComponentType,
			PluginService: inst.PluginService(),
			ProviderType:  inst.Provider,
			InstanceType:  inst.InstanceType,
		},
		Params:  stepParams,
		Timeout: timeout,
	}, nil
}

// resolveOperationActionParams 解析自定义动作参数；若引用了配置集脚本，
// 按所属空间读取配置集最新版本并冻结正文、版本号与摘要到 _resolved_script。
func (s *Service) resolveOperationActionParams(
	ctx context.Context,
	inst *model.ComponentInstance,
	protoStep *pb.TaskStepSpec,
) (map[string]any, string, error) {
	if protoStep.GetActionParams() == nil || len(protoStep.GetActionParams().GetFields()) == 0 {
		return nil, "", nil
	}
	actionParams := protoStep.GetActionParams().AsMap()
	csName, _ := actionParams["configset"].(string)
	fileName, _ := actionParams["file"].(string)
	csName = strings.TrimSpace(csName)
	fileName = strings.TrimSpace(fileName)
	if csName == "" || fileName == "" {
		return actionParams, "", nil
	}
	if s.configSetSource == nil {
		return nil, "", fmt.Errorf("配置集存储未注入，无法读取脚本 %s/%s", csName, fileName)
	}
	cs, ver, err := s.configSetSource.GetVersion(ctx, inst.SpaceID, csName, 0)
	if err != nil {
		return nil, "", fmt.Errorf("读取配置集 %s 失败: %w", csName, err)
	}
	if cs == nil || ver == nil {
		return nil, "", fmt.Errorf("当前空间不存在配置集 %s", csName)
	}
	file, ok := ver.Files.Find(fileName)
	if !ok {
		return nil, "", fmt.Errorf("配置集 %s（v%d）中不存在文件 %s", csName, ver.Version, fileName)
	}
	sum := file.SHA256
	if sum == "" {
		sum = configsetref.Digest(file.Content)
	}
	actionParams["_resolved_script"] = map[string]any{
		"configset": csName,
		"version":   ver.Version,
		"file":      file.Name,
		"sha256":    sum,
		"content":   file.Content,
	}
	return actionParams, file.Content, nil
}

// mergeEnvironmentRenderData 为含模板引用的自定义脚本补充同环境全部组件的渲染数据，
// 使配置集运维脚本可以引用同环境已部署组件输出（不限于组件自身显式依赖）。
func (s *Service) mergeEnvironmentRenderData(
	ctx context.Context,
	inst *model.ComponentInstance,
	renderData map[string]any,
) map[string]any {
	if inst == nil || inst.EnvironmentID == nil || s.componentStore == nil {
		return renderData
	}
	instances, _, err := s.componentStore.ListByEnvironment(ctx, *inst.EnvironmentID, &componentstore.ListOptions{
		Page:     1,
		PageSize: 10000,
	})
	if err != nil || len(instances) == 0 {
		return renderData
	}
	if renderData == nil {
		renderData = make(map[string]any, len(instances))
	}
	for _, item := range instances {
		ref := strings.TrimSpace(componentNamespace(item))
		if ref == "" {
			continue
		}
		if _, exists := renderData[ref]; exists {
			continue
		}
		if data, ok := componentRenderData(item); ok {
			renderData[ref] = data
		}
	}
	return renderData
}

func validateScriptEnvRefs(inst *model.ComponentInstance, content string) error {
	report, err := depgraph.ExtractEnvBuiltinRefs(map[string]any{"script": content})
	if err != nil {
		return fmt.Errorf("组件 [%s] 脚本模板语法错误: %w", inst.Name, err)
	}
	if len(report.InvalidPaths) > 0 {
		return fmt.Errorf("组件 [%s] 脚本引用了不支持的环境内置字段 %v", inst.Name, report.InvalidPaths)
	}
	if report.Used && inst.IsSpaceScoped() {
		return fmt.Errorf("空间级公共组件 [%s] 脚本不支持引用 .__env 环境内置变量", inst.Name)
	}
	return nil
}

// componentStepContext 返回组件步骤的执行上下文：操作人上下文之上补充空间业务 ID 与组件名称。
// 二者取自组件实例本身（非空字段），环境部署、销毁、空间级组件与自定义动作均可拿到。
func componentStepContext(operatorContext map[string]string, inst *model.ComponentInstance) map[string]string {
	stepContext := mapsClone(operatorContext)
	set := func(key, value string) {
		if stepContext == nil {
			stepContext = make(map[string]string, 2)
		}
		stepContext[key] = value
	}
	if inst.SpaceID != "" {
		set("space_id", inst.SpaceID)
	}
	if name := strings.TrimSpace(inst.Name); name != "" {
		set("component_name", name)
	}
	return stepContext
}
