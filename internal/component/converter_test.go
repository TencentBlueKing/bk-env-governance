// Package component provides package functionality.
package component

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ==================== proto 依赖转换测试 ====================

func TestConvertProtoDepsToSimpleDeps_Nil(t *testing.T) {
	if convertProtoDepsToSimpleDeps(nil) != nil {
		t.Fatal("nil input should return nil")
	}
}

func TestConvertProtoDepsToSimpleDeps_Slice(t *testing.T) {
	got := convertProtoDepsToSimpleDeps([]*pb.ComponentDependency{
		{ComponentId: "c1", ComponentRef: "r1", IsRequired: true},
		{ComponentId: "c2", ComponentRef: "r2", IsRequired: false},
	})
	if len(got) != 2 {
		t.Fatalf("len=%d", len(got))
	}
	if got[0] != (depgraph.SimpleDependency{ID: "c1", Ref: "r1", Required: true}) {
		t.Errorf("got %#v", got[0])
	}
}

func TestConvertProtoDepsToModelDeps_Nil(t *testing.T) {
	if convertProtoDepsToModelDeps(nil) != nil {
		t.Fatal("nil input should return nil")
	}
}

func TestConvertProtoDepsToModelDeps_Slice(t *testing.T) {
	got := convertProtoDepsToModelDeps([]*pb.ComponentDependency{
		{ComponentId: "c1", ComponentRef: "ref", IsRequired: true},
	})
	if len(got) != 1 || got[0].ComponentID != "c1" || got[0].ComponentRef != "ref" || !got[0].IsRequired {
		t.Fatalf("got %#v", got[0])
	}
}

// ==================== JSONToStruct / StructToJSON 测试 ====================

func TestJSONToStruct_Nil(t *testing.T) {
	result := JSONToStruct(nil)
	if result != nil {
		t.Error("nil JSON 应该返回 nil Struct")
	}
}

func TestJSONToStruct_InvalidJSON(t *testing.T) {
	if JSONToStruct(model.JSON([]byte("{"))) != nil {
		t.Error("非法 JSON 应返回 nil")
	}
}

func TestJSONToStruct_ValidJSON(t *testing.T) {
	data := map[string]any{"host": "localhost", "port": float64(3306)}
	jsonBytes, _ := json.Marshal(data)

	result := JSONToStruct(model.JSON(jsonBytes))
	if result == nil {
		t.Fatal("合法 JSON 不应该返回 nil")
	}

	m := result.AsMap()
	if m["host"] != "localhost" {
		t.Errorf("host 应该为 localhost，实际为 %v", m["host"])
	}
	if m["port"] != float64(3306) {
		t.Errorf("port 应该为 3306，实际为 %v", m["port"])
	}
}

func TestStructToJSON_Nil(t *testing.T) {
	result := StructToJSON(nil)
	if result != nil {
		t.Error("nil Struct 应该返回 nil JSON")
	}
}

func TestStructToJSON_ValidStruct(t *testing.T) {
	s, err := structpb.NewStruct(map[string]any{
		"host": "localhost",
		"port": float64(3306),
	})
	if err != nil {
		t.Fatalf("创建 Struct 失败: %v", err)
	}

	result := StructToJSON(s)
	if result == nil {
		t.Fatal("合法 Struct 不应该返回 nil JSON")
	}

	var m map[string]any
	if err := json.Unmarshal(result, &m); err != nil {
		t.Fatalf("反序列化 JSON 失败: %v", err)
	}
	if m["host"] != "localhost" {
		t.Errorf("host 应该为 localhost，实际为 %v", m["host"])
	}
}

func TestJSONToStruct_RoundTrip(t *testing.T) {
	original := map[string]any{
		"version": "8.0",
		"resources": map[string]any{
			"cpu":    "4 cores",
			"memory": "8Gi",
		},
	}
	jsonBytes, _ := json.Marshal(original)

	// JSON -> Struct -> JSON
	s := JSONToStruct(model.JSON(jsonBytes))
	if s == nil {
		t.Fatal("转换 Struct 不应该为 nil")
	}
	resultJSON := StructToJSON(s)
	if resultJSON == nil {
		t.Fatal("转回 JSON 不应该为 nil")
	}

	var result map[string]any
	if err := json.Unmarshal(resultJSON, &result); err != nil {
		t.Fatalf("反序列化失败: %v", err)
	}
	if result["version"] != "8.0" {
		t.Errorf("version 应该为 8.0，实际为 %v", result["version"])
	}
}

