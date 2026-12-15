package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCustomActionFromConfig(t *testing.T) {
	t.Run("parses context and strips reserved key", func(t *testing.T) {
		action, rest, err := CustomActionFromConfig(map[string]any{
			ConfigKeyCustomAction: map[string]any{
				"name":    "run_script",
				"task_id": "task-123",
				"params": map[string]any{
					"configset": "game",
					"file":      "ops.sh",
				},
			},
			"app_id": float64(1),
		})
		require.NoError(t, err)
		assert.Equal(t, "run_script", action.Name)
		assert.Equal(t, "task-123", action.TaskID)
		assert.Equal(t, map[string]any{"configset": "game", "file": "ops.sh"}, action.Params)
		assert.Equal(t, map[string]any{"app_id": float64(1)}, rest)
	})

	t.Run("backward compatible without task_id and params", func(t *testing.T) {
		action, rest, err := CustomActionFromConfig(map[string]any{
			ConfigKeyCustomAction: map[string]any{"name": "truncate"},
			"app_id":              float64(1),
		})
		require.NoError(t, err)
		assert.Equal(t, "truncate", action.Name)
		assert.Empty(t, action.TaskID)
		assert.Nil(t, action.Params)
		assert.Equal(t, map[string]any{"app_id": float64(1)}, rest)
	})

	t.Run("missing context", func(t *testing.T) {
		_, _, err := CustomActionFromConfig(map[string]any{"app_id": 1})
		assert.Error(t, err)
	})

	t.Run("empty name", func(t *testing.T) {
		_, _, err := CustomActionFromConfig(map[string]any{ConfigKeyCustomAction: map[string]any{}})
		assert.Error(t, err)
	})
}
