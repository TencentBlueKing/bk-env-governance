// Package templateengine provides package functionality.
package templateengine

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEngine_New(t *testing.T) {
	engine := New()
	assert.NotNil(t, engine)
	assert.NotNil(t, engine.FuncMap())
	// 验证 Sprout 函数已加载
	assert.NotNil(t, engine.FuncMap()["upper"])
	assert.NotNil(t, engine.FuncMap()["lower"])
	assert.NotNil(t, engine.FuncMap()["default"])
	assert.NotNil(t, engine.FuncMap()["b64enc"])
	assert.NotNil(t, engine.FuncMap()["toJson"])
	assert.Nil(t, engine.FuncMap()["env"])
	assert.Nil(t, engine.FuncMap()["expandEnv"])
	assert.Nil(t, engine.FuncMap()["expandenv"])
	assert.Nil(t, engine.FuncMap()["getHostByName"])
}

func TestEngine_Render_DangerousFunctionsBlocked(t *testing.T) {
	engine := New()

	tests := []struct {
		name     string
		template string
	}{
		{
			name:     "blocks environment variable reads",
			template: `{{ env "HOME" }}`,
		},
		{
			name:     "blocks environment expansion alias",
			template: `{{ expandEnv "$HOME" }}`,
		},
		{
			name:     "blocks environment expansion",
			template: `{{ expandenv "$HOME" }}`,
		},
		{
			name:     "blocks DNS lookups",
			template: `{{ getHostByName "localhost" }}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := engine.Render(tt.template, map[string]any{})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "function")
		})
	}
}

func TestEngine_Render_BasicVarRef(t *testing.T) {
	engine := New()

	tests := []struct {
		name     string
		template string
		data     map[string]any
		expected string
	}{
		{
			name:     "简单变量引用",
			template: "{{ .mysql.host }}",
			data: map[string]any{
				"mysql": map[string]any{
					"host": "127.0.0.10",
				},
			},
			expected: "127.0.0.10",
		},
		{
			name:     "多个变量引用",
			template: "{{ .mysql.host }}:{{ .mysql.port }}",
			data: map[string]any{
				"mysql": map[string]any{
					"host": "127.0.0.10",
					"port": "3306",
				},
			},
			expected: "127.0.0.10:3306",
		},
		{
			name:     "组合表达式",
			template: "mysql://{{ .mysql.host }}:{{ .mysql.port }}/{{ .mysql.database }}",
			data: map[string]any{
				"mysql": map[string]any{
					"host":     "127.0.0.10",
					"port":     "3306",
					"database": "mydb",
				},
			},
			expected: "mysql://127.0.0.10:3306/mydb",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := engine.Render(tt.template, tt.data)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEngine_Render_NestedFields(t *testing.T) {
	engine := New()

	data := map[string]any{
		"mysql": map[string]any{
			"connection": map[string]any{
				"ssl_mode": "required",
				"charset":  "utf8mb4",
			},
		},
	}

	result, err := engine.Render("{{ .mysql.connection.ssl_mode }}", data)
	require.NoError(t, err)
	assert.Equal(t, "required", result)
}

func TestEngine_Render_ArrayIndex(t *testing.T) {
	engine := New()

	data := map[string]any{
		"redis": map[string]any{
			"nodes": []any{"node1.example.com", "node2.example.com", "node3.example.com"},
		},
	}

	result, err := engine.Render("{{ index .redis.nodes 0 }}", data)
	require.NoError(t, err)
	assert.Equal(t, "node1.example.com", result)

	result, err = engine.Render("{{ index .redis.nodes 2 }}", data)
	require.NoError(t, err)
	assert.Equal(t, "node3.example.com", result)
}

func TestEngine_Render_DefaultValue(t *testing.T) {
	engine := New()

	tests := []struct {
		name     string
		template string
		data     map[string]any
		expected string
	}{
		{
			name:     "有值时使用实际值",
			template: `{{ .redis.port | default "6379" }}`,
			data: map[string]any{
				"redis": map[string]any{
					"port": "6380",
				},
			},
			expected: "6380",
		},
		{
			name:     "无值时使用默认值",
			template: `{{ .redis.port | default "6379" }}`,
			data: map[string]any{
				"redis": map[string]any{},
			},
			expected: "6379",
		},
		{
			name:     "空字符串时使用默认值",
			template: `{{ .redis.port | default "6379" }}`,
			data: map[string]any{
				"redis": map[string]any{
					"port": "",
				},
			},
			expected: "6379",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := engine.Render(tt.template, tt.data)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEngine_Render_TransformFunctions(t *testing.T) {
	engine := New()

	tests := []struct {
		name     string
		template string
		data     map[string]any
		expected string
	}{
		{
			name:     "b64enc - Base64 编码",
			template: "{{ .mysql.password | b64enc }}",
			data: map[string]any{
				"mysql": map[string]any{
					"password": "secret123",
				},
			},
			expected: base64.StdEncoding.EncodeToString([]byte("secret123")),
		},
		{
			name:     "b64dec - Base64 解码",
			template: "{{ .data.encoded | b64dec }}",
			data: map[string]any{
				"data": map[string]any{
					"encoded": base64.StdEncoding.EncodeToString([]byte("hello world")),
				},
			},
			expected: "hello world",
		},
		{
			name:     "upper - 转大写",
			template: "{{ .app.name | upper }}",
			data: map[string]any{
				"app": map[string]any{
					"name": "myapp",
				},
			},
			expected: "MYAPP",
		},
		{
			name:     "lower - 转小写",
			template: "{{ .app.name | lower }}",
			data: map[string]any{
				"app": map[string]any{
					"name": "MYAPP",
				},
			},
			expected: "myapp",
		},
		{
			name:     "trim - 去除空白",
			template: "{{ .input.value | trim }}",
			data: map[string]any{
				"input": map[string]any{
					"value": "  hello  ",
				},
			},
			expected: "hello",
		},
		{
			name:     "quote - 添加引号",
			template: "{{ .app.name | quote }}",
			data: map[string]any{
				"app": map[string]any{
					"name": "myapp",
				},
			},
			expected: `"myapp"`,
		},
		{
			name:     "toJson - JSON 序列化",
			template: "{{ .config.data | toJson }}",
			data: map[string]any{
				"config": map[string]any{
					"data": map[string]any{
						"key": "value",
					},
				},
			},
			expected: `{"key":"value"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := engine.Render(tt.template, tt.data)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestEngine_Render_ConditionalExpression(t *testing.T) {
	engine := New()

	template := `{{ if .redis.cluster_mode }}{{ .redis.cluster_addr }}{{ else }}{{ .redis.standalone_addr }}{{ end }}`

	// 测试 cluster mode
	data1 := map[string]any{
		"redis": map[string]any{
			"cluster_mode":    true,
			"cluster_addr":    "redis-cluster.example.com:6379",
			"standalone_addr": "redis.example.com:6379",
		},
	}
	result1, err := engine.Render(template, data1)
	require.NoError(t, err)
	assert.Equal(t, "redis-cluster.example.com:6379", result1)

	// 测试 standalone mode
	data2 := map[string]any{
		"redis": map[string]any{
			"cluster_mode":    false,
			"cluster_addr":    "redis-cluster.example.com:6379",
			"standalone_addr": "redis.example.com:6379",
		},
	}
	result2, err := engine.Render(template, data2)
	require.NoError(t, err)
	assert.Equal(t, "redis.example.com:6379", result2)
}

func TestEngine_Render_SpecialVariables(t *testing.T) {
	engine := New()

	data := map[string]any{
		"env": map[string]any{
			"name": "production",
			"id":   "env-12345",
		},
		"space": map[string]any{
			"name": "my-space",
			"id":   "space-67890",
		},
	}

	tests := []struct {
		template string
		expected string
	}{
		{"{{ .env.name }}", "production"},
		{"{{ .env.id }}", "env-12345"},
		{"{{ .space.name }}", "my-space"},
		{"{{ .space.id }}", "space-67890"},
	}

	for _, tt := range tests {
		result, err := engine.Render(tt.template, data)
		require.NoError(t, err)
		assert.Equal(t, tt.expected, result)
	}
}

func TestEngine_Render_ChainedFunctions(t *testing.T) {
	engine := New()

	// 链式调用：先 trim 再 upper
	template := "{{ .input.value | trim | upper }}"
	data := map[string]any{
		"input": map[string]any{
			"value": "  hello world  ",
		},
	}

	result, err := engine.Render(template, data)
	require.NoError(t, err)
	assert.Equal(t, "HELLO WORLD", result)
}

func TestEngine_Validate(t *testing.T) {
	engine := New()

	// 有效模板
	err := engine.Validate("{{ .mysql.host }}")
	assert.NoError(t, err)

	err = engine.Validate(`{{ .redis.port | default "6379" }}`)
	assert.NoError(t, err)

	// 无效模板
	err = engine.Validate("{{ .mysql.host }")
	assert.Error(t, err)

	err = engine.Validate("{{ unknownFunc .data }}")
	assert.Error(t, err)
}

func TestEngine_ExtractVarRefs(t *testing.T) {
	engine := New()

	tests := []struct {
		template string
		expected []string
	}{
		{
			template: "{{ .mysql.host }}",
			expected: []string{"mysql.host"},
		},
		{
			template: "{{ .mysql.host }}:{{ .mysql.port }}",
			expected: []string{"mysql.host", "mysql.port"},
		},
		{
			template: `mysql://{{ .mysql.host }}:{{ .mysql.port | default "3306" }}/{{ .mysql.database }}`,
			expected: []string{"mysql.host", "mysql.port", "mysql.database"},
		},
		{
			template: "{{ .mysql.host }}{{ .mysql.host }}", // 重复引用
			expected: []string{"mysql.host"},               // 应去重
		},
	}

	for _, tt := range tests {
		t.Run(tt.template, func(t *testing.T) {
			result := engine.ExtractVarRefs(tt.template)
			assert.ElementsMatch(t, tt.expected, result)
		})
	}
}

func TestEngine_RenderMap(t *testing.T) {
	engine := New()

	input := map[string]any{
		"database_host": "{{ .mysql.host }}",
		"database_port": `{{ .mysql.port | default "3306" }}`,
		"static_value":  "no-template-here",
		"nested": map[string]any{
			"connection_string": "mysql://{{ .mysql.host }}:{{ .mysql.port }}",
		},
		"list": []any{
			"{{ .mysql.host }}",
			"static",
		},
	}

	data := map[string]any{
		"mysql": map[string]any{
			"host": "127.0.0.10",
			"port": "3307",
		},
	}

	result, err := engine.RenderMap(input, data)
	require.NoError(t, err)

	assert.Equal(t, "127.0.0.10", result["database_host"])
	assert.Equal(t, "3307", result["database_port"])
	assert.Equal(t, "no-template-here", result["static_value"])

	nested := result["nested"].(map[string]any)
	assert.Equal(t, "mysql://127.0.0.10:3307", nested["connection_string"])

	list := result["list"].([]any)
	assert.Equal(t, "127.0.0.10", list[0])
	assert.Equal(t, "static", list[1])
}

func TestEngine_RenderWithMissingKeyError(t *testing.T) {
	engine := New()

	data := map[string]any{
		"mysql": map[string]any{
			"host": "127.0.0.10",
		},
	}

	// 引用存在的变量 - 应该成功
	result, err := engine.RenderWithMissingKeyError("{{ .mysql.host }}", data)
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.10", result)

	// 引用不存在的变量 - 应该失败
	_, err = engine.RenderWithMissingKeyError("{{ .mysql.nonexistent }}", data)
	assert.Error(t, err)
}

func TestEngine_Render_ComplexExample(t *testing.T) {
	engine := New()

	// 模拟真实场景：Web 应用配置
	template := `DATABASE_HOST={{ .mysql.host }}
DATABASE_PORT={{ .mysql.port | default "3306" }}
DATABASE_URL=mysql://{{ .mysql.username }}:{{ .mysql.password | b64enc }}@
{{ .mysql.host }}:{{ .mysql.port }}/{{ .mysql.database }}
REDIS_HOST={{ .redis.host | default "localhost" }}
REDIS_PORT={{ .redis.port | default "6379" }}
APP_ENV={{ .env.name | upper }}`

	data := map[string]any{
		"mysql": map[string]any{
			"host":     "mysql-prod.example.com",
			"port":     "3306",
			"username": "app_user",
			"password": "secret123",
			"database": "app_db",
		},
		"redis": map[string]any{
			"host": "redis-prod.example.com",
		},
		"env": map[string]any{
			"name": "production",
		},
	}

	result, err := engine.Render(template, data)
	require.NoError(t, err)

	assert.Contains(t, result, "DATABASE_HOST=mysql-prod.example.com")
	assert.Contains(t, result, "DATABASE_PORT=3306")
	assert.Contains(t, result, "REDIS_HOST=redis-prod.example.com")
	assert.Contains(t, result, "REDIS_PORT=6379") // 默认值
	assert.Contains(t, result, "APP_ENV=PRODUCTION")
	// 验证 base64 编码
	assert.Contains(t, result, base64.StdEncoding.EncodeToString([]byte("secret123")))
}

func TestEngine_Render_SproutFunctions(t *testing.T) {
	engine := New()

	// 测试一些额外的 Sprout 函数
	tests := []struct {
		name     string
		template string
		data     map[string]any
		check    func(t *testing.T, result string)
	}{
		{
			name:     "sha256sum",
			template: "{{ .data.value | sha256sum }}",
			data: map[string]any{
				"data": map[string]any{
					"value": "hello",
				},
			},
			check: func(t *testing.T, result string) {
				assert.Len(t, result, 64) // SHA256 hex string
			},
		},
		{
			name:     "urlquery",
			template: "{{ .url.param | urlquery }}",
			data: map[string]any{
				"url": map[string]any{
					"param": "hello world",
				},
			},
			check: func(t *testing.T, result string) {
				assert.Equal(t, "hello+world", result)
			},
		},
		{
			name:     "replace",
			template: `{{ .text.value | replace "old" "new" }}`,
			data: map[string]any{
				"text": map[string]any{
					"value": "old value with old text",
				},
			},
			check: func(t *testing.T, result string) {
				assert.Equal(t, "new value with new text", result)
			},
		},
		{
			name:     "indent",
			template: "{{ .yaml.content | indent 2 }}",
			data: map[string]any{
				"yaml": map[string]any{
					"content": "line1\nline2",
				},
			},
			check: func(t *testing.T, result string) {
				assert.True(t, strings.HasPrefix(result, "  "))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := engine.Render(tt.template, tt.data)
			require.NoError(t, err)
			tt.check(t, result)
		})
	}
}
