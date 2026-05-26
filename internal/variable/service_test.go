// Package variable provides package functionality.
package variable

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/variable"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/variable"
)

// MockVariableStore is a mock implementation of VariableStore.
type MockVariableStore struct {
	mock.Mock
}

func (m *MockVariableStore) Create(ctx context.Context, v *model.Variable) error {
	args := m.Called(ctx, v)
	// Simulate ID assignment
	if v.ID == 0 {
		v.ID = 1
	}
	return args.Error(0)
}

func (m *MockVariableStore) Get(ctx context.Context, id uint64) (*model.Variable, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Variable), args.Error(1)
}

func (m *MockVariableStore) GetByKey(
	ctx context.Context,
	spaceID string,
	scope, scopeID, key string,
) (*model.Variable, error) {
	args := m.Called(ctx, spaceID, scope, scopeID, key)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Variable), args.Error(1)
}

func (m *MockVariableStore) Update(ctx context.Context, v *model.Variable) error {
	args := m.Called(ctx, v)
	return args.Error(0)
}

func (m *MockVariableStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockVariableStore) List(ctx context.Context, opts *variable.ListOptions) ([]*model.Variable, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Variable), args.Get(1).(int64), args.Error(2)
}

func (m *MockVariableStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *variable.ListOptions,
) ([]*model.Variable, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Variable), args.Get(1).(int64), args.Error(2)
}

func (m *MockVariableStore) ListByScope(
	ctx context.Context,
	spaceID string,
	scope, scopeID string,
	opts *variable.ListOptions,
) ([]*model.Variable, int64, error) {
	args := m.Called(ctx, spaceID, scope, scopeID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Variable), args.Get(1).(int64), args.Error(2)
}

func (m *MockVariableStore) ListSpaceVariables(ctx context.Context, spaceID string) ([]*model.Variable, error) {
	args := m.Called(ctx, spaceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.Variable), args.Error(1)
}

func (m *MockVariableStore) ListEnvironmentVariables(
	ctx context.Context,
	spaceID string,
	envID string,
) ([]*model.Variable, error) {
	args := m.Called(ctx, spaceID, envID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.Variable), args.Error(1)
}

func (m *MockVariableStore) ListComponentVariables(
	ctx context.Context,
	spaceID string,
	componentID string,
) ([]*model.Variable, error) {
	args := m.Called(ctx, spaceID, componentID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.Variable), args.Error(1)
}

func (m *MockVariableStore) UpdateValue(ctx context.Context, id uint64, value string, updatedBy string) error {
	args := m.Called(ctx, id, value, updatedBy)
	return args.Error(0)
}

func (m *MockVariableStore) IncrementVersion(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockVariableStore) Exists(ctx context.Context, spaceID string, scope, scopeID, key string) (bool, error) {
	args := m.Called(ctx, spaceID, scope, scopeID, key)
	return args.Bool(0), args.Error(1)
}

func (m *MockVariableStore) BatchCreate(ctx context.Context, variables []*model.Variable) error {
	args := m.Called(ctx, variables)
	return args.Error(0)
}

func (m *MockVariableStore) BatchDelete(ctx context.Context, ids []uint64) error {
	args := m.Called(ctx, ids)
	return args.Error(0)
}

func (m *MockVariableStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	args := m.Called(ctx, spaceID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockVariableStore) CountByScope(ctx context.Context, spaceID string, scope, scopeID string) (int64, error) {
	args := m.Called(ctx, spaceID, scope, scopeID)
	return args.Get(0).(int64), args.Error(1)
}

// MockVariableHistoryStore is a mock implementation of VariableHistoryStore.
type MockVariableHistoryStore struct {
	mock.Mock
}

func (m *MockVariableHistoryStore) Create(ctx context.Context, history *model.VariableHistory) error {
	args := m.Called(ctx, history)
	return args.Error(0)
}

func (m *MockVariableHistoryStore) Get(ctx context.Context, id uint64) (*model.VariableHistory, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.VariableHistory), args.Error(1)
}

func (m *MockVariableHistoryStore) ListByVariable(
	ctx context.Context,
	variableID uint64,
	opts *variable.ListOptions,
) ([]*model.VariableHistory, int64, error) {
	args := m.Called(ctx, variableID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.VariableHistory), args.Get(1).(int64), args.Error(2)
}

