package components

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeHooksPayload_RequiresNameAndRejectsHookID(t *testing.T) {
	t.Parallel()

	err := normalizeHooksPayload(map[string]any{
		"hooks": []any{
			map[string]any{
				"hookEvent":   "afterCreate",
				"templateRef": "http-hook",
			},
		},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "hooks[0].name")

	err = normalizeHooksPayload(map[string]any{
		"hooks": []any{
			map[string]any{
				"hookId":      "legacy-id",
				"name":        "notify-after-create",
				"hookEvent":   "afterCreate",
				"templateRef": "http-hook",
			},
		},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "hookId")

	err = normalizeHooksPayload(map[string]any{
		"hooks": []any{
			map[string]any{
				"hook_id":     "legacy-id",
				"name":        "notify-after-create",
				"hookEvent":   "afterCreate",
				"templateRef": "http-hook",
			},
		},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "hook_id")
}

func TestNormalizeHooksPayload_CoercesBkBizIDToString(t *testing.T) {
	t.Parallel()

	body := map[string]any{
		"hooks": []any{
			map[string]any{
				"name":        "hook-test",
				"hookEvent":   "afterUpdate",
				"templateRef": "bksops-hook",
				"inputConfig": map[string]any{
					"template_id":     76995,
					"template_source": "business",
					"bk_biz_id":       100148,
					"timeout":         1800,
				},
			},
		},
	}
	require.NoError(t, normalizeHooksPayload(body))

	hooks := body["hooks"].([]any)
	hook := hooks[0].(map[string]any)
	ic := hook["inputConfig"].(map[string]any)
	require.Equal(t, "100148", ic["bk_biz_id"])
	require.Equal(t, "76995", ic["template_id"])
	require.Equal(t, 1800, ic["timeout"]) // timeout 保持数值
}

func TestNormalizeHooksPayload_ValidatesNamePattern(t *testing.T) {
	t.Parallel()

	err := normalizeHooksPayload(map[string]any{
		"hooks": []any{
			map[string]any{
				"name":        "Bad_Name",
				"hookEvent":   "afterCreate",
				"templateRef": "http-hook",
			},
		},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "hooks[0].name")

	require.NoError(t, normalizeHooksPayload(map[string]any{
		"hooks": []any{},
	}))
	require.NoError(t, normalizeHooksPayload(map[string]any{}))
}

func TestFormatLifecycleHooksSection_UsesNameNotDisplayName(t *testing.T) {
	t.Parallel()

	text := formatLifecycleHooksSection(map[string]interface{}{
		"hooks": []interface{}{
			map[string]interface{}{
				"name":            "hook-test",
				"hookEvent":       "afterCreate",
				"orderIndex":      float64(0),
				"templateRef":     "http-hook",
				"displayName":     "should-not-lead",
				"templateVersion": "v1",
				"required":        false,
				"timeoutSeconds":  float64(30),
				"retryCount":      float64(0),
				"inputConfig":     map[string]interface{}{"url": "https://example.invalid"},
			},
		},
	})
	require.Contains(t, text, "name: hook-test")
	require.NotContains(t, text, "displayName:")
}
