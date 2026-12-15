// Package environments provides CLI commands for environments and templates.
package environments

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
	"github.com/Tencent/bk-env-governance/internal/cli/config"
	"github.com/Tencent/bk-env-governance/pkg/redact"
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

// TestExportCmd_PassesManifestVersion verifies --manifest-version is forwarded as the manifestVersion query parameter.
func TestExportCmd_PassesManifestVersion(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotVersion string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotVersion = r.URL.Query().Get("manifestVersion")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"yamlContent":"kind: Environment\n"}}`))
	}))
	defer srv.Close()

	cmd := newExportCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("token", "demo-token"))
	require.NoError(t, cmd.Flags().Set("manifest-version", "1"))

	_, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.NoError(t, err)
	assert.Equal(t, "1", gotVersion)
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

}

// TestGetCmd_HelpTextContainsThreeWarnings 验证 get env 帮助文案含三条必备警示。
func TestGetCmd_HelpTextContainsThreeWarnings(t *testing.T) {
	// 测试场景：读取 get env 的 Long 与 Example 文案。
	// 前置条件：直接构造 get 命令，不执行。
	// 预期结果：文案同时警示「仅生效配置不含草稿」「大环境耗时」「输出含明文敏感值勿写入日志」，
	//          且 --with-components 的用法描述非空、无单字母缩写。
	cmd := newGetCmd()
	help := strings.ToLower(cmd.Long + "\n" + cmd.Example)

	// ① 生效配置 / 不含未部署草稿（FR-016 ① / TR-004）
	for _, keyword := range []string{"deployed", "not", "draft"} {
		assert.Contains(t, help, keyword, "帮助文案缺少「仅生效配置」警示关键字 %q", keyword)
	}

	// ② 大环境耗时（FR-016 ② / TR-001）
	assert.True(t,
		strings.Contains(help, "may take") || strings.Contains(help, "slow"),
		"帮助文案缺少「大环境耗时」警示",
	)

	// ③ 输出含明文敏感值，勿写入共享日志 / CI 产物（FR-016 ③ / SEC-7 / TR-002）
	assert.Contains(t, help, "plaintext", "帮助文案缺少「明文」警示关键字")
	assert.True(t,
		strings.Contains(help, "secret") || strings.Contains(help, "credential"),
		"帮助文案缺少「敏感值」警示关键字",
	)
	assert.Contains(t, help, "log", "帮助文案缺少「勿写入日志」警示关键字")

	flag := cmd.Flags().Lookup("with-components")
	require.NotNil(t, flag)
	assert.NotEmpty(t, flag.Usage, "--with-components 必须有用法描述")
	assert.Equal(t, "", flag.Shorthand, "--with-components 不得设置单字母缩写")
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

// --- Story 137024826：聚合测试公共脚手架 ---

// aggregationRecorder 记录 mock 网关收到的请求路径与查询参数。
type aggregationRecorder struct {
	paths   []string
	queries []url.Values
}

// componentPageQueries 返回组件子查询的查询参数序列（按请求先后）。
func (r *aggregationRecorder) componentPageQueries() []url.Values {
	out := make([]url.Values, 0, len(r.queries))
	for i, p := range r.paths {
		if strings.HasSuffix(p, "/components") {
			out = append(out, r.queries[i])
		}
	}
	return out
}

// componentPageSequence 返回组件子查询实际请求过的页码序列。
func (r *aggregationRecorder) componentPageSequence() []string {
	queries := r.componentPageQueries()
	pages := make([]string, 0, len(queries))
	for _, q := range queries {
		pages = append(pages, q.Get("page"))
	}
	return pages
}

// componentRequestCount 返回组件子查询的请求次数。
func (r *aggregationRecorder) componentRequestCount() int {
	return len(r.componentPageQueries())
}

// newAggregationServer 启动一个把环境详情与组件子查询分流的 mock 网关。
// componentsHandler 为 nil 时组件路径返回空实例集合。
func newAggregationServer(
	t *testing.T,
	envBody string,
	componentsHandler http.HandlerFunc,
) (*httptest.Server, *aggregationRecorder) {
	t.Helper()

	rec := &aggregationRecorder{paths: make([]string, 0), queries: make([]url.Values, 0)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.paths = append(rec.paths, r.URL.Path)
		rec.queries = append(rec.queries, r.URL.Query())
		w.Header().Set("Content-Type", "application/json")

		if strings.HasSuffix(r.URL.Path, "/components") {
			if componentsHandler != nil {
				componentsHandler(w, r)
				return
			}
			_, _ = w.Write([]byte(`{"data":{"instances":[],"page":1,"pageSize":100,"total":0}}`))
			return
		}
		_, _ = w.Write([]byte(envBody))
	}))
	t.Cleanup(srv.Close)

	return srv, rec
}

// aggregationEnvBody 构造单条环境详情响应体。
func aggregationEnvBody(envID string) string {
	return `{"data":{"environmentId":"` + envID + `","name":"dev","displayName":"Development",` +
		`"type":"development","status":"running","createdAt":"2026-03-25T00:00:00Z",` +
		`"statistics":{"runningComponents":1,"totalComponents":2}}}`
}

// 组件实例的 environmentId 契约（Q13）：真实网关返回的是**环境表数字主键的字符串形式**
// （`internal/component/converter.go:92` 的 fmt.Sprintf("%d", *m.EnvironmentID)，主编排实测为 "4"），
// 与命令行传入的业务环境 ID（env-abc123）不同源。
// 因此全部 mock 一律以数字主键建模，禁止再用 env-xxx 充当实例的 environmentId ——
// 用业务 ID 建模正是 Q13 缺陷的盲区来源（会让「CLI 侧归属过滤」看起来可行，而真实网关下组件恒为空）。
// 环境**对象自身**的 environmentId 仍为业务 ID，两者不可混用。
const (
	defaultEnvPK = "1"
	secondEnvPK  = "2"
)

// componentInstanceJSON 构造一条含 inputConfig / outputValues 的组件实例。
// envPK 为环境表数字主键的字符串形式（见上方契约说明）。
func componentInstanceJSON(componentID, envPK string) string {
	return `{"componentId":"` + componentID + `","name":"` + componentID + `-name",` +
		`"displayName":"` + componentID + ` display","componentType":"mysql",` +
		`"instanceType":"managed","status":"running","healthStatus":"healthy",` +
		`"environmentId":"` + envPK + `",` +
		`"inputConfig":{"version":"8.0","password":"P@ssw0rd"},` +
		`"outputValues":{"host":"10.0.0.1","token":"tk-123456"}}`
}

// componentsPageBody 构造一页组件实例响应体。
func componentsPageBody(instances []string, page, pageSize, total int) string {
	return fmt.Sprintf(
		`{"data":{"instances":[%s],"page":%d,"pageSize":%d,"total":%d}}`,
		strings.Join(instances, ","), page, pageSize, total,
	)
}

// setupAggregationCmd 保存 CLI 配置并返回已挂全局 flag 的 get 命令。
func setupAggregationCmd(t *testing.T, serverURL, outputFormat string) *cobra.Command {
	t.Helper()

	require.NoError(t, config.Save(&config.Config{
		Server:       serverURL,
		DefaultSpace: "cfg-space",
	}))

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("output", outputFormat))

	return cmd
}

// --- Story 137024826：零回归护栏（T001） ---

// baselineCreatedAt 返回一个相对当前时间固定为 "3d" 的创建时间，
// 使 table / describe 的 age 列在快照断言中保持稳定。
func baselineCreatedAt() string {
	return time.Now().Add(-73 * time.Hour).UTC().Format(time.RFC3339)
}

// baselineEnvironmentJSON 构造含 statistics 与敏感配置的环境对象 JSON 片段。
// config 内的 password 用于验证 table / describe 路径不会输出明文敏感值。
func baselineEnvironmentJSON(createdAt string) string {
	return `{"environmentId":"env-abc123","name":"dev","displayName":"Development",` +
		`"type":"development","status":"running","templateId":"tpl-abc123",` +
		`"description":"baseline env","createdAt":"` + createdAt + `",` +
		`"createdBy":"tester",` +
		`"config":{"namespace":"ns-dev","clusterId":"BCS-K8S-00000","region":"ap-guangzhou",` +
		`"password":"P@ssw0rd"},` +
		`"statistics":{"runningComponents":1,"totalComponents":2,"failedComponents":0}}`
}

// baselineRecordingServer 启动一个记录全部请求路径的 mock 网关。
func baselineRecordingServer(t *testing.T, body string) (*httptest.Server, *[]string) {
	t.Helper()

	paths := make([]string, 0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return srv, &paths
}

// assertNoComponentRequests 断言请求路径集合中不含组件子查询。
func assertNoComponentRequests(t *testing.T, paths []string) {
	t.Helper()

	for _, p := range paths {
		assert.NotContains(t, p, "/components", "table / describe 路径不得发起组件请求")
	}
}

// assertNoAggregationArtifacts 断言输出中不含聚合相关文本与明文敏感值。
func assertNoAggregationArtifacts(t *testing.T, stdout string) {
	t.Helper()

	assert.NotContains(t, stdout, "inputConfig")
	assert.NotContains(t, stdout, "outputValues")
	assert.NotContains(t, stdout, "components")
	assert.NotContains(t, stdout, "P@ssw0rd")
}

// TestGetCmd_GetEnvironment_TableOutput_SnapshotBaseline 固化单条 table / wide 输出的现状快照。
func TestGetCmd_GetEnvironment_TableOutput_SnapshotBaseline(t *testing.T) {
	// 测试场景：单个环境的默认 table 与 wide 输出在本 story 改动后必须逐字节不变。
	// 前置条件：环境详情含 statistics 统计与 config.password 敏感键。
	// 预期结果：输出与快照完全相等，不含聚合字段与明文敏感值，且未请求组件接口。
	createdAt := baselineCreatedAt()
	body := `{"data":` + baselineEnvironmentJSON(createdAt) + `}`

	cases := []struct {
		name     string
		output   string
		expected string
	}{
		{
			name:   "默认 table",
			output: "table",
			expected: "ENV ID      NAME  DISPLAY NAME  TYPE         STATUS   COMPONENTS  AGE  \n" +
				"env-abc123  dev   Development   development  running  1/2         3d   \n",
		},
		{
			name:   "wide",
			output: "wide",
			expected: "ENV ID      NAME  DISPLAY NAME  TYPE         STATUS   COMPONENTS  AGE  " +
				"TEMPLATE    DESCRIPTION   \n" +
				"env-abc123  dev   Development   development  running  1/2         3d   " +
				"tpl-abc123  baseline env  \n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())

			srv, paths := baselineRecordingServer(t, body)
			require.NoError(t, config.Save(&config.Config{
				Server:       srv.URL,
				DefaultSpace: "cfg-space",
			}))

			cmd := newGetCmd()
			testutil.AddGlobalFlags(cmd)
			require.NoError(t, cmd.Flags().Set("output", tc.output))

			stdout, stderr, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
			require.NoError(t, err)
			assert.Empty(t, stderr)

			require.Equal(t, tc.expected, stdout)
			assertNoAggregationArtifacts(t, stdout)
			assertNoComponentRequests(t, *paths)
		})
	}
}

// TestGetCmd_ListEnvironments_TableOutput_SnapshotBaseline 固化列表 table / wide 输出的现状快照。
func TestGetCmd_ListEnvironments_TableOutput_SnapshotBaseline(t *testing.T) {
	// 测试场景：环境列表的默认 table 与 wide 输出在本 story 改动后必须逐字节不变。
	// 前置条件：列表返回单个含 statistics 与 config.password 的环境。
	// 预期结果：输出与快照完全相等，不含聚合字段与明文敏感值，且未请求组件接口。
	createdAt := baselineCreatedAt()
	body := `{"data":{"environments":[` + baselineEnvironmentJSON(createdAt) + `],` +
		`"page":1,"pageSize":20,"total":1}}`

	cases := []struct {
		name     string
		output   string
		expected string
	}{
		{
			name:   "默认 table",
			output: "table",
			expected: "ENV ID      NAME  DISPLAY NAME  TYPE         STATUS   COMPONENTS  AGE  \n" +
				"env-abc123  dev   Development   development  running  1/2         3d   \n",
		},
		{
			name:   "wide",
			output: "wide",
			expected: "ENV ID      NAME  DISPLAY NAME  TYPE         STATUS   COMPONENTS  AGE  " +
				"TEMPLATE    DESCRIPTION   \n" +
				"env-abc123  dev   Development   development  running  1/2         3d   " +
				"tpl-abc123  baseline env  \n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())

			srv, paths := baselineRecordingServer(t, body)
			require.NoError(t, config.Save(&config.Config{
				Server:       srv.URL,
				DefaultSpace: "cfg-space",
			}))

			cmd := newGetCmd()
			testutil.AddGlobalFlags(cmd)
			require.NoError(t, cmd.Flags().Set("output", tc.output))

			stdout, stderr, err := testutil.ExecuteCommand(t, cmd, nil, "")
			require.NoError(t, err)
			assert.Empty(t, stderr)

			require.Equal(t, tc.expected, stdout)
			assertNoAggregationArtifacts(t, stdout)
			assertNoComponentRequests(t, *paths)
		})
	}
}

// TestDescribeCmd_Environment_SnapshotBaseline 固化 describe env 输出的现状快照。
func TestDescribeCmd_Environment_SnapshotBaseline(t *testing.T) {
	// 测试场景：describe env 的输出在本 story 改动后必须逐字节不变。
	// 前置条件：环境详情含 statistics 统计与 config.password 敏感键。
	// 预期结果：输出与快照完全相等，不含聚合字段与明文敏感值，且未请求组件接口。
	t.Setenv("HOME", t.TempDir())

	createdAt := baselineCreatedAt()
	srv, paths := baselineRecordingServer(t, `{"data":`+baselineEnvironmentJSON(createdAt)+`}`)
	require.NoError(t, config.Save(&config.Config{
		Server:       srv.URL,
		DefaultSpace: "cfg-space",
	}))

	cmd := newDescribeCmd()
	testutil.AddGlobalFlags(cmd)

	stdout, stderr, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.NoError(t, err)
	assert.Empty(t, stderr)

	expected := "Basic Info:\n" +
		"  Name:                  dev\n" +
		"  Display Name:          Development\n" +
		"  Type:                  development\n" +
		"  Status:                running\n" +
		"  Created:               3d\n" +
		"  Created By:            tester\n" +
		"\nConfig:\n" +
		"  Namespace:             ns-dev\n" +
		"  Cluster ID:            BCS-K8S-00000\n" +
		"  Region:                ap-guangzhou\n" +
		"\nStatistics:\n" +
		"  Total Components:      2\n" +
		"  Running Components:    1\n" +
		"  Failed Components:     0\n"

	require.Equal(t, expected, stdout)
	assertNoAggregationArtifacts(t, stdout)
	assertNoComponentRequests(t, *paths)
}

// --- Story 137024826：单条 json / yaml 路径聚合（T003 / T005） ---

// TestGetCmd_GetEnvironment_JSON_AggregatesComponents 验证单条 json 输出挂载组件集合。
func TestGetCmd_GetEnvironment_JSON_AggregatesComponents(t *testing.T) {
	// 测试场景：get env <id> -o json 应在环境对象上挂载 components 数组。
	// 前置条件：组件列表接口返回 3 条含 inputConfig / outputValues 的实例。
	// 预期结果：stdout 为合法 JSON，含 status 与长度为 3 的 components，元素含全部必含键。
	t.Setenv("HOME", t.TempDir())

	const envID = "env-abc123"
	instances := []string{
		componentInstanceJSON("comp-1", defaultEnvPK),
		componentInstanceJSON("comp-2", defaultEnvPK),
		componentInstanceJSON("comp-3", defaultEnvPK),
	}
	srv, _ := newAggregationServer(t, aggregationEnvBody(envID), func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(componentsPageBody(instances, 1, 100, 3)))
	})

	cmd := setupAggregationCmd(t, srv.URL, "json")

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{envID}, "")
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(stdout), &parsed), "stdout 必须是合法 JSON")
	assert.Equal(t, "running", parsed["status"])

	components, ok := parsed["components"].([]interface{})
	require.True(t, ok, "环境对象必须含 components 数组")
	require.Len(t, components, 3)

	for i, raw := range components {
		item, ok := raw.(map[string]interface{})
		require.True(t, ok, "components[%d] 必须是对象", i)
		for _, key := range []string{
			"componentId", "name", "componentType", "status", "inputConfig", "outputValues",
		} {
			assert.Contains(t, item, key, "components[%d] 缺少键 %s", i, key)
		}
	}
}

// normalizeYAMLDoc 将 YAML 解析结果经 JSON 往返，消除数字类型差异后与 JSON 结构对比。
func normalizeYAMLDoc(t *testing.T, doc map[string]interface{}) map[string]interface{} {
	t.Helper()

	raw, err := json.Marshal(doc)
	require.NoError(t, err)

	var normalized map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &normalized))

	return normalized
}

// TestGetCmd_GetEnvironment_YAML_EquivalentToJSON 验证 yaml 输出与 json 输出结构等价。
func TestGetCmd_GetEnvironment_YAML_EquivalentToJSON(t *testing.T) {
	// 测试场景：同一份 mock 数据分别以 -o json 与 -o yaml 输出。
	// 前置条件：组件列表接口返回 2 条实例。
	// 预期结果：两份输出反序列化后深度相等（同键名、同层级、同值，含 components 数组）。
	const envID = "env-abc123"
	instances := []string{
		componentInstanceJSON("comp-1", defaultEnvPK),
		componentInstanceJSON("comp-2", defaultEnvPK),
	}

	runOnce := func(t *testing.T, outputFormat string) string {
		t.Helper()
		t.Setenv("HOME", t.TempDir())

		srv, _ := newAggregationServer(t, aggregationEnvBody(envID), func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(componentsPageBody(instances, 1, 100, 2)))
		})
		cmd := setupAggregationCmd(t, srv.URL, outputFormat)

		stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{envID}, "")
		require.NoError(t, err)
		return stdout
	}

	jsonOut := runOnce(t, "json")
	yamlOut := runOnce(t, "yaml")

	var jsonDoc map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &jsonDoc))

	var yamlDoc map[string]interface{}
	require.NoError(t, yaml.Unmarshal([]byte(yamlOut), &yamlDoc))

	require.Equal(t, jsonDoc, normalizeYAMLDoc(t, yamlDoc))
}

// --- Story 137024826：数据语义正确性（T009 / T011） ---

// draftComponentInstanceJSON 构造一条含草稿字段的组件实例。envPK 语义同 componentInstanceJSON。
func draftComponentInstanceJSON(componentID, envPK string) string {
	return `{"componentId":"` + componentID + `","name":"` + componentID + `-name",` +
		`"componentType":"mysql","status":"running","environmentId":"` + envPK + `",` +
		`"inputConfig":{"version":"8.0"},` +
		`"desiredConfig":{"version":"8.4"},` +
		`"hasPendingChanges":true,"pendingChangeType":"update",` +
		`"outputValues":{"host":"10.0.0.1"}}`
}

// runAggregatedGet 以指定输出格式执行单条 get env 并返回 stdout。
func runAggregatedGet(
	t *testing.T,
	envID string,
	componentsHandler http.HandlerFunc,
) (string, *aggregationRecorder, error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())

	srv, rec := newAggregationServer(t, aggregationEnvBody(envID), componentsHandler)
	cmd := setupAggregationCmd(t, srv.URL, "json")

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{envID}, "")
	return stdout, rec, err
}

// aggregatedComponents 从 json 输出中取出 components 数组。
func aggregatedComponents(t *testing.T, stdout string) []interface{} {
	t.Helper()

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(stdout), &parsed))

	components, ok := parsed["components"].([]interface{})
	require.True(t, ok, "环境对象必须含 components 数组")
	return components
}

// TestGetCmd_GetEnvironment_JSON_StripsDraftKeys 验证聚合输出剔除草稿键。
func TestGetCmd_GetEnvironment_JSON_StripsDraftKeys(t *testing.T) {
	// 测试场景：组件实例含未部署草稿字段。
	// 前置条件：desiredConfig 与 inputConfig 不同，hasPendingChanges 为 true。
	// 预期结果：输出不含 desiredConfig / hasPendingChanges / pendingChangeType，仅保留 inputConfig。
	const envID = "env-abc123"

	stdout, _, err := runAggregatedGet(t, envID, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(componentsPageBody(
			[]string{draftComponentInstanceJSON("comp-1", defaultEnvPK)}, 1, 100, 1,
		)))
	})
	require.NoError(t, err)

	assert.NotContains(t, stdout, "desiredConfig")
	assert.NotContains(t, stdout, "hasPendingChanges")
	assert.NotContains(t, stdout, "pendingChangeType")
	assert.Contains(t, stdout, "inputConfig")
}

// TestGetCmd_GetEnvironment_JSON_PassesThroughRouteFilteredInstances 验证 CLI 对路由结果纯透传。
//
// 环境归属由后端 ListInstances 路由按 environment_id 严格等值过滤保证，
// CLI 不做二次过滤：响应中的 environmentId 是环境表数字主键的字符串形式，
// 与命令行传入的业务环境 ID（env-abc123）不同源，一旦在 CLI 侧等值比较会误删全部组件。
// AC-12（空间级组件不出现在输出中）的验证位置已下移到 E2E-5（真实网关）。
func TestGetCmd_GetEnvironment_JSON_PassesThroughRouteFilteredInstances(t *testing.T) {
	// 测试场景：组件接口返回后端路由已过滤后的实例集合（全部属于目标环境）。
	// 前置条件：3 条实例的 environmentId 均为数字主键字符串 "1"，与业务环境 ID 形式不同。
	// 预期结果：components 条数与 mock 一致（3 条），componentId 逐条原样保留，无实例被丢弃。
	const envID = "env-abc123"

	wantIDs := []string{"comp-1", "comp-2", "comp-3"}
	instanceQty := len(wantIDs)
	instances := make([]string, 0, instanceQty)
	for _, id := range wantIDs {
		instances = append(instances, componentInstanceJSON(id, defaultEnvPK))
	}

	stdout, _, err := runAggregatedGet(t, envID, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(componentsPageBody(instances, 1, 100, instanceQty)))
	})
	require.NoError(t, err)

	components := aggregatedComponents(t, stdout)
	require.Len(t, components, instanceQty, "CLI 不得对后端路由结果做二次过滤")

	gotIDs := make([]string, 0, len(components))
	for _, raw := range components {
		item, ok := raw.(map[string]interface{})
		require.True(t, ok)
		assert.Equal(t, defaultEnvPK, item["environmentId"], "environmentId 必须原样透传")

		id, ok := item["componentId"].(string)
		require.True(t, ok, "componentId 必须为字符串")
		gotIDs = append(gotIDs, id)
	}
	assert.Equal(t, wantIDs, gotIDs)
}

// TestGetCmd_GetEnvironment_JSON_EmptyComponentsIsArray 验证空环境输出为空数组。
func TestGetCmd_GetEnvironment_JSON_EmptyComponentsIsArray(t *testing.T) {
	// 测试场景：环境下没有任何组件实例。
	// 前置条件：组件接口返回 instances 为空、total 为 0。
	// 预期结果：输出含 "components": []（非 null），命令退出码为 0。
	const envID = "env-abc123"

	stdout, _, err := runAggregatedGet(t, envID, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"instances":[],"page":1,"pageSize":100,"total":0}}`))
	})
	require.NoError(t, err)

	assert.Contains(t, stdout, `"components": []`)
	assert.NotContains(t, stdout, `"components": null`)
}