// ==================== TemplateToProto 测试 ====================

func TestTemplateToProto_Nil(t *testing.T) {
	result := TemplateToProto(nil)
	if result != nil {
		t.Error("nil model 应该返回 nil proto")
	}
}

func TestTemplateToProto_WithSchema(t *testing.T) {
	inputSchema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"version": map[string]any{"type": "string"},
		},
	})
	outputSchema, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"host": map[string]any{"type": "string"},
			"port": map[string]any{"type": "integer"},
		},
	})

	now := time.Now()
	template := &model.ComponentTemplate{
		BaseModel:    model.BaseModel{ID: 1},
		TemplateID:   "tpl-test-001",
		SpaceID:      "space-001",
		Name:         "mysql-k8s",
		Version:      "1.0.0",
		InputSchema:  model.JSON(inputSchema),
		OutputSchema: model.JSON(outputSchema),
		Status:       "published",
		Enabled:      true,
	}
	template.CreatedAt = now
	template.UpdatedAt = now

	pb := TemplateToProto(template)
	if pb == nil {
		t.Fatal("转换结果不应该为 nil")
	} else {
		// 校验 Schema 字段被正确转换
		if pb.InputSchema == nil {
			t.Error("InputSchema 不应该为 nil")
		} else {
			m := pb.InputSchema.AsMap()
			if m["type"] != "object" {
				t.Errorf("InputSchema type 应该为 object，实际为 %v", m["type"])
			}
		}
		if pb.OutputSchema == nil {
			t.Error("OutputSchema 不应该为 nil")
		}
	}
}

func TestTemplateToProto_WithoutSchema(t *testing.T) {
	now := time.Now()
	template := &model.ComponentTemplate{
		BaseModel:  model.BaseModel{ID: 1},
		TemplateID: "tpl-test-002",
		Name:       "redis",
		Version:    "1.0.0",
		Status:     "draft",
	}
	template.CreatedAt = now
	template.UpdatedAt = now

	pb := TemplateToProto(template)
	if pb == nil {
		t.Fatal("转换结果不应该为 nil")
	} else {
		if pb.InputSchema != nil {
			t.Error("未设置 InputSchema 时应该为 nil")
		}
		if pb.OutputSchema != nil {
			t.Error("未设置 OutputSchema 时应该为 nil")
		}
	}
}

// ==================== InstanceToProto 测试 ====================

// TestInstanceToProto_CustomAttributes_WithData 验证实例带属性数据时，
// InstanceToProto 映射后 proto.GetCustomAttributes() 包含正确的键值。
func TestInstanceToProto_CustomAttributes_WithData(t *testing.T) {
	attrsJSON, _ := json.Marshal(map[string]string{"维护者": "张三"})
	now := time.Now()
	instance := &model.ComponentInstance{
		BaseModel:        model.BaseModel{ID: 10},
		ComponentID:      "c-attr-1",
		CustomAttributes: model.JSON(attrsJSON),
	}
	instance.CreatedAt = now
	instance.UpdatedAt = now

	result := InstanceToProto(instance)
	require.NotNil(t, result)

	// CustomAttributes 必须非 nil 且包含正确键值
	got := result.GetCustomAttributes()
	require.NotNil(t, got, "带属性的实例，CustomAttributes 不应为 nil")
	val, ok := got.Fields["维护者"]
	require.True(t, ok, "应包含键 '维护者'")
	assert.Equal(t, "张三", val.GetStringValue())
}

