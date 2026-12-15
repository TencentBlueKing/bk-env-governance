// Package components provides CLI commands for component instances and templates.
package components

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
)

// TestGetCmd_ListComponents_RequiresEnv verifies listing components without
// --env fails, and the error points to --space-scoped as the alternative.
func TestGetCmd_ListComponents_RequiresEnv(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", "https://example.com"))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.Error(t, err)
	assert.Equal(t, "--env is required when listing components (or use --space-scoped)", err.Error())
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
	require.NoError(t, cmd.Flags().Set("derived", "true"))
	require.NoError(t, cmd.Flags().Set("page-size", "30"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/space-abc123/environments/env-123/components", gotPath)
	assert.Equal(t, "running", first(gotQuery["status"]))
	assert.Equal(t, "database", first(gotQuery["category"]))
	assert.Empty(t, gotQuery["spaceScopedOnly"])
	assert.Empty(t, gotQuery["sharedOnly"])
	assert.Equal(t, "derived", first(gotQuery["instanceType"]))
	assert.Equal(t, "30", first(gotQuery["pageSize"]))
	assert.Contains(t, stdout, "comp-1")
	assert.Contains(t, stdout, "Redis")
}

// TestGetCmd_ListComponents_NameAndTypeEncodeAsKeywordAndComponentType verifies
// --name/--type are forwarded as keyword/componentType on the environment-scoped branch.
func TestGetCmd_ListComponents_NameAndTypeEncodeAsKeywordAndComponentType(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"instances":[{"name":"my-redis"},{"name":"my-redis-2"}],` +
				`"page":1,"pageSize":20,"total":2}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("env", "env-123"))
	require.NoError(t, cmd.Flags().Set("name", "my-redis"))
	require.NoError(t, cmd.Flags().Set("type", "stateful"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "my-redis", first(gotQuery["keyword"]))
	assert.Equal(t, "stateful", first(gotQuery["componentType"]))
	assert.Contains(t, stdout, "my-redis")
}

// TestGetCmd_ListSpaceScopedComponents_NameAndTypeEncodeAsKeywordAndComponentType
// verifies --name/--type are forwarded on the space-scoped branch too, and
// multiple matches are returned without error.
func TestGetCmd_ListSpaceScopedComponents_NameAndTypeEncodeAsKeywordAndComponentType(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"instances":[{"name":"rainbow-app-demo","componentId":"comp-1"},` +
				`{"name":"rainbow-app-demo","componentId":"comp-2"}],` +
				`"page":1,"pageSize":20,"total":2}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))
	require.NoError(t, cmd.Flags().Set("name", "rainbow-app-demo"))
	require.NoError(t, cmd.Flags().Set("type", "rainbow_app"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "rainbow-app-demo", first(gotQuery["keyword"]))
	assert.Equal(t, "rainbow_app", first(gotQuery["componentType"]))
	assert.Contains(t, stdout, "comp-1")
	assert.Contains(t, stdout, "comp-2")
}

// TestGetCmd_ListSpaceScopedComponents_UsesDedicatedPath verifies --space-scoped
// calls ListSpaceScopedComponents without requiring --env.
func TestGetCmd_ListSpaceScopedComponents_UsesDedicatedPath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"instances":[{"name":"comp-1","displayName":"Rainbow"}],` +
				`"page":1,"pageSize":20,"total":1}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/space-abc123/space-scoped-components", gotPath)
	assert.Contains(t, stdout, "comp-1")
	assert.Contains(t, stdout, "Rainbow")
}

