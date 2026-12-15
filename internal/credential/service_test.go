// Package credential provides package functionality.
package credential

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/credential"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// MockCredentialStore is a mock implementation of CredentialStore.
type MockCredentialStore struct {
	mock.Mock
}

func (m *MockCredentialStore) Create(ctx context.Context, cred *model.Credential) error {
	args := m.Called(ctx, cred)
	if cred.ID == 0 {
		cred.ID = 1
	}
	return args.Error(0)
}

func (m *MockCredentialStore) Get(ctx context.Context, id uint64) (*model.Credential, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Credential), args.Error(1)
}

func (m *MockCredentialStore) GetByName(ctx context.Context, spaceID string, name string) (*model.Credential, error) {
	args := m.Called(ctx, spaceID, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Credential), args.Error(1)
}

func (m *MockCredentialStore) Update(ctx context.Context, cred *model.Credential) error {
	args := m.Called(ctx, cred)
	return args.Error(0)
}

func (m *MockCredentialStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockCredentialStore) List(
	ctx context.Context,
	opts *credential.ListOptions,
) ([]*model.Credential, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Credential), args.Get(1).(int64), args.Error(2)
}

func (m *MockCredentialStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *credential.ListOptions,
) ([]*model.Credential, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Credential), args.Get(1).(int64), args.Error(2)
}

func (m *MockCredentialStore) ListByType(
	ctx context.Context,
	spaceID string,
	credType string,
	opts *credential.ListOptions,
) ([]*model.Credential, int64, error) {
	args := m.Called(ctx, spaceID, credType, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Credential), args.Get(1).(int64), args.Error(2)
}

func (m *MockCredentialStore) ListActive(
	ctx context.Context,
	spaceID string,
	opts *credential.ListOptions,
) ([]*model.Credential, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Credential), args.Get(1).(int64), args.Error(2)
}

func (m *MockCredentialStore) ListExpiring(
	ctx context.Context,
	before time.Time,
	opts *credential.ListOptions,
) ([]*model.Credential, int64, error) {
	args := m.Called(ctx, before, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Credential), args.Get(1).(int64), args.Error(2)
}

func (m *MockCredentialStore) ListPendingRotation(
	ctx context.Context,
	spaceID string,
	opts *credential.ListOptions,
) ([]*model.Credential, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Credential), args.Get(1).(int64), args.Error(2)
}

func (m *MockCredentialStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockCredentialStore) UpdateData(
	ctx context.Context,
	id uint64,
	data, encryptionKeyID, algorithm string,
) error {
	args := m.Called(ctx, id, data, encryptionKeyID, algorithm)
	return args.Error(0)
}

func (m *MockCredentialStore) UpdateRotation(
	ctx context.Context,
	id uint64,
	lastRotatedAt time.Time,
	nextRotationAt *time.Time,
) error {
	args := m.Called(ctx, id, lastRotatedAt, nextRotationAt)
	return args.Error(0)
}

func (m *MockCredentialStore) UpdateLastUsed(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockCredentialStore) Exists(ctx context.Context, spaceID string, name string) (bool, error) {
	args := m.Called(ctx, spaceID, name)
	return args.Bool(0), args.Error(1)
}

func (m *MockCredentialStore) ExistsActiveByType(
	ctx context.Context,
	spaceID string,
	credType string,
	excludeCredID uint64,
) (bool, error) {
	args := m.Called(ctx, spaceID, credType, excludeCredID)
	return args.Bool(0), args.Error(1)
}

func (m *MockCredentialStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	args := m.Called(ctx, spaceID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockCredentialStore) CountByType(ctx context.Context, spaceID string, credType string) (int64, error) {
	args := m.Called(ctx, spaceID, credType)
	return args.Get(0).(int64), args.Error(1)
}

// MockCredentialTypeStore is a mock implementation of CredentialTypeStore.
type MockCredentialTypeStore struct {
	mock.Mock
}

func (m *MockCredentialTypeStore) Create(ctx context.Context, credType *model.CredentialType) error {
	args := m.Called(ctx, credType)
	return args.Error(0)
}

func (m *MockCredentialTypeStore) Get(ctx context.Context, id uint64) (*model.CredentialType, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.CredentialType), args.Error(1)
}

func (m *MockCredentialTypeStore) GetByCode(ctx context.Context, code string) (*model.CredentialType, error) {
	args := m.Called(ctx, code)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.CredentialType), args.Error(1)
}

func (m *MockCredentialTypeStore) Update(ctx context.Context, credType *model.CredentialType) error {
	args := m.Called(ctx, credType)
	return args.Error(0)
}

func (m *MockCredentialTypeStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockCredentialTypeStore) List(
	ctx context.Context,
	opts *credential.ListOptions,
) ([]*model.CredentialType, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.CredentialType), args.Get(1).(int64), args.Error(2)
}

func (m *MockCredentialTypeStore) ListByProvider(
	ctx context.Context,
	provider string,
) ([]*model.CredentialType, error) {
	args := m.Called(ctx, provider)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.CredentialType), args.Error(1)
}

func (m *MockCredentialTypeStore) Exists(ctx context.Context, code string) (bool, error) {
	args := m.Called(ctx, code)
	return args.Bool(0), args.Error(1)
}

// MockCredentialUsageLogStore is a mock implementation of CredentialUsageLogStore.
type MockCredentialUsageLogStore struct {
	mock.Mock
}

func (m *MockCredentialUsageLogStore) Create(ctx context.Context, log *model.CredentialUsageLog) error {
	args := m.Called(ctx, log)
	return args.Error(0)
}

func (m *MockCredentialUsageLogStore) Get(ctx context.Context, id uint64) (*model.CredentialUsageLog, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.CredentialUsageLog), args.Error(1)
}

