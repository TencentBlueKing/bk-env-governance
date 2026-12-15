package componentconfig

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestFilterSchemaFieldsKeepsReadOnlyFields(t *testing.T) {
	schema := map[string]any{
		"properties": map[string]any{
			"base_domain": map[string]any{"type": "string", "readOnly": true},
			"operator":    map[string]any{"type": "string"},
			"unknown_ok":  map[string]any{"type": "string"},
		},
	}
	filtered := FilterSchemaFields(map[string]any{
		"base_domain": "example.com",
		"operator":    "alice",
		"extra":       "drop-me",
	}, schema)

	assert.Equal(t, map[string]any{
		"base_domain": "example.com",
		"operator":    "alice",
	}, filtered)
}

func TestMergeSchemaFieldsDoesNotOverlayReadOnlyFields(t *testing.T) {
	schema := map[string]any{
		"properties": map[string]any{
			"base_domain": map[string]any{"type": "string", "readOnly": true},
			"operator":    map[string]any{"type": "string"},
		},
	}
	base := model.JSON(`{"base_domain":"example.com","operator":"old"}`)

	merged, err := MergeSchemaFields(base, map[string]any{
		"base_domain": "changed.example.com",
		"operator":    "new",
	}, schema)
	require.NoError(t, err)
	assert.JSONEq(t, `{"base_domain":"example.com","operator":"new"}`, string(merged))
}

func TestBackfillReadOnlyFieldsFromBaseline(t *testing.T) {
	schema := map[string]any{
		"properties": map[string]any{
			"base_domain": map[string]any{"type": "string", "readOnly": true},
			"sub_domain":  map[string]any{"type": "string", "readOnly": true},
			"operator":    map[string]any{"type": "string"},
		},
	}
	data := map[string]any{"operator": "new"}
	filled := BackfillReadOnlyFields(data, model.JSON(`{"base_domain":"example.com","sub_domain":"api","operator":"old"}`), schema)

	assert.Equal(t, map[string]any{
		"base_domain": "example.com",
		"sub_domain":  "api",
		"operator":    "new",
	}, filled)
}

func TestHasResourceConfigChangedIgnoresLifecycleHooks(t *testing.T) {
	changed, err := HasResourceConfigChanged(
		model.JSON(`{"port":3306,"hooks":[{"name":"old"}]}`),
		model.JSON(`{"port":3306,"hooks":[{"name":"new"}]}`),
	)
	require.NoError(t, err)
	assert.False(t, changed)

	changed, err = HasResourceConfigChanged(
		model.JSON(`{"port":3306,"hooks":[{"name":"old"}]}`),
		model.JSON(`{"port":3307,"hooks":[{"name":"old"}]}`),
	)
	require.NoError(t, err)
	assert.True(t, changed)
}

func TestMergeSchemaFieldsReplacingLifecycleHooks(t *testing.T) {
	schema := map[string]any{
		"properties": map[string]any{
			"operator": map[string]any{"type": "string"},
		},
	}
	base := model.JSON(`{"base_domain":"example.com","operator":"old","hooks":[{"name":"old"}]}`)

	merged, err := MergeSchemaFieldsReplacingLifecycleHooks(base, map[string]any{
		"operator": "new",
		"hooks":    []any{map[string]any{"name": "new"}},
	}, schema)
	require.NoError(t, err)
	assert.JSONEq(t, `{"base_domain":"example.com","operator":"new","hooks":[{"name":"new"}]}`, string(merged))

	merged, err = MergeSchemaFieldsReplacingLifecycleHooks(base, map[string]any{
		"operator": "new",
	}, schema)
	require.NoError(t, err)
	assert.JSONEq(t, `{"base_domain":"example.com","operator":"new"}`, string(merged))
}

func TestMergeSchemaFieldsPreservingLifecycleHooks(t *testing.T) {
	schema := map[string]any{
		"properties": map[string]any{
			"operator": map[string]any{"type": "string"},
		},
	}
	base := model.JSON(`{"base_domain":"example.com","operator":"old","hooks":[{"name":"old"}]}`)

	merged, err := MergeSchemaFieldsPreservingLifecycleHooks(base, map[string]any{
		"operator": "new",
	}, schema)
	require.NoError(t, err)
	assert.JSONEq(t, `{"base_domain":"example.com","operator":"new","hooks":[{"name":"old"}]}`, string(merged))

	merged, err = MergeSchemaFieldsPreservingLifecycleHooks(base, map[string]any{
		"operator": "new",
		"hooks":    []any{map[string]any{"name": "new"}},
	}, schema)
	require.NoError(t, err)
	assert.JSONEq(t, `{"base_domain":"example.com","operator":"new","hooks":[{"name":"new"}]}`, string(merged))
}

func TestHookReplaceAndNoop(t *testing.T) {
	schema := map[string]any{
		"properties": map[string]any{
			"operator": map[string]any{"type": "string"},
		},
	}
	base := model.JSON(`{"operator":"old","hooks":[{"name":"keep-me"}]}`)

	// Replace：omitted hooks 必须清空，不再 Preserve
	replaced, err := MergeSchemaFieldsReplacingLifecycleHooks(base, map[string]any{
		"operator": "new",
	}, schema)
	require.NoError(t, err)
	assert.JSONEq(t, `{"operator":"new"}`, string(replaced))
	assert.NotContains(t, string(replaced), "keep-me")

	// 空数组同样清空
	replaced, err = MergeSchemaFieldsReplacingLifecycleHooks(base, map[string]any{
		"operator": "new",
		"hooks":    []any{},
	}, schema)
	require.NoError(t, err)
	assert.JSONEq(t, `{"operator":"new","hooks":[]}`, string(replaced))

	// Hook-only：资源字段不变时 HasResourceConfigChanged=false（pending/noop 由 task 侧消费）
	changed, err := HasResourceConfigChanged(
		model.JSON(`{"operator":"old","hooks":[{"name":"a"}]}`),
		model.JSON(`{"operator":"old","hooks":[{"name":"b"}]}`),
	)
	require.NoError(t, err)
	assert.False(t, changed)
}
