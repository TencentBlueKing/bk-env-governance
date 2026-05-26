// Package plugins provides CLI commands for plugin management.
package plugins

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
)

// TestCreateCmd_RegisterPlugin_PostsJSONBody verifies plugin registration
// posts JSON bodies.
func TestCreateCmd_RegisterPlugin_PostsJSONBody(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string
	var gotBody map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		b, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(b, &gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"plugin":{"name":"my-plugin"}}}`))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("output", "json"))
	require.NoError(t, cmd.Flags().Set("name", "my-plugin"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/plugins", gotPath)
	assert.Equal(t, "my-plugin", gotBody["name"])
	assert.Contains(t, stdout, "my-plugin")
}

// TestGetCmd_ListPlugins_EncodesStatusAndPagination verifies list requests
// encode status and pagination.
func TestGetCmd_ListPlugins_EncodesStatusAndPagination(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string
	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"plugins":[{"name":"p1","displayName":"P One",` +
				`"status":"active","enabled":true,"version":"1.0.0",` +
				`"createdAt":"2026-03-25T00:00:00Z"}],` +
				`"page":3,"pageSize":10,"total":1}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("status", "active"))
	require.NoError(t, cmd.Flags().Set("page", "3"))
	require.NoError(t, cmd.Flags().Set("page-size", "10"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/plugins", gotPath)
	assert.Equal(t, "active", first(gotQuery["status"]))
	assert.Equal(t, "3", first(gotQuery["page"]))
	assert.Equal(t, "10", first(gotQuery["pageSize"]))
	assert.Contains(t, stdout, "p1")
	assert.Contains(t, stdout, "P One")
}

// TestGetCmd_GetPlugin_UsesPluginPath verifies plugin fetches use the plugin path.
func TestGetCmd_GetPlugin_UsesPluginPath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"plugin":{"name":"helm","displayName":"Helm",` +
				`"status":"active","enabled":true,"version":"2",` +
				`"createdAt":"2026-03-25T00:00:00Z"}}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("output", "json"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"helm"}, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/plugins/helm", gotPath)
	assert.Contains(t, stdout, "helm")
}

// TestEnableCmd_PostsToEnablePath verifies enable posts to the enable endpoint.
func TestEnableCmd_PostsToEnablePath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"plugin":{"name":"p1","enabled":true}}}`))
	}))
	defer srv.Close()

	cmd := newEnableCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("output", "json"))

	_, _, err := testutil.ExecuteCommand(t, cmd, []string{"p1"}, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/plugins/p1/enable", gotPath)
}

// TestDisableCmd_PostsDisableWithEmptyJSONBody verifies disable posts an empty JSON body.
func TestDisableCmd_PostsDisableWithEmptyJSONBody(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string
	var gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		b, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		gotBody = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cmd := newDisableCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"p-off"}, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/plugins/p-off/disable", gotPath)
	assert.Equal(t, "{}", gotBody)
	assert.Contains(t, stdout, `plugin "p-off" disable successful`)
}

// TestDeprecateCmd_PostsDeprecateWithEmptyJSONBody verifies deprecate posts an empty JSON body.
func TestDeprecateCmd_PostsDeprecateWithEmptyJSONBody(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string
	var gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		b, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		gotBody = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cmd := newDeprecateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"legacy-pl"}, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/plugins/legacy-pl/deprecate", gotPath)
	assert.Equal(t, "{}", gotBody)
	assert.Contains(t, stdout, `plugin "legacy-pl" deprecate successful`)
}

// TestPluginCommands_UsePluginIDsInCommandMetadata verifies command metadata uses plugin IDs.
func TestPluginCommands_UsePluginIDsInCommandMetadata(t *testing.T) {
	getCmd := newGetCmd()
	describeCmd := newDescribeCmd()
	deleteCmd := newDeleteCmd()
	enableCmd := newEnableCmd()
	disableCmd := newDisableCmd()
	deprecateCmd := newDeprecateCmd()

	assert.Equal(t, "plugins [id]", getCmd.Use)
	assert.Contains(t, getCmd.Long, "by ID")
	assert.Contains(t, getCmd.Example, "bkenv get plugins plugin-abc123")

	assert.Equal(t, "plugin <id>", describeCmd.Use)
	assert.Contains(t, describeCmd.Example, "bkenv describe plugin plugin-abc123")

	assert.Equal(t, "plugin <id>", deleteCmd.Use)
	assert.Contains(t, deleteCmd.Example, "bkenv delete plugin plugin-abc123")

	assert.Equal(t, "enable <id>", enableCmd.Use)
	assert.Contains(t, enableCmd.Example, "bkenv plugin enable plugin-abc123")

	assert.Equal(t, "disable <id>", disableCmd.Use)
	assert.Contains(t, disableCmd.Example, "bkenv plugin disable plugin-abc123")

	assert.Equal(t, "deprecate <id>", deprecateCmd.Use)
	assert.Contains(t, deprecateCmd.Example, "bkenv plugin deprecate plugin-abc123")
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
