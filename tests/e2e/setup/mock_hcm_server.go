// Package setup 提供 HCM WOA API 的 Mock HTTP 服务器，用于 CVM 组件 E2E 测试。
package setup

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// MockHCmOrder 表示一个 WOA 工单
type MockHCmOrder struct {
	OrderID   int
	BkBizID   int
	OrderType string // "apply" or "recycle"
	Status    string // UNCOMMIT/AUDIT/RUNNING/DONE/CONFIRMING/SUSPEND/TERMINATE
	CreatedAt time.Time
	AssetIDs  []string
	IPs       []string
}

// MockHCmServer 模拟 HCM WOA API，用于 CVM E2E 测试。
// 工单状态自动流转：UNCOMMIT → AUDIT → RUNNING → DONE（可配置延迟）
type MockHCmServer struct {
	Server *httptest.Server

	mu              sync.RWMutex
	nextOrderID     atomic.Int64
	orders          map[string]*MockHCmOrder // key = strconv.Itoa(orderID)
	bkBizID         int
	autoProgress    bool // 是否自动推进工单状态
	progressDelay   time.Duration
	dockerReachable bool

	// COS 状态：key = cloud_name
	cosBuckets              map[string]mockCOSBucket
	lastCOSCreateAccountID  string
	lastCOSCreateManager    string
	lastCOSCreateBakManager string
	lastCOSDeleteAccountID  string
	lastCOSListAccountID    string

	// CLB 状态：key = cloud_id（用于 CLB 导入纳管用例）
	clbInstances      map[string]MockCLBInstance
	lastCLBDeletedIDs []string
	// 托管 CLB 创建申请：key = 申请单 ID，value = 交付的 CLB cloud_id
	clbApplications map[string]string
	// CLB 策略子资源状态（监听器 / 规则 / 目标组 / RS）
	clbPolicy mockCLBPolicyState
	// CVM 状态：key = cloud_id（用于 CVM 导入纳管用例）
	cvmInstances map[string]MockCVMInstance
}

// mockCOSBucket 表示一个 mock COS Bucket。
type mockCOSBucket struct {
	CloudName string
	Region    string
	AccountID string
}

var currentMockHCm atomic.Pointer[MockHCmServer]

// NewCurrentMockHCmServer 创建 Mock HCM 并登记为当前 E2E 轮次实例（本地进程模式由 StartServices 注入）。
func NewCurrentMockHCmServer() *MockHCmServer {
	m := NewMockHCmServer()
	currentMockHCm.Store(m)
	return m
}

// CurrentMockHCmServer 返回当前 E2E 轮次的 Mock HCM；外部环境或 Docker 模式下为 nil。
func CurrentMockHCmServer() *MockHCmServer {
	return currentMockHCm.Load()
}

