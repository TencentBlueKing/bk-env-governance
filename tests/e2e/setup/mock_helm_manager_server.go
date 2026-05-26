// Package setup 提供 E2E 测试的环境启动/清理工具。
package setup

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"
)

var (
	currentMockHelmServerMu sync.RWMutex
	currentMockHelmServer   *MockHelmManagerServer
)

// MockHelmManagerServer 模拟 BCS Helm Manager API 的 HTTP 服务器，用于 E2E 测试。
// 所有 Release 操作在内存中完成，无需真实 BCS 集群。
// 支持状态转换控制，可模拟异步轮询场景（progressing -> deployed）。
type MockHelmManagerServer struct {
	Server *httptest.Server

	mu                 sync.RWMutex
	releases           map[string]*mockRelease  // key: "namespace/name"
	statusOverride     map[string]string        // name → status override (e.g. "pending-install")
	statusDelay        map[string]time.Duration // name → duration to stay pending before deployed
	getDetailCallCount map[string]int           // name → GET detail call count
	dockerReachable    bool
}

type mockRelease struct {
	namespace    string
	name         string
	revision     int64
	chart        string
	chartVersion string
	appVersion   string
	repo         string
	values       []string
	description  string
	notes        string
	status       string
	message      string
	createdAt    time.Time
	updatedAt    time.Time
}

// NewMockHelmManagerServer 创建并启动一个 Mock Helm Manager HTTP 服务器。
func NewMockHelmManagerServer() *MockHelmManagerServer {
	return newMockHelmManagerServer(false)
}

// NewCurrentMockHelmManagerServer 创建 mock server 并注册为当前 E2E 服务器。
func NewCurrentMockHelmManagerServer() *MockHelmManagerServer {
	return newMockHelmManagerServer(true)
}

func newMockHelmManagerServer(registerAsCurrent bool) *MockHelmManagerServer {
	m := &MockHelmManagerServer{
		releases:           make(map[string]*mockRelease),
		statusOverride:     make(map[string]string),
		statusDelay:        make(map[string]time.Duration),
		getDetailCallCount: make(map[string]int),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", m.handleRequest)

	// 使用 NewUnstartedServer + 自定义 Listener 监听 0.0.0.0，
	// 以便 Docker 容器可通过 host.docker.internal 访问。
	srv := httptest.NewUnstartedServer(mux)
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		m.Server = httptest.NewServer(mux)
		return m
	}
	srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	m.Server = srv
	m.dockerReachable = true

	if registerAsCurrent {
		currentMockHelmServerMu.Lock()
		currentMockHelmServer = m
		currentMockHelmServerMu.Unlock()
	}

	return m
}

// CurrentMockHelmManagerServer returns the currently active E2E Mock Helm Manager server.
func CurrentMockHelmManagerServer() *MockHelmManagerServer {
	currentMockHelmServerMu.RLock()
	defer currentMockHelmServerMu.RUnlock()
	return currentMockHelmServer
}

// URL 返回 mock server 的 base URL，供写入 platform-plugin 配置。
func (m *MockHelmManagerServer) URL() string {
	return m.Server.URL
}

// DockerReachable reports whether the server successfully bound to 0.0.0.0.
func (m *MockHelmManagerServer) DockerReachable() bool {
	return m.dockerReachable
}

// Close 关闭 mock server。
func (m *MockHelmManagerServer) Close() {
	m.Server.Close()

	currentMockHelmServerMu.Lock()
	if currentMockHelmServer == m {
		currentMockHelmServer = nil
	}
	currentMockHelmServerMu.Unlock()
}

// SetStatusOverride 设置指定 release 的状态覆盖（如 "pending-install"）。
// 传空字符串清除覆盖，之后 GET 返回真实状态 "deployed"。
func (m *MockHelmManagerServer) SetStatusOverride(releaseName, status string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if status == "" {
		delete(m.statusOverride, releaseName)
		return
	}
	m.statusOverride[releaseName] = status
}

// SetStatusDelay 设置指定 release 在 pending 状态停留的时间。
// 到期后 GET 返回 "deployed"。非正数清除延迟。
func (m *MockHelmManagerServer) SetStatusDelay(releaseName string, delay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if delay <= 0 {
		delete(m.statusDelay, releaseName)
		return
	}
	m.statusDelay[releaseName] = delay
}

// GetDetailCallCount 返回指定 release 的 GET detail 调用次数。
func (m *MockHelmManagerServer) GetDetailCallCount(releaseName string) int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.getDetailCallCount[releaseName]
}

// ReleaseExists 检查指定 release 是否存在。
func (m *MockHelmManagerServer) ReleaseExists(namespace, name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.releases[releaseKey(namespace, name)]
	return ok
}

func releaseKey(namespace, name string) string {
	return namespace + "/" + name
}

