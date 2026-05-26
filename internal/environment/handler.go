// Package environment provides package functionality.
package environment

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler handles environment gRPC requests.
type Handler struct {
	svc *Service
}

// HandlerOption configures the Handler.
type HandlerOption func(*handlerOptions)

type handlerOptions struct {
	componentTemplateStore componentStore.ComponentTemplateStore
	depValidator           *depgraph.Validator
	db                     *mysql.Client
	taskClient             taskpb.TaskServiceClient
	auditHelper            *audithelper.Helper
}

// WithHandlerComponentTemplateStore sets the component template store.
func WithHandlerComponentTemplateStore(store componentStore.ComponentTemplateStore) HandlerOption {
	return func(o *handlerOptions) {
		o.componentTemplateStore = store
	}
}

// WithHandlerDepValidator sets the dependency validator.
func WithHandlerDepValidator(validator *depgraph.Validator) HandlerOption {
	return func(o *handlerOptions) {
		o.depValidator = validator
	}
}

// WithHandlerDBClient sets the database client.
func WithHandlerDBClient(db *mysql.Client) HandlerOption {
	return func(o *handlerOptions) {
		o.db = db
	}
}

// WithHandlerTaskClient sets the task service client.
func WithHandlerTaskClient(client taskpb.TaskServiceClient) HandlerOption {
	return func(o *handlerOptions) {
		o.taskClient = client
	}
}

// WithHandlerAuditHelper sets the audit helper on the underlying service.
func WithHandlerAuditHelper(h *audithelper.Helper) HandlerOption {
	return func(o *handlerOptions) {
		o.auditHelper = h
	}
}

// NewHandler creates a new environment handler with required stores.
func NewHandler(
	envStore envStore.EnvironmentStore,
	spaceStore space.SpaceStore,
	componentInstanceStore componentStore.ComponentInstanceStore,
	opts ...HandlerOption,
) *Handler {
	ho := &handlerOptions{}
	for _, opt := range opts {
		opt(ho)
	}

	serviceOpts := []ServiceOption{
		WithEnvStore(envStore),
		WithSpaceStore(spaceStore),
		WithComponentInstanceStore(componentInstanceStore),
	}

	if ho.componentTemplateStore != nil {
		serviceOpts = append(serviceOpts, WithComponentTemplateStore(ho.componentTemplateStore))
	}
	if ho.depValidator != nil {
		serviceOpts = append(serviceOpts, WithDepValidator(ho.depValidator))
	}
	if ho.db != nil {
		serviceOpts = append(serviceOpts, WithDBClient(ho.db))
	}
	if ho.taskClient != nil {
		serviceOpts = append(serviceOpts, WithTaskClient(ho.taskClient))
	}
	if ho.auditHelper != nil {
		serviceOpts = append(serviceOpts, WithAuditHelper(ho.auditHelper))
	}

	return &Handler{
		svc: NewService(serviceOpts...),
	}
}

// ArchiveEnvironment handles the ArchiveEnvironment RPC request.
func (h *Handler) ArchiveEnvironment(
	ctx context.Context,
	req *pb.ArchiveEnvironmentRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.ArchiveEnvironment(ctx, req)
}