// TestGetCmd_ListSpaceScopedComponents_PassesStatus verifies --status is
// forwarded as a query param on the space-scoped list endpoint.
func TestGetCmd_ListSpaceScopedComponents_PassesStatus(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string
	var gotQuery string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"instances":[{"name":"comp-1","displayName":"Rainbow","status":"running"}],` +
				`"page":1,"pageSize":20,"total":1}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))
	require.NoError(t, cmd.Flags().Set("status", "running"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/space-abc123/space-scoped-components", gotPath)
	assert.Contains(t, gotQuery, "status=running")
}

// TestGetCmd_ListSpaceScopedComponents_SharedAlias verifies --shared remains a
// compatible alias for --space-scoped.
func TestGetCmd_ListSpaceScopedComponents_SharedAlias(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"instances":[{"name":"comp-1","displayName":"Rainbow"}],` +
				`"page":1,"pageSize":20,"total":1}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("shared", "true"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)
	assert.Equal(t, "/api/v1/spaces/space-abc123/space-scoped-components", gotPath)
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

// TestCreateCmd_CreateSpaceScopedComponent_UsesSpaceScopedPathAndBody verifies
// --space-scoped routes to the space-scoped create endpoint without an
// environmentId in the request body.
func TestCreateCmd_CreateSpaceScopedComponent_UsesSpaceScopedPathAndBody(t *testing.T) {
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
		_, _ = w.Write([]byte(
			`{"data":{"instance":{"name":"rainbow-app-demo","componentId":"comp-abc123"},"taskId":"task-1"}}`,
		))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("output", "json"))
	require.NoError(t, cmd.Flags().Set("template-id", "tpl-1"))
	require.NoError(t, cmd.Flags().Set("name", "rainbow-app-demo"))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/space-scoped-components", gotPath)
	assert.NotContains(t, gotBody, "environmentId")
	assert.Contains(t, stdout, `"instance"`)
}

// TestCreateCmd_SpaceScopedWithFile_SendsFileBodyToSpaceScopedPath verifies the
// documented main usage: -f together with --space-scoped routes to the
// space-scoped endpoint and forwards the file body, nested inputConfig included.
func TestCreateCmd_SpaceScopedWithFile_SendsFileBodyToSpaceScopedPath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := t.TempDir() + "/rainbow-app.yaml"
	require.NoError(t, os.WriteFile(path, []byte(
		"templateId: tpl-1\n"+
			"name: rainbow-app-demo\n"+
			"inputConfig:\n"+
			"  app_name: my-app\n"+
			"  project_managers:\n"+
			"    - zhangsan\n",
	), 0o644))

	var gotPath string
	var gotBody map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"instance":{"name":"rainbow-app-demo","componentId":"comp-abc123"}}}`,
		))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("file", path))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/space-abc123/space-scoped-components", gotPath)
	assert.Equal(t, "tpl-1", gotBody["templateId"])
	assert.NotContains(t, gotBody, "environmentId")
	inputConfig, ok := gotBody["inputConfig"].(map[string]interface{})
	require.True(t, ok, "inputConfig should survive YAML to JSON conversion")
	assert.Equal(t, "my-app", inputConfig["app_name"])
	assert.Equal(t, []interface{}{"zhangsan"}, inputConfig["project_managers"])
	assert.Contains(t, stdout, "Next: bkenv component deploy comp-abc123 --space space-abc123 --wait")
}

// TestCreateCmd_SpaceScopedAndEnv_Conflict verifies --space-scoped and --env
// are mutually exclusive and no HTTP request is made on conflict.
func TestCreateCmd_SpaceScopedAndEnv_Conflict(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	requested := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = true
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("template-id", "tpl-1"))
	require.NoError(t, cmd.Flags().Set("name", "rainbow-app-demo"))
	require.NoError(t, cmd.Flags().Set("env", "env-123"))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--space-scoped")
	assert.False(t, requested, "no HTTP request should be made on flag conflict")
}

// TestCreateCmd_SpaceScopedAndFileEnvironmentId_Conflict verifies --space-scoped
// conflicts with a non-empty environmentId provided via -f.
func TestCreateCmd_SpaceScopedAndFileEnvironmentId_Conflict(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	path := dir + "/rainbow-app.yaml"
	require.NoError(t, os.WriteFile(path, []byte("environmentId: env-123\nname: rainbow-app-demo\n"), 0644))

	requested := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = true
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("file", path))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--space-scoped")
	assert.False(t, requested, "no HTTP request should be made on flag conflict")
}

// TestCreateCmd_NeitherSpaceScopedNorEnv_KeepsOriginalError verifies the
// existing error message is unchanged when neither --space-scoped nor --env
// (nor a file environmentId) is provided.
func TestCreateCmd_NeitherSpaceScopedNorEnv_KeepsOriginalError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", "https://example.com"))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("template-id", "tpl-1"))
	require.NoError(t, cmd.Flags().Set("name", "my-comp"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.Error(t, err)
	assert.Equal(t, "environment id is required (--env or environmentId in file)", err.Error())
}

// TestCreateCmd_TableOutput_EchoesComponentIDAndSpaceScopedNextStep verifies
// the table output echoes the componentId and a space-scoped deploy hint.
func TestCreateCmd_TableOutput_EchoesComponentIDAndSpaceScopedNextStep(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"instance":{"name":"rainbow-app-demo","componentId":"comp-abc123"},"taskId":"task-1"}}`,
		))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("template-id", "tpl-1"))
	require.NoError(t, cmd.Flags().Set("name", "rainbow-app-demo"))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Contains(t, stdout, `component "rainbow-app-demo" created, component ID: comp-abc123`)
	assert.Contains(t, stdout, "Next: bkenv component deploy comp-abc123 --space space-abc123 --wait")
}