// TestInstanceToProto_CustomAttributes_NullColumn 验证 model.CustomAttributes 为 nil（NULL 列）时，
// proto.GetCustomAttributes() 为 nil，不得返回空对象，以区分「列缺失」与「主动清空」语义。
func TestInstanceToProto_CustomAttributes_NullColumn(t *testing.T) {
	now := time.Now()
	instance := &model.ComponentInstance{
		BaseModel:        model.BaseModel{ID: 11},
		ComponentID:      "c-attr-2",
		CustomAttributes: nil, // NULL 列
	}
	instance.CreatedAt = now
	instance.UpdatedAt = now

	result := InstanceToProto(instance)
	require.NotNil(t, result)
	assert.Nil(t, result.GetCustomAttributes(), "NULL 列应映射为 nil，不得返回非 nil 空 Struct")
}

// TestInstanceToProto_CustomAttributes_EmptyJSON 验证 model.CustomAttributes 为 `{}`（已主动清空）时，
// proto.GetCustomAttributes() 非 nil 且 Fields 为空（0 条），与 NULL 语义不同。
func TestInstanceToProto_CustomAttributes_EmptyJSON(t *testing.T) {
	now := time.Now()
	instance := &model.ComponentInstance{
		BaseModel:        model.BaseModel{ID: 12},
		ComponentID:      "c-attr-3",
		CustomAttributes: model.JSON(`{}`),
	}
	instance.CreatedAt = now
	instance.UpdatedAt = now

	result := InstanceToProto(instance)
	require.NotNil(t, result)
	got := result.GetCustomAttributes()
	require.NotNil(t, got, "空 JSON `{}` 应映射为非 nil 空 Struct（不是 nil）")
	assert.Empty(t, got.Fields, "空 JSON 对象对应的 Struct Fields 应为空（len==0）")
}

func TestInstanceToProto_Nil(t *testing.T) {
	result := InstanceToProto(nil)
	if result != nil {
		t.Error("nil model 应该返回 nil proto")
	}
}

func TestInstanceToProto_WithConfigAndValues(t *testing.T) {
	// 测试场景：组件实例转换为 proto 时，应透传普通输出值但过滤内部输出字段
	// 前置条件：OutputValues 同时包含业务输出和内部元数据字段
	// 输入数据：ComponentInstance 模型
	// 预期结果：proto.OutputValues 保留业务字段，移除 manage_type/provider/task_status
	inputConfig, _ := json.Marshal(map[string]any{
		"version": "8.0",
		"resources": map[string]any{
			"cpu": "4 cores", "memory": "8Gi",
		},
	})
	outputValues, _ := json.Marshal(map[string]any{
		"host":        "mysql.svc.cluster.local",
		"port":        float64(3306),
		"manage_type": "MANAGED_CLUSTER",
		"provider":    "tencentCloud",
		"task_status": "INITIALIZING",
	})

	now := time.Now()
	envID := uint64(100)
	instance := &model.ComponentInstance{
		BaseModel:       model.BaseModel{ID: 1},
		ComponentID:     "cmp-test-001",
		SpaceID:         "space-001",
		EnvironmentID:   &envID,
		TemplateID:      "tpl-test-001",
		TemplateVersion: "1.0.0",
		Name:            "mysql-prod",
		InstanceType:    "managed",
		InputConfig:     model.JSON(inputConfig),
		OutputValues:    model.JSON(outputValues),
		Status:          "failed",
		StatusMessage:   "plugin API call failed: timeout",
		HealthStatus:    "healthy",
	}
	instance.CreatedAt = now
	instance.UpdatedAt = now

	pb := InstanceToProto(instance)
	if pb == nil {
		t.Fatal("转换结果不应该为 nil")
	} else {
		if pb.ComponentRef != "" {
			t.Errorf("实例级 component_ref 不应再对外暴露，实际为 %q", pb.ComponentRef)
		}

		// 校验 InputConfig 转换
		if pb.InputConfig == nil {
			t.Error("InputConfig 不应该为 nil")
		} else {
			m := pb.InputConfig.AsMap()
			if m["version"] != "8.0" {
				t.Errorf("InputConfig version 应该为 8.0，实际为 %v", m["version"])
			}
		}

		// 校验 OutputValues 转换
		if pb.OutputValues == nil {
			t.Error("OutputValues 不应该为 nil")
		} else {
			m := pb.OutputValues.AsMap()
			if m["host"] != "mysql.svc.cluster.local" {
				t.Errorf("OutputValues host 应该为 mysql.svc.cluster.local，实际为 %v", m["host"])
			}
			if m["port"] != float64(3306) {
				t.Errorf("OutputValues port 应该为 3306，实际为 %v", m["port"])
			}
			for _, key := range []string{"manage_type", "provider", "task_status"} {
				if _, ok := m[key]; ok {
					t.Errorf("OutputValues 不应包含内部字段 %s", key)
				}
			}
		}

		// 校验 EnvironmentID 转换
		if pb.EnvironmentId != "100" {
			t.Errorf("EnvironmentId 应该为 '100'，实际为 '%s'", pb.EnvironmentId)
		}

		// 校验 StatusMessage 映射
		if pb.StatusMessage != "plugin API call failed: timeout" {
			t.Errorf("StatusMessage 应该为 'plugin API call failed: timeout'，实际为 '%s'", pb.StatusMessage)
		}
	}
}