func (m *MockCredentialUsageLogStore) List(
	ctx context.Context,
	opts *credential.ListOptions,
) ([]*model.CredentialUsageLog, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.CredentialUsageLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockCredentialUsageLogStore) ListByCredential(
	ctx context.Context,
	credentialID uint64,
	opts *credential.ListOptions,
) ([]*model.CredentialUsageLog, int64, error) {
	args := m.Called(ctx, credentialID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.CredentialUsageLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockCredentialUsageLogStore) ListByUser(
	ctx context.Context,
	userID string,
	opts *credential.ListOptions,
) ([]*model.CredentialUsageLog, int64, error) {
	args := m.Called(ctx, userID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.CredentialUsageLog), args.Get(1).(int64), args.Error(2)
}

func (m *MockCredentialUsageLogStore) CountByCredential(ctx context.Context, credentialID uint64) (int64, error) {
	args := m.Called(ctx, credentialID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockCredentialUsageLogStore) CountByResult(
	ctx context.Context,
	credentialID uint64,
	result string,
) (int64, error) {
	args := m.Called(ctx, credentialID, result)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockCredentialUsageLogStore) DeleteOlderThan(ctx context.Context, before time.Time) (int64, error) {
	args := m.Called(ctx, before)
	return args.Get(0).(int64), args.Error(1)
}

// Helper function to create test service
func newTestService() (*Service, *MockCredentialStore, *MockCredentialTypeStore, *MockCredentialUsageLogStore) {
	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsageStore := new(MockCredentialUsageLogStore)
	encryption := crypto.NewSimpleEncryption()
	svc := NewService(mockStore, mockTypeStore, mockUsageStore, encryption)
	return svc, mockStore, mockTypeStore, mockUsageStore
}

// Helper to create credential data
func createTestCredentialData() *structpb.Struct {
	data, _ := structpb.NewStruct(map[string]interface{}{
		"access_key": "AKIAIOSFODNN7EXAMPLE",
		"secret_key": "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	})
	return data
}

// stubEncryption delegates to SimpleEncryption but can inject Encrypt/Decrypt errors.
type stubEncryption struct {
	inner  crypto.EncryptionService
	encErr error
	decErr error
}

func newStubEncryption() *stubEncryption {
	return &stubEncryption{inner: crypto.NewSimpleEncryption()}
}

func (s *stubEncryption) Encrypt(plaintext string) (string, string, error) {
	if s.encErr != nil {
		return "", "", s.encErr
	}
	return s.inner.Encrypt(plaintext)
}

func (s *stubEncryption) Decrypt(ciphertext, keyID string) (string, error) {
	if s.decErr != nil {
		return "", s.decErr
	}
	return s.inner.Decrypt(ciphertext, keyID)
}

func (s *stubEncryption) GetCurrentKeyID() string {
	return s.inner.GetCurrentKeyID()
}

func (s *stubEncryption) RotateKey() (string, error) {
	return s.inner.RotateKey()
}

func (s *stubEncryption) Algorithm() string {
	return s.inner.Algorithm()
}

// ==================== CreateCredential Tests ====================

func TestService_CreateCredential_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockTypeStore, _ := newTestService()

	credType := &model.CredentialType{
		Code:     "aws-access-key",
		Name:     "AWS Access Key",
		Provider: "aws",
	}
	credType.ID = 1

	req := &pb.CreateCredentialRequest{
		SpaceId:     "1",
		Name:        "my-aws-credential",
		DisplayName: "My AWS Credential",
		Description: "AWS credential for deployment",
		Type:        "aws-access-key",
		Data:        createTestCredentialData(),
		Scope: &pb.CredentialScope{
			Type: "space",
		},
	}

	var created *model.Credential
	mockStore.On("Exists", mock.Anything, "1", "my-aws-credential").Return(false, nil)
	mockTypeStore.On("GetByCode", mock.Anything, "aws-access-key").Return(credType, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Credential")).
		Run(func(args mock.Arguments) {
			created = args.Get(1).(*model.Credential)
		}).Return(nil)

	resp, err := svc.CreateCredential(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Credential)
	assert.Equal(t, "my-aws-credential", resp.Credential.Name)
	assert.Equal(t, "aws-access-key", resp.Credential.Type)
	assert.Equal(t, "active", resp.Credential.Status)
	require.NotNil(t, created)
	assert.Equal(t, "simple", created.Data.Algorithm)
	assert.NotEqual(t, "AES-256-GCM", created.Data.Algorithm)

	mockStore.AssertExpectations(t)
	mockTypeStore.AssertExpectations(t)
}

func TestService_CreateCredential_DuplicateName(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	req := &pb.CreateCredentialRequest{
		SpaceId:     "1",
		Name:        "existing-credential",
		DisplayName: "Existing Credential",
		Type:        "aws-access-key",
		Data:        createTestCredentialData(),
		Scope: &pb.CredentialScope{
			Type: "space",
		},
	}

	mockStore.On("Exists", mock.Anything, "1", "existing-credential").Return(true, nil)

	resp, err := svc.CreateCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNameExists)
	mockStore.AssertExpectations(t)
}

func TestService_CreateCredential_TypeNotFound(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockTypeStore, _ := newTestService()

	req := &pb.CreateCredentialRequest{
		SpaceId:     "1",
		Name:        "my-credential",
		DisplayName: "My Credential",
		Type:        "unknown-type",
		Data:        createTestCredentialData(),
		Scope: &pb.CredentialScope{
			Type: "space",
		},
	}

	mockStore.On("Exists", mock.Anything, "1", "my-credential").Return(false, nil)
	mockTypeStore.On("GetByCode", mock.Anything, "unknown-type").Return(nil, nil)

	resp, err := svc.CreateCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialTypeNotFound)
}

func TestService_CreateCredential_Rainbow_DuplicateActive(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockTypeStore, _ := newTestService()

	credType := &model.CredentialType{Code: model.CredTypeRainbow, Name: "Rainbow", Provider: ""}
	req := &pb.CreateCredentialRequest{
		SpaceId:     "1",
		Name:        "rainbow-cred-2",
		DisplayName: "Rainbow 2",
		Type:        model.CredTypeRainbow,
		Data:        createTestCredentialData(),
		Scope:       &pb.CredentialScope{Type: "space"},
	}

	mockStore.On("Exists", mock.Anything, "1", "rainbow-cred-2").Return(false, nil)
	mockTypeStore.On("GetByCode", mock.Anything, model.CredTypeRainbow).Return(credType, nil)
	mockStore.On("ExistsActiveByType", mock.Anything, "1", model.CredTypeRainbow, uint64(0)).Return(true, nil)

	resp, err := svc.CreateCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialActiveExists)
	mockStore.AssertExpectations(t)
	mockTypeStore.AssertExpectations(t)
}

func TestService_CreateCredential_Rainbow_SuccessWhenNoActive(t *testing.T) {
	t.Parallel()

	svc, mockStore, mockTypeStore, _ := newTestService()

	credType := &model.CredentialType{Code: model.CredTypeRainbow, Name: "Rainbow", Provider: ""}
	req := &pb.CreateCredentialRequest{
		SpaceId:     "1",
		Name:        "rainbow-cred",
		DisplayName: "Rainbow",
		Type:        model.CredTypeRainbow,
		Data:        createTestCredentialData(),
		Scope:       &pb.CredentialScope{Type: "space"},
	}

	mockStore.On("Exists", mock.Anything, "1", "rainbow-cred").Return(false, nil)
	mockTypeStore.On("GetByCode", mock.Anything, model.CredTypeRainbow).Return(credType, nil)
	mockStore.On("ExistsActiveByType", mock.Anything, "1", model.CredTypeRainbow, uint64(0)).Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Credential")).Return(nil)

	resp, err := svc.CreateCredential(context.Background(), req)

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, model.CredTypeRainbow, resp.Credential.Type)
	mockStore.AssertExpectations(t)
	mockTypeStore.AssertExpectations(t)
}

func TestService_CreateCredential_InvalidName(t *testing.T) {
	t.Parallel()

	svc, _, _, _ := newTestService()

	testCases := []struct {
		name string
		cred string
	}{
		{"empty name", ""},
		{"too short", "a"},
		{"starts with number", "1invalid"},
		{"contains uppercase", "Invalid-Name"},
		{"contains underscore", "invalid_name"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			req := &pb.CreateCredentialRequest{
				SpaceId:     "1",
				Name:        tc.cred,
				DisplayName: "Test",
				Type:        "aws-access-key",
				Data:        createTestCredentialData(),
				Scope: &pb.CredentialScope{
					Type: "space",
				},
			}

			resp, err := svc.CreateCredential(context.Background(), req)

			assert.Error(t, err)
			assert.Nil(t, resp)
		})
	}
}

// ==================== GetCredential Tests ====================

