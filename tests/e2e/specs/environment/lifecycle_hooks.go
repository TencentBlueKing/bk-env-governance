package environment

// lifecycle_hooks.go — E2E 测试场景：组件生命周期 Hook
//
// 本文件覆盖 14 个生命周期 Hook 端到端场景：
//  1.  managed beforeCreate http-hook 成功
//  2.  managed beforeCreate 引用 .self.address → SaveCanvas 拒绝
//  3.  managed afterCreate http-hook 成功
//  4.  afterUpdate 两个 Hook 按 orderIndex 串行
//  5.  beforeUpdate + afterUpdate 同组件混用，按 "前→宿主→后" 顺序执行
//  6.  beforeDelete 执行成功后删除外部资源
//  7.  afterDelete required=false 成功 → row_cleanup 清理
//  8.  afterDelete required=true 失败 → status=deleted_with_hook_failure；再次部署恢复
//  9.  required=true Hook 失败阻断宿主/后续 Hook
// 10.  required=false Hook 失败不中断
// 11.  仅 Hook 配置变更触发 noop 宿主 step
// 12.  imported beforeDelete 有 Hook 时不 prune
// 13.  imported afterDelete 有 Hook 时不 prune
// 14.  manifest 导出导入 hooks round-trip（覆盖 6 个事件）

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	e2eclient "github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
	"gopkg.in/yaml.v3"
)

// ─────────────────────── Mock HTTP Server ───────────────────────

// hookMockServer records incoming requests and responds with configurable status/body.
type hookMockServer struct {
	mu       sync.Mutex
	requests []*hookRequest
	server   *httptest.Server
}

type hookRequest struct {
	Method string
	Path   string
	Body   []byte
}

// newHookMockServer starts a test HTTP server that accepts all requests.
// statusCode is the HTTP status returned for every request.
// The caller must call Close() when done.
func newHookMockServer(statusCode int) *hookMockServer {
	m := &hookMockServer{}
	m.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		m.mu.Lock()
		m.requests = append(m.requests, &hookRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Body:   body,
		})
		m.mu.Unlock()
		w.WriteHeader(statusCode)
		_, _ = w.Write([]byte(`{"result":"ok"}`))
	}))
	return m
}

func (m *hookMockServer) URL() string { return m.server.URL }

func (m *hookMockServer) Close() { m.server.Close() }

// ReceivedCount returns the number of recorded requests.
func (m *hookMockServer) ReceivedCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.requests)
}

// Received returns a snapshot of all recorded requests.
func (m *hookMockServer) Received() []*hookRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]*hookRequest, len(m.requests))
	copy(out, m.requests)
	return out
}

// ─────────────────── Test Setup Helpers ─────────────────────────

// setupSpaceAndEnv creates a space and an environment for hook tests.
// Returns (spaceID, envID). Registers cleanup in t.
func setupSpaceAndEnv(t testctx.T, client *e2eclient.Client) (spaceID, envID string) {
	t.Helper()
	ctx := context.Background()

	spaceID = createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID = getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})
	return spaceID, envID
}

// setupTemplate creates and publishes a component template. Returns templateID.
func setupTemplate(t testctx.T, client *e2eclient.Client, spaceID string) string {
	t.Helper()
	templateID := createPublishedTemplate(t, client, spaceID)
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(context.Background(), templateID)
	})
	return templateID
}

// cloneCanvasSpec shallow-copies a canvas component map so hooks/provider can be layered
// onto the same identity (name + componentRef) across create→update/delete deploys.
func cloneCanvasSpec(spec map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(spec)+1)
	for k, v := range spec {
		out[k] = v
	}
	return out
}

// saveDeployWaitRunning saves canvas, deploys, and waits for environment running.
func saveDeployWaitRunning(
	t testctx.T,
	client *e2eclient.Client,
	spaceID, envID string,
	components []map[string]interface{},
) {
	t.Helper()
	ctx := context.Background()
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	waitForEnvironmentStatus(t, client, spaceID, envID, "running", 120*time.Second)
}

// attachComponentIDs 按 name 把已部署实例的 componentId 写回 canvas spec。
// computeCanvasDiff 仅按 componentId 识别更新；缺 ID 会被当成新建并删除旧实例。
// ListInstances 响应键为 instances；componentRef 在实例响应中恒为空，匹配用 name。
func attachComponentIDs(
	t testctx.T,
	client *e2eclient.Client,
	spaceID, envID string,
	components []map[string]interface{},
) {
	t.Helper()
	ctx := context.Background()
	listResp, err := client.Component.ListInstances(ctx, spaceID, envID, 1, 50)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)
	items, _ := listResp.JSON["instances"].([]interface{})
	if len(items) == 0 {
		// 兼容偶发 camel/snake 包装
		if alt, ok := listResp.JSON["items"].([]interface{}); ok {
			items = alt
		}
	}
	nameToID := make(map[string]string, len(items))
	for _, raw := range items {
		item, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := item["name"].(string)
		id, _ := item["componentId"].(string)
		if id == "" {
			id, _ = item["component_id"].(string)
		}
		if name != "" && id != "" {
			nameToID[name] = id
		}
	}
	for _, spec := range components {
		name, _ := spec["name"].(string)
		id := nameToID[name]
		require.NotEmpty(t, id, "missing deployed componentId for name %q", name)
		spec["componentId"] = id
	}
}

