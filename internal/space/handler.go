// Package space provides package functionality.
package space

import (
	"context"

	"google.golang.org/protobuf/types/known/emptypb"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
	"github.com/Tencent/bk-env-governance/pkg/iamsync"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/store/spacebcsproject"
)

// Handler exposes the space service over RPC.
type Handler struct {
	svc *Service
}

// HandlerOption configures the Handler.
type HandlerOption func(*handlerOptions)

type handlerOptions struct {
	envStore             environmentstore.EnvironmentStore
	numberingStore       environmentstore.EnvironmentNumberingStore
	componentStore       componentstore.ComponentInstanceStore
	memberStore          memberstore.MemberStore
	businessClient       BusinessInfoProvider
	businessAuthBypass   bool
	authorizer           auth.Authorizer
	auditHelper          *audithelper.Helper
	iamSyncer            *iamsync.Syncer
	bcsClient            bcs.Client
	bkccClient           bkcc.Client
	spaceBcsProjectStore spacebcsproject.Store
}

// WithHandlerEnvironmentStore sets the environment store for cascade operations.
func WithHandlerEnvironmentStore(store environmentstore.EnvironmentStore) HandlerOption {
	return func(o *handlerOptions) {
		o.envStore = store
	}
}

// WithHandlerAuthorizer sets the authorizer for permission checks.
func WithHandlerAuthorizer(a auth.Authorizer) HandlerOption {
	return func(o *handlerOptions) {
		o.authorizer = a
	}
}

// WithHandlerComponentInstanceStore sets the component instance store for live count checks.
func WithHandlerComponentInstanceStore(store componentstore.ComponentInstanceStore) HandlerOption {
	return func(o *handlerOptions) {
		o.componentStore = store
	}
}

// WithHandlerAuditHelper sets the audit helper on the underlying service.
func WithHandlerAuditHelper(h *audithelper.Helper) HandlerOption {
	return func(o *handlerOptions) {
		o.auditHelper = h
	}
}

// WithHandlerIAMSyncer 注入空间 IAM 同步。
func WithHandlerIAMSyncer(syncer *iamsync.Syncer) HandlerOption {
	return func(o *handlerOptions) {
		o.iamSyncer = syncer
	}
}

// WithHandlerMemberStore sets the member store for member management.
func WithHandlerMemberStore(store memberstore.MemberStore) HandlerOption {
	return func(o *handlerOptions) {
		o.memberStore = store
	}
}

// WithHandlerBusinessClient sets the business client for biz-role checks.
func WithHandlerBusinessClient(client BusinessInfoProvider) HandlerOption {
	return func(o *handlerOptions) {
		o.businessClient = client
	}
}

// WithHandlerBusinessAuthBypass sets whether business auth is bypassed.
func WithHandlerBusinessAuthBypass(enabled bool) HandlerOption {
	return func(o *handlerOptions) {
		o.businessAuthBypass = enabled
	}
}

// WithHandlerBCSClient sets the BCS 容器项目客户端.
func WithHandlerBCSClient(client bcs.Client) HandlerOption {
	return func(o *handlerOptions) {
		o.bcsClient = client
	}
}

// WithHandlerBkccClient sets the 蓝鲸 CC 业务搜索客户端.
func WithHandlerBkccClient(client bkcc.Client) HandlerOption {
	return func(o *handlerOptions) {
		o.bkccClient = client
	}
}

// WithHandlerSpaceBcsProjectStore sets the 空间 BCS 项目关联存储.
func WithHandlerSpaceBcsProjectStore(store spacebcsproject.Store) HandlerOption {
	return func(o *handlerOptions) {
		o.spaceBcsProjectStore = store
	}
}

// WithHandlerEnvironmentNumberingStore 设置空间环境编号分配与号段存储。
func WithHandlerEnvironmentNumberingStore(store environmentstore.EnvironmentNumberingStore) HandlerOption {
	return func(o *handlerOptions) {
		o.numberingStore = store
	}
}

// NewHandler creates a new space handler with the given store.
// If store is nil, a panic will occur when calling service methods.
func NewHandler(store space.SpaceStore, opts ...HandlerOption) *Handler {
	options := &handlerOptions{}
	for _, opt := range opts {
		opt(options)
	}

	svcOpts := []ServiceOption{WithStore(store)}
	if options.envStore != nil {
		svcOpts = append(svcOpts, WithEnvironmentStore(options.envStore))
	}
	if options.numberingStore != nil {
		svcOpts = append(svcOpts, WithEnvironmentNumberingStore(options.numberingStore))
	}
	if options.authorizer != nil {
		svcOpts = append(svcOpts, WithAuthorizer(options.authorizer))
	}
	if options.componentStore != nil {
		svcOpts = append(svcOpts, WithComponentInstanceStore(options.componentStore))
	}
	if options.auditHelper != nil {
		svcOpts = append(svcOpts, WithAuditHelper(options.auditHelper))
	}
	if options.iamSyncer != nil {
		svcOpts = append(svcOpts, WithIAMSyncer(options.iamSyncer))
	}
	if options.memberStore != nil {
		svcOpts = append(svcOpts, WithMemberStore(options.memberStore))
	}
	if options.businessClient != nil {
		svcOpts = append(svcOpts, WithBusinessClient(options.businessClient))
	}
	if options.bcsClient != nil {
		svcOpts = append(svcOpts, WithBCSClient(options.bcsClient))
	}
	if options.bkccClient != nil {
		svcOpts = append(svcOpts, WithBkccClient(options.bkccClient))
	}
	if options.spaceBcsProjectStore != nil {
		svcOpts = append(svcOpts, WithSpaceBcsProjectStore(options.spaceBcsProjectStore))
	}
	svcOpts = append(svcOpts, WithBusinessAuthBypass(options.businessAuthBypass))

	return &Handler{
		svc: NewService(svcOpts...),
	}
}

