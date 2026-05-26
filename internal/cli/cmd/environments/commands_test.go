// Package environments provides CLI commands for environments and templates.
package environments

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
	"github.com/Tencent/bk-env-governance/internal/cli/config"
)

// TestGetCmd_ListEnvironments_UsesConfigDefaultSpaceAndParams verifies list
// requests use configured space and query params.
func TestGetCmd_ListEnvironments_UsesConfigDefaultSpaceAndParams(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	var gotPath string
	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"environments":[{"name":"dev","displayName":"Development",` +
				`"type":"development","status":"running",` +
				`"createdAt":"2026-03-25T00:00:00Z"}],` +
				`"page":2,"pageSize":25,"total":1}}`,
		))
	}))
	defer srv.Close()

	require.NoError(t, config.Save(&config.Config{
		Server:       srv.URL,
		DefaultSpace: "cfg-space",
	}))

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("status", "running"))
	require.NoError(t, cmd.Flags().Set("type", "development"))
	require.NoError(t, cmd.Flags().Set("page", "2"))
	require.NoError(t, cmd.Flags().Set("page-size", "25"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/cfg-space/environments", gotPath)
	assert.Equal(t, "running", first(gotQuery["status"]))
	assert.Equal(t, "development", first(gotQuery["type"]))
	assert.Equal(t, "2", first(gotQuery["page"]))
	assert.Equal(t, "25", first(gotQuery["pageSize"]))
	assert.Contains(t, stdout, "dev")
	assert.Contains(t, stdout, "Development")
}

// TestGetCmd_ListEnvironments_DoesNotSendPaginationQueryByDefault verifies
// pagination is omitted by default.
func TestGetCmd_ListEnvironments_DoesNotSendPaginationQueryByDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"environments":[{"name":"dev","displayName":"Development",` +
				`"type":"development","status":"running",` +
				`"createdAt":"2026-03-25T00:00:00Z"}]}}`,
		))
	}))
	defer srv.Close()

	require.NoError(t, config.Save(&config.Config{
		Server:       srv.URL,
		DefaultSpace: "cfg-space",
	}))

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	_, hasPage := gotQuery["page"]
	_, hasPageSize := gotQuery["pageSize"]
	assert.False(t, hasPage)
	assert.False(t, hasPageSize)
}

// TestGetCmd_ListEnvironments_DefaultTableIncludesEnvID verifies default tables include environment IDs.
func TestGetCmd_ListEnvironments_DefaultTableIncludesEnvID(t *testing.T) {
	// 测试场景：默认表格列应展示环境业务 ID。
	// 前置条件：配置了默认空间，环境列表返回包含 environmentId 的数据。
	// 预期结果：默认 table 输出包含 ENV ID 表头和具体环境 ID。
	home := t.TempDir()
	t.Setenv("HOME", home)

	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"environments":[{"environmentId":"env-abc123","name":"dev",` +
				`"displayName":"Development","type":"development",` +
				`"status":"running","createdAt":"2026-03-25T00:00:00Z"}]}}`,
		))
	}))
	defer srv.Close()

	require.NoError(t, config.Save(&config.Config{
		Server:       srv.URL,
		DefaultSpace: "cfg-space",
	}))

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/cfg-space/environments", gotPath)
	assert.Contains(t, stdout, "ENV ID")
	assert.Contains(t, stdout, "env-abc123")
	assert.Contains(t, stdout, "dev")
}

// TestGetCmd_GetEnvironment_DefaultTableIncludesEnvID verifies get output includes environment IDs.
func TestGetCmd_GetEnvironment_DefaultTableIncludesEnvID(t *testing.T) {
	// 测试场景：查询单个环境时默认表格应展示环境业务 ID。
	// 前置条件：环境详情接口返回平铺的 environmentId 字段。
	// 预期结果：单条 table 输出包含 ENV ID 表头和具体环境 ID。
	home := t.TempDir()
	t.Setenv("HOME", home)

	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"environmentId":"env-abc123","name":"dev",` +
				`"displayName":"Development","type":"development",` +
				`"status":"running","createdAt":"2026-03-25T00:00:00Z"}}`,
		))
	}))
	defer srv.Close()

	require.NoError(t, config.Save(&config.Config{
		Server:       srv.URL,
		DefaultSpace: "cfg-space",
	}))

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/cfg-space/environments/env-abc123", gotPath)
	assert.Contains(t, stdout, "ENV ID")
	assert.Contains(t, stdout, "env-abc123")
	assert.Contains(t, stdout, "dev")
}

