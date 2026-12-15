// Package credential provides credential management service.
package credential

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/credential"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// Status constants define credential lifecycle states.
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
	StatusExpired  = "expired"
)

// Service provides credential business logic.
type Service struct {
	store      credential.CredentialStore
	typeStore  credential.CredentialTypeStore
	usageStore credential.CredentialUsageLogStore
	encryption crypto.EncryptionService
}

// NewService creates a new credential service.
func NewService(
	store credential.CredentialStore,
	typeStore credential.CredentialTypeStore,
	usageStore credential.CredentialUsageLogStore,
	encryption crypto.EncryptionService,
) *Service {
	return &Service{
		store:      store,
		typeStore:  typeStore,
		usageStore: usageStore,
		encryption: encryption,
	}
}

// getCredentialByIDAndSpace 按 ID 获取凭证并校验属于指定空间，不匹配或不存在返回 ErrCredentialNotFound。
func (s *Service) getCredentialByIDAndSpace(
	ctx context.Context,
	credID uint64,
	spaceID string,
) (*model.Credential, error) {
	cred, err := s.store.Get(ctx, credID)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if cred == nil || cred.SpaceID != spaceID {
		return nil, ErrCredentialNotFound
	}
	return cred, nil
}

// CreateCredential creates a new credential.
func (s *Service) CreateCredential(
	ctx context.Context,
	req *pb.CreateCredentialRequest,
) (*pb.CreateCredentialResponse, error) {
	// Validate request
	if err := ValidateCreateRequest(req); err != nil {
		return nil, err
	}

	spaceID := req.SpaceId

	// Check if name already exists
	exists, err := s.store.Exists(ctx, spaceID, req.Name)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if exists {
		return nil, ErrCredentialNameExists
	}

	// Verify credential type exists
	credType, err := s.typeStore.GetByCode(ctx, req.Type)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if credType == nil {
		return nil, ErrCredentialTypeNotFound
	}

	// rainbow 凭证只允许空间下唯一。
	// WARNING: 应用层 check-then-act，未使用 DB 唯一约束；并发 Create 仍可能出现多条 active 记录。
	if req.Type == model.CredTypeRainbow {
		if err := s.validateActiveUniqueness(ctx, spaceID, model.CredTypeRainbow, 0); err != nil {
			return nil, err
		}
	}

	// Encrypt credential data
	dataJSON, err := json.Marshal(StructToMap(req.Data))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDataFormatError, err)
	}

	encryptedData, keyID, err := s.encryption.Encrypt(string(dataJSON))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	// Create credential model
	cred := &model.Credential{
		SpaceID:     spaceID,
		Name:        req.Name,
		DisplayName: req.DisplayName,
		Description: req.Description,
		Type:        req.Type,
		Provider:    credType.Provider,
		Status:      StatusActive,
		Data: model.CredentialData{
			Encrypted:       encryptedData,
			EncryptionKeyID: keyID,
			Algorithm:       s.encryption.Algorithm(),
		},
		Scope:    ConvertScopeFromProto(req.Scope),
		Rotation: ConvertRotationFromProto(req.Rotation),
		Labels:   req.Labels,
	}

	// Set expiration
	if req.ExpiresAt != nil {
		t := req.ExpiresAt.AsTime()
		cred.ExpiresAt = &t
	}

	// Calculate next rotation date
	if cred.Rotation.Enabled && cred.Rotation.IntervalDays > 0 {
		now := time.Now()
		cred.Rotation.LastRotatedAt = &now
		nextRotation := now.AddDate(0, 0, cred.Rotation.IntervalDays)
		cred.Rotation.NextRotationAt = &nextRotation
	}

	// Set audit fields
	cred.CreatedBy = auth.GetOperator(ctx)
	cred.UpdatedBy = auth.GetOperator(ctx)

	// Create credential
	if err := s.store.Create(ctx, cred); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	return &pb.CreateCredentialResponse{
		Credential: ConvertModelToProto(cred),
	}, nil
}

