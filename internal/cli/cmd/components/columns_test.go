package components

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFormatLifecycleHooksSection_FR005(t *testing.T) {
	comp := map[string]interface{}{
		"hooks": []interface{}{
			map[string]interface{}{
				"name":            "z",
				"hookEvent":       "afterCreate",
				"orderIndex":      float64(2),
				"templateRef":     "http-hook",
				"displayName":     "Notify Z",
				"templateVersion": "v2",
				"required":        true,
				"timeoutSeconds":  float64(60),
				"retryCount":      float64(1),
				"inputConfig": map[string]interface{}{
					"operator": "desc-op-canary",
					"url":      "https://example.invalid/z",
				},
			},
			map[string]interface{}{
				"name":           "a",
				"hookEvent":      "afterCreate",
				"orderIndex":     float64(1),
				"templateRef":    "http-hook",
				"required":       false,
				"timeoutSeconds": float64(300),
				"retryCount":     float64(0),
				"inputConfig":    map[string]interface{}{},
			},
			map[string]interface{}{
				"name":           "b",
				"hookEvent":      "beforeDelete",
				"orderIndex":     float64(0),
				"templateRef":    "http-hook",
				"timeoutSeconds": float64(30),
				"retryCount":     float64(0),
			},
		},
	}

	text := formatLifecycleHooksSection(comp)
	require.Contains(t, text, "afterCreate:")
	require.Contains(t, text, "beforeDelete:")
	require.Contains(t, text, "name: a")
	require.Contains(t, text, "name: z")
	require.Contains(t, text, "name: b")
	require.Contains(t, text, "required: true")
	require.Contains(t, text, "required: false")
	require.Contains(t, text, "timeoutSeconds: 60")
	require.Contains(t, text, "timeoutSeconds: 300")
	require.Contains(t, text, "retryCount: 1")
	require.Contains(t, text, "retryCount: 0")
	require.Contains(t, text, "inputConfig:")
	require.NotContains(t, text, "displayName:")
	require.Contains(t, text, "templateVersion: v2")
	require.NotContains(t, text, "desc-op-canary")
	require.Contains(t, text, "******")

	idxA := strings.Index(text, "name: a")
	idxZ := strings.Index(text, "name: z")
	idxB := strings.Index(text, "name: b")
	require.Greater(t, idxZ, idxA, "afterCreate group ordered by orderIndex")
	require.Greater(t, idxB, idxZ, "hookEvent groups sorted alphabetically: afterCreate before beforeDelete")

	require.Equal(t, "<none>", formatLifecycleHooksSection(map[string]interface{}{}))
	require.Equal(t, "<none>", formatLifecycleHooksSection(map[string]interface{}{"hooks": []interface{}{}}))
}
