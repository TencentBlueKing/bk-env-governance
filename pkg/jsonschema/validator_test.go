// Package jsonschema provides package functionality.
package jsonschema

import (
	"testing"
)

// ==================== ValidateSchema 测试 ====================

func TestValidateSchema_Empty(t *testing.T) {
	result := ValidateSchema(nil)
	if !result.Valid {
		t.Error("空 schema 应该通过校验")
	}
	result = ValidateSchema(map[string]any{})
	if !result.Valid {
		t.Error("空 map schema 应该通过校验")
	}
}

func TestValidateSchema_ValidObjectSchema(t *testing.T) {
	schema := map[string]any{
		"type":     "object",
		"required": []any{"name", "version"},
		"properties": map[string]any{
			"name":    map[string]any{"type": "string"},
			"version": map[string]any{"type": "string", "enum": []any{"5.7", "8.0"}},
			"port":    map[string]any{"type": "integer"},
		},
	}
	result := ValidateSchema(schema)
	if !result.Valid {
		t.Errorf("合法 schema 应该通过校验，错误: %v", result.ErrorMessages())
	}
}

func TestValidateSchema_InvalidType(t *testing.T) {
	schema := map[string]any{
		"type": "unknown_type",
	}
	result := ValidateSchema(schema)
	if result.Valid {
		t.Error("无效类型应该校验失败")
	}
}

func TestValidateSchema_NestedObjectSchema(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"resources": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"cpu":    map[string]any{"type": "string"},
					"memory": map[string]any{"type": "string"},
				},
			},
		},
	}
	result := ValidateSchema(schema)
	if !result.Valid {
		t.Errorf("嵌套 schema 应该通过校验，错误: %v", result.ErrorMessages())
	}
}

func TestValidateSchema_ArrayWithItems(t *testing.T) {
	schema := map[string]any{
		"type": "array",
		"items": map[string]any{
			"type": "string",
		},
	}
	result := ValidateSchema(schema)
	if !result.Valid {
		t.Errorf("带 items 的 array schema 应该通过校验，错误: %v", result.ErrorMessages())
	}
}

func TestValidateSchema_MapWithAdditionalProperties(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"additionalProperties": map[string]any{
			"type": "string",
		},
	}
	result := ValidateSchema(schema)
	if !result.Valid {
		t.Errorf("map 类型 schema 应该通过校验，错误: %v", result.ErrorMessages())
	}
}

// ==================== ValidateData 基础类型测试 ====================

func TestValidateData_StringType(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
		},
	}

	// 合法数据
	result := ValidateData(schema, map[string]any{"name": "test"})
	if !result.Valid {
		t.Errorf("合法 string 数据应该通过校验，错误: %v", result.ErrorMessages())
	}

	// 类型错误
	result = ValidateData(schema, map[string]any{"name": 123})
	if result.Valid {
		t.Error("数值传给 string 字段应该校验失败")
	}
}

func TestValidateData_IntegerType(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"port": map[string]any{"type": "integer"},
		},
	}

	// 合法整数（JSON 解析后为 float64）
	result := ValidateData(schema, map[string]any{"port": float64(3306)})
	if !result.Valid {
		t.Errorf("合法整数应该通过校验，错误: %v", result.ErrorMessages())
	}

	// 浮点数不是整数
	result = ValidateData(schema, map[string]any{"port": 3.14})
	if result.Valid {
		t.Error("浮点数传给 integer 字段应该校验失败")
	}
}

func TestValidateData_NumberType(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"cpu": map[string]any{"type": "number", "minimum": float64(0), "maximum": float64(128)},
		},
	}

	result := ValidateData(schema, map[string]any{"cpu": float64(4)})
	if !result.Valid {
		t.Errorf("合法 number 应该通过校验，错误: %v", result.ErrorMessages())
	}

	// 超出最大值
	result = ValidateData(schema, map[string]any{"cpu": float64(256)})
	if result.Valid {
		t.Error("超出最大值应该校验失败")
	}

	// 低于最小值
	result = ValidateData(schema, map[string]any{"cpu": float64(-1)})
	if result.Valid {
		t.Error("低于最小值应该校验失败")
	}
}

func TestValidateData_BooleanType(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"enabled": map[string]any{"type": "boolean"},
		},
	}

	result := ValidateData(schema, map[string]any{"enabled": true})
	if !result.Valid {
		t.Errorf("合法 boolean 应该通过校验，错误: %v", result.ErrorMessages())
	}

	result = ValidateData(schema, map[string]any{"enabled": "yes"})
	if result.Valid {
		t.Error("字符串传给 boolean 字段应该校验失败")
	}
}

// ==================== ValidateData 字符串约束测试 ====================