func TestService_GetCredential_ByID(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	existingCred := &model.Credential{
		SpaceID:     "1",
		Name:        "test-credential",
		DisplayName: "Test Credential",
		Type:        "aws-access-key",
		Status:      StatusActive,
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)

	req := &pb.GetCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.GetCredential(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "test-credential", resp.Credential.Name)
	mockStore.AssertExpectations(t)
}

func TestService_GetCredential_ByName(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	existingCred := &model.Credential{
		SpaceID:     "1",
		Name:        "my-cred",
		DisplayName: "My Credential",
		Type:        "ssh-key",
		Status:      StatusActive,
	}
	existingCred.ID = 456

	mockStore.On("GetByName", mock.Anything, "1", "my-cred").Return(existingCred, nil)

	req := &pb.GetCredentialRequest{
		SpaceId:        "1",
		CredentialName: "my-cred",
	}

	resp, err := svc.GetCredential(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "my-cred", resp.Credential.Name)
	mockStore.AssertExpectations(t)
}

func TestService_GetCredential_NotFound(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	mockStore.On("Get", mock.Anything, uint64(999)).Return(nil, nil)

	req := &pb.GetCredentialRequest{
		SpaceId:      "1",
		CredentialId: "999",
	}

	resp, err := svc.GetCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
}

// TestService_GetCredential_ByID_WrongSpace 校验：凭证属于另一空间时返回 ErrCredentialNotFound
func TestService_GetCredential_ByID_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.GetCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.GetCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

// ==================== GetCredentialData Tests ====================

func TestService_GetCredentialData_Success(t *testing.T) {
	t.Parallel()

	// Create shared encryption instance
	encryption := crypto.NewSimpleEncryption()

	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsageStore := new(MockCredentialUsageLogStore)
	svc := NewService(mockStore, mockTypeStore, mockUsageStore, encryption)

	// Create credential with encrypted data using the same encryption instance
	testData := `{"access_key":"AKIATEST","secret_key":"SECRET123"}`
	encryptedData, keyID, _ := encryption.Encrypt(testData)

	existingCred := &model.Credential{
		SpaceID: "1",
		Name:    "test-cred",
		Type:    "aws-access-key",
		Status:  StatusActive,
		Data: model.CredentialData{
			Encrypted:       encryptedData,
			EncryptionKeyID: keyID,
		},
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("UpdateLastUsed", mock.Anything, uint64(123)).Return(nil)
	mockUsageStore.On("Create", mock.Anything, mock.AnythingOfType("*model.CredentialUsageLog")).Return(nil)

	req := &pb.GetCredentialDataRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Purpose:      "Deployment",
	}

	resp, err := svc.GetCredentialData(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "aws-access-key", resp.Type)
	mockStore.AssertExpectations(t)
}

func TestService_GetCredentialData_Disabled(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, mockUsageStore := newTestService()

	existingCred := &model.Credential{
		SpaceID: "1",
		Name:    "disabled-cred",
		Type:    "aws-access-key",
		Status:  StatusDisabled,
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockUsageStore.On("Create", mock.Anything, mock.AnythingOfType("*model.CredentialUsageLog")).Return(nil)

	req := &pb.GetCredentialDataRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Purpose:      "Deployment",
	}

	resp, err := svc.GetCredentialData(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialDisabled)
}

func TestService_GetCredentialData_Expired(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, mockUsageStore := newTestService()

	pastTime := time.Now().Add(-24 * time.Hour)
	existingCred := &model.Credential{
		SpaceID:   "1",
		Name:      "expired-cred",
		Type:      "aws-access-key",
		Status:    StatusActive,
		ExpiresAt: &pastTime,
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockUsageStore.On("Create", mock.Anything, mock.AnythingOfType("*model.CredentialUsageLog")).Return(nil)

	req := &pb.GetCredentialDataRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Purpose:      "Deployment",
	}

	resp, err := svc.GetCredentialData(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialExpired)
}

// ==================== UpdateCredential Tests ====================

func TestService_UpdateCredential_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	existingCred := &model.Credential{
		SpaceID:     "1",
		Name:        "test-cred",
		DisplayName: "Test Credential",
		Description: "Original description",
		Type:        "aws-access-key",
		Status:      StatusActive,
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(c *model.Credential) bool {
		return c.Description == "Updated description"
	})).Return(nil)

	req := &pb.UpdateCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Description:  "Updated description",
	}

	resp, err := svc.UpdateCredential(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	mockStore.AssertExpectations(t)
}

func TestService_UpdateCredential_NotFound(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	mockStore.On("Get", mock.Anything, uint64(999)).Return(nil, nil)

	req := &pb.UpdateCredentialRequest{
		SpaceId:      "1",
		CredentialId: "999",
		Description:  "Updated description",
	}

	resp, err := svc.UpdateCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
}

// ==================== DeleteCredential Tests ====================

func TestService_DeleteCredential_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	existingCred := &model.Credential{
		SpaceID: "1",
		Name:    "test-cred",
		Status:  StatusActive,
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("Delete", mock.Anything, uint64(123)).Return(nil)

	req := &pb.DeleteCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	err := svc.DeleteCredential(context.Background(), req)

	require.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_DeleteCredential_NotFound(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	mockStore.On("Get", mock.Anything, uint64(999)).Return(nil, nil)

	req := &pb.DeleteCredentialRequest{
		SpaceId:      "1",
		CredentialId: "999",
	}

	err := svc.DeleteCredential(context.Background(), req)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
}

// ==================== ListCredentials Tests ====================

func TestService_ListCredentials_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	cred1 := &model.Credential{SpaceID: "1", Name: "cred1", Type: "aws-access-key", Status: StatusActive}
	cred2 := &model.Credential{SpaceID: "1", Name: "cred2", Type: "ssh-key", Status: StatusActive}
	cred1.ID = 1
	cred2.ID = 2

	credentials := []*model.Credential{cred1, cred2}

	mockStore.On("ListBySpace", mock.Anything, "1", mock.AnythingOfType("*credential.ListOptions")).
		Return(credentials, int64(2), nil)

	req := &pb.ListCredentialsRequest{
		SpaceId:  "1",
		Page:     1,
		PageSize: 20,
	}

	resp, err := svc.ListCredentials(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Credentials, 2)
	assert.Equal(t, int32(2), resp.Total)
	mockStore.AssertExpectations(t)
}

func TestService_ListCredentials_WithFilter(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	cred1 := &model.Credential{SpaceID: "1", Name: "cred1", Type: "aws-access-key", Status: StatusActive}
	cred1.ID = 1

	credentials := []*model.Credential{cred1}

	mockStore.On("ListBySpace", mock.Anything, "1", mock.AnythingOfType("*credential.ListOptions")).
		Return(credentials, int64(1), nil)

	req := &pb.ListCredentialsRequest{
		SpaceId:  "1",
		Type:     "aws-access-key",
		Page:     1,
		PageSize: 20,
	}

	resp, err := svc.ListCredentials(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Credentials, 1)
	mockStore.AssertExpectations(t)
}

// ==================== EnableCredential Tests ====================

