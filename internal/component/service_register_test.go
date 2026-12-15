// Package component provides package functionality.
package component

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// mockTemplateStore 是 ComponentTemplateStore 的 mock 实现。
type mockTemplateStore struct {
	mock.Mock
}

func (m *mockTemplateStore) Create(ctx context.Context, template *model.ComponentTemplate) error {
	args := m.Called(ctx, template)
	return args.Error(0)
}

func (m *mockTemplateStore) Get(ctx context.Context, id uint64) (*model.ComponentTemplate, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ComponentTemplate), args.Error(1)
}

func (m *mockTemplateStore) GetByTemplateID(ctx context.Context, templateID string) (*model.ComponentTemplate, error) {
	args := m.Called(ctx, templateID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ComponentTemplate), args.Error(1)
}

func (m *mockTemplateStore) ListByTemplateIDs(
	ctx context.Context,
	templateIDs []string,
) ([]*model.ComponentTemplate, error) {
	args := m.Called(ctx, templateIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.ComponentTemplate), args.Error(1)
}

func (m *mockTemplateStore) Update(ctx context.Context, template *model.ComponentTemplate) error {
	args := m.Called(ctx, template)
	return args.Error(0)
}

func (m *mockTemplateStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockTemplateStore) List(
	ctx context.Context,
	opts *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	args := m.Called(ctx, opts)
	return args.Get(0).([]*model.ComponentTemplate), args.Get(1).(int64), args.Error(2)
}

func (m *mockTemplateStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	return args.Get(0).([]*model.ComponentTemplate), args.Get(1).(int64), args.Error(2)
}

func (m *mockTemplateStore) ListByCategory(
	ctx context.Context,
	category string,
	opts *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	args := m.Called(ctx, category, opts)
	return args.Get(0).([]*model.ComponentTemplate), args.Get(1).(int64), args.Error(2)
}

func (m *mockTemplateStore) ListByProvider(
	ctx context.Context,
	provider string,
	opts *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	args := m.Called(ctx, provider, opts)
	return args.Get(0).([]*model.ComponentTemplate), args.Get(1).(int64), args.Error(2)
}

func (m *mockTemplateStore) ListPublished(
	ctx context.Context,
	opts *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	args := m.Called(ctx, opts)
	return args.Get(0).([]*model.ComponentTemplate), args.Get(1).(int64), args.Error(2)
}

func (m *mockTemplateStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *mockTemplateStore) Exists(ctx context.Context, templateID string) (bool, error) {
	args := m.Called(ctx, templateID)
	return args.Bool(0), args.Error(1)
}

func (m *mockTemplateStore) ListByComponentType(
	ctx context.Context,
	componentType string,
	opts *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	args := m.Called(ctx, componentType, opts)
	return args.Get(0).([]*model.ComponentTemplate), args.Get(1).(int64), args.Error(2)
}

func (m *mockTemplateStore) ListDerivable(
	ctx context.Context,
	opts *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	args := m.Called(ctx, opts)
	return args.Get(0).([]*model.ComponentTemplate), args.Get(1).(int64), args.Error(2)
}

func (m *mockTemplateStore) GetByProviderAndComponentType(
	ctx context.Context,
	provider, componentType string,
) (*model.ComponentTemplate, error) {
	args := m.Called(ctx, provider, componentType)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ComponentTemplate), args.Error(1)
}

func (m *mockTemplateStore) ListTemplateCandidates(
	ctx context.Context,
	spaceID, provider, name string,
) ([]*model.ComponentTemplate, error) {
	args := m.Called(ctx, spaceID, provider, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.ComponentTemplate), args.Error(1)
}

func (m *mockTemplateStore) RegisterTemplate(ctx context.Context, template *model.ComponentTemplate) (string, error) {
	args := m.Called(ctx, template)
	return args.String(0), args.Error(1)
}

func (m *mockTemplateStore) SetTemplateStatus(ctx context.Context, templateID, status, reason, operator string) error {
	args := m.Called(ctx, templateID, status, reason, operator)
	return args.Error(0)
}

// ==================== 幂等注册测试 ====================

func TestRegisterTemplate_PluginRegistration_NewTemplate(t *testing.T) {
	// 场景：模版不存在，创建新模版
	templateStore := new(mockTemplateStore)
	svc := NewService(WithTemplateStore(templateStore))

	templateStore.On("GetByProviderAndComponentType", mock.Anything, "custom", "mysql").Return(nil, nil)
	templateStore.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil)

	inputSchema, _ := structpb.NewStruct(map[string]any{"type": "object"})
	outputSchema, _ := structpb.NewStruct(map[string]any{"type": "object"})

	resp, err := svc.RegisterTemplate(context.Background(), &pb.RegisterTemplateRequest{
		Name:          "mysql",
		Provider:      "custom",
		ComponentType: "mysql",
		Version:       "1.0.0",
		Category:      "middleware",
		InputSchema:   inputSchema,
		OutputSchema:  outputSchema,
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Template)
	// 验证 Plugin 注册的初始状态是 published
	templateStore.AssertCalled(t, "Create", mock.Anything, mock.MatchedBy(func(tpl *model.ComponentTemplate) bool {
		return tpl.Status == model.StatusPublished &&
			tpl.Provider == "custom" &&
			tpl.ComponentType == "mysql"
	}))
}