// TestCreateCmd_TableOutput_EnvScopedNextStep verifies the table output gives
// an env deploy hint for environment-scoped components.
func TestCreateCmd_TableOutput_EnvScopedNextStep(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"instance":{"name":"my-redis","componentId":"comp-xyz789"}}}`,
		))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("template-id", "tpl-1"))
	require.NoError(t, cmd.Flags().Set("name", "my-redis"))
	require.NoError(t, cmd.Flags().Set("env", "env-123"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Contains(t, stdout, `component "my-redis" created, component ID: comp-xyz789`)
	assert.Contains(t, stdout, "Next: bkenv env deploy env-123 --space space-abc123")
}

// TestCreateCmd_TableOutput_MissingComponentIDDegradesGracefully verifies a
// response missing instance.componentId degrades to a plain success message
// without erroring.
func TestCreateCmd_TableOutput_MissingComponentIDDegradesGracefully(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"instance":{"name":"my-redis"}}}`))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("template-id", "tpl-1"))
	require.NoError(t, cmd.Flags().Set("name", "my-redis"))
	require.NoError(t, cmd.Flags().Set("env", "env-123"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Contains(t, stdout, `component "my-redis" created.`)
	assert.NotContains(t, stdout, "component ID")
	assert.NotContains(t, stdout, "Next:")
}

// TestCreateCmd_TableOutput_MissingInstanceOmitsEmptyName verifies a response
// without an instance object does not print an empty quoted name.
func TestCreateCmd_TableOutput_MissingInstanceOmitsEmptyName(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"taskId":"task-1"}}`))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("template-id", "tpl-1"))
	require.NoError(t, cmd.Flags().Set("name", "my-redis"))
	require.NoError(t, cmd.Flags().Set("env", "env-123"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Contains(t, stdout, "component created.")
	assert.NotContains(t, stdout, `""`)
}

// TestCreateCmd_JSONOutput_NoSummaryLine verifies -o json output does not
// include the table-mode summary/next-step lines.
func TestCreateCmd_JSONOutput_NoSummaryLine(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"instance":{"name":"rainbow-app-demo","componentId":"comp-abc123"}}}`,
		))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("output", "json"))
	require.NoError(t, cmd.Flags().Set("template-id", "tpl-1"))
	require.NoError(t, cmd.Flags().Set("name", "rainbow-app-demo"))
	require.NoError(t, cmd.Flags().Set("space-scoped", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.NotContains(t, stdout, "created, component ID")
	assert.NotContains(t, stdout, "Next:")
	assert.Contains(t, stdout, `"componentId"`)
}

// TestDeployCmd_SubmitsDeploy_UsesSpaceScopedDeployPathAndPrintsTaskID verifies
// the deploy request path/method and table-mode task ID output.
func TestDeployCmd_SubmitsDeploy_UsesSpaceScopedDeployPathAndPrintsTaskID(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"taskId":"task-abc123"}}`))
	}))
	defer srv.Close()

	cmd := newDeployCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"comp-abc123"}, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/space-scoped-components/comp-abc123/deploy", gotPath)
	assert.Contains(t, stdout, "task-abc123")
	assert.Contains(t, stdout, "Track progress: bkenv describe task task-abc123")
}

// TestDeployCmd_Wait_PollsTaskThenPrintsComponentDetail verifies --wait tracks
// the deploy task (not the component status) until it succeeds, then prints the
// component details and Output Values.
//
// The component reports "running" from the very first poll — as it does when an
// already-deployed component is re-deployed — so this also guards against
// treating a stale component status as deploy completion.
func TestDeployCmd_Wait_PollsTaskThenPrintsComponentDetail(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	origInterval := deployPollInterval
	deployPollInterval = time.Millisecond
	defer func() { deployPollInterval = origInterval }()

	taskCalls := 0
	componentCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"data":{"taskId":"task-abc123"}}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") {
			taskCalls++
			if taskCalls < 2 {
				_, _ = w.Write([]byte(`{"data":{"task":{"taskId":"task-abc123","status":"running"}}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"task":{"taskId":"task-abc123","status":"success"}}}`))
			return
		}
		componentCalls++
		_, _ = w.Write([]byte(
			`{"data":{"instance":{"componentId":"comp-abc123","status":"running",` +
				`"outputValues":{"app_id":"app-xyz789"}}}}`,
		))
	}))
	defer srv.Close()

	cmd := newDeployCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("wait", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"comp-abc123"}, "")
	require.NoError(t, err)

	assert.GreaterOrEqual(t, taskCalls, 2, "must keep polling the task while it is still running")
	assert.Equal(t, 1, componentCalls, "component should only be read once the task succeeded")
	assert.Contains(t, stdout, "Output Values")
	assert.Contains(t, stdout, "app_id")
	assert.Contains(t, stdout, "app-xyz789")
}

// TestDeployCmd_Wait_TaskFailedReturnsErrorWithReason verifies --wait returns an
// error carrying the task error message when the deploy task fails.
func TestDeployCmd_Wait_TaskFailedReturnsErrorWithReason(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	origInterval := deployPollInterval
	deployPollInterval = time.Millisecond
	defer func() { deployPollInterval = origInterval }()

	componentCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"data":{"taskId":"task-abc123"}}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") {
			_, _ = w.Write([]byte(
				`{"data":{"task":{"taskId":"task-abc123","status":"failed",` +
					`"error":{"code":"RAINBOW-001","message":"rainbow api rejected app_name"}}}}`,
			))
			return
		}
		componentCalls++
	}))
	defer srv.Close()

	cmd := newDeployCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("wait", "true"))

	_, _, err := testutil.ExecuteCommand(t, cmd, []string{"comp-abc123"}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "component comp-abc123 deployment failed")
	assert.Contains(t, err.Error(), "rainbow api rejected app_name")
	assert.Zero(t, componentCalls, "component should not be read when the task failed")
}

// TestDeployCmd_Wait_TaskCanceledReturnsError verifies a canceled deploy task is
// reported as such instead of as a failure.
func TestDeployCmd_Wait_TaskCanceledReturnsError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	origInterval := deployPollInterval
	deployPollInterval = time.Millisecond
	defer func() { deployPollInterval = origInterval }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"data":{"taskId":"task-abc123"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"task":{"taskId":"task-abc123","status":"cancelled"}}}`))
	}))
	defer srv.Close()

	cmd := newDeployCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("wait", "true"))

	_, _, err := testutil.ExecuteCommand(t, cmd, []string{"comp-abc123"}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "deployment was canceled")
}

