// Package cmd provides Cobra command definitions for the bkenv CLI tool.
package cmd

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// findSubcommand walks a Cobra command tree to find the final command for a
// given path of args. Returns the matched command and remaining args.
func findSubcommand(root *cobra.Command, args []string) (*cobra.Command, []string) {
	cmd, remaining, _ := root.Find(args)
	return cmd, remaining
}

func renderHelp(t *testing.T, args ...string) string {
	t.Helper()

	cmd, _ := findSubcommand(rootCmd, args)
	require.NotNil(t, cmd, "command should be found for %v", args)

	var stdout bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stdout)
	cmd.SetArgs([]string{"--help"})

	err := cmd.Help()
	require.NoError(t, err)

	return stdout.String()
}

// TestVerbFirstRouting_GetCommand verifies that "get <resource>" routes exist.
// TestVerbFirstRouting_GetCommand verifies verb-first get command routing.
func TestVerbFirstRouting_GetCommand(t *testing.T) {
	root := rootCmd

	tests := []struct {
		args         []string
		expectName   string
		expectRemain []string
	}{
		// get spaces (list)
		{[]string{"get", "spaces"}, "spaces", nil},
		// get spaces space-abc123 (single)
		{[]string{"get", "spaces", "space-abc123"}, "spaces", []string{"space-abc123"}},
		// get via alias: sp
		{[]string{"get", "sp"}, "spaces", nil},
		// get environments
		{[]string{"get", "environments"}, "environments", nil},
		// get via alias: env
		{[]string{"get", "env"}, "environments", nil},
	}

	for _, tt := range tests {
		t.Run(tt.args[0]+"/"+tt.args[1], func(t *testing.T) {
			cmd, remaining := findSubcommand(root, tt.args)
			require.NotNil(t, cmd, "command should be found for %v", tt.args)
			assert.Equal(t, tt.expectName, cmd.Name(),
				"expected command name %q for args %v, got %q", tt.expectName, tt.args, cmd.Name())
			if tt.expectRemain != nil {
				assert.Equal(t, tt.expectRemain, remaining)
			}
		})
	}
}

// TestVerbFirstRouting_CreateCommand verifies that "create <resource>" routes exist with singular Use.
// TestVerbFirstRouting_CreateCommand verifies verb-first create command routing.
func TestVerbFirstRouting_CreateCommand(t *testing.T) {
	root := rootCmd

	tests := []struct {
		args       []string
		expectName string
	}{
		{[]string{"create", "space"}, "space"},
		{[]string{"create", "env"}, "env"},
	}

	for _, tt := range tests {
		t.Run(tt.args[0]+"/"+tt.args[1], func(t *testing.T) {
			cmd, _ := findSubcommand(root, tt.args)
			require.NotNil(t, cmd)
			assert.Equal(t, tt.expectName, cmd.Name(),
				"expected command name %q for args %v", tt.expectName, tt.args)
		})
	}
}

// TestVerbFirstRouting_DeleteCommand verifies that "delete <resource>" routes exist.
// TestVerbFirstRouting_DeleteCommand verifies verb-first delete command routing.
func TestVerbFirstRouting_DeleteCommand(t *testing.T) {
	root := rootCmd

	cmd, remaining := findSubcommand(root, []string{"delete", "space", "space-abc123"})
	require.NotNil(t, cmd)
	assert.Equal(t, "space", cmd.Name())
	assert.Contains(t, remaining, "space-abc123")
}

// TestVerbFirstRouting_DescribeCommand verifies that "describe <resource>" routes exist.
// TestVerbFirstRouting_DescribeCommand verifies verb-first describe command routing.
func TestVerbFirstRouting_DescribeCommand(t *testing.T) {
	root := rootCmd

	cmd, remaining := findSubcommand(root, []string{"describe", "space", "space-abc123"})
	require.NotNil(t, cmd)
	assert.Equal(t, "space", cmd.Name())
	assert.Contains(t, remaining, "space-abc123")
}

// TestVerbFirstRouting_UpdateCommand verifies that "update <resource>" routes exist.
// TestVerbFirstRouting_UpdateCommand verifies verb-first update command routing.
func TestVerbFirstRouting_UpdateCommand(t *testing.T) {
	root := rootCmd

	tests := []struct {
		args         []string
		expectName   string
		expectRemain []string
	}{
		{[]string{"update", "env", "env-abc123"}, "env", []string{"env-abc123"}},
		{[]string{"update", "component", "cmp-abc123"}, "component", []string{"cmp-abc123"}},
	}

	for _, tt := range tests {
		t.Run(tt.args[1], func(t *testing.T) {
			cmd, remaining := findSubcommand(root, tt.args)
			require.NotNil(t, cmd)
			assert.Equal(t, tt.expectName, cmd.Name())
			assert.Contains(t, remaining, tt.expectRemain[0])
		})
	}
}

