// Package credential provides package functionality.
package credential

import (
	"encoding/json"
	"fmt"

	pb "github.com/Tencent/bk-env-governance/api/proto/credential"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ConvertModelToProto converts a model.Credential to pb.Credential.
func ConvertModelToProto(m *model.Credential) *pb.Credential {
	if m == nil {
		return nil
	}

	cred := &pb.Credential{
		Id:          fmt.Sprintf("%d", m.ID),
		SpaceId:     m.SpaceID,
		Name:        m.Name,
		DisplayName: m.DisplayName,
		Description: m.Description,
		Type:        m.Type,
		Provider:    m.Provider,
		Status:      m.Status,
		Scope:       ConvertScopeToProto(&m.Scope),
		Rotation:    ConvertRotationToProto(&m.Rotation),
		UsageCount:  int32(m.UsageCount),
		Labels:      m.Labels,
		CreatedBy:   m.CreatedBy,
		UpdatedBy:   m.UpdatedBy,
		CreatedAt:   timestamppb.New(m.CreatedAt),
		UpdatedAt:   timestamppb.New(m.UpdatedAt),
	}

	if m.ExpiresAt != nil {
		cred.ExpiresAt = timestamppb.New(*m.ExpiresAt)
	}
	if m.LastUsedAt != nil {
		cred.LastUsedAt = timestamppb.New(*m.LastUsedAt)
	}

	return cred
}

// ConvertScopeToProto converts model.CredentialScope to pb.CredentialScope.
func ConvertScopeToProto(m *model.CredentialScope) *pb.CredentialScope {
	if m == nil {
		return nil
	}
	return &pb.CredentialScope{
		Type:           m.Type,
		EnvironmentIds: m.EnvironmentIDs,
	}
}

// ConvertScopeFromProto converts pb.CredentialScope to model.CredentialScope.
func ConvertScopeFromProto(p *pb.CredentialScope) model.CredentialScope {
	if p == nil {
		return model.CredentialScope{Type: "space"}
	}
	return model.CredentialScope{
		Type:           p.Type,
		EnvironmentIDs: p.EnvironmentIds,
	}
}

// ConvertRotationToProto converts model.CredentialRotation to pb.RotationConfig.
func ConvertRotationToProto(m *model.CredentialRotation) *pb.RotationConfig {
	if m == nil {
		return nil
	}
	config := &pb.RotationConfig{
		Enabled:          m.Enabled,
		IntervalDays:     int32(m.IntervalDays),
		NotifyBeforeDays: int32(m.NotifyBeforeDays),
	}
	if m.LastRotatedAt != nil {
		config.LastRotatedAt = timestamppb.New(*m.LastRotatedAt)
	}
	if m.NextRotationAt != nil {
		config.NextRotationAt = timestamppb.New(*m.NextRotationAt)
	}
	return config
}

// ConvertRotationFromProto converts pb.RotationConfig to model.CredentialRotation.
func ConvertRotationFromProto(p *pb.RotationConfig) model.CredentialRotation {
	if p == nil {
		return model.CredentialRotation{}
	}
	rotation := model.CredentialRotation{
		Enabled:          p.Enabled,
		IntervalDays:     int(p.IntervalDays),
		NotifyBeforeDays: int(p.NotifyBeforeDays),
	}
	if p.LastRotatedAt != nil {
		t := p.LastRotatedAt.AsTime()
		rotation.LastRotatedAt = &t
	}
	if p.NextRotationAt != nil {
		t := p.NextRotationAt.AsTime()
		rotation.NextRotationAt = &t
	}
	return rotation
}

// ConvertCredentialTypeToProto converts model.CredentialType to pb.CredentialType.
func ConvertCredentialTypeToProto(m *model.CredentialType) *pb.CredentialType {
	if m == nil {
		return nil
	}

	var schema *structpb.Struct
	if m.Schema != nil {
		var schemaMap map[string]interface{}
		if err := json.Unmarshal(m.Schema, &schemaMap); err == nil {
			var serr error
			schema, serr = structpb.NewStruct(schemaMap)
			if serr != nil {
				schema = nil
			}
		}
	}

	return &pb.CredentialType{
		Id:          fmt.Sprintf("%d", m.ID),
		Code:        m.Code,
		Name:        m.Name,
		Description: m.Description,
		Provider:    m.Provider,
		Schema:      schema,
		Icon:        m.Icon,
		IsSystem:    m.IsSystem,
	}
}

// ConvertUsageLogToProto converts model.CredentialUsageLog to pb.UsageLog.
func ConvertUsageLogToProto(m *model.CredentialUsageLog) *pb.UsageLog {
	if m == nil {
		return nil
	}
	return &pb.UsageLog{
		Id:           fmt.Sprintf("%d", m.ID),
		CredentialId: fmt.Sprintf("%d", m.CredentialID),
		UserId:       m.UserID,
		Action:       m.Action,
		ResourceType: m.ResourceType,
		ResourceId:   m.ResourceID,
		Result:       m.Result,
		ErrorMessage: m.ErrorMessage,
		CreatedAt:    timestamppb.New(m.CreatedAt),
	}
}

// ConvertReferenceToProto converts model.CredentialReference to pb.CredentialReference.
func ConvertReferenceToProto(resourceType, resourceID, resourceName, envID, envName string) *pb.CredentialReference {
	return &pb.CredentialReference{
		ResourceType:    resourceType,
		ResourceId:      resourceID,
		ResourceName:    resourceName,
		EnvironmentId:   envID,
		EnvironmentName: envName,
	}
}

// ParseID parses a string ID to uint64.
func ParseID(id string) (uint64, error) {
	var result uint64
	_, err := fmt.Sscanf(id, "%d", &result)
	if err != nil || result == 0 {
		return 0, fmt.Errorf("invalid ID: %s", id)
	}
	return result, nil
}

// StructToMap converts a structpb.Struct to map[string]interface{}.
func StructToMap(s *structpb.Struct) map[string]interface{} {
	if s == nil {
		return nil
	}
	return s.AsMap()
}

// MapToStruct converts a map[string]interface{} to structpb.Struct.
func MapToStruct(m map[string]interface{}) *structpb.Struct {
	if m == nil {
		return nil
	}
	s, err := structpb.NewStruct(m)
	if err != nil {
		return nil
	}
	return s
}
