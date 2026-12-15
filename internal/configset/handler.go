package configset

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
)

// Handler 将 ConfigSetService RPC 转发到 Service。
type Handler struct {
	svc *Service
}

// NewHandler 创建 ConfigSetService handler。
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

var _ pb.ConfigSetServiceHandler = (*Handler)(nil)

// CreateConfigSet 创建配置集。
func (h *Handler) CreateConfigSet(
	ctx context.Context, req *pb.CreateConfigSetRequest, rsp *pb.CreateConfigSetResponse,
) error {
	out, err := h.svc.CreateConfigSet(ctx, req)
	if err != nil {
		return err
	}
	rsp.ConfigSet = out.ConfigSet
	return nil
}

// UpdateConfigSet 更新配置集。
func (h *Handler) UpdateConfigSet(
	ctx context.Context, req *pb.UpdateConfigSetRequest, rsp *pb.UpdateConfigSetResponse,
) error {
	out, err := h.svc.UpdateConfigSet(ctx, req)
	if err != nil {
		return err
	}
	rsp.ConfigSet, rsp.VersionCreated, rsp.Changes = out.ConfigSet, out.VersionCreated, out.Changes
	return nil
}

// GetConfigSet 查询配置集。
func (h *Handler) GetConfigSet(ctx context.Context, req *pb.GetConfigSetRequest, rsp *pb.GetConfigSetResponse) error {
	out, err := h.svc.GetConfigSet(ctx, req)
	if err != nil {
		return err
	}
	rsp.ConfigSet = out.ConfigSet
	return nil
}

// ListConfigSets 查询配置集列表。
func (h *Handler) ListConfigSets(
	ctx context.Context, req *pb.ListConfigSetsRequest, rsp *pb.ListConfigSetsResponse,
) error {
	out, err := h.svc.ListConfigSets(ctx, req)
	if err != nil {
		return err
	}
	rsp.ConfigSets, rsp.Total, rsp.Page, rsp.PageSize = out.ConfigSets, out.Total, out.Page, out.PageSize
	return nil
}

// DeleteConfigSet 删除配置集。
func (h *Handler) DeleteConfigSet(ctx context.Context, req *pb.DeleteConfigSetRequest, _ *emptypb.Empty) error {
	return h.svc.DeleteConfigSet(ctx, req)
}

// ListConfigSetReferences 查询配置集引用。
func (h *Handler) ListConfigSetReferences(
	ctx context.Context, req *pb.ListConfigSetReferencesRequest, rsp *pb.ListConfigSetReferencesResponse,
) error {
	out, err := h.svc.ListConfigSetReferences(ctx, req)
	if err != nil {
		return err
	}
	rsp.References = out.References
	return nil
}