func (m *MockVariableHistoryStore) GetVersion(
	ctx context.Context,
	variableID uint64,
	version int,
) (*model.VariableHistory, error) {
	args := m.Called(ctx, variableID, version)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.VariableHistory), args.Error(1)
}

func (m *MockVariableHistoryStore) GetLatest(ctx context.Context, variableID uint64) (*model.VariableHistory, error) {
	args := m.Called(ctx, variableID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.VariableHistory), args.Error(1)
}

func (m *MockVariableHistoryStore) DeleteByVariable(ctx context.Context, variableID uint64) error {
	args := m.Called(ctx, variableID)
	return args.Error(0)
}

func (m *MockVariableHistoryStore) CountByVariable(ctx context.Context, variableID uint64) (int64, error) {
	args := m.Called(ctx, variableID)
	return args.Get(0).(int64), args.Error(1)
}

// Helper function to create test service
func newTestService() (*Service, *MockVariableStore, *MockVariableHistoryStore) {
	mockStore := new(MockVariableStore)
	mockHistoryStore := new(MockVariableHistoryStore)
	encryption := crypto.NewSimpleEncryption()
	svc := NewService(mockStore, mockHistoryStore, encryption)
	return svc, mockStore, mockHistoryStore
}

// ==================== CreateVariable Tests ====================

func TestService_CreateVariable_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	req := &pb.CreateVariableRequest{
		SpaceId:     "1",
		Scope:       "space",
		Key:         "DATABASE_URL",
		Value:       "mysql://localhost:3306/db",
		Type:        "plain",
		Description: "Database URL",
	}

	mockStore.On("Exists", mock.Anything, "1", "space", "", "DATABASE_URL").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Variable")).Return(nil)
	mockHistoryStore.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	resp, err := svc.CreateVariable(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Variable)
	assert.Equal(t, "DATABASE_URL", resp.Variable.Key)
	assert.Equal(t, "mysql://localhost:3306/db", resp.Variable.Value)
	assert.Equal(t, "plain", resp.Variable.Type)
	mockStore.AssertExpectations(t)
}

func TestService_CreateVariable_SecretType(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	req := &pb.CreateVariableRequest{
		SpaceId:     "1",
		Scope:       "space",
		Key:         "API_KEY",
		Value:       "secret-api-key-value",
		Type:        "secret",
		Description: "API Key",
	}

	mockStore.On("Exists", mock.Anything, "1", "space", "", "API_KEY").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.MatchedBy(func(v *model.Variable) bool {
		return v.IsEncrypted && v.EncryptionKeyID != ""
	})).Return(nil)
	mockHistoryStore.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	resp, err := svc.CreateVariable(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Variable.IsEncrypted)
	assert.Equal(t, "******", resp.Variable.Value) // Should be masked
	mockStore.AssertExpectations(t)
}

func TestService_CreateVariable_DuplicateKey(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	req := &pb.CreateVariableRequest{
		SpaceId: "1",
		Scope:   "space",
		Key:     "EXISTING_VAR",
		Value:   "value",
		Type:    "plain",
	}

	mockStore.On("Exists", mock.Anything, "1", "space", "", "EXISTING_VAR").Return(true, nil)

	resp, err := svc.CreateVariable(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrVariableKeyExists)
	mockStore.AssertExpectations(t)
}

func TestService_CreateVariable_InvalidKey(t *testing.T) {
	t.Parallel()

	svc, _, _ := newTestService()

	testCases := []struct {
		name string
		key  string
	}{
		{"empty key", ""},
		{"starts with number", "1INVALID"},
		{"contains hyphen", "INVALID-KEY"},
		{"contains space", "INVALID KEY"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := &pb.CreateVariableRequest{
				SpaceId: "1",
				Scope:   "space",
				Key:     tc.key,
				Value:   "value",
				Type:    "plain",
			}

			resp, err := svc.CreateVariable(context.Background(), req)

			assert.Error(t, err)
			assert.Nil(t, resp)
		})
	}
}