func TestInstanceToProto_WithoutConfigAndValues(t *testing.T) {
	now := time.Now()
	instance := &model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 1},
		ComponentID: "cmp-test-002",
		Name:        "redis-prod",
		Status:      "creating",
	}
	instance.CreatedAt = now
	instance.UpdatedAt = now

	pb := InstanceToProto(instance)
	if pb == nil {
		t.Fatal("转换结果不应该为 nil")
	} else {
		if pb.InputConfig != nil {
			t.Error("未设置 InputConfig 时应该为 nil")
		}
		if pb.OutputValues != nil {
			t.Error("未设置 OutputValues 时应该为 nil")
		}
	}
}

func TestInstanceToProto_WithDependencies(t *testing.T) {
	deps := []model.ComponentDependency{
		{
			ComponentID:  "cmp-dep-mysql",
			ComponentRef: "mysql",
			IsRequired:   true,
		},
		{
			ComponentID:  "cmp-dep-redis",
			ComponentRef: "redis",
			IsRequired:   false,
		},
	}
	depsJSON, _ := json.Marshal(deps)

	now := time.Now()
	envID := uint64(100)
	instance := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 1},
		ComponentID:   "cmp-test-deps",
		SpaceID:       "space-001",
		EnvironmentID: &envID,
		Name:          "app-with-deps",
		Status:        "running",
		Dependencies:  model.JSON(depsJSON),
	}
	instance.CreatedAt = now
	instance.UpdatedAt = now

	pb := InstanceToProto(instance)
	if pb == nil {
		t.Fatal("转换结果不应该为 nil")
	} else {
		if pb.ComponentRef != "" {
			t.Errorf("实例级 component_ref 不应再对外暴露，实际为 %q", pb.ComponentRef)
		}
		if pb.Dependencies == nil {
			t.Fatal("Dependencies 不应该为 nil")
		}
		if len(pb.Dependencies) != 2 {
			t.Fatalf("应该有 2 个依赖，实际有 %d 个", len(pb.Dependencies))
		}
		if pb.Dependencies[0].ComponentId != "cmp-dep-mysql" {
			t.Errorf("第一个依赖 ComponentId 应该为 cmp-dep-mysql，实际为 %s", pb.Dependencies[0].ComponentId)
		}
		if pb.Dependencies[0].ComponentRef != "mysql" {
			t.Errorf("第一个依赖 ComponentRef 应该为 mysql，实际为 %s", pb.Dependencies[0].ComponentRef)
		}
		if !pb.Dependencies[0].IsRequired {
			t.Error("第一个依赖 IsRequired 应该为 true")
		}
		if pb.Dependencies[1].ComponentId != "cmp-dep-redis" {
			t.Errorf("第二个依赖 ComponentId 应该为 cmp-dep-redis，实际为 %s", pb.Dependencies[1].ComponentId)
		}
		if pb.Dependencies[1].IsRequired {
			t.Error("第二个依赖 IsRequired 应该为 false")
		}
	}
}