// TestDeployCmd_Wait_MissingTaskIDReturnsError verifies --wait fails fast when
// the deploy response carries no task ID to track.
func TestDeployCmd_Wait_MissingTaskIDReturnsError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	getCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"data":{"instance":{"componentId":"comp-abc123"}}}`))
			return
		}
		getCalls++
	}))
	defer srv.Close()

	cmd := newDeployCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("wait", "true"))

	_, _, err := testutil.ExecuteCommand(t, cmd, []string{"comp-abc123"}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no task ID")
	assert.Contains(t, err.Error(), "bkenv describe component comp-abc123")
	assert.Zero(t, getCalls, "nothing should be polled without a task ID")
}

// TestDeployCmd_Wait_TimesOut verifies --wait returns a timeout error that
// points the user at `describe component` once --timeout elapses.
func TestDeployCmd_Wait_TimesOut(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	origInterval := deployPollInterval
	deployPollInterval = time.Millisecond
	defer func() { deployPollInterval = origInterval }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			_, _ = w.Write([]byte(`{"data":{"taskId":"task-abc123"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"task":{"taskId":"task-abc123","status":"running"}}}`))
	}))
	defer srv.Close()

	cmd := newDeployCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("wait", "true"))
	require.NoError(t, cmd.Flags().Set("timeout", "5ms"))

	_, _, err := testutil.ExecuteCommand(t, cmd, []string{"comp-abc123"}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "timed out")
	assert.Contains(t, err.Error(), "bkenv describe component comp-abc123")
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

func TestCreateComponentPassesHooks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := t.TempDir() + "/component-hooks.yaml"
	require.NoError(t, os.WriteFile(path, []byte(`templateId: tpl-1