// GetCredential retrieves a credential by ID or name.
func (s *Service) GetCredential(
	ctx context.Context,
	req *pb.GetCredentialRequest,
) (*pb.GetCredentialResponse, error) {
	if req.SpaceId == "" {
		return nil, fmt.Errorf("%w: space_id is required", ErrValidationFailed)
	}

	spaceID := req.SpaceId

	var cred *model.Credential
	var err error

	if req.CredentialId != "" {
		id, parseErr := ParseID(req.CredentialId)
		if parseErr != nil {
			return nil, fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
		}
		cred, err = s.getCredentialByIDAndSpace(ctx, id, spaceID)
		if err != nil {
			return nil, err
		}
	} else if req.CredentialName != "" {
		cred, err = s.store.GetByName(ctx, spaceID, req.CredentialName)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
		}
	} else {
		return nil, fmt.Errorf("%w: must provide credential_id or credential_name", ErrValidationFailed)
	}

	if cred == nil {
		return nil, ErrCredentialNotFound
	}

	return &pb.GetCredentialResponse{
		Credential: ConvertModelToProto(cred),
	}, nil
}

// GetCredentialData retrieves the decrypted credential data.
func (s *Service) GetCredentialData(
	ctx context.Context,
	req *pb.GetCredentialDataRequest,
) (*pb.GetCredentialDataResponse, error) {
	if err := ValidateGetDataRequest(req); err != nil {
		return nil, err
	}

	credID, err := ParseID(req.CredentialId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
	}
	spaceID := req.SpaceId

	cred, err := s.getCredentialByIDAndSpace(ctx, credID, spaceID)
	if err != nil {
		return nil, err
	}

	// Check status
	if cred.Status == StatusDisabled {
		s.recordUsage(ctx, cred, req.Purpose, req.ResourceType, req.ResourceId, "denied", "凭证已禁用")
		return nil, ErrCredentialDisabled
	}
	if cred.IsExpired() {
		s.recordUsage(ctx, cred, req.Purpose, req.ResourceType, req.ResourceId, "denied", "凭证已过期")
		return nil, ErrCredentialExpired
	}

	// Decrypt data
	decrypted, err := s.encryption.Decrypt(cred.Data.Encrypted, cred.Data.EncryptionKeyID)
	if err != nil {
		s.recordUsage(ctx, cred, req.Purpose, req.ResourceType, req.ResourceId, "failed", "解密失败")
		return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
	}

	var data map[string]interface{}
	if err := json.Unmarshal([]byte(decrypted), &data); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	_ = s.store.UpdateLastUsed(ctx, credID)

	// Record usage
	s.recordUsage(ctx, cred, req.Purpose, req.ResourceType, req.ResourceId, "success", "")

	return &pb.GetCredentialDataResponse{
		CredentialId: req.CredentialId,
		Type:         cred.Type,
		Data:         MapToStruct(data),
	}, nil
}

// UpdateCredential updates an existing credential.
func (s *Service) UpdateCredential(
	ctx context.Context,
	req *pb.UpdateCredentialRequest,
) (*pb.UpdateCredentialResponse, error) {
	if err := ValidateUpdateRequest(req); err != nil {
		return nil, err
	}

	credID, err := ParseID(req.CredentialId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
	}
	spaceID := req.SpaceId

	cred, err := s.getCredentialByIDAndSpace(ctx, credID, spaceID)
	if err != nil {
		return nil, err
	}

	// Update fields
	if req.DisplayName != "" {
		cred.DisplayName = req.DisplayName
	}
	if req.Description != "" {
		cred.Description = req.Description
	}
	if req.Scope != nil {
		cred.Scope = ConvertScopeFromProto(req.Scope)
	}
	if req.Labels != nil {
		cred.Labels = req.Labels
	}
	if req.ExpiresAt != nil {
		t := req.ExpiresAt.AsTime()
		cred.ExpiresAt = &t
	}

	// Update credential data if provided
	if req.Data != nil && len(req.Data.Fields) > 0 {
		dataJSON, err := json.Marshal(StructToMap(req.Data))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrDataFormatError, err)
		}

		encryptedData, keyID, err := s.encryption.Encrypt(string(dataJSON))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
		}

		cred.Data.Encrypted = encryptedData
		cred.Data.EncryptionKeyID = keyID
		cred.Data.Algorithm = s.encryption.Algorithm()
	}

	cred.UpdatedBy = auth.GetOperator(ctx)

	if err := s.store.Update(ctx, cred); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	return &pb.UpdateCredentialResponse{
		Credential: ConvertModelToProto(cred),
	}, nil
}

