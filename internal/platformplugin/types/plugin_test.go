// Package types provides package functionality.
package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseConfig_NilMap(t *testing.T) {
	var target NamespaceConfig
	err := ParseConfig(nil, &target)
	require.Error(t, err)
	pe, ok := err.(*PluginError)
	require.True(t, ok)
	assert.Equal(t, ErrCodeValidationError, pe.Code)
}

func TestParseConfig_Success(t *testing.T) {
	raw := map[string]interface{}{
		"cluster_id": "BCS-1",
		"name":       "ns1",
	}
	var cfg NamespaceConfig
	require.NoError(t, ParseConfig(raw, &cfg))
	assert.Equal(t, "BCS-1", cfg.ClusterID)
	assert.Equal(t, "ns1", cfg.Name)
}

func TestParseConfig_UnmarshalError(t *testing.T) {
	raw := map[string]interface{}{
		"cluster_id": "BCS-1",
		"name":       12345,
	}
	var cfg NamespaceConfig
	err := ParseConfig(raw, &cfg)
	require.Error(t, err)
}

func TestParseConfig_MarshalError(t *testing.T) {
	var cfg NamespaceConfig
	err := ParseConfig(map[string]interface{}{"bad": func() {}}, &cfg)
	require.Error(t, err)
}
