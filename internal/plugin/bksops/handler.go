// Package bksops 实现基于标准运维(bksops)的 PluginResourceService 查询接口，
// 为前端 bksops-hook 表单提供业务模板列表与模板全局变量的动态数据源。
package bksops

import (
	"context"
	"strings"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bksops"
)

// Handler 实现 bksops 相关的 PluginResourceService RPC。
type Handler struct {
	client bksops.Client
	logger *zap.Logger
}

// NewHandler 创建 bksops handler；client 可为 nil（未配置时相关接口返回 Unavailable）。
func NewHandler(client bksops.Client, logger *zap.Logger) *Handler {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Handler{client: client, logger: logger}
}

// ListBkSopsTemplates 查询业务下的标准运维流程模板列表。
func (h *Handler) ListBkSopsTemplates(
	ctx context.Context,
	req *pb.ListBkSopsTemplatesRequest,
	rsp *pb.ListBkSopsTemplatesResponse,
) error {
	if h == nil || h.client == nil {
		return status.Error(codes.Unavailable, "bksops not configured")
	}
	bizID := strings.TrimSpace(req.GetBkBizId())
	if bizID == "" {
		return status.Error(codes.InvalidArgument, "bkBizId is required")
	}
	operator := strings.TrimSpace(req.GetOperator())
	if operator == "" {
		return status.Error(codes.InvalidArgument, "operator is required")
	}

	templates, err := h.client.GetBusinessTemplateList(ctx,
		&bksops.TemplateListPathPara{BkBizID: bizID, Operator: operator},
		&bksops.TemplateRequest{
			TemplateSource: strings.TrimSpace(req.GetTemplateSource()),
			Scope:          bksops.Scope(strings.TrimSpace(req.GetScope())),
		},
	)
	if err != nil {
		h.logger.Error("list bksops templates failed", zap.Error(err))
		return status.Errorf(codes.Internal, "list bksops templates failed: %v", err)
	}

	rsp.Templates = make([]*pb.BkSopsTemplate, 0, len(templates))
	for _, t := range templates {
		if t == nil {
			continue
		}
		rsp.Templates = append(rsp.Templates, &pb.BkSopsTemplate{
			Id:        int64(t.ID),
			Name:      t.Name,
			BkBizId:   t.BkBizID,
			BkBizName: t.BkBizName,
			Creator:   t.Creator,
			Editor:    t.Editor,
		})
	}
	return nil
}

// GetBkSopsTemplateInfo 查询模板详情中的自定义全局变量。
func (h *Handler) GetBkSopsTemplateInfo(
	ctx context.Context,
	req *pb.GetBkSopsTemplateInfoRequest,
	rsp *pb.GetBkSopsTemplateInfoResponse,
) error {
	if h == nil || h.client == nil {
		return status.Error(codes.Unavailable, "bksops not configured")
	}
	bizID := strings.TrimSpace(req.GetBkBizId())
	templateID := strings.TrimSpace(req.GetTemplateId())
	if bizID == "" || templateID == "" {
		return status.Error(codes.InvalidArgument, "bkBizId and templateId are required")
	}
	operator := strings.TrimSpace(req.GetOperator())
	if operator == "" {
		return status.Error(codes.InvalidArgument, "operator is required")
	}

	constants, err := h.client.GetBusinessTemplateInfo(ctx,
		&bksops.TemplateDetailPathPara{BkBizID: bizID, TemplateID: templateID, Operator: operator},
		&bksops.TemplateRequest{},
	)
	if err != nil {
		h.logger.Error("get bksops template info failed", zap.Error(err))
		return status.Errorf(codes.Internal, "get bksops template info failed: %v", err)
	}

	rsp.Constants = make([]*pb.BkSopsConstant, 0, len(constants))
	for _, c := range constants {
		rsp.Constants = append(rsp.Constants, &pb.BkSopsConstant{
			Key:        c.Key,
			Name:       c.Name,
			Index:      int32(c.Index),
			Desc:       c.Desc,
			SourceType: c.SourceType,
			CustomType: c.CustomType,
		})
	}
	return nil
}