// TestVerbFirstRouting_CustomCommandsRetainResourceFirst verifies that custom actions
// remain under the resource subcommand group.
// TestVerbFirstRouting_CustomCommandsRetainResourceFirst verifies custom
// commands keep resource-first routing.
func TestVerbFirstRouting_CustomCommandsRetainResourceFirst(t *testing.T) {
	root := rootCmd

	tests := []struct {
		args       []string
		expectName string
	}{
		// space enable (custom action)
		{[]string{"space", "enable"}, "enable"},
		{[]string{"space", "disable"}, "disable"},
		// env deploy (custom action)
		{[]string{"env", "deploy"}, "deploy"},
		{[]string{"env", "stop"}, "stop"},
		{[]string{"env", "restart"}, "restart"},
		{[]string{"env", "destroy"}, "destroy"},
		{[]string{"env", "archive"}, "archive"},
		{[]string{"env", "export"}, "export"},
		{[]string{"env", "import"}, "import"},
	}

	for _, tt := range tests {
		t.Run(tt.args[0]+"/"+tt.args[1], func(t *testing.T) {
			cmd, _ := findSubcommand(root, tt.args)
			require.NotNil(t, cmd, "custom command should be found for %v", tt.args)
			assert.Equal(t, tt.expectName, cmd.Name())
		})
	}
}

// TestVerbFirstRouting_OldCommandsDoNotExist verifies that old-style commands
// (e.g. "spaces", "create-space") are no longer top-level commands.
// TestVerbFirstRouting_OldCommandsDoNotExist verifies legacy resource-first
// commands are absent.
func TestVerbFirstRouting_OldCommandsDoNotExist(t *testing.T) {
	root := rootCmd

	oldCommands := []struct {
		args    []string
		oldName string
	}{
		{[]string{"spaces"}, "spaces"},
		{[]string{"create-space"}, "create-space"},
		{[]string{"delete-space"}, "delete-space"},
		{[]string{"describe-spaces"}, "describe-spaces"},
		{[]string{"environments"}, "environments"},
		{[]string{"create-env"}, "create-env"},
		{[]string{"delete-env"}, "delete-env"},
	}

	for _, tt := range oldCommands {
		t.Run(tt.oldName, func(t *testing.T) {
			cmd, _ := findSubcommand(root, tt.args)
			// cmd.Find always returns a command (at least the root). We check
			// that the resolved command is NOT the old-style command.
			if cmd != nil {
				assert.NotEqual(t, tt.oldName, cmd.Name(),
					"old command %q should not exist as top-level command", tt.oldName)
			}
		})
	}
}

// TestVerbFirstRouting_TopLevelVerbsExist verifies that get/create/delete/update/describe
// exist as direct children of the root command.
// TestVerbFirstRouting_TopLevelVerbsExist verifies top-level verb aliases are available.
func TestVerbFirstRouting_TopLevelVerbsExist(t *testing.T) {
	root := rootCmd

	verbs := []string{"get", "create", "delete", "update", "describe"}
	for _, verb := range verbs {
		t.Run(verb, func(t *testing.T) {
			cmd, _ := findSubcommand(root, []string{verb})
			require.NotNil(t, cmd)
			assert.Equal(t, verb, cmd.Name(),
				"%q should be a top-level command", verb)
		})
	}
}

