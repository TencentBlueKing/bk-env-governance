package setup

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// E2EE2BAPIKey E2E 沙箱集群配置的 E2B 平台级 API Key。
const E2EE2BAPIKey = "e2e-e2b-api-key"

// 与 binary-app 插件内置脚本约定一致的状态输出与命令特征。
const (
	e2bStatusExitPrefix = "bkenv-status:exit:"
	e2bStatusRunning    = "bkenv-status:running"
	e2bStatusAbsent     = "bkenv-status:absent"
	e2bStartMarker      = "setsid nohup"
	e2bKillMarker       = "kill -9"
	e2bExitKilled       = 137
	e2bEnvdVersion      = "0.5.8"
	e2bBasicAuthRoot    = "Basic cm9vdDo="
)

// SandboxLookup 按 sandboxID 查询沙箱实例（MockSandboxServer 实现），不存在时 connect 返回 404。
type SandboxLookup interface {
	SandboxIP(name string) (string, bool)
}

// MockE2BRule 脚本正文含 Fragment 时以 ExitCode 结束并输出 Log；Times 为 0 表示一直生效。
// SandboxID 非空时只作用于该沙箱；Vanish 为 true 时模拟实例重启：只留下 Log，不写退出码（状态为 absent）。
type MockE2BRule struct {
	SandboxID string
	Fragment  string
	ExitCode  int
	Log       string
	Vanish    bool
	Times     int
}

// mockE2BScript 单个状态目录（{task_id}/{step}）下后台脚本的模拟状态。
type mockE2BScript struct {
	starts   int
	running  int
	exitCode *int
	vanished bool
	log      string
}

// mockE2BBox 单个沙箱的内存文件系统与脚本状态。
type mockE2BBox struct {
	connects int
	files    map[string]string
	scripts  map[string]*mockE2BScript
	commands []string
}

// MockE2BServer 模拟 BCS E2B 控制面（connect）与数据面 envd（process.Process/Start、/files）。
// 不执行真实 bash：只识别平台生成的启动 / 查状态 / kill 命令，其余命令一律退出码 0。
// 脚本默认成功，可按脚本片段配置失败、配置「前 N 次查询仍在运行」。
type MockE2BServer struct {
	Server *httptest.Server

	sandboxes    SandboxLookup
	mu           sync.Mutex
	boxes        map[string]*mockE2BBox
	rules        []MockE2BRule
	runningPolls int
}

var currentMockE2B atomic.Pointer[MockE2BServer]

// NewCurrentMockE2BServer 创建 Mock E2B 并登记为当前 E2E 轮次实例。
func NewCurrentMockE2BServer(sandboxes SandboxLookup) *MockE2BServer {
	m := NewMockE2BServer(sandboxes)
	currentMockE2B.Store(m)
	return m
}

// CurrentMockE2BServer 返回当前 E2E 轮次的 Mock E2B。
func CurrentMockE2BServer() *MockE2BServer {
	return currentMockE2B.Load()
}

// NewMockE2BServer 创建并启动 Mock E2B；控制面与数据面共用同一地址。
func NewMockE2BServer(sandboxes SandboxLookup) *MockE2BServer {
	m := &MockE2BServer{sandboxes: sandboxes, boxes: map[string]*mockE2BBox{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /sandboxes/{id}", m.handleConnect)
	mux.HandleFunc("POST /sandboxes/{id}/connect", m.handleConnect)
	mux.HandleFunc("POST /process.Process/Start", m.handleStart)
	mux.HandleFunc("POST /files", m.handleWriteFile)
	ln, err := listenAllInterfaces()
	if err != nil {
		m.Server = httptest.NewServer(mux)
	} else {
		srv := httptest.NewUnstartedServer(mux)
		srv.Listener.Close()
		srv.Listener = ln
		srv.Start()
		m.Server = srv
	}
	return m
}

// URL 返回本机可直连的 base URL（同时作为 api_url 与 sandbox_url）。
func (m *MockE2BServer) URL() string {
	return loopbackURL(m.Server.URL)
}

// Close 关闭 Mock E2B。
func (m *MockE2BServer) Close() {
	if CurrentMockE2BServer() == m {
		currentMockE2B.Store(nil)
	}
	m.Server.Close()
}

// Reset 清空记录、规则与运行中轮数配置。
func (m *MockE2BServer) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.boxes = map[string]*mockE2BBox{}
	m.rules = nil
	m.runningPolls = 0
}

// SetRunningPolls 脚本启动后前 n 次状态查询仍返回运行中。
func (m *MockE2BServer) SetRunningPolls(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runningPolls = n
}

// AddRule 追加脚本失败规则（按追加顺序匹配）。
func (m *MockE2BServer) AddRule(rule MockE2BRule) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rules = append(m.rules, rule)
}