// paginatedComponentsHandler 按服务端自己的页大小切片返回实例，忽略请求的 pageSize。
// 用于验证后端下调 pageSize 时 CLI 仍能拉全。
func paginatedComponentsHandler(instances []string, serverPageSize int) http.HandlerFunc {
	total := len(instances)
	return func(w http.ResponseWriter, r *http.Request) {
		page, err := strconv.Atoi(r.URL.Query().Get("page"))
		if err != nil || page < 1 {
			page = 1
		}

		start := (page - 1) * serverPageSize
		if start > total {
			start = total
		}
		end := start + serverPageSize
		if end > total {
			end = total
		}

		_, _ = w.Write([]byte(componentsPageBody(instances[start:end], page, serverPageSize, total)))
	}
}

// makeComponentInstances 批量构造目标环境下的组件实例。envPK 语义同 componentInstanceJSON。
func makeComponentInstances(count int, envPK string) []string {
	instances := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		instances = append(instances, componentInstanceJSON(fmt.Sprintf("comp-%d", i), envPK))
	}
	return instances
}

// assertUniqueComponentIDs 断言 components 中的 componentId 无重复。
func assertUniqueComponentIDs(t *testing.T, components []interface{}) {
	t.Helper()

	seen := make(map[string]struct{}, len(components))
	for _, raw := range components {
		item, ok := raw.(map[string]interface{})
		require.True(t, ok)
		id, ok := item["componentId"].(string)
		require.True(t, ok)
		_, dup := seen[id]
		assert.False(t, dup, "componentId %s 重复", id)
		seen[id] = struct{}{}
	}
}

