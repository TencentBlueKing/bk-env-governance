package platformplugin

import (
	"context"
	"errors"
	"fmt"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// executeReleasePlan 将发布步骤规划请求路由到实现了 ReleasePlanner 的应用插件；未实现时返回校验错误，任务创建失败。
func (h *Handler) executeReleasePlan(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	componentType, p, err := h.resolvePluginFromInputParams(req.InputParams)
	if err != nil {
		return h.actionErrorResponse(err)
	}
	planner, ok := p.(pkgplugin.ReleasePlanner)
	if !ok {
		return h.actionErrorResponse(types.ErrValidation("component_type",
			fmt.Sprintf("组件类型 %s 未实现发布步骤规划", componentType)))
	}
	appReq, err := pkgplugin.ApplicationRequestFromConfig(req.InputParams.AsMap())
	if err != nil {
		return h.actionErrorResponse(types.ErrValidation(pkgplugin.ConfigKeyApplicationRequest, err.Error()))
	}
	steps, err := planner.PlanReleaseSteps(ctx, appReq.Action, appReq.Config)
	if err != nil {
		return h.applicationErrorResponse(err)
	}
	output, err := pkgplugin.ReleasePlanToOutput(steps)
	if err != nil {
		return h.actionErrorResponse(types.ErrInternal(err))
	}
	outputStruct, err := h.toStruct(output)
	if err != nil {
		return h.actionErrorResponse(types.ErrInternal(err))
	}
	return &pb.ActionResponse{Success: true, Output: outputStruct}, nil
}

// executeValidateConfig 将应用配置校验请求路由到实现了 ApplicationConfigValidator 的应用插件；
// 未实现时返回校验错误，保存被拒绝（仅声明 dynamicReleaseSteps 的应用会被调用）。
func (h *Handler) executeValidateConfig(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	componentType, p, err := h.resolvePluginFromInputParams(req.InputParams)
	if err != nil {
		return h.actionErrorResponse(err)
	}
	validator, ok := p.(pkgplugin.ApplicationConfigValidator)
	if !ok {
		return h.actionErrorResponse(types.ErrValidation("component_type",
			fmt.Sprintf("组件类型 %s 未实现应用配置校验", componentType)))
	}
	appReq, err := pkgplugin.ApplicationRequestFromConfig(req.InputParams.AsMap())
	if err != nil {
		return h.actionErrorResponse(types.ErrValidation(pkgplugin.ConfigKeyApplicationRequest, err.Error()))
	}
	if err := validator.ValidateApplicationConfig(ctx, appReq.Config, appReq.Applied, appReq.Carrier); err != nil {
		return h.applicationErrorResponse(err)
	}
	return &pb.ActionResponse{Success: true}, nil
}

// applicationErrorResponse 插件错误只回传原因本身（不带错误码前缀），平台直接展示给用户。
func (h *Handler) applicationErrorResponse(err error) (*pb.ActionResponse, error) {
	resp, _ := h.actionErrorResponse(err)
	var pe *types.PluginError
	if errors.As(err, &pe) {
		resp.ErrorMessage = pe.Message
	}
	return resp, nil
}
