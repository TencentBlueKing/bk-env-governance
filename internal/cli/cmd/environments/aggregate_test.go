// Package environments provides CLI commands for environments and templates.
package environments

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSanitizeComponentInstance 验证草稿键剔除与其余字段的原样保留。
func TestSanitizeComponentInstance(t *testing.T) {
	// 测试场景：对含草稿字段的组件实例做净化。
	// 前置条件：实例含 desiredConfig / hasPendingChanges / pendingChangeType 与其他业务字段。
	// 预期结果：三个草稿键被剔除，其余键逐一保留，且入参 map 未被修改（浅拷贝语义）。
	cases := []struct {
		name            string
		input           map[string]interface{}
		wantAbsentKeys  []string
		wantPresentKeys []string
	}{
		{
			name: "剔除三个草稿键并保留其余字段",
			input: map[string]interface{}{
				"componentId":       "comp-1",
				"name":              "mysql-main",
				"componentType":     "mysql",
				"environmentId":     "env-abc123",
				"inputConfig":       map[string]interface{}{"version": "8.0"},
				"outputValues":      map[string]interface{}{"host": "10.0.0.1"},
				"metadata":          map[string]interface{}{"owner": "tester"},
				"desiredConfig":     map[string]interface{}{"version": "8.4"},
				"hasPendingChanges": true,
				"pendingChangeType": "update",
			},
			wantAbsentKeys: []string{"desiredConfig", "hasPendingChanges", "pendingChangeType"},
			wantPresentKeys: []string{
				"componentId", "name", "componentType", "environmentId",
				"inputConfig", "outputValues", "metadata",
			},
		},
		{
			name: "无草稿键时字段全部保留",
			input: map[string]interface{}{
				"componentId":  "comp-2",
				"inputConfig":  map[string]interface{}{},
				"outputValues": map[string]interface{}{},
			},
			wantAbsentKeys:  []string{"desiredConfig", "hasPendingChanges", "pendingChangeType"},
			wantPresentKeys: []string{"componentId", "inputConfig", "outputValues"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			originalLen := len(tc.input)

			got := sanitizeComponentInstance(tc.input)

			for _, key := range tc.wantAbsentKeys {
				assert.NotContains(t, got, key, "净化结果不得含草稿键 %s", key)
			}
			for _, key := range tc.wantPresentKeys {
				require.Contains(t, got, key, "净化结果必须保留键 %s", key)
				assert.Equal(t, tc.input[key], got[key], "键 %s 的值必须原样保留", key)
			}

			assert.Len(t, tc.input, originalLen, "入参 map 不得被修改")
		})
	}
}

// TestCollectComponentPage 验证翻页进展判定的计数语义（validate-fix M-1）。
func TestCollectComponentPage(t *testing.T) {
	// 测试场景：单页实例分别为全新、整页重复、缺 componentId、非 map 元素四种形态。
	// 前置条件：seen 集合按用例预置；components 为空切片。
	// 预期结果：progressed 只统计「新增的带 componentId 实例」，idCarrying 统计带 componentId 的实例；
	//          缺 componentId 的实例仍被追加进结果，但不计入任何计数（不得用于伪造翻页进展）。
	instance := func(id string) map[string]interface{} {
		inst := map[string]interface{}{"name": "mysql-main", "inputConfig": map[string]interface{}{}}
		if id != "" {
			inst["componentId"] = id
		}
		return inst
	}

	cases := []struct {
		name           string
		instances      []interface{}
		seen           []string
		wantProgressed int
		wantIDCarrying int
		wantCollected  int
	}{
		{
			name:           "全新实例全部计入进展",
			instances:      []interface{}{instance("comp-1"), instance("comp-2")},
			wantProgressed: 2,
			wantIDCarrying: 2,
			wantCollected:  2,
		},
		{
			name:           "整页重复时无进展且不重复收集",
			instances:      []interface{}{instance("comp-1"), instance("comp-2")},
			seen:           []string{"comp-1", "comp-2"},
			wantProgressed: 0,
			wantIDCarrying: 2,
			wantCollected:  0,
		},
		{
			name:           "缺 componentId 的实例被收集但不计入进展",
			instances:      []interface{}{instance(""), instance("")},
			wantProgressed: 0,
			wantIDCarrying: 0,
			wantCollected:  2,
		},
		{
			name:           "非对象元素被跳过",
			instances:      []interface{}{"not-an-object", instance("comp-1")},
			wantProgressed: 1,
			wantIDCarrying: 1,
			wantCollected:  1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			seen := make(map[string]struct{}, len(tc.seen))
			for _, id := range tc.seen {
				seen[id] = struct{}{}
			}
			components := make([]interface{}, 0)

			progressed, idCarrying := collectComponentPage(tc.instances, seen, &components)

			assert.Equal(t, tc.wantProgressed, progressed, "progressed 只统计新增的带 componentId 实例")
			assert.Equal(t, tc.wantIDCarrying, idCarrying, "idCarrying 统计带 componentId 的实例")
			assert.Len(t, components, tc.wantCollected, "收集到的实例条数不符")
		})
	}
}

// TestIntField 验证翻页终止条件依赖的 total 读取。
func TestIntField(t *testing.T) {
	// 测试场景：从组件页响应中读取 total 字段。
	// 前置条件：ParseResponseRaw 解包后数值为 float64；也需容忍缺失与类型不符。
	// 预期结果：float64 正确转 int；缺失、类型不符时返回 ok=false。
	cases := []struct {
		name   string
		data   map[string]interface{}
		key    string
		want   int
		wantOK bool
	}{
		{
			name:   "float64 转 int",
			data:   map[string]interface{}{"total": float64(25)},
			key:    "total",
			want:   25,
			wantOK: true,
		},
		{
			name:   "零值 total",
			data:   map[string]interface{}{"total": float64(0)},
			key:    "total",
			want:   0,
			wantOK: true,
		},
		{
			name:   "键缺失",
			data:   map[string]interface{}{"instances": []interface{}{}},
			key:    "total",
			wantOK: false,
		},
		{
			name:   "类型不符",
			data:   map[string]interface{}{"total": "25"},
			key:    "total",
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := intField(tc.data, tc.key)
			assert.Equal(t, tc.wantOK, ok)
			if tc.wantOK {
				assert.Equal(t, tc.want, got)
			}
		})
	}
}
