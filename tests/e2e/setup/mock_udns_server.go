// Package setup 提供 E2E 用 Mock UDNS HTTP 服务：query/add/mod/del_domain + 内存状态机。
package setup

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	currentMockUDNSServerMu sync.RWMutex
	currentMockUDNSServer   *MockUDNSServer
)

// MockUDNSDomainRecord 表示 mock 侧一条域名记录（对齐 UDNS DomainRecord 关键字段）。
type MockUDNSDomainRecord struct {
	ID               string                 `json:"id"`
	Name             string                 `json:"name"`
	Owner            string                 `json:"owner"`
	Operator         string                 `json:"operator"`
	UTTL             int                    `json:"uTTL"`
	Description      string                 `json:"description"`
	Config           []MockUDNSDomainConfig `json:"config"`
	BusinessName     string                 `json:"business_name"`
	BusinessGroup    string                 `json:"business_group"`
	BelongProduction string                 `json:"belong_production"`
	Environment      string                 `json:"environment"`
}

// MockUDNSDomainConfig 解析配置项。
type MockUDNSDomainConfig struct {
	Content string `json:"content"`
	Route   string `json:"route"`
	UType   int    `json:"uType"`
}

// MockUDNSServer mocks the UDNS OpenAPI used by E2E tests.
type MockUDNSServer struct {
	Server *httptest.Server

	mu               sync.RWMutex
	domains          map[string][]MockUDNSDomainRecord // name → records（支持同名多条）
	nextID           atomic.Int64
	delDomainCalls   atomic.Int64
	dockerReachable  bool
	lastAuthRejected atomic.Bool
}

// NewMockUDNSServer 创建监听 0.0.0.0:0 的 Mock UDNS 服务。
func NewMockUDNSServer() *MockUDNSServer {
	return newMockUDNSServer(false)
}

// NewCurrentMockUDNSServer 创建并注册为当前 E2E 工作流的 Mock UDNS。
func NewCurrentMockUDNSServer() *MockUDNSServer {
	return newMockUDNSServer(true)
}

func newMockUDNSServer(registerAsCurrent bool) *MockUDNSServer {
	m := &MockUDNSServer{
		domains: make(map[string][]MockUDNSDomainRecord),
	}
	m.nextID.Store(1000)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /openapi/v1/query_domain", m.withHMACAuth(m.handleQueryDomain))
	mux.HandleFunc("POST /openapi/v1/add_domain", m.withHMACAuth(m.handleAddDomain))
	mux.HandleFunc("POST /openapi/v1/mod_domain", m.withHMACAuth(m.handleModDomain))
	mux.HandleFunc("POST /openapi/v1/del_domain", m.withHMACAuth(m.handleDelDomain))

	ln, err := listenAllInterfaces()
	if err != nil {
		m.Server = httptest.NewServer(mux)
		if registerAsCurrent {
			currentMockUDNSServerMu.Lock()
			currentMockUDNSServer = m
			currentMockUDNSServerMu.Unlock()
		}
		return m
	}

	srv := &httptest.Server{
		Listener: ln,
		Config:   &http.Server{Handler: mux},
	}
	srv.Start()
	m.Server = srv
	m.dockerReachable = true

	if registerAsCurrent {
		currentMockUDNSServerMu.Lock()
		currentMockUDNSServer = m
		currentMockUDNSServerMu.Unlock()
	}
	return m
}

// CurrentMockUDNSServer 返回当前 E2E 活跃的 Mock UDNS（若有）。
func CurrentMockUDNSServer() *MockUDNSServer {
	currentMockUDNSServerMu.RLock()
	defer currentMockUDNSServerMu.RUnlock()
	return currentMockUDNSServer
}

// URL 返回主机侧可拨号的 loopback base URL。
func (m *MockUDNSServer) URL() string {
	return loopbackURL(m.Server.URL)
}

// DockerReachable 报告是否成功绑定 0.0.0.0。
func (m *MockUDNSServer) DockerReachable() bool {
	return m.dockerReachable
}

// Close 关闭 mock 服务。
func (m *MockUDNSServer) Close() {
	if m.Server != nil {
		m.Server.Close()
	}
	currentMockUDNSServerMu.Lock()
	if currentMockUDNSServer == m {
		currentMockUDNSServer = nil
	}
	currentMockUDNSServerMu.Unlock()
}

// SeedDomain 预置一条域名记录（可多次调用同一 name 以模拟同名多条）。
func (m *MockUDNSServer) SeedDomain(rec MockUDNSDomainRecord) {
	m.mu.Lock()
	defer m.mu.Unlock()

	name := ensureUDNSTrailingDot(rec.Name)
	rec.Name = name
	if rec.ID == "" {
		rec.ID = fmt.Sprintf("udns-%d", m.nextID.Add(1))
	}
	m.domains[name] = append(m.domains[name], rec)
}

// SeedEmptyDomain 预置无解析记录（config 为空）的域名，覆盖 AC-008。
func (m *MockUDNSServer) SeedEmptyDomain(name string) {
	m.SeedDomain(MockUDNSDomainRecord{
		Name:   name,
		Owner:  "e2e-owner",
		UTTL:   600,
		Config: []MockUDNSDomainConfig{},
	})
}

