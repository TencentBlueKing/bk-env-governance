// Package environment provides package functionality.
package environment

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestComputeEnhancedCanvasDiff_CreateComponent(t *testing.T) {
	existing := []*model.ComponentInstance{}

	inputConfig, _ := structpb.NewStruct(map[string]interface{}{
		"port": 3306,
		"host": "localhost",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentRef: "mysql",
			Name:         "mysql-prod",
			DisplayName:  "MySQL Production",
			TemplateId:   "tpl-mysql-001",
			InputConfig:  inputConfig,
		},
	}

	diff := computeEnhancedCanvasDiff(existing, specs)

	assert.Equal(t, 1, len(diff.Creates))
	assert.Equal(t, 1, len(diff.ChangeDetails))

	detail := diff.ChangeDetails[0]
	assert.Equal(t, pb.CanvasOperation_CANVAS_OPERATION_CREATE, detail.Operation)
	assert.Equal(t, "mysql", detail.ComponentRef)
	assert.Equal(t, "mysql-prod", detail.Name)
	assert.True(t, len(detail.FieldChanges) > 0)
}

func TestComputeEnhancedCanvasDiff_UpdateComponent(t *testing.T) {
	oldConfig := map[string]interface{}{
		"port": 3306,
		"host": "localhost",
	}
	oldConfigBytes, _ := json.Marshal(oldConfig)

	existing := []*model.ComponentInstance{
		{
			ComponentID: "cmp-001",
			Name:        "mysql-prod",
			DisplayName: "MySQL Production",
			InputConfig: oldConfigBytes,
		},
	}

	newConfig, _ := structpb.NewStruct(map[string]interface{}{
		"port": 3307,
		"host": "localhost",
	})

	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:  "cmp-001",
			ComponentRef: "mysql",
			Name:         "mysql-prod",
			DisplayName:  "MySQL Production",
			InputConfig:  newConfig,
		},
	}

	diff := computeEnhancedCanvasDiff(existing, specs)

	assert.Equal(t, 1, len(diff.Updates))
	assert.Equal(t, 1, len(diff.ChangeDetails))

	detail := diff.ChangeDetails[0]
	assert.Equal(t, pb.CanvasOperation_CANVAS_OPERATION_UPDATE, detail.Operation)
	assert.Equal(t, "cmp-001", detail.ComponentID)
	assert.True(t, len(detail.FieldChanges) > 0)

	// Check for port change
	foundPortChange := false
	for _, fc := range detail.FieldChanges {
		if fc.FieldPath == "input_config.port" {
			foundPortChange = true
			assert.Equal(t, ChangeTypeModified, fc.ChangeType)
			assert.Contains(t, fc.OldValue, "3306")
			assert.Contains(t, fc.NewValue, "3307")
		}
	}
	assert.True(t, foundPortChange, "Should detect port change")
}

func TestComputeEnhancedCanvasDiff_DeleteComponent(t *testing.T) {
	existing := []*model.ComponentInstance{
		{
			ComponentID: "cmp-001",
			Name:        "mysql-prod",
			DisplayName: "MySQL Production",
		},
	}

	specs := []*pb.CanvasComponentSpec{} // Empty canvas

	diff := computeEnhancedCanvasDiff(existing, specs)

	assert.Equal(t, 1, len(diff.Deletes))
	assert.Equal(t, 1, len(diff.ChangeDetails))

	detail := diff.ChangeDetails[0]
	assert.Equal(t, pb.CanvasOperation_CANVAS_OPERATION_DELETE, detail.Operation)
	assert.Equal(t, "cmp-001", detail.ComponentID)
	assert.True(t, len(detail.FieldChanges) > 0)
}

func TestComputeFieldChanges_BasicFields(t *testing.T) {
	inst := &model.ComponentInstance{
		Name:        "mysql-prod",
		DisplayName: "MySQL Production",
		Description: "Production database",
	}

	spec := &pb.CanvasComponentSpec{
		Name:        "mysql-prod-v2",
		DisplayName: "MySQL Production V2",
		Description: "Production database v2",
	}

	changes := computeFieldChanges(inst, spec)

	assert.Equal(t, 3, len(changes))

	// Check name change
	assert.Equal(t, "name", changes[0].FieldPath)
	assert.Equal(t, "mysql-prod", changes[0].OldValue)
	assert.Equal(t, "mysql-prod-v2", changes[0].NewValue)
	assert.Equal(t, ChangeTypeModified, changes[0].ChangeType)
}

func TestComputeConfigChanges_NestedConfig(t *testing.T) {
	oldConfig := map[string]interface{}{
		"database": map[string]interface{}{
			"port": 3306,
			"host": "localhost",
		},
	}
	oldConfigBytes, _ := json.Marshal(oldConfig)

	newConfig, _ := structpb.NewStruct(map[string]interface{}{
		"database": map[string]interface{}{
			"port": 3307,
			"host": "localhost",
		},
	})

	changes := computeConfigChanges(oldConfigBytes, newConfig)

	assert.True(t, len(changes) > 0)

	// Check for port change
	foundPortChange := false
	for _, change := range changes {
		if change.FieldPath == "input_config.database.port" {
			foundPortChange = true
			assert.Equal(t, ChangeTypeModified, change.ChangeType)
		}
	}
	assert.True(t, foundPortChange, "Should detect nested port change")
}

