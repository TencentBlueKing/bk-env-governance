// Package credential provides package functionality.
package credential

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// newTestHandler creates a Handler with mocked dependencies for testing.
func newTestHandler() (*Handler, *MockCredentialStore, *MockCredentialTypeStore, *MockCredentialUsageLogStore) {
	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsageStore := new(MockCredentialUsageLogStore)
	encryption := crypto.NewSimpleEncryption()
	h := NewHandler(mockStore, mockTypeStore, mockUsageStore, encryption)
	return h, mockStore, mockTypeStore, mockUsageStore
}

func createTestCredentialDataForHandler() *structpb.Struct {
	data, _ := structpb.NewStruct(map[string]interface{}{
		"access_key": "AKIAIOSFODNN7EXAMPLE",
		"secret_key": "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	})
	return data
}

// ==================== CheckCredentialDeletable ====================

func TestHandler_CheckCredentialDeletable_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

	existingCred := &model.Credential{SpaceID: "1", Name: "test-cred", Status: StatusActive}
	existingCred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)

	req := &pb.CheckCredentialDeletableRequest{SpaceId: "1", CredentialId: "123"}
	rsp := &pb.CheckCredentialDeletableResponse{}

	err := h.CheckCredentialDeletable(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.True(t, rsp.Deletable)
	mockStore.AssertExpectations(t)
}

func TestHandler_CheckCredentialDeletable_NotFound(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

	mockStore.On("Get", mock.Anything, uint64(999)).Return(nil, nil)

	req := &pb.CheckCredentialDeletableRequest{SpaceId: "1", CredentialId: "999"}
	rsp := &pb.CheckCredentialDeletableResponse{}

	err := h.CheckCredentialDeletable(context.Background(), req, rsp)

	assert.Error(t, err)
	assert.ErrorIs(t, err, ErrCredentialNotFound)
	mockStore.AssertExpectations(t)
}

// ==================== CreateCredential ====================

func TestHandler_CreateCredential_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, mockTypeStore, _ := newTestHandler()

	credType := &model.CredentialType{Code: "aws-access-key", Name: "AWS Access Key", Provider: "aws"}
	credType.ID = 1

	req := &pb.CreateCredentialRequest{
		SpaceId:     "1",
		Name:        "my-aws-credential",
		DisplayName: "My AWS Credential",
		Type:        "aws-access-key",
		Data:        createTestCredentialDataForHandler(),
		Scope:       &pb.CredentialScope{Type: "space"},
	}
	rsp := &pb.CreateCredentialResponse{}

	mockStore.On("Exists", mock.Anything, "1", "my-aws-credential").Return(false, nil)
	mockTypeStore.On("GetByCode", mock.Anything, "aws-access-key").Return(credType, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Credential")).Return(nil)

	err := h.CreateCredential(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.NotNil(t, rsp.Credential)
	assert.Equal(t, "my-aws-credential", rsp.Credential.Name)
	mockStore.AssertExpectations(t)
	mockTypeStore.AssertExpectations(t)
}

// ==================== DeleteCredential ====================

func TestHandler_DeleteCredential_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

	existingCred := &model.Credential{SpaceID: "1", Name: "test-cred", Status: StatusActive}
	existingCred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("Delete", mock.Anything, uint64(123)).Return(nil)

	req := &pb.DeleteCredentialRequest{SpaceId: "1", CredentialId: "123"}
	rsp := &emptypb.Empty{}

	err := h.DeleteCredential(context.Background(), req, rsp)

	require.NoError(t, err)
	mockStore.AssertExpectations(t)
}

// ==================== DisableCredential ====================

func TestHandler_DisableCredential_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

	existingCred := &model.Credential{SpaceID: "1", Name: "active-cred", Status: StatusActive}
	existingCred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("UpdateStatus", mock.Anything, uint64(123), StatusDisabled).Return(nil)

	req := &pb.DisableCredentialRequest{SpaceId: "1", CredentialId: "123"}
	rsp := &pb.DisableCredentialResponse{}

	err := h.DisableCredential(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.Equal(t, "disabled", rsp.Credential.Status)
	mockStore.AssertExpectations(t)
}

// ==================== EnableCredential ====================

func TestHandler_EnableCredential_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

	existingCred := &model.Credential{SpaceID: "1", Name: "disabled-cred", Status: StatusDisabled}
	existingCred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("UpdateStatus", mock.Anything, uint64(123), StatusActive).Return(nil)

	req := &pb.EnableCredentialRequest{SpaceId: "1", CredentialId: "123"}
	rsp := &pb.EnableCredentialResponse{}

	err := h.EnableCredential(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.Equal(t, "active", rsp.Credential.Status)
	mockStore.AssertExpectations(t)
}

// ==================== GetCredential ====================

func TestHandler_GetCredential_ByID(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

	existingCred := &model.Credential{SpaceID: "1", Name: "test-cred", Type: "aws-access-key", Status: StatusActive}
	existingCred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)

	req := &pb.GetCredentialRequest{SpaceId: "1", CredentialId: "123"}
	rsp := &pb.GetCredentialResponse{}

	err := h.GetCredential(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.Equal(t, "test-cred", rsp.Credential.Name)
	mockStore.AssertExpectations(t)
}

// ==================== GetCredentialData ====================

func TestHandler_GetCredentialData_Success(t *testing.T) {
	t.Parallel()

	encryption := crypto.NewSimpleEncryption()
	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsageStore := new(MockCredentialUsageLogStore)
	h := NewHandler(mockStore, mockTypeStore, mockUsageStore, encryption)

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

	req := &pb.GetCredentialDataRequest{SpaceId: "1", CredentialId: "123", Purpose: "Deployment"}
	rsp := &pb.GetCredentialDataResponse{}

	err := h.GetCredentialData(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.Equal(t, "aws-access-key", rsp.Type)
	mockStore.AssertExpectations(t)
}

// ==================== GetCredentialType ====================

func TestHandler_GetCredentialType_Success(t *testing.T) {
	t.Parallel()

	h, _, mockTypeStore, _ := newTestHandler()

	credType := &model.CredentialType{Code: "aws-access-key", Name: "AWS Access Key", Provider: "aws"}
	credType.ID = 1
	mockTypeStore.On("GetByCode", mock.Anything, "aws-access-key").Return(credType, nil)

	req := &pb.GetCredentialTypeRequest{TypeCode: "aws-access-key"}
	rsp := &pb.GetCredentialTypeResponse{}

	err := h.GetCredentialType(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.Equal(t, "aws-access-key", rsp.Type.Code)
	mockTypeStore.AssertExpectations(t)
}

// ==================== ListCredentialReferences ====================

func TestHandler_ListCredentialReferences_Success(t *testing.T) {
	t.Parallel()

	h, _, _, _ := newTestHandler()

	// ListCredentialReferences returns empty list without store calls (stub implementation)
	req := &pb.ListCredentialReferencesRequest{SpaceId: "1", CredentialId: "123"}
	rsp := &pb.ListCredentialReferencesResponse{}

	err := h.ListCredentialReferences(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.NotNil(t, rsp.References)
	assert.Len(t, rsp.References, 0)
}

// ==================== ListCredentialTypes ====================

func TestHandler_ListCredentialTypes_Success(t *testing.T) {
	t.Parallel()

	h, _, mockTypeStore, _ := newTestHandler()

	type1 := &model.CredentialType{Code: "aws-access-key", Name: "AWS Access Key", Provider: "aws"}
	type2 := &model.CredentialType{Code: "ssh-key", Name: "SSH Key", Provider: "generic"}
	type1.ID = 1
	type2.ID = 2
	types := []*model.CredentialType{type1, type2}

	mockTypeStore.On("List", mock.Anything, mock.Anything).Return(types, int64(2), nil)

	req := &pb.ListCredentialTypesRequest{}
	rsp := &pb.ListCredentialTypesResponse{}

	err := h.ListCredentialTypes(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.Len(t, rsp.Types, 2)
	mockTypeStore.AssertExpectations(t)
}

// ==================== ListCredentials ====================

func TestHandler_ListCredentials_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

	cred1 := &model.Credential{SpaceID: "1", Name: "cred1", Type: "aws-access-key", Status: StatusActive}
	cred2 := &model.Credential{SpaceID: "1", Name: "cred2", Type: "ssh-key", Status: StatusActive}
	cred1.ID = 1
	cred2.ID = 2
	credentials := []*model.Credential{cred1, cred2}

	mockStore.On("ListBySpace", mock.Anything, "1", mock.AnythingOfType("*credential.ListOptions")).
		Return(credentials, int64(2), nil)

	req := &pb.ListCredentialsRequest{SpaceId: "1", Page: 1, PageSize: 20}
	rsp := &pb.ListCredentialsResponse{}

	err := h.ListCredentials(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.Len(t, rsp.Credentials, 2)
	assert.Equal(t, int32(2), rsp.Total)
	mockStore.AssertExpectations(t)
}

// ==================== ListPendingRotations ====================

func TestHandler_ListPendingRotations_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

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

	req := &pb.ListPendingRotationsRequest{Page: 1, PageSize: 20}
	rsp := &pb.ListPendingRotationsResponse{}

	err := h.ListPendingRotations(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.Len(t, rsp.Credentials, 1)
	mockStore.AssertExpectations(t)
}

// ==================== ListUsageLogs ====================

func TestHandler_ListUsageLogs_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, mockUsageStore := newTestHandler()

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

	req := &pb.ListUsageLogsRequest{SpaceId: "1", CredentialId: "123", Page: 1, PageSize: 20}
	rsp := &pb.ListUsageLogsResponse{}

	err := h.ListUsageLogs(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.Len(t, rsp.Logs, 2)
	assert.Equal(t, int32(2), rsp.Total)
	mockStore.AssertExpectations(t)
	mockUsageStore.AssertExpectations(t)
}

// ==================== RecordRotation ====================

func TestHandler_RecordRotation_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

	existingCred := &model.Credential{SpaceID: "1", Name: "test-cred", Status: StatusActive}
	existingCred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("Update", mock.Anything, mock.AnythingOfType("*model.Credential")).Return(nil)

	req := &pb.RecordRotationRequest{SpaceId: "1", CredentialId: "123"}
	rsp := &pb.RecordRotationResponse{}

	err := h.RecordRotation(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.NotNil(t, rsp.Credential)
	mockStore.AssertExpectations(t)
}

// ==================== RecordUsage ====================

func TestHandler_RecordUsage_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, mockUsageStore := newTestHandler()

	cred := &model.Credential{SpaceID: "1"}
	cred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(cred, nil)
	mockUsageStore.On("Create", mock.Anything, mock.AnythingOfType("*model.CredentialUsageLog")).Return(nil)

	req := &pb.RecordUsageRequest{
		CredentialId: "123",
		SpaceId:      "1",
		UserId:       "user-001",
		Action:       "read",
		ResourceType: "component",
		ResourceId:   "comp-123",
		Result:       "success",
	}
	rsp := &emptypb.Empty{}

	err := h.RecordUsage(context.Background(), req, rsp)

	require.NoError(t, err)
	mockStore.AssertExpectations(t)
	mockUsageStore.AssertExpectations(t)
}

// ==================== UpdateCredential ====================

func TestHandler_UpdateCredential_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

	existingCred := &model.Credential{
		SpaceID:     "1",
		Name:        "test-cred",
		DisplayName: "Test Credential",
		Description: "Original",
		Type:        "aws-access-key",
		Status:      StatusActive,
	}
	existingCred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(c *model.Credential) bool {
		return c.Description == "Updated"
	})).Return(nil)

	req := &pb.UpdateCredentialRequest{SpaceId: "1", CredentialId: "123", Description: "Updated"}
	rsp := &pb.UpdateCredentialResponse{}

	err := h.UpdateCredential(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.NotNil(t, rsp.Credential)
	mockStore.AssertExpectations(t)
}

// ==================== UpdateRotationConfig ====================

func TestHandler_UpdateRotationConfig_Success(t *testing.T) {
	t.Parallel()

	h, mockStore, _, _ := newTestHandler()

	existingCred := &model.Credential{SpaceID: "1", Name: "test-cred", Status: StatusActive}
	existingCred.ID = 123
	mockStore.On("Get", mock.Anything, uint64(123)).Return(existingCred, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(c *model.Credential) bool {
		return c.Rotation.Enabled && c.Rotation.IntervalDays == 30
	})).Return(nil)

	req := &pb.UpdateRotationConfigRequest{
		SpaceId:      "1",
		CredentialId: "123",
		Rotation:     &pb.RotationConfig{Enabled: true, IntervalDays: 30, NotifyBeforeDays: 7},
	}
	rsp := &pb.UpdateRotationConfigResponse{}

	err := h.UpdateRotationConfig(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.True(t, rsp.Credential.Rotation.Enabled)
	mockStore.AssertExpectations(t)
}

// ==================== VerifyCredential ====================

func TestHandler_VerifyCredential_Success(t *testing.T) {
	t.Parallel()

	encryption := crypto.NewSimpleEncryption()
	mockStore := new(MockCredentialStore)
	mockTypeStore := new(MockCredentialTypeStore)
	mockUsageStore := new(MockCredentialUsageLogStore)
	h := NewHandler(mockStore, mockTypeStore, mockUsageStore, encryption)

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

	req := &pb.VerifyCredentialRequest{SpaceId: "1", CredentialId: "123"}
	rsp := &pb.VerifyCredentialResponse{}

	err := h.VerifyCredential(context.Background(), req, rsp)

	require.NoError(t, err)
	assert.True(t, rsp.Valid)
	mockStore.AssertExpectations(t)
}

// ==================== Handler 错误透传（覆盖 return err 分支） ====================

func TestHandler_CreateCredential_ValidationError(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.CreateCredentialRequest{SpaceId: "1", Name: "", DisplayName: "D", Type: "t"}
	rsp := &pb.CreateCredentialResponse{}
	assert.Error(t, h.CreateCredential(context.Background(), req, rsp))
}

func TestHandler_GetCredential_ValidationError(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.GetCredentialRequest{CredentialId: "1"}
	rsp := &pb.GetCredentialResponse{}
	assert.Error(t, h.GetCredential(context.Background(), req, rsp))
}

func TestHandler_GetCredentialData_ValidationError(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.GetCredentialDataRequest{SpaceId: "1", CredentialId: "1"}
	rsp := &pb.GetCredentialDataResponse{}
	assert.Error(t, h.GetCredentialData(context.Background(), req, rsp))
}

func TestHandler_GetCredentialType_ValidationError(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.GetCredentialTypeRequest{}
	rsp := &pb.GetCredentialTypeResponse{}
	assert.Error(t, h.GetCredentialType(context.Background(), req, rsp))
}

func TestHandler_ListCredentials_ValidationError(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.ListCredentialsRequest{}
	rsp := &pb.ListCredentialsResponse{}
	assert.Error(t, h.ListCredentials(context.Background(), req, rsp))
}

func TestHandler_CheckCredentialDeletable_ValidationError(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.CheckCredentialDeletableRequest{SpaceId: "1"}
	rsp := &pb.CheckCredentialDeletableResponse{}
	assert.Error(t, h.CheckCredentialDeletable(context.Background(), req, rsp))
}

func TestHandler_DisableCredential_InvalidID(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.DisableCredentialRequest{SpaceId: "1", CredentialId: "bad"}
	rsp := &pb.DisableCredentialResponse{}
	assert.Error(t, h.DisableCredential(context.Background(), req, rsp))
}

func TestHandler_EnableCredential_InvalidID(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.EnableCredentialRequest{SpaceId: "1", CredentialId: "bad"}
	rsp := &pb.EnableCredentialResponse{}
	assert.Error(t, h.EnableCredential(context.Background(), req, rsp))
}

func TestHandler_UpdateCredential_InvalidID(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.UpdateCredentialRequest{SpaceId: "1", CredentialId: "bad"}
	rsp := &pb.UpdateCredentialResponse{}
	assert.Error(t, h.UpdateCredential(context.Background(), req, rsp))
}

func TestHandler_UpdateRotationConfig_InvalidRotation(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.UpdateRotationConfigRequest{
		SpaceId: "1", CredentialId: "1",
		Rotation: &pb.RotationConfig{Enabled: true, IntervalDays: 0},
	}
	rsp := &pb.UpdateRotationConfigResponse{}
	assert.Error(t, h.UpdateRotationConfig(context.Background(), req, rsp))
}

func TestHandler_RecordRotation_InvalidID(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.RecordRotationRequest{SpaceId: "1", CredentialId: "bad"}
	rsp := &pb.RecordRotationResponse{}
	assert.Error(t, h.RecordRotation(context.Background(), req, rsp))
}

func TestHandler_VerifyCredential_InvalidID(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.VerifyCredentialRequest{SpaceId: "1", CredentialId: "bad"}
	rsp := &pb.VerifyCredentialResponse{}
	assert.Error(t, h.VerifyCredential(context.Background(), req, rsp))
}

func TestHandler_DeleteCredential_ValidationError(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.DeleteCredentialRequest{SpaceId: "1"}
	rsp := &emptypb.Empty{}
	assert.Error(t, h.DeleteCredential(context.Background(), req, rsp))
}

func TestHandler_ListCredentialReferences_ValidationError(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.ListCredentialReferencesRequest{SpaceId: "1"}
	rsp := &pb.ListCredentialReferencesResponse{}
	assert.Error(t, h.ListCredentialReferences(context.Background(), req, rsp))
}

func TestHandler_ListCredentialTypes_ServiceError(t *testing.T) {
	t.Parallel()
	h, _, mockTypeStore, _ := newTestHandler()
	mockTypeStore.On("List", mock.Anything, mock.Anything).Return(nil, int64(0), assert.AnError)
	req := &pb.ListCredentialTypesRequest{}
	rsp := &pb.ListCredentialTypesResponse{}
	assert.Error(t, h.ListCredentialTypes(context.Background(), req, rsp))
	mockTypeStore.AssertExpectations(t)
}

func TestHandler_ListPendingRotations_ServiceError(t *testing.T) {
	t.Parallel()
	h, mockStore, _, _ := newTestHandler()
	mockStore.On("ListPendingRotation", mock.Anything, "", mock.Anything).Return(nil, int64(0), assert.AnError)
	req := &pb.ListPendingRotationsRequest{}
	rsp := &pb.ListPendingRotationsResponse{}
	assert.Error(t, h.ListPendingRotations(context.Background(), req, rsp))
	mockStore.AssertExpectations(t)
}

func TestHandler_ListUsageLogs_ValidationError(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.ListUsageLogsRequest{}
	rsp := &pb.ListUsageLogsResponse{}
	assert.Error(t, h.ListUsageLogs(context.Background(), req, rsp))
}

func TestHandler_RecordUsage_ValidationError(t *testing.T) {
	t.Parallel()
	h, _, _, _ := newTestHandler()
	req := &pb.RecordUsageRequest{SpaceId: "1", UserId: "u", Action: "read", Result: "success"}
	rsp := &emptypb.Empty{}
	assert.Error(t, h.RecordUsage(context.Background(), req, rsp))
}