func TestValidateData_StringEnum(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"version": map[string]any{
				"type": "string",
				"enum": []any{"5.7", "8.0", "8.0.33"},
			},
		},
	}

	result := ValidateData(schema, map[string]any{"version": "8.0"})
	if !result.Valid {
		t.Errorf("枚举值应该通过校验，错误: %v", result.ErrorMessages())
	}

	result = ValidateData(schema, map[string]any{"version": "9.0"})
	if result.Valid {
		t.Error("非枚举值应该校验失败")
	}
}

func TestValidateData_StringPattern(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"memory": map[string]any{
				"type":    "string",
				"pattern": `^\d+[KMGT]i$`,
			},
		},
	}

	result := ValidateData(schema, map[string]any{"memory": "4Gi"})
	if !result.Valid {
		t.Errorf("匹配 pattern 应该通过校验，错误: %v", result.ErrorMessages())
	}

	result = ValidateData(schema, map[string]any{"memory": "4GB"})
	if result.Valid {
		t.Error("不匹配 pattern 应该校验失败")
	}
}

func TestValidateData_StringLength(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": map[string]any{
				"type":      "string",
				"minLength": float64(1),
				"maxLength": float64(10),
			},
		},
	}

	result := ValidateData(schema, map[string]any{"name": "test"})
	if !result.Valid {
		t.Errorf("长度合法应该通过校验，错误: %v", result.ErrorMessages())
	}

	result = ValidateData(schema, map[string]any{"name": ""})
	if result.Valid {
		t.Error("空字符串违反 minLength 应该校验失败")
	}

	result = ValidateData(schema, map[string]any{"name": "this-is-a-very-long-name"})
	if result.Valid {
		t.Error("超长字符串违反 maxLength 应该校验失败")
	}
}

// ==================== ValidateData Required 测试 ====================

func TestValidateData_Required(t *testing.T) {
	schema := map[string]any{
		"type":     "object",
		"required": []any{"name", "version"},
		"properties": map[string]any{
			"name":    map[string]any{"type": "string"},
			"version": map[string]any{"type": "string"},
			"desc":    map[string]any{"type": "string"},
		},
	}

	// 提供所有必填字段
	result := ValidateData(schema, map[string]any{"name": "mysql", "version": "8.0"})
	if !result.Valid {
		t.Errorf("必填字段齐全应该通过校验，错误: %v", result.ErrorMessages())
	}

	// 缺少必填字段
	result = ValidateData(schema, map[string]any{"name": "mysql"})
	if result.Valid {
		t.Error("缺少必填字段应该校验失败")
	}
	// 应该有 1 个错误（缺少 version）
	if len(result.Errors) != 1 {
		t.Errorf("期望 1 个错误，实际 %d 个", len(result.Errors))
	}
}

// ==================== ValidateData 嵌套对象测试 ====================

func TestValidateData_NestedObject(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"resources": map[string]any{
				"type":     "object",
				"required": []any{"cpu", "memory"},
				"properties": map[string]any{
					"cpu":    map[string]any{"type": "string", "pattern": `^\d+\s*(core|cores)$`},
					"memory": map[string]any{"type": "string", "pattern": `^\d+[KMGT]i$`},
				},
			},
		},
	}

	// 合法嵌套对象
	data := map[string]any{
		"resources": map[string]any{
			"cpu":    "4 cores",
			"memory": "8Gi",
		},
	}
	result := ValidateData(schema, data)
	if !result.Valid {
		t.Errorf("合法嵌套对象应该通过校验，错误: %v", result.ErrorMessages())
	}

	// 嵌套对象缺少必填字段
	data = map[string]any{
		"resources": map[string]any{
			"cpu": "4 cores",
		},
	}
	result = ValidateData(schema, data)
	if result.Valid {
		t.Error("嵌套对象缺少必填字段应该校验失败")
	}
}

// ==================== ValidateData Map/字典测试 ====================

func TestValidateData_MapType(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"labels": map[string]any{
				"type": "object",
				"additionalProperties": map[string]any{
					"type": "string",
				},
			},
		},
	}

	// 合法的 map[string]string
	data := map[string]any{
		"labels": map[string]any{
			"env":  "production",
			"tier": "backend",
		},
	}
	result := ValidateData(schema, data)
	if !result.Valid {
		t.Errorf("合法 map 应该通过校验，错误: %v", result.ErrorMessages())
	}

	// map 值类型错误
	data = map[string]any{
		"labels": map[string]any{
			"env":   "production",
			"count": float64(42),
		},
	}
	result = ValidateData(schema, data)
	if result.Valid {
		t.Error("map 值类型错误应该校验失败")
	}
}

// ==================== ValidateData 数组测试 ====================