func TestComputeConfigChanges_AddField(t *testing.T) {
	oldConfig := map[string]interface{}{
		"port": 3306,
	}
	oldConfigBytes, _ := json.Marshal(oldConfig)

	newConfig, _ := structpb.NewStruct(map[string]interface{}{
		"port":            3306,
		"max_connections": 100,
	})

	changes := computeConfigChanges(oldConfigBytes, newConfig)

	assert.True(t, len(changes) > 0)

	// Check for added field
	foundAddedField := false
	for _, change := range changes {
		if change.FieldPath == "input_config.max_connections" {
			foundAddedField = true
			assert.Equal(t, ChangeTypeAdded, change.ChangeType)
			assert.Equal(t, "", change.OldValue)
			assert.Contains(t, change.NewValue, "100")
		}
	}
	assert.True(t, foundAddedField, "Should detect added field")
}

func TestComputeConfigChanges_RemoveField(t *testing.T) {
	oldConfig := map[string]interface{}{
		"port":            3306,
		"max_connections": 100,
	}
	oldConfigBytes, _ := json.Marshal(oldConfig)

	newConfig, _ := structpb.NewStruct(map[string]interface{}{
		"port": 3306,
	})

	changes := computeConfigChanges(oldConfigBytes, newConfig)

	assert.True(t, len(changes) > 0)

	// Check for removed field
	foundRemovedField := false
	for _, change := range changes {
		if change.FieldPath == "input_config.max_connections" {
			foundRemovedField = true
			assert.Equal(t, ChangeTypeRemoved, change.ChangeType)
			assert.Contains(t, change.OldValue, "100")
			assert.Equal(t, "", change.NewValue)
		}
	}
	assert.True(t, foundRemovedField, "Should detect removed field")
}

func TestComputeDependencyChanges_AddDependency(t *testing.T) {
	inst := &model.ComponentInstance{
		Dependencies: []byte(`[]`),
	}

	spec := &pb.CanvasComponentSpec{
		Dependencies: []*pb.CanvasDependency{
			{
				ComponentRef: "redis",
				IsRequired:   true,
			},
		},
	}

	changes := computeDependencyChanges(inst, spec)

	assert.Equal(t, 1, len(changes))
	assert.Equal(t, "redis", changes[0].DependencyRef)
	assert.Equal(t, ChangeTypeAdded, changes[0].ChangeType)
	assert.True(t, changes[0].NewRequired)
}

func TestComputeDependencyChanges_RemoveDependency(t *testing.T) {
	oldDeps := []model.ComponentDependency{
		{
			ComponentRef: "redis",
			IsRequired:   true,
		},
	}
	oldDepsBytes, _ := json.Marshal(oldDeps)

	inst := &model.ComponentInstance{
		Dependencies: oldDepsBytes,
	}

	spec := &pb.CanvasComponentSpec{
		Dependencies: []*pb.CanvasDependency{},
	}

	changes := computeDependencyChanges(inst, spec)

	assert.Equal(t, 1, len(changes))
	assert.Equal(t, "redis", changes[0].DependencyRef)
	assert.Equal(t, ChangeTypeRemoved, changes[0].ChangeType)
	assert.True(t, changes[0].OldRequired)
}

func TestComputeDependencyChanges_ModifyDependency(t *testing.T) {
	oldDeps := []model.ComponentDependency{
		{
			ComponentRef: "redis",
			IsRequired:   true,
		},
	}
	oldDepsBytes, _ := json.Marshal(oldDeps)

	inst := &model.ComponentInstance{
		Dependencies: oldDepsBytes,
	}

	spec := &pb.CanvasComponentSpec{
		Dependencies: []*pb.CanvasDependency{
			{
				ComponentRef: "redis",
				IsRequired:   false, // Changed from true to false
			},
		},
	}

	changes := computeDependencyChanges(inst, spec)

	assert.Equal(t, 1, len(changes))
	assert.Equal(t, "redis", changes[0].DependencyRef)
	assert.Equal(t, ChangeTypeModified, changes[0].ChangeType)
	assert.True(t, changes[0].OldRequired)
	assert.False(t, changes[0].NewRequired)
}

func TestCompareConfigArray(t *testing.T) {
	changes := make([]*FieldChange, 0)

	oldArr := []interface{}{1, 2, 3}
	newArr := []interface{}{1, 2, 3, 4}

	compareConfigArray("test_array", oldArr, newArr, &changes)

	assert.Equal(t, 1, len(changes))
	assert.Equal(t, "test_array", changes[0].FieldPath)
	assert.Equal(t, ChangeTypeModified, changes[0].ChangeType)
}

func TestToJSONString(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected string
	}{
		{
			name:     "nil value",
			input:    nil,
			expected: "",
		},
		{
			name:     "string value",
			input:    "test",
			expected: `"test"`,
		},
		{
			name:     "number value",
			input:    123,
			expected: "123",
		},
		{
			name:     "map value",
			input:    map[string]interface{}{"key": "value"},
			expected: `{"key":"value"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := toJSONString(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestBuildExistingMap(t *testing.T) {
	existing := []*model.ComponentInstance{
		{ComponentID: "cmp-001", Name: "mysql"},
		{ComponentID: "cmp-002", Name: "redis"},
	}

	m := buildExistingMap(existing)

	assert.Equal(t, 2, len(m))
	assert.Equal(t, "mysql", m["cmp-001"].Name)
	assert.Equal(t, "redis", m["cmp-002"].Name)
}
