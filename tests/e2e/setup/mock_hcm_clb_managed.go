package setup

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// 托管 CLB 创建申请：提交即交付完成，并在 mock 云上登记对应 CLB 实例，供托管 CLB 部署 / 销毁用例使用。
// 申请单 ID 带 clb-app- 前缀，与 CVM 申领工单共用 GET /api/v1/cloud/applications/{id} 查询接口。

const mockManagedCLBPublicIP = "203.0.113.10"

func (m *MockHCmServer) registerCLBManagedRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/cloud/vendors/{vendor}/system/applications/types/create_load_balancer",
		m.handleCLBApplicationCreate)
}

func (m *MockHCmServer) handleCLBApplicationCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string `json:"name"`
		Region string `json:"region"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}
	n := m.nextOrderID.Add(1)
	appID := fmt.Sprintf("clb-app-%d", n)
	cloudID := fmt.Sprintf("lb-managed-%d", n)

	m.mu.Lock()
	m.clbApplications[appID] = cloudID
	m.clbInstances[cloudID] = MockCLBInstance{
		ID: "hcm-" + cloudID, CloudID: cloudID, Name: body.Name, Region: body.Region,
		Status: "running", PublicIPv4: mockManagedCLBPublicIP,
	}
	m.mu.Unlock()

	writeJSONResp(w, map[string]any{"code": 0, "message": "", "data": map[string]any{"id": appID}})
}

// writeCLBApplication 若 appID 为托管 CLB 申请单则写出已交付详情并返回 true。
func (m *MockHCmServer) writeCLBApplication(w http.ResponseWriter, appID string) bool {
	m.mu.RLock()
	cloudID, ok := m.clbApplications[appID]
	m.mu.RUnlock()
	if !ok {
		return false
	}
	detail, _ := json.Marshal(map[string]any{"load_balancer_id": []string{cloudID}})
	writeJSONResp(w, map[string]any{
		"code": 0, "message": "",
		"data": map[string]any{"id": appID, "status": "completed", "delivery_detail": string(detail)},
	})
	return true
}