name: mysql_1
environmentId: env-1
hooks:
  - name: notify-after-create
    hookEvent: afterCreate
    templateRef: http-hook
    inputConfig:
      url: https://example.invalid/callback
`), 0o600))

	requestCount := 0
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestCount++
		require.Equal(t, "/api/v1/spaces/space-1/environments/env-1/components", request.URL.Path)
		raw, err := io.ReadAll(request.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &body))
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"data":{"instance":{"name":"mysql_1","componentId":"cmp-1"}}}`))
	}))
	defer server.Close()

	command := newCreateCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	require.NoError(t, command.Flags().Set("file", path))
	stdout, _, err := testutil.ExecuteCommand(t, command, nil, "")
	require.NoError(t, err)
	require.Equal(t, 1, requestCount, "CLI 不得查询 Hook 模板")
	hooks, ok := body["hooks"].([]any)
	require.True(t, ok)
	require.Len(t, hooks, 1)
	require.Equal(t, "notify-after-create", hooks[0].(map[string]any)["name"])
	require.NotContains(t, stdout, "Lifecycle Hook")
	require.Contains(t, command.Example, "hooks:", "create 帮助应展示 raw YAML hooks")
}

func TestCreateComponentWithoutHooksPreservesBaseline(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := t.TempDir() + "/component-without-hooks.yaml"
	require.NoError(t, os.WriteFile(path, []byte(`templateId: tpl-1
name: mysql_1
environmentId: env-1
inputConfig:
  port: 3306
`), 0o600))

	requestCount := 0
	var requestBody string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestCount++
		require.Equal(t, http.MethodPost, request.Method)
		require.Equal(t, "/api/v1/spaces/space-1/environments/env-1/components", request.URL.Path)
		raw, err := io.ReadAll(request.Body)
		require.NoError(t, err)
		requestBody = string(raw)
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"data":{"instance":{"name":"mysql_1","componentId":"cmp-1"}}}`))
	}))
	defer server.Close()

	command := newCreateCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	require.NoError(t, command.Flags().Set("file", path))
	stdout, stderr, err := testutil.ExecuteCommand(t, command, nil, "")
	exitCode := 0
	if err != nil {
		exitCode = 1
	}

	require.NoError(t, err)
	require.Equal(t, 0, exitCode)
	require.Equal(t, 1, requestCount)
	require.Equal(
		t,
		`{"environmentId":"env-1","inputConfig":{"port":3306},"name":"mysql_1","templateId":"tpl-1"}`,
		requestBody,
	)
	require.Empty(t, stderr)
	require.Equal(
		t,
		"component \"mysql_1\" created, component ID: cmp-1\n"+
			"Next: bkenv env deploy env-1 --space space-1\n",
		stdout,
	)
}

func TestCreateComponentUnknownHook(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := t.TempDir() + "/unknown-hook.yaml"
	require.NoError(t, os.WriteFile(path, []byte(`templateId: tpl-1