// TestGetCmd_GetEnvironment_JSON_PaginatesUntilTotal 验证按 total 翻页拉全。
func TestGetCmd_GetEnvironment_JSON_PaginatesUntilTotal(t *testing.T) {
	// 测试场景：组件数超过单页，需要翻页取全。
	// 前置条件：total=25，第 1 页 20 条、第 2 页 5 条、第 3 页为空。
	// 预期结果：components 长度 25、componentId 无重复、请求页码序列为 [1,2] 或 [1,2,3]。
	const envID = "env-abc123"
	instances := makeComponentInstances(25, defaultEnvPK)

	stdout, rec, err := runAggregatedGet(t, envID, paginatedComponentsHandler(instances, 20))
	require.NoError(t, err)

	components := aggregatedComponents(t, stdout)
	require.Len(t, components, 25)
	assertUniqueComponentIDs(t, components)

	pages := rec.componentPageSequence()
	assert.Contains(t, [][]string{{"1", "2"}, {"1", "2", "3"}}, pages, "实际请求页码序列: %v", pages)
}

// TestGetCmd_GetEnvironment_JSON_BackendShrinksPageSize 验证后端下调页大小时不提前终止。
func TestGetCmd_GetEnvironment_JSON_BackendShrinksPageSize(t *testing.T) {
	// 测试场景：CLI 请求 pageSize=100，后端每页只返回 10 条。
	// 前置条件：total=35，服务端页大小固定为 10。
	// 预期结果：components 长度 35（不得因 len(instances) < pageSize 提前终止）。
	const envID = "env-abc123"
	instances := makeComponentInstances(35, defaultEnvPK)

	stdout, rec, err := runAggregatedGet(t, envID, paginatedComponentsHandler(instances, 10))
	require.NoError(t, err)

	components := aggregatedComponents(t, stdout)
	require.Len(t, components, 35)
	assertUniqueComponentIDs(t, components)
	assert.GreaterOrEqual(t, rec.componentRequestCount(), 4, "至少需要 4 页才能取全 35 条")

	for _, q := range rec.componentPageQueries() {
		assert.Equal(t, "100", q.Get("pageSize"), "组件子查询页大小必须固定为 100")
	}
}

