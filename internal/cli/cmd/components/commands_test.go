// Package components provides CLI commands for component instances and templates.
package components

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

// TestGetCmd_ListComponents_RequiresEnv verifies listing components requires
// an environment flag.
func TestGetCmd_ListComponents_RequiresEnv(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", "https://example.com"))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--env is required when listing components")
}

// TestGetCmd_ListComponents_EncodesFiltersAndPath verifies filters and paths
// are encoded correctly.
func TestGetCmd_ListComponents_EncodesFiltersAndPath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string
	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"instances":[{"name":"comp-1","displayName":"Redis",` +
				`"category":"database","status":"running",` +
				`"healthStatus":"healthy","componentType":"stateful"}],` +
				`"page":1,"pageSize":30,"total":1}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("env", "env-123"))
	require.NoError(t, cmd.Flags().Set("status", "running"))
	require.NoError(t, cmd.Flags().Set("category", "database"))
	require.NoError(t, cmd.Flags().Set("shared", "true"))
	require.NoError(t, cmd.Flags().Set("derived", "true"))
	require.NoError(t, cmd.Flags().Set("page-size", "30"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/space-abc123/environments/env-123/components", gotPath)
	assert.Equal(t, "running", first(gotQuery["status"]))
	assert.Equal(t, "database", first(gotQuery["category"]))
	assert.Equal(t, "true", first(gotQuery["sharedOnly"]))
	assert.Equal(t, "derived", first(gotQuery["instanceType"]))
	assert.Equal(t, "30", first(gotQuery["pageSize"]))
	assert.Contains(t, stdout, "comp-1")
	assert.Contains(t, stdout, "Redis")
}

// TestCreateCmd_CreateComponent_UsesEnvironmentPathAndBody verifies create
// requests use the environment path and body.
func TestCreateCmd_CreateComponent_UsesEnvironmentPathAndBody(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string
	var gotBody map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"component":{"name":"comp-1","environmentId":"env-123"}}}`))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("output", "json"))
	require.NoError(t, cmd.Flags().Set("template-id", "tpl-1"))
	require.NoError(t, cmd.Flags().Set("name", "comp-1"))
	require.NoError(t, cmd.Flags().Set("env", "env-123"))
	require.NoError(t, cmd.Flags().Set("display-name", "Redis"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/environments/env-123/components", gotPath)
	assert.Equal(t, "tpl-1", gotBody["templateId"])
	assert.Equal(t, "comp-1", gotBody["name"])
	assert.Equal(t, "env-123", gotBody["environmentId"])
	assert.Contains(t, stdout, `"component"`)
}

// TestComponentCommands_UseIDsInCommandMetadata verifies command metadata uses component IDs.
func TestComponentCommands_UseIDsInCommandMetadata(t *testing.T) {
	getCmd := newGetCmd()
	createCmd := newCreateCmd()
	describeCmd := newDescribeCmd()
	deleteCmd := newDeleteCmd()

	assert.Equal(t, "components [id]", getCmd.Use)
	assert.Contains(t, getCmd.Long, "by ID")
	assert.Contains(t, getCmd.Example, "bkenv get components comp-123")

	assert.Contains(
		t,
		createCmd.Example,
		"bkenv create component --space space-abc123 --template-id tpl-123 --name my-redis -e env-123",
	)

	assert.Equal(t, "component <id>", describeCmd.Use)
	assert.Contains(t, describeCmd.Example, "bkenv describe component comp-123")

	assert.Equal(t, "component <id>", deleteCmd.Use)
	assert.Contains(t, deleteCmd.Example, "bkenv delete component comp-123")
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