name: mysql_1
environmentId: env-1
hooks:
  - name: bad
    hookEvent: afterCreate
    templateRef: no-such-hook
    inputConfig:
      operator: create-op-canary
      token: create-token-canary
`), 0o600))

	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"INVALID_ARGUMENT","message":"unknown hook templateRef no-such-hook token=create-token-canary"}}`))
	}))
	defer server.Close()

	command := newCreateCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	require.NoError(t, command.Flags().Set("file", path))
	_, _, err := testutil.ExecuteCommand(t, command, nil, "")
	require.Error(t, err)
	require.Equal(t, 1, requestCount)
	require.NotContains(t, err.Error(), "create-token-canary")
	require.Contains(t, err.Error(), "no-such-hook")
}

func TestCreateSpaceScopedHooks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := t.TempDir() + "/ss-hooks.yaml"
	require.NoError(t, os.WriteFile(path, []byte(`templateId: tpl-1
name: rainbow
hooks:
  - name: notify
    hookEvent: afterCreate
    templateRef: http-hook
    inputConfig:
      url: https://example.invalid
`), 0o600))

	requestCount := 0
	var gotPath string
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		gotPath = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"instance":{"name":"rainbow","componentId":"cmp-ss"}}}`))
	}))
	defer server.Close()

	command := newCreateCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	require.NoError(t, command.Flags().Set("space-scoped", "true"))
	require.NoError(t, command.Flags().Set("file", path))
	stdout, _, err := testutil.ExecuteCommand(t, command, nil, "")
	require.NoError(t, err)
	require.Equal(t, 1, requestCount)
	require.Equal(t, "/api/v1/spaces/space-1/space-scoped-components", gotPath)
	hooks, ok := body["hooks"].([]any)
	require.True(t, ok)
	require.Len(t, hooks, 1)
	require.Contains(t, stdout, "cmp-ss")
}

func TestUpdateComponentHooks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := t.TempDir() + "/upd-hooks.yaml"
	require.NoError(t, os.WriteFile(path, []byte(`componentId: cmp-1
hooks:
  - name: notify
    hookEvent: afterCreate
    templateRef: http-hook
`), 0o600))

	requestCount := 0
	var gotPath, method string
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		gotPath = r.URL.Path
		method = r.Method
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"instance":{"componentId":"cmp-1","hooks":[{"name":"notify"}]}}}`))
	}))
	defer server.Close()

	command := newUpdateCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	require.NoError(t, command.Flags().Set("file", path))
	stdout, _, err := testutil.ExecuteCommand(t, command, nil, "")
	require.NoError(t, err)
	require.Equal(t, 1, requestCount, "禁止前后 GET")
	require.Equal(t, http.MethodPut, method)
	require.Equal(t, "/api/v1/components/cmp-1", gotPath)
	_, hasCompID := body["componentId"]
	require.False(t, hasCompID)
	_, hasHooks := body["hooks"]
	require.True(t, hasHooks)
	require.Contains(t, stdout, "updated")
	require.NotContains(t, stdout, "Hook changes")

	// omitted hooks clears
	path2 := t.TempDir() + "/upd-omit.yaml"
	require.NoError(t, os.WriteFile(path2, []byte(`componentId: cmp-1
displayName: x
`), 0o600))
	requestCount = 0
	body = nil
	command2 := newUpdateCmd()
	testutil.AddGlobalFlags(command2)
	require.NoError(t, command2.Flags().Set("server", server.URL))
	require.NoError(t, command2.Flags().Set("space", "space-1"))
	require.NoError(t, command2.Flags().Set("file", path2))
	_, _, err = testutil.ExecuteCommand(t, command2, nil, "")
	require.NoError(t, err)
	_, hasHooks = body["hooks"]
	require.False(t, hasHooks, "omitted hooks must not be preserved by CLI")

	path3 := t.TempDir() + "/upd-empty.yaml"
	require.NoError(t, os.WriteFile(path3, []byte(`componentId: cmp-1
hooks: []
`), 0o600))
	body = nil
	command3 := newUpdateCmd()
	testutil.AddGlobalFlags(command3)
	require.NoError(t, command3.Flags().Set("server", server.URL))
	require.NoError(t, command3.Flags().Set("space", "space-1"))
	require.NoError(t, command3.Flags().Set("file", path3))
	_, _, err = testutil.ExecuteCommand(t, command3, nil, "")
	require.NoError(t, err)
	hooks, ok := body["hooks"].([]any)
	require.True(t, ok)
	require.Len(t, hooks, 0)
}

