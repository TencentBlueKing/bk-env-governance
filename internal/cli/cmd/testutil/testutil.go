// Package testutil provides shared helpers for CLI command tests.
package testutil

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// AddGlobalFlags adds the standard CLI global flags for leaf-command tests.
// Existing flags are preserved to avoid duplicate registration.
func AddGlobalFlags(cmd *cobra.Command) {
	flags := cmd.Flags()
	if flags.Lookup("space") == nil {
		flags.String("space", "", "target space")
	}
	if flags.Lookup("output") == nil {
		flags.StringP("output", "o", "table", "output format")
	}
	if flags.Lookup("columns") == nil {
		flags.String("columns", "", "comma-separated columns")
	}
	if flags.Lookup("server") == nil {
		flags.String("server", "", "API server address")
	}
	if flags.Lookup("token") == nil {
		flags.String("token", "", "authentication token")
	}
}

// ExecuteCommand runs a Cobra command with in-memory stdio for tests.
func ExecuteCommand(t *testing.T, cmd *cobra.Command, args []string, stdin string) (string, string, error) {
	t.Helper()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs(args)

	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}