// DeleteCredential deletes a credential.
func (s *Service) DeleteCredential(ctx context.Context, req *pb.DeleteCredentialRequest) error {
	if req.SpaceId == "" || req.CredentialId == "" {
		return fmt.Errorf("%w: space_id and credential_id are required", ErrValidationFailed)
	}

	credID, err := ParseID(req.CredentialId)
	if err != nil {
		return fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
	}
	spaceID := req.SpaceId

	_, err = s.getCredentialByIDAndSpace(ctx, credID, spaceID)
	if err != nil {
		return err
	}

	// When Force is false, component references should be checked before delete.
	// Current behavior still matches force delete because that guard is not implemented yet.

	if err := s.store.Delete(ctx, credID); err != nil {
		return fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	return nil
}

// ListCredentials lists credentials with pagination and filtering.
func (s *Service) ListCredentials(
	ctx context.Context,
	req *pb.ListCredentialsRequest,
) (*pb.ListCredentialsResponse, error) {
	if req.SpaceId == "" {
		return nil, fmt.Errorf("%w: space_id is required", ErrValidationFailed)
	}

	spaceID := req.SpaceId

	opts := &credential.ListOptions{
		Page:     int(req.Page),
		PageSize: int(req.PageSize),
		Filters:  make(map[string]interface{}),
	}

	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	// Add filters
	if req.Type != "" {
		opts.Filters["type"] = req.Type
	}
	if req.Status != "" {
		opts.Filters["status"] = req.Status
	}
	if req.Provider != "" {
		opts.Filters["provider"] = req.Provider
	}
	if req.Keyword != "" {
		opts.Keyword = req.Keyword
	}

	credentials, total, err := s.store.ListBySpace(ctx, spaceID, opts)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	// Convert to proto
	pbCredentials := make([]*pb.Credential, len(credentials))
	for i, c := range credentials {
		pbCredentials[i] = ConvertModelToProto(c)
	}

	return &pb.ListCredentialsResponse{
		Credentials: pbCredentials,
		Total:       int32(total),
		Page:        int32(opts.Page),
		PageSize:    int32(opts.PageSize),
	}, nil
}

// EnableCredential enables a credential.
func (s *Service) EnableCredential(
	ctx context.Context,
	req *pb.EnableCredentialRequest,
) (*pb.EnableCredentialResponse, error) {
	if req.SpaceId == "" || req.CredentialId == "" {
		return nil, fmt.Errorf("%w: space_id and credential_id are required", ErrValidationFailed)
	}

	credID, err := ParseID(req.CredentialId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
	}
	spaceID := req.SpaceId

	cred, err := s.getCredentialByIDAndSpace(ctx, credID, spaceID)
	if err != nil {
		return nil, err
	}

	if cred.Type == model.CredTypeRainbow {
		// WARNING: 同 Create，应用层校验存在 check-then-act 竞态窗口。
		if err := s.validateActiveUniqueness(ctx, spaceID, model.CredTypeRainbow, credID); err != nil {
			return nil, err
		}
	}

	if err := s.store.UpdateStatus(ctx, credID, StatusActive); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	cred.Status = StatusActive

	return &pb.EnableCredentialResponse{
		Credential: ConvertModelToProto(cred),
	}, nil
}

// DisableCredential disables a credential.
func (s *Service) DisableCredential(
	ctx context.Context,
	req *pb.DisableCredentialRequest,
) (*pb.DisableCredentialResponse, error) {
	if req.SpaceId == "" || req.CredentialId == "" {
		return nil, fmt.Errorf("%w: space_id and credential_id are required", ErrValidationFailed)
	}

	credID, err := ParseID(req.CredentialId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
	}
	spaceID := req.SpaceId

	cred, err := s.getCredentialByIDAndSpace(ctx, credID, spaceID)
	if err != nil {
		return nil, err
	}

	if err := s.store.UpdateStatus(ctx, credID, StatusDisabled); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	cred.Status = StatusDisabled

	return &pb.DisableCredentialResponse{
		Credential: ConvertModelToProto(cred),
	}, nil
}

// VerifyCredential verifies a credential.
func (s *Service) VerifyCredential(
	ctx context.Context,
	req *pb.VerifyCredentialRequest,
) (*pb.VerifyCredentialResponse, error) {
	if req.SpaceId == "" || req.CredentialId == "" {
		return nil, fmt.Errorf("%w: space_id and credential_id are required", ErrValidationFailed)
	}

	credID, err := ParseID(req.CredentialId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
	}
	spaceID := req.SpaceId

	cred, err := s.getCredentialByIDAndSpace(ctx, credID, spaceID)
	if err != nil {
		return nil, err
	}

	// For now, just verify that the credential can be decrypted
	_, err = s.encryption.Decrypt(cred.Data.Encrypted, cred.Data.EncryptionKeyID)
	if err != nil {
		s.recordUsage(ctx, cred, "verify", "", "", "failed", "解密失败")
		return &pb.VerifyCredentialResponse{
			Valid:      false,
			Message:    "凭证数据无法解密",
			VerifiedAt: timestamppb.Now(),
		}, nil
	}

	s.recordUsage(ctx, cred, "verify", "", "", "success", "")

	return &pb.VerifyCredentialResponse{
		Valid:      true,
		Message:    "凭证验证通过",
		VerifiedAt: timestamppb.Now(),
	}, nil
}

// ListCredentialTypes lists credential types.
func (s *Service) ListCredentialTypes(
	ctx context.Context,
	req *pb.ListCredentialTypesRequest,
) (*pb.ListCredentialTypesResponse, error) {
	var types []*model.CredentialType
	var err error

	if req.Provider != "" {
		types, err = s.typeStore.ListByProvider(ctx, req.Provider)
	} else {
		types, _, err = s.typeStore.List(ctx, nil)
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	pbTypes := make([]*pb.CredentialType, len(types))
	for i, t := range types {
		pbTypes[i] = ConvertCredentialTypeToProto(t)
	}

	return &pb.ListCredentialTypesResponse{
		Types: pbTypes,
	}, nil
}

// GetCredentialType gets a credential type by code.
func (s *Service) GetCredentialType(
	ctx context.Context,
	req *pb.GetCredentialTypeRequest,
) (*pb.GetCredentialTypeResponse, error) {
	if req.TypeCode == "" {
		return nil, fmt.Errorf("%w: type_code is required", ErrValidationFailed)
	}

	credType, err := s.typeStore.GetByCode(ctx, req.TypeCode)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if credType == nil {
		return nil, ErrCredentialTypeNotFound
	}

	return &pb.GetCredentialTypeResponse{
		Type: ConvertCredentialTypeToProto(credType),
	}, nil
}

// UpdateRotationConfig updates rotation configuration.
func (s *Service) UpdateRotationConfig(
	ctx context.Context,
	req *pb.UpdateRotationConfigRequest,
) (*pb.UpdateRotationConfigResponse, error) {
	if req.SpaceId == "" || req.CredentialId == "" {
		return nil, fmt.Errorf("%w: space_id and credential_id are required", ErrValidationFailed)
	}

	if err := ValidateRotationConfig(req.Rotation); err != nil {
		return nil, err
	}

	credID, err := ParseID(req.CredentialId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
	}
	spaceID := req.SpaceId

	cred, err := s.getCredentialByIDAndSpace(ctx, credID, spaceID)
	if err != nil {
		return nil, err
	}

	// Update rotation config
	cred.Rotation = ConvertRotationFromProto(req.Rotation)

	// Calculate next rotation date
	if cred.Rotation.Enabled && cred.Rotation.IntervalDays > 0 {
		baseTime := time.Now()
		if cred.Rotation.LastRotatedAt != nil {
			baseTime = *cred.Rotation.LastRotatedAt
		}
		nextRotation := baseTime.AddDate(0, 0, cred.Rotation.IntervalDays)
		cred.Rotation.NextRotationAt = &nextRotation
	} else {
		cred.Rotation.NextRotationAt = nil
	}

	cred.UpdatedBy = auth.GetOperator(ctx)

	if err := s.store.Update(ctx, cred); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	return &pb.UpdateRotationConfigResponse{
		Credential: ConvertModelToProto(cred),
	}, nil
}

// RecordRotation records that a rotation has been completed.
func (s *Service) RecordRotation(
	ctx context.Context,
	req *pb.RecordRotationRequest,
) (*pb.RecordRotationResponse, error) {
	if req.SpaceId == "" || req.CredentialId == "" {
		return nil, fmt.Errorf("%w: space_id and credential_id are required", ErrValidationFailed)
	}

	credID, err := ParseID(req.CredentialId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
	}
	spaceID := req.SpaceId

	cred, err := s.getCredentialByIDAndSpace(ctx, credID, spaceID)
	if err != nil {
		return nil, err
	}

	// Update credential data if provided
	if req.NewData != nil && len(req.NewData.Fields) > 0 {
		dataJSON, err := json.Marshal(StructToMap(req.NewData))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrDataFormatError, err)
		}

		encryptedData, keyID, err := s.encryption.Encrypt(string(dataJSON))
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrEncryptionFailed, err)
		}

		cred.Data.Encrypted = encryptedData
		cred.Data.EncryptionKeyID = keyID
		cred.Data.Algorithm = s.encryption.Algorithm()
	}

	// Update rotation timestamps
	now := time.Now()
	cred.Rotation.LastRotatedAt = &now
	if cred.Rotation.Enabled && cred.Rotation.IntervalDays > 0 {
		nextRotation := now.AddDate(0, 0, cred.Rotation.IntervalDays)
		cred.Rotation.NextRotationAt = &nextRotation
	}

	cred.UpdatedBy = auth.GetOperator(ctx)

	if err := s.store.Update(ctx, cred); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	return &pb.RecordRotationResponse{
		Credential: ConvertModelToProto(cred),
	}, nil
}