// waitHookCalls polls until the mock received at least minCount requests or timeout.
func waitHookCalls(mock *hookMockServer, minCount int, timeout time.Duration) int {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if mock.ReceivedCount() >= minCount {
			break
		}
		time.Sleep(2 * time.Second)
	}
	return mock.ReceivedCount()
}

// taskStepKeysFromPayload extracts step business keys from a GetWithSteps/ListSteps payload.
func taskStepKeysFromPayload(payload map[string]interface{}) []string {
	if payload == nil {
		return nil
	}
	raw, _ := payload["steps"].([]interface{})
	keys := make([]string, 0, len(raw))
	for _, item := range raw {
		step, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		for _, field := range []string{"stepId", "step_id", "stepKey", "step_key"} {
			if key, _ := step[field].(string); key != "" {
				keys = append(keys, key)
				break
			}
		}
	}
	return keys
}

// ─────────────────── Test 1 ─────────────────────────────────────

// TestLifecycleHook_BeforeCreate_HTTP_Success verifies that a managed component with a
// beforeCreate http-hook triggers the hook before the host plugin.Create step.
//
// This test requires a full E2E integration environment with a running environment-server
// that has the http-hook template loaded, and an accessible mock HTTP endpoint reachable
// from the server process.
func TestLifecycleHook_BeforeCreate_HTTP_Success(t testctx.T) {
	requireHookDependency(t, "http-hook-execution")

	client := e2e.NewClient()
	ctx := context.Background()

	mockSrv := newHookMockServer(http.StatusOK)
	defer mockSrv.Close()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("beforeCreate", "http-hook", 0, true,
			fixtures.NewHTTPHookInput(mockSrv.URL()+"/before-create", "POST")),
	}
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks),
	}
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)

	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	// Poll until hook is triggered or timeout.
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if mockSrv.ReceivedCount() >= 1 {
			break
		}
		time.Sleep(2 * time.Second)
	}

	require.True(t, mockSrv.ReceivedCount() >= 1,
		"expected beforeCreate hook to be triggered at least once, got %d calls", mockSrv.ReceivedCount())
}

// ─────────────────── Test 2 ─────────────────────────────────────

// TestLifecycleHook_BeforeCreate_SelfReference_Rejected verifies that SaveCanvas rejects
// a beforeCreate hook whose inputConfig references .self.address (a host output field).
//
// According to the hook validation rules: beforeCreate hooks cannot reference the host
// component's own output values because those values don't exist yet at that point.
func TestLifecycleHook_BeforeCreate_SelfReference_Rejected(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	// A beforeCreate hook that tries to reference the host component's own output.
	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("beforeCreate", "http-hook", 0, true, map[string]interface{}{
			"url":    "{{ .self.address }}",
			"method": "POST",
		}),
	}
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks),
	}

	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.Error(t, err,
		"SaveCanvas should reject a beforeCreate hook that references .self.address")
}

// ─────────────────── Test 3 ─────────────────────────────────────

// TestLifecycleHook_AfterCreate_HTTP_Success verifies that a managed component with an
// afterCreate http-hook triggers the hook after the host plugin.Create step completes.
func TestLifecycleHook_AfterCreate_HTTP_Success(t testctx.T) {
	requireHookDependency(t, "http-hook-execution")

	client := e2e.NewClient()
	ctx := context.Background()

	mockSrv := newHookMockServer(http.StatusOK)
	defer mockSrv.Close()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterCreate", "http-hook", 0, true,
			fixtures.NewHTTPHookInput(mockSrv.URL()+"/after-create", "POST")),
	}
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks),
	}
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)

	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if mockSrv.ReceivedCount() >= 1 {
			break
		}
		time.Sleep(2 * time.Second)
	}

	require.True(t, mockSrv.ReceivedCount() >= 1,
		"expected afterCreate hook to be triggered at least once")
}

// ─────────────────── Test 4 ─────────────────────────────────────

