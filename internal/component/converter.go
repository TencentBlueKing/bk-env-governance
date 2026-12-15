// Package component provides package functionality.
package component

import (
	"encoding/json"
	"fmt"
	"strconv"

	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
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
	result.Layer = m.Layer
	if subTypes, err := jsonToDeclarationList[pb.SubResourceTypeDefinition](m.SubResourceTypes); err == nil {
		result.SubResourceTypes = subTypes
	}
	if contracts, err := jsonToDeclarationList[pb.PolicyContractDefinition](m.PolicyContracts); err == nil {
		result.PolicyContracts = contracts
	}
	if def, err := application.Definition(m); err == nil {
		result.Application = def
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
		InputConfig:       jsonToStructFiltered(m.InputConfig, policiesHiddenKeys),
		OutputValues:      outputValuesToStruct(m.OutputValues),
		DesiredConfig:     jsonToStructFiltered(m.DesiredConfig, policiesHiddenKeys), // 草稿配置
		Policies:          policiesToProto(m.GetEffectiveConfig()),
		SpecVersion:       m.SpecVersion,
		CustomAttributes:  customAttributesToProto(m.CustomAttributes),
		HasPendingChanges: m.HasPendingChanges, // 是否有待部署变更
		PendingChangeType: m.PendingChangeType, // 变更类型
		LastEditedBy:      m.LastEditedBy,      // 最后编辑人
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
	hooks := m.GetEffectiveHooks()
	instance.Hooks = componentHooksToProto(hooks)
	instance.HookCount = int32(len(hooks))

	return instance
}

func componentHooksToProto(hooks []model.ComponentHook) []*pb.ComponentHookSpec {
	result := make([]*pb.ComponentHookSpec, 0, len(hooks))
	for _, hook := range hooks {
		result = append(result, &pb.ComponentHookSpec{
			Name:            hook.Name,
			HookEvent:       hook.HookEvent,
			OrderIndex:      int32(hook.OrderIndex),
			TemplateRef:     hook.TemplateRef,
			TemplateVersion: hook.TemplateVersion,
			DisplayName:     hook.DisplayName,
			InputConfig:     mapToStruct(hook.InputConfig),
			Required:        hook.Required,
			TimeoutSeconds:  int32(hook.TimeoutSeconds),
			RetryCount:      int32(hook.RetryCount),
		})
	}
	return result
}

func mapToStruct(value map[string]any) *structpb.Struct {
	if len(value) == 0 {
		return nil
	}
	result, err := structpb.NewStruct(value)
	if err != nil {
		return nil
	}
	return result
}

// dependenciesToProto converts model.JSON (JSON array of ComponentDependency) to []*pb.ComponentDependency.
// Omits Mappings (pb has no field; prefer delete Mappings — see model.ComponentDependency).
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
		if result[i] == nil {
			continue
		}
		result[i].Hooks = nil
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

// applyTemplateFields 将请求中的公共字段写入模板对象，同时处理 InstanceTypes 的序列化。
// 用于创建和更新模板时共享字段赋值逻辑。
func applyTemplateFields(t *model.ComponentTemplate, req *pb.RegisterTemplateRequest) error {
	t.Name = req.Name
	t.DisplayName = req.DisplayName
	t.Description = req.Description
	t.Version = req.Version
	t.Category = req.Category
	t.Provider = req.Provider
	t.ComponentType = req.ComponentType
	t.Icon = req.Icon
	t.InputSchema = StructToJSON(req.InputSchema)
	t.OutputSchema = StructToJSON(req.OutputSchema)
	t.Tags = req.Tags
	t.Metadata = StructToJSON(req.Metadata)
	if len(req.InstanceTypes) > 0 {
		instanceTypesJSON, err := InstanceTypesProtoToJSON(req.InstanceTypes)
		if err != nil {
			return err
		}
		t.InstanceTypes = instanceTypesJSON
	}
	return applyTemplateDeclarations(t, registerRequestDeclarations(req))
}

// convertProtoDepsToSimpleDeps 将 proto 的依赖转换为 depgraph.SimpleDependency
func convertProtoDepsToSimpleDeps(deps []*pb.ComponentDependency) []depgraph.SimpleDependency {
	if deps == nil {
		return nil
	}
	result := make([]depgraph.SimpleDependency, len(deps))
	for i, d := range deps {
		result[i] = depgraph.SimpleDependency{
			ID:       d.ComponentId,
			Ref:      d.ComponentRef,
			Required: d.IsRequired,
		}
	}
	return result
}

// convertProtoDepsToModelDeps 将 proto 的依赖转换为 model.ComponentDependency
func convertProtoDepsToModelDeps(deps []*pb.ComponentDependency) []model.ComponentDependency {
	if deps == nil {
		return nil
	}
	result := make([]model.ComponentDependency, len(deps))
	for i, d := range deps {
		result[i] = model.ComponentDependency{
			ComponentID:  d.ComponentId,
			ComponentRef: d.ComponentRef,
			IsRequired:   d.IsRequired,
		}
	}
	return result
}