// handleRequest 统一处理所有 Helm Manager API 请求
// URL 格式: /bcsapi/v4/helmmanager/v1/projects/{project}/clusters/{cluster}/namespaces/{ns}/releases/{name}[/status]
func (m *MockHelmManagerServer) handleRequest(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	parts := splitHelmPath(path)

	// 需要至少 12 段
	if len(parts) < 12 ||
		parts[4] != "projects" ||
		parts[6] != "clusters" ||
		parts[8] != "namespaces" ||
		parts[10] != "releases" {
		writeHelmError(w, http.StatusBadRequest, "invalid path")
		return
	}

	namespace := parts[9]
	name := parts[11]
	isStatus := len(parts) > 12 && parts[12] == "status"

	switch {
	case r.Method == http.MethodPut && !isStatus:
		m.handleUpgrade(w, r, namespace, name)
	case r.Method == http.MethodDelete && !isStatus:
		m.handleUninstall(w, r, namespace, name)
	case r.Method == http.MethodGet && !isStatus:
		m.handleGetDetail(w, r, namespace, name)
	case r.Method == http.MethodGet && isStatus:
		m.handleGetStatus(w, r, namespace, name)
	default:
		writeHelmError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (m *MockHelmManagerServer) handleUpgrade(w http.ResponseWriter, r *http.Request, namespace, name string) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeHelmError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	key := releaseKey(namespace, name)

	m.mu.Lock()
	defer m.mu.Unlock()

	rev := int64(1)
	if existing, ok := m.releases[key]; ok {
		rev = existing.revision + 1
	}

	m.releases[key] = &mockRelease{
		namespace:    namespace,
		name:         name,
		revision:     rev,
		chart:        helmStr(body, "chart"),
		chartVersion: helmStr(body, "version"),
		repo:         helmStr(body, "repository"),
		values:       helmStrSlice(body, "values"),
		status:       "deployed",
		createdAt:    time.Now(),
		updatedAt:    time.Now(),
	}

	writeHelmSuccess(w, nil)
}

func (m *MockHelmManagerServer) handleUninstall(w http.ResponseWriter, _ *http.Request, namespace, name string) {
	key := releaseKey(namespace, name)

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.releases[key]; !ok {
		writeHelmError(w, http.StatusNotFound, fmt.Sprintf("release %s/%s not found", namespace, name))
		return
	}

	delete(m.releases, key)
	writeHelmSuccess(w, nil)
}

func (m *MockHelmManagerServer) handleGetDetail(w http.ResponseWriter, _ *http.Request, namespace, name string) {
	key := releaseKey(namespace, name)

	m.mu.Lock()
	release, ok := m.releases[key]
	if ok {
		m.getDetailCallCount[name]++
	}
	override := m.statusOverride[name]
	delay := m.statusDelay[name]
	m.mu.Unlock()

	if !ok {
		writeHelmError(w, http.StatusNotFound, fmt.Sprintf("release %s/%s not found", namespace, name))
		return
	}

	status := release.status
	if override != "" {
		status = override
	} else if delay > 0 && time.Since(release.updatedAt) < delay {
		status = "pending-install"
	}

	writeHelmSuccess(w, map[string]any{
		"name":         release.name,
		"namespace":    release.namespace,
		"revision":     release.revision,
		"status":       status,
		"chart":        release.chart,
		"chartVersion": release.chartVersion,
		"appVersion":   release.appVersion,
		"repo":         release.repo,
		"description":  release.description,
		"notes":        release.notes,
		"updateTime":   release.updatedAt.Format(time.RFC3339),
		"message":      release.message,
	})
}

func (m *MockHelmManagerServer) handleGetStatus(w http.ResponseWriter, _ *http.Request, namespace, name string) {
	key := releaseKey(namespace, name)

	m.mu.RLock()
	release, ok := m.releases[key]
	m.mu.RUnlock()

	if !ok {
		writeHelmError(w, http.StatusNotFound, fmt.Sprintf("release %s/%s not found", namespace, name))
		return
	}

	writeHelmSuccess(w, map[string]any{
		"status":  release.status,
		"message": release.message,
	})
}

func writeHelmSuccess(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"code":      0,
		"message":   "OK",
		"result":    true,
		"data":      data,
		"requestID": "mock-request-id",
	})
}

func writeHelmError(w http.ResponseWriter, statusCode int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(map[string]any{
		"code":      statusCode,
		"message":   message,
		"result":    false,
		"requestID": "mock-request-id",
	})
}

func helmStr(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func helmStrSlice(m map[string]any, key string) []string {
	v, ok := m[key].([]interface{})
	if !ok {
		return nil
	}
	result := make([]string, 0, len(v))
	for _, item := range v {
		if s, ok := item.(string); ok {
			result = append(result, s)
		}
	}
	return result
}

func splitHelmPath(path string) []string {
	var parts []string
	for _, p := range strings.Split(path, "/") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}
