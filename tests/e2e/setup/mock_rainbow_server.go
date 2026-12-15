package setup

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
)

var (
	currentMockRainbowServerMu sync.RWMutex
	currentMockRainbowServer   *MockRainbowServer
)

// MockRainbowServer mocks Rainbow Admin API for E2E tests.
type MockRainbowServer struct {
	Server *httptest.Server

	mu                    sync.Mutex
	createAppRequests     []map[string]any
	changeEnvInfoRequests []map[string]any
	pathCounts            map[string]int

	// nextChangeEnvInfoResponses queues responses for ChangeEnvInfo (FIFO).
	// When empty, returns success.
	nextChangeEnvInfoResponses []changeEnvInfoMockResp

	deptRequests []map[string]any
	deptRetCode  int
	deptList     []map[string]any
	deptRetMsg   string
}

type changeEnvInfoMockResp struct {
	RetCode int
	RetMsg  string
}

// NewMockRainbowServer creates a mock Rainbow Admin API server and registers it as current.
func NewMockRainbowServer() *MockRainbowServer {
	m := &MockRainbowServer{
		pathCounts:  make(map[string]int),
		deptRetCode: 0,
		deptList: []map[string]any{
			{"dept_name": "e2e/dept/path", "dept_id": 1},
		},
		deptRetMsg: "success",
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /adminapi.BasicInfo/CreateAppReq", m.handleCreateApp)
	mux.HandleFunc("POST /adminapi.BasicInfo/ChangeEnvInfo", m.handleChangeEnvInfo)
	mux.HandleFunc("POST /adminapi.BasicInfo/QueryDeptListReq", m.handleQueryDeptList)

	ln, err := listenAllInterfaces()
	if err != nil {
		m.Server = httptest.NewServer(mux)
	} else {
		srv := &httptest.Server{
			Listener: ln,
			Config:   &http.Server{Handler: mux},
		}
		srv.Start()
		m.Server = srv
	}

	currentMockRainbowServerMu.Lock()
	currentMockRainbowServer = m
	currentMockRainbowServerMu.Unlock()
	return m
}

// CurrentMockRainbowServer returns the currently active E2E mock Rainbow server, if any.
func CurrentMockRainbowServer() *MockRainbowServer {
	currentMockRainbowServerMu.RLock()
	defer currentMockRainbowServerMu.RUnlock()
	return currentMockRainbowServer
}

func (m *MockRainbowServer) handleCreateApp(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var payload map[string]any
	_ = json.Unmarshal(body, &payload)

	m.mu.Lock()
	m.createAppRequests = append(m.createAppRequests, payload)
	m.pathCounts["/adminapi.BasicInfo/CreateAppReq"]++
	m.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(
		`{"ret_code":0,"ret_msg":"ok","app_info":{"id":1,"app_id":"e2e-rainbow-app-001","app_name":"e2e-demo-app"}}`,
	))
}

func (m *MockRainbowServer) handleChangeEnvInfo(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var payload map[string]any
	_ = json.Unmarshal(body, &payload)

	m.mu.Lock()
	m.changeEnvInfoRequests = append(m.changeEnvInfoRequests, payload)
	m.pathCounts["/adminapi.BasicInfo/ChangeEnvInfo"]++
	resp := changeEnvInfoMockResp{RetCode: 0, RetMsg: "ok"}
	if len(m.nextChangeEnvInfoResponses) > 0 {
		resp = m.nextChangeEnvInfoResponses[0]
		m.nextChangeEnvInfoResponses = m.nextChangeEnvInfoResponses[1:]
	}
	m.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	out, _ := json.Marshal(map[string]any{
		"ret_code": resp.RetCode,
		"ret_msg":  resp.RetMsg,
	})
	_, _ = w.Write(out)
}

// QueueChangeEnvInfoConflict queues a ret_code=1400 "环境名已存在" response.
func (m *MockRainbowServer) QueueChangeEnvInfoConflict() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextChangeEnvInfoResponses = append(m.nextChangeEnvInfoResponses, changeEnvInfoMockResp{
		RetCode: 1400,
		RetMsg:  "环境名已存在",
	})
}

func (m *MockRainbowServer) handleQueryDeptList(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	var payload map[string]any
	_ = json.Unmarshal(body, &payload)

	m.mu.Lock()
	m.deptRequests = append(m.deptRequests, payload)
	m.pathCounts["/adminapi.BasicInfo/QueryDeptListReq"]++
	retCode := m.deptRetCode
	retMsg := m.deptRetMsg
	deptList := m.deptList
	m.mu.Unlock()

	resp := map[string]any{
		"ret_code":  retCode,
		"ret_msg":   retMsg,
		"dept_list": deptList,
	}
	if deptList == nil {
		resp["dept_list"] = []map[string]any{}
	}
	data, _ := json.Marshal(resp)

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data)
}

// SetDeptResponse configures QueryDeptListReq mock response.
func (m *MockRainbowServer) SetDeptResponse(retCode int, retMsg string, deptList []map[string]any) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deptRetCode = retCode
	m.deptRetMsg = retMsg
	m.deptList = deptList
}

// ResetDeptResponse restores the default successful QueryDeptListReq response.
func (m *MockRainbowServer) ResetDeptResponse() {
	m.SetDeptResponse(0, "success", []map[string]any{
		{"dept_name": "e2e/dept/path", "dept_id": 1},
	})
}

// URL returns a loopback base URL for HTTP clients.
func (m *MockRainbowServer) URL() string {
	return loopbackURL(m.Server.URL)
}

// Close shuts down the mock server.
func (m *MockRainbowServer) Close() {
	currentMockRainbowServerMu.Lock()
	if currentMockRainbowServer == m {
		currentMockRainbowServer = nil
	}
	currentMockRainbowServerMu.Unlock()
	m.Server.Close()
	currentMockRainbowServerMu.Lock()
	if currentMockRainbowServer == m {
		currentMockRainbowServer = nil
	}
	currentMockRainbowServerMu.Unlock()
}

// RequestCount returns how many CreateAppReq calls were received.
func (m *MockRainbowServer) RequestCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.createAppRequests)
}

// RequestCountForPath returns how many calls were received for the given path.
func (m *MockRainbowServer) RequestCountForPath(path string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pathCounts[path]
}

// ChangeEnvInfoRequestCount returns how many ChangeEnvInfo calls were received.
func (m *MockRainbowServer) ChangeEnvInfoRequestCount() int {
	return m.RequestCountForPath("/adminapi.BasicInfo/ChangeEnvInfo")
}

// LastRequest returns the most recent CreateAppReq body.
func (m *MockRainbowServer) LastRequest() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.createAppRequests) == 0 {
		return nil
	}
	return m.createAppRequests[len(m.createAppRequests)-1]
}

// LastChangeEnvInfoRequest returns the most recent ChangeEnvInfo body.
func (m *MockRainbowServer) LastChangeEnvInfoRequest() map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.changeEnvInfoRequests) == 0 {
		return nil
	}
	return m.changeEnvInfoRequests[len(m.changeEnvInfoRequests)-1]
}

// DeptRequestCount returns how many QueryDeptListReq calls were received.
func (m *MockRainbowServer) DeptRequestCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.deptRequests)
}

// DockerReachable reports whether the server bound to 0.0.0.0.
func (m *MockRainbowServer) DockerReachable() bool {
	if m == nil || m.Server == nil {
		return false
	}
	addr := m.Server.Listener.Addr().String()
	_, port, err := net.SplitHostPort(addr)
	return err == nil && port != ""
}
