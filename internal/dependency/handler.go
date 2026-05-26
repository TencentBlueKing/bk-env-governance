// Package dependency provides dependency management handlers.
package dependency

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/dependency"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler handles dependency gRPC requests.
type Handler struct {
	svc *Service
}

// NewHandler creates a new dependency handler.
func NewHandler() *Handler {
	return &Handler{svc: NewService()}
}

// BuildDependencyGraph builds a dependency graph.
func (h *Handler) BuildDependencyGraph(
	ctx context.Context,
	req *pb.BuildDependencyGraphRequest,
	rsp *pb.BuildDependencyGraphResponse,
) error {
	result, err := h.svc.BuildDependencyGraph(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ValidateDependencies validates dependency definitions.
func (h *Handler) ValidateDependencies(
	ctx context.Context,
	req *pb.ValidateDependenciesRequest,
	rsp *pb.ValidateDependenciesResponse,
) error {
	result, err := h.svc.ValidateDependencies(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DetectCyclicDependencies detects cyclic dependencies.
func (h *Handler) DetectCyclicDependencies(
	ctx context.Context,
	req *pb.DetectCyclicDependenciesRequest,
	rsp *pb.DetectCyclicDependenciesResponse,
) error {
	result, err := h.svc.DetectCyclicDependencies(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetTopologyOrder returns topological order.
func (h *Handler) GetTopologyOrder(
	ctx context.Context,
	req *pb.GetTopologyOrderRequest,
	rsp *pb.GetTopologyOrderResponse,
) error {
	result, err := h.svc.GetTopologyOrder(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetReverseTopologyOrder returns reverse topological order.
func (h *Handler) GetReverseTopologyOrder(
	ctx context.Context,
	req *pb.GetReverseTopologyOrderRequest,
	rsp *pb.GetReverseTopologyOrderResponse,
) error {
	result, err := h.svc.GetReverseTopologyOrder(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetUpstreamDependencies gets upstream dependencies.
func (h *Handler) GetUpstreamDependencies(
	ctx context.Context,
	req *pb.GetUpstreamDependenciesRequest,
	rsp *pb.GetUpstreamDependenciesResponse,
) error {
	result, err := h.svc.GetUpstreamDependencies(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetDownstreamDependents gets downstream dependents.
func (h *Handler) GetDownstreamDependents(
	ctx context.Context,
	req *pb.GetDownstreamDependentsRequest,
	rsp *pb.GetDownstreamDependentsResponse,
) error {
	result, err := h.svc.GetDownstreamDependents(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetDependencyDetails gets dependency details.
func (h *Handler) GetDependencyDetails(
	ctx context.Context,
	req *pb.GetDependencyDetailsRequest,
	rsp *pb.GetDependencyDetailsResponse,
) error {
	result, err := h.svc.GetDependencyDetails(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// RenderComponentConfig renders component config.
func (h *Handler) RenderComponentConfig(
	ctx context.Context,
	req *pb.RenderComponentConfigRequest,
	rsp *pb.RenderComponentConfigResponse,
) error {
	result, err := h.svc.RenderComponentConfig(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// BatchRenderComponentConfigs renders component configs in batch.
func (h *Handler) BatchRenderComponentConfigs(
	ctx context.Context,
	req *pb.BatchRenderComponentConfigsRequest,
	rsp *pb.BatchRenderComponentConfigsResponse,
) error {
	result, err := h.svc.BatchRenderComponentConfigs(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ValidateMappingExpression validates a mapping expression.
func (h *Handler) ValidateMappingExpression(
	ctx context.Context,
	req *pb.ValidateMappingExpressionRequest,
	rsp *pb.ValidateMappingExpressionResponse,
) error {
	result, err := h.svc.ValidateMappingExpression(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// AddDependency adds a dependency.
func (h *Handler) AddDependency(
	ctx context.Context,
	req *pb.AddDependencyRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.AddDependency(ctx, req)
}

// RemoveDependency removes a dependency.
func (h *Handler) RemoveDependency(
	ctx context.Context,
	req *pb.RemoveDependencyRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.RemoveDependency(ctx, req)
}

// UpdateDependencyMappings updates dependency mappings.
func (h *Handler) UpdateDependencyMappings(
	ctx context.Context,
	req *pb.UpdateDependencyMappingsRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.UpdateDependencyMappings(ctx, req)
}

// NotifyOutputChange notifies downstream components of an output change.
func (h *Handler) NotifyOutputChange(
	ctx context.Context,
	req *pb.NotifyOutputChangeRequest,
	rsp *pb.NotifyOutputChangeResponse,
) error {
	result, err := h.svc.NotifyOutputChange(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetAffectedDownstreamComponents gets affected downstream components.
func (h *Handler) GetAffectedDownstreamComponents(
	ctx context.Context,
	req *pb.GetAffectedDownstreamComponentsRequest,
	rsp *pb.GetAffectedDownstreamComponentsResponse,
) error {
	result, err := h.svc.GetAffectedDownstreamComponents(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// RefreshDependencyGraphCache refreshes the dependency graph cache.
func (h *Handler) RefreshDependencyGraphCache(
	ctx context.Context,
	req *pb.RefreshDependencyGraphCacheRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.RefreshDependencyGraphCache(ctx, req)
}

// ClearDependencyGraphCache clears the dependency graph cache.
func (h *Handler) ClearDependencyGraphCache(
	ctx context.Context,
	req *pb.ClearDependencyGraphCacheRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.ClearDependencyGraphCache(ctx, req)
}
