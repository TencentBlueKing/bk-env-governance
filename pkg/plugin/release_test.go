package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReleaseStepFromConfig_ParsesContextAndKeepsInjectedKeys(t *testing.T) {
	config := map[string]any{
		ConfigKeyReleaseStep: map[string]any{
			"step": "deploy", "index": 2, "action": "update", "task_id": "task-1",
			"previous": map[string]any{"prepare_package": map[string]any{"package_path": "/data/pkg"}},
		},
		ConfigKeyCarrier:       map[string]any{"type": "cvm", "name": "cvm_group"},
		ConfigKeyAppliedOutput: map[string]any{"package_version": "2.3.1"},
		"package":              map[string]any{"version": "2.3.2"},
	}

	step, rest, err := ReleaseStepFromConfig(config)
	require.NoError(t, err)
	assert.Equal(t, "deploy", step.Step)
	assert.Equal(t, 2, step.Index)
	assert.Equal(t, "update", step.Action)
	assert.Equal(t, "task-1", step.TaskID)
	assert.Equal(t, "/data/pkg", step.Previous["prepare_package"]["package_path"])

	assert.NotContains(t, rest, ConfigKeyReleaseStep)
	assert.Equal(t, map[string]any{"type": "cvm", "name": "cvm_group"}, rest[ConfigKeyCarrier])
	assert.Equal(t, map[string]any{"package_version": "2.3.1"}, rest[ConfigKeyAppliedOutput])
	assert.Contains(t, rest, "package")
}

func TestReleaseStepFromConfig_Invalid(t *testing.T) {
	_, _, err := ReleaseStepFromConfig(map[string]any{})
	assert.ErrorContains(t, err, "missing "+ConfigKeyReleaseStep)

	_, _, err = ReleaseStepFromConfig(map[string]any{ConfigKeyReleaseStep: "bad"})
	assert.ErrorContains(t, err, "invalid "+ConfigKeyReleaseStep)
}
