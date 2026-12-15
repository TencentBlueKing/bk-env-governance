package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
	"github.com/stretchr/testify/require"
)

func TestApplyCommandRequiresFileAndHasNoYAMLContentFlag(t *testing.T) {
	cmd := newApplyCmd()
	cmd.SetArgs(nil)
	err := cmd.Execute()
	require.ErrorContains(t, err, "--file")
	require.Nil(t, cmd.Flags().Lookup("yaml-content"))
}

func TestReadApplyYAMLFileAndStdinBoundary(t *testing.T) {
	t.Parallel()
	temp := t.TempDir() + "/environment.yaml"
	content := "version: \"1\"\nkind: Environment\nmetadata: {name: demo}\ncomponents: []\n"
	require.NoError(t, os.WriteFile(temp, []byte(content), 0o600))

	fromFile, err := readApplyYAML(strings.NewReader("unused"), temp)
	require.NoError(t, err)
	require.Equal(t, content, fromFile)

	fromStdin, err := readApplyYAML(strings.NewReader(content), "-")
	require.NoError(t, err)
	require.Equal(t, content, fromStdin)

	_, err = readApplyYAML(strings.NewReader(strings.Repeat("x", maxApplyYAMLBytes+1)), "-")
	require.ErrorContains(t, err, "4 MiB")
}

func TestRenderApplyResultFixedTextAndTaskIDs(t *testing.T) {
	t.Parallel()
	data := map[string]any{
		"environmentId":                 "env-1",
		"environmentName":               "demo",
		"environmentMetadataWillUpdate": true,
		"diff": map[string]any{
			"create":    []any{map[string]any{"name": "new", "pending": true}},
			"update":    []any{map[string]any{"name": "changed", "pending": true, "changedBlocks": []any{"inputConfig", "dependencies"}}},
			"delete":    []any{map[string]any{"name": "old", "pending": true}},
			"unchanged": []any{map[string]any{"name": "same", "pending": false}},
		},
		"summary":      map[string]any{"create": float64(1), "update": float64(1), "delete": float64(1), "unchanged": float64(1)},
		"deleteTaskId": "delete-1",
		"taskId":       "sync-1",
	}
	var output bytes.Buffer
	require.NoError(t, renderApplyResult(&output, data))
	text := output.String()
	require.Contains(t, text, "Environment: demo (env-1)")
	require.Contains(t, text, "Environment metadata will update")
	require.Contains(t, text, "+ CREATE")
	require.Contains(t, text, "changed: inputConfig, dependencies")
	require.Contains(t, text, "Delete task created: delete-1")
	require.Contains(t, text, "Sync task created: sync-1")
}

func TestRenderApplyResultEscapesTerminalControlCharacters(t *testing.T) {
	data := map[string]any{
		"environmentName": "demo\x1b[31m\nforged",
		"diff": map[string]any{
			"create": []any{map[string]any{"name": "app\u202emain\x1b[2J"}},
		},
		"summary": map[string]any{"create": float64(1)},
	}
	var output bytes.Buffer

	require.NoError(t, renderApplyResult(&output, data))
	require.NotContains(t, output.String(), "\x1b")
	require.NotContains(t, output.String(), "\u202e")
	require.NotContains(t, output.String(), "\nforged")
	require.Contains(t, output.String(), `\x1b`)
	require.Contains(t, output.String(), `\u202e`)
}

func TestRenderApplyResultPreservesChinese(t *testing.T) {
	data := map[string]any{
		"environmentName": "演示环境",
		"diff": map[string]any{
			"create": []any{map[string]any{"name": "组件A"}},
		},
		"summary": map[string]any{"create": float64(1)},
	}
	var output bytes.Buffer

	require.NoError(t, renderApplyResult(&output, data))
	require.Contains(t, output.String(), "演示环境")
	require.Contains(t, output.String(), "组件A")
	require.NotContains(t, output.String(), `\u`)
}

func TestApplyCommandSuccessHonorsDryRunOverDeployAndUsesFixedOutput(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	manifestPath := t.TempDir() + "/apply.yaml"
	require.NoError(t, os.WriteFile(manifestPath, []byte(
		"version: \"1\"\nkind: Environment\nmetadata: {name: demo}\ncomponents: []\n",
	), 0o600))
	var requestBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		require.Equal(t, http.MethodPost, request.Method)
		require.Equal(t, "/api/v1/spaces/space-1/environments/apply", request.URL.Path)
		body, err := io.ReadAll(request.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &requestBody))
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"data":{
			"environmentName":"demo",
			"dryRun":true,
			"diff":{"create":[],"update":[],"delete":[],"unchanged":[]},
			"summary":{"create":0,"update":0,"delete":0,"unchanged":0}
		}}`))
	}))
	defer server.Close()
	command := newApplyCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	require.NoError(t, command.Flags().Set("output", "json"))

	stdout, stderr, err := testutil.ExecuteCommand(
		t,
		command,
		[]string{"--file", manifestPath, "--dry-run", "--deploy"},
		"",
	)

	require.NoError(t, err)
	require.Empty(t, stderr)
	require.Equal(t, false, requestBody["deploy"])
	require.Equal(t, true, requestBody["dryRun"])
	require.Contains(t, stdout, "Environment: demo (will create)")
	require.NotContains(t, stdout, `"environmentName"`)
}

func TestApplyCommandFailureRedactsServerErrorAgain(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	manifestPath := t.TempDir() + "/apply.yaml"
	require.NoError(t, os.WriteFile(manifestPath, []byte(
		"version: \"1\"\nkind: Environment\nmetadata: {name: demo}\ncomponents: []\n",
	), 0o600))
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = writer.Write([]byte(
			`{"error":{"code":"INVALID_ARGUMENT","message":"secret_id=cli-kv-canary Bearer  header.payload.cli-jwt-canary"}}`,
		))
	}))
	defer server.Close()
	command := newApplyCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))

	_, _, err := testutil.ExecuteCommand(t, command, []string{"--file", manifestPath}, "")

	require.Error(t, err)
	require.NotContains(t, err.Error(), "cli-kv-canary")
	require.NotContains(t, err.Error(), "cli-jwt-canary")
	require.Contains(t, err.Error(), "******")
}

func TestApplyCommandFailureRedactsAdditionalSensitiveKeys(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	manifestPath := t.TempDir() + "/apply.yaml"
	require.NoError(t, os.WriteFile(manifestPath, []byte(
		"version: \"1\"\nkind: Environment\nmetadata: {name: demo}\ncomponents: []\n",
	), 0o600))
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = writer.Write([]byte(
			`{"error":{"code":"INVALID_ARGUMENT","message":"` +
				`account_password=cli-account-password-canary ` +
				`secret_id=cli-secret-id-canary ` +
				`secret_key=cli-secret-key-canary ` +
				`app_secret=cli-app-secret-canary ` +
				`bk_app_secret=cli-bk-app-secret-canary"}}`,
		))
	}))
	defer server.Close()

	_, stderr, err := executeForTest([]string{
		"apply", "--file", manifestPath,
		"--server", server.URL,
		"--space", "space-1",
		"--token", "test-token",
	})

	require.Error(t, err)
	combined := err.Error() + stderr
	for _, canary := range []string{
		"cli-account-password-canary",
		"cli-secret-id-canary",
		"cli-secret-key-canary",
		"cli-app-secret-canary",
		"cli-bk-app-secret-canary",
	} {
		require.NotContains(t, combined, canary)
	}
	require.Contains(t, stderr, "******")
}