func TestValidateData_TypedArray(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"tags": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "string",
				},
			},
		},
	}

	// 合法的字符串数组
	data := map[string]any{
		"tags": []any{"web", "production"},
	}
	result := ValidateData(schema, data)
	if !result.Valid {
		t.Errorf("合法字符串数组应该通过校验，错误: %v", result.ErrorMessages())
	}

	// 数组元素类型错误
	data = map[string]any{
		"tags": []any{"web", float64(123)},
	}
	result = ValidateData(schema, data)
	if result.Valid {
		t.Error("数组元素类型错误应该校验失败")
	}
}

func TestValidateData_ArrayMinMaxItems(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"nodes": map[string]any{
				"type":     "array",
				"items":    map[string]any{"type": "string"},
				"minItems": float64(1),
				"maxItems": float64(3),
			},
		},
	}

	// 合法：1 个元素
	result := ValidateData(schema, map[string]any{"nodes": []any{"node1"}})
	if !result.Valid {
		t.Errorf("1 个元素应该通过校验，错误: %v", result.ErrorMessages())
	}

	// 违反 minItems
	result = ValidateData(schema, map[string]any{"nodes": []any{}})
	if result.Valid {
		t.Error("空数组违反 minItems 应该校验失败")
	}

	// 违反 maxItems
	result = ValidateData(schema, map[string]any{"nodes": []any{"a", "b", "c", "d"}})
	if result.Valid {
		t.Error("超过 maxItems 应该校验失败")
	}
}

func TestValidateData_KVPairArray(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"envs": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []any{"key", "value"},
					"properties": map[string]any{
						"key":   map[string]any{"type": "string"},
						"value": map[string]any{"type": "string"},
					},
				},
			},
		},
	}

	// 合法的 KV 对数组
	data := map[string]any{
		"envs": []any{
			map[string]any{"key": "DB_HOST", "value": "localhost"},
			map[string]any{"key": "DB_PORT", "value": "3306"},
		},
	}
	result := ValidateData(schema, data)
	if !result.Valid {
		t.Errorf("合法 KV 对数组应该通过校验，错误: %v", result.ErrorMessages())
	}

	// KV 对缺少 key
	data = map[string]any{
		"envs": []any{
			map[string]any{"value": "localhost"},
		},
	}
	result = ValidateData(schema, data)
	if result.Valid {
		t.Error("KV 对缺少 key 应该校验失败")
	}
}

// ==================== ValidateData additionalProperties 测试 ====================

func TestValidateData_AdditionalPropertiesFalse(t *testing.T) {
	schema := map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
		},
	}

	// 额外字段被拒绝
	data := map[string]any{"name": "test", "unknown": "value"}
	result := ValidateData(schema, data)
	if result.Valid {
		t.Error("额外字段应该被 additionalProperties=false 拒绝")
	}
}

func TestValidateData_AdditionalPropertiesTrue(t *testing.T) {
	schema := map[string]any{
		"type":                 "object",
		"additionalProperties": true,
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
		},
	}

	// 额外字段被允许
	data := map[string]any{"name": "test", "unknown": "value"}
	result := ValidateData(schema, data)
	if !result.Valid {
		t.Errorf("额外字段应该被 additionalProperties=true 允许，错误: %v", result.ErrorMessages())
	}
}

// ==================== ValidateData 空/nil 测试 ====================

func TestValidateData_NilSchema(t *testing.T) {
	result := ValidateData(nil, map[string]any{"a": 1})
	if !result.Valid {
		t.Error("nil schema 应该通过校验")
	}
}

func TestValidateData_NilData(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
		},
	}
	result := ValidateData(schema, nil)
	if !result.Valid {
		t.Error("nil data 应该通过校验（没有必填字段）")
	}
}

func TestValidateData_NilDataWithRequired(t *testing.T) {
	schema := map[string]any{
		"type":     "object",
		"required": []any{"name"},
		"properties": map[string]any{
			"name": map[string]any{"type": "string"},
		},
	}
	result := ValidateData(schema, nil)
	if result.Valid {
		t.Error("nil data 有必填字段应该校验失败")
	}
}

// ==================== ValidateData 综合测试（MySQL Schema 场景） ====================

