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

func TestCreateInstanceStoresHookNameInDesired(t *testing.T) {
	registry := hooktemplate.NewRegistry()
	require.NoError(t, registry.Register(hooktemplate.BuiltinHTTPTemplate()))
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
		Return(&model.Space{SpaceID: "space-1"}, nil).Once()
	environment := &model.Environment{BaseModel: model.BaseModel{ID: 42}, EnvironmentID: "env-1"}
	environmentStore.On("GetByEnvironmentID", mock.Anything, "env-1").Return(environment, nil).Once()
	template := publishedTemplate("template-1")
	template.InputSchema = nil
	templateStore.On("GetByTemplateID", mock.Anything, "template-1").
		Return(template, nil).Once()
	instanceStore.On("ListByEnvironment", mock.Anything, uint64(42), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil).Once()
	var created *model.ComponentInstance
	instanceStore.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(arguments mock.Arguments) {
			created = arguments.Get(1).(*model.ComponentInstance)
		}).
		Return(nil).Once()
	spaceStore.On("IncrementComponentCountBySpaceID", mock.Anything, "space-1", 1).Return(nil).Once()
	environmentStore.On("UpdateComponentCount", mock.Anything, uint64(42), 1).Return(nil).Once()

	inputConfig, err := structpb.NewStruct(map[string]any{"port": float64(3306)})
	require.NoError(t, err)
	hookInput, err := structpb.NewStruct(map[string]any{"url": "https://example.invalid/callback"})
	require.NoError(t, err)
	_, err = service.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
		SpaceId:       "space-1",
		EnvironmentId: "env-1",
		TemplateId:    "template-1",
		Name:          "mysql_1",
		InputConfig:   inputConfig,
		Hooks: []*pb.ComponentHookSpec{{
			Name:           "notify-after-create",
			HookEvent:      model.HookEventAfterCreate,
			TemplateRef:    "http-hook",
			InputConfig:    hookInput,
			TimeoutSeconds: 30,
		}},
	})
	require.NoError(t, err)
	require.NotNil(t, created)
	require.Contains(t, string(created.DesiredConfig), `"name":"notify-after-create"`)
	require.Contains(t, string(created.DesiredConfig), `"timeoutSeconds":30`)
	require.Contains(t, string(created.DesiredConfig), `"method":"POST"`)
	require.Empty(t, created.InputConfig)
}
