// Package variable provides package functionality.
package variable

import (
	"fmt"

	pb "github.com/Tencent/bk-env-governance/api/proto/variable"
	"github.com/Tencent/bk-env-governance/pkg/crypto"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ConvertModelToProto converts a model.Variable to pb.Variable.
func ConvertModelToProto(m *model.Variable, maskSecret bool) *pb.Variable {
	if m == nil {
		return nil
	}

	value := m.Value
	if maskSecret && m.IsSecret() {
		value = crypto.MaskSecret(m.Value)
	}

	return &pb.Variable{
		Id:           fmt.Sprintf("%d", m.ID),
		SpaceId:      m.SpaceID,
		Scope:        m.Scope,
		ScopeId:      m.ScopeID,
		Key:          m.Key,
		Value:        value,
		Type:         m.Type,
		Description:  m.Description,
		IsEncrypted:  m.IsEncrypted,
		DefaultValue: m.DefaultValue,
		Validation:   ConvertValidationToProto(&m.Validation),
		Labels:       m.Labels,
		Version:      int32(m.Version),
		CreatedBy:    m.CreatedBy,
		UpdatedBy:    m.UpdatedBy,
		CreatedAt:    timestamppb.New(m.CreatedAt),
		UpdatedAt:    timestamppb.New(m.UpdatedAt),
	}
}

// ConvertValidationToProto converts model.VariableValidation to pb.VariableValidation.
func ConvertValidationToProto(m *model.VariableValidation) *pb.VariableValidation {
	if m == nil {
		return nil
	}
	return &pb.VariableValidation{
		Required:   m.Required,
		Pattern:    m.Pattern,
		MinLength:  int32(m.MinLength),
		MaxLength:  int32(m.MaxLength),
		EnumValues: m.Enum,
	}
}

// ConvertValidationFromProto converts pb.VariableValidation to model.VariableValidation.
func ConvertValidationFromProto(p *pb.VariableValidation) model.VariableValidation {
	if p == nil {
		return model.VariableValidation{}
	}
	return model.VariableValidation{
		Required:  p.Required,
		Pattern:   p.Pattern,
		MinLength: int(p.MinLength),
		MaxLength: int(p.MaxLength),
		Enum:      p.EnumValues,
	}
}

// ConvertHistoryToProto converts model.VariableHistory to pb.VariableHistoryRecord.
func ConvertHistoryToProto(m *model.VariableHistory, maskSecret bool) *pb.VariableHistoryRecord {
	if m == nil {
		return nil
	}

	value := m.Value
	if maskSecret && m.IsEncrypted {
		value = crypto.MaskSecret(m.Value)
	}

	return &pb.VariableHistoryRecord{
		Id:           fmt.Sprintf("%d", m.ID),
		VariableId:   fmt.Sprintf("%d", m.VariableID),
		Version:      int32(m.Version),
		Key:          m.Key,
		Value:        value,
		Type:         m.Type,
		ChangeType:   m.ChangeType,
		ChangedBy:    m.ChangedBy,
		ChangedAt:    timestamppb.New(m.ChangedAt),
		ChangeReason: m.ChangeReason,
	}
}

// ConvertResolvedVariable converts resolved variable data to pb.ResolvedVariable.
func ConvertResolvedVariable(
	key, value, varType, sourceScope, sourceScopeID string,
	isOverridden, isEncrypted, maskSecret bool,
) *pb.ResolvedVariable {
	displayValue := value
	if maskSecret && isEncrypted {
		displayValue = crypto.MaskSecret(value)
	}

	return &pb.ResolvedVariable{
		Key:           key,
		Value:         displayValue,
		Type:          varType,
		SourceScope:   sourceScope,
		SourceScopeId: sourceScopeID,
		IsOverridden:  isOverridden,
		IsEncrypted:   isEncrypted,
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