func TestInstanceToProto_WithNilDependencies(t *testing.T) {
	now := time.Now()
	instance := &model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 1},
		ComponentID: "cmp-test-no-deps",
		Name:        "app-no-deps",
		Status:      "running",
	}
	instance.CreatedAt = now
	instance.UpdatedAt = now

	pb := InstanceToProto(instance)
	if pb == nil {
		t.Fatal("转换结果不应该为 nil")
	} else {
		if pb.Dependencies != nil {
			t.Errorf("未设置 Dependencies 时应该为 nil，实际长度为 %d", len(pb.Dependencies))
		}
	}
}

// ==================== dependenciesToProto 测试 ====================

func TestDependenciesToProto_Nil(t *testing.T) {
	result := dependenciesToProto(nil)
	if result != nil {
		t.Error("nil JSON 应该返回 nil")
	}
}

func TestDependenciesToProto_Empty(t *testing.T) {
	result := dependenciesToProto(model.JSON{})
	if result != nil {
		t.Error("空 JSON 应该返回 nil")
	}
}

func TestDependenciesToProto_InvalidJSON(t *testing.T) {
	result := dependenciesToProto(model.JSON([]byte("not-json")))
	if result != nil {
		t.Error("非法 JSON 应该返回 nil")
	}
}

func TestDependenciesToProto_EmptyArray(t *testing.T) {
	jsonBytes, _ := json.Marshal([]model.ComponentDependency{})
	result := dependenciesToProto(model.JSON(jsonBytes))
	if result == nil {
		t.Fatal("空数组不应该返回 nil")
	}
	if len(result) != 0 {
		t.Errorf("空数组应该返回长度为 0 的切片，实际为 %d", len(result))
	}
}

func TestDependenciesToProto_SingleDependency(t *testing.T) {
	deps := []model.ComponentDependency{
		{
			ComponentID:  "cmp-dep-001",
			ComponentRef: "mysql",
			IsRequired:   true,
		},
	}
	jsonBytes, _ := json.Marshal(deps)

	result := dependenciesToProto(model.JSON(jsonBytes))
	if result == nil {
		t.Fatal("转换结果不应该为 nil")
	}
	if len(result) != 1 {
		t.Fatalf("应该有 1 个依赖，实际有 %d 个", len(result))
	}
	if result[0].ComponentId != "cmp-dep-001" {
		t.Errorf("ComponentId 应该为 cmp-dep-001，实际为 %s", result[0].ComponentId)
	}
	if result[0].ComponentRef != "mysql" {
		t.Errorf("ComponentRef 应该为 mysql，实际为 %s", result[0].ComponentRef)
	}
	if !result[0].IsRequired {
		t.Error("IsRequired 应该为 true")
	}
}

func TestDependenciesToProto_MultipleDependencies(t *testing.T) {
	deps := []model.ComponentDependency{
		{
			ComponentID:  "cmp-dep-001",
			ComponentRef: "mysql",
			IsRequired:   true,
		},
		{
			ComponentID:  "cmp-dep-002",
			ComponentRef: "redis",
			IsRequired:   false,
		},
	}
	jsonBytes, _ := json.Marshal(deps)

	result := dependenciesToProto(model.JSON(jsonBytes))
	if result == nil {
		t.Fatal("转换结果不应该为 nil")
	}
	if len(result) != 2 {
		t.Fatalf("应该有 2 个依赖，实际有 %d 个", len(result))
	}
	if result[0].ComponentId != "cmp-dep-001" {
		t.Errorf("第一个依赖 ComponentId 应该为 cmp-dep-001，实际为 %s", result[0].ComponentId)
	}
	if result[1].ComponentId != "cmp-dep-002" {
		t.Errorf("第二个依赖 ComponentId 应该为 cmp-dep-002，实际为 %s", result[1].ComponentId)
	}
	if result[1].IsRequired {
		t.Error("第二个依赖 IsRequired 应该为 false")
	}
}