func TestValidateData_MySQLConfigSchema(t *testing.T) {
	// 模拟 MySQL 组件的 InputSchema
	schema := map[string]any{
		"type":     "object",
		"required": []any{"version", "resources"},
		"properties": map[string]any{
			"version": map[string]any{
				"type": "string",
				"enum": []any{"5.7", "8.0", "8.0.33"},
			},
			"resources": map[string]any{
				"type":     "object",
				"required": []any{"cpu", "memory", "storage"},
				"properties": map[string]any{
					"cpu":     map[string]any{"type": "string", "pattern": `^\d+\s*(core|cores)$`},
					"memory":  map[string]any{"type": "string", "pattern": `^\d+[KMGT]i$`},
					"storage": map[string]any{"type": "string", "pattern": `^\d+[KMGT]i$`},
				},
			},
			"root_password": map[string]any{"type": "string"},
			"database":      map[string]any{"type": "string", "pattern": `^[a-zA-Z][a-zA-Z0-9_]{0,63}$`},
			"charset": map[string]any{
				"type": "string",
				"enum": []any{"utf8", "utf8mb4", "latin1"},
			},
		},
	}

	// 完整合法配置
	data := map[string]any{
		"version": "8.0",
		"resources": map[string]any{
			"cpu":     "4 cores",
			"memory":  "8Gi",
			"storage": "100Gi",
		},
		"root_password": "secret123",
		"database":      "app_db",
		"charset":       "utf8mb4",
	}
	result := ValidateData(schema, data)
	if !result.Valid {
		t.Errorf("合法 MySQL 配置应该通过校验，错误: %v", result.ErrorMessages())
	}

	// 缺少 resources
	data = map[string]any{
		"version": "8.0",
	}
	result = ValidateData(schema, data)
	if result.Valid {
		t.Error("缺少 resources 应该校验失败")
	}

	// 无效的版本
	data = map[string]any{
		"version": "9.0",
		"resources": map[string]any{
			"cpu": "4 cores", "memory": "8Gi", "storage": "100Gi",
		},
	}
	result = ValidateData(schema, data)
	if result.Valid {
		t.Error("无效版本应该校验失败")
	}
}

// ==================== ApplyDefaults 测试 ====================

func TestApplyDefaults_Basic(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"version": map[string]any{"type": "string", "default": "8.0"},
			"charset": map[string]any{"type": "string", "default": "utf8mb4"},
			"port":    map[string]any{"type": "integer"},
		},
	}

	data := map[string]any{"port": float64(3306)}
	result := ApplyDefaults(schema, data)

	if result["version"] != "8.0" {
		t.Errorf("version 应该被设置为默认值 8.0，实际为 %v", result["version"])
	}
	if result["charset"] != "utf8mb4" {
		t.Errorf("charset 应该被设置为默认值 utf8mb4，实际为 %v", result["charset"])
	}
	if result["port"] != float64(3306) {
		t.Error("已存在的字段不应该被覆盖")
	}
}

func TestApplyDefaults_NestedObject(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"resources": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"cpu":     map[string]any{"type": "string", "default": "2 cores"},
					"memory":  map[string]any{"type": "string", "default": "4Gi"},
					"storage": map[string]any{"type": "string", "default": "50Gi"},
				},
			},
		},
	}

	data := map[string]any{
		"resources": map[string]any{
			"cpu": "8 cores",
		},
	}
	result := ApplyDefaults(schema, data)

	resources, ok := result["resources"].(map[string]any)
	if !ok {
		t.Fatal("resources 应该为 map")
	}
	if resources["cpu"] != "8 cores" {
		t.Error("已提供的 cpu 不应该被覆盖")
	}
	if resources["memory"] != "4Gi" {
		t.Errorf("memory 应该被设置为默认值 4Gi，实际为 %v", resources["memory"])
	}
	if resources["storage"] != "50Gi" {
		t.Errorf("storage 应该被设置为默认值 50Gi，实际为 %v", resources["storage"])
	}
}

func TestApplyDefaults_DoesNotMutateOriginal(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": map[string]any{"type": "string", "default": "default_name"},
		},
	}

	original := map[string]any{}
	_ = ApplyDefaults(schema, original)

	if _, exists := original["name"]; exists {
		t.Error("ApplyDefaults 不应该修改原始数据")
	}
}

func TestApplyDefaults_NilSchema(t *testing.T) {
	data := map[string]any{"key": "value"}
	result := ApplyDefaults(nil, data)
	if result["key"] != "value" {
		t.Error("nil schema 应该原样返回数据")
	}
}

// ==================== ValidationResult 方法测试 ====================

func TestValidationResult_String(t *testing.T) {
	result := NewValidResult()
	if result.String() != "valid" {
		t.Errorf("合法结果的 String() 应该返回 'valid'，实际为 %s", result.String())
	}

	result.AddError("name", "缺少必填字段")
	if result.Valid {
		t.Error("AddError 后 Valid 应该为 false")
	}
	if len(result.Errors) != 1 {
		t.Errorf("应该有 1 个错误，实际 %d 个", len(result.Errors))
	}
}

func TestValidationResult_Merge(t *testing.T) {
	r1 := NewValidResult()
	r2 := NewValidResult()
	r2.AddError("port", "类型错误")

	r1.Merge(r2)
	if r1.Valid {
		t.Error("合并失败结果后 Valid 应该为 false")
	}
	if len(r1.Errors) != 1 {
		t.Errorf("合并后应该有 1 个错误，实际 %d 个", len(r1.Errors))
	}
}
