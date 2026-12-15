// Package setup 提供 E2E 测试的环境启动/清理工具。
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

// MockBCSServer 模拟 BCS clustermanager API 的 HTTP 服务器。
type MockBCSServer struct {
	Server *httptest.Server

	mu              sync.RWMutex
	nextClusterSeq  atomic.Int64
	nextTaskSeq     atomic.Int64
	clusters        map[string]*MockBCSCluster
	statusSequences map[string][]string
	statusCalls     map[string]int
	dockerReachable bool
	Sandbox         *MockSandboxServer
}

// MockBCSCluster 表示 mock BCS 中的集群记录。
type MockBCSCluster struct {
	ClusterID   string `json:"clusterID"`
	ClusterName string `json:"clusterName"`
	Provider    string `json:"provider"`
	Region      string `json:"region"`
	VpcID       string `json:"vpcID"`
	ProjectID   string `json:"projectID"`
	BusinessID  string `json:"businessID"`
	Environment string `json:"environment"`
	EngineType  string `json:"engineType"`
	IsExclusive bool   `json:"isExclusive"`
	ClusterType string `json:"clusterType"`
	ManageType  string `json:"manageType"`
	Status      string `json:"status"`
	NetworkType string `json:"networkType"`
	Description string `json:"description"`
}

type mockBCSResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Result  bool        `json:"result"`
	Data    interface{} `json:"data"`
	Task    interface{} `json:"task,omitempty"`
}

type mockBCSTask struct {
	TaskID string `json:"taskID"`
	Status string `json:"status"`
}

// NewMockBCSServer 创建并启动一个 Mock BCS HTTP 服务器。
func NewMockBCSServer() *MockBCSServer {
	m := &MockBCSServer{
		clusters:        make(map[string]*MockBCSCluster),
		statusSequences: make(map[string][]string),
		statusCalls:     make(map[string]int),
		Sandbox:         newMockSandboxServer(),
	}
	currentMockSandbox.Store(m.Sandbox)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /bcsapi/v4/clustermanager/v1/cluster", m.handleCreateCluster)
	mux.HandleFunc("GET /bcsapi/v4/clustermanager/v1/cluster/", m.handleGetCluster)
	mux.Handle("/clusters/"+sandboxE2EClusterID+"/", http.StripPrefix("/clusters/"+sandboxE2EClusterID, m.Sandbox))

	srv := httptest.NewUnstartedServer(mux)
	ln, err := listenAllInterfaces()
	if err != nil {
		m.Server = httptest.NewServer(mux)
		return m
	}
	srv.Listener.Close()
	srv.Listener = ln
	srv.Start()
	m.Server = srv
	m.dockerReachable = true

	return m
}

// URL 返回可供本机 HTTP 客户端直连的 base URL。
func (m *MockBCSServer) URL() string {
	return loopbackURL(m.Server.URL)
}

// DockerReachable reports whether the server bound to 0.0.0.0 for docker access.
func (m *MockBCSServer) DockerReachable() bool {
	return m.dockerReachable
}

// Close 关闭 mock server。
func (m *MockBCSServer) Close() {
	currentMockSandbox.CompareAndSwap(m.Sandbox, nil)
	m.Server.Close()
}

// AddCluster 添加集群记录并返回 clusterID。
func (m *MockBCSServer) AddCluster(cluster MockBCSCluster) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	if strings.TrimSpace(cluster.ClusterID) == "" {
		cluster.ClusterID = m.nextClusterID()
	}
	if strings.TrimSpace(cluster.Status) == "" {
		cluster.Status = "INITIALIZATION"
	}
	if strings.TrimSpace(cluster.Provider) == "" {
		cluster.Provider = "tencentCloud"
	}

	m.clusters[cluster.ClusterID] = &cluster
	return cluster.ClusterID
}

// SetClusterStatusSequence 设置集群查询时的状态序列。
func (m *MockBCSServer) SetClusterStatusSequence(clusterID string, statuses []string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.statusSequences[clusterID] = append([]string(nil), statuses...)
	m.statusCalls[clusterID] = 0
}

func (m *MockBCSServer) handleCreateCluster(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		ProjectID   string   `json:"projectID"`
		BusinessID  string   `json:"businessID"`
		EngineType  string   `json:"engineType"`
		IsExclusive bool     `json:"isExclusive"`
		ClusterType string   `json:"clusterType"`
		Creator     string   `json:"creator"`
		ManageType  string   `json:"manageType"`
		ClusterName string   `json:"clusterName"`
		Environment string   `json:"environment"`
		Provider    string   `json:"provider"`
		Region      string   `json:"region"`
		VpcID       string   `json:"vpcID"`
		NetworkType string   `json:"networkType"`
		Description string   `json:"description"`
		Nodes       []string `json:"nodes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeMockBCSError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	cluster := MockBCSCluster{
		ClusterID:   m.nextClusterID(),
		ClusterName: payload.ClusterName,
		Provider:    payload.Provider,
		Region:      payload.Region,
		VpcID:       payload.VpcID,
		ProjectID:   payload.ProjectID,
		BusinessID:  payload.BusinessID,
		Environment: payload.Environment,
		EngineType:  payload.EngineType,
		IsExclusive: payload.IsExclusive,
		ClusterType: payload.ClusterType,
		ManageType:  payload.ManageType,
		Status:      "INITIALIZATION",
		NetworkType: payload.NetworkType,
		Description: payload.Description,
	}

	m.mu.Lock()
	m.clusters[cluster.ClusterID] = &cluster
	m.statusSequences[cluster.ClusterID] = []string{"INITIALIZATION", "RUNNING"}
	m.statusCalls[cluster.ClusterID] = 0
	m.mu.Unlock()

	writeMockBCSJSON(w, http.StatusOK, mockBCSResponse{
		Code:    0,
		Message: "success",
		Result:  true,
		Data:    cluster,
		Task: mockBCSTask{
			TaskID: fmt.Sprintf("mock-bcs-task-%06d", m.nextTaskSeq.Add(1)),
			Status: "INITIALIZING",
		},
	})
}

func (m *MockBCSServer) handleGetCluster(w http.ResponseWriter, r *http.Request) {
	clusterID := strings.TrimPrefix(r.URL.Path, "/bcsapi/v4/clustermanager/v1/cluster/")

	m.mu.Lock()
	cluster, ok := m.clusters[clusterID]
	if !ok {
		m.mu.Unlock()
		writeMockBCSError(w, http.StatusNotFound, "cluster not found")
		return
	}

	if statuses, ok := m.statusSequences[clusterID]; ok && len(statuses) > 0 {
		call := m.statusCalls[clusterID]
		idx := call
		if idx >= len(statuses) {
			idx = len(statuses) - 1
		}
		cluster.Status = statuses[idx]
		m.statusCalls[clusterID] = call + 1
	}
	data := *cluster
	m.mu.Unlock()

	writeMockBCSJSON(w, http.StatusOK, mockBCSResponse{
		Code:    0,
		Message: "success",
		Result:  true,
		Data:    data,
	})
}

func (m *MockBCSServer) nextClusterID() string {
	seq := m.nextClusterSeq.Add(1)
	return fmt.Sprintf("BCS-K8S-%05d", seq)
}

func writeMockBCSError(w http.ResponseWriter, status int, message string) {
	writeMockBCSJSON(w, status, mockBCSResponse{Code: status, Message: message, Result: false})
}

func writeMockBCSJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
