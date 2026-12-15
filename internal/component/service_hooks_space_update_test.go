package component

import (
	"context"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestUpdateSpaceScopedHooks(t *testing.T) {
	registry := hooktemplate.NewRegistry()
	require.NoError(t, registry.Register(hooktemplate.BuiltinHTTPTemplate()))
	az := &recordingAuthorizer{allowed: map[string]bool{
		"admin|space-1|space:update": true,
	}}

	base := func() *model.ComponentInstance {
		return &model.ComponentInstance{
			BaseModel:         model.BaseModel{ID: 31},
			ComponentID:       "cid-ss",
			SpaceID:           "space-1",
			ComponentType:     "mysql",
			HasPendingChanges: true,
			DesiredConfig: model.JSON(
				`{"port":3306,"hooks":[{"name":"old","hookEvent":"afterCreate","orderIndex":0,"templateRef":"http-hook",` +
					`"inputConfig":{"url":"https://example.invalid/old","method":"POST","headers":[]},"timeoutSeconds":300}]}`,
			),
		}
	}

	t.Run("omitted clears final set", func(t *testing.T) {
		inst := new(mockInstanceStore)
		inst.On("GetByComponentID", mock.Anything, "cid-ss").Return(base(), nil)
		inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
		svc := NewService(WithInstanceStore(inst), WithHookTemplateRegistry(registry), WithAuthorizer(az))
		rsp, err := svc.UpdateSpaceScopedComponent(withUser(context.Background(), "admin"), &pb.UpdateSpaceScopedComponentRequest{
			SpaceId: "space-1", ComponentId: "cid-ss",
		})
		require.NoError(t, err)
		require.Empty(t, rsp.Instance.GetHooks())
		require.Zero(t, rsp.Instance.GetHookCount())
	})

	t.Run("replace hooks", func(t *testing.T) {
		inst := new(mockInstanceStore)
		inst.On("GetByComponentID", mock.Anything, "cid-ss").Return(base(), nil)
		inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
		svc := NewService(WithInstanceStore(inst), WithHookTemplateRegistry(registry), WithAuthorizer(az))
		input, err := structpb.NewStruct(map[string]any{"url": "https://example.invalid/new"})
		require.NoError(t, err)
		rsp, err := svc.UpdateSpaceScopedComponent(withUser(context.Background(), "admin"), &pb.UpdateSpaceScopedComponentRequest{
			SpaceId: "space-1", ComponentId: "cid-ss",
			Hooks: []*pb.ComponentHookSpec{{
				Name: "new", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", InputConfig: input,
			}},
		})
		require.NoError(t, err)
		require.Equal(t, int32(1), rsp.Instance.GetHookCount())
		require.Equal(t, "new", rsp.Instance.GetHooks()[0].GetName())
	})
}