// TestGetCmd_GetEnvironment_JSON_StopsOnRepeatedPage 验证后端忽略 page 时不死循环。
func TestGetCmd_GetEnvironment_JSON_StopsOnRepeatedPage(t *testing.T) {
	// 测试场景：后端忽略 page 参数，每页恒返回同一批实例且 total 远大于实际条数。
	// 前置条件：每次请求返回同 10 条实例、total=1000。
	// 预期结果：命令在有限请求内返回，components 长度 10，err 为 nil。
	const envID = "env-abc123"
	instances := makeComponentInstances(10, defaultEnvPK)

	stdout, rec, err := runAggregatedGet(t, envID, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(componentsPageBody(instances, 1, 100, 1000)))
	})
	require.NoError(t, err)

	components := aggregatedComponents(t, stdout)
	require.Len(t, components, 10)
	assertUniqueComponentIDs(t, components)
	assert.LessOrEqual(t, rec.componentRequestCount(), 3, "重复页必须在有限请求内终止")
}

// --- Story 137024826：列表路径与 --with-components flag 语义（T013 / T015 / T017） ---

// aggregationEnvObject 构造聚合测试用的单个环境对象 JSON 片段。
//
// 其中 "components":[] 是**网关原生返回的空字段**（主编排在真实网关实测：ListEnvironments 响应
// 每个环境对象都带该键，值为空数组，推测源于 grpc-gateway 的 EmitUnpopulated）。
// mock 必须带上它，否则「默认不展开」的断言会建立在网关不存在的形态上（与 Q13 同类的 mock 脱离现实问题）。
func aggregationEnvObject(envID string) string {
	return `{"environmentId":"` + envID + `","name":"` + envID + `-name",` +
		`"displayName":"Display ` + envID + `","type":"development","status":"running",` +
		`"createdAt":"2026-03-25T00:00:00Z","components":[],` +
		`"statistics":{"runningComponents":1,"totalComponents":2}}`
}

// aggregationEnvListBody 构造含指定环境的列表响应体。
func aggregationEnvListBody(envIDs ...string) string {
	objects := make([]string, 0, len(envIDs))
	for _, id := range envIDs {
		objects = append(objects, aggregationEnvObject(id))
	}
	return fmt.Sprintf(
		`{"data":{"environments":[%s],"page":1,"pageSize":20,"total":%d}}`,
		strings.Join(objects, ","), len(envIDs),
	)
}

// listedEnvironments 从列表 json 输出中取出 environments 数组元素。
func listedEnvironments(t *testing.T, stdout string) []map[string]interface{} {
	t.Helper()

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(stdout), &parsed))

	items, ok := parsed["environments"].([]interface{})
	require.True(t, ok, "输出必须含 environments 数组")

	envs := make([]map[string]interface{}, 0, len(items))
	for i, raw := range items {
		env, ok := raw.(map[string]interface{})
		require.True(t, ok, "environments[%d] 必须是对象", i)
		envs = append(envs, env)
	}
	return envs
}

// TestGetCmd_WithComponentsFlag_RegisteredAndDefaultsFalse 验证 flag 注册形态与默认值。
func TestGetCmd_WithComponentsFlag_RegisteredAndDefaultsFalse(t *testing.T) {
	// 测试场景：get env 注册 --with-components 布尔 flag。
	// 前置条件：直接构造 get 命令，不执行。
	// 预期结果：flag 存在、默认为 false、无单字母缩写、Usage 非空。
	cmd := newGetCmd()

	flag := cmd.Flags().Lookup("with-components")
	require.NotNil(t, flag, "get env 必须注册 --with-components")
	assert.Equal(t, "", flag.Shorthand, "--with-components 不得设置单字母缩写")
	assert.NotEmpty(t, flag.Usage, "--with-components 必须有用法描述")

	value, err := cmd.Flags().GetBool("with-components")
	require.NoError(t, err)
	assert.False(t, value, "--with-components 默认必须为 false")
}

