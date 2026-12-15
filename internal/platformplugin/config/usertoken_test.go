package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig_JOBUserTokenDefaultsOff(t *testing.T) {
	cfg, err := LoadConfig(writePluginYAML(t, ""))
	require.NoError(t, err)
	assert.False(t, cfg.BinaryApp.JOB.UserToken)
}

func TestLoadConfig_JOBUserTokenEnabled(t *testing.T) {
	cfg, err := LoadConfig(writePluginYAML(t, `
binary_app:
  job:
    user_token: true
`))
	require.NoError(t, err)
	assert.True(t, cfg.BinaryApp.JOB.UserToken)
}
