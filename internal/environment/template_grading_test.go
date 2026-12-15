// Package environment provides package functionality.
package environment

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func deprecatedCanvasFixture() (*Service, *mockComponentInstanceStore) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{SpaceID: "space-123", Name: "test-space"}

	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456", SpaceID: "space-123", Name: "test-env",
		Status: model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = 1

	instanceStore := newMockComponentInstanceStore()
	templateStore := newMockComponentTemplateStore()
	templateStore.templates["tpl-deprecated"] = &model.ComponentTemplate{
		TemplateID: "tpl-deprecated", Name: "listener", Status: model.StatusDeprecated,
		Enabled: true, ComponentType: "listener",
		Description: "请改用 CLB 的 policies.listeners[]",
	}
	return createTestService(spaceStore, envStoreInstance, instanceStore, templateStore), instanceStore
}

func deprecatedCanvasRequest(componentID string) *pb.SaveCanvasRequest {
	return &pb.SaveCanvasRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
		Components: []*pb.CanvasComponentSpec{
			{
				ComponentId: componentID, TemplateId: "tpl-deprecated",
				Name: "listener-main", ComponentRef: "listener-main",
			},
		},
	}
}

func TestSaveCanvas_deprecated模板禁止新建但保留存量(t *testing.T) {
	t.Parallel()

	t.Run("新建实例被拒绝并提示替代方案", func(t *testing.T) {
		svc, _ := deprecatedCanvasFixture()
		_, err := svc.SaveCanvas(context.Background(), deprecatedCanvasRequest(""))
		require.Error(t, err)
		require.Equal(t, codes.FailedPrecondition, status.Code(err))
		require.Contains(t, err.Error(), "已停止新建")
		require.Contains(t, err.Error(), "policies.listeners[]")
	})

	t.Run("存量实例保存成功", func(t *testing.T) {
		svc, instanceStore := deprecatedCanvasFixture()
		envID := uint64(1)
		instanceStore.instances["cmp-existing"] = &model.ComponentInstance{
			ComponentID: "cmp-existing", SpaceID: "space-123", Name: "listener-main",
			EnvironmentID: &envID, TemplateID: "tpl-deprecated", ComponentType: "listener",
		}
		_, err := svc.SaveCanvas(context.Background(), deprecatedCanvasRequest("cmp-existing"))
		require.NoError(t, err)
	})
}

func TestResolveApplyTemplates_deprecated模板只禁止新建(t *testing.T) {
	t.Parallel()

	store := newMockComponentTemplateStore()
	store.templates["tpl-deprecated"] = &model.ComponentTemplate{
		TemplateID: "tpl-deprecated", Name: "listener", Provider: "system",
		Status: model.StatusDeprecated, Enabled: true,
		Description: "请改用 CLB 的 policies.listeners[]",
	}
	svc := NewService(WithComponentTemplateStore(store))
	manifest := &ApplyManifest{
		Metadata:          ApplyManifestMetadata{Name: "demo"},
		ComponentsPresent: true,
		Components: []ApplyManifestComponent{{
			Name: "listener-main", ComponentRef: "listener", Provider: "system",
		}},
	}

	_, err := svc.resolveApplyTemplates(context.Background(), "space-1", manifest, nil)
	require.ErrorContains(t, err, "已停止新建")

	// 存量实例仍可解析，不被阻断。
	_, err = svc.resolveApplyTemplates(context.Background(), "space-1", manifest, []*model.ComponentInstance{
		{ComponentID: "cmp-existing", Name: "listener-main", TemplateID: "tpl-deprecated", Provider: "system"},
	})
	require.NoError(t, err)
}