// TestGetCmd_ListEnvironments_DefaultTableIncludesComponentSummary verifies
// list output includes component summaries.
func TestGetCmd_ListEnvironments_DefaultTableIncludesComponentSummary(t *testing.T) {
	// 测试场景：默认表格列应展示运行中组件数/总组件数。
	// 前置条件：环境列表返回嵌套 statistics 统计信息。
	// 预期结果：默认 table 输出包含 COMPONENTS 表头和 1/2 的统计值。
	home := t.TempDir()
	t.Setenv("HOME", home)

	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"environments":[{"environmentId":"env-abc123","name":"dev",` +
				`"displayName":"Development","type":"development",` +
				`"status":"running","createdAt":"2026-03-25T00:00:00Z",` +
				`"statistics":{"runningComponents":1,"totalComponents":2}}]}}`,
		))
	}))
	defer srv.Close()

	require.NoError(t, config.Save(&config.Config{
		Server:       srv.URL,
		DefaultSpace: "cfg-space",
	}))

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/cfg-space/environments", gotPath)
	assert.Contains(t, stdout, "COMPONENTS")
	assert.Contains(t, stdout, "1/2")
	assert.Contains(t, stdout, "dev")
}

// TestGetCmd_GetEnvironment_DefaultTableIncludesComponentSummary verifies get
// output includes component summaries.
func TestGetCmd_GetEnvironment_DefaultTableIncludesComponentSummary(t *testing.T) {
	// 测试场景：查询单个环境时默认表格应展示运行中组件数/总组件数。
	// 前置条件：环境详情接口返回嵌套 statistics 统计信息。
	// 预期结果：单条 table 输出包含 COMPONENTS 表头和 1/2 的统计值。
	home := t.TempDir()
	t.Setenv("HOME", home)

	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"environmentId":"env-abc123","name":"dev",` +
				`"displayName":"Development","type":"development",` +
				`"status":"running","createdAt":"2026-03-25T00:00:00Z",` +
				`"statistics":{"runningComponents":1,"totalComponents":2}}}`,
		))
	}))
	defer srv.Close()

	require.NoError(t, config.Save(&config.Config{
		Server:       srv.URL,
		DefaultSpace: "cfg-space",
	}))

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/cfg-space/environments/env-abc123", gotPath)
	assert.Contains(t, stdout, "COMPONENTS")
	assert.Contains(t, stdout, "1/2")
	assert.Contains(t, stdout, "dev")
}

// TestDeployCmd_MissingSpace_ReturnsError verifies deploy requires a space.
func TestDeployCmd_MissingSpace_ReturnsError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cmd := newDeployCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", "https://example.com"))

	_, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--space is required for environments")
}

// TestDeployCmd_PostsEmptyJSONBody verifies deploy posts an empty JSON body.
func TestDeployCmd_PostsEmptyJSONBody(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string
	var gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		gotBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"environment":{"name":"demo-env","status":"deploying"}}}`))
	}))
	defer srv.Close()

	cmd := newDeployCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("output", "json"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/environments/env-abc123/deploy", gotPath)
	assert.Equal(t, "{}", gotBody)
	assert.Contains(t, stdout, `"status": "deploying"`)
}

// TestExportCmd_MissingSpace_ReturnsError verifies export requires a space.
func TestExportCmd_MissingSpace_ReturnsError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cmd := newExportCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", "https://example.com"))

	_, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--space is required for environments")
}

// TestExportCmd_CallsExportAPIAndPrintsYAML verifies export prints returned YAML.
func TestExportCmd_CallsExportAPIAndPrintsYAML(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string
	var gotAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"yamlContent":"apiVersion: bkenv.io/v1\n` +
				`kind: Environment\nmetadata:\n  name: env-abc123\n"}}`,
		))
	}))
	defer srv.Close()

	cmd := newExportCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("token", "demo-token"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodGet, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/environments/env-abc123/export-yaml", gotPath)
	assert.Equal(t, "Bearer demo-token", gotAuth)
	assert.Contains(t, stdout, "apiVersion: bkenv.io/v1")
	assert.Contains(t, stdout, "kind: Environment")
}