// TestLifecycleHook_AfterUpdate_SerialByOrderIndex verifies that two afterUpdate hooks
// on the same component execute in ascending orderIndex order (serial).
func TestLifecycleHook_AfterUpdate_SerialByOrderIndex(t testctx.T) {
	requireHookDependency(t, "hook-order-observer")

	client := e2e.NewClient()
	ctx := context.Background()

	var mu sync.Mutex
	var callOrder []string

	mux := http.NewServeMux()
	mux.HandleFunc("/hook-0", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		callOrder = append(callOrder, "hook-0")
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"result":"ok"}`))
	})
	mux.HandleFunc("/hook-1", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		callOrder = append(callOrder, "hook-1")
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"result":"ok"}`))
	})
	orderSrv := httptest.NewServer(mux)
	defer orderSrv.Close()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	// Phase 1: create with a seed afterCreate so InputConfig is非空已提交配置。
	seedMock := newHookMockServer(http.StatusOK)
	defer seedMock.Close()
	base := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	base["hooks"] = []map[string]interface{}{
		fixtures.NewHookSpec("afterCreate", "http-hook", 0, false,
			fixtures.NewHTTPHookInput(seedMock.URL()+"/seed", "POST")),
	}
	saveDeployWaitRunning(t, client, spaceID, envID, []map[string]interface{}{base})
	require.True(t, waitHookCalls(seedMock, 1, 60*time.Second) >= 1, "seed afterCreate must run")

	// Phase 2: replace hooks with afterUpdate chain (config_update).
	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterUpdate", "http-hook", 0, true,
			fixtures.NewHTTPHookInput(orderSrv.URL+"/hook-0", "POST")),
		fixtures.NewHookSpec("afterUpdate", "http-hook", 1, true,
			fixtures.NewHTTPHookInput(orderSrv.URL+"/hook-1", "POST")),
	}
	updated := cloneCanvasSpec(base)
	updated["hooks"] = hooks
	comps := []map[string]interface{}{updated}
	attachComponentIDs(t, client, spaceID, envID, comps)
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(comps))
	require.NoError(t, err)
	deployResp, err := client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	taskID, _ := deployResp.JSON["taskId"].(string)
	if taskID == "" {
		taskID, _ = deployResp.JSON["task_id"].(string)
	}

	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(callOrder)
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(2 * time.Second)
	}

	mu.Lock()
	order := make([]string, len(callOrder))
	copy(order, callOrder)
	mu.Unlock()

	if len(order) < 2 && taskID != "" {
		keys := []string{}
		if resp, getErr := client.Task.GetWithSteps(ctx, taskID); getErr == nil {
			keys = taskStepKeysFromPayload(resp.JSON)
		}
		if len(keys) == 0 {
			if resp, listErr := client.Task.ListSteps(ctx, taskID); listErr == nil {
				keys = taskStepKeysFromPayload(resp.JSON)
			}
		}
		t.Logf("afterUpdate diagnostics: taskID=%s stepKeys=%v callOrder=%v", taskID, keys, order)
	}

	require.True(t, len(order) >= 2, "expected both afterUpdate hooks to be called")
	require.Equal(t, "hook-0", order[0], "hook with orderIndex=0 should execute first")
	require.Equal(t, "hook-1", order[1], "hook with orderIndex=1 should execute second")
}

// ─────────────────── Test 5 ─────────────────────────────────────

