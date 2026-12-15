// Package environment provides package functionality.
package environment

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

// ─── 自定义属性三态比较 ──────────────────────────────────────────────────────
//
//   1. spec.CustomAttributes == nil → 不参与比较，Unchanged
//   2. spec 空对象 + 实例有属性 → Updates
//   3. spec 空对象 + 实例 0 条（NULL / {}）→ Unchanged
//   4. 非空属性语义相等 → Unchanged；语义不等 → Updates

// 场景 1：spec 属性字段缺失（nil）时不参与比较，实例即使有属性也判为 Unchanged
func TestHasChanges_CustomAttributes_SpecNil_InstHasAttrs_Unchanged(t *testing.T) {
	inst := &model.ComponentInstance{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: model.JSON(`{"env":"prod"}`),
	}
	spec := &pb.CanvasComponentSpec{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: nil, // 字段缺失：不参与比较
	}
	assert.False(t, hasChanges(inst, spec), "spec.CustomAttributes 为 nil 时不参与比较，应为 Unchanged")
}

// 场景 2：spec 空对象 + 实例有属性 → 判为变更（Updates）
func TestHasChanges_CustomAttributes_SpecEmptyStruct_InstHasAttrs_Updates(t *testing.T) {
	inst := &model.ComponentInstance{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: model.JSON(`{"env":"prod"}`),
	}
	emptyStruct, _ := structpb.NewStruct(map[string]interface{}{})
	spec := &pb.CanvasComponentSpec{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: emptyStruct,
	}
	assert.True(t, hasChanges(inst, spec), "spec 空对象 + 实例有属性 → 应判为 Updates")
}

// 场景 3a：spec 空对象 + 实例 NULL（0 条）→ Unchanged
func TestHasChanges_CustomAttributes_SpecEmptyStruct_InstNullAttrs_Unchanged(t *testing.T) {
	inst := &model.ComponentInstance{
		Name:        "mysql-main",
		DisplayName: "MySQL",
		Description: "desc",
		// CustomAttributes 为 nil（数据库 NULL）
	}
	emptyStruct, _ := structpb.NewStruct(map[string]interface{}{})
	spec := &pb.CanvasComponentSpec{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: emptyStruct,
	}
	assert.False(t, hasChanges(inst, spec), "spec 空对象 + 实例 NULL → 应为 Unchanged")
}

// 场景 3b：spec 空对象 + 实例空 JSON 对象（{}）→ Unchanged
func TestHasChanges_CustomAttributes_SpecEmptyStruct_InstEmptyObj_Unchanged(t *testing.T) {
	inst := &model.ComponentInstance{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: model.JSON(`{}`),
	}
	emptyStruct, _ := structpb.NewStruct(map[string]interface{}{})
	spec := &pb.CanvasComponentSpec{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: emptyStruct,
	}
	assert.False(t, hasChanges(inst, spec), "spec 空对象 + 实例空 JSON 对象 → 应为 Unchanged（归一化）")
}

// 场景 4a：非空属性语义相等 → Unchanged
func TestHasChanges_CustomAttributes_NonEmpty_SemanticEqual_Unchanged(t *testing.T) {
	// 故意用不同键顺序，验证语义比较（非字节比较）
	inst := &model.ComponentInstance{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: model.JSON(`{"owner":"team-a","env":"prod"}`),
	}
	specAttrs, _ := structpb.NewStruct(map[string]interface{}{
		"env":   "prod",
		"owner": "team-a",
	})
	spec := &pb.CanvasComponentSpec{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: specAttrs,
	}
	assert.False(t, hasChanges(inst, spec), "非空属性语义相等 → 应为 Unchanged")
}

// 场景 4b：非空属性语义不等 → Updates
func TestHasChanges_CustomAttributes_NonEmpty_SemanticNotEqual_Updates(t *testing.T) {
	inst := &model.ComponentInstance{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: model.JSON(`{"env":"dev"}`),
	}
	specAttrs, _ := structpb.NewStruct(map[string]interface{}{
		"env": "prod",
	})
	spec := &pb.CanvasComponentSpec{
		Name:             "mysql-main",
		DisplayName:      "MySQL",
		Description:      "desc",
		CustomAttributes: specAttrs,
	}
	assert.True(t, hasChanges(inst, spec), "非空属性语义不等 → 应为 Updates")
}