// TestGetCmd_ListEnvironments_JSON_DoesNotAggregateByDefault 验证列表路径默认不展开组件。
func TestGetCmd_ListEnvironments_JSON_DoesNotAggregateByDefault(t *testing.T) {
	// 测试场景：get env -o json（不带 --with-components）列出多个环境。
	// 前置条件：mock 返回 2 个环境，响应体带网关原生的空 components 字段；组件接口可用但不应被调用。
	// 预期结果：组件内容**未被展开** —— 各环境的 components 仍为网关原生的空数组、输出中无任何
	//          inputConfig / outputValues，且组件接口零调用。
	//          注意不能断言「不含 components 键」：该键由网关原生返回（见 aggregationEnvObject 注释）。
	t.Setenv("HOME", t.TempDir())

	srv, rec := newAggregationServer(t, aggregationEnvListBody("env-aaa111", "env-bbb222"), nil)
	cmd := setupAggregationCmd(t, srv.URL, "json")

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	envs := listedEnvironments(t, stdout)
	require.Len(t, envs, 2)
	for i, env := range envs {
		components, ok := env["components"].([]interface{})
		require.True(t, ok, "environments[%d] 的 components 必须是数组（网关原生空字段）", i)
		assert.Empty(t, components, "environments[%d] 默认不得展开任何组件", i)
	}

	assert.NotContains(t, stdout, "inputConfig", "默认不得输出组件输入配置")
	assert.NotContains(t, stdout, "outputValues", "默认不得输出组件输出值")
	assert.Equal(t, 0, rec.componentRequestCount(), "列表路径默认必须零组件请求")
}

// environmentIDFromComponentsPath 从 .../environments/{env}/components 中提取环境 ID。
func environmentIDFromComponentsPath(path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 {
		return ""
	}
	return parts[len(parts)-2]
}

// envScopedComponentsHandler 按请求路径中的环境 ID 返回该环境自己的实例集合。
func envScopedComponentsHandler(instancesByEnv map[string][]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instances := instancesByEnv[environmentIDFromComponentsPath(r.URL.Path)]
		_, _ = w.Write([]byte(componentsPageBody(instances, 1, 100, len(instances))))
	}
}

// TestGetCmd_ListEnvironments_JSON_WithComponentsExpandsEach 验证列表路径逐环境展开组件。
func TestGetCmd_ListEnvironments_JSON_WithComponentsExpandsEach(t *testing.T) {
	// 测试场景：get env -o json --with-components 列出 2 个环境。
	// 前置条件：两个环境的组件接口分别返回 2 条与 1 条实例。
	// 预期结果：顶层分页结构不变；各环境含归属正确的 components；组件接口按环境各调 1 次。
	t.Setenv("HOME", t.TempDir())

	const envA, envB = "env-aaa111", "env-bbb222"
	instancesByEnv := map[string][]string{
		envA: {
			componentInstanceJSON("comp-a1", defaultEnvPK),
			componentInstanceJSON("comp-a2", defaultEnvPK),
		},
		envB: {componentInstanceJSON("comp-b1", secondEnvPK)},
	}

	srv, rec := newAggregationServer(
		t, aggregationEnvListBody(envA, envB), envScopedComponentsHandler(instancesByEnv),
	)
	cmd := setupAggregationCmd(t, srv.URL, "json")
	require.NoError(t, cmd.Flags().Set("with-components", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	var parsed map[string]interface{}
	require.NoError(t, json.Unmarshal([]byte(stdout), &parsed))
	for _, key := range []string{"environments", "page", "pageSize", "total"} {
		assert.Contains(t, parsed, key, "顶层结构必须保留 %s 键", key)
	}

	envs := listedEnvironments(t, stdout)
	require.Len(t, envs, 2)

	// 归属断言的正确写法：CLI 已是纯透传（Q13 候选 B），只能断言「后端按路由返回的实例集合被原样透传」，
	// 即条数与 componentId 逐条对应。**禁止**断言实例的 environmentId 等于业务环境 ID ——
	// 该契约已被 Q13 证伪（网关返回的是环境表数字主键），把它写成期望值会为
	// 「在 CLI 侧恢复归属过滤」放行，而真实网关下组件会恒为空。
	// 环境归属由后端 ListInstances 路由的 environment_id 等值过滤保证；
	// AC-12（空间级组件不出现在输出中）的验证层级为 E2E-5（真实网关）。
	expectedIDs := map[string][]string{
		envA: {"comp-a1", "comp-a2"},
		envB: {"comp-b1"},
	}
	for _, env := range envs {
		envID, _ := env["environmentId"].(string)
		components, ok := env["components"].([]interface{})
		require.True(t, ok, "环境 %s 必须含 components 数组", envID)
		require.Len(t, components, len(expectedIDs[envID]), "环境 %s 的组件条数必须与 mock 一致", envID)

		gotIDs := make([]string, 0, len(components))
		for i, raw := range components {
			item, ok := raw.(map[string]interface{})
			require.True(t, ok, "环境 %s 的 components[%d] 必须是对象", envID, i)
			for _, key := range []string{
				"componentId", "name", "componentType", "status", "inputConfig", "outputValues",
			} {
				assert.Contains(t, item, key, "环境 %s 的 components[%d] 缺少键 %s", envID, i, key)
			}

			id, ok := item["componentId"].(string)
			require.True(t, ok, "环境 %s 的 components[%d] 的 componentId 必须为字符串", envID, i)
			gotIDs = append(gotIDs, id)
		}
		assert.Equal(t, expectedIDs[envID], gotIDs, "环境 %s 的实例集合必须原样透传", envID)
	}

	assert.Equal(t, 2, rec.componentRequestCount(), "组件接口必须按环境维度各请求 1 页")
}

// TestGetCmd_WithComponentsFlag_IgnoredWhenNotApplicable 验证 flag 在不适用场景被静默忽略。
func TestGetCmd_WithComponentsFlag_IgnoredWhenNotApplicable(t *testing.T) {
	// 测试场景：在四类不适用组合下分别执行「带 --with-components」与「不带」。
	// 前置条件：同一 mock 数据（环境详情 / 环境列表 + 1 条组件实例）。
	// 预期结果：每个子用例 err 为 nil、stderr 为空（无 warning）、stdout 逐字节相等。
	const envID = "env-abc123"
	instances := []string{componentInstanceJSON("comp-1", defaultEnvPK)}

	cases := []struct {
		name   string
		output string
		args   []string
		list   bool
	}{
		{name: "单条 + json（两者均展开）", output: "json", args: []string{envID}},
		{name: "单条 + 默认 table", output: "table", args: []string{envID}},
		{name: "列表 + wide", output: "wide", args: nil, list: true},
		{name: "单条 + jsonpath", output: "jsonpath=status", args: []string{envID}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := func(withFlag bool) (string, string) {
				t.Setenv("HOME", t.TempDir())

				envBody := aggregationEnvBody(envID)
				if tc.list {
					envBody = aggregationEnvListBody(envID)
				}
				srv, _ := newAggregationServer(t, envBody, func(w http.ResponseWriter, _ *http.Request) {
					_, _ = w.Write([]byte(componentsPageBody(instances, 1, 100, len(instances))))
				})

				cmd := setupAggregationCmd(t, srv.URL, tc.output)
				if withFlag {
					require.NoError(t, cmd.Flags().Set("with-components", "true"))
				}

				stdout, stderr, err := testutil.ExecuteCommand(t, cmd, tc.args, "")
				require.NoError(t, err)
				return stdout, stderr
			}

			withStdout, withStderr := run(true)
			plainStdout, plainStderr := run(false)

			assert.Empty(t, withStderr, "带 flag 时不得输出 warning")
			assert.Empty(t, plainStderr)
			require.Equal(t, plainStdout, withStdout, "带 flag 与不带 flag 的输出必须逐字节相等")
		})
	}
}

// --- Story 137024826：脱敏例外的集成断言（T023） ---

// sensitiveComponentInstanceJSON 构造 outputValues 含 password / token 的组件实例。
// envPK 语义同 componentInstanceJSON。
func sensitiveComponentInstanceJSON(componentID, envPK string) string {
	return `{"componentId":"` + componentID + `","name":"` + componentID + `-name",` +
		`"componentType":"mysql","status":"running","environmentId":"` + envPK + `",` +
		`"inputConfig":{"version":"8.0"},` +
		`"outputValues":{"host":"10.0.0.1","password":"P@ssw0rd","token":"tk-123"}}`
}

// TestGetCmd_GetEnvironment_JSON_EmitsPlaintextSensitiveValues 验证 json / yaml 输出敏感值原值。
func TestGetCmd_GetEnvironment_JSON_EmitsPlaintextSensitiveValues(t *testing.T) {
	// 测试场景：get env <id> 分别以 -o json 与 -o yaml 输出聚合结果。
	// 前置条件：组件实例的 outputValues 含 password 与 token。
	// 预期结果：两种输出均含敏感值原值，且不含 ****** 掩码（story 137024826 §9 脱敏例外）。
	const envID = "env-abc123"
	instances := []string{sensitiveComponentInstanceJSON("comp-1", defaultEnvPK)}

	for _, outputFormat := range []string{"json", "yaml"} {
		t.Run(outputFormat, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())

			srv, _ := newAggregationServer(t, aggregationEnvBody(envID), func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(componentsPageBody(instances, 1, 100, len(instances))))
			})
			cmd := setupAggregationCmd(t, srv.URL, outputFormat)

			stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{envID}, "")
			require.NoError(t, err)

			assert.Contains(t, stdout, "P@ssw0rd")
			assert.Contains(t, stdout, "tk-123")
			assert.NotContains(t, stdout, "******")
		})
	}
}

