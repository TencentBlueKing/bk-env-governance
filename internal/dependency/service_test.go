// Package dependency provides package functionality.
package dependency

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/dependency"
)

func TestNewService(t *testing.T) {
	svc := NewService()
	require.NotNil(t, svc)
}

func TestService_BuildDependencyGraph(t *testing.T) {
	svc := NewService()
	resp, err := svc.BuildDependencyGraph(context.Background(), &pb.BuildDependencyGraphRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_ValidateDependencies(t *testing.T) {
	svc := NewService()
	resp, err := svc.ValidateDependencies(context.Background(), &pb.ValidateDependenciesRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_DetectCyclicDependencies(t *testing.T) {
	svc := NewService()
	resp, err := svc.DetectCyclicDependencies(context.Background(), &pb.DetectCyclicDependenciesRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_GetTopologyOrder(t *testing.T) {
	svc := NewService()
	resp, err := svc.GetTopologyOrder(context.Background(), &pb.GetTopologyOrderRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_GetReverseTopologyOrder(t *testing.T) {
	svc := NewService()
	resp, err := svc.GetReverseTopologyOrder(context.Background(), &pb.GetReverseTopologyOrderRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_GetUpstreamDependencies(t *testing.T) {
	svc := NewService()
	resp, err := svc.GetUpstreamDependencies(context.Background(), &pb.GetUpstreamDependenciesRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_GetDownstreamDependents(t *testing.T) {
	svc := NewService()
	resp, err := svc.GetDownstreamDependents(context.Background(), &pb.GetDownstreamDependentsRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_GetDependencyDetails(t *testing.T) {
	svc := NewService()
	resp, err := svc.GetDependencyDetails(context.Background(), &pb.GetDependencyDetailsRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_RenderComponentConfig(t *testing.T) {
	svc := NewService()
	resp, err := svc.RenderComponentConfig(context.Background(), &pb.RenderComponentConfigRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_BatchRenderComponentConfigs(t *testing.T) {
	svc := NewService()
	resp, err := svc.BatchRenderComponentConfigs(context.Background(), &pb.BatchRenderComponentConfigsRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_ValidateMappingExpression(t *testing.T) {
	svc := NewService()
	resp, err := svc.ValidateMappingExpression(context.Background(), &pb.ValidateMappingExpressionRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_AddDependency(t *testing.T) {
	svc := NewService()
	err := svc.AddDependency(context.Background(), &pb.AddDependencyRequest{})
	assert.NoError(t, err)
}

func TestService_RemoveDependency(t *testing.T) {
	svc := NewService()
	err := svc.RemoveDependency(context.Background(), &pb.RemoveDependencyRequest{})
	assert.NoError(t, err)
}

func TestService_UpdateDependencyMappings(t *testing.T) {
	svc := NewService()
	err := svc.UpdateDependencyMappings(context.Background(), &pb.UpdateDependencyMappingsRequest{})
	assert.NoError(t, err)
}

func TestService_NotifyOutputChange(t *testing.T) {
	svc := NewService()
	resp, err := svc.NotifyOutputChange(context.Background(), &pb.NotifyOutputChangeRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_GetAffectedDownstreamComponents(t *testing.T) {
	svc := NewService()
	resp, err := svc.GetAffectedDownstreamComponents(context.Background(), &pb.GetAffectedDownstreamComponentsRequest{})
	require.NoError(t, err)
	assert.NotNil(t, resp)
}

func TestService_CacheOperations(t *testing.T) {
	svc := NewService()

	t.Run("refresh cache", func(t *testing.T) {
		err := svc.RefreshDependencyGraphCache(context.Background(), &pb.RefreshDependencyGraphCacheRequest{})
		assert.NoError(t, err)
	})

	t.Run("clear cache", func(t *testing.T) {
		err := svc.ClearDependencyGraphCache(context.Background(), &pb.ClearDependencyGraphCacheRequest{})
		assert.NoError(t, err)
	})
}