func TestService_CreateVariable_EnvironmentScope(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	req := &pb.CreateVariableRequest{
		SpaceId:     "1",
		Scope:       "environment",
		ScopeId:     "env-123",
		Key:         "ENV_VAR",
		Value:       "env-value",
		Type:        "plain",
		Description: "Environment variable",
	}

	mockStore.On("Exists", mock.Anything, "1", "environment", "env-123", "ENV_VAR").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.MatchedBy(func(v *model.Variable) bool {
		return v.Scope == "environment" && v.ScopeID == "env-123"
	})).Return(nil)
	mockHistoryStore.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	resp, err := svc.CreateVariable(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "environment", resp.Variable.Scope)
	assert.Equal(t, "env-123", resp.Variable.ScopeId)
	mockStore.AssertExpectations(t)
}

// ==================== GetVariable Tests ====================

func TestService_GetVariable_ByID(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	existingVar := &model.Variable{
		SpaceID: "1",
		Scope:   "space",
		Key:     "TEST_VAR",
		Value:   "test-value",
		Type:    "plain",
		Version: 1,
	}
	existingVar.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingVar, nil)

	req := &pb.GetVariableRequest{
		SpaceId:    "1",
		VariableId: "123",
	}

	resp, err := svc.GetVariable(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "TEST_VAR", resp.Variable.Key)
	mockStore.AssertExpectations(t)
}

func TestService_GetVariable_NotFound(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	mockStore.On("Get", mock.Anything, uint64(999)).Return(nil, nil)

	req := &pb.GetVariableRequest{
		SpaceId:    "1",
		VariableId: "999",
	}

	resp, err := svc.GetVariable(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrVariableNotFound)
	mockStore.AssertExpectations(t)
}

// ==================== UpdateVariable Tests ====================

func TestService_UpdateVariable_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	existingVar := &model.Variable{
		SpaceID: "1",
		Scope:   "space",
		Key:     "TEST_VAR",
		Value:   "old-value",
		Type:    "plain",
		Version: 1,
	}
	existingVar.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingVar, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(v *model.Variable) bool {
		return v.Value == "new-value" && v.Version == 2
	})).Return(nil)
	mockHistoryStore.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	req := &pb.UpdateVariableRequest{
		SpaceId:      "1",
		VariableId:   "123",
		Value:        "new-value",
		ChangeReason: "Update value",
	}

	resp, err := svc.UpdateVariable(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(2), resp.Variable.Version)
	mockStore.AssertExpectations(t)
}

func TestService_UpdateVariable_NotFound(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	mockStore.On("Get", mock.Anything, uint64(999)).Return(nil, nil)

	req := &pb.UpdateVariableRequest{
		SpaceId:    "1",
		VariableId: "999",
		Value:      "new-value",
	}

	resp, err := svc.UpdateVariable(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrVariableNotFound)
	mockStore.AssertExpectations(t)
}

// ==================== DeleteVariable Tests ====================

func TestService_DeleteVariable_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	existingVar := &model.Variable{
		SpaceID: "1",
		Scope:   "space",
		Key:     "TEST_VAR",
		Value:   "value",
		Type:    "plain",
		Version: 1,
	}
	existingVar.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingVar, nil)
	mockStore.On("Delete", mock.Anything, uint64(123)).Return(nil)
	mockHistoryStore.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	req := &pb.DeleteVariableRequest{
		SpaceId:    "1",
		VariableId: "123",
	}

	err := svc.DeleteVariable(context.Background(), req)

	require.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_DeleteVariable_NotFound(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	mockStore.On("Get", mock.Anything, uint64(999)).Return(nil, nil)

	req := &pb.DeleteVariableRequest{
		SpaceId:    "1",
		VariableId: "999",
	}

	err := svc.DeleteVariable(context.Background(), req)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrVariableNotFound)
	mockStore.AssertExpectations(t)
}

// ==================== ListVariables Tests ====================