// NewMockHCmServer 创建并启动一个 Mock HCM HTTP 服务器。
func NewMockHCmServer() *MockHCmServer {
	m := &MockHCmServer{
		orders:        make(map[string]*MockHCmOrder),
		autoProgress:  true,
		progressDelay: 100 * time.Millisecond,
		cosBuckets:    make(map[string]mockCOSBucket),
		clbInstances:  make(map[string]MockCLBInstance),
		cvmInstances:  make(map[string]MockCVMInstance),

		clbApplications: make(map[string]string),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/woa/bizs/", m.handle)
	mux.HandleFunc("/api/v1/cloud/applications", m.handleListApplications)
	mux.HandleFunc("/api/v1/cloud/applications/", m.handleApplication)
	// COS Bucket 接口（由 platform-plugin 的 cos 插件调用，platform-plugin 已重连线到本 mock）。
	// 每个接口单独一条路由，避免用一个 dispatcher 内部分流造成误解。
	// 注意：账号列表接口 /cloud/accounts/bizs/ 由 plugin-server 调用，其 HCM 未重连线到本 mock，
	// 故本 E2E 不 mock 账号列表（COS 生命周期用例直接携带 account_id 创建组件，不走下拉）。
	// 业务路径：未指定 account_id、回退默认账号（tcloud-ziyan）时使用
	mux.HandleFunc("POST /api/v1/cloud/bizs/{bizID}/cos/buckets/create", m.handleCOSCreate)
	// 无业务路径：自定义 account_id（公有云 tcloud）时使用
	mux.HandleFunc("POST /api/v1/cloud/cos/buckets/create", m.handleCOSCreate)
	mux.HandleFunc("POST /api/v1/cloud/bizs/{bizID}/cos/buckets/list", m.handleCOSList)
	mux.HandleFunc("POST /api/v1/cloud/cos/buckets/list", m.handleCOSList)
	mux.HandleFunc("DELETE /api/v1/cloud/bizs/{bizID}/cos/buckets/delete", m.handleCOSDelete)
	mux.HandleFunc("DELETE /api/v1/cloud/cos/buckets/delete", m.handleCOSDelete)
	// CLB 实例接口（用于 CLB 组件 imported 导入纳管 E2E）。
	mux.HandleFunc("POST /api/v1/cloud/bizs/{bizID}/load_balancers/list", m.handleCLBList)
	mux.HandleFunc("DELETE /api/v1/cloud/bizs/{bizID}/load_balancers/batch", m.handleCLBBatchDelete)
	// CLB 策略子资源接口（用于 CLB 监听器与规则策略 E2E）。
	m.registerCLBPolicyRoutes(mux)
	// 托管 CLB 创建申请（用于空间级托管 CLB 部署 / 销毁 E2E）。
	m.registerCLBManagedRoutes(mux)
	// CVM 主机接口（get_biz_cvm / list_biz_cvm，用于 CVM 组件 imported 导入纳管 E2E）。
	mux.HandleFunc("POST /api/v1/cloud/bizs/{bizID}/cvms/list", m.handleCVMList)
	mux.HandleFunc("GET /api/v1/cloud/bizs/{bizID}/cvms/{cvmID}", m.handleCVMGet)

	srv := httptest.NewUnstartedServer(mux)
	ln, err := listenAllInterfaces()
	if err == nil {
		srv.Listener.Close()
		srv.Listener = ln
		srv.Start()
		m.dockerReachable = true
	} else {
		srv.Start()
	}
	m.Server = srv
	return m
}

// URL 返回可供本机 HTTP 客户端直连的 base URL。
func (m *MockHCmServer) URL() string {
	return loopbackURL(m.Server.URL)
}

// DockerReachable 报告 server 是否绑定到 0.0.0.0 可供 Docker 访问
func (m *MockHCmServer) DockerReachable() bool {
	return m.dockerReachable
}

// Close 关闭 mock server
func (m *MockHCmServer) Close() {
	currentMockHCm.CompareAndSwap(m, nil)
	m.Server.Close()
}

// SetAutoProgress 设置是否自动推进工单状态
func (m *MockHCmServer) SetAutoProgress(v bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.autoProgress = v
}

// SetOrderStatus 手动设置工单状态（autoProgress=false 时使用）
func (m *MockHCmServer) SetOrderStatus(orderID int, status string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := strconv.Itoa(orderID)
	if o, ok := m.orders[key]; ok {
		o.Status = status
	}
}

// --- HTTP handlers ---

func (m *MockHCmServer) handle(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path // e.g. /api/v1/woa/bizs/213/task/create/apply

	if r.Method == http.MethodPost && contains(path, "/task/create/apply") {
		m.handleCreateApply(w, r)
		return
	}
	if r.Method == http.MethodPost && contains(path, "/task/create/recycle/order") {
		m.handleCreateRecycle(w, r)
		return
	}
	if r.Method == http.MethodPost && contains(path, "/task/findmany/apply/device") {
		m.handleFindManyDevice(w, r)
		return
	}
	if r.Method == http.MethodPost && contains(path, "/task/findmany/apply") {
		m.handleFindManyApply(w, r)
		return
	}
	http.NotFound(w, r)
}

func (m *MockHCmServer) handleListApplications(w http.ResponseWriter, r *http.Request) {
	// GET /api/v1/cloud/applications
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Return a mock list with one CVM application
	apps := []map[string]any{
		{
			"id":             "hcm-mock-cvm-001",
			"name":           "cvm",
			"provider":       "tencent",
			"component_type": "cvm",
			"status":         "approved",
		},
	}

	resp := map[string]any{
		"code":    0,
		"message": "",
		"data":    apps,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (m *MockHCmServer) handleApplication(w http.ResponseWriter, r *http.Request) {
	// GET /api/v1/cloud/applications/{id}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// extract order ID from path: /api/v1/cloud/applications/{id}
	parts := hcmSplitPath(r.URL.Path)
	// parts = ["cloud", "applications", "{id}"]
	if len(parts) < 3 {
		writeHCmError(w, 400, "invalid path")
		return
	}
	// last segment is the order ID
	orderIDStr := parts[len(parts)-1]
	if m.writeCLBApplication(w, orderIDStr) {
		return
	}
	m.mu.RLock()
	order, ok := m.orders[orderIDStr]
	m.mu.RUnlock()
	if !ok {
		writeHCmError(w, 404, "application not found")
		return
	}

	// auto progress
	m.maybeProgress(order)

	m.mu.RLock()
	defer m.mu.RUnlock()
	order = m.orders[orderIDStr]

	// build response
	resp := map[string]any{
		"code":    0,
		"message": "",
		"data": map[string]any{
			"id":              order.OrderID,
			"status":          order.Status,
			"delivery_detail": m.buildDeliveryDetail(order),
		},
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (m *MockHCmServer) handleCreateApply(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}

	orderID := int(m.nextOrderID.Add(1))
	order := &MockHCmOrder{
		OrderID:   orderID,
		BkBizID:   m.bkBizID,
		OrderType: "apply",
		Status:    "UNCOMMIT",
		CreatedAt: time.Now(),
	}
	key := strconv.Itoa(orderID)
	m.mu.Lock()
	m.orders[key] = order
	m.mu.Unlock()

	resp := map[string]any{
		"code":    0,
		"message": "",
		"data": map[string]any{
			"order_id": orderID,
		},
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}

func (m *MockHCmServer) handleCreateRecycle(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}

	// extract asset_ids from body
	orderID := int(m.nextOrderID.Add(1))
	order := &MockHCmOrder{
		OrderID:   orderID,
		BkBizID:   m.bkBizID,
		OrderType: "recycle",
		Status:    "UNCOMMIT",
		CreatedAt: time.Now(),
	}
	if v, ok := body["asset_ids"].([]any); ok {
		for _, item := range v {
			if s, ok := item.(string); ok {
				order.AssetIDs = append(order.AssetIDs, s)
			}
		}
	}

	key := strconv.Itoa(orderID)
	m.mu.Lock()
	m.orders[key] = order
	m.mu.Unlock()

	resp := map[string]any{
		"code":    0,
		"message": "",
		"data": map[string]any{
			"order_id": orderID,
		},
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}

func (m *MockHCmServer) handleFindManyApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OrderIDs []int `json:"order_id"`
		Page     struct {
			Start int `json:"start"`
			Limit int `json:"limit"`
		} `json:"page"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}

	orderIDFilter := make(map[int]struct{}, len(body.OrderIDs))
	for _, orderID := range body.OrderIDs {
		orderIDFilter[orderID] = struct{}{}
	}

	m.mu.RLock()
	candidates := make([]*MockHCmOrder, 0, len(m.orders))
	for _, order := range m.orders {
		if len(orderIDFilter) > 0 {
			if _, ok := orderIDFilter[order.OrderID]; !ok {
				continue
			}
		}
		if order.OrderType != "apply" {
			continue
		}
		candidates = append(candidates, order)
	}
	m.mu.RUnlock()

	for _, order := range candidates {
		m.maybeProgress(order)
	}

	m.mu.RLock()
	defer m.mu.RUnlock()
	info := make([]map[string]any, 0, len(candidates))
	for _, candidate := range candidates {
		order, ok := m.orders[strconv.Itoa(candidate.OrderID)]
		if !ok {
			continue
		}
		info = append(info, map[string]any{
			"order_id":            order.OrderID,
			"suborder_id":         strconv.Itoa(order.OrderID) + "-1",
			"bk_biz_id":           order.BkBizID,
			"bk_username":         "mock-user",
			"require_type":        1,
			"resource_type":       "QCLOUDCVM",
			"source":              "business",
			"spec":                m.buildApplyOrderSpec(order),
			"anti_affinity_level": "ANTI_NONE",
			"stage":               order.Status,
			"status":              m.applyOrderStatus(order),
			"origin_num":          2,
			"total_num":           2,
			"success_num":         m.successNum(order),
			"pending_num":         2 - m.successNum(order),
			"product_num":         m.successNum(order),
			"create_at":           order.CreatedAt.Format(time.RFC3339Nano),
			"update_at":           time.Now().Format(time.RFC3339Nano),
		})
	}

	resp := map[string]any{
		"result":  true,
		"code":    0,
		"message": "success",
		"data": map[string]any{
			"count": len(info),
			"info":  info,
		},
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(resp)
}

// --- internal helpers ---

func (m *MockHCmServer) maybeProgress(order *MockHCmOrder) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.autoProgress {
		return
	}

	o, ok := m.orders[strconv.Itoa(order.OrderID)]
	if !ok {
		return
	}

	switch o.Status {
	case "pending", "UNCOMMIT":
		o.Status = "AUDIT"
	case "pass", "AUDIT":
		o.Status = "RUNNING"
	case "delivering", "RUNNING":
		if order.OrderType == "recycle" {
			o.Status = "completed"
		} else {
			o.Status = "DONE"
		}
	}
	// completed is terminal, do nothing
}

func (m *MockHCmServer) buildApplyOrderSpec(order *MockHCmOrder) map[string]any {
	spec := map[string]any{
		"region":      "ap-shanghai",
		"zone":        "ap-shanghai-2",
		"device_type": "S3.2XLARGE16",
		"image":       "Tencent Linux Release 1.2",
		"network":     "TENTHOUSAND",
	}
	if order.Status == "DONE" {
		spec["bk_asset_id"] = "asset-mock-001"
	}
	return spec
}

func (m *MockHCmServer) applyOrderStatus(order *MockHCmOrder) string {
	switch order.Status {
	case "UNCOMMIT":
		return "WaitForMatch"
	case "AUDIT", "RUNNING":
		return "Matching"
	case "DONE":
		return "Done"
	case "SUSPEND":
		return "Paused"
	case "TERMINATE":
		return "Terminated"
	default:
		return order.Status
	}
}

func (m *MockHCmServer) successNum(order *MockHCmOrder) int {
	if order.Status == "DONE" {
		return 2
	}
	return 0
}

func (m *MockHCmServer) buildDeliveryDetail(order *MockHCmOrder) string {
	if order.OrderType == "apply" && order.Status == "completed" {
		detail := map[string]any{
			"asset_ids": []string{"asset-mock-001", "asset-mock-002"},
			"ips":       []string{"10.0.0.11", "10.0.0.12"},
		}
		b, _ := json.Marshal(detail)
		return string(b)
	}
	return ""
}

func writeHCmError(w http.ResponseWriter, httpStatus int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpStatus)
	json.NewEncoder(w).Encode(map[string]any{
		"code":    httpStatus,
		"message": msg,
	})
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) &&
		(s == substr ||
			(len(s) > 0 &&
				(s[:len(s)-len(substr)] == substr || contains(s[1:], substr))))
}

// hcmSplitPath extracts path segments, filtering out "api", "v1", etc.
// For path "/api/v1/cloud/applications/123", returns ["cloud", "applications", "123"].
func hcmSplitPath(p string) []string {
	skip := map[string]bool{"api": true, "v1": true}
	result := []string{}
	cur := ""
	for _, c := range p {
		if c == '/' {
			if cur != "" && !skip[cur] {
				result = append(result, cur)
			}
			cur = ""
		} else {
			cur += string(c)
		}
	}
	if cur != "" && !skip[cur] {
		result = append(result, cur)
	}
	return result
}
