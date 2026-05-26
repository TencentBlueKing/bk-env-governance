// Package dependency provides package functionality.
package dependency

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "github.com/Tencent/bk-env-governance/api/proto/dependency"
)

func TestNewHandler(t *testing.T) {
	h := NewHandler()
	require.NotNil(t, h)
	require.NotNil(t, h.svc)
}

func TestHandler_BuildDependencyGraph(t *testing.T) {
	h := NewHandler()
	rsp := &pb.BuildDependencyGraphResponse{}
	err := h.BuildDependencyGraph(context.Background(), &pb.BuildDependencyGraphRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_ValidateDependencies(t *testing.T) {
	h := NewHandler()
	rsp := &pb.ValidateDependenciesResponse{}
	err := h.ValidateDependencies(context.Background(), &pb.ValidateDependenciesRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_DetectCyclicDependencies(t *testing.T) {
	h := NewHandler()
	rsp := &pb.DetectCyclicDependenciesResponse{}
	err := h.DetectCyclicDependencies(context.Background(), &pb.DetectCyclicDependenciesRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_GetTopologyOrder(t *testing.T) {
	h := NewHandler()
	rsp := &pb.GetTopologyOrderResponse{}
	err := h.GetTopologyOrder(context.Background(), &pb.GetTopologyOrderRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_GetReverseTopologyOrder(t *testing.T) {
	h := NewHandler()
	rsp := &pb.GetReverseTopologyOrderResponse{}
	err := h.GetReverseTopologyOrder(context.Background(), &pb.GetReverseTopologyOrderRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_GetUpstreamDependencies(t *testing.T) {
	h := NewHandler()
	rsp := &pb.GetUpstreamDependenciesResponse{}
	err := h.GetUpstreamDependencies(context.Background(), &pb.GetUpstreamDependenciesRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_GetDownstreamDependents(t *testing.T) {
	h := NewHandler()
	rsp := &pb.GetDownstreamDependentsResponse{}
	err := h.GetDownstreamDependents(context.Background(), &pb.GetDownstreamDependentsRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_GetDependencyDetails(t *testing.T) {
	h := NewHandler()
	rsp := &pb.GetDependencyDetailsResponse{}
	err := h.GetDependencyDetails(context.Background(), &pb.GetDependencyDetailsRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_RenderComponentConfig(t *testing.T) {
	h := NewHandler()
	rsp := &pb.RenderComponentConfigResponse{}
	err := h.RenderComponentConfig(context.Background(), &pb.RenderComponentConfigRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_BatchRenderComponentConfigs(t *testing.T) {
	h := NewHandler()
	rsp := &pb.BatchRenderComponentConfigsResponse{}
	err := h.BatchRenderComponentConfigs(context.Background(), &pb.BatchRenderComponentConfigsRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_ValidateMappingExpression(t *testing.T) {
	h := NewHandler()
	rsp := &pb.ValidateMappingExpressionResponse{}
	err := h.ValidateMappingExpression(context.Background(), &pb.ValidateMappingExpressionRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_AddDependency(t *testing.T) {
	h := NewHandler()
	rsp := &emptypb.Empty{}
	err := h.AddDependency(context.Background(), &pb.AddDependencyRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_RemoveDependency(t *testing.T) {
	h := NewHandler()
	rsp := &emptypb.Empty{}
	err := h.RemoveDependency(context.Background(), &pb.RemoveDependencyRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_UpdateDependencyMappings(t *testing.T) {
	h := NewHandler()
	rsp := &emptypb.Empty{}
	err := h.UpdateDependencyMappings(context.Background(), &pb.UpdateDependencyMappingsRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_NotifyOutputChange(t *testing.T) {
	h := NewHandler()
	rsp := &pb.NotifyOutputChangeResponse{}
	err := h.NotifyOutputChange(context.Background(), &pb.NotifyOutputChangeRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_GetAffectedDownstreamComponents(t *testing.T) {
	h := NewHandler()
	rsp := &pb.GetAffectedDownstreamComponentsResponse{}
	err := h.GetAffectedDownstreamComponents(context.Background(), &pb.GetAffectedDownstreamComponentsRequest{}, rsp)
	assert.NoError(t, err)
}

func TestHandler_CacheOperations(t *testing.T) {
	h := NewHandler()

	t.Run("refresh", func(t *testing.T) {
		rsp := &emptypb.Empty{}
		err := h.RefreshDependencyGraphCache(context.Background(), &pb.RefreshDependencyGraphCacheRequest{}, rsp)
		assert.NoError(t, err)
	})

	t.Run("clear", func(t *testing.T) {
		rsp := &emptypb.Empty{}
		err := h.ClearDependencyGraphCache(context.Background(), &pb.ClearDependencyGraphCacheRequest{}, rsp)
		assert.NoError(t, err)
	})
}