func TestDependenciesToProto_WithMappings_MappingsIgnored(t *testing.T) {
	deps := []model.ComponentDependency{
		{
			ComponentID:  "cmp-dep-001",
			ComponentRef: "mysql",
			IsRequired:   true,
			Mappings: []model.DependencyMapping{
				{
					TargetField:      "db_host",
					SourceExpression: "{{ .mysql.host }}",
				},
			},
		},
	}
	jsonBytes, _ := json.Marshal(deps)

	result := dependenciesToProto(model.JSON(jsonBytes))
	if result == nil {
		t.Fatal("转换结果不应该为 nil")
	}
	if len(result) != 1 {
		t.Fatalf("应该有 1 个依赖，实际有 %d 个", len(result))
	}
	if result[0].ComponentId != "cmp-dep-001" {
		t.Errorf("ComponentId 应该为 cmp-dep-001，实际为 %s", result[0].ComponentId)
	}
	if result[0].ComponentRef != "mysql" {
		t.Errorf("ComponentRef 应该为 mysql，实际为 %s", result[0].ComponentRef)
	}
	if !result[0].IsRequired {
		t.Error("IsRequired 应该为 true")
	}
}

// ==================== ParseID 测试 ====================

func TestParseID_Valid(t *testing.T) {
	id, err := ParseID("123")
	if err != nil {
		t.Fatalf("解析合法 ID 失败: %v", err)
	}
	if id != 123 {
		t.Errorf("期望 123，实际 %d", id)
	}
}

func TestParseID_Invalid(t *testing.T) {
	_, err := ParseID("")
	if err == nil {
		t.Error("空字符串应该返回错误")
	}

	_, err = ParseID("abc")
	if err == nil {
		t.Error("非数字应该返回错误")
	}

	_, err = ParseID("0")
	if err == nil {
		t.Error("0 应该返回错误")
	}
}

func TestTemplatesToProto_AndInstancesToProto(t *testing.T) {
	tpls := []*model.ComponentTemplate{
		{BaseModel: model.BaseModel{ID: 1}, TemplateID: "t1", Name: "n1", Version: "1.0.0"},
		nil,
	}
	out := TemplatesToProto(tpls)
	if len(out) != 2 || out[0].TemplateId != "t1" || out[1] != nil {
		t.Fatalf("templates: %#v", out)
	}
	envID := uint64(5)
	insts := []*model.ComponentInstance{
		{BaseModel: model.BaseModel{ID: 2}, ComponentID: "c1", Name: "i1", EnvironmentID: &envID},
		nil,
	}
	pbins := InstancesToProto(insts)
	if len(pbins) != 2 || pbins[0].ComponentId != "c1" || pbins[1] != nil {
		t.Fatalf("instances: %#v", pbins)
	}
}

func TestInstanceTypesProtoToJSON_AndJSONToInstanceTypesProto(t *testing.T) {
	j, err := InstanceTypesProtoToJSON(map[string]*pb.InstanceTypeDefinition{
		"default": {Title: "Default"},
	})
	if err != nil || len(j) == 0 {
		t.Fatalf("marshal: %v %s", err, j)
	}
	back, err := JSONToInstanceTypesProto(j)
	if err != nil || back["default"].GetTitle() != "Default" {
		t.Fatalf("roundtrip: %v %#v", err, back)
	}
	if _, err := JSONToInstanceTypesProto(model.JSON(`not-json`)); err == nil {
		t.Fatal("invalid json expected error")
	}
	if _, err := JSONToInstanceTypesProto(model.JSON(`{"x":123}`)); err == nil {
		t.Fatal("invalid inner expected error")
	}
}

func TestInstanceTypesJSONRoundTrip_KeepsCustomActions(t *testing.T) {
	j, err := InstanceTypesProtoToJSON(map[string]*pb.InstanceTypeDefinition{
		"managed": {Lifecycle: &pb.InstanceLifecycle{
			CustomActions: []*pb.CustomAction{
				{Name: "truncate", ApplicableStatus: []string{"running"}, TimeoutSeconds: 1800},
			},
		}},
	})
	require.NoError(t, err)

	back, err := JSONToInstanceTypesProto(j)
	require.NoError(t, err)
	actions := back["managed"].GetLifecycle().GetCustomActions()
	require.Len(t, actions, 1)
	assert.Equal(t, "truncate", actions[0].GetName())
	assert.Equal(t, []string{"running"}, actions[0].GetApplicableStatus())
	assert.Equal(t, int32(1800), actions[0].GetTimeoutSeconds())
}