// ListPendingRotations lists credentials pending rotation.
func (s *Service) ListPendingRotations(
	ctx context.Context,
	req *pb.ListPendingRotationsRequest,
) (*pb.ListPendingRotationsResponse, error) {
	opts := &credential.ListOptions{
		Page:     int(req.Page),
		PageSize: int(req.PageSize),
	}

	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	// 解析 space_id（可选，空字符串表示查询所有空间）
	spaceID := req.SpaceId

	credentials, total, err := s.store.ListPendingRotation(ctx, spaceID, opts)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	// Filter by days ahead if specified
	if req.DaysAhead > 0 {
		deadline := time.Now().AddDate(0, 0, int(req.DaysAhead))
		var filtered []*model.Credential
		for _, c := range credentials {
			if c.Rotation.NextRotationAt != nil && c.Rotation.NextRotationAt.Before(deadline) {
				filtered = append(filtered, c)
			}
		}
		credentials = filtered
		total = int64(len(filtered))
	}

	pbCredentials := make([]*pb.Credential, len(credentials))
	for i, c := range credentials {
		pbCredentials[i] = ConvertModelToProto(c)
	}

	return &pb.ListPendingRotationsResponse{
		Credentials: pbCredentials,
		Total:       int32(total),
		Page:        int32(opts.Page),
		PageSize:    int32(opts.PageSize),
	}, nil
}

