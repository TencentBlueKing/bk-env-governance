package platformplugin

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// advertisedActions 返回向 plugin-server 声明的动作：五个标准生命周期操作、策略展开、应用保留动作
// （发布步骤、发布步骤规划、应用配置校验）与自定义动作保留动作。
func advertisedActions() []string {
	actions := make([]string, 0, len(types.StandardActions)+5)
	for _, action := range types.StandardActions {
		actions = append(actions, string(action))
	}
	return append(actions, pkgplugin.ActionExpandSubResources, pkgplugin.ActionReleaseStep,
		pkgplugin.ActionReleasePlan, pkgplugin.ActionValidateConfig, pkgplugin.ActionCustomAction)
}

// executeExpand 将策略展开请求路由到实现了 SubResourceExpander 的组件插件；未实现时返回校验错误，由平台阻断规划。
func (h *Handler) executeExpand(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	componentType, p, err := h.resolvePluginFromInputParams(req.InputParams)
	if err != nil {
		return h.actionErrorResponse(err)
	}
	expander, ok := p.(pkgplugin.SubResourceExpander)
	if !ok {
		return h.actionErrorResponse(types.ErrValidation("component_type",
			fmt.Sprintf("组件类型 %s 未实现策略展开能力", componentType)))
	}
	expandReq, err := pkgplugin.ExpandRequestFromConfig(req.InputParams.AsMap())
	if err != nil {
		return h.actionErrorResponse(types.ErrValidation(pkgplugin.ConfigKeyExpandRequest, err.Error()))
	}
	result, err := expander.ExpandSubResources(ctx, expandReq)
	if err != nil {
		return h.actionErrorResponse(err)
	}
	output, err := pkgplugin.ExpandResultToOutput(result)
	if err != nil {
		return h.actionErrorResponse(types.ErrInternal(err))
	}
	outputStruct, err := h.toStruct(output)
	if err != nil {
		return h.actionErrorResponse(types.ErrInternal(err))
	}
	h.logger.Debug("expanded sub resources",
		zap.String("component_type", string(componentType)),
		zap.Int("resources", len(result.Resources)),
	)
	return &pb.ActionResponse{Success: true, Output: outputStruct}, nil
}

// executeReleaseStep 将应用发布步骤路由到实现了 ReleaseStepExecutor 的应用插件；未实现时返回校验错误，应用发布失败。
// 调用前按步骤所属生命周期动作应用 ConfigEnricher，与 create / update / delete 一致。
func (h *Handler) executeReleaseStep(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	componentType, p, err := h.resolvePluginFromInputParams(req.InputParams)
	if err != nil {
		return h.actionErrorResponse(err)
	}
	executor, ok := p.(pkgplugin.ReleaseStepExecutor)
	if !ok {
		return h.actionErrorResponse(types.ErrValidation("component_type",
			fmt.Sprintf("组件类型 %s 未实现应用发布步骤", componentType)))
	}
	step, config, err := pkgplugin.ReleaseStepFromConfig(req.InputParams.AsMap())
	if err != nil {
		return h.actionErrorResponse(types.ErrValidation(pkgplugin.ConfigKeyReleaseStep, err.Error()))
	}
	if req.InstanceType != "" {
		config["instance_type"] = req.InstanceType
	}
	action := types.ActionType(step.Action)
	operator := resolveActionOperator(req.Context, ctx)
	if action == types.ActionCreate {
		if createdBy := req.Context["created_by"]; createdBy != "" {
			operator = createdBy
		}
	}
	enrichPluginConfig(p, action, config, plugin.ActionContext{
		Operator:       operator,
		RequestContext: req.Context,
		ComponentID:    req.ComponentId,
	})
	output, err := executor.ExecuteReleaseStep(ctx, step, config)
	if err != nil {
		return h.actionErrorResponse(err)
	}
	outputStruct, err := h.toStruct(output)
	if err != nil {
		return h.actionErrorResponse(types.ErrInternal(err))
	}
	return &pb.ActionResponse{Success: true, Output: outputStruct}, nil
}

// executeCustomAction 将组件自定义动作路由到实现了 CustomActionExecutor 的插件；未实现时返回校验错误。
// 输出与 Get 同构，按 Get 的方式提取组件就绪状态，任务层据此决定是否继续轮询。
// 插件出错时仍随响应返回已产生的输出，任务层据此落库已提交的外部事务，避免重试重复提单。
func (h *Handler) executeCustomAction(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	componentType, p, err := h.resolvePluginFromInputParams(req.InputParams)
	if err != nil {
		return h.actionErrorResponse(err)
	}
	executor, ok := p.(pkgplugin.CustomActionExecutor)
	if !ok {
		return h.actionErrorResponse(types.ErrValidation("component_type",
			fmt.Sprintf("组件类型 %s 未实现自定义动作", componentType)))
	}
	action, config, err := pkgplugin.CustomActionFromConfig(req.InputParams.AsMap())
	if err != nil {
		return h.actionErrorResponse(types.ErrValidation(pkgplugin.ConfigKeyCustomAction, err.Error()))
	}
	if req.InstanceType != "" {
		config["instance_type"] = req.InstanceType
	}
	if req.ComponentId != "" {
		config["component_id"] = req.ComponentId
	}
	enrichPluginConfig(p, types.ActionGet, config, plugin.ActionContext{
		Operator:       resolveActionOperator(req.Context, ctx),
		RequestContext: req.Context,
		ComponentID:    req.ComponentId,
	})

	h.logger.Info("executing custom action",
		zap.String("component_id", req.ComponentId),
		zap.String("component_type", string(componentType)),
		zap.String("action", action.Name),
	)
	output, err := executor.ExecuteCustomAction(ctx, action, config)
	if err != nil {
		return h.actionErrorResponseWithOutput(err, output)
	}
	outputStruct, err := h.toStruct(output)
	if err != nil {
		return h.actionErrorResponse(types.ErrInternal(err))
	}
	return h.actionSuccessResponse(outputStruct), nil
}