func TestRegisterTemplate_PluginRegistration_SameVersionSkip(t *testing.T) {
	// 场景：模版已存在且版本相同，跳过
	templateStore := new(mockTemplateStore)
	svc := NewService(WithTemplateStore(templateStore))

	existing := &model.ComponentTemplate{
		TemplateID:    "tpl-existing",
		Provider:      "custom",
		ComponentType: "mysql",
		Version:       "1.0.0",
		Status:        model.StatusPublished,
	}
	templateStore.On("GetByProviderAndComponentType", mock.Anything, "custom", "mysql").Return(existing, nil)

	inputSchema, _ := structpb.NewStruct(map[string]any{"type": "object"})
	outputSchema, _ := structpb.NewStruct(map[string]any{"type": "object"})

	resp, err := svc.RegisterTemplate(context.Background(), &pb.RegisterTemplateRequest{
		Name:          "mysql",
		Provider:      "custom",
		ComponentType: "mysql",
		Version:       "1.0.0",
		InputSchema:   inputSchema,
		OutputSchema:  outputSchema,
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "tpl-existing", resp.Template.TemplateId)
	// 不应调用 Create 或 Update
	templateStore.AssertNotCalled(t, "Create")
	templateStore.AssertNotCalled(t, "Update")
}

func TestRegisterTemplate_PluginRegistration_HigherVersionUpdate(t *testing.T) {
	// 场景：模版已存在但新版本更高，更新模版
	templateStore := new(mockTemplateStore)
	svc := NewService(WithTemplateStore(templateStore))

	existing := &model.ComponentTemplate{
		BaseModel:     model.BaseModel{ID: 1},
		TemplateID:    "tpl-existing",
		Provider:      "custom",
		ComponentType: "mysql",
		Version:       "1.0.0",
		Status:        model.StatusPublished,
	}
	templateStore.On("GetByProviderAndComponentType", mock.Anything, "custom", "mysql").Return(existing, nil)
	templateStore.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil)

	inputSchema, _ := structpb.NewStruct(map[string]any{"type": "object"})
	outputSchema, _ := structpb.NewStruct(map[string]any{"type": "object"})

	resp, err := svc.RegisterTemplate(context.Background(), &pb.RegisterTemplateRequest{
		Name:                      "mysql",
		Provider:                  "custom",
		ComponentType:             "mysql",
		Version:                   "2.0.0",
		InputSchema:               inputSchema,
		OutputSchema:              outputSchema,
		ComponentTypeDependencies: []string{"cluster"},
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	// 验证模版更新后状态为 published
	templateStore.AssertCalled(t, "Update", mock.Anything, mock.MatchedBy(func(tpl *model.ComponentTemplate) bool {
		return tpl.Status == model.StatusPublished &&
			tpl.Version == "2.0.0" &&
			len(tpl.ComponentTypeDependencies) == 0
	}))
}

func TestRegisterTemplate_PluginRegistration_RejectedToNewVersion(t *testing.T) {
	// 场景：rejected 模版提交新版本，回到 pending_review
	templateStore := new(mockTemplateStore)
	svc := NewService(WithTemplateStore(templateStore))

	existing := &model.ComponentTemplate{
		BaseModel:     model.BaseModel{ID: 1},
		TemplateID:    "tpl-existing",
		Provider:      "custom",
		ComponentType: "mysql",
		Version:       "1.0.0",
		Status:        model.StatusRejected,
	}
	templateStore.On("GetByProviderAndComponentType", mock.Anything, "custom", "mysql").Return(existing, nil)
	templateStore.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil)

	inputSchema, _ := structpb.NewStruct(map[string]any{"type": "object"})
	outputSchema, _ := structpb.NewStruct(map[string]any{"type": "object"})

	resp, err := svc.RegisterTemplate(context.Background(), &pb.RegisterTemplateRequest{
		Name:          "mysql",
		Provider:      "custom",
		ComponentType: "mysql",
		Version:       "1.1.0",
		InputSchema:   inputSchema,
		OutputSchema:  outputSchema,
	})

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	templateStore.AssertCalled(t, "Update", mock.Anything, mock.MatchedBy(func(tpl *model.ComponentTemplate) bool {
		return tpl.Status == model.StatusPublished
	}))
}

func TestRegisterTemplate_InvalidVersion(t *testing.T) {
	svc := NewService()

	inputSchema, _ := structpb.NewStruct(map[string]any{"type": "object"})

	_, err := svc.RegisterTemplate(context.Background(), &pb.RegisterTemplateRequest{
		Name:          "mysql",
		Provider:      "custom",
		ComponentType: "mysql",
		Version:       "not-a-version",
		InputSchema:   inputSchema,
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "CMP-REG-005")
}

func TestRegisterTemplate_MissingName(t *testing.T) {
	svc := NewService()

	_, err := svc.RegisterTemplate(context.Background(), &pb.RegisterTemplateRequest{
		Provider:      "custom",
		ComponentType: "mysql",
		Version:       "1.0.0",
	})

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "CMP-VAL-001")
}
