// Package component provides package functionality.
package component

import (
	"encoding/json"
	"fmt"
	"strconv"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// TemplateToProto converts model.ComponentTemplate to pb.ComponentTemplate.
func TemplateToProto(m *model.ComponentTemplate) *pb.ComponentTemplate {
	if m == nil {
		return nil
	}

	result := &pb.ComponentTemplate{
		Id:            fmt.Sprintf("%d", m.ID),
		TemplateId:    m.TemplateID,
		SpaceId:       m.SpaceID,
		Name:          m.Name,
		DisplayName:   m.DisplayName,
		Description:   m.Description,
		Version:       m.Version,
		Category:      m.Category,
		Provider:      m.Provider,
		ComponentType: m.ComponentType,
		Icon:          m.Icon,
		InputSchema:   JSONToStruct(m.InputSchema),
		OutputSchema:  JSONToStruct(m.OutputSchema),
		Status:        m.Status,
		Enabled:       m.Enabled,
		Tags:          m.Tags,
		Metadata:      JSONToStruct(m.Metadata),
		CreatedBy:     m.CreatedBy,
		CreatedAt:     timestamppb.New(m.CreatedAt),
		UpdatedAt:     timestamppb.New(m.UpdatedAt),
	}

	if instanceTypes, err := JSONToInstanceTypesProto(m.InstanceTypes); err == nil {
		result.InstanceTypes = instanceTypes
	}

	return result
}

// InstanceToProto converts model.ComponentInstance to pb.ComponentInstance.
func InstanceToProto(m *model.ComponentInstance) *pb.ComponentInstance {
	if m == nil {
		return nil
	}

	instance := &pb.ComponentInstance{
		Id:                fmt.Sprintf("%d", m.ID),
		ComponentId:       m.ComponentID,
		SpaceId:           m.SpaceID,
		TemplateId:        m.TemplateID,
		TemplateVersion:   m.TemplateVersion,
		Name:              m.Name,
		DisplayName:       m.DisplayName,
		Description:       m.Description,
		InstanceType:      m.InstanceType,
		Category:          m.Category,
		Provider:          m.Provider,
		ComponentType:     m.ComponentType,
		InputConfig:       JSONToStruct(m.InputConfig),
		OutputValues:      outputValuesToStruct(m.OutputValues),
		DesiredConfig:     JSONToStruct(m.DesiredConfig), // 草稿配置
		HasPendingChanges: m.HasPendingChanges,           // 是否有待部署变更
		PendingChangeType: m.PendingChangeType,           // 变更类型
		LastEditedBy:      m.LastEditedBy,                // 最后编辑人
		Status:            m.Status,
		StatusMessage:     m.StatusMessage,
		HealthStatus:      m.HealthStatus,
		HealthMessage:     m.HealthMessage,
		ExternalInfo:      JSONToStruct(m.ExternalInfo),
		Metadata:          JSONToStruct(m.Metadata),
		SharedRefs:        m.SharedRefs,
		CreatedBy:         m.CreatedBy,
		CreatedAt:         timestamppb.New(m.CreatedAt),
		UpdatedAt:         timestamppb.New(m.UpdatedAt),
	}

	// Set environment_id if not nil
	if m.EnvironmentID != nil {
		instance.EnvironmentId = fmt.Sprintf("%d", *m.EnvironmentID)
	}

	// Set health check time if present
	if m.LastHealthCheckAt != nil {
		instance.LastHealthCheckAt = timestamppb.New(*m.LastHealthCheckAt)
	}

	// Set last edited time if present
	if m.LastEditedAt != nil {
		instance.LastEditedAt = timestamppb.New(*m.LastEditedAt)
	}

	// Set dependencies
	instance.Dependencies = dependenciesToProto(m.Dependencies)

	return instance
}

// dependenciesToProto converts model.JSON (JSON array of ComponentDependency) to []*pb.ComponentDependency.
func dependenciesToProto(j model.JSON) []*pb.ComponentDependency {
	if len(j) == 0 {
		return nil
	}

	var deps []model.ComponentDependency
	if err := json.Unmarshal(j, &deps); err != nil {
		return nil
	}

	result := make([]*pb.ComponentDependency, 0, len(deps))
	for _, d := range deps {
		result = append(result, &pb.ComponentDependency{
			ComponentId:  d.ComponentID,
			ComponentRef: d.ComponentRef,
			IsRequired:   d.IsRequired,
		})
	}
	return result
}

func outputValuesToStruct(j model.JSON) *structpb.Struct {
	return jsonToStructFiltered(j, map[string]struct{}{
		"manage_type": {},
		"provider":    {},
		"task_status": {},
	})
}

// JSONToStruct converts model.JSON to *structpb.Struct.
func JSONToStruct(j model.JSON) *structpb.Struct {
	return jsonToStructFiltered(j, nil)
}

func jsonToStructFiltered(j model.JSON, hiddenKeys map[string]struct{}) *structpb.Struct {
	if j == nil {
		return nil
	}

	// Convert JSON to map
	var m map[string]interface{}
	if err := json.Unmarshal(j, &m); err != nil {
		return nil
	}

	for key := range hiddenKeys {
		delete(m, key)
	}

	// Convert map to struct
	s, err := structpb.NewStruct(m)
	if err != nil {
		return nil
	}
	return s
}

// StructToJSON converts *structpb.Struct to model.JSON.
func StructToJSON(s *structpb.Struct) model.JSON {
	if s == nil {
		return nil
	}

	// Convert struct to map
	m := s.AsMap()

	// Convert map to JSON
	j, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	return j
}

// TemplatesToProto converts a slice of model.ComponentTemplate to pb.ComponentTemplate.
func TemplatesToProto(templates []*model.ComponentTemplate) []*pb.ComponentTemplate {
	result := make([]*pb.ComponentTemplate, len(templates))
	for i, t := range templates {
		result[i] = TemplateToProto(t)
	}
	return result
}

// InstancesToProto converts a slice of model.ComponentInstance to pb.ComponentInstance.
func InstancesToProto(instances []*model.ComponentInstance) []*pb.ComponentInstance {
	result := make([]*pb.ComponentInstance, len(instances))
	for i, inst := range instances {
		result[i] = InstanceToProto(inst)
	}
	return result
}

// ParseID parses a string ID to uint64.
func ParseID(id string) (uint64, error) {
	if id == "" {
		return 0, fmt.Errorf("empty ID")
	}
	result, err := strconv.ParseUint(id, 10, 64)
	if err != nil || result == 0 {
		return 0, fmt.Errorf("invalid ID: %s", id)
	}
	return result, nil
}

// InstanceTypesProtoToJSON converts proto InstanceTypes map to model.JSON for storage.
func InstanceTypesProtoToJSON(instanceTypes map[string]*pb.InstanceTypeDefinition) (model.JSON, error) {
	if len(instanceTypes) == 0 {
		return nil, nil
	}
	data, err := json.Marshal(instanceTypes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal instance_types: %w", err)
	}
	return model.JSON(data), nil
}

// JSONToInstanceTypesProto converts model.JSON to proto InstanceTypes map.
func JSONToInstanceTypesProto(j model.JSON) (map[string]*pb.InstanceTypeDefinition, error) {
	if len(j) == 0 {
		return nil, nil
	}
	// Unmarshal to a generic map first, then re-encode and decode into proto types
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(j, &rawMap); err != nil {
		return nil, fmt.Errorf("failed to unmarshal instance_types: %w", err)
	}
	result := make(map[string]*pb.InstanceTypeDefinition, len(rawMap))
	for k, v := range rawMap {
		var def pb.InstanceTypeDefinition
		if err := json.Unmarshal(v, &def); err != nil {
			return nil, fmt.Errorf("failed to unmarshal instance_type %s: %w", k, err)
		}
		result[k] = &def
	}
	return result, nil
}