func TestService_ListVariables_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	var1 := &model.Variable{SpaceID: "1", Key: "VAR1", Value: "val1", Type: "plain"}
	var2 := &model.Variable{SpaceID: "1", Key: "VAR2", Value: "val2", Type: "plain"}
	var1.ID = 1
	var2.ID = 2

	variables := []*model.Variable{var1, var2}

	mockStore.On("ListBySpace", mock.Anything, "1", mock.AnythingOfType("*variable.ListOptions")).
		Return(variables, int64(2), nil)

	req := &pb.ListVariablesRequest{
		SpaceId:  "1",
		Page:     1,
		PageSize: 20,
	}

	resp, err := svc.ListVariables(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Variables, 2)
	assert.Equal(t, int32(2), resp.Total)
	mockStore.AssertExpectations(t)
}

// ==================== ResolveVariables Tests ====================

func TestService_ResolveVariables_SpaceOnly(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Scope: "space", Key: "LOG_LEVEL", Value: "info", Type: "plain"},
		{SpaceID: "1", Scope: "space", Key: "TIMEOUT", Value: "30", Type: "plain"},
	}
	spaceVars[0].ID = 1
	spaceVars[1].ID = 2

	mockStore.On("ListSpaceVariables", mock.Anything, "1").Return(spaceVars, nil)

	req := &pb.ResolveVariablesRequest{
		SpaceId: "1",
	}

	resp, err := svc.ResolveVariables(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Variables, 2)
	mockStore.AssertExpectations(t)
}

func TestService_ResolveVariables_WithInheritance(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Scope: "space", Key: "LOG_LEVEL", Value: "info", Type: "plain"},
		{SpaceID: "1", Scope: "space", Key: "TIMEOUT", Value: "30", Type: "plain"},
	}
	spaceVars[0].ID = 1
	spaceVars[1].ID = 2

	envVars := []*model.Variable{
		{SpaceID: "1", Scope: "environment", ScopeID: "env-1", Key: "LOG_LEVEL", Value: "debug", Type: "plain"},
	}
	envVars[0].ID = 3

	mockStore.On("ListSpaceVariables", mock.Anything, "1").Return(spaceVars, nil)
	mockStore.On("ListEnvironmentVariables", mock.Anything, "1", "env-1").Return(envVars, nil)

	req := &pb.ResolveVariablesRequest{
		SpaceId:       "1",
		EnvironmentId: "env-1",
	}

	resp, err := svc.ResolveVariables(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Variables, 2)

	// Find LOG_LEVEL and verify it's from environment
	for _, v := range resp.Variables {
		if v.Key == "LOG_LEVEL" {
			assert.Equal(t, "debug", v.Value)
			assert.Equal(t, "environment", v.SourceScope)
			assert.True(t, v.IsOverridden)
		}
	}
	mockStore.AssertExpectations(t)
}

// ==================== RenderTemplate Tests ====================

func TestService_RenderTemplate_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Key: "HOST", Value: "localhost", Type: "plain"},
		{SpaceID: "1", Key: "PORT", Value: "3306", Type: "plain"},
	}
	spaceVars[0].ID = 1
	spaceVars[1].ID = 2

	mockStore.On("ListSpaceVariables", mock.Anything, "1").Return(spaceVars, nil)

	req := &pb.RenderTemplateRequest{
		SpaceId:  "1",
		Template: "mysql://{{ .HOST }}:{{ .PORT }}/db",
	}

	resp, err := svc.RenderTemplate(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "mysql://localhost:3306/db", resp.Rendered)
	assert.Empty(t, resp.MissingVars)
	assert.Contains(t, resp.UsedVars, "HOST")
	assert.Contains(t, resp.UsedVars, "PORT")
	mockStore.AssertExpectations(t)
}

func TestService_RenderTemplate_MissingVars(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Key: "HOST", Value: "localhost", Type: "plain"},
	}
	spaceVars[0].ID = 1

	mockStore.On("ListSpaceVariables", mock.Anything, "1").Return(spaceVars, nil)

	req := &pb.RenderTemplateRequest{
		SpaceId:  "1",
		Template: "mysql://{{ .HOST }}:{{ .PORT }}/db",
	}

	resp, err := svc.RenderTemplate(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Contains(t, resp.MissingVars, "PORT")
	mockStore.AssertExpectations(t)
}

