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

func TestCreateInstanceHooks(t *testing.T) {
	registry := hooktemplate.NewRegistry()
	require.NoError(t, registry.Register(hooktemplate.BuiltinHTTPTemplate()))

	newSvc := func() (*Service, *mockInstanceStore) {
		templateStore := new(mockTemplateStore)
		instanceStore := new(mockInstanceStore)
		spaceStore := new(mockSpaceStore)
		environmentStore := new(mockEnvStore)
		service := NewService(
			WithTemplateStore(templateStore),
			WithInstanceStore(instanceStore),
			WithSpaceStore(spaceStore),
			WithEnvStore(environmentStore),
			WithHookTemplateRegistry(registry),
		)
		spaceStore.On("GetBySpaceID", mock.Anything, "space-1").
			Return(&model.Space{SpaceID: "space-1"}, nil)
		environment := &model.Environment{BaseModel: model.BaseModel{ID: 42}, EnvironmentID: "env-1"}
		environmentStore.On("GetByEnvironmentID", mock.Anything, "env-1").Return(environment, nil)
		template := publishedTemplate("template-1")
		template.ComponentType = "mysql"
		template.InputSchema = nil
		templateStore.On("GetByTemplateID", mock.Anything, "template-1").Return(template, nil)
		instanceStore.On("ListByEnvironment", mock.Anything, uint64(42), mock.AnythingOfType("*component.ListOptions")).
			Return([]*model.ComponentInstance{}, int64(0), nil)
		spaceStore.On("IncrementComponentCountBySpaceID", mock.Anything, "space-1", 1).Return(nil).Maybe()
		environmentStore.On("UpdateComponentCount", mock.Anything, uint64(42), 1).Return(nil).Maybe()
		return service, instanceStore
	}

	t.Run("valid hooks atomic desired and create does not execute", func(t *testing.T) {
		svc, instanceStore := newSvc()
		var created *model.ComponentInstance
		instanceStore.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
			Run(func(args mock.Arguments) { created = args.Get(1).(*model.ComponentInstance) }).
			Return(nil).Once()

		input, err := structpb.NewStruct(map[string]any{"port": float64(3306)})
		require.NoError(t, err)
		hookInput, err := structpb.NewStruct(map[string]any{"url": "https://example.invalid/cb"})
		require.NoError(t, err)
		_, err = svc.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
			SpaceId: "space-1", EnvironmentId: "env-1", TemplateId: "template-1", Name: "mysql_1",
			InputConfig: input,
			Hooks: []*pb.ComponentHookSpec{{
				Name: "notify-after-create", HookEvent: model.HookEventAfterCreate,
				TemplateRef: "http-hook", InputConfig: hookInput,
			}},
		})
		require.NoError(t, err)
		require.NotNil(t, created)
		require.Empty(t, created.InputConfig)
		require.Contains(t, string(created.DesiredConfig), `"name":"notify-after-create"`)
		require.Contains(t, string(created.DesiredConfig), `"timeoutSeconds":300`)
		require.Contains(t, string(created.DesiredConfig), `"method":"POST"`)
	})

	t.Run("invalid hook rejects without create", func(t *testing.T) {
		svc, instanceStore := newSvc()
		input, err := structpb.NewStruct(map[string]any{"port": float64(3306)})
		require.NoError(t, err)
		_, err = svc.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
			SpaceId: "space-1", EnvironmentId: "env-1", TemplateId: "template-1", Name: "mysql_1",
			InputConfig: input,
			Hooks: []*pb.ComponentHookSpec{{
				Name: "BadName", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook",
			}},
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "hooks[0].name")
		instanceStore.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	})
}
