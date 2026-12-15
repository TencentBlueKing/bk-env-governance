// Package component_templates provides CLI commands for component templates.
package component_templates

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
)

// TestGetCmd_NoSpace_DefaultsToGlobal verifies global listing works without a
// space flag.
func TestGetCmd_NoSpace_DefaultsToGlobal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"templates":[],"page":1,"pageSize":20,"total":0}}`))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)
	assert.Equal(t, "/api/v1/spaces/-/component-templates", gotPath)
}

// TestGetCmd_ListTemplates_UsesProviderQuery verifies provider filters are encoded.
func TestGetCmd_ListTemplates_UsesProviderQuery(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string
	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"templates":[{"templateId":"tpl-redis","name":"redis",` +
				`"displayName":"Redis Cache","category":"middleware",` +
				`"componentType":"stateful","provider":"official",` +
				`"status":"active","enabled":true}],` +
				`"page":3,"pageSize":40,"total":1}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("category", "middleware"))
	require.NoError(t, cmd.Flags().Set("provider", "official"))
	require.NoError(t, cmd.Flags().Set("status", "active"))
	require.NoError(t, cmd.Flags().Set("page", "3"))
	require.NoError(t, cmd.Flags().Set("page-size", "40"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/space-abc123/component-templates", gotPath)
	assert.Equal(t, "middleware", first(gotQuery["category"]))
	assert.Equal(t, "official", first(gotQuery["provider"]))
	assert.Equal(t, "active", first(gotQuery["status"]))
	assert.Equal(t, "3", first(gotQuery["page"]))
	assert.Equal(t, "40", first(gotQuery["pageSize"]))
	assert.Contains(t, stdout, "tpl-redis")
	assert.Contains(t, stdout, "redis")
	assert.Contains(t, stdout, "Redis Cache")
	assert.Contains(t, stdout, "stateful")
}

// TestDescribeCmd_CamelCaseTemplateFields verifies describe output keeps
// camel-case template fields.
func TestDescribeCmd_CamelCaseTemplateFields(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"template":{"templateId":"tpl-redis","name":"redis",` +
				`"displayName":"Redis Cache","category":"middleware",` +
				`"componentType":"stateful","provider":"official",` +
				`"status":"active","enabled":true,` +
				`"createdAt":"2026-04-09T12:00:00Z","createdBy":"tester",` +
				`"updatedAt":"2026-04-09T13:00:00Z","updatedBy":"tester2"}}}`,
		))
	}))
	defer srv.Close()

	cmd := newDescribeCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"tpl-redis"}, "")
	require.NoError(t, err)

	assert.Contains(t, stdout, "Display Name")
	assert.Contains(t, stdout, "Redis Cache")
	assert.Contains(t, stdout, "Component Type")
	assert.Contains(t, stdout, "stateful")
	assert.Contains(t, stdout, "Created By")
	assert.Contains(t, stdout, "tester")
	assert.Contains(t, stdout, "Updated By")
	assert.Contains(t, stdout, "tester2")
}

// TestComponentTemplateCommands_UseIDsInCommandMetadata verifies command
// metadata uses template IDs.
func TestComponentTemplateCommands_UseIDsInCommandMetadata(t *testing.T) {
	getCmd := newGetCmd()
	describeCmd := newDescribeCmd()

	assert.Equal(t, "component-templates [id]", getCmd.Use)
	assert.Contains(t, getCmd.Long, "by ID")
	assert.Contains(t, getCmd.Example, "bkenv get component-templates tpl-abc123")

	assert.Equal(t, "component-template <id>", describeCmd.Use)
	assert.Contains(t, describeCmd.Example, "bkenv describe component-template tpl-abc123")
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func TestDescribeComponentTemplateHooks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	requestCount := 0
	var paths []string
	var hookQuery map[string][]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "lifecycle-hook-templates") {
			hookQuery = r.URL.Query()
			_, _ = w.Write([]byte(`{"data":{"templates":[{"name":"http-hook","supportedEvents":["afterCreate"],"inputSchema":{"type":"object","properties":{"url":{"type":"string"}}}}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"template":{"templateId":"tpl-1","name":"mysql","componentType":"mysql","displayName":"MySQL"}}}`))
	}))
	defer server.Close()

	cmd := newDescribeCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", server.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-1"))
	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"tpl-1"}, "")
	require.NoError(t, err)
	require.Equal(t, 2, requestCount)
	require.Contains(t, paths[1], "/api/v1/spaces/space-1/lifecycle-hook-templates")
	require.Equal(t, "mysql", first(hookQuery["componentType"]))
	require.Contains(t, stdout, "Available Lifecycle Hook Templates")
	require.Contains(t, stdout, "http-hook")
	require.Contains(t, stdout, "inputSchema")

	cmdJSON := newDescribeCmd()
	testutil.AddGlobalFlags(cmdJSON)
	require.NoError(t, cmdJSON.Flags().Set("server", server.URL))
	require.NoError(t, cmdJSON.Flags().Set("space", "space-1"))
	require.NoError(t, cmdJSON.Flags().Set("output", "json"))
	stdout, _, err = testutil.ExecuteCommand(t, cmdJSON, []string{"tpl-1"}, "")
	require.NoError(t, err)
	require.Contains(t, stdout, "lifecycleHookTemplates")
	require.Contains(t, stdout, "inputSchema")
}

func TestDescribeComponentTemplateHookFallback(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	// none
	serverNone := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "lifecycle-hook-templates") {
			_, _ = w.Write([]byte(`{"data":{"templates":[]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"template":{"templateId":"tpl-1","name":"mysql","componentType":"mysql"}}}`))
	}))
	defer serverNone.Close()
	cmd := newDescribeCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", serverNone.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-1"))
	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"tpl-1"}, "")
	require.NoError(t, err)
	require.Contains(t, stdout, "<none>")

	// unknown + warning
	serverFail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "lifecycle-hook-templates") {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"code":"INTERNAL","message":"token=ct-fail-token-canary"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"template":{"templateId":"tpl-1","name":"mysql","componentType":"mysql","displayName":"MySQL"}}}`))
	}))
	defer serverFail.Close()
	cmd2 := newDescribeCmd()
	testutil.AddGlobalFlags(cmd2)
	require.NoError(t, cmd2.Flags().Set("server", serverFail.URL))
	require.NoError(t, cmd2.Flags().Set("space", "space-1"))
	stdout, stderr, err := testutil.ExecuteCommand(t, cmd2, []string{"tpl-1"}, "")
	require.NoError(t, err)
	require.Contains(t, stdout, "<unknown>")
	require.Contains(t, stdout, "MySQL")
	require.Contains(t, stderr, "Warning:")
	require.NotContains(t, stderr, "ct-fail-token-canary")
}
