// Package cmdutil provides package functionality.
package cmdutil

import (
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/config"
)

func TestRequireSpace_FromFlag(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().String("space", "", "")
	require.NoError(t, cmd.Flags().Set("space", "my-space"))

	cfg := &config.Config{DefaultSpace: "default-space"}
	space, err := RequireSpace(cmd, cfg, "environments")
	require.NoError(t, err)
	assert.Equal(t, "my-space", space)
}

func TestRequireSpace_FromConfig(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().String("space", "", "")

	cfg := &config.Config{DefaultSpace: "default-space"}
	space, err := RequireSpace(cmd, cfg, "environments")
	require.NoError(t, err)
	assert.Equal(t, "default-space", space)
}

func TestRequireSpace_Missing(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().String("space", "", "")

	cfg := &config.Config{}
	_, err := RequireSpace(cmd, cfg, "environments")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--space is required for environments")
}

func TestRequireSpace_FlagOverridesConfig(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().String("space", "", "")
	require.NoError(t, cmd.Flags().Set("space", "flag-space"))

	cfg := &config.Config{DefaultSpace: "config-space"}
	space, err := RequireSpace(cmd, cfg, "environments")
	require.NoError(t, err)
	assert.Equal(t, "flag-space", space)
}
