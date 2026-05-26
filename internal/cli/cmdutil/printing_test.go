// Package cmdutil provides package functionality.
package cmdutil

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrintResult_WithData(t *testing.T) {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	cmd.Flags().String("output", "json", "")

	data := map[string]interface{}{"name": "test"}
	err := PrintResult(cmd, data, "space", "test", "created")
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "test")
}

func TestPrintResult_WithoutData(t *testing.T) {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	cmd.Flags().String("output", "", "")

	err := PrintResult(cmd, nil, "space", "my-space", "enabled")
	require.NoError(t, err)
	assert.Equal(t, "space \"my-space\" enabled successful.\n", buf.String())
}