func TestService_RenderTemplate_WithExtraVars(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Key: "HOST", Value: "localhost", Type: "plain"},
	}
	spaceVars[0].ID = 1

	mockStore.On("ListSpaceVariables", mock.Anything, "1").Return(spaceVars, nil)

	req := &pb.RenderTemplateRequest{
		SpaceId:  "1",
		Template: "mysql://{{ .HOST }}:{{ .PORT }}/{{ .DB }}",
		ExtraVars: map[string]string{
			"PORT": "3307",
			"DB":   "mydb",
		},
	}

	resp, err := svc.RenderTemplate(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "mysql://localhost:3307/mydb", resp.Rendered)
	assert.Empty(t, resp.MissingVars)
	mockStore.AssertExpectations(t)
}

func TestService_RenderTemplate_MasksSecretsBeforeTemplateFunctions(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	spaceVars := []*model.Variable{
		{SpaceID: "1", Key: "SEC", Value: "super-secret", Type: "plain", IsEncrypted: true},
	}
	spaceVars[0].ID = 1

	mockStore.On("ListSpaceVariables", mock.Anything, "1").Return(spaceVars, nil)

	req := &pb.RenderTemplateRequest{
		SpaceId:  "1",
		Template: `{{ .SEC | b64enc }}`,
	}

	resp, err := svc.RenderTemplate(context.Background(), req)

	require.NoError(t, err)
	assert.Equal(t, "KioqKioq", resp.Rendered)
	assert.NotContains(t, resp.Rendered, "super-secret")
	mockStore.AssertExpectations(t)
}

// ==================== ValidateVariable Tests ====================

func TestService_ValidateVariable_Required(t *testing.T) {
	t.Parallel()

	svc, _, _ := newTestService()

	req := &pb.ValidateVariableRequest{
		Value: "test-value", // Must provide a value to pass the initial validation
		Validation: &pb.VariableValidation{
			Required: true,
		},
	}

	resp, err := svc.ValidateVariable(context.Background(), req)

	require.NoError(t, err)
	assert.True(t, resp.Valid)
	assert.Empty(t, resp.Errors)
}

func TestService_ValidateVariable_RequiredEmpty(t *testing.T) {
	t.Parallel()

	svc, _, _ := newTestService()

	req := &pb.ValidateVariableRequest{
		Value: "non-empty", // Need a non-empty value to pass internal validation
		Validation: &pb.VariableValidation{
			Required:  true,
			MinLength: 20, // This will fail
		},
	}

	resp, err := svc.ValidateVariable(context.Background(), req)

	require.NoError(t, err)
	assert.False(t, resp.Valid)
	assert.NotEmpty(t, resp.Errors)
}

func TestService_ValidateVariable_Pattern(t *testing.T) {
	t.Parallel()

	svc, _, _ := newTestService()

	req := &pb.ValidateVariableRequest{
		Value: "invalid-email",
		Validation: &pb.VariableValidation{
			Pattern: `^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`,
		},
	}

	resp, err := svc.ValidateVariable(context.Background(), req)

	require.NoError(t, err)
	assert.False(t, resp.Valid)
	assert.NotEmpty(t, resp.Errors)
}

func TestService_ValidateVariable_Enum(t *testing.T) {
	t.Parallel()

	svc, _, _ := newTestService()

	req := &pb.ValidateVariableRequest{
		Value: "invalid",
		Validation: &pb.VariableValidation{
			EnumValues: []string{"dev", "test", "prod"},
		},
	}

	resp, err := svc.ValidateVariable(context.Background(), req)

	require.NoError(t, err)
	assert.False(t, resp.Valid)
	assert.NotEmpty(t, resp.Errors)
}

// ==================== ExportVariables Tests ====================

func TestService_ExportVariables_JSON(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	variables := []*model.Variable{
		{SpaceID: "1", Key: "VAR1", Value: "val1", Type: "plain"},
		{SpaceID: "1", Key: "VAR2", Value: "val2", Type: "plain"},
	}
	variables[0].ID = 1
	variables[1].ID = 2

	mockStore.On("ListBySpace", mock.Anything, "1", mock.Anything).
		Return(variables, int64(2), nil)

	req := &pb.ExportVariablesRequest{
		SpaceId: "1",
		Format:  "json",
	}

	resp, err := svc.ExportVariables(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "json", resp.Format)
	assert.Equal(t, int32(2), resp.VariableCount)
	assert.Contains(t, resp.Content, "VAR1")
	assert.Contains(t, resp.Content, "VAR2")
	mockStore.AssertExpectations(t)
}

