// Package environment provides environment management service.
package environment

import (
	"encoding/json"
	"reflect"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ChangeType represents the type of change.
type ChangeType string

// ChangeType constants describe how a field or dependency changed.
const (
	ChangeTypeAdded    ChangeType = "added"
	ChangeTypeModified ChangeType = "modified"
	ChangeTypeRemoved  ChangeType = "removed"
)

// FieldChange represents a field-level change.
type FieldChange struct {
	FieldPath  string     // Field path (e.g., "input_config.port")
	OldValue   string     // Old value (JSON string)
	NewValue   string     // New value (JSON string)
	ChangeType ChangeType // Change type
}

// DependencyChange represents a dependency change.
type DependencyChange struct {
	DependencyRef string     // Dependency component reference
	ChangeType    ChangeType // Change type
	OldRequired   bool       // Old required status
	NewRequired   bool       // New required status
}

// ComponentChangeDetail represents detailed change information for a component.
type ComponentChangeDetail struct {
	ComponentID       string              // Component ID
	ComponentRef      string              // Component reference
	Name              string              // Component name
	Operation         pb.CanvasOperation  // Operation type
	FieldChanges      []*FieldChange      // Field-level changes
	DependencyChanges []*DependencyChange // Dependency changes
}

// EnhancedCanvasDiff holds the enhanced result of canvas diff computation with detailed change information.
type EnhancedCanvasDiff struct {
	*CanvasDiff                            // Embed the basic diff
	ChangeDetails []*ComponentChangeDetail // Detailed change information (for internal use: logging, audit)
}

// computeEnhancedCanvasDiff computes the enhanced canvas diff with detailed change information.
// This is for internal use only (logging, audit, debugging), not exposed via API.
func computeEnhancedCanvasDiff(
	existing []*model.ComponentInstance,
	specs []*pb.CanvasComponentSpec,
) *EnhancedCanvasDiff {
	// 1. Compute basic diff
	baseDiff := computeCanvasDiff(existing, specs)

	// 2. Build detailed change information
	changeDetails := make([]*ComponentChangeDetail, 0)

	// 2.1 Process creates
	for _, spec := range baseDiff.Creates {
		detail := &ComponentChangeDetail{
			ComponentID:  "", // New component has no ID yet
			ComponentRef: spec.ComponentRef,
			Name:         spec.Name,
			Operation:    pb.CanvasOperation_CANVAS_OPERATION_CREATE,
			FieldChanges: buildCreateFieldChanges(spec),
		}
		changeDetails = append(changeDetails, detail)
	}

	// 2.2 Process updates
	existingMap := buildExistingMap(existing)
	for _, spec := range baseDiff.Updates {
		inst := existingMap[spec.ComponentId]
		detail := &ComponentChangeDetail{
			ComponentID:       spec.ComponentId,
			ComponentRef:      spec.ComponentRef,
			Name:              spec.Name,
			Operation:         pb.CanvasOperation_CANVAS_OPERATION_UPDATE,
			FieldChanges:      computeFieldChanges(inst, spec),
			DependencyChanges: computeDependencyChanges(inst, spec),
		}
		changeDetails = append(changeDetails, detail)
	}

	// 2.3 Process deletes
	for _, inst := range baseDiff.Deletes {
		detail := &ComponentChangeDetail{
			ComponentID:  inst.ComponentID,
			Name:         inst.Name,
			Operation:    pb.CanvasOperation_CANVAS_OPERATION_DELETE,
			FieldChanges: buildDeleteFieldChanges(inst),
		}
		changeDetails = append(changeDetails, detail)
	}

	return &EnhancedCanvasDiff{
		CanvasDiff:    baseDiff,
		ChangeDetails: changeDetails,
	}
}

// computeFieldChanges computes field-level changes between instance and spec.
func computeFieldChanges(
	inst *model.ComponentInstance,
	spec *pb.CanvasComponentSpec,
) []*FieldChange {
	changes := make([]*FieldChange, 0)

	// 1. Compare basic fields
	if inst.Name != spec.Name {
		changes = append(changes, &FieldChange{
			FieldPath:  "name",
			OldValue:   inst.Name,
			NewValue:   spec.Name,
			ChangeType: ChangeTypeModified,
		})
	}

	if inst.DisplayName != spec.DisplayName {
		changes = append(changes, &FieldChange{
			FieldPath:  "display_name",
			OldValue:   inst.DisplayName,
			NewValue:   spec.DisplayName,
			ChangeType: ChangeTypeModified,
		})
	}

	if inst.Description != spec.Description {
		changes = append(changes, &FieldChange{
			FieldPath:  "description",
			OldValue:   inst.Description,
			NewValue:   spec.Description,
			ChangeType: ChangeTypeModified,
		})
	}

	// 2. Compare input_config (deep comparison)
	configChanges := computeConfigChanges(inst.InputConfig, spec.InputConfig)
	changes = append(changes, configChanges...)

	// 3. 自定义属性：复用 hasChanges 的同一套三态判定，两处若各写一套会漂移成
	// 「判为有变更却记不出变更内容」，误清空属性时审计里就只剩一条空的 UPDATE。
	if customAttributesChanged(inst.CustomAttributes, spec) {
		changes = append(changes, &FieldChange{
			FieldPath:  "custom_attributes",
			OldValue:   string(inst.CustomAttributes),
			NewValue:   toJSONString(spec.GetCustomAttributes().AsMap()),
			ChangeType: customAttributesChangeType(inst.CustomAttributes, spec),
		})
	}

	return changes
}

// customAttributesChangeType 区分属性的新增/清空/修改，便于从日志一眼看出误清空。
func customAttributesChangeType(instAttrs model.JSON, spec *pb.CanvasComponentSpec) ChangeType {
	switch {
	case isEmptyCustomAttributes(instAttrs):
		return ChangeTypeAdded
	case len(spec.GetCustomAttributes().GetFields()) == 0:
		return ChangeTypeRemoved
	default:
		return ChangeTypeModified
	}
}

// computeConfigChanges performs deep comparison of configuration changes.
func computeConfigChanges(
	oldConfigJSON []byte,
	newConfigStruct interface{},
) []*FieldChange {
	changes := make([]*FieldChange, 0)

	// Parse old config
	var oldConfig map[string]interface{}
	if len(oldConfigJSON) > 0 {
		_ = json.Unmarshal(oldConfigJSON, &oldConfig)
	}

	// Parse new config
	newConfig := make(map[string]interface{})
	if newConfigStruct != nil {
		// Handle both *structpb.Struct and map[string]interface{}
		switch v := newConfigStruct.(type) {
		case map[string]interface{}:
			newConfig = v
		default:
			// Try to marshal and unmarshal
			if bytes, err := json.Marshal(newConfigStruct); err == nil {
				_ = json.Unmarshal(bytes, &newConfig)
			}
		}
	}

	// Recursively compare config tree
	compareConfigTree("input_config", oldConfig, newConfig, &changes)

	return changes
}

// compareConfigTree recursively compares configuration trees.
func compareConfigTree(
	basePath string,
	oldVal, newVal interface{},
	changes *[]*FieldChange,
) {
	// Handle nil cases
	if oldVal == nil && newVal == nil {
		return
	}
	if oldVal == nil {
		*changes = append(*changes, &FieldChange{
			FieldPath:  basePath,
			OldValue:   "",
			NewValue:   toJSONString(newVal),
			ChangeType: ChangeTypeAdded,
		})
		return
	}
	if newVal == nil {
		*changes = append(*changes, &FieldChange{
			FieldPath:  basePath,
			OldValue:   toJSONString(oldVal),
			NewValue:   "",
			ChangeType: ChangeTypeRemoved,
		})
		return
	}

	// Type mismatch is considered a modification
	oldType := reflect.TypeOf(oldVal)
	newType := reflect.TypeOf(newVal)
	if oldType != newType {
		*changes = append(*changes, &FieldChange{
			FieldPath:  basePath,
			OldValue:   toJSONString(oldVal),
			NewValue:   toJSONString(newVal),
			ChangeType: ChangeTypeModified,
		})
		return
	}

	// Compare based on type
	switch old := oldVal.(type) {
	case map[string]interface{}:
		new, ok := newVal.(map[string]interface{})
		if ok {
			compareConfigMap(basePath, old, new, changes)
		}

	case []interface{}:
		new, ok := newVal.([]interface{})
		if ok {
			compareConfigArray(basePath, old, new, changes)
		}

	default:
		// Primitive types: direct comparison
		if !reflect.DeepEqual(oldVal, newVal) {
			*changes = append(*changes, &FieldChange{
				FieldPath:  basePath,
				OldValue:   toJSONString(oldVal),
				NewValue:   toJSONString(newVal),
				ChangeType: ChangeTypeModified,
			})
		}
	}
}

// compareConfigMap compares map-type configurations.
func compareConfigMap(
	basePath string,
	oldMap, newMap map[string]interface{},
	changes *[]*FieldChange,
) {
	// Check for removed keys
	for key, oldVal := range oldMap {
		if _, exists := newMap[key]; !exists {
			*changes = append(*changes, &FieldChange{
				FieldPath:  basePath + "." + key,
				OldValue:   toJSONString(oldVal),
				NewValue:   "",
				ChangeType: ChangeTypeRemoved,
			})
		}
	}

	// Check for added and modified keys
	for key, newVal := range newMap {
		fieldPath := basePath + "." + key
		if oldVal, exists := oldMap[key]; exists {
			// Recursively compare
			compareConfigTree(fieldPath, oldVal, newVal, changes)
		} else {
			// New field
			*changes = append(*changes, &FieldChange{
				FieldPath:  fieldPath,
				OldValue:   "",
				NewValue:   toJSONString(newVal),
				ChangeType: ChangeTypeAdded,
			})
		}
	}
}

// compareConfigArray compares array-type configurations.
func compareConfigArray(
	basePath string,
	oldArr, newArr []interface{},
	changes *[]*FieldChange,
) {
	// Simplified handling: treat array as a whole if length or content differs
	if len(oldArr) != len(newArr) || !reflect.DeepEqual(oldArr, newArr) {
		*changes = append(*changes, &FieldChange{
			FieldPath:  basePath,
			OldValue:   toJSONString(oldArr),
			NewValue:   toJSONString(newArr),
			ChangeType: ChangeTypeModified,
		})
	}
}

// computeDependencyChanges computes dependency changes.
func computeDependencyChanges(
	inst *model.ComponentInstance,
	spec *pb.CanvasComponentSpec,
) []*DependencyChange {
	changes := make([]*DependencyChange, 0)

	// Parse existing dependencies
	var oldDeps []model.ComponentDependency
	if inst.Dependencies != nil {
		_ = json.Unmarshal(inst.Dependencies, &oldDeps)
	}

	// Build dependency maps
	oldDepMap := make(map[string]model.ComponentDependency)
	for _, dep := range oldDeps {
		key := dep.ComponentRef
		if key == "" {
			key = dep.ComponentID
		}
		oldDepMap[key] = dep
	}

	newDepMap := make(map[string]*pb.CanvasDependency)
	for _, dep := range spec.Dependencies {
		key := dep.ComponentRef
		if key == "" {
			key = dep.ComponentId
		}
		newDepMap[key] = dep
	}

	// Check for removed dependencies
	for key, oldDep := range oldDepMap {
		if _, exists := newDepMap[key]; !exists {
			changes = append(changes, &DependencyChange{
				DependencyRef: key,
				ChangeType:    ChangeTypeRemoved,
				OldRequired:   oldDep.IsRequired,
			})
		}
	}

	// Check for added and modified dependencies
	for key, newDep := range newDepMap {
		if oldDep, exists := oldDepMap[key]; exists {
			// Check if is_required changed
			if oldDep.IsRequired != newDep.IsRequired {
				changes = append(changes, &DependencyChange{
					DependencyRef: key,
					ChangeType:    ChangeTypeModified,
					OldRequired:   oldDep.IsRequired,
					NewRequired:   newDep.IsRequired,
				})
			}
		} else {
			// New dependency
			changes = append(changes, &DependencyChange{
				DependencyRef: key,
				ChangeType:    ChangeTypeAdded,
				NewRequired:   newDep.IsRequired,
			})
		}
	}

	return changes
}

// buildCreateFieldChanges builds field changes for newly created components.
func buildCreateFieldChanges(spec *pb.CanvasComponentSpec) []*FieldChange {
	changes := make([]*FieldChange, 0)

	// All fields are new
	if spec.Name != "" {
		changes = append(changes, &FieldChange{
			FieldPath:  "name",
			NewValue:   spec.Name,
			ChangeType: ChangeTypeAdded,
		})
	}

	if spec.DisplayName != "" {
		changes = append(changes, &FieldChange{
			FieldPath:  "display_name",
			NewValue:   spec.DisplayName,
			ChangeType: ChangeTypeAdded,
		})
	}

	if spec.ComponentRef != "" {
		changes = append(changes, &FieldChange{
			FieldPath:  "component_ref",
			NewValue:   spec.ComponentRef,
			ChangeType: ChangeTypeAdded,
		})
	}

	if spec.InputConfig != nil {
		configJSON := toJSONString(spec.InputConfig)
		changes = append(changes, &FieldChange{
			FieldPath:  "input_config",
			NewValue:   configJSON,
			ChangeType: ChangeTypeAdded,
		})
	}

	if len(spec.GetCustomAttributes().GetFields()) > 0 {
		changes = append(changes, &FieldChange{
			FieldPath:  "custom_attributes",
			NewValue:   toJSONString(spec.GetCustomAttributes().AsMap()),
			ChangeType: ChangeTypeAdded,
		})
	}

	return changes
}

// buildDeleteFieldChanges builds field changes for deleted components.
func buildDeleteFieldChanges(inst *model.ComponentInstance) []*FieldChange {
	changes := make([]*FieldChange, 0)

	// All fields are removed
	if inst.Name != "" {
		changes = append(changes, &FieldChange{
			FieldPath:  "name",
			OldValue:   inst.Name,
			ChangeType: ChangeTypeRemoved,
		})
	}

	if inst.DisplayName != "" {
		changes = append(changes, &FieldChange{
			FieldPath:  "display_name",
			OldValue:   inst.DisplayName,
			ChangeType: ChangeTypeRemoved,
		})
	}

	if inst.InputConfig != nil {
		changes = append(changes, &FieldChange{
			FieldPath:  "input_config",
			OldValue:   string(inst.InputConfig),
			ChangeType: ChangeTypeRemoved,
		})
	}

	return changes
}

// buildExistingMap builds a map of existing components by component_id.
func buildExistingMap(existing []*model.ComponentInstance) map[string]*model.ComponentInstance {
	m := make(map[string]*model.ComponentInstance)
	for _, inst := range existing {
		m[inst.ComponentID] = inst
	}
	return m
}

// toJSONString converts a value to JSON string.
func toJSONString(v interface{}) string {
	if v == nil {
		return ""
	}
	bytes, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(bytes)
}