// 通过 computeEnhancedCanvasDiff 端到端验证：spec 属性缺失时已落库属性不影响 Unchanged 分类
func TestComputeEnhancedCanvasDiff_CustomAttributes_SpecNil_Unchanged(t *testing.T) {
	attrsJSON, _ := json.Marshal(map[string]interface{}{"env": "prod"})
	existing := []*model.ComponentInstance{
		{
			ComponentID:      "cmp-001",
			Name:             "mysql-main",
			DisplayName:      "MySQL",
			Description:      "desc",
			CustomAttributes: model.JSON(attrsJSON),
		},
	}
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:      "cmp-001",
			ComponentRef:     "mysql",
			Name:             "mysql-main",
			DisplayName:      "MySQL",
			Description:      "desc",
			CustomAttributes: nil, // 缺失
		},
	}
	diff := computeEnhancedCanvasDiff(existing, specs)
	assert.Equal(t, 0, len(diff.Updates), "spec 属性缺失 → 不应落入 Updates")
	assert.Equal(t, 1, len(diff.Unchanged), "spec 属性缺失 → 应落入 Unchanged")
}

// 变更明细必须能说清属性改了什么：hasChanges 判为变更时，computeFieldChanges 不得为空，
// 否则误清空属性在变更日志里只留下一条无内容的 UPDATE。
func TestComputeFieldChanges_CustomAttributes(t *testing.T) {
	specWith := func(attrs map[string]interface{}) *pb.CanvasComponentSpec {
		s, err := structpb.NewStruct(attrs)
		require.NoError(t, err)
		return &pb.CanvasComponentSpec{CustomAttributes: s}
	}

	t.Run("清空标记为 removed 并保留原值", func(t *testing.T) {
		inst := &model.ComponentInstance{CustomAttributes: model.JSON(`{"env":"prod"}`)}
		changes := computeFieldChanges(inst, specWith(map[string]interface{}{}))

		require.Len(t, changes, 1)
		assert.Equal(t, "custom_attributes", changes[0].FieldPath)
		assert.Equal(t, ChangeTypeRemoved, changes[0].ChangeType)
		assert.JSONEq(t, `{"env":"prod"}`, changes[0].OldValue)
		assert.JSONEq(t, `{}`, changes[0].NewValue)
	})

	t.Run("首次录入标记为 added", func(t *testing.T) {
		inst := &model.ComponentInstance{}
		changes := computeFieldChanges(inst, specWith(map[string]interface{}{"env": "prod"}))

		require.Len(t, changes, 1)
		assert.Equal(t, ChangeTypeAdded, changes[0].ChangeType)
		assert.JSONEq(t, `{"env":"prod"}`, changes[0].NewValue)
	})

	t.Run("改值标记为 modified", func(t *testing.T) {
		inst := &model.ComponentInstance{CustomAttributes: model.JSON(`{"env":"dev"}`)}
		changes := computeFieldChanges(inst, specWith(map[string]interface{}{"env": "prod"}))

		require.Len(t, changes, 1)
		assert.Equal(t, ChangeTypeModified, changes[0].ChangeType)
	})

	t.Run("spec 省略字段时不产生变更项", func(t *testing.T) {
		inst := &model.ComponentInstance{CustomAttributes: model.JSON(`{"env":"prod"}`)}
		assert.Empty(t, computeFieldChanges(inst, &pb.CanvasComponentSpec{}))
	})
}

// 通过 computeEnhancedCanvasDiff 端到端验证：spec 空对象 + 实例有属性 → Updates
func TestComputeEnhancedCanvasDiff_CustomAttributes_SpecEmpty_InstHasAttrs_Updates(t *testing.T) {
	attrsJSON, _ := json.Marshal(map[string]interface{}{"env": "prod"})
	existing := []*model.ComponentInstance{
		{
			ComponentID:      "cmp-001",
			Name:             "mysql-main",
			DisplayName:      "MySQL",
			Description:      "desc",
			CustomAttributes: model.JSON(attrsJSON),
		},
	}
	emptyStruct, _ := structpb.NewStruct(map[string]interface{}{})
	specs := []*pb.CanvasComponentSpec{
		{
			ComponentId:      "cmp-001",
			ComponentRef:     "mysql",
			Name:             "mysql-main",
			DisplayName:      "MySQL",
			Description:      "desc",
			CustomAttributes: emptyStruct,
		},
	}
	diff := computeEnhancedCanvasDiff(existing, specs)
	assert.Equal(t, 1, len(diff.Updates), "spec 空对象 + 实例有属性 → 应落入 Updates")
	assert.Equal(t, 0, len(diff.Unchanged))
}