// --- Story 137024826：脱敏例外的授予范围（validate-fix H-1） ---

// sensitiveEnvListBody 构造含 config.password 的环境列表响应体。
// 敏感键落在**环境对象自身**（而非组件）上，用于验证脱敏例外的授予条件。
func sensitiveEnvListBody() string {
	return `{"data":{"environments":[` + baselineEnvironmentJSON(baselineCreatedAt()) + `],` +
		`"page":1,"pageSize":20,"total":1}}`
}

// runListEnvironmentsJSON 以 -o json 执行环境列表查询，withComponents 控制是否带展开 flag。
func runListEnvironmentsJSON(t *testing.T, withComponents bool) (string, *aggregationRecorder) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())

	srv, rec := newAggregationServer(t, sensitiveEnvListBody(), nil)
	cmd := setupAggregationCmd(t, srv.URL, "json")
	if withComponents {
		require.NoError(t, cmd.Flags().Set("with-components", "true"))
	}

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	return stdout, rec
}

// TestGetCmd_ListEnvironments_JSON_WithoutFlag_StillRedacts 验证未展开的列表路径仍脱敏。
func TestGetCmd_ListEnvironments_JSON_WithoutFlag_StillRedacts(t *testing.T) {
	// 测试场景：get env -o json（列表、不带 --with-components）。
	// 前置条件：环境对象自身的 config 含 password。
	// 预期结果：该组合按 spec §5.2「现状不变」处理 —— 敏感值仍为 ******，且零组件请求。
	//          脱敏例外（§9.4 waiver）只覆盖「单条」与「列表 + --with-components」两条展开路径，
	//          未展开的列表不在授予范围内。
	stdout, rec := runListEnvironmentsJSON(t, false)

	assert.Contains(t, stdout, "******", "未展开的列表路径必须仍输出掩码")
	assert.NotContains(t, stdout, "P@ssw0rd", "未展开的列表路径不得输出明文敏感值")
	assert.Equal(t, 0, rec.componentRequestCount(), "未展开时必须零组件请求")
}

// TestGetCmd_ListEnvironments_JSON_WithFlag_EmitsPlaintext 验证展开的列表路径落在例外范围内。
func TestGetCmd_ListEnvironments_JSON_WithFlag_EmitsPlaintext(t *testing.T) {
	// 测试场景：get env -o json --with-components（列表、真的展开组件）。
	// 前置条件：与上一用例完全相同的环境数据（config 含 password）。
	// 预期结果：例外生效 —— 敏感值为原值、输出中无掩码（§9.4 waiver 覆盖的第二条路径）。
	stdout, rec := runListEnvironmentsJSON(t, true)

	assert.Contains(t, stdout, "P@ssw0rd", "展开的列表路径落在脱敏例外范围内")
	assert.NotContains(t, stdout, "******")
	assert.Equal(t, 1, rec.componentRequestCount(), "展开时必须按环境发起组件请求")
}

// TestGetCmd_GetEnvironment_Table_StillRedacts 验证 table 与 describe 路径仍脱敏。
func TestGetCmd_GetEnvironment_Table_StillRedacts(t *testing.T) {
	// 测试场景：同一含敏感值的环境分别经默认 table 的 get env 与 describe env 输出。
	// 前置条件：环境 config 含 password，且这两条路径不发起组件请求。
	// 预期结果：输出不含任何敏感值原值；显式渲染敏感字段时为 ******（SEC-5 / AC-10）。
	createdAt := baselineCreatedAt()
	body := `{"data":` + baselineEnvironmentJSON(createdAt) + `}`

	t.Run("get env 默认 table", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		srv, paths := baselineRecordingServer(t, body)
		require.NoError(t, config.Save(&config.Config{Server: srv.URL, DefaultSpace: "cfg-space"}))

		cmd := newGetCmd()
		testutil.AddGlobalFlags(cmd)
		require.NoError(t, cmd.Flags().Set("columns", "environmentId,config.password"))

		stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
		require.NoError(t, err)

		assert.Contains(t, stdout, "******", "table 路径必须仍输出掩码")
		assert.NotContains(t, stdout, "P@ssw0rd")
		assertNoComponentRequests(t, *paths)
	})

	t.Run("describe env", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		srv, paths := baselineRecordingServer(t, body)
		require.NoError(t, config.Save(&config.Config{Server: srv.URL, DefaultSpace: "cfg-space"}))

		cmd := newDescribeCmd()
		testutil.AddGlobalFlags(cmd)

		stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
		require.NoError(t, err)

		assert.NotContains(t, stdout, "P@ssw0rd", "describe 路径不得输出明文敏感值")
		assertNoComponentRequests(t, *paths)
	})
}

// --- Story 137024826：fail-fast 错误语义与错误信息脱敏（T025 / T027） ---

// silenceCobraFraming 关闭 cobra 自身的 usage / error 回显，与 internal/cli/cmd/root.go
// （SilenceUsage / SilenceErrors 均为 true）保持一致。真实 CLI 由 root 命令承担错误输出，
// 因此 stdout 字节数断言只应覆盖命令自身写入的数据，不应把 cobra 的用法帮助计入。
func silenceCobraFraming(cmd *cobra.Command) {
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
}

// errorEnvelopeBody 构造网关标准错误响应体。
func errorEnvelopeBody(code, message string) string {
	body, err := json.Marshal(map[string]interface{}{
		"error": map[string]interface{}{"code": code, "message": message},
	})
	if err != nil {
		panic(err)
	}
	return string(body)
}

// failingComponentsHandler 返回指定状态码与错误体的组件接口处理器。
func failingComponentsHandler(statusCode int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(statusCode)
		_, _ = w.Write([]byte(body))
	}
}