// TestVerbHelp_IncludesInlineAliases verifies help output includes inline aliases.
func TestVerbHelp_IncludesInlineAliases(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		expected []string
	}{
		{
			name: "get",
			args: []string{"get"},
			expected: []string{
				"spaces (aliases: space, sp)",
				"environments (aliases: env, envs)",
				"components (aliases: component, comp, comps)",
				"component-templates (aliases: component-template, ct)",
				"members (aliases: member)",
				"tasks (aliases: task)",
				"plugins (aliases: plugin)",
			},
		},
		{
			name: "create",
			args: []string{"create"},
			expected: []string{
				"space (aliases: spaces, sp)",
				"env (aliases: environments, envs)",
				"component (aliases: components, comp, comps)",
				"member (aliases: members)",
				"plugin (aliases: plugins)",
			},
		},
		{
			name: "update",
			args: []string{"update"},
			expected: []string{
				"env (aliases: environments, envs)",
				"component (aliases: components, comp, comps)",
			},
		},
		{
			name: "delete",
			args: []string{"delete"},
			expected: []string{
				"space (aliases: spaces, sp)",
				"env (aliases: environments, envs)",
				"component (aliases: components, comp, comps)",
				"member (aliases: members)",
				"plugin (aliases: plugins)",
			},
		},
		{
			name: "describe",
			args: []string{"describe"},
			expected: []string{
				"space (aliases: spaces, sp)",
				"env (aliases: environments, envs)",
				"component (aliases: components, comp, comps)",
				"component-template (aliases: component-templates, ct)",
				"member (aliases: members)",
				"task (aliases: tasks)",
				"plugin (aliases: plugins)",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			help := renderHelp(t, tt.args...)
			for _, want := range tt.expected {
				assert.True(
					t,
					strings.Contains(help, want),
					"help for %v should contain %q\nactual output:\n%s",
					tt.args,
					want,
					help,
				)
			}
		})
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()

	_, currentFile, _, ok := runtime.Caller(0)
	require.True(t, ok, "resolve current file path")

	return filepath.Clean(filepath.Join(filepath.Dir(currentFile), "..", "..", ".."))
}

// TestVersionCommand_PrintsInjectedBuildInfo verifies injected build metadata
// is rendered.
func TestVersionCommand_PrintsInjectedBuildInfo(t *testing.T) {
	t.Helper()

	oldVersion := Version
	oldBuildTime := BuildTime
	oldGitHash := GitHash
	t.Cleanup(func() {
		Version = oldVersion
		BuildTime = oldBuildTime
		GitHash = oldGitHash
	})

	Version = "v1.2.3"
	BuildTime = "20260326_120000"
	GitHash = "abc1234"

	var stdout bytes.Buffer
	versionCmd := newVersionCmd()
	versionCmd.SetOut(&stdout)
	versionCmd.Run(versionCmd, nil)

	assert.Equal(t, "bkenv version v1.2.3 (built 20260326_120000, git abc1234)\n", stdout.String())
}

// TestVersionCommand_UsesMainPackageLdflags verifies main package ldflags are
// surfaced.
func TestVersionCommand_UsesMainPackageLdflags(t *testing.T) {
	t.Helper()

	const (
		version   = "v1.2.3"
		buildTime = "20260326_120000"
		gitHash   = "abc1234"
	)

	binaryPath := filepath.Join(t.TempDir(), "bkenv")
	buildCmd := exec.Command(
		"go",
		"build",
		"-ldflags",
		"-X main.Version="+version+" -X main.BuildTime="+buildTime+" -X main.GitHash="+gitHash,
		"-o",
		binaryPath,
		"./cmd/bkenv",
	)
	buildCmd.Dir = repoRoot(t)

	buildOutput, err := buildCmd.CombinedOutput()
	require.NoError(t, err, "build bkenv with ldflags: %s", string(buildOutput))

	versionCmd := exec.Command(binaryPath, "version")
	versionOutput, err := versionCmd.CombinedOutput()
	require.NoError(t, err, "run bkenv version: %s", string(versionOutput))
	assert.Equal(t, "bkenv version v1.2.3 (built 20260326_120000, git abc1234)\n", string(versionOutput))
}

// TestRootCommandMetadata_UsesSpaceIDs verifies root metadata uses space identifiers.
func TestRootCommandMetadata_UsesSpaceIDs(t *testing.T) {
	spaceFlag := rootCmd.PersistentFlags().Lookup("space")
	require.NotNil(t, spaceFlag)
	assert.Equal(t, "target space ID (overrides config file and BKENV_SPACE)", spaceFlag.Usage)
	assert.Contains(t, rootCmd.Example, "bkenv config set-space space-abc123")
	assert.Contains(t, rootCmd.Example, "bkenv get environments --space space-abc123")
	assert.Contains(t, rootCmd.Example, "bkenv env deploy env-abc123 --space space-abc123")

	configCmd := newConfigCmd()
	assert.Contains(t, configCmd.Long, "set-space     Set the default space ID")

	setSpaceCmd := newConfigSetSpaceCmd()
	assert.Equal(t, "set-space <id>", setSpaceCmd.Use)
	assert.Contains(t, setSpaceCmd.Long, "default space ID")
	assert.Contains(t, setSpaceCmd.Example, "bkenv config set-space space-abc123")
}