func TestService_EnableCredential_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	existingCred := &model.Credential{
		SpaceID: "1",
		Name:    "disabled-cred",
		Status:  StatusDisabled,
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("UpdateStatus", mock.Anything, uint64(123), StatusActive).Return(nil)

	req := &pb.EnableCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.EnableCredential(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "active", resp.Credential.Status)
	mockStore.AssertExpectations(t)
}

func TestService_EnableCredential_Rainbow_DuplicateActive(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	cred := &model.Credential{
		SpaceID: "1",
		Name:    "rainbow-disabled",
		Type:    model.CredTypeRainbow,
		Status:  StatusDisabled,
	}
	cred.ID = 2

	req := &pb.EnableCredentialRequest{
		SpaceId:      "1",
		CredentialId: "2",
	}

	mockStore.On("Get", mock.Anything, uint64(2)).Return(cred, nil)
	mockStore.On("ExistsActiveByType", mock.Anything, "1", model.CredTypeRainbow, uint64(2)).Return(true, nil)

	resp, err := svc.EnableCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialActiveExists)
	mockStore.AssertExpectations(t)
}

// ==================== DisableCredential Tests ====================

func TestService_DisableCredential_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	existingCred := &model.Credential{
		SpaceID: "1",
		Name:    "active-cred",
		Status:  StatusActive,
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("UpdateStatus", mock.Anything, uint64(123), StatusDisabled).Return(nil)

	req := &pb.DisableCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.DisableCredential(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "disabled", resp.Credential.Status)
	mockStore.AssertExpectations(t)
}

// ==================== VerifyCredential Tests ====================

func TestService_VerifyCredential_Success(t *testing.T) {
	t.Parallel()

	// Create shared encryption instance
	encryption := crypto.NewSimpleEncryption()

	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsageStore := new(MockCredentialUsageLogStore)
	svc := NewService(mockStore, mockTypeStore, mockUsageStore, encryption)

	testData := `{"access_key":"AKIATEST"}`
	encryptedData, keyID, _ := encryption.Encrypt(testData)

	existingCred := &model.Credential{
		SpaceID: "1",
		Name:    "test-cred",
		Status:  StatusActive,
		Data: model.CredentialData{
			Encrypted:       encryptedData,
			EncryptionKeyID: keyID,
		},
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockUsageStore.On("Create", mock.Anything, mock.AnythingOfType("*model.CredentialUsageLog")).Return(nil)

	req := &pb.VerifyCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.VerifyCredential(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Valid)
	mockStore.AssertExpectations(t)
}

// ==================== ListCredentialTypes Tests ====================

func TestService_ListCredentialTypes_Success(t *testing.T) {
	t.Parallel()

	svc, _, mockTypeStore, _ := newTestService()

	type1 := &model.CredentialType{Code: "aws-access-key", Name: "AWS Access Key", Provider: "aws"}
	type2 := &model.CredentialType{Code: "ssh-key", Name: "SSH Key", Provider: "generic"}
	type1.ID = 1
	type2.ID = 2

	types := []*model.CredentialType{type1, type2}

	mockTypeStore.On("List", mock.Anything, mock.Anything).Return(types, int64(2), nil)

	req := &pb.ListCredentialTypesRequest{}

	resp, err := svc.ListCredentialTypes(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Types, 2)
	mockTypeStore.AssertExpectations(t)
}

func TestService_ListCredentialTypes_ByProvider(t *testing.T) {
	t.Parallel()

	svc, _, mockTypeStore, _ := newTestService()

	type1 := &model.CredentialType{Code: "aws-access-key", Name: "AWS Access Key", Provider: "aws"}
	type1.ID = 1

	types := []*model.CredentialType{type1}

	mockTypeStore.On("ListByProvider", mock.Anything, "aws").Return(types, nil)

	req := &pb.ListCredentialTypesRequest{
		Provider: "aws",
	}

	resp, err := svc.ListCredentialTypes(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Types, 1)
	mockTypeStore.AssertExpectations(t)
}

// ==================== GetCredentialType Tests ====================

func TestService_GetCredentialType_Success(t *testing.T) {
	t.Parallel()

	svc, _, mockTypeStore, _ := newTestService()

	credType := &model.CredentialType{
		Code:        "aws-access-key",
		Name:        "AWS Access Key",
		Description: "AWS access key and secret",
		Provider:    "aws",
	}
	credType.ID = 1

	mockTypeStore.On("GetByCode", mock.Anything, "aws-access-key").Return(credType, nil)

	req := &pb.GetCredentialTypeRequest{
		TypeCode: "aws-access-key",
	}

	resp, err := svc.GetCredentialType(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Equal(t, "aws-access-key", resp.Type.Code)
	mockTypeStore.AssertExpectations(t)
}

func TestService_GetCredentialType_NotFound(t *testing.T) {
	t.Parallel()

	svc, _, mockTypeStore, _ := newTestService()

	mockTypeStore.On("GetByCode", mock.Anything, "unknown-type").Return(nil, nil)

	req := &pb.GetCredentialTypeRequest{
		TypeCode: "unknown-type",
	}

	resp, err := svc.GetCredentialType(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialTypeNotFound)
}

// ==================== UpdateRotationConfig Tests ====================

func TestService_UpdateRotationConfig_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	existingCred := &model.Credential{
		SpaceID: "1",
		Name:    "test-cred",
		Status:  StatusActive,
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(c *model.Credential) bool {
		return c.Rotation.Enabled && c.Rotation.IntervalDays == 30
	})).Return(nil)

	req := &pb.UpdateRotationConfigRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Rotation: &pb.RotationConfig{
			Enabled:          true,
			IntervalDays:     30,
			NotifyBeforeDays: 7,
		},
	}

	resp, err := svc.UpdateRotationConfig(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Credential.Rotation.Enabled)
	mockStore.AssertExpectations(t)
}

// ==================== ListPendingRotations Tests ====================

func TestService_ListPendingRotations_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	nextRotation := time.Now().Add(24 * time.Hour)
	cred1 := &model.Credential{
		SpaceID: "1",
		Name:    "cred1",
		Status:  StatusActive,
		Rotation: model.CredentialRotation{
			Enabled:        true,
			IntervalDays:   30,
			NextRotationAt: &nextRotation,
		},
	}
	cred1.ID = 1

	credentials := []*model.Credential{cred1}

	mockStore.On("ListPendingRotation", mock.Anything, "", mock.AnythingOfType("*credential.ListOptions")).
		Return(credentials, int64(1), nil)

	req := &pb.ListPendingRotationsRequest{
		Page:     1,
		PageSize: 20,
	}

	resp, err := svc.ListPendingRotations(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Credentials, 1)
	mockStore.AssertExpectations(t)
}

// ==================== RecordUsage Tests ====================

func TestService_RecordUsage_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, mockUsageStore := newTestService()

	cred := &model.Credential{SpaceID: "1"}
	cred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(cred, nil)

	mockUsageStore.On("Create", mock.Anything, mock.MatchedBy(func(l *model.CredentialUsageLog) bool {
		return l.Action == "read" && l.Result == "success"
	})).Return(nil)

	req := &pb.RecordUsageRequest{
		CredentialId: "123",
		SpaceId:      "1",
		UserId:       "user-001",
		Action:       "read",
		ResourceType: "component",
		ResourceId:   "comp-123",
		Result:       "success",
	}

	err := svc.RecordUsage(context.Background(), req)

	require.NoError(t, err)
	mockStore.AssertExpectations(t)
	mockUsageStore.AssertExpectations(t)
}

