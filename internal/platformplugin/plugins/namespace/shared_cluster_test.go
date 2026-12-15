package namespace

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
)

type fakeSharedClusters struct {
	ids []string
	err error
}

func (f fakeSharedClusters) ListSharedClusters(context.Context) ([]bcs.SharedCluster, error) {
	if f.err != nil {
		return nil, f.err
	}
	clusters := make([]bcs.SharedCluster, 0, len(f.ids))
	for _, id := range f.ids {
		clusters = append(clusters, bcs.SharedCluster{ID: id})
	}
	return clusters, nil
}

func TestCreate_ManagedSharedNotInAllowlist_ShouldRejectWithoutK8s(t *testing.T) {
	tests := []struct {
		name     string
		allowIDs []string
	}{
		{name: "empty_allowlist", allowIDs: nil},
		{name: "allowlist_miss", allowIDs: []string{"BCS-K8S-99999"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			factory := newMockClientFactory()
			factoryErr := fmt.Errorf("should not call GetClientset")
			factory.SetError(factoryErr)
			p := New(factory, fakeSharedClusters{ids: []string{"BCS-K8S-00001"}}, testLogger(),
				WithAllowSharedClusterIDs(tt.allowIDs))

			result, err := p.Create(context.Background(), map[string]any{
				"cluster_id":       "BCS-K8S-00001",
				"name":             "shared-ns",
				"cluster_mode":     "shared",
				"bcs_project_code": "env-proj",
				"creator":          "alice",
			})

			assert.Nil(t, result)
			assert.NotErrorIs(t, err, factoryErr)
			requireValidationError(t, err, "cluster_id")
			pluginErr := requirePluginErrorCode(t, err, types.ErrCodeValidationError)
			assert.Contains(t, pluginErr.Message, "不支持在该共享集群上创建命名空间")
		})
	}
}

func TestCreate_ManagedIndependentOnDisallowedSharedCluster_ShouldRejectWithoutK8s(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := New(factory, fakeSharedClusters{ids: []string{"BCS-K8S-00001"}}, testLogger())

	result, err := p.Create(context.Background(), map[string]any{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "independent-on-disallowed-shared",
		"cluster_mode": "independent",
	})

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "cluster_id")
	pluginErr := requirePluginErrorCode(t, err, types.ErrCodeValidationError)
	assert.Contains(t, pluginErr.Message, "不支持在该集群上创建命名空间")
}

func TestCreate_ManagedSharedOnNonSharedCluster_ShouldRejectWithoutK8s(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	p := New(factory, fakeSharedClusters{}, testLogger(),
		WithAllowSharedClusterIDs([]string{"BCS-K8S-00001"}))

	result, err := p.Create(context.Background(), map[string]any{
		"cluster_id":       "BCS-K8S-00001",
		"name":             "shared-on-independent",
		"cluster_mode":     "shared",
		"bcs_project_code": "env-proj",
		"creator":          "alice",
	})

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	requireValidationError(t, err, "cluster_id")
	pluginErr := requirePluginErrorCode(t, err, types.ErrCodeValidationError)
	assert.Contains(t, pluginErr.Message, "该集群不是共享集群")
}

func TestCreate_ManagedListSharedClustersError_ShouldRejectWithoutK8s(t *testing.T) {
	factory := newMockClientFactory()
	factoryErr := fmt.Errorf("should not call GetClientset")
	factory.SetError(factoryErr)
	listErr := fmt.Errorf("bcs unavailable")
	p := New(factory, fakeSharedClusters{err: listErr}, testLogger(),
		WithAllowSharedClusterIDs([]string{"BCS-K8S-00001"}))

	result, err := p.Create(context.Background(), map[string]any{
		"cluster_id":   "BCS-K8S-00001",
		"name":         "ns",
		"cluster_mode": "independent",
	})

	assert.Nil(t, result)
	assert.NotErrorIs(t, err, factoryErr)
	pluginErr := requirePluginErrorCode(t, err, types.ErrCodeInternalError)
	assert.Contains(t, pluginErr.Details, "bcs unavailable")
}

// 未配置 extapi.bk_apigw 时无法判断共享集群：托管创建一律拒绝（失败关闭），不得调用 K8s。
func TestCreate_ManagedWithoutSharedClusterLister_ShouldRejectWithoutK8s(t *testing.T) {
	for _, mode := range []string{"independent", "shared"} {
		t.Run(mode, func(t *testing.T) {
			factory := newMockClientFactory()
			factoryErr := fmt.Errorf("should not call GetClientset")
			factory.SetError(factoryErr)
			p := New(factory, nil, testLogger(), WithAllowSharedClusterIDs([]string{"BCS-K8S-00001"}))

			result, err := p.Create(context.Background(), map[string]any{
				"cluster_id":       "BCS-K8S-00001",
				"name":             "ns",
				"cluster_mode":     mode,
				"bcs_project_code": "env-proj",
				"creator":          "alice",
			})

			assert.Nil(t, result)
			assert.NotErrorIs(t, err, factoryErr)
			requireValidationError(t, err, "cluster_id")
			pluginErr := requirePluginErrorCode(t, err, types.ErrCodeValidationError)
			assert.Contains(t, pluginErr.Message, "extapi.bk_apigw")
		})
	}
}