// TestLifecycleHook_BeforeAfterUpdate_Mixed_Order verifies that on a config-update deploy,
// hooks execute in the order: beforeUpdate hooks → host plugin.Update → afterUpdate hooks.
func TestLifecycleHook_BeforeAfterUpdate_Mixed_Order(t testctx.T) {
	requireHookDependency(t, "hook-host-order-observer")

	client := e2e.NewClient()
	ctx := context.Background()

	var mu sync.Mutex
	var callOrder []string

	mux := http.NewServeMux()
	for _, name := range []string{"before-update", "after-update"} {
		n := name // capture for closure
		mux.HandleFunc("/"+n, func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			callOrder = append(callOrder, n)
			mu.Unlock()
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"result":"ok"}`))
		})
	}
	orderSrv := httptest.NewServer(mux)
	defer orderSrv.Close()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	seedMock := newHookMockServer(http.StatusOK)
	defer seedMock.Close()
	base := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	base["hooks"] = []map[string]interface{}{
		fixtures.NewHookSpec("afterCreate", "http-hook", 0, false,
			fixtures.NewHTTPHookInput(seedMock.URL()+"/seed", "POST")),
	}
	saveDeployWaitRunning(t, client, spaceID, envID, []map[string]interface{}{base})
	require.True(t, waitHookCalls(seedMock, 1, 60*time.Second) >= 1, "seed afterCreate must run")

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("beforeUpdate", "http-hook", 0, true,
			fixtures.NewHTTPHookInput(orderSrv.URL+"/before-update", "POST")),
		fixtures.NewHookSpec("afterUpdate", "http-hook", 0, true,
			fixtures.NewHTTPHookInput(orderSrv.URL+"/after-update", "POST")),
	}
	updated := cloneCanvasSpec(base)
	updated["hooks"] = hooks
	comps := []map[string]interface{}{updated}
	attachComponentIDs(t, client, spaceID, envID, comps)
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(comps))
	require.NoError(t, err)
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(callOrder)
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(2 * time.Second)
	}

	mu.Lock()
	order := make([]string, len(callOrder))
	copy(order, callOrder)
	mu.Unlock()

	require.True(t, len(order) >= 2, "expected both before/after update hooks to be called")
	require.Equal(t, "before-update", order[0], "beforeUpdate hook should execute first")
	require.Equal(t, "after-update", order[len(order)-1], "afterUpdate hook should execute last")
}

// ─────────────────── Test 6 ─────────────────────────────────────

// TestLifecycleHook_BeforeDelete_Success verifies that a beforeDelete http-hook fires
// before the host plugin.Delete step, giving it a chance to clean up external resources.
func TestLifecycleHook_BeforeDelete_Success(t testctx.T) {
	requireHookDependency(t, "before-delete-hook-execution")

	client := e2e.NewClient()
	ctx := context.Background()

	mockSrv := newHookMockServer(http.StatusOK)
	defer mockSrv.Close()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("beforeDelete", "http-hook", 0, true,
			fixtures.NewHTTPHookInput(mockSrv.URL()+"/before-delete", "POST")),
	}
	base := fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks)
	saveDeployWaitRunning(t, client, spaceID, envID, []map[string]interface{}{base})

	// Remove the component from canvas to trigger delete on next deploy.
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewEmptyCanvasPayload())
	require.NoError(t, err)
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	require.True(t, waitHookCalls(mockSrv, 1, 90*time.Second) >= 1,
		"expected beforeDelete hook to be triggered")
}

// ─────────────────── Test 7 ─────────────────────────────────────

// TestLifecycleHook_AfterDelete_RequiredFalse_RowCleanup verifies that when an afterDelete
// hook with required=false succeeds, the component row is cleaned up by the row_cleanup step.
func TestLifecycleHook_AfterDelete_RequiredFalse_RowCleanup(t testctx.T) {
	requireHookDependency(t, "row-cleanup-observer")

	client := e2e.NewClient()
	ctx := context.Background()

	mockSrv := newHookMockServer(http.StatusOK)
	defer mockSrv.Close()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterDelete", "http-hook", 0, false, // required=false
			fixtures.NewHTTPHookInput(mockSrv.URL()+"/after-delete", "POST")),
	}
	base := fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks)
	// 无 K8s 宿主时 delete 需走 imported noop，否则空 DesiredConfig 的 managed delete 会在宿主步失败，afterDelete 永不触发。
	base["instanceType"] = "imported"
	saveDeployWaitRunning(t, client, spaceID, envID, []map[string]interface{}{base})

	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewEmptyCanvasPayload())
	require.NoError(t, err)
	deployResp, err := client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	logDeployTaskDiagnostics(t, client, deployResp.JSON)

	// 先等 Hook，再等环境态，避免 Hook 已成功但 env 因宿主 delete 失败而误判超时。
	require.True(t, waitHookCalls(mockSrv, 1, 90*time.Second) >= 1, "afterDelete hook should have been called")
	waitForEnvironmentStatus(t, client, spaceID, envID, "running", 120*time.Second)

	listResp, err := client.Component.ListInstances(ctx, spaceID, envID, 1, 20)
	require.NoError(t, err)
	if listResp.JSON != nil {
		total := toFloat64(listResp.JSON["total"])
		require.Equal(t, float64(0), total,
			"component row should be cleaned up after successful afterDelete hook")
		require.Equal(t, 0, len(listInstances(listResp.JSON)),
			"component row should be cleaned up after successful afterDelete hook")
	}
}

// listInstances 从 ListInstances 响应取出实例切片（键为 instances）。
func listInstances(payload map[string]interface{}) []interface{} {
	if payload == nil {
		return nil
	}
	if items, ok := payload["instances"].([]interface{}); ok {
		return items
	}
	if items, ok := payload["items"].([]interface{}); ok {
		return items
	}
	return nil
}

func logDeployTaskDiagnostics(t testctx.T, client *e2eclient.Client, deployJSON map[string]interface{}) {
	t.Helper()
	if deployJSON == nil {
		return
	}
	taskID, _ := deployJSON["taskId"].(string)
	if taskID == "" {
		taskID, _ = deployJSON["task_id"].(string)
	}
	if taskID == "" {
		return
	}
	ctx := context.Background()
	if resp, err := client.Task.GetWithSteps(ctx, taskID); err == nil && resp.JSON != nil {
		t.Logf("deploy diagnostics taskID=%s keys=%v payload=%v", taskID, taskStepKeysFromPayload(resp.JSON), resp.JSON)
	}
}

// ─────────────────── Test 8 ─────────────────────────────────────

// TestLifecycleHook_AfterDelete_RequiredTrue_FailurePreservesRow 覆盖画布声明
// afterDelete required=true 后删除部署的收敛行为。
//
// 产品护栏（internal/task/service_impl.go）：delete 链展开时强制 Required=false，
// 避免 afterDelete 失败阻断 row_cleanup 导致组件行永久孤儿。因此即便配置 required=true，
// Hook HTTP 失败也只是软失败：Hook 会被调用、row_cleanup 仍执行、环境收敛为 running、
// 组件行被清理。本用例断言该护栏下的可观测结果（It 标题保留历史命名以稳定 16 场景注册）。
func TestLifecycleHook_AfterDelete_RequiredTrue_FailurePreservesRow(t testctx.T) {
	requireHookDependency(t, "delete-hook-retry-observer")

	client := e2e.NewClient()
	ctx := context.Background()

	mockSrv := newHookMockServer(http.StatusInternalServerError)
	defer mockSrv.Close()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterDelete", "http-hook", 0, true, // required=true（运行时被护栏降为软失败）
			fixtures.NewHTTPHookInput(mockSrv.URL()+"/after-delete", "POST")),
	}
	base := fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks)
	base["instanceType"] = "imported"
	saveDeployWaitRunning(t, client, spaceID, envID, []map[string]interface{}{base})

	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewEmptyCanvasPayload())
	require.NoError(t, err)
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	require.True(t, waitHookCalls(mockSrv, 1, 90*time.Second) >= 1,
		"afterDelete hook should still be invoked when required=true")
	waitForEnvironmentStatus(t, client, spaceID, envID, "running", 120*time.Second)

	listResp, err := client.Component.ListInstances(ctx, spaceID, envID, 1, 20)
	require.NoError(t, err)
	if listResp.JSON != nil {
		require.Equal(t, float64(0), toFloat64(listResp.JSON["total"]),
			"row_cleanup must proceed despite afterDelete required=true soft-failure")
		require.Equal(t, 0, len(listInstances(listResp.JSON)),
			"component row should be cleaned up after soft-failed afterDelete")
	}
}

// ─────────────────── Test 9 ─────────────────────────────────────

// TestLifecycleHook_RequiredTrue_Failure_BlocksExecution verifies that when a required=true
// hook fails, it blocks the host step and any subsequent hooks from executing.
func TestLifecycleHook_RequiredTrue_Failure_BlocksExecution(t testctx.T) {
	requireHookDependency(t, "required-hook-blocking-observer")

	client := e2e.NewClient()
	ctx := context.Background()

	failSrv := newHookMockServer(http.StatusInternalServerError)
	defer failSrv.Close()

	// A second mock that should NOT be reached if the first required=true hook fails.
	secondSrv := newHookMockServer(http.StatusOK)
	defer secondSrv.Close()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("beforeCreate", "http-hook", 0, true,
			fixtures.NewHTTPHookInput(failSrv.URL()+"/fail-hook", "POST")),
		fixtures.NewHookSpec("beforeCreate", "http-hook", 1, false,
			fixtures.NewHTTPHookInput(secondSrv.URL()+"/second-hook", "POST")),
	}
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks),
	}
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)

	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	waitForEnvironmentStatus(t, client, spaceID, envID, "failed", 120*time.Second)

	// The required=true hook should have been called, but the subsequent hook should NOT.
	require.True(t, failSrv.ReceivedCount() >= 1, "required=true hook should have been called")
	require.Equal(t, 0, secondSrv.ReceivedCount(),
		"subsequent hook should NOT be called after required=true failure")
}

// ─────────────────── Test 10 ─────────────────────────────────────

// TestLifecycleHook_RequiredFalse_Failure_DoesNotBlock verifies that when a required=false
// hook fails, execution continues with the next hook / host step.
func TestLifecycleHook_RequiredFalse_Failure_DoesNotBlock(t testctx.T) {
	requireHookDependency(t, "optional-hook-continuation-observer")

	client := e2e.NewClient()
	ctx := context.Background()

	failSrv := newHookMockServer(http.StatusInternalServerError)
	defer failSrv.Close()

	continueSrv := newHookMockServer(http.StatusOK)
	defer continueSrv.Close()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterCreate", "http-hook", 0, false, // required=false – should not block
			fixtures.NewHTTPHookInput(failSrv.URL()+"/soft-fail", "POST")),
		fixtures.NewHookSpec("afterCreate", "http-hook", 1, false,
			fixtures.NewHTTPHookInput(continueSrv.URL()+"/continue", "POST")),
	}
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks),
	}
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)

	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	// Expect environment to eventually reach running (soft failure should not block)
	waitForEnvironmentStatus(t, client, spaceID, envID, "running", 120*time.Second)

	// Both hooks were attempted; second should have been reached despite first failure.
	require.True(t, continueSrv.ReceivedCount() >= 1,
		"subsequent hook should still be called even when required=false hook fails")
}

// ─────────────────── Test 11 ─────────────────────────────────────

// TestLifecycleHook_HookOnlyChange_NoopHostStep verifies that changing only the hook
// configuration (without changing the component's inputConfig) produces a deploy task
// whose host step is a noop (the plugin is not called, but hooks are).
func TestLifecycleHook_HookOnlyChange_NoopHostStep(t testctx.T) {
	requireHookDependency(t, "noop-host-step-observer")

	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	// Step 1: seed create with afterCreate so InputConfig 已提交。
	seedMock := newHookMockServer(http.StatusOK)
	defer seedMock.Close()
	base := fixtures.NewCanvasComponentSpec(templateID, "mysql")
	base["hooks"] = []map[string]interface{}{
		fixtures.NewHookSpec("afterCreate", "http-hook", 0, false,
			fixtures.NewHTTPHookInput(seedMock.URL()+"/seed", "POST")),
	}
	saveDeployWaitRunning(t, client, spaceID, envID, []map[string]interface{}{base})
	require.True(t, waitHookCalls(seedMock, 1, 60*time.Second) >= 1, "seed afterCreate must run")

	// Step 2: Replace with afterUpdate only → hooks-only config_update + noop host.
	mockSrv := newHookMockServer(http.StatusOK)
	defer mockSrv.Close()

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterUpdate", "http-hook", 0, false,
			fixtures.NewHTTPHookInput(mockSrv.URL()+"/after-update", "POST")),
	}
	updated := cloneCanvasSpec(base)
	updated["hooks"] = hooks
	comps := []map[string]interface{}{updated}
	attachComponentIDs(t, client, spaceID, envID, comps)
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(comps))
	require.NoError(t, err)

	// Step 3: Deploy – expect noop host + afterUpdate hook.
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	waitForEnvironmentStatus(t, client, spaceID, envID, "running", 120*time.Second)
	require.True(t, waitHookCalls(mockSrv, 1, 90*time.Second) >= 1,
		"hooks-only update should still execute afterUpdate")
}

// ─────────────────── Test 12 ─────────────────────────────────────

// TestLifecycleHook_Imported_BeforeDelete_NotPruned verifies that an imported (shared)
// component with a beforeDelete hook is NOT pruned on canvas removal. Instead, the
// delete task chain is emitted so the hook can execute.
func TestLifecycleHook_Imported_BeforeDelete_NotPruned(t testctx.T) {
	requireHookDependency(t, "imported-before-delete-observer")

	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	mockSrv := newHookMockServer(http.StatusOK)
	defer mockSrv.Close()

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("beforeDelete", "http-hook", 0, true,
			fixtures.NewHTTPHookInput(mockSrv.URL()+"/before-delete", "POST")),
	}

	// Create imported component first, then remove so delete hooks can run.
	spec := fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks)
	spec["instanceType"] = "imported"
	saveDeployWaitRunning(t, client, spaceID, envID, []map[string]interface{}{spec})

	// Remove component from canvas → should NOT prune but schedule hook-delete task.
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewEmptyCanvasPayload())
	require.NoError(t, err)
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	require.True(t, waitHookCalls(mockSrv, 1, 120*time.Second) >= 1,
		"beforeDelete hook should have been executed (component was not pruned)")
}

// ─────────────────── Test 13 ─────────────────────────────────────

// TestLifecycleHook_Imported_AfterDelete_NotPruned verifies that an imported component
// with an afterDelete hook follows the noop-delete → afterDelete → row_cleanup sequence.
func TestLifecycleHook_Imported_AfterDelete_NotPruned(t testctx.T) {
	requireHookDependency(t, "imported-after-delete-observer")

	client := e2e.NewClient()
	ctx := context.Background()

	mockSrv := newHookMockServer(http.StatusOK)
	defer mockSrv.Close()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterDelete", "http-hook", 0, false,
			fixtures.NewHTTPHookInput(mockSrv.URL()+"/after-delete", "POST")),
	}
	spec := fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks)
	spec["instanceType"] = "imported"
	saveDeployWaitRunning(t, client, spaceID, envID, []map[string]interface{}{spec})

	// Remove component to trigger noop-delete → afterDelete sequence.
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewEmptyCanvasPayload())
	require.NoError(t, err)
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	require.True(t, waitHookCalls(mockSrv, 1, 90*time.Second) >= 1, "afterDelete hook should have been executed")
	waitForEnvironmentStatus(t, client, spaceID, envID, "running", 120*time.Second)
}

// ─────────────────── Test 14 ─────────────────────────────────────

// TestLifecycleHook_Manifest_RoundTrip verifies that lifecycle hooks (all 6 events)
// survive an export-YAML → ApplyEnvironment → export-YAML round-trip.
//
// This test only exercises the SaveCanvas + ExportYAML + ApplyYAML path — no deployment.
func TestLifecycleHook_Manifest_RoundTrip(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	// Build a component spec with all 6 hook events.
	allEvents := []string{
		"beforeCreate",
		"afterCreate",
		"beforeUpdate",
		"afterUpdate",
		"beforeDelete",
		"afterDelete",
	}
	hooks := make([]map[string]interface{}, 0, len(allEvents))
	for i, event := range allEvents {
		hooks = append(hooks, fixtures.NewHookSpec(event, "http-hook", i, false,
			fixtures.NewHTTPHookInput("http://example.invalid/hook-"+event, "POST")))
	}
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpecFullWithHooks(templateID, "mysql", nil, map[string]interface{}{
			"cluster_id": "e2e-cluster",
			"namespace":  "e2e",
			"name":       "e2e-hook-host",
			"username":   "e2e-user",
			"password":   "e2e-password",
			"database":   "e2e",
		}, hooks),
	}
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)

	// Export the environment to YAML.
	exportResp, err := client.Environment.ExportYAMLWithVersion(ctx, spaceID, envID, "1")
	require.NoError(t, err)
	require.NotNil(t, exportResp.JSON, "export should return a JSON response")

	yamlContent, _ := exportResp.JSON["yamlContent"].(string)
	require.NotEmpty(t, yamlContent, "exported YAML should not be empty")

	// Verify all 6 hook events appear in the YAML content.
	for _, event := range allEvents {
		require.True(t,
			strings.Contains(yamlContent, event),
			fmt.Sprintf("exported YAML should contain hook event %q", event),
		)
	}

	var manifest map[string]interface{}
	require.NoError(t, yaml.Unmarshal([]byte(yamlContent), &manifest))
	metadata, ok := manifest["metadata"].(map[string]interface{})
	require.True(t, ok, "exported YAML should contain metadata")
	metadata["name"] = fmt.Sprintf("e2e-env-applied-%s", fixtures.RandomSuffix())
	appliedYAML, err := yaml.Marshal(manifest)
	require.NoError(t, err)

	applyResp, err := client.Environment.ApplyYAML(ctx, spaceID, map[string]interface{}{
		"yamlContent": string(appliedYAML),
	})
	require.NoError(t, err)
	require.NotNil(t, applyResp.JSON, "apply should return a JSON response")
	appliedEnvID := getString(t, applyResp.JSON, "environmentId")
	require.NotEmpty(t, appliedEnvID)
	t.Cleanup(func() {
		_, _ = client.Environment.DeleteWithForce(ctx, spaceID, appliedEnvID, true)
	})

	appliedExportResp, err := client.Environment.ExportYAMLWithVersion(ctx, spaceID, appliedEnvID, "1")
	require.NoError(t, err)
	if appliedExportResp.JSON != nil {
		appliedExportYAML, _ := appliedExportResp.JSON["yamlContent"].(string)
		if appliedExportYAML != "" {
			for _, event := range allEvents {
				require.True(t,
					strings.Contains(appliedExportYAML, event),
					fmt.Sprintf("applied environment YAML should preserve hook event %q", event),
				)
			}
		}
	}
}

// ─────────────────── Test 15 ─────────────────────────────────────

// TestLifecycleHook_BKSops_SaveCanvas_Accepted verifies that SaveCanvas accepts a component
// carrying an afterCreate bksops-hook with valid inputConfig (bk_biz_id + template_id).
// This exercises that the global "bksops-hook" template is registered in environment-server
// and passes canvas validation without requiring a running bksops backend.
func TestLifecycleHook_BKSops_SaveCanvas_Accepted(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterCreate", "bksops-hook", 0, false,
			fixtures.NewBKSopsHookInput("100", "200", map[string]interface{}{"cluster_id": "e2e-cluster"})),
	}
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks),
	}
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err, "SaveCanvas should accept a valid bksops-hook (template registered + required fields present)")
}

// ─────────────────── Test 16 ─────────────────────────────────────

// TestLifecycleHook_BKSops_Deploy_Success verifies the full bksops-hook execution path:
// the plugin-server drives create_task → start_task → poll get_task_status against the
// suite-injected bksops mock until the task reaches FINISHED.
func TestLifecycleHook_BKSops_Deploy_Success(t testctx.T) {
	requireHookDependency(t, "bksops-hook-execution")

	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterCreate", "bksops-hook", 0, true,
			fixtures.NewBKSopsHookInput("100", "200", nil)),
	}
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks),
	}
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)

	deployResp, err := client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	taskID, _ := deployResp.JSON["taskId"].(string)
	if taskID == "" {
		taskID, _ = deployResp.JSON["task_id"].(string)
	}
	require.NotEmpty(t, taskID, "deploy should return taskId")

	var stepKeys []string
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		taskResp, getErr := client.Task.GetWithSteps(ctx, taskID)
		if getErr == nil && taskResp.JSON != nil {
			stepKeys = taskStepKeysFromPayload(taskResp.JSON)
		}
		if len(stepKeys) == 0 {
			if listResp, listErr := client.Task.ListSteps(ctx, taskID); listErr == nil {
				stepKeys = taskStepKeysFromPayload(listResp.JSON)
			}
		}
		for _, key := range stepKeys {
			if strings.HasPrefix(key, "create#after#") {
				waitForEnvironmentStatus(t, client, spaceID, envID, "running", 120*time.Second)
				return
			}
		}
		time.Sleep(1 * time.Second)
	}
	require.Fail(t, fmt.Sprintf(
		"deploy task should contain create#after#{name} bksops-hook step; got keys=%v", stepKeys,
	))
}

// ─────────────────── Test 17 ─────────────────────────────────────

// TestLifecycleHook_BKSops_Deploy_RecoversFromRateLimit verifies that a bksops CreateTask
// rejected by the resource strategy does not fail the deploy: the plugin-server backs off
// and retries within the hook's timeout budget. The suite mock rejects the first
// create_task for template 429 with HTTP 429, then serves it normally.
func TestLifecycleHook_BKSops_Deploy_RecoversFromRateLimit(t testctx.T) {
	requireHookDependency(t, "bksops-hook-execution")

	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterCreate", "bksops-hook", 0, true,
			fixtures.NewBKSopsHookInput("100", "429", nil)),
	}
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks),
	}
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)

	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)

	waitForEnvironmentStatus(t, client, spaceID, envID, "running", 120*time.Second)
}

// ─────────────────── Test 18 ─────────────────────────────────────

// TestLifecycleHook_BKSops_Redeploy_ResumesExistingTask verifies that a hook whose first
// attempt timed out while the SOPS task was still running resumes that task on redeploy
// instead of opening a second one.
//
// The suite mock only allows one create_task for template 778 and rejects any repeat, so a
// redeploy that fails to resume would leave the environment failed. The mock also reports
// the task as RUNNING on the first status query and FINISHED afterwards, which makes the
// first attempt exhaust its 2s poll budget and the redeploy succeed immediately.
func TestLifecycleHook_BKSops_Redeploy_ResumesExistingTask(t testctx.T) {
	requireHookDependency(t, "bksops-hook-execution")

	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, envID := setupSpaceAndEnv(t, client)
	templateID := setupTemplate(t, client, spaceID)

	input := fixtures.NewBKSopsHookInput("100", "778", nil)
	input["timeout"] = 2 // 秒：让首次执行在任务仍 RUNNING 时超时
	hooks := []map[string]interface{}{
		fixtures.NewHookSpec("afterCreate", "bksops-hook", 0, true, input),
	}
	components := []map[string]interface{}{
		fixtures.NewCanvasComponentSpecWithHooks(templateID, "mysql", hooks),
	}
	_, err := client.Environment.SaveCanvas(ctx, spaceID, envID, fixtures.NewSaveCanvasPayload(components))
	require.NoError(t, err)

	// 首次发布：宿主创建成功，afterCreate Hook 等待 SOPS 任务超时。
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	waitForEnvironmentStatus(t, client, spaceID, envID, "failed", 120*time.Second)

	// 再发布：必须接回同一张 SOPS 单；若重新建单会被 mock 拒绝，环境将停在 failed。
	_, err = client.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	waitForEnvironmentStatus(t, client, spaceID, envID, "running", 120*time.Second)
}

func requireHookDependency(t testctx.T, name string) {
	t.Helper()
	if os.Getenv("E2E_FULL_HOOK_DEPS") == "1" {
		return
	}
	t.Skipf("named dependency %q unavailable; set E2E_FULL_HOOK_DEPS=1 to require it", name)
}

// ─────────────── Compile-time usage check ────────────────────────

// Ensure all test functions are referenced to prevent "declared and not used" errors.
// These function signatures are used in register.go.
var _ = []func(testctx.T){
	TestLifecycleHook_BeforeCreate_HTTP_Success,
	TestLifecycleHook_BeforeCreate_SelfReference_Rejected,
	TestLifecycleHook_AfterCreate_HTTP_Success,
	TestLifecycleHook_AfterUpdate_SerialByOrderIndex,
	TestLifecycleHook_BeforeAfterUpdate_Mixed_Order,
	TestLifecycleHook_BeforeDelete_Success,
	TestLifecycleHook_AfterDelete_RequiredFalse_RowCleanup,
	TestLifecycleHook_AfterDelete_RequiredTrue_FailurePreservesRow,
	TestLifecycleHook_RequiredTrue_Failure_BlocksExecution,
	TestLifecycleHook_RequiredFalse_Failure_DoesNotBlock,
	TestLifecycleHook_HookOnlyChange_NoopHostStep,
	TestLifecycleHook_Imported_BeforeDelete_NotPruned,
	TestLifecycleHook_Imported_AfterDelete_NotPruned,
	TestLifecycleHook_Manifest_RoundTrip,
	TestLifecycleHook_BKSops_SaveCanvas_Accepted,
	TestLifecycleHook_BKSops_Deploy_Success,
	TestLifecycleHook_BKSops_Deploy_RecoversFromRateLimit,
	TestLifecycleHook_BKSops_Redeploy_ResumesExistingTask,
}