// ==================== ListUsageLogs Tests ====================

func TestService_ListUsageLogs_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, mockUsageStore := newTestService()

	cred := &model.Credential{SpaceID: "1"}
	cred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(cred, nil)

	log1 := &model.CredentialUsageLog{CredentialID: 123, UserID: "user-001", Action: "read", Result: "success"}
	log2 := &model.CredentialUsageLog{CredentialID: 123, UserID: "user-002", Action: "inject", Result: "success"}
	log1.ID = 1
	log2.ID = 2

	logs := []*model.CredentialUsageLog{log1, log2}

	mockUsageStore.On("ListByCredential", mock.Anything, uint64(123), mock.AnythingOfType("*credential.ListOptions")).
		Return(logs, int64(2), nil)

	req := &pb.ListUsageLogsRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Page:         1,
		PageSize:     20,
	}

	resp, err := svc.ListUsageLogs(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.Len(t, resp.Logs, 2)
	assert.Equal(t, int32(2), resp.Total)
	mockStore.AssertExpectations(t)
	mockUsageStore.AssertExpectations(t)
}

// ==================== CheckCredentialDeletable Tests ====================

func TestService_CheckCredentialDeletable_Success(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	existingCred := &model.Credential{
		SpaceID: "1",
		Name:    "test-cred",
		Status:  StatusActive,
	}
	existingCred.ID = 123

	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)

	req := &pb.CheckCredentialDeletableRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.CheckCredentialDeletable(context.Background(), req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Deletable)
	mockStore.AssertExpectations(t)
}

// ==================== Cross-Space (SpaceID 校验) Tests ====================
// 以下用例校验：请求 space_id 与凭证所属 SpaceID 不一致时，统一返回 ErrCredentialNotFound，防止跨空间枚举/越权。

func TestService_GetCredentialData_WrongSpace(t *testing.T) {
	t.Parallel()

	encryption := crypto.NewSimpleEncryption()
	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsageStore := new(MockCredentialUsageLogStore)
	svc := NewService(mockStore, mockTypeStore, mockUsageStore, encryption)

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred", Type: "aws-access-key", Status: StatusActive}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.GetCredentialDataRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Purpose:      "deploy",
	}

	resp, err := svc.GetCredentialData(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

func TestService_UpdateCredential_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.UpdateCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Description:  "Updated",
	}

	resp, err := svc.UpdateCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

func TestService_DeleteCredential_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.DeleteCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	err := svc.DeleteCredential(context.Background(), req)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

func TestService_EnableCredential_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.EnableCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.EnableCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

func TestService_DisableCredential_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.DisableCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.DisableCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