// CreateSpace creates a space through the underlying service.
func (h *Handler) CreateSpace(
	ctx context.Context,
	req *pb.CreateSpaceRequest,
	rsp *pb.CreateSpaceResponse,
) error {
	result, err := h.svc.CreateSpace(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetSpace gets a space through the underlying service.
func (h *Handler) GetSpace(
	ctx context.Context,
	req *pb.GetSpaceRequest,
	rsp *pb.GetSpaceResponse,
) error {
	result, err := h.svc.GetSpace(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateSpace updates a space through the underlying service.
func (h *Handler) UpdateSpace(
	ctx context.Context,
	req *pb.UpdateSpaceRequest,
	rsp *pb.UpdateSpaceResponse,
) error {
	result, err := h.svc.UpdateSpace(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeleteSpace deletes a space through the underlying service.
func (h *Handler) DeleteSpace(
	ctx context.Context,
	req *pb.DeleteSpaceRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeleteSpace(ctx, req)
}

// ListSpaces lists spaces through the underlying service.
func (h *Handler) ListSpaces(
	ctx context.Context,
	req *pb.ListSpacesRequest,
	rsp *pb.ListSpacesResponse,
) error {
	result, err := h.svc.ListSpaces(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// EnableSpace enables a space through the underlying service.
func (h *Handler) EnableSpace(
	ctx context.Context,
	req *pb.EnableSpaceRequest,
	rsp *pb.EnableSpaceResponse,
) error {
	result, err := h.svc.EnableSpace(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DisableSpace disables a space through the underlying service.
func (h *Handler) DisableSpace(
	ctx context.Context,
	req *pb.DisableSpaceRequest,
	rsp *pb.DisableSpaceResponse,
) error {
	result, err := h.svc.DisableSpace(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateSpaceQuota updates a space quota through the underlying service.
func (h *Handler) UpdateSpaceQuota(
	ctx context.Context,
	req *pb.UpdateSpaceQuotaRequest,
	rsp *pb.UpdateSpaceQuotaResponse,
) error {
	result, err := h.svc.UpdateSpaceQuota(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetSpaceStatistics gets space statistics through the underlying service.
func (h *Handler) GetSpaceStatistics(
	ctx context.Context,
	req *pb.GetSpaceStatisticsRequest,
	rsp *pb.GetSpaceStatisticsResponse,
) error {
	result, err := h.svc.GetSpaceStatistics(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// CheckSpaceQuota checks a space quota through the underlying service.
func (h *Handler) CheckSpaceQuota(
	ctx context.Context,
	req *pb.CheckSpaceQuotaRequest,
	rsp *pb.CheckSpaceQuotaResponse,
) error {
	result, err := h.svc.CheckSpaceQuota(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListAuthorizedBcsProjects 列出当前用户在指定 CC 业务下有权限的 BCS 容器项目。
func (h *Handler) ListAuthorizedBcsProjects(
	ctx context.Context,
	req *pb.ListAuthorizedBcsProjectsRequest,
	rsp *pb.ListAuthorizedBcsProjectsResponse,
) error {
	result, err := h.svc.ListAuthorizedBcsProjects(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// SearchBkccBusinesses 搜索当前用户有权限的蓝鲸 CC 业务。
func (h *Handler) SearchBkccBusinesses(
	ctx context.Context,
	req *pb.SearchBkccBusinessesRequest,
	rsp *pb.SearchBkccBusinessesResponse,
) error {
	result, err := h.svc.SearchBkccBusinesses(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetSpaceNumbering 查询空间环境编号配置、号段列表及容量汇总。
func (h *Handler) GetSpaceNumbering(
	ctx context.Context,
	req *pb.GetSpaceNumberingRequest,
	rsp *pb.GetSpaceNumberingResponse,
) error {
	result, err := h.svc.GetSpaceNumbering(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateSpaceNumbering 更新空间环境编号配置（仅平台管理员）。
func (h *Handler) UpdateSpaceNumbering(
	ctx context.Context,
	req *pb.UpdateSpaceNumberingRequest,
	rsp *pb.UpdateSpaceNumberingResponse,
) error {
	result, err := h.svc.UpdateSpaceNumbering(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// CreateSpaceNumberRange 在空间下追加专用环境号段（仅平台管理员）。
func (h *Handler) CreateSpaceNumberRange(
	ctx context.Context,
	req *pb.CreateSpaceNumberRangeRequest,
	rsp *pb.CreateSpaceNumberRangeResponse,
) error {
	result, err := h.svc.CreateSpaceNumberRange(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateSpaceNumberRange 暂停或恢复空间下的指定号段（仅平台管理员）。
func (h *Handler) UpdateSpaceNumberRange(
	ctx context.Context,
	req *pb.UpdateSpaceNumberRangeRequest,
	rsp *pb.UpdateSpaceNumberRangeResponse,
) error {
	result, err := h.svc.UpdateSpaceNumberRange(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}