// TestExportCmd_WritesYAMLToFile verifies export writes YAML to disk when
// requested.
func TestExportCmd_WritesYAMLToFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"yamlContent":"kind: Environment\nmetadata:\n  name: env-abc123\n"}}`))
	}))
	defer srv.Close()

	outPath := filepath.Join(t.TempDir(), "env.yaml")

	cmd := newExportCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("file", outPath))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.NoError(t, err)

	content, readErr := os.ReadFile(outPath)
	require.NoError(t, readErr)
	assert.Contains(t, string(content), "kind: Environment")
	assert.Contains(t, stdout, "exported to")
}

// TestImportCmd_MissingSpace_ReturnsError verifies import requires a space.
func TestImportCmd_MissingSpace_ReturnsError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	manifest := filepath.Join(t.TempDir(), "env.yaml")
	require.NoError(t, os.WriteFile(manifest, []byte("kind: Environment\n"), 0o644))

	cmd := newImportCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", "https://example.com"))
	require.NoError(t, cmd.Flags().Set("file", manifest))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--space is required for environments")
}

// TestImportCmd_RequiresYAMLInput verifies import requires YAML input.
func TestImportCmd_RequiresYAMLInput(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cmd := newImportCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", "https://example.com"))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "either --file or --yaml-content is required")
}

// TestImportCmd_RejectsFileAndInlineYAMLTogether verifies file and inline YAML
// cannot be combined.
func TestImportCmd_RejectsFileAndInlineYAMLTogether(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	manifest := filepath.Join(t.TempDir(), "env.yaml")
	require.NoError(t, os.WriteFile(manifest, []byte("kind: Environment\n"), 0o644))

	cmd := newImportCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", "https://example.com"))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("file", manifest))
	require.NoError(t, cmd.Flags().Set("yaml-content", "kind: Environment\n"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot use --yaml-content with --file")
}

// TestImportCmd_CallsImportAPIAndPrintsResponse verifies import prints the API response.
func TestImportCmd_CallsImportAPIAndPrintsResponse(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string
	var gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		gotBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"environment":{"environmentId":"env-imported","name":"dev-imported"}}}`))
	}))
	defer srv.Close()

	manifest := filepath.Join(t.TempDir(), "env.yaml")
	manifestContent := "apiVersion: bkenv.io/v1\nkind: Environment\nmetadata:\n  name: source-env\n"
	require.NoError(t, os.WriteFile(manifest, []byte(manifestContent), 0o644))

	cmd := newImportCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("file", manifest))
	require.NoError(t, cmd.Flags().Set("name", "target-env"))
	require.NoError(t, cmd.Flags().Set("display-name", "Target Environment"))
	require.NoError(t, cmd.Flags().Set("output", "json"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/environments/import-yaml", gotPath)

	var bodyMap map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(gotBody), &bodyMap))
	assert.Equal(t, manifestContent, bodyMap["yamlContent"])
	assert.Equal(t, "target-env", bodyMap["name"])
	assert.Equal(t, "Target Environment", bodyMap["displayName"])

	assert.Contains(t, stdout, `"environmentId": "env-imported"`)
}

// TestEnvironmentCommands_UseIDsInCommandMetadata verifies command metadata
// uses environment IDs.
func TestEnvironmentCommands_UseIDsInCommandMetadata(t *testing.T) {
	getCmd := newGetCmd()
	createCmd := newCreateCmd()
	describeCmd := newDescribeCmd()
	deleteCmd := newDeleteCmd()
	updateCmd := newUpdateCmd()
	deployCmd := newDeployCmd()
	stopCmd := newStopCmd()
	restartCmd := newRestartCmd()
	destroyCmd := newDestroyCmd()
	archiveCmd := newArchiveCmd()
	exportCmd := newExportCmd()
	importCmd := newImportCmd()

	assert.Equal(t, "environments [id]", getCmd.Use)
	assert.Contains(t, getCmd.Long, "by ID")
	assert.Contains(t, getCmd.Example, "bkenv get environments env-abc123 --space space-abc123")

	assert.Contains(
		t,
		createCmd.Example,
		`bkenv create env --space space-abc123 --name dev --display-name "Development"`,
	)

	assert.Equal(t, "env <id>", describeCmd.Use)
	assert.Contains(t, describeCmd.Example, "bkenv describe env env-abc123 --space space-abc123")

	assert.Equal(t, "env <id>", deleteCmd.Use)
	assert.Contains(t, deleteCmd.Example, "bkenv delete env env-abc123 --space space-abc123")

	assert.Equal(t, "env <id>", updateCmd.Use)
	assert.Contains(t, updateCmd.Example, "bkenv update env env-abc123 --space space-abc123 -f env-update.yaml")

	assert.Equal(t, "deploy <id>", deployCmd.Use)
	assert.Contains(t, deployCmd.Example, "bkenv env deploy env-abc123 --space space-abc123")

	assert.Equal(t, "stop <id>", stopCmd.Use)
	assert.Contains(t, stopCmd.Example, "bkenv env stop env-abc123 --space space-abc123")

	assert.Equal(t, "restart <id>", restartCmd.Use)
	assert.Contains(t, restartCmd.Example, "bkenv env restart env-abc123 --space space-abc123")

	assert.Equal(t, "destroy <id>", destroyCmd.Use)
	assert.Contains(t, destroyCmd.Example, "bkenv env destroy env-abc123 --space space-abc123")

	assert.Equal(t, "archive <id>", archiveCmd.Use)
	assert.Contains(t, archiveCmd.Example, "bkenv env archive env-abc123 --space space-abc123")

	assert.Equal(t, "export <id>", exportCmd.Use)
	assert.Contains(t, exportCmd.Example, "bkenv env export env-abc123 --space space-abc123")

	assert.Equal(t, "import", importCmd.Use)
	assert.Contains(t, importCmd.Example, "bkenv env import --space space-abc123 -f env.yaml")
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