// ListCredentialReferences lists resources that reference a credential.
func (s *Service) ListCredentialReferences(
	ctx context.Context,
	req *pb.ListCredentialReferencesRequest,
) (*pb.ListCredentialReferencesResponse, error) {
	if req.SpaceId == "" || req.CredentialId == "" {
		return nil, fmt.Errorf("%w: space_id and credential_id are required", ErrValidationFailed)
	}

	// In a real implementation, this would query component references
	// For now, return empty list
	return &pb.ListCredentialReferencesResponse{
		References: []*pb.CredentialReference{},
		Total:      0,
	}, nil
}

// CheckCredentialDeletable checks if a credential can be deleted.
func (s *Service) CheckCredentialDeletable(
	ctx context.Context,
	req *pb.CheckCredentialDeletableRequest,
) (*pb.CheckCredentialDeletableResponse, error) {
	if req.SpaceId == "" || req.CredentialId == "" {
		return nil, fmt.Errorf("%w: space_id and credential_id are required", ErrValidationFailed)
	}

	credID, err := ParseID(req.CredentialId)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
	}
	spaceID := req.SpaceId

	_, err = s.getCredentialByIDAndSpace(ctx, credID, spaceID)
	if err != nil {
		return nil, err
	}

	// In a real implementation, this would check component references
	// For now, always return deletable
	return &pb.CheckCredentialDeletableResponse{
		Deletable:  true,
		References: []*pb.CredentialReference{},
	}, nil
}