// runFailingAggregatedGet 以 -o json 执行单条 get env，返回 stdout / stderr / err。
func runFailingAggregatedGet(
	t *testing.T,
	envID string,
	componentsHandler http.HandlerFunc,
	timeout time.Duration,
) (string, string, error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())

	srv, _ := newAggregationServer(t, aggregationEnvBody(envID), componentsHandler)
	cmd := setupAggregationCmd(t, srv.URL, "json")
	silenceCobraFraming(cmd)

	if timeout > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		cmd.SetContext(ctx)
	}

	return testutil.ExecuteCommand(t, cmd, []string{envID}, "")
}

// TestGetCmd_GetEnvironment_JSON_FailFastOnComponentPageError 验证组件页失败时 fail-fast 且错误脱敏。
func TestGetCmd_GetEnvironment_JSON_FailFastOnComponentPageError(t *testing.T) {
	// 测试场景：组件子查询失败（404 / 403 / 超时 / 多页中第 2 页 500）。
	// 前置条件：环境详情接口正常，组件接口按子用例返回不同失败形态。
	// 预期结果：err 非 nil；stdout 字节数为 0（无部分 JSON）；错误文本含环境 ID 与失败页码。
	const envID = "env-abc123"

	t.Run("组件页 404", func(t *testing.T) {
		stdout, _, err := runFailingAggregatedGet(t, envID, failingComponentsHandler(
			http.StatusNotFound, errorEnvelopeBody("NOT_FOUND", "component instance not found"),
		), 0)

		require.Error(t, err)
		require.Empty(t, stdout, "fail-fast 时 stdout 必须为 0 字节")
		assert.Contains(t, err.Error(), envID, "错误文本必须含目标环境 ID")
		assert.Contains(t, err.Error(), "page 1", "错误文本必须含失败页码")
	})

	t.Run("组件页 403", func(t *testing.T) {
		stdout, _, err := runFailingAggregatedGet(t, envID, failingComponentsHandler(
			http.StatusForbidden, errorEnvelopeBody("PERMISSION_DENIED", "no permission on components"),
		), 0)

		require.Error(t, err)
		require.Empty(t, stdout, "fail-fast 时 stdout 必须为 0 字节")
		assert.Contains(t, err.Error(), envID)
		assert.Contains(t, err.Error(), "page 1")
	})

	t.Run("组件请求超时", func(t *testing.T) {
		// 组件接口挂起直到客户端取消，触发 context deadline exceeded。
		stdout, _, err := runFailingAggregatedGet(t, envID, func(_ http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		}, 500*time.Millisecond)

		require.Error(t, err)
		require.Empty(t, stdout, "fail-fast 时 stdout 必须为 0 字节")
		assert.Contains(t, err.Error(), envID)
		assert.Contains(t, err.Error(), "page 1")
	})

	t.Run("多页时第 2 页 500 且错误体含敏感值", func(t *testing.T) {
		instances := makeComponentInstances(20, defaultEnvPK)
		stdout, _, err := runFailingAggregatedGet(t, envID, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("page") == "1" {
				_, _ = w.Write([]byte(componentsPageBody(instances, 1, 100, 25)))
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(errorEnvelopeBody(
				"INTERNAL", "backend failure while listing: password=secret123",
			)))
		}, 0)

		require.Error(t, err)
		require.Empty(t, stdout, "第 2 页失败时不得输出第 1 页的部分结果")
		assert.Contains(t, err.Error(), envID)
		assert.Contains(t, err.Error(), "page 2", "错误文本必须含失败页码")
		// SEC-6：错误路径不在脱敏例外范围内，敏感值必须仍被掩码。
		assert.NotContains(t, err.Error(), "secret123", "错误信息不得含明文敏感值")
		assert.Contains(t, err.Error(), "******", "错误信息中的敏感值必须为 ******")
		assert.Equal(t, redact.SafeErrorMessage(err), err.Error(),
			"命令返回的错误必须已完成脱敏，不依赖上层入口再处理")
	})

	t.Run("列表路径第 2 个环境组件页失败", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		const envA, envB = "env-aaa111", "env-bbb222"
		srv, _ := newAggregationServer(
			t, aggregationEnvListBody(envA, envB),
			func(w http.ResponseWriter, r *http.Request) {
				if environmentIDFromComponentsPath(r.URL.Path) == envA {
					_, _ = w.Write([]byte(componentsPageBody(
						[]string{componentInstanceJSON("comp-a1", defaultEnvPK)}, 1, 100, 1,
					)))
					return
				}
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte(errorEnvelopeBody("INTERNAL", "listing failed")))
			},
		)

		cmd := setupAggregationCmd(t, srv.URL, "json")
		silenceCobraFraming(cmd)
		require.NoError(t, cmd.Flags().Set("with-components", "true"))

		stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")

		require.Error(t, err)
		require.Empty(t, stdout, "任一环境失败时 stdout 必须为 0 字节")
		assert.Contains(t, err.Error(), envB, "错误文本必须含失败环境的 ID")
		assert.Contains(t, err.Error(), "page 1")
	})
}

// --- Story 137024826：翻页兜底与 instances 契约异常（validate-fix M-1 / M-2） ---

// componentInstanceWithoutIDJSON 构造一条**缺 componentId** 的组件实例（契约异常形态）。
// 真实网关必然返回 componentId；该形态用于验证 CLI 不会被异常响应诱导无界翻页。
func componentInstanceWithoutIDJSON(name string) string {
	return `{"name":"` + name + `","componentType":"mysql","status":"running",` +
		`"environmentId":"` + defaultEnvPK + `",` +
		`"inputConfig":{"version":"8.0"},"outputValues":{"host":"10.0.0.1"}}`
}

// componentsPageBodyWithoutTotal 构造**缺 total 字段**的组件页响应体。
func componentsPageBodyWithoutTotal(instances []string) string {
	return fmt.Sprintf(
		`{"data":{"instances":[%s],"page":1,"pageSize":100}}`, strings.Join(instances, ","),
	)
}

// TestGetCmd_GetEnvironment_JSON_FailsOnInstancesWithoutComponentID 验证缺 componentId 的响应不被当作进展。
func TestGetCmd_GetEnvironment_JSON_FailsOnInstancesWithoutComponentID(t *testing.T) {
	// 测试场景：后端恒返回同一批缺 componentId 的实例，且响应中不含 total。
	// 前置条件：该组合下三条终止条件（空页 / received>=total / 本页零新增）原本均不成立。
	// 预期结果：命令在有限请求内返回错误（不死循环、不输出部分结果），错误含环境 ID 与页码。
	const envID = "env-abc123"
	instances := []string{
		componentInstanceWithoutIDJSON("mysql-main"),
		componentInstanceWithoutIDJSON("redis-cache"),
	}

	var requests atomic.Int64
	stdout, _, err := runFailingAggregatedGet(t, envID, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte(componentsPageBodyWithoutTotal(instances)))
	}, 0)

	require.Error(t, err)
	require.Empty(t, stdout, "契约异常时不得输出部分结果")
	assert.Contains(t, err.Error(), envID, "错误文本必须含目标环境 ID")
	assert.Contains(t, err.Error(), "page 1", "错误文本必须含失败页码")
	assert.LessOrEqual(t, requests.Load(), int64(2), "必须在有限请求内终止，不得无界翻页")
}

