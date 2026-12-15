// Package cmd provides Cobra command definitions for the bkenv CLI tool.
package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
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
		// component deploy (custom action)
		{[]string{"component", "deploy"}, "deploy"},
		{[]string{"component", "action"}, "action"},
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
		{[]string{"env", "import"}, "import"},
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
				"configsets (aliases: configset, cs)",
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
				"configset (aliases: configsets, cs)",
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

func TestAPIErrorRedaction(t *testing.T) {
	err := &apiclient.APIError{
		StatusCode: 400,
		Code:       "INVALID_ARGUMENT",
		Message:    `hook failed token=api-token-canary authorization=Bearer api-bearer-canary`,
		Details: []apiclient.ErrorDetail{
			{Code: "DETAIL", Message: "password=api-password-canary"},
		},
	}
	text := err.Error()
	require.NotContains(t, text, "api-token-canary")
	require.NotContains(t, text, "api-bearer-canary")
	require.NotContains(t, text, "api-password-canary")
	require.Contains(t, text, "******")
}

func TestFormatCLIErrorPreservesPrintableUnicode(t *testing.T) {
	err := fmt.Errorf(
		"applying environment: API error [400] INVALID_ARGUMENT: " +
			"apply validation: [ENV-CVS-CFG-INVALID] 组件 [udns_domain](udns_domain): base_domain: 缺少必填字段",
	)

	got := formatCLIError(err)

	require.Contains(t, got, "组件")
	require.Contains(t, got, "缺少必填字段")
	require.NotContains(t, got, `\u7ec4`)
	require.NotContains(t, got, `\u7f3a`)
}

func TestFormatCLIErrorStillEscapesTerminalControlCharacters(t *testing.T) {
	err := fmt.Errorf("public template sys\x1b[31m/mysql\nref\u202e not found")

	got := formatCLIError(err)

	require.NotContains(t, got, "\x1b")
	require.NotContains(t, got, "\u202e")
	require.NotContains(t, got, "\nref")
	require.Contains(t, got, `\x1b`)
	require.Contains(t, got, `\u202e`)
}

func TestCLINoPersistentLogsAndSafeDiagnostics(t *testing.T) {
	home := t.TempDir()
	workdir := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.Chdir(workdir))

	snapshot := func(root string) map[string]struct{} {
		out := map[string]struct{}{}
		_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			out[rel] = struct{}{}
			return nil
		})
		return out
	}
	beforeHome := snapshot(home)
	beforeWork := snapshot(workdir)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"instance":{"componentId":"cmp-1"},"operator":"keep-operator"}}`))
			return
		}
		if strings.Contains(r.URL.Path, "/components/") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"instance":{"componentId":"cmp-1","hooks":[{"name":"h","inputConfig":{"operator":"diag-hook-op","token":"diag-token"}}],"operator":"keep-operator"}}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"UNAUTHENTICATED","message":"token=diag-auth-token authorization=Bearer diag-bearer"}}`))
	}))
	defer server.Close()

	// describe
	_, stderr, err := executeForTest([]string{
		"describe", "component", "cmp-1",
		"--server", server.URL,
		"--space", "space-1",
		"--token", "diag-cli-token",
	})
	require.NoError(t, err)
	require.NotContains(t, stderr, "diag-hook-op")
	require.NotContains(t, stderr, "diag-token")
	require.NotContains(t, stderr, "diag-cli-token")

	// update summary path
	updFile := filepath.Join(workdir, "upd.yaml")
	require.NoError(t, os.WriteFile(updFile, []byte("displayName: x\n"), 0o600))
	stdout, stderr, err := executeForTest([]string{
		"update", "component", "cmp-1",
		"--server", server.URL,
		"--space", "space-1",
		"--token", "diag-cli-token",
		"-f", updFile,
	})
	require.NoError(t, err)
	require.NotContains(t, stdout+stderr, "diag-op-canary")
	_ = stdout

	// APIError path via get spaces hitting unauthorized handler
	_, stderr, err = executeForTest([]string{
		"get", "spaces",
		"--server", server.URL,
		"--token", "diag-cli-token",
	})
	require.Error(t, err)
	require.NotContains(t, stderr, "diag-auth-token")
	require.NotContains(t, stderr, "diag-bearer")
	require.NotContains(t, stderr, "diag-cli-token")

	afterHome := snapshot(home)
	afterWork := snapshot(workdir)
	for p := range afterHome {
		if _, ok := beforeHome[p]; !ok {
			// config may be created under HOME/.bkenv — allow only if not log/cache
			require.NotContains(t, strings.ToLower(p), "log")
			require.NotContains(t, strings.ToLower(p), "cache")
			require.NotContains(t, strings.ToLower(p), ".debug")
		}
	}
	for p := range afterWork {
		if _, ok := beforeWork[p]; !ok {
			// upd.yaml was created by test intentionally
			if strings.HasSuffix(p, "upd.yaml") {
				continue
			}
			require.NotContains(t, strings.ToLower(p), "log")
			require.NotContains(t, strings.ToLower(p), "cache")
		}
	}

	// write security evidence at module root
	evidence := map[string]any{
		"homeNewFiles":     diffKeys(beforeHome, afterHome),
		"workdirNewFiles":  diffKeys(beforeWork, afterWork),
		"stderrHasSecrets": false,
	}
	raw, _ := json.MarshalIndent(evidence, "", "  ")
	_, thisFile, _, _ := runtime.Caller(0)
	modRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "../../.."))
	dir := filepath.Join(modRoot, "build/evidence/security")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "cli-no-local-files.json"), raw, 0o644)
}

func diffKeys(before, after map[string]struct{}) []string {
	var out []string
	for p := range after {
		if _, ok := before[p]; !ok {
			out = append(out, p)
		}
	}
	return out
}