// ConnectCount 沙箱被 connect 的次数。
func (m *MockE2BServer) ConnectCount(sandboxID string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if b := m.boxes[sandboxID]; b != nil {
		return b.connects
	}
	return 0
}

// StartCount 沙箱内步骤 step（任意任务）的脚本被后台拉起的次数。
func (m *MockE2BServer) StartCount(sandboxID, step string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.boxes[sandboxID]
	if b == nil {
		return 0
	}
	count := 0
	for dir, sc := range b.scripts {
		if path.Base(dir) == step {
			count += sc.starts
		}
	}
	return count
}

// StartedSteps 沙箱内被拉起过脚本的步骤名（按首次出现的命令顺序）。
func (m *MockE2BServer) StartedSteps(sandboxID string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.boxes[sandboxID]
	if b == nil {
		return nil
	}
	var steps []string
	seen := map[string]bool{}
	for _, cmd := range b.commands {
		if !strings.Contains(cmd, e2bStartMarker) {
			continue
		}
		if step := path.Base(e2bStateDir(cmd)); !seen[step] {
			seen[step] = true
			steps = append(steps, step)
		}
	}
	return steps
}

// Files 返回沙箱内上传过的文件（路径 → 内容），含脚本与配置临时文件。
func (m *MockE2BServer) Files(sandboxID string) map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]string{}
	if b := m.boxes[sandboxID]; b != nil {
		for k, v := range b.files {
			out[k] = v
		}
	}
	return out
}

// Sandboxes 返回收到过请求的沙箱 ID（排序）。
func (m *MockE2BServer) Sandboxes() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.boxes))
	for id := range m.boxes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (m *MockE2BServer) box(id string) *mockE2BBox {
	b := m.boxes[id]
	if b == nil {
		b = &mockE2BBox{files: map[string]string{}, scripts: map[string]*mockE2BScript{}}
		m.boxes[id] = b
	}
	return b
}

func e2bAccessToken(sandboxID string) string {
	return "e2e-envd-token-" + sandboxID
}

func (m *MockE2BServer) handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("X-API-Key") != E2EE2BAPIKey {
		writeExtAPIJSON(w, http.StatusUnauthorized, map[string]any{"code": 401, "message": "invalid api key"})
		return
	}
	id := r.PathValue("id")
	if _, ok := m.sandboxes.SandboxIP(id); !ok {
		writeExtAPIJSON(w, http.StatusNotFound, map[string]any{"code": 404, "message": "sandbox not found"})
		return
	}
	m.mu.Lock()
	m.box(id).connects++
	m.mu.Unlock()
	writeExtAPIJSON(w, http.StatusOK, map[string]any{
		"sandboxID":       id,
		"envdVersion":     e2bEnvdVersion,
		"envdAccessToken": e2bAccessToken(id),
	})
}

// authorizeDataPlane 校验数据面请求头，返回 sandboxID。
func (m *MockE2BServer) authorizeDataPlane(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.Header.Get("E2b-Sandbox-Id")
	if id == "" || r.Header.Get("E2b-Sandbox-Port") != "49983" {
		http.Error(w, "missing sandbox routing headers", http.StatusBadRequest)
		return "", false
	}
	if r.Header.Get("X-Access-Token") != e2bAccessToken(id) || r.Header.Get("Authorization") != e2bBasicAuthRoot {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return "", false
	}
	return id, true
}

func (m *MockE2BServer) handleWriteFile(w http.ResponseWriter, r *http.Request) {
	id, ok := m.authorizeDataPlane(w, r)
	if !ok {
		return
	}
	data, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	m.box(id).files[r.URL.Query().Get("path")] = string(data)
	m.mu.Unlock()
	writeExtAPIJSON(w, http.StatusOK, []any{})
}