func TestService_VerifyCredential_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.VerifyCredentialRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.VerifyCredential(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

func TestService_UpdateRotationConfig_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.UpdateRotationConfigRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Rotation:     &pb.RotationConfig{Enabled: true, IntervalDays: 30},
	}

	resp, err := svc.UpdateRotationConfig(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

func TestService_RecordRotation_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.RecordRotationRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.RecordRotation(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

func TestService_CheckCredentialDeletable_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.CheckCredentialDeletableRequest{
		SpaceId:      "1",
		CredentialId: "123",
	}

	resp, err := svc.CheckCredentialDeletable(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

func TestService_RecordUsage_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.RecordUsageRequest{
		CredentialId: "123",
		SpaceId:      "1",
		UserId:       "user-001",
		Action:       "read",
		Result:       "success",
	}

	err := svc.RecordUsage(context.Background(), req)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

func TestService_ListUsageLogs_WrongSpace(t *testing.T) {
	t.Parallel()

	svc, mockStore, _, _ := newTestService()

	credInSpace2 := &model.Credential{SpaceID: "2", Name: "other-cred"}
	credInSpace2.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(credInSpace2, nil)

	req := &pb.ListUsageLogsRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Page:         1,
		PageSize:     20,
	}

	resp, err := svc.ListUsageLogs(context.Background(), req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

// ==================== Store / 内部路径补充（覆盖率） ====================

func TestService_GetCredentialByIDAndSpace_StoreError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	mockStore.On("Get", mock.Anything, uint64(1)).Return(nil, errors.New("db down"))

	_, err := svc.getCredentialByIDAndSpace(context.Background(), 1, "1")

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrInternalError)
	mockStore.AssertExpectations(t)
}

func TestService_CreateCredential_ExistsError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	req := &pb.CreateCredentialRequest{
		SpaceId: "1", Name: "my-cred", DisplayName: "D", Type: "t",
		Data: createTestCredentialData(), Scope: &pb.CredentialScope{Type: "space"},
	}
	mockStore.On("Exists", mock.Anything, "1", "my-cred").Return(false, errors.New("e"))

	_, err := svc.CreateCredential(context.Background(), req)
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_CreateCredential_TypeStoreError(t *testing.T) {
	t.Parallel()
	svc, mockStore, mockTypeStore, _ := newTestService()
	req := &pb.CreateCredentialRequest{
		SpaceId: "1", Name: "my-cred", DisplayName: "D", Type: "t",
		Data: createTestCredentialData(), Scope: &pb.CredentialScope{Type: "space"},
	}
	mockStore.On("Exists", mock.Anything, "1", "my-cred").Return(false, nil)
	mockTypeStore.On("GetByCode", mock.Anything, "t").Return(nil, errors.New("e"))

	_, err := svc.CreateCredential(context.Background(), req)
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_CreateCredential_EncryptError(t *testing.T) {
	t.Parallel()
	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsage := new(MockCredentialUsageLogStore)
	stub := newStubEncryption()
	stub.encErr = errors.New("encrypt failed")
	svc := NewService(mockStore, mockTypeStore, mockUsage, stub)
	ct := &model.CredentialType{Code: "t", Provider: "p"}
	ct.ID = 1
	req := &pb.CreateCredentialRequest{
		SpaceId: "1", Name: "my-cred", DisplayName: "D", Type: "t",
		Data: createTestCredentialData(), Scope: &pb.CredentialScope{Type: "space"},
	}
	mockStore.On("Exists", mock.Anything, "1", "my-cred").Return(false, nil)
	mockTypeStore.On("GetByCode", mock.Anything, "t").Return(ct, nil)

	_, err := svc.CreateCredential(context.Background(), req)
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrEncryptionFailed)
}

func TestService_CreateCredential_CreateError(t *testing.T) {
	t.Parallel()
	svc, mockStore, mockTypeStore, _ := newTestService()
	ct := &model.CredentialType{Code: "t", Provider: "p"}
	ct.ID = 1
	req := &pb.CreateCredentialRequest{
		SpaceId: "1", Name: "my-cred", DisplayName: "D", Type: "t",
		Data: createTestCredentialData(), Scope: &pb.CredentialScope{Type: "space"},
	}
	mockStore.On("Exists", mock.Anything, "1", "my-cred").Return(false, nil)
	mockTypeStore.On("GetByCode", mock.Anything, "t").Return(ct, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Credential")).Return(errors.New("e"))

	_, err := svc.CreateCredential(context.Background(), req)
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_CreateCredential_WithRotationAndExpires(t *testing.T) {
	t.Parallel()
	svc, mockStore, mockTypeStore, _ := newTestService()
	ct := &model.CredentialType{Code: "aws-access-key", Provider: "aws"}
	ct.ID = 1
	exp := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	req := &pb.CreateCredentialRequest{
		SpaceId: "1", Name: "my-cred", DisplayName: "D", Type: "aws-access-key",
		Data:  createTestCredentialData(),
		Scope: &pb.CredentialScope{Type: "space"},
		Rotation: &pb.RotationConfig{
			Enabled: true, IntervalDays: 10, NotifyBeforeDays: 1,
		},
		ExpiresAt: timestamppb.New(exp),
	}
	mockStore.On("Exists", mock.Anything, "1", "my-cred").Return(false, nil)
	mockTypeStore.On("GetByCode", mock.Anything, "aws-access-key").Return(ct, nil)
	mockStore.On("Create", mock.Anything, mock.MatchedBy(func(c *model.Credential) bool {
		return c.Rotation.Enabled && c.Rotation.LastRotatedAt != nil && c.Rotation.NextRotationAt != nil &&
			c.ExpiresAt != nil
	})).Return(nil)

	resp, err := svc.CreateCredential(context.Background(), req)
	require.NoError(t, err)
	assert.NotNil(t, resp.Credential.Rotation)
	assert.NotNil(t, resp.Credential.ExpiresAt)
}

func TestService_GetCredential_MissingSpace(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := newTestService()
	_, err := svc.GetCredential(context.Background(), &pb.GetCredentialRequest{CredentialId: "1"})
	assert.Error(t, err)
}

func TestService_GetCredential_InvalidCredentialID(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := newTestService()
	_, err := svc.GetCredential(context.Background(), &pb.GetCredentialRequest{SpaceId: "1", CredentialId: "x"})
	assert.Error(t, err)
}

func TestService_GetCredential_MissingIdentifier(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := newTestService()
	_, err := svc.GetCredential(context.Background(), &pb.GetCredentialRequest{SpaceId: "1"})
	assert.Error(t, err)
}

func TestService_GetCredential_GetByNameNil(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	mockStore.On("GetByName", mock.Anything, "1", "n").Return(nil, nil)
	_, err := svc.GetCredential(context.Background(), &pb.GetCredentialRequest{SpaceId: "1", CredentialName: "n"})
	assert.ErrorIs(t, err, ErrCredentialNotFound)
}

func TestService_GetCredential_GetByNameStoreError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	mockStore.On("GetByName", mock.Anything, "1", "n").Return(nil, errors.New("e"))
	_, err := svc.GetCredential(context.Background(), &pb.GetCredentialRequest{SpaceId: "1", CredentialName: "n"})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_GetCredential_StoreGetError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	mockStore.On("Get", mock.Anything, uint64(1)).Return(nil, errors.New("e"))
	_, err := svc.GetCredential(context.Background(), &pb.GetCredentialRequest{SpaceId: "1", CredentialId: "1"})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_GetCredentialData_DecryptError(t *testing.T) {
	t.Parallel()
	stub := newStubEncryption()
	stub.decErr = errors.New("decrypt failed")
	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsage := new(MockCredentialUsageLogStore)
	svc := NewService(mockStore, mockTypeStore, mockUsage, stub)
	c := &model.Credential{
		SpaceID: "1",
		Name:    "x",
		Type:    "t",
		Status:  StatusActive,
		Data: model.CredentialData{
			Encrypted:       "x",
			EncryptionKeyID: "k",
		},
	}
	c.ID = 5
	mockStore.On("Get", mock.Anything, uint64(5)).Return(c, nil)
	mockUsage.On("Create", mock.Anything, mock.AnythingOfType("*model.CredentialUsageLog")).Return(nil)

	_, err := svc.GetCredentialData(context.Background(), &pb.GetCredentialDataRequest{
		SpaceId: "1", CredentialId: "5", Purpose: "p",
	})
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrEncryptionFailed)
}

func TestService_GetCredentialData_InvalidJSONAfterDecrypt(t *testing.T) {
	t.Parallel()
	enc := crypto.NewSimpleEncryption()
	ct, key, err := enc.Encrypt("not-json-at-all")
	require.NoError(t, err)
	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsage := new(MockCredentialUsageLogStore)
	svc := NewService(mockStore, mockTypeStore, mockUsage, enc)
	c := &model.Credential{
		SpaceID: "1",
		Name:    "x",
		Type:    "t",
		Status:  StatusActive,
		Data: model.CredentialData{
			Encrypted:       ct,
			EncryptionKeyID: key,
		},
	}
	c.ID = 5
	mockStore.On("Get", mock.Anything, uint64(5)).Return(c, nil)

	_, err = svc.GetCredentialData(context.Background(), &pb.GetCredentialDataRequest{
		SpaceId: "1", CredentialId: "5", Purpose: "p",
	})
	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_GetCredentialData_NilUsageStore(t *testing.T) {
	t.Parallel()
	enc := crypto.NewSimpleEncryption()
	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	svc := NewService(mockStore, mockTypeStore, nil, enc)
	c := &model.Credential{SpaceID: "1", Name: "x", Type: "t", Status: StatusDisabled}
	c.ID = 5
	mockStore.On("Get", mock.Anything, uint64(5)).Return(c, nil)

	_, err := svc.GetCredentialData(context.Background(), &pb.GetCredentialDataRequest{
		SpaceId: "1", CredentialId: "5", Purpose: "p",
	})
	assert.ErrorIs(t, err, ErrCredentialDisabled)
}

func TestService_UpdateCredential_UpdateEncryptedData(t *testing.T) {
	t.Parallel()
	enc := crypto.NewSimpleEncryption()
	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsage := new(MockCredentialUsageLogStore)
	svc := NewService(mockStore, mockTypeStore, mockUsage, enc)
	existing := &model.Credential{
		SpaceID: "1",
		Name:    "n",
		Status:  StatusActive,
		Data: model.CredentialData{
			Encrypted:       "e",
			EncryptionKeyID: "k",
		},
	}
	existing.ID = 9
	mockStore.On("Get", mock.Anything, uint64(9)).Return(existing, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(c *model.Credential) bool {
		return c.Data.Encrypted != "e"
	})).Return(nil)

	data, _ := structpb.NewStruct(map[string]interface{}{"a": "b"})
	resp, err := svc.UpdateCredential(context.Background(), &pb.UpdateCredentialRequest{
		SpaceId: "1", CredentialId: "9", Data: data,
	})
	require.NoError(t, err)
	assert.NotNil(t, resp.Credential)
}

func TestService_UpdateCredential_EncryptError(t *testing.T) {
	t.Parallel()
	stub := newStubEncryption()
	stub.encErr = errors.New("fail")
	mockStore := new(MockCredentialStore)
	svc := NewService(mockStore, new(MockCredentialTypeStore), new(MockCredentialUsageLogStore), stub)
	existing := &model.Credential{SpaceID: "1", Name: "n", Status: StatusActive}
	existing.ID = 9
	mockStore.On("Get", mock.Anything, uint64(9)).Return(existing, nil)
	data, _ := structpb.NewStruct(map[string]interface{}{"a": "b"})
	_, err := svc.UpdateCredential(context.Background(), &pb.UpdateCredentialRequest{
		SpaceId: "1", CredentialId: "9", Data: data,
	})
	assert.ErrorIs(t, err, ErrEncryptionFailed)
}

func TestService_UpdateCredential_UpdateError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	existing := &model.Credential{SpaceID: "1", Name: "n", Status: StatusActive}
	existing.ID = 9
	mockStore.On("Get", mock.Anything, uint64(9)).Return(existing, nil)
	mockStore.On("Update", mock.Anything, mock.AnythingOfType("*model.Credential")).Return(errors.New("e"))
	_, err := svc.UpdateCredential(context.Background(), &pb.UpdateCredentialRequest{
		SpaceId: "1", CredentialId: "9", Description: "x",
	})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_DeleteCredential_ValidationAndDeleteError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	assert.Error(t, svc.DeleteCredential(context.Background(), &pb.DeleteCredentialRequest{SpaceId: "1"}))

	existing := &model.Credential{SpaceID: "1", Name: "n", Status: StatusActive}
	existing.ID = 3
	mockStore.On("Get", mock.Anything, uint64(3)).Return(existing, nil)
	mockStore.On("Delete", mock.Anything, uint64(3)).Return(errors.New("e"))
	assert.Error(
		t,
		svc.DeleteCredential(
			context.Background(),
			&pb.DeleteCredentialRequest{SpaceId: "1", CredentialId: "3"},
		),
	)
}

func TestService_ListCredentials_DefaultPaginationAndFilters(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	mockStore.On("ListBySpace", mock.Anything, "1", mock.MatchedBy(func(o *credential.ListOptions) bool {
		return o.Page == 1 && o.PageSize == 20 &&
			o.Filters["type"] == "aws-access-key" &&
			o.Filters["status"] == "active" &&
			o.Filters["provider"] == "aws" &&
			o.Keyword == "kw"
	})).Return([]*model.Credential{}, int64(0), nil)

	_, err := svc.ListCredentials(context.Background(), &pb.ListCredentialsRequest{
		SpaceId: "1", Page: 0, PageSize: 0,
		Type: "aws-access-key", Status: "active", Provider: "aws", Keyword: "kw",
	})
	require.NoError(t, err)
	mockStore.AssertExpectations(t)
}

func TestService_ListCredentials_ListError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	mockStore.On("ListBySpace", mock.Anything, "1", mock.Anything).Return(nil, int64(0), errors.New("e"))
	_, err := svc.ListCredentials(context.Background(), &pb.ListCredentialsRequest{SpaceId: "1"})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_EnableCredential_UpdateStatusError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	existing := &model.Credential{SpaceID: "1", Status: StatusDisabled}
	existing.ID = 2
	mockStore.On("Get", mock.Anything, uint64(2)).Return(existing, nil)
	mockStore.On("UpdateStatus", mock.Anything, uint64(2), StatusActive).Return(errors.New("e"))
	_, err := svc.EnableCredential(context.Background(), &pb.EnableCredentialRequest{SpaceId: "1", CredentialId: "2"})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_DisableCredential_UpdateStatusError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	existing := &model.Credential{SpaceID: "1", Status: StatusActive}
	existing.ID = 2
	mockStore.On("Get", mock.Anything, uint64(2)).Return(existing, nil)
	mockStore.On("UpdateStatus", mock.Anything, uint64(2), StatusDisabled).Return(errors.New("e"))
	_, err := svc.DisableCredential(context.Background(), &pb.DisableCredentialRequest{SpaceId: "1", CredentialId: "2"})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_VerifyCredential_DecryptFails(t *testing.T) {
	t.Parallel()
	stub := newStubEncryption()
	stub.decErr = errors.New("bad")
	mockStore := new(MockCredentialStore)
	mockUsage := new(MockCredentialUsageLogStore)
	svc := NewService(mockStore, new(MockCredentialTypeStore), mockUsage, stub)
	c := &model.Credential{
		SpaceID: "1",
		Status:  StatusActive,
		Data: model.CredentialData{
			Encrypted:       "x",
			EncryptionKeyID: "k",
		},
	}
	c.ID = 1
	mockStore.On("Get", mock.Anything, uint64(1)).Return(c, nil)
	mockUsage.On("Create", mock.Anything, mock.AnythingOfType("*model.CredentialUsageLog")).Return(nil)

	resp, err := svc.VerifyCredential(context.Background(), &pb.VerifyCredentialRequest{SpaceId: "1", CredentialId: "1"})
	require.NoError(t, err)
	assert.False(t, resp.Valid)
}

func TestService_ListCredentialTypes_ListError(t *testing.T) {
	t.Parallel()
	svc, _, mockTypeStore, _ := newTestService()
	mockTypeStore.On("List", mock.Anything, mock.Anything).Return(nil, int64(0), errors.New("e"))
	_, err := svc.ListCredentialTypes(context.Background(), &pb.ListCredentialTypesRequest{})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_GetCredentialType_EmptyCode(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := newTestService()
	_, err := svc.GetCredentialType(context.Background(), &pb.GetCredentialTypeRequest{})
	assert.Error(t, err)
}

func TestService_GetCredentialType_StoreError(t *testing.T) {
	t.Parallel()
	svc, _, mockTypeStore, _ := newTestService()
	mockTypeStore.On("GetByCode", mock.Anything, "c").Return(nil, errors.New("e"))
	_, err := svc.GetCredentialType(context.Background(), &pb.GetCredentialTypeRequest{TypeCode: "c"})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_UpdateRotationConfig_DisabledClearsNext(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	next := time.Now().Add(48 * time.Hour)
	existing := &model.Credential{
		SpaceID: "1", Status: StatusActive,
		Rotation: model.CredentialRotation{Enabled: true, IntervalDays: 30, NextRotationAt: &next},
	}
	existing.ID = 4
	mockStore.On("Get", mock.Anything, uint64(4)).Return(existing, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(c *model.Credential) bool {
		return !c.Rotation.Enabled && c.Rotation.NextRotationAt == nil
	})).Return(nil)

	_, err := svc.UpdateRotationConfig(context.Background(), &pb.UpdateRotationConfigRequest{
		SpaceId: "1", CredentialId: "4",
		Rotation: &pb.RotationConfig{Enabled: false},
	})
	require.NoError(t, err)
}

func TestService_UpdateRotationConfig_FromLastRotatedAt(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	last := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	existing := &model.Credential{SpaceID: "1", Status: StatusActive}
	existing.ID = 4
	mockStore.On("Get", mock.Anything, uint64(4)).Return(existing, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(c *model.Credential) bool {
		if c.Rotation.NextRotationAt == nil {
			return false
		}
		want := last.AddDate(0, 0, 5)
		return c.Rotation.NextRotationAt.Equal(want)
	})).Return(nil)

	_, err := svc.UpdateRotationConfig(context.Background(), &pb.UpdateRotationConfigRequest{
		SpaceId: "1", CredentialId: "4",
		Rotation: &pb.RotationConfig{
			Enabled: true, IntervalDays: 5, NotifyBeforeDays: 1,
			LastRotatedAt: timestamppb.New(last),
		},
	})
	require.NoError(t, err)
}

func TestService_UpdateRotationConfig_UpdateError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	existing := &model.Credential{SpaceID: "1", Status: StatusActive}
	existing.ID = 4
	mockStore.On("Get", mock.Anything, uint64(4)).Return(existing, nil)
	mockStore.On("Update", mock.Anything, mock.AnythingOfType("*model.Credential")).Return(errors.New("e"))
	_, err := svc.UpdateRotationConfig(context.Background(), &pb.UpdateRotationConfigRequest{
		SpaceId: "1", CredentialId: "4",
		Rotation: &pb.RotationConfig{Enabled: true, IntervalDays: 10, NotifyBeforeDays: 1},
	})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_UpdateRotationConfig_InvalidRotation(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := newTestService()
	_, err := svc.UpdateRotationConfig(context.Background(), &pb.UpdateRotationConfigRequest{
		SpaceId: "1", CredentialId: "4",
		Rotation: &pb.RotationConfig{Enabled: true, IntervalDays: 0},
	})
	assert.Error(t, err)
}

func TestService_RecordRotation_WithNewData(t *testing.T) {
	t.Parallel()
	enc := crypto.NewSimpleEncryption()
	mockStore := new(MockCredentialStore)
	svc := NewService(mockStore, new(MockCredentialTypeStore), new(MockCredentialUsageLogStore), enc)
	existing := &model.Credential{
		SpaceID: "1", Status: StatusActive,
		Rotation: model.CredentialRotation{Enabled: true, IntervalDays: 7},
	}
	existing.ID = 8
	mockStore.On("Get", mock.Anything, uint64(8)).Return(existing, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(c *model.Credential) bool {
		return c.Data.Encrypted != "" && c.Rotation.LastRotatedAt != nil
	})).Return(nil)
	data, _ := structpb.NewStruct(map[string]interface{}{"k": "v"})

	_, err := svc.RecordRotation(context.Background(), &pb.RecordRotationRequest{
		SpaceId: "1", CredentialId: "8", NewData: data,
	})
	require.NoError(t, err)
}

func TestService_RecordRotation_EncryptError(t *testing.T) {
	t.Parallel()
	stub := newStubEncryption()
	stub.encErr = errors.New("e")
	mockStore := new(MockCredentialStore)
	svc := NewService(mockStore, new(MockCredentialTypeStore), new(MockCredentialUsageLogStore), stub)
	existing := &model.Credential{SpaceID: "1", Status: StatusActive}
	existing.ID = 8
	mockStore.On("Get", mock.Anything, uint64(8)).Return(existing, nil)
	data, _ := structpb.NewStruct(map[string]interface{}{"k": "v"})
	_, err := svc.RecordRotation(context.Background(), &pb.RecordRotationRequest{
		SpaceId: "1", CredentialId: "8", NewData: data,
	})
	assert.ErrorIs(t, err, ErrEncryptionFailed)
}

func TestService_RecordRotation_UpdateError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	existing := &model.Credential{SpaceID: "1", Status: StatusActive}
	existing.ID = 8
	mockStore.On("Get", mock.Anything, uint64(8)).Return(existing, nil)
	mockStore.On("Update", mock.Anything, mock.AnythingOfType("*model.Credential")).Return(errors.New("e"))
	_, err := svc.RecordRotation(context.Background(), &pb.RecordRotationRequest{SpaceId: "1", CredentialId: "8"})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_ListPendingRotations_DaysAheadFilter(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	soon := time.Now().Add(2 * time.Hour)
	later := time.Now().Add(200 * time.Hour)
	c1 := &model.Credential{SpaceID: "1", Name: "a", Rotation: model.CredentialRotation{NextRotationAt: &soon}}
	c2 := &model.Credential{SpaceID: "1", Name: "b", Rotation: model.CredentialRotation{NextRotationAt: &later}}
	c1.ID = 1
	c2.ID = 2
	mockStore.On("ListPendingRotation", mock.Anything, "s1", mock.Anything).
		Return([]*model.Credential{c1, c2}, int64(2), nil)

	resp, err := svc.ListPendingRotations(context.Background(), &pb.ListPendingRotationsRequest{
		SpaceId: "s1", DaysAhead: 7, Page: 1, PageSize: 20,
	})
	require.NoError(t, err)
	assert.Len(t, resp.Credentials, 1)
	assert.Equal(t, "a", resp.Credentials[0].Name)
}

func TestService_ListPendingRotations_StoreError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, _ := newTestService()
	mockStore.On("ListPendingRotation", mock.Anything, "", mock.Anything).Return(nil, int64(0), errors.New("e"))
	_, err := svc.ListPendingRotations(context.Background(), &pb.ListPendingRotationsRequest{})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_RecordUsage_UsageStoreError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, mockUsage := newTestService()
	c := &model.Credential{SpaceID: "1"}
	c.ID = 10
	mockStore.On("Get", mock.Anything, uint64(10)).Return(c, nil)
	mockUsage.On("Create", mock.Anything, mock.AnythingOfType("*model.CredentialUsageLog")).Return(errors.New("e"))
	err := svc.RecordUsage(context.Background(), &pb.RecordUsageRequest{
		CredentialId: "10", SpaceId: "1", UserId: "u", Action: "read", Result: "success",
	})
	assert.ErrorIs(t, err, ErrInternalError)
}