// TestGetCmd_GetEnvironment_JSON_FailsWhenExceedingMaxComponentPages 验证页数硬上限兜底。
func TestGetCmd_GetEnvironment_JSON_FailsWhenExceedingMaxComponentPages(t *testing.T) {
	// 测试场景：后端忽略 page 参数、每次返回一条**全新** componentId 的实例，且不返回 total。
	// 前置条件：每页都有新增（去重不命中），累计条数无法与 total 比较 —— 三条终止条件全不成立。
	// 预期结果：命令在 maxComponentPages 次请求后返回错误（不静默截断），错误含环境 ID 与页数上限。
	const envID = "env-abc123"

	var requests atomic.Int64
	stdout, _, err := runFailingAggregatedGet(t, envID, func(w http.ResponseWriter, _ *http.Request) {
		seq := requests.Add(1)
		_, _ = w.Write([]byte(componentsPageBodyWithoutTotal([]string{
			componentInstanceJSON(fmt.Sprintf("comp-%d", seq), defaultEnvPK),
		})))
	}, 0)

	require.Error(t, err)
	require.Empty(t, stdout, "命中页数上限时不得输出部分结果")
	assert.Contains(t, err.Error(), envID, "错误文本必须含目标环境 ID")
	assert.Contains(t, err.Error(), strconv.Itoa(maxComponentPages), "错误文本必须含页数上限")
	assert.Equal(t, int64(maxComponentPages), requests.Load(), "请求数必须被页数上限卡住")
}

// TestGetCmd_GetEnvironment_JSON_InstancesFieldShapes 验证 instances 键的合法空页与契约异常之分。
func TestGetCmd_GetEnvironment_JSON_InstancesFieldShapes(t *testing.T) {
	// 测试场景：组件页响应的 instances 键分别为空数组 / 键缺失（total 分别为正、0、缺失）。
	// 前置条件：环境详情接口正常。
	// 预期结果：空数组与「键缺失且 total 非正」按空页正常终止（components 为 []）；
	//          「键缺失但 total > 0」视为契约异常并 fail-fast（错误含环境 ID 与页码）。
	const envID = "env-abc123"

	cases := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{
			name: "instances 为空数组是合法空页",
			body: `{"data":{"instances":[],"page":1,"pageSize":100,"total":0}}`,
		},
		{
			name:    "instances 键缺失且 total 大于 0 是契约异常",
			body:    `{"data":{"page":1,"pageSize":100,"total":3}}`,
			wantErr: true,
		},
		{
			name: "instances 键缺失且 total 为 0 按空页终止",
			body: `{"data":{"page":1,"pageSize":100,"total":0}}`,
		},
		{
			name: "instances 键缺失且 total 缺失按空页终止",
			body: `{"data":{"page":1,"pageSize":100}}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stdout, _, err := runFailingAggregatedGet(t, envID, func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			}, 0)

			if tc.wantErr {
				require.Error(t, err)
				require.Empty(t, stdout, "契约异常时不得输出部分结果")
				assert.Contains(t, err.Error(), envID, "错误文本必须含目标环境 ID")
				assert.Contains(t, err.Error(), "page 1", "错误文本必须含失败页码")
				return
			}

			require.NoError(t, err)
			assert.Contains(t, stdout, `"components": []`, "合法空页必须输出空数组")
		})
	}
}

// assertComponentAPIWhitelist 断言请求路径集合命中白名单且不含被禁用的接口。
func assertComponentAPIWhitelist(t *testing.T, paths []string, envIDs ...string) {
	t.Helper()

	joined := strings.Join(paths, "\n")
	for _, envID := range envIDs {
		assert.Contains(t, joined, "/environments/"+envID, "必须请求环境详情或列表路径")
		assert.Contains(t, joined, "/environments/"+envID+"/components", "必须请求环境域组件列表")
	}

	// P-1 / FR-012 / N-4：禁止逐组件 N+1 查询，禁止调用状态同步与空间级组件接口。
	for _, forbidden := range []string{
		"/api/v1/components/", "/output-values", "/sync-status", "/space-scoped-components",
	} {
		for _, p := range paths {
			assert.NotContains(t, p, forbidden, "禁止请求 %s", forbidden)
		}
	}
}

// TestGetCmd_GetEnvironment_JSON_RequestPathWhitelist 断言聚合只走环境详情与环境域组件列表两条路径。
func TestGetCmd_GetEnvironment_JSON_RequestPathWhitelist(t *testing.T) {
	// 测试场景：单条 -o json（3 组件、2 页）与列表 --with-components 分别执行。
	// 前置条件：mock 网关记录全部请求路径。
	// 预期结果：路径集合仅含环境详情/列表与 /components，不含 GetInstance / GetOutputValues /
	//          SyncEnvironmentStatus / space-scoped-components 等被禁用接口。
	t.Run("单条 json 多页聚合", func(t *testing.T) {
		const envID = "env-abc123"
		instances := makeComponentInstances(3, defaultEnvPK)

		stdout, rec, err := runAggregatedGet(t, envID, paginatedComponentsHandler(instances, 2))
		require.NoError(t, err)
		require.Len(t, aggregatedComponents(t, stdout), 3)
		assert.GreaterOrEqual(t, rec.componentRequestCount(), 2, "3 条实例按每页 2 条至少需要 2 页")

		assertComponentAPIWhitelist(t, rec.paths, envID)
	})

	t.Run("列表 --with-components", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		const envA, envB = "env-aaa111", "env-bbb222"
		instancesByEnv := map[string][]string{
			envA: {componentInstanceJSON("comp-a1", defaultEnvPK)},
			envB: {componentInstanceJSON("comp-b1", secondEnvPK)},
		}
		srv, rec := newAggregationServer(
			t, aggregationEnvListBody(envA, envB), envScopedComponentsHandler(instancesByEnv),
		)

		cmd := setupAggregationCmd(t, srv.URL, "json")
		require.NoError(t, cmd.Flags().Set("with-components", "true"))

		_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
		require.NoError(t, err)

		assertComponentAPIWhitelist(t, rec.paths, envA, envB)
	})
}

// TestRedactAggregationError 验证聚合错误在返回调用方之前完成脱敏兜底。
func TestRedactAggregationError(t *testing.T) {
	// 测试场景：聚合错误经 redactAggregationError 处理。
	// 前置条件：分别传入 nil、含敏感 key=value 片段的错误、不含敏感片段的错误。
	// 预期结果：nil 透传；敏感值被掩码为 ******；无敏感片段时原样返回以保留错误链。
	assert.NoError(t, redactAggregationError(nil))

	sensitive := fmt.Errorf(
		"listing components of environment env-abc123 (page 2): dsn=mysql password=secret123",
	)
	redacted := redactAggregationError(sensitive)
	require.Error(t, redacted)
	assert.NotContains(t, redacted.Error(), "secret123", "敏感值不得出现在返回的错误中")
	assert.Contains(t, redacted.Error(), "******")
	assert.Contains(t, redacted.Error(), "env-abc123", "环境 ID 必须保留")
	assert.Contains(t, redacted.Error(), "page 2", "失败页码必须保留")

	sentinel := errors.New("listing components of environment env-abc123 (page 1): not found")
	assert.ErrorIs(t, redactAggregationError(fmt.Errorf("wrapped: %w", sentinel)), sentinel,
		"无敏感片段时必须保留原始错误链")
}

// TestGetCmd_GetEnvironment_JSON_PageSizeFlagIsolated 验证组件子查询与 --page-size 隔离。
func TestGetCmd_GetEnvironment_JSON_PageSizeFlagIsolated(t *testing.T) {
	// 测试场景：命令带 --page-size 5 查询单个环境。
	// 前置条件：组件接口返回 1 条实例。
	// 预期结果：组件子查询的 pageSize 仍为 100，不受环境列表分页 flag 影响。
	t.Setenv("HOME", t.TempDir())

	const envID = "env-abc123"
	srv, rec := newAggregationServer(t, aggregationEnvBody(envID), func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(componentsPageBody(
			[]string{componentInstanceJSON("comp-1", defaultEnvPK)}, 1, 100, 1,
		)))
	})

	cmd := setupAggregationCmd(t, srv.URL, "json")
	require.NoError(t, cmd.Flags().Set("page-size", "5"))

	_, _, err := testutil.ExecuteCommand(t, cmd, []string{envID}, "")
	require.NoError(t, err)

	queries := rec.componentPageQueries()
	require.NotEmpty(t, queries)
	for _, q := range queries {
		assert.Equal(t, "100", q.Get("pageSize"))
	}
}
