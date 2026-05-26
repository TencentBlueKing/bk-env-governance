// Package component provides package functionality.
package component

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler handles component gRPC requests.
type Handler struct {
	svc *Service
}

// NewHandler creates a new component handler with required stores.
func NewHandler(
	templateStore componentStore.ComponentTemplateStore,
	instanceStore componentStore.ComponentInstanceStore,
	spaceStore space.SpaceStore,
	envStore envStore.EnvironmentStore,
) *Handler {
	return &Handler{
		svc: NewService(
			WithTemplateStore(templateStore),
			WithInstanceStore(instanceStore),
			WithSpaceStore(spaceStore),
			WithEnvStore(envStore),
		),
	}
}

// RegisterTemplate handles component template registration requests.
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

// UpdateTemplate handles component template update requests.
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

// GetTemplate handles component template lookup requests.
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

// ListTemplates handles component template listing requests.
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

// SetTemplateEnabled handles component template enablement updates.
func (h *Handler) SetTemplateEnabled(
	ctx context.Context,
	req *pb.SetTemplateEnabledRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.SetTemplateEnabled(ctx, req)
}

// SetTemplateStatus handles component template status updates.
func (h *Handler) SetTemplateStatus(
	ctx context.Context,
	req *pb.SetTemplateStatusRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.SetTemplateStatus(ctx, req)
}

// DeleteTemplate handles component template deletion requests.
func (h *Handler) DeleteTemplate(
	ctx context.Context,
	req *pb.DeleteTemplateRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeleteTemplate(ctx, req)
}

// CreateInstance handles component instance creation requests.
func (h *Handler) CreateInstance(
	ctx context.Context,
	req *pb.CreateInstanceRequest,
	rsp *pb.CreateInstanceResponse,
) error {
	result, err := h.svc.CreateInstance(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateInstance handles component instance update requests.
func (h *Handler) UpdateInstance(
	ctx context.Context,
	req *pb.UpdateInstanceRequest,
	rsp *pb.UpdateInstanceResponse,
) error {
	result, err := h.svc.UpdateInstance(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetInstance handles component instance lookup requests.
func (h *Handler) GetInstance(
	ctx context.Context,
	req *pb.GetInstanceRequest,
	rsp *pb.GetInstanceResponse,
) error {
	result, err := h.svc.GetInstance(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListInstances handles component instance listing requests.
func (h *Handler) ListInstances(
	ctx context.Context,
	req *pb.ListInstancesRequest,
	rsp *pb.ListInstancesResponse,
) error {
	result, err := h.svc.ListInstances(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeleteInstance handles component instance deletion requests.
func (h *Handler) DeleteInstance(
	ctx context.Context,
	req *pb.DeleteInstanceRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeleteInstance(ctx, req)
}

// ImportInstance handles imported component instance creation requests.
func (h *Handler) ImportInstance(
	ctx context.Context,
	req *pb.ImportInstanceRequest,
	rsp *pb.ImportInstanceResponse,
) error {
	result, err := h.svc.ImportInstance(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// SyncInstanceStatus handles component instance status synchronization requests.
func (h *Handler) SyncInstanceStatus(
	ctx context.Context,
	req *pb.SyncInstanceStatusRequest,
	rsp *pb.SyncInstanceStatusResponse,
) error {
	result, err := h.svc.SyncInstanceStatus(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// HealthCheck handles component instance health check requests.
func (h *Handler) HealthCheck(
	ctx context.Context,
	req *pb.HealthCheckRequest,
	rsp *pb.HealthCheckResponse,
) error {
	result, err := h.svc.HealthCheck(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// BatchHealthCheck handles batch component instance health check requests.
func (h *Handler) BatchHealthCheck(
	ctx context.Context,
	req *pb.BatchHealthCheckRequest,
	rsp *pb.BatchHealthCheckResponse,
) error {
	result, err := h.svc.BatchHealthCheck(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateOutputValues handles component instance output value updates.
func (h *Handler) UpdateOutputValues(
	ctx context.Context,
	req *pb.UpdateOutputValuesRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.UpdateOutputValues(ctx, req)
}

// GetOutputValues handles component instance output value lookup requests.
func (h *Handler) GetOutputValues(
	ctx context.Context,
	req *pb.GetOutputValuesRequest,
	rsp *pb.GetOutputValuesResponse,
) error {
	result, err := h.svc.GetOutputValues(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ExecuteAction handles component action execution requests.
func (h *Handler) ExecuteAction(
	ctx context.Context,
	req *pb.ExecuteActionRequest,
	rsp *pb.ExecuteActionResponse,
) error {
	result, err := h.svc.ExecuteAction(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListAvailableActions handles component action listing requests.
func (h *Handler) ListAvailableActions(
	ctx context.Context,
	req *pb.ListAvailableActionsRequest,
	rsp *pb.ListAvailableActionsResponse,
) error {
	result, err := h.svc.ListAvailableActions(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// CreateSharedInstance handles shared component instance creation requests.
func (h *Handler) CreateSharedInstance(
	ctx context.Context,
	req *pb.CreateSharedInstanceRequest,
	rsp *pb.CreateSharedInstanceResponse,
) error {
	result, err := h.svc.CreateSharedInstance(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ReferenceSharedInstance handles shared component instance reference requests.
func (h *Handler) ReferenceSharedInstance(
	ctx context.Context,
	req *pb.ReferenceSharedInstanceRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.ReferenceSharedInstance(ctx, req)
}

// UnreferenceSharedInstance handles shared component instance dereference requests.
func (h *Handler) UnreferenceSharedInstance(
	ctx context.Context,
	req *pb.UnreferenceSharedInstanceRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.UnreferenceSharedInstance(ctx, req)
}

// ListSharedInstances handles shared component instance listing requests.
func (h *Handler) ListSharedInstances(
	ctx context.Context,
	req *pb.ListSharedInstancesRequest,
	rsp *pb.ListSharedInstancesResponse,
) error {
	result, err := h.svc.ListSharedInstances(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ==================== Derived Instance Handlers ====================

// CreateDerivedInstance handles derived component instance creation requests.
func (h *Handler) CreateDerivedInstance(
	ctx context.Context,
	req *pb.CreateDerivedInstanceRequest,
	rsp *pb.CreateDerivedInstanceResponse,
) error {
	result, err := h.svc.CreateDerivedInstance(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateDerivedConfig handles derived component instance config update requests.
func (h *Handler) UpdateDerivedConfig(
	ctx context.Context,
	req *pb.UpdateDerivedConfigRequest,
	rsp *pb.UpdateDerivedConfigResponse,
) error {
	result, err := h.svc.UpdateDerivedConfig(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeleteDerivedInstance handles derived component instance deletion requests.
func (h *Handler) DeleteDerivedInstance(
	ctx context.Context,
	req *pb.DeleteDerivedInstanceRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeleteDerivedInstance(ctx, req)
}

// ListDerivedInstances handles derived component instance listing requests.
func (h *Handler) ListDerivedInstances(
	ctx context.Context,
	req *pb.ListDerivedInstancesRequest,
	rsp *pb.ListDerivedInstancesResponse,
) error {
	result, err := h.svc.ListDerivedInstances(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListDerivableComponents handles derivable component listing requests.
func (h *Handler) ListDerivableComponents(
	ctx context.Context,
	req *pb.ListDerivableComponentsRequest,
	rsp *pb.ListDerivableComponentsResponse,
) error {
	result, err := h.svc.ListDerivableComponents(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}