// CloneEnvironment handles the CloneEnvironment RPC request.
func (h *Handler) CloneEnvironment(
	ctx context.Context,
	req *pb.CloneEnvironmentRequest,
	rsp *pb.CreateEnvironmentResponse,
) error {
	result, err := h.svc.CloneEnvironment(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// CreateEnvironment handles the CreateEnvironment RPC request.
func (h *Handler) CreateEnvironment(
	ctx context.Context,
	req *pb.CreateEnvironmentRequest,
	rsp *pb.CreateEnvironmentResponse,
) error {
	result, err := h.svc.CreateEnvironment(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// CreateEnvironmentFromTemplate handles the CreateEnvironmentFromTemplate RPC request.
func (h *Handler) CreateEnvironmentFromTemplate(
	ctx context.Context,
	req *pb.CreateEnvironmentFromTemplateRequest,
	rsp *pb.CreateEnvironmentResponse,
) error {
	result, err := h.svc.CreateEnvironmentFromTemplate(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeleteEnvironment handles the DeleteEnvironment RPC request.
func (h *Handler) DeleteEnvironment(
	ctx context.Context,
	req *pb.DeleteEnvironmentRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeleteEnvironment(ctx, req)
}

// DeleteTemplate handles the DeleteTemplate RPC request.
func (h *Handler) DeleteTemplate(
	ctx context.Context,
	req *pb.DeleteTemplateRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeleteTemplate(ctx, req)
}

// PreviewDeploy handles the PreviewDeploy RPC request.
func (h *Handler) PreviewDeploy(
	ctx context.Context,
	req *pb.PreviewDeployRequest,
	rsp *pb.PreviewDeployResponse,
) error {
	result, err := h.svc.PreviewDeploy(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeployEnvironment handles the DeployEnvironment RPC request.
func (h *Handler) DeployEnvironment(
	ctx context.Context,
	req *pb.DeployEnvironmentRequest,
	rsp *pb.DeployEnvironmentResponse,
) error {
	result, err := h.svc.DeployEnvironment(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeprecateTemplate handles the DeprecateTemplate RPC request.
func (h *Handler) DeprecateTemplate(
	ctx context.Context,
	req *pb.DeprecateTemplateRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeprecateTemplate(ctx, req)
}

// DestroyEnvironment handles the DestroyEnvironment RPC request.
func (h *Handler) DestroyEnvironment(
	ctx context.Context,
	req *pb.DestroyEnvironmentRequest,
	rsp *pb.DestroyEnvironmentResponse,
) error {
	result, err := h.svc.DestroyEnvironment(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetEnvironment handles the GetEnvironment RPC request.
func (h *Handler) GetEnvironment(
	ctx context.Context,
	req *pb.GetEnvironmentRequest,
	rsp *pb.GetEnvironmentResponse,
) error {
	result, err := h.svc.GetEnvironment(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetEnvironmentStatistics handles the GetEnvironmentStatistics RPC request.
func (h *Handler) GetEnvironmentStatistics(
	ctx context.Context,
	req *pb.GetEnvironmentStatisticsRequest,
	rsp *pb.GetEnvironmentStatisticsResponse,
) error {
	result, err := h.svc.GetEnvironmentStatistics(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetEnvironmentTopology handles the GetEnvironmentTopology RPC request.
func (h *Handler) GetEnvironmentTopology(
	ctx context.Context,
	req *pb.GetEnvironmentTopologyRequest,
	rsp *pb.GetEnvironmentTopologyResponse,
) error {
	result, err := h.svc.GetEnvironmentTopology(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetTemplate handles the GetTemplate RPC request.
func (h *Handler) GetTemplate(
	ctx context.Context,
	req *pb.GetTemplateRequest,
	rsp *pb.GetTemplateResponse,
) error {
	result, err := h.svc.GetTemplate(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListEnvironmentComponents handles the ListEnvironmentComponents RPC request.
func (h *Handler) ListEnvironmentComponents(
	ctx context.Context,
	req *pb.ListEnvironmentComponentsRequest,
	rsp *pb.ListEnvironmentComponentsResponse,
) error {
	result, err := h.svc.ListEnvironmentComponents(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListEnvironments handles the ListEnvironments RPC request.
func (h *Handler) ListEnvironments(
	ctx context.Context,
	req *pb.ListEnvironmentsRequest,
	rsp *pb.ListEnvironmentsResponse,
) error {
	result, err := h.svc.ListEnvironments(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListTemplates handles the ListTemplates RPC request.
func (h *Handler) ListTemplates(
	ctx context.Context,
	req *pb.ListTemplatesRequest,
	rsp *pb.ListTemplatesResponse,
) error {
	result, err := h.svc.ListTemplates(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// PublishTemplate handles the PublishTemplate RPC request.
func (h *Handler) PublishTemplate(
	ctx context.Context,
	req *pb.PublishTemplateRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.PublishTemplate(ctx, req)
}

// RegisterTemplate handles the RegisterTemplate RPC request.
func (h *Handler) RegisterTemplate(
	ctx context.Context,
	req *pb.RegisterTemplateRequest,
	rsp *pb.RegisterTemplateResponse,
) error {
	result, err := h.svc.RegisterTemplate(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// RestartEnvironment handles the RestartEnvironment RPC request.
func (h *Handler) RestartEnvironment(
	ctx context.Context,
	req *pb.RestartEnvironmentRequest,
	rsp *pb.RestartEnvironmentResponse,
) error {
	result, err := h.svc.RestartEnvironment(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// SaveEnvironmentAsTemplate handles the SaveEnvironmentAsTemplate RPC request.
func (h *Handler) SaveEnvironmentAsTemplate(
	ctx context.Context,
	req *pb.SaveEnvironmentAsTemplateRequest,
	rsp *pb.SaveEnvironmentAsTemplateResponse,
) error {
	result, err := h.svc.SaveEnvironmentAsTemplate(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// SetTemplateEnabled handles the SetTemplateEnabled RPC request.
func (h *Handler) SetTemplateEnabled(
	ctx context.Context,
	req *pb.SetTemplateEnabledRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.SetTemplateEnabled(ctx, req)
}

// StopEnvironment handles the StopEnvironment RPC request.
func (h *Handler) StopEnvironment(
	ctx context.Context,
	req *pb.StopEnvironmentRequest,
	rsp *pb.StopEnvironmentResponse,
) error {
	result, err := h.svc.StopEnvironment(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// SyncEnvironmentStatus handles the SyncEnvironmentStatus RPC request.
func (h *Handler) SyncEnvironmentStatus(
	ctx context.Context,
	req *pb.SyncEnvironmentStatusRequest,
	rsp *pb.SyncEnvironmentStatusResponse,
) error {
	result, err := h.svc.SyncEnvironmentStatus(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UnarchiveEnvironment handles the UnarchiveEnvironment RPC request.
func (h *Handler) UnarchiveEnvironment(
	ctx context.Context,
	req *pb.UnarchiveEnvironmentRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.UnarchiveEnvironment(ctx, req)
}

// UpdateEnvironment handles the UpdateEnvironment RPC request.
func (h *Handler) UpdateEnvironment(
	ctx context.Context,
	req *pb.UpdateEnvironmentRequest,
	rsp *pb.UpdateEnvironmentResponse,
) error {
	result, err := h.svc.UpdateEnvironment(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateTemplate handles the UpdateTemplate RPC request.
func (h *Handler) UpdateTemplate(
	ctx context.Context,
	req *pb.UpdateTemplateRequest,
	rsp *pb.UpdateTemplateResponse,
) error {
	result, err := h.svc.UpdateTemplate(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// SaveCanvas handles the SaveCanvas RPC request.
func (h *Handler) SaveCanvas(ctx context.Context, req *pb.SaveCanvasRequest, rsp *pb.SaveCanvasResponse) error {
	result, err := h.svc.SaveCanvas(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetPendingChanges handles the GetPendingChanges RPC request.
func (h *Handler) GetPendingChanges(
	ctx context.Context,
	req *pb.GetPendingChangesRequest,
	rsp *pb.GetPendingChangesResponse,
) error {
	result, err := h.svc.GetPendingChanges(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DiscardConfigDraft handles the DiscardConfigDraft RPC request.
func (h *Handler) DiscardConfigDraft(
	ctx context.Context,
	req *pb.DiscardConfigDraftRequest,
	rsp *pb.DiscardConfigDraftResponse,
) error {
	result, err := h.svc.DiscardConfigDraft(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ExportEnvironment handles the ExportEnvironment RPC request.
func (h *Handler) ExportEnvironment(
	ctx context.Context,
	req *pb.ExportEnvironmentRequest,
	rsp *pb.ExportEnvironmentResponse,
) error {
	result, err := h.svc.ExportEnvironment(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ImportEnvironment handles the ImportEnvironment RPC request.
func (h *Handler) ImportEnvironment(
	ctx context.Context,
	req *pb.ImportEnvironmentRequest,
	rsp *pb.ImportEnvironmentResponse,
) error {
	result, err := h.svc.ImportEnvironment(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}