func TestUpdateSpaceScopedHooks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := t.TempDir() + "/ss-upd.yaml"
	require.NoError(t, os.WriteFile(path, []byte(`displayName: ss
`), 0o600))

	requestCount := 0
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"instance":{"componentId":"cmp-ss"}}}`))
	}))
	defer server.Close()

	command := newUpdateCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	require.NoError(t, command.Flags().Set("space-scoped", "true"))
	require.NoError(t, command.Flags().Set("file", path))
	stdout, _, err := testutil.ExecuteCommand(t, command, []string{"cmp-ss"}, "")
	require.NoError(t, err)
	require.Equal(t, 1, requestCount)
	require.Equal(t, "/api/v1/spaces/space-1/space-scoped-components/cmp-ss", gotPath)
	require.Contains(t, command.Long, "omitting hooks")
	require.Contains(t, stdout, "updated")
	require.NotContains(t, stdout, "Deleted")
}

func TestCreateComponentRequiresTemplateID(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	path := t.TempDir() + "/no-tpl.yaml"
	require.NoError(t, os.WriteFile(path, []byte(`name: mysql_1
environmentId: env-1
hooks:
  - name: h
    hookEvent: afterCreate
    templateRef: http-hook
`), 0o600))

	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	command := newCreateCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	require.NoError(t, command.Flags().Set("file", path))
	_, _, err := testutil.ExecuteCommand(t, command, nil, "")
	require.Error(t, err)
	require.Equal(t, 0, requestCount)
	require.Contains(t, err.Error(), "templateId")
}

func TestGetComponentsHookCount(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"instances":[
			{"name":"a","status":"running","hookCount":0},
			{"name":"b","status":"running","hookCount":1},
			{"name":"c","status":"running","hookCount":3}
		],"page":1,"pageSize":20,"total":3}}`))
	}))
	defer server.Close()

	command := newGetCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	require.NoError(t, command.Flags().Set("env", "env-1"))
	stdout, _, err := testutil.ExecuteCommand(t, command, nil, "")
	require.NoError(t, err)
	require.Equal(t, 1, requestCount)
	require.Contains(t, stdout, "HOOKS")
	require.Contains(t, stdout, "STATUS")

	command2 := newGetCmd()
	testutil.AddGlobalFlags(command2)
	require.NoError(t, command2.Flags().Set("server", server.URL))
	require.NoError(t, command2.Flags().Set("space", "space-1"))
	require.NoError(t, command2.Flags().Set("env", "env-1"))
	require.NoError(t, command2.Flags().Set("output", "wide"))
	stdout, _, err = testutil.ExecuteCommand(t, command2, nil, "")
	require.NoError(t, err)
	require.Contains(t, stdout, "HOOKS")

	command3 := newGetCmd()
	testutil.AddGlobalFlags(command3)
	require.NoError(t, command3.Flags().Set("server", server.URL))
	require.NoError(t, command3.Flags().Set("space", "space-1"))
	require.NoError(t, command3.Flags().Set("env", "env-1"))
	require.NoError(t, command3.Flags().Set("columns", "name,status"))
	stdout, _, err = testutil.ExecuteCommand(t, command3, nil, "")
	require.NoError(t, err)
	require.NotContains(t, stdout, "HOOKS")
}

