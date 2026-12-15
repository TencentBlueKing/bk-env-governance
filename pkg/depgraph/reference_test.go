// Package depgraph provides package functionality.
package depgraph

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReferenceValidator_ExtractRefs(t *testing.T) {
	tests := []struct {
		name     string
		template string
		want     []string
	}{
		{
			name:     "简单引用",
			template: "{{ .mysql.host }}",
			want:     []string{"mysql"},
		},
		{
			name:     "多个引用",
			template: "host={{ .mysql.host }}, port={{ .redis.port }}",
			want:     []string{"mysql", "redis"},
		},
		{
			name:     "重复引用去重",
			template: "{{ .mysql.host }}:{{ .mysql.port }}",
			want:     []string{"mysql"},
		},
		{
			name:     "带函数的引用",
			template: "{{ .mysql.host | upper }}",
			want:     []string{"mysql"},
		},
		{
			name:     "无引用",
			template: "static value",
			want:     nil,
		},
		{
			name:     "单层引用",
			template: "{{ .dbhost }}",
			want:     []string{"dbhost"},
		},
		{
			name:     "多层嵌套引用",
			template: "{{ .mysql.connection.host }}",
			want:     []string{"mysql"},
		},
	}

	validator := NewReferenceValidator()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validator.ExtractRefs(tt.template)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReferenceValidator_ExtractRefsFromConfig(t *testing.T) {
	validator := NewReferenceValidator()

	config := map[string]any{
		"host":   "{{ .mysql.host }}",
		"port":   "{{ .mysql.port }}",
		"cache":  "{{ .redis.host }}",
		"static": "localhost",
		"number": 8080,
		"nested": map[string]any{
			"url": "http://{{ .api.host }}:{{ .api.port }}",
		},
		"list": []any{
			"{{ .kafka.broker }}",
			"static",
		},
	}

	refs := validator.ExtractRefsFromConfig(config)

	assert.Contains(t, refs, "mysql")
	assert.Contains(t, refs, "redis")
	assert.Contains(t, refs, "api")
	assert.Contains(t, refs, "kafka")
	assert.Len(t, refs, 4)
}

func TestReferenceValidator_ValidateSyntax(t *testing.T) {
	validator := NewReferenceValidator()

	tests := []struct {
		name      string
		template  string
		wantError bool
	}{
		{
			name:      "有效语法",
			template:  "{{ .mysql.host }}",
			wantError: false,
		},
		{
			name:      "有效语法带函数",
			template:  "{{ .mysql.host | upper }}",
			wantError: false,
		},
		{
			name:      "无效语法 - 未闭合",
			template:  "{{ .mysql.host }",
			wantError: true,
		},
		{
			name:      "静态字符串",
			template:  "localhost",
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validator.ValidateSyntax(tt.template)
			if tt.wantError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestReferenceValidator_ValidateReferences(t *testing.T) {
	validator := NewReferenceValidator()

	tests := []struct {
		name         string
		config       map[string]any
		declaredRefs []string
		wantValid    bool
	}{
		{
			name: "所有引用都已声明",
			config: map[string]any{
				"host": "{{ .mysql.host }}",
				"port": "{{ .redis.port }}",
			},
			declaredRefs: []string{"mysql", "redis"},
			wantValid:    true,
		},
		{
			name: "有未声明的引用",
			config: map[string]any{
				"host": "{{ .mysql.host }}",
				"port": "{{ .kafka.port }}", // kafka 未声明
			},
			declaredRefs: []string{"mysql"},
			wantValid:    false,
		},
		{
			name: "无引用",
			config: map[string]any{
				"host": "localhost",
				"port": 8080,
			},
			declaredRefs: nil,
			wantValid:    true,
		},
		{
			name: "内置引用不需要声明",
			config: map[string]any{
				"name": "{{ .env.name }}", // env 是内置引用
			},
			declaredRefs: nil,
			wantValid:    true,
		},
		{
			// .self.* 语法不受支持，应使用 {{ .宿主组件名.字段 }} 形式自引用
			name: "self_语法不受支持应报未声明依赖",
			config: map[string]any{
				"cluster": "{{ .self.cluster_id }}",
			},
			declaredRefs: nil,
			wantValid:    false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := validator.ValidateReferences(tt.config, tt.declaredRefs)
			assert.Equal(t, tt.wantValid, result.IsValid)
		})
	}
}

func TestReferenceValidator_ValidateReferencesWithDeps(t *testing.T) {
	validator := NewReferenceValidator()

	config := map[string]any{
		"host": "{{ .mysql.host }}",
		"port": "{{ .redis.port }}",
	}

	// 使用 Dependency 接口
	deps := []Dependency{
		&SimpleDependency{ID: "mysql-1", Ref: "mysql", Required: true},
		&SimpleDependency{ID: "redis-1", Ref: "redis", Required: true},
	}

	result := validator.ValidateReferencesWithDeps(config, deps)
	assert.True(t, result.IsValid)

	// 缺少 redis 依赖
	depsIncomplete := []Dependency{
		&SimpleDependency{ID: "mysql-1", Ref: "mysql", Required: true},
	}
	result = validator.ValidateReferencesWithDeps(config, depsIncomplete)
	assert.False(t, result.IsValid)
	assert.Len(t, result.Errors, 1)
	assert.Equal(t, ErrCodeRefNodeNotFound, result.Errors[0].Code)

	// 测试 nodeID 参数：当传递 nodeID 时，错误信息应包含组件名
	resultWithNodeID := validator.ValidateReferencesWithDeps(config, depsIncomplete, "my-component")
	assert.False(t, resultWithNodeID.IsValid)
	assert.Contains(t, resultWithNodeID.Errors[0].Message, "my-component")

	// 测试无 nodeID 参数：错误信息不包含组件名
	resultNoNodeID := validator.ValidateReferencesWithDeps(config, depsIncomplete)
	assert.False(t, resultNoNodeID.IsValid)
	assert.NotContains(t, resultNoNodeID.Errors[0].Message, "my-component")
}

func TestReferenceValidator_GetUsedRefs(t *testing.T) {
	validator := NewReferenceValidator()

	config := map[string]any{
		"host":     "{{ .mysql.host }}",
		"env_name": "{{ .env.name }}",   // 内置引用
		"space_id": "{{ .space.id }}",   // 内置引用
		"cache":    "{{ .redis.host }}", // 普通引用
	}

	refs := validator.GetUsedRefs(config)

	// 应该只返回非内置引用
	assert.Contains(t, refs, "mysql")
	assert.Contains(t, refs, "redis")
	assert.NotContains(t, refs, "env")
	assert.NotContains(t, refs, "space")
	assert.Len(t, refs, 2)
}