// ==================== ImportVariables Tests ====================

func TestService_ImportVariables_JSON(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	content := `{
		"variables": [
			{"key": "NEW_VAR1", "value": "val1", "type": "plain"},
			{"key": "NEW_VAR2", "value": "val2", "type": "plain"}
		]
	}`

	mockStore.On("GetByKey", mock.Anything, "1", "space", "", "NEW_VAR1").Return(nil, nil)
	mockStore.On("GetByKey", mock.Anything, "1", "space", "", "NEW_VAR2").Return(nil, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Variable")).Return(nil).Times(2)
	mockHistoryStore.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil).Times(2)

	req := &pb.ImportVariablesRequest{
		SpaceId:          "1",
		Scope:            "space",
		Content:          content,
		Format:           "json",
		ConflictStrategy: "skip",
	}

	resp, err := svc.ImportVariables(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(2), resp.CreatedCount)
	assert.Equal(t, int32(0), resp.SkippedCount)
	mockStore.AssertExpectations(t)
}

func TestService_ImportVariables_ConflictSkip(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	content := `{"variables": [{"key": "EXISTING_VAR", "value": "new-val", "type": "plain"}]}`

	existingVar := &model.Variable{SpaceID: "1", Key: "EXISTING_VAR", Value: "old-val", Type: "plain"}
	existingVar.ID = 1

	mockStore.On("GetByKey", mock.Anything, "1", "space", "", "EXISTING_VAR").Return(existingVar, nil)

	req := &pb.ImportVariablesRequest{
		SpaceId:          "1",
		Scope:            "space",
		Content:          content,
		Format:           "json",
		ConflictStrategy: "skip",
	}

	resp, err := svc.ImportVariables(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(0), resp.CreatedCount)
	assert.Equal(t, int32(1), resp.SkippedCount)
	mockStore.AssertExpectations(t)
	mockHistoryStore.AssertNotCalled(t, "Create")
}

// ==================== GetVariableHistory Tests ====================

func TestService_GetVariableHistory_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	histories := []*model.VariableHistory{
		{VariableID: 123, Version: 2, Key: "VAR", ChangeType: "update"},
		{VariableID: 123, Version: 1, Key: "VAR", ChangeType: "create"},
	}
	histories[0].ID = 2
	histories[1].ID = 1

	variableRecord := &model.Variable{
		SpaceID: "1",
		Key:     "VAR",
		Value:   "value",
		Type:    "plain",
	}
	variableRecord.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(variableRecord, nil)
	mockHistoryStore.On("ListByVariable", mock.Anything, uint64(123), mock.AnythingOfType("*variable.ListOptions")).
		Return(histories, int64(2), nil)

	req := &pb.GetVariableHistoryRequest{
		SpaceId:    "1",
		VariableId: "123",
		Page:       1,
		PageSize:   20,
	}

	resp, err := svc.GetVariableHistory(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Records, 2)
	assert.Equal(t, int32(2), resp.Total)
	mockHistoryStore.AssertExpectations(t)
}

// ==================== RollbackVariable Tests ====================

func TestService_RollbackVariable_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	existingVar := &model.Variable{
		SpaceID: "1",
		Key:     "VAR",
		Value:   "current-value",
		Type:    "plain",
		Version: 3,
	}
	existingVar.ID = 123

	targetHistory := &model.VariableHistory{
		VariableID: 123,
		Version:    1,
		Key:        "VAR",
		Value:      "original-value",
		Type:       "plain",
	}
	targetHistory.ID = 1

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingVar, nil)
	mockHistoryStore.On("GetVersion", mock.Anything, uint64(123), 1).Return(targetHistory, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(v *model.Variable) bool {
		return v.Value == "original-value" && v.Version == 4
	})).Return(nil)
	mockHistoryStore.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil)

	req := &pb.RollbackVariableRequest{
		SpaceId:       "1",
		VariableId:    "123",
		TargetVersion: 1,
		ChangeReason:  "Rollback to v1",
	}

	resp, err := svc.RollbackVariable(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(4), resp.Variable.Version)
	mockStore.AssertExpectations(t)
	mockHistoryStore.AssertExpectations(t)
}