func TestDescribeComponentHooks(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	requestCount := 0
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"instance":{
			"componentId":"cmp-1","name":"mysql",
			"hooks":[
				{"name":"z","hookEvent":"afterCreate","orderIndex":2,"templateRef":"http-hook","displayName":"Notify Z","templateVersion":"v2","required":true,"timeoutSeconds":60,"retryCount":1,"inputConfig":{"operator":"desc-op-canary","url":"https://example.invalid"}},
				{"name":"a","hookEvent":"afterCreate","orderIndex":1,"templateRef":"http-hook","required":false,"timeoutSeconds":300,"retryCount":0,"inputConfig":{}},
				{"name":"b","hookEvent":"beforeDelete","orderIndex":0,"templateRef":"http-hook","timeoutSeconds":30,"retryCount":0,"inputConfig":{}}
			]
		}}}`))
	}))
	defer server.Close()

	command := newDescribeCmd()
	testutil.AddGlobalFlags(command)
	require.NoError(t, command.Flags().Set("server", server.URL))
	require.NoError(t, command.Flags().Set("space", "space-1"))
	stdout, _, err := testutil.ExecuteCommand(t, command, []string{"cmp-1"}, "")
	require.NoError(t, err)
	require.Equal(t, 1, requestCount)
	require.Equal(t, "/api/v1/components/cmp-1", gotPath)
	require.Contains(t, stdout, "Lifecycle Hooks")
	require.Contains(t, stdout, "afterCreate")
	require.Contains(t, stdout, "name: a")
	require.Contains(t, stdout, "name: z")
	require.Contains(t, stdout, "required:")
	require.Contains(t, stdout, "timeoutSeconds:")
	require.Contains(t, stdout, "retryCount:")
	require.Contains(t, stdout, "inputConfig:")
	require.Contains(t, stdout, "name: z")
	require.NotContains(t, stdout, "displayName: Notify Z")
	require.Contains(t, stdout, "templateVersion: v2")
	require.NotContains(t, stdout, "desc-op-canary")
	require.Contains(t, stdout, "******")
	idxA := strings.Index(stdout, "name: a")
	idxZ := strings.Index(stdout, "name: z")
	require.Greater(t, idxZ, idxA)

	commandJSON := newDescribeCmd()
	testutil.AddGlobalFlags(commandJSON)
	require.NoError(t, commandJSON.Flags().Set("server", server.URL))
	require.NoError(t, commandJSON.Flags().Set("space", "space-1"))
	require.NoError(t, commandJSON.Flags().Set("output", "json"))
	stdout, _, err = testutil.ExecuteCommand(t, commandJSON, []string{"cmp-1"}, "")
	require.NoError(t, err)
	require.Contains(t, stdout, `"hooks"`)
	require.NotContains(t, stdout, "desc-op-canary")

	// empty hooks
	server2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"instance":{"componentId":"cmp-2","name":"x","hooks":[]}}}`))
	}))
	defer server2.Close()
	commandNone := newDescribeCmd()
	testutil.AddGlobalFlags(commandNone)
	require.NoError(t, commandNone.Flags().Set("server", server2.URL))
	require.NoError(t, commandNone.Flags().Set("space", "space-1"))
	stdout, _, err = testutil.ExecuteCommand(t, commandNone, []string{"cmp-2"}, "")
	require.NoError(t, err)
	require.Contains(t, stdout, "<none>")

	// space-scoped route
	gotPath = ""
	server3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"instance":{"componentId":"cmp-ss","hooks":[]}}}`))
	}))
	defer server3.Close()
	commandSS := newDescribeCmd()
	testutil.AddGlobalFlags(commandSS)
	require.NoError(t, commandSS.Flags().Set("server", server3.URL))
	require.NoError(t, commandSS.Flags().Set("space", "space-1"))
	require.NoError(t, commandSS.Flags().Set("space-scoped", "true"))
	_, _, err = testutil.ExecuteCommand(t, commandSS, []string{"cmp-ss"}, "")
	require.NoError(t, err)
	require.Equal(t, "/api/v1/spaces/space-1/space-scoped-components/cmp-ss", gotPath)
}
