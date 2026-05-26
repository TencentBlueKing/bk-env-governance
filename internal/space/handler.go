// Package space provides package functionality.
package space

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler exposes the space service over RPC.
type Handler struct {
	svc *Service
}

// HandlerOption configures the Handler.
type HandlerOption func(*handlerOptions)

type handlerOptions struct {
	envStore           environmentstore.EnvironmentStore
	componentStore     componentstore.ComponentInstanceStore
	memberStore        memberstore.MemberStore
	businessClient     BusinessInfoProvider
	businessAuthBypass bool
	authorizer         auth.Authorizer
	auditHelper        *audithelper.Helper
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
	if options.authorizer != nil {
		svcOpts = append(svcOpts, WithAuthorizer(options.authorizer))
	}
	if options.componentStore != nil {
		svcOpts = append(svcOpts, WithComponentInstanceStore(options.componentStore))
	}
	if options.auditHelper != nil {
		svcOpts = append(svcOpts, WithAuditHelper(options.auditHelper))
	}
	if options.memberStore != nil {
		svcOpts = append(svcOpts, WithMemberStore(options.memberStore))
	}
	if options.businessClient != nil {
		svcOpts = append(svcOpts, WithBusinessClient(options.businessClient))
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