func TestService_ListUsageLogs_WithoutCredentialId(t *testing.T) {
	t.Parallel()
	svc, _, _, mockUsage := newTestService()
	logs := []*model.CredentialUsageLog{{UserID: "u", Action: "read"}}
	logs[0].ID = 1
	mockUsage.On("List", mock.Anything, mock.AnythingOfType("*credential.ListOptions")).Return(logs, int64(1), nil)

	resp, err := svc.ListUsageLogs(context.Background(), &pb.ListUsageLogsRequest{SpaceId: "1", Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.Len(t, resp.Logs, 1)
}

func TestService_ListUsageLogs_WithFilters(t *testing.T) {
	t.Parallel()
	svc, _, _, mockUsage := newTestService()
	mockUsage.On("List", mock.Anything, mock.MatchedBy(func(o *credential.ListOptions) bool {
		return o.Filters["action"] == "read" && o.Filters["result"] == "success" && o.Filters["user_id"] == "u1"
	})).Return([]*model.CredentialUsageLog{}, int64(0), nil)

	_, err := svc.ListUsageLogs(context.Background(), &pb.ListUsageLogsRequest{
		SpaceId: "1", Action: "read", Result: "success", UserId: "u1",
	})
	require.NoError(t, err)
}

func TestService_ListUsageLogs_InvalidCredentialID(t *testing.T) {
	t.Parallel()
	svc, _, _, _ := newTestService()
	_, err := svc.ListUsageLogs(context.Background(), &pb.ListUsageLogsRequest{
		SpaceId: "1", CredentialId: "bad",
	})
	assert.Error(t, err)
}

func TestService_ListUsageLogs_ListError(t *testing.T) {
	t.Parallel()
	svc, mockStore, _, mockUsage := newTestService()
	c := &model.Credential{SpaceID: "1"}
	c.ID = 1
	mockStore.On("Get", mock.Anything, uint64(1)).Return(c, nil)
	mockUsage.On("ListByCredential", mock.Anything, uint64(1), mock.Anything).Return(nil, int64(0), errors.New("e"))
	_, err := svc.ListUsageLogs(context.Background(), &pb.ListUsageLogsRequest{SpaceId: "1", CredentialId: "1"})
	assert.ErrorIs(t, err, ErrInternalError)
}
