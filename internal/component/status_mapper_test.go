// Package component provides package functionality.
package component

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMapPluginStatus_Create(t *testing.T) {
	tests := []struct {
		name         string
		pluginStatus string
		expected     string
	}{
		{"pending maps to creating", "pending", "creating"},
		{"initializing maps to creating", "initializing", "creating"},
		{"ready maps to running", "ready", "running"},
		{"error maps to failed", "error", "failed"},
		{"unknown status maps to unknown", "some_random_status", "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MapPluginStatus("create", tt.pluginStatus)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMapPluginStatus_Update(t *testing.T) {
	tests := []struct {
		name         string
		pluginStatus string
		expected     string
	}{
		{"pending maps to updating", "pending", "updating"},
		{"initializing maps to updating", "initializing", "updating"},
		{"ready maps to running", "ready", "running"},
		{"error maps to failed", "error", "failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MapPluginStatus("update", tt.pluginStatus)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMapPluginStatus_Delete(t *testing.T) {
	tests := []struct {
		name         string
		pluginStatus string
		expected     string
	}{
		{"pending maps to deleting", "pending", "deleting"},
		{"not_found maps to deleted", "not_found", "deleted"},
		{"error maps to failed", "error", "failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := MapPluginStatus("delete", tt.pluginStatus)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestMapPluginStatus_UnknownOperation(t *testing.T) {
	result := MapPluginStatus("unknown_operation", "ready")
	assert.Equal(t, "unknown", result)
}

func TestMapPluginStatus_EmptyInputs(t *testing.T) {
	assert.Equal(t, "unknown", MapPluginStatus("", ""))
	assert.Equal(t, "unknown", MapPluginStatus("create", ""))
	assert.Equal(t, "unknown", MapPluginStatus("", "ready"))
}

func TestSupportedOperationTypes(t *testing.T) {
	types := SupportedOperationTypes()
	assert.ElementsMatch(t, []string{"create", "update", "delete"}, types)
}

func TestSupportedPluginStatuses(t *testing.T) {
	tests := []struct {
		operationType string
		expected      []string
	}{
		{"create", []string{"pending", "initializing", "ready", "error"}},
		{"update", []string{"pending", "initializing", "ready", "error"}},
		{"delete", []string{"pending", "not_found", "error"}},
		{"unknown", []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.operationType, func(t *testing.T) {
			statuses := SupportedPluginStatuses(tt.operationType)
			assert.ElementsMatch(t, tt.expected, statuses)
		})
	}
}
