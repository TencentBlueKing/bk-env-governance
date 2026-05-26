// Package dependency provides dependency management service.
package dependency

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/dependency"
)

// Service provides dependency business logic.
type Service struct{}

// NewService creates a new dependency service.
func NewService() *Service {
	return &Service{}
}

// BuildDependencyGraph builds a dependency graph.
func (s *Service) BuildDependencyGraph(
	ctx context.Context,
	req *pb.BuildDependencyGraphRequest,
) (*pb.BuildDependencyGraphResponse, error) {
	return &pb.BuildDependencyGraphResponse{}, nil
}

// ValidateDependencies validates dependency definitions.
func (s *Service) ValidateDependencies(
	ctx context.Context,
	req *pb.ValidateDependenciesRequest,
) (*pb.ValidateDependenciesResponse, error) {
	return &pb.ValidateDependenciesResponse{}, nil
}

// DetectCyclicDependencies detects cyclic dependencies.
func (s *Service) DetectCyclicDependencies(
	ctx context.Context,
	req *pb.DetectCyclicDependenciesRequest,
) (*pb.DetectCyclicDependenciesResponse, error) {
	return &pb.DetectCyclicDependenciesResponse{}, nil
}

// GetTopologyOrder returns topological order.
func (s *Service) GetTopologyOrder(
	ctx context.Context,
	req *pb.GetTopologyOrderRequest,
) (*pb.GetTopologyOrderResponse, error) {
	return &pb.GetTopologyOrderResponse{}, nil
}

// GetReverseTopologyOrder returns reverse topological order.
func (s *Service) GetReverseTopologyOrder(
	ctx context.Context,
	req *pb.GetReverseTopologyOrderRequest,
) (*pb.GetReverseTopologyOrderResponse, error) {
	return &pb.GetReverseTopologyOrderResponse{}, nil
}

// GetUpstreamDependencies gets upstream dependencies.
func (s *Service) GetUpstreamDependencies(
	ctx context.Context,
	req *pb.GetUpstreamDependenciesRequest,
) (*pb.GetUpstreamDependenciesResponse, error) {
	return &pb.GetUpstreamDependenciesResponse{}, nil
}

// GetDownstreamDependents gets downstream dependents.
func (s *Service) GetDownstreamDependents(
	ctx context.Context,
	req *pb.GetDownstreamDependentsRequest,
) (*pb.GetDownstreamDependentsResponse, error) {
	return &pb.GetDownstreamDependentsResponse{}, nil
}

// GetDependencyDetails gets dependency details.
func (s *Service) GetDependencyDetails(
	ctx context.Context,
	req *pb.GetDependencyDetailsRequest,
) (*pb.GetDependencyDetailsResponse, error) {
	return &pb.GetDependencyDetailsResponse{}, nil
}

// RenderComponentConfig renders component config.
func (s *Service) RenderComponentConfig(
	ctx context.Context,
	req *pb.RenderComponentConfigRequest,
) (*pb.RenderComponentConfigResponse, error) {
	return &pb.RenderComponentConfigResponse{}, nil
}

// BatchRenderComponentConfigs renders component configs in batch.
func (s *Service) BatchRenderComponentConfigs(
	ctx context.Context,
	req *pb.BatchRenderComponentConfigsRequest,
) (*pb.BatchRenderComponentConfigsResponse, error) {
	return &pb.BatchRenderComponentConfigsResponse{}, nil
}

// ValidateMappingExpression validates a mapping expression.
func (s *Service) ValidateMappingExpression(
	ctx context.Context,
	req *pb.ValidateMappingExpressionRequest,
) (*pb.ValidateMappingExpressionResponse, error) {
	return &pb.ValidateMappingExpressionResponse{}, nil
}

// AddDependency adds a dependency.
func (s *Service) AddDependency(ctx context.Context, req *pb.AddDependencyRequest) error {
	return nil
}

// RemoveDependency removes a dependency.
func (s *Service) RemoveDependency(ctx context.Context, req *pb.RemoveDependencyRequest) error {
	return nil
}

// UpdateDependencyMappings updates dependency mappings.
func (s *Service) UpdateDependencyMappings(ctx context.Context, req *pb.UpdateDependencyMappingsRequest) error {
	return nil
}

// NotifyOutputChange notifies downstream components of an output change.
func (s *Service) NotifyOutputChange(
	ctx context.Context,
	req *pb.NotifyOutputChangeRequest,
) (*pb.NotifyOutputChangeResponse, error) {
	return &pb.NotifyOutputChangeResponse{}, nil
}

// GetAffectedDownstreamComponents gets affected downstream components.
func (s *Service) GetAffectedDownstreamComponents(
	ctx context.Context,
	req *pb.GetAffectedDownstreamComponentsRequest,
) (*pb.GetAffectedDownstreamComponentsResponse, error) {
	return &pb.GetAffectedDownstreamComponentsResponse{}, nil
}

// RefreshDependencyGraphCache refreshes the dependency graph cache.
func (s *Service) RefreshDependencyGraphCache(
	ctx context.Context,
	req *pb.RefreshDependencyGraphCacheRequest,
) error {
	return nil
}

// ClearDependencyGraphCache clears the dependency graph cache.
func (s *Service) ClearDependencyGraphCache(
	ctx context.Context,
	req *pb.ClearDependencyGraphCacheRequest,
) error {
	return nil
}