func TestApplyCommandFailureEscapesTerminalControlCharactersInStderr(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	manifestPath := t.TempDir() + "/apply.yaml"
	require.NoError(t, os.WriteFile(manifestPath, []byte(
		"version: \"1\"\nkind: Environment\nmetadata: {name: demo}\ncomponents: []\n",
	), 0o600))
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = writer.Write([]byte(
			`{"error":{"code":"INVALID_ARGUMENT","message":"public template sys` +
				"\x1b[31m" + `/mysql` + "\nref\u202e" + ` not found"}}`,
		))
	}))
	defer server.Close()

	_, stderr, err := executeForTest([]string{
		"apply", "--file", manifestPath,
		"--server", server.URL,
		"--space", "space-1",
		"--token", "test-token",
	})

	require.Error(t, err)
	require.NotContains(t, stderr, "\x1b")
	require.NotContains(t, stderr, "\u202e")
	require.NotContains(t, stderr, "\nref")
	require.Contains(t, stderr, `\x1b`)
}

func TestApplyCommandFailurePreservesChineseInStderr(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	manifestPath := t.TempDir() + "/apply.yaml"
	require.NoError(t, os.WriteFile(manifestPath, []byte(
		"version: \"1\"\nkind: Environment\nmetadata: {name: demo}\ncomponents: []\n",
	), 0o600))
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		writer.WriteHeader(http.StatusBadRequest)
		_, _ = writer.Write([]byte(
			`{"error":{"code":"INVALID_ARGUMENT","message":` +
				`"apply validation: [ENV-CVS-CFG-INVALID] 组件 [udns_domain](udns_domain): base_domain: 缺少必填字段"}}`,
		))
	}))
	defer server.Close()

	_, stderr, err := executeForTest([]string{
		"apply", "--file", manifestPath,
		"--server", server.URL,
		"--space", "space-1",
		"--token", "test-token",
	})

	require.Error(t, err)
	require.Contains(t, stderr, "组件")
	require.Contains(t, stderr, "缺少必填字段")
	require.NotContains(t, stderr, `\u7ec4`)
	require.NotContains(t, stderr, `\u7f3a`)
}

func TestApplyCommandRoutesConfigSetManifest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(dir+"/start.sh", []byte("echo start"), 0o600))
	manifestPath := dir + "/configset.yaml"
	require.NoError(t, os.WriteFile(manifestPath, []byte(
		"kind: ConfigSet\nmetadata: {name: game}\nfiles:\n  - {name: start.sh, file: start.sh}\n",
	), 0o600))
	var posted map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.Method == http.MethodGet {
			writer.WriteHeader(http.StatusNotFound)
			_, _ = writer.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"not found"}}`))
			return
		}
		body, _ := io.ReadAll(request.Body)
		_ = json.Unmarshal(body, &posted)
		_, _ = writer.Write([]byte(`{"data":{"configSet":{"name":"game","latestVersion":1}}}`))
	}))
	defer server.Close()
	command := newApplyCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))

	stdout, _, err := testutil.ExecuteCommand(t, command, []string{"--file", manifestPath}, "")
	require.NoError(t, err)
	require.Contains(t, stdout, `configset "game" created.`)
	files, _ := posted["files"].([]any)
	require.Len(t, files, 1)
	require.Equal(t, "echo start", files[0].(map[string]any)["content"])

	command = newApplyCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	_, _, err = testutil.ExecuteCommand(t, command, []string{"--file", manifestPath, "--dry-run"}, "")
	require.ErrorContains(t, err, "--dry-run is not supported")
}

func TestApplyCommandRejectsUnknownManifestKind(t *testing.T) {
	command := newApplyCmd()
	command.SetArgs([]string{"--file", "-"})
	command.SetIn(strings.NewReader("kind: Unknown\nmetadata: {name: game}\n"))
	require.ErrorContains(t, command.Execute(), `unsupported manifest kind "Unknown"`)
}
