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

func TestUpdateInstanceHooks(t *testing.T) {
	registry := hooktemplate.NewRegistry()
	require.NoError(t, registry.Register(hooktemplate.BuiltinHTTPTemplate()))

	base := func() *model.ComponentInstance {
		return &model.ComponentInstance{
			BaseModel:         model.BaseModel{ID: 21},
			ComponentID:       "cid-upd",
			SpaceID:           "space-1",
			ComponentType:     "mysql",
			HasPendingChanges: true,
			DesiredConfig: model.JSON(
				`{"port":3306,"hooks":[{"name":"a","hookEvent":"afterCreate","orderIndex":0,"templateRef":"http-hook",` +
					`"inputConfig":{"url":"https://example.invalid/a","method":"POST","headers":[]},"timeoutSeconds":300},` +
					`{"name":"b","hookEvent":"afterCreate","orderIndex":1,"templateRef":"http-hook",` +
					`"inputConfig":{"url":"https://example.invalid/b","method":"POST","headers":[]},"timeoutSeconds":300}]}`,
			),
		}
	}

	hookURL := func(url string) *structpb.Struct {
		s, err := structpb.NewStruct(map[string]any{"url": url})
		require.NoError(t, err)
		return s
	}

	t.Run("omitted hooks clears", func(t *testing.T) {
		inst := new(mockInstanceStore)
		existing := base()
		inst.On("GetByComponentID", mock.Anything, "cid-upd").Return(existing, nil)
		var saved *model.ComponentInstance
		inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
			Run(func(a mock.Arguments) { saved = a.Get(1).(*model.ComponentInstance) }).Return(nil)
		svc := NewService(WithInstanceStore(inst), WithHookTemplateRegistry(registry))
		rsp, err := svc.UpdateInstance(context.Background(), &pb.UpdateInstanceRequest{ComponentId: "cid-upd"})
		require.NoError(t, err)
		require.Empty(t, rsp.Instance.GetHooks())
		require.Zero(t, rsp.Instance.GetHookCount())
		require.NotContains(t, string(saved.DesiredConfig), `"name":"a"`)
	})

	t.Run("empty array clears", func(t *testing.T) {
		inst := new(mockInstanceStore)
		existing := base()
		inst.On("GetByComponentID", mock.Anything, "cid-upd").Return(existing, nil)
		inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
		svc := NewService(WithInstanceStore(inst), WithHookTemplateRegistry(registry))
		rsp, err := svc.UpdateInstance(context.Background(), &pb.UpdateInstanceRequest{
			ComponentId: "cid-upd", Hooks: []*pb.ComponentHookSpec{},
		})
		require.NoError(t, err)
		require.Empty(t, rsp.Instance.GetHooks())
		require.Zero(t, rsp.Instance.GetHookCount())
	})

	t.Run("a/b to a/c replaces final set", func(t *testing.T) {
		inst := new(mockInstanceStore)
		existing := base()
		inst.On("GetByComponentID", mock.Anything, "cid-upd").Return(existing, nil)
		inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
		svc := NewService(WithInstanceStore(inst), WithHookTemplateRegistry(registry))
		rsp, err := svc.UpdateInstance(context.Background(), &pb.UpdateInstanceRequest{
			ComponentId: "cid-upd",
			Hooks: []*pb.ComponentHookSpec{
				{Name: "a", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", InputConfig: hookURL("https://example.invalid/a2")},
				{Name: "c", HookEvent: model.HookEventAfterCreate, OrderIndex: 1, TemplateRef: "http-hook", InputConfig: hookURL("https://example.invalid/c")},
			},
		})
		require.NoError(t, err)
		require.Equal(t, int32(2), rsp.Instance.GetHookCount())
		names := []string{rsp.Instance.GetHooks()[0].GetName(), rsp.Instance.GetHooks()[1].GetName()}
		require.ElementsMatch(t, []string{"a", "c"}, names)
	})

	t.Run("invalid fails atomically", func(t *testing.T) {
		inst := new(mockInstanceStore)
		existing := base()
		inst.On("GetByComponentID", mock.Anything, "cid-upd").Return(existing, nil)
		svc := NewService(WithInstanceStore(inst), WithHookTemplateRegistry(registry))
		_, err := svc.UpdateInstance(context.Background(), &pb.UpdateInstanceRequest{
			ComponentId: "cid-upd",
			Hooks:       []*pb.ComponentHookSpec{{Name: "Bad", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook"}},
		})
		require.Error(t, err)
		inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
		require.Contains(t, string(existing.DesiredConfig), `"name":"a"`)
	})
}
