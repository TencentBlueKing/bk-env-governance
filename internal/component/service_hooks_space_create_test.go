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

func TestCreateSpaceScopedHooks(t *testing.T) {
	registry := hooktemplate.NewRegistry()
	require.NoError(t, registry.Register(hooktemplate.BuiltinHTTPTemplate()))

	templateStore := new(mockTemplateStore)
	instanceStore := new(mockInstanceStore)
	spaceStore := new(mockSpaceStore)
	svc := NewService(
		WithTemplateStore(templateStore),
		WithInstanceStore(instanceStore),
		WithSpaceStore(spaceStore),
		WithHookTemplateRegistry(registry),
	)
	spaceStore.On("GetBySpaceID", mock.Anything, "space-1").Return(&model.Space{SpaceID: "space-1"}, nil)
	template := publishedTemplate("template-1")
	template.ComponentType = "mysql"
	template.InputSchema = nil
	templateStore.On("GetByTemplateID", mock.Anything, "template-1").Return(template, nil)
	instanceStore.On("ExistsSpaceScopedName", mock.Anything, "space-1", mock.AnythingOfType("string")).
		Return(false, nil)
	instanceStore.On("ListSpaceScoped", mock.Anything, "space-1", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil).Maybe()
	spaceStore.On("IncrementComponentCountBySpaceID", mock.Anything, "space-1", 1).Return(nil).Maybe()

	t.Run("valid space scoped hooks", func(t *testing.T) {
		var created *model.ComponentInstance
		instanceStore.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
			Run(func(args mock.Arguments) { created = args.Get(1).(*model.ComponentInstance) }).
			Return(nil).Once()
		input, err := structpb.NewStruct(map[string]any{"port": float64(3306)})
		require.NoError(t, err)
		hookInput, err := structpb.NewStruct(map[string]any{"url": "https://example.invalid/cb"})
		require.NoError(t, err)
		_, err = svc.CreateSpaceScopedComponent(context.Background(), &pb.CreateSpaceScopedComponentRequest{
			SpaceId: "space-1", TemplateId: "template-1", Name: "shared_mysql",
			InputConfig: input,
			Hooks: []*pb.ComponentHookSpec{{
				Name: "notify", HookEvent: model.HookEventAfterCreate,
				TemplateRef: "http-hook", InputConfig: hookInput,
			}},
		})
		require.NoError(t, err)
		require.NotNil(t, created)
		require.Nil(t, created.EnvironmentID)
		require.Contains(t, string(created.DesiredConfig), `"name":"notify"`)
	})

	t.Run("invalid rejected", func(t *testing.T) {
		_, err := svc.CreateSpaceScopedComponent(context.Background(), &pb.CreateSpaceScopedComponentRequest{
			SpaceId: "space-1", TemplateId: "template-1", Name: "shared_bad",
			Hooks: []*pb.ComponentHookSpec{{
				Name: "Bad", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook",
			}},
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "hooks[0].name")
	})
}