// RecordUsage records credential usage.
func (s *Service) RecordUsage(ctx context.Context, req *pb.RecordUsageRequest) error {
	if err := ValidateRecordUsageRequest(req); err != nil {
		return err
	}

	credID, err := ParseID(req.CredentialId)
	if err != nil {
		return fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
	}

	spaceID := req.SpaceId

	_, err = s.getCredentialByIDAndSpace(ctx, credID, spaceID)
	if err != nil {
		return err
	}

	log := &model.CredentialUsageLog{
		CredentialID: credID,
		SpaceID:      spaceID,
		UserID:       req.UserId,
		Action:       req.Action,
		ResourceType: req.ResourceType,
		ResourceID:   req.ResourceId,
		Result:       req.Result,
		ErrorMessage: req.ErrorMessage,
		IPAddress:    req.IpAddress,
		UserAgent:    req.UserAgent,
	}

	if err := s.usageStore.Create(ctx, log); err != nil {
		return fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	return nil
}

// ListUsageLogs lists credential usage logs.
func (s *Service) ListUsageLogs(
	ctx context.Context,
	req *pb.ListUsageLogsRequest,
) (*pb.ListUsageLogsResponse, error) {
	if err := ValidateListUsageLogsRequest(req); err != nil {
		return nil, err
	}

	opts := &credential.ListOptions{
		Page:     int(req.Page),
		PageSize: int(req.PageSize),
		Filters:  make(map[string]interface{}),
	}

	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	// Add filters
	if req.Action != "" {
		opts.Filters["action"] = req.Action
	}
	if req.Result != "" {
		opts.Filters["result"] = req.Result
	}
	if req.UserId != "" {
		opts.Filters["user_id"] = req.UserId
	}

	var logs []*model.CredentialUsageLog
	var total int64
	var err error

	if req.CredentialId != "" {
		credID, parseErr := ParseID(req.CredentialId)
		if parseErr != nil {
			return nil, fmt.Errorf("%w: invalid credential_id", ErrValidationFailed)
		}
		spaceID := req.SpaceId
		_, err = s.getCredentialByIDAndSpace(ctx, credID, spaceID)
		if err != nil {
			return nil, err
		}
		logs, total, err = s.usageStore.ListByCredential(ctx, credID, opts)
	} else {
		logs, total, err = s.usageStore.List(ctx, opts)
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInternalError, err)
	}

	pbLogs := make([]*pb.UsageLog, len(logs))
	for i, l := range logs {
		pbLogs[i] = ConvertUsageLogToProto(l)
	}

	return &pb.ListUsageLogsResponse{
		Logs:     pbLogs,
		Total:    int32(total),
		Page:     int32(opts.Page),
		PageSize: int32(opts.PageSize),
	}, nil
}

// validateActiveUniqueness 校验 space 下同 type 是否已有其他 active 凭证。
// excludeCredID > 0 时排除该凭证（Enable 场景）；0 表示不排除（Create 场景）。
func (s *Service) validateActiveUniqueness(
	ctx context.Context,
	spaceID, credType string,
	excludeCredID uint64,
) error {
	activeExists, err := s.store.ExistsActiveByType(ctx, spaceID, credType, excludeCredID)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInternalError, err)
	}
	if activeExists {
		return ErrCredentialActiveExists
	}
	return nil
}

// recordUsage is a helper to record credential usage.
func (s *Service) recordUsage(
	ctx context.Context,
	cred *model.Credential,
	purpose, resourceType, resourceID, result, errorMsg string,
) {
	if s.usageStore == nil {
		return
	}

	log := &model.CredentialUsageLog{
		CredentialID: cred.ID,
		SpaceID:      cred.SpaceID,
		UserID:       auth.GetOperator(ctx),
		Action:       "read",
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Result:       result,
		ErrorMessage: errorMsg,
	}

	_ = s.usageStore.Create(ctx, log)
}