// DomainExists 判断域名在 mock 侧是否仍存在。
func (m *MockUDNSServer) DomainExists(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	recs := m.domains[ensureUDNSTrailingDot(name)]
	return len(recs) > 0
}

// DomainConfigContents 返回域名首条记录的全部解析内容（config[].content）。
// 用于断言平台模板引擎已在组件动作执行前把 {{ .clb.vip }} 渲染成真实地址。
func (m *MockUDNSServer) DomainConfigContents(name string) []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	recs := m.domains[ensureUDNSTrailingDot(name)]
	if len(recs) == 0 {
		return nil
	}
	contents := make([]string, 0, len(recs[0].Config))
	for _, cfg := range recs[0].Config {
		contents = append(contents, cfg.Content)
	}
	return contents
}

// DelDomainCallCount 返回 del_domain 被调用次数（用于断言 imported 删除不解绑外部）。
func (m *MockUDNSServer) DelDomainCallCount() int {
	return int(m.delDomainCalls.Load())
}

// ResetDelDomainCallCount 清零删除计数。
func (m *MockUDNSServer) ResetDelDomainCallCount() {
	m.delDomainCalls.Store(0)
}

func (m *MockUDNSServer) withHMACAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		digest := r.Header.Get("Digest")
		date := r.Header.Get("Date")
		if !strings.HasPrefix(auth, "hmac username=") ||
			!strings.HasPrefix(digest, "SHA-256=") ||
			strings.TrimSpace(date) == "" {
			m.lastAuthRejected.Store(true)
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 401,
				"msg":  "missing or invalid HMAC auth headers",
				"data": nil,
			})
			return
		}
		next(w, r)
	}
}

func (m *MockUDNSServer) handleQueryDomain(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name []string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeUDNSResp(w, 1, nil, "invalid JSON")
		return
	}

	m.mu.RLock()
	data := make([]MockUDNSDomainRecord, 0)
	for _, name := range req.Name {
		name = ensureUDNSTrailingDot(name)
		data = append(data, m.domains[name]...)
	}
	m.mu.RUnlock()

	writeUDNSResp(w, 0, map[string]any{
		"count":  len(data),
		"data":   data,
		"offset": 0,
		"limit":  100,
	}, "")
}

func (m *MockUDNSServer) handleAddDomain(w http.ResponseWriter, r *http.Request) {
	var reqs []MockUDNSDomainRecord
	if err := json.NewDecoder(r.Body).Decode(&reqs); err != nil {
		writeUDNSResp(w, 1, nil, "invalid JSON")
		return
	}

	results := make(map[string]map[string]any, len(reqs))
	m.mu.Lock()
	for _, req := range reqs {
		name := ensureUDNSTrailingDot(req.Name)
		req.Name = name
		if req.ID == "" {
			req.ID = fmt.Sprintf("udns-%d", m.nextID.Add(1))
		}
		m.domains[name] = []MockUDNSDomainRecord{req}
		results[name] = map[string]any{"Message": "ok", "Success": true}
	}
	m.mu.Unlock()

	writeUDNSResp(w, 0, results, "")
}

func (m *MockUDNSServer) handleModDomain(w http.ResponseWriter, r *http.Request) {
	var reqs []MockUDNSDomainRecord
	if err := json.NewDecoder(r.Body).Decode(&reqs); err != nil {
		writeUDNSResp(w, 1, nil, "invalid JSON")
		return
	}

	results := make(map[string]map[string]any, len(reqs))
	m.mu.Lock()
	for _, req := range reqs {
		name := ensureUDNSTrailingDot(req.Name)
		req.Name = name
		existing := m.domains[name]
		if len(existing) == 0 {
			results[name] = map[string]any{"Message": "not found", "Success": false}
			continue
		}
		if req.ID == "" {
			req.ID = existing[0].ID
		}
		m.domains[name] = []MockUDNSDomainRecord{req}
		results[name] = map[string]any{"Message": "ok", "Success": true}
	}
	m.mu.Unlock()

	writeUDNSResp(w, 0, results, "")
}

func (m *MockUDNSServer) handleDelDomain(w http.ResponseWriter, r *http.Request) {
	m.delDomainCalls.Add(1)

	var req struct {
		Name   []string `json:"name"`
		Reason string   `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeUDNSResp(w, 1, nil, "invalid JSON")
		return
	}

	results := make(map[string]map[string]any, len(req.Name))
	m.mu.Lock()
	for _, name := range req.Name {
		name = ensureUDNSTrailingDot(name)
		delete(m.domains, name)
		results[name] = map[string]any{"Message": "ok", "Success": true}
	}
	m.mu.Unlock()

	writeUDNSResp(w, 0, results, "")
}

func writeUDNSResp(w http.ResponseWriter, code int, data any, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code": code,
		"data": data,
		"msg":  msg,
	})
}

func ensureUDNSTrailingDot(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if !strings.HasSuffix(s, ".") {
		return s + "."
	}
	return s
}