func (m *MockE2BServer) handleStart(w http.ResponseWriter, r *http.Request) {
	id, ok := m.authorizeDataPlane(w, r)
	if !ok {
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil || len(body) < 5 {
		http.Error(w, "invalid envelope", http.StatusBadRequest)
		return
	}
	var req struct {
		Process struct {
			Args []string `json:"args"`
		} `json:"process"`
	}
	if err := json.Unmarshal(body[5:], &req); err != nil || len(req.Process.Args) != 2 || req.Process.Args[0] != "-c" {
		http.Error(w, "expected bash -c <cmd>", http.StatusBadRequest)
		return
	}
	stdout, exitCode := m.run(id, req.Process.Args[1])
	w.Header().Set("Content-Type", "application/connect+json")
	w.WriteHeader(http.StatusOK)
	if stdout != "" {
		writeE2BEnvelope(w, 0, map[string]any{"event": map[string]any{"data": map[string]any{"stdout": []byte(stdout)}}})
	}
	writeE2BEnvelope(w, 0, map[string]any{"event": map[string]any{"end": map[string]any{
		"exitCode": exitCode, "exited": true, "status": fmt.Sprintf("exit status %d", exitCode),
	}}})
	writeE2BEnvelope(w, 0x02, map[string]any{})
}

// run 模拟执行平台命令，返回 stdout 与退出码。
func (m *MockE2BServer) run(id, cmd string) (string, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := m.box(id)
	b.commands = append(b.commands, cmd)
	dir := e2bStateDir(cmd)
	switch {
	case strings.Contains(cmd, e2bStatusRunning):
		return m.status(id, b, dir), 0
	case strings.Contains(cmd, e2bStartMarker):
		sc := b.scripts[dir]
		if sc == nil {
			sc = &mockE2BScript{}
			b.scripts[dir] = sc
		}
		sc.starts++
		sc.running, sc.exitCode, sc.vanished, sc.log = m.runningPolls, nil, false, ""
	case strings.Contains(cmd, e2bKillMarker):
		if sc := b.scripts[dir]; sc != nil {
			code := e2bExitKilled
			sc.exitCode = &code
			return sc.log, 0
		}
	}
	return "", 0
}

func (m *MockE2BServer) status(id string, b *mockE2BBox, dir string) string {
	sc := b.scripts[dir]
	switch {
	case sc == nil || sc.starts == 0:
		return e2bStatusAbsent + "\n"
	case sc.vanished:
		return e2bStatusAbsent + "\n" + sc.log
	case sc.exitCode != nil:
		return fmt.Sprintf("%s%d\n%s", e2bStatusExitPrefix, *sc.exitCode, sc.log)
	case sc.running > 0:
		sc.running--
		return e2bStatusRunning + "\n"
	}
	rule := m.matchRule(id, b.files[dir+"/script.sh"])
	sc.log = rule.Log
	if rule.Vanish {
		sc.vanished = true
		return e2bStatusAbsent + "\n" + sc.log
	}
	sc.exitCode = &rule.ExitCode
	return fmt.Sprintf("%s%d\n%s", e2bStatusExitPrefix, rule.ExitCode, sc.log)
}

// matchRule 返回首条命中的规则；无命中时为成功（退出码 0、无日志）。
func (m *MockE2BServer) matchRule(id, script string) MockE2BRule {
	for i, rule := range m.rules {
		if rule.SandboxID != "" && rule.SandboxID != id || !strings.Contains(script, rule.Fragment) {
			continue
		}
		if rule.Times > 0 {
			if m.rules[i].Times--; m.rules[i].Times == 0 {
				m.rules = append(m.rules[:i], m.rules[i+1:]...)
			}
		}
		return rule
	}
	return MockE2BRule{}
}

// e2bStateDir 从平台命令首行 D='<dir>' 取状态目录。
func e2bStateDir(cmd string) string {
	line, _, _ := strings.Cut(cmd, "\n")
	if !strings.HasPrefix(line, "D=") {
		return ""
	}
	quoted := strings.TrimPrefix(line, "D=")
	return strings.ReplaceAll(strings.Trim(quoted, "'"), `'\''`, "'")
}

func writeE2BEnvelope(w io.Writer, flags byte, msg any) {
	payload, _ := json.Marshal(msg)
	header := make([]byte, 5)
	header[0] = flags
	binary.BigEndian.PutUint32(header[1:], uint32(len(payload)))
	_, _ = w.Write(append(header, payload...))
}