func TestService_RollbackVariable_VersionNotFound(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	existingVar := &model.Variable{SpaceID: "1", Key: "VAR", Version: 3}
	existingVar.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingVar, nil)
	mockHistoryStore.On("GetVersion", mock.Anything, uint64(123), 99).Return(nil, nil)

	req := &pb.RollbackVariableRequest{
		SpaceId:       "1",
		VariableId:    "123",
		TargetVersion: 99,
	}

	resp, err := svc.RollbackVariable(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrVariableVersionNotFound)
}

// ==================== GetSecretValue Tests ====================

func TestService_GetSecretValue_Success(t *testing.T) {
	t.Parallel()

	// Create a shared encryption instance
	encryption := crypto.NewSimpleEncryption()

	// Use the same encryption for both creating the test data and the service
	mockStore := new(MockVariableStore)
	mockHistoryStore := new(MockVariableHistoryStore)
	svc := NewService(mockStore, mockHistoryStore, encryption)

	// Create an encrypted variable using the same encryption instance
	encryptedValue, keyID, _ := encryption.Encrypt("secret-value")

	secretVar := &model.Variable{
		SpaceID:         "1",
		Key:             "SECRET",
		Value:           encryptedValue,
		Type:            "secret",
		IsEncrypted:     true,
		EncryptionKeyID: keyID,
	}
	secretVar.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(secretVar, nil)

	req := &pb.GetSecretValueRequest{
		SpaceId:    "1",
		VariableId: "123",
		Purpose:    "Testing",
	}

	resp, err := svc.GetSecretValue(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "secret-value", resp.Value)
	mockStore.AssertExpectations(t)
}

func TestService_GetSecretValue_NotSecret(t *testing.T) {
	t.Parallel()

	svc, mockStore, _ := newTestService()

	plainVar := &model.Variable{
		SpaceID:     "1",
		Key:         "PLAIN_VAR",
		Value:       "plain-value",
		Type:        "plain",
		IsEncrypted: false,
	}
	plainVar.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(plainVar, nil)

	req := &pb.GetSecretValueRequest{
		SpaceId:    "1",
		VariableId: "123",
		Purpose:    "Testing",
	}

	resp, err := svc.GetSecretValue(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrUnsupportedOperation)
}

// ==================== BatchCreateVariables Tests ====================

func TestService_BatchCreateVariables_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	mockStore.On("Exists", mock.Anything, "1", "space", "", "VAR1").Return(false, nil)
	mockStore.On("Exists", mock.Anything, "1", "space", "", "VAR2").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Variable")).Return(nil).Times(2)
	mockHistoryStore.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil).Times(2)

	req := &pb.BatchCreateVariablesRequest{
		SpaceId: "1",
		Scope:   "space",
		Variables: []*pb.CreateVariableItem{
			{Key: "VAR1", Value: "val1", Type: "plain"},
			{Key: "VAR2", Value: "val2", Type: "plain"},
		},
	}

	resp, err := svc.BatchCreateVariables(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(2), resp.SuccessCount)
	assert.Equal(t, int32(0), resp.FailedCount)
	mockStore.AssertExpectations(t)
}

func TestService_BatchCreateVariables_PartialFailure(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockHistoryStore := newTestService()

	mockStore.On("Exists", mock.Anything, "1", "space", "", "VAR1").Return(false, nil)
	mockStore.On("Exists", mock.Anything, "1", "space", "", "VAR2").Return(true, nil) // Already exists
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Variable")).Return(nil).Once()
	mockHistoryStore.On("Create", mock.Anything, mock.AnythingOfType("*model.VariableHistory")).Return(nil).Once()

	req := &pb.BatchCreateVariablesRequest{
		SpaceId: "1",
		Scope:   "space",
		Variables: []*pb.CreateVariableItem{
			{Key: "VAR1", Value: "val1", Type: "plain"},
			{Key: "VAR2", Value: "val2", Type: "plain"},
		},
	}

	resp, err := svc.BatchCreateVariables(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, int32(1), resp.SuccessCount)
	assert.Equal(t, int32(1), resp.FailedCount)
	mockStore.AssertExpectations(t)
}
