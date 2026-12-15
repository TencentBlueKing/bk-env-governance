// Package setup 提供 COS Bucket 与云账号的 Mock HCM 处理器，用于 COS 组件 E2E 测试。
package setup

import (
	"encoding/json"
	"net/http"
	"strings"
)

// LastCOSCreateAccountID 返回最近一次 COS 创建请求携带的 account_id（用于断言透传）。
func (m *MockHCmServer) LastCOSCreateAccountID() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastCOSCreateAccountID
}

// LastCOSCreateManager 返回最近一次 COS 创建请求携带的 manager（用于断言创建人注入）。
func (m *MockHCmServer) LastCOSCreateManager() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastCOSCreateManager
}

// LastCOSCreateBakManager 返回最近一次 COS 创建请求携带的 bak_manager。
func (m *MockHCmServer) LastCOSCreateBakManager() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastCOSCreateBakManager
}

// LastCOSDeleteAccountID 返回最近一次 COS 删除请求携带的 account_id。
func (m *MockHCmServer) LastCOSDeleteAccountID() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastCOSDeleteAccountID
}

// LastCOSListAccountID 返回最近一次 COS 列表请求携带的 account_id。
func (m *MockHCmServer) LastCOSListAccountID() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastCOSListAccountID
}

func (m *MockHCmServer) handleCOSCreate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AccountID  string `json:"account_id"`
		Region     string `json:"region"`
		Name       string `json:"name"`
		Manager    string `json:"manager"`
		BakManager string `json:"bak_manager"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}

	m.mu.Lock()
	m.lastCOSCreateAccountID = body.AccountID
	m.lastCOSCreateManager = body.Manager
	m.lastCOSCreateBakManager = body.BakManager
	m.mu.Unlock()

	// 复刻真实 bk-hcm 的 validator 行为：manager / bak_manager 为必填，
	// 缺失时返回 HTTP 200 + result=false + code=2000001。
	if body.Manager == "" || body.BakManager == "" {
		writeCOSValidationError(w, body.Manager == "", body.BakManager == "")
		return
	}

	// HCM 会自动拼接 AppID 后缀，mock 固定追加一个后缀模拟。
	cloudName := body.Name + "-1258344700"

	m.mu.Lock()
	m.cosBuckets[cloudName] = mockCOSBucket{
		CloudName: cloudName,
		Region:    body.Region,
		AccountID: body.AccountID,
	}
	m.mu.Unlock()

	writeJSONResp(w, map[string]any{
		"result":  true,
		"code":    0,
		"message": "",
		"data":    map[string]any{"cloud_name": cloudName},
	})
}

func (m *MockHCmServer) handleCOSList(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AccountID string `json:"account_id"`
		Region    string `json:"region"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	m.mu.Lock()
	m.lastCOSListAccountID = body.AccountID
	buckets := make([]map[string]any, 0, len(m.cosBuckets))
	for _, b := range m.cosBuckets {
		buckets = append(buckets, map[string]any{
			"cloud_name":  b.CloudName,
			"region":      b.Region,
			"bucket_type": "cos",
		})
	}
	m.mu.Unlock()

	writeJSONResp(w, map[string]any{
		"result":  true,
		"code":    0,
		"message": "",
		"data":    map[string]any{"buckets": buckets},
	})
}

func (m *MockHCmServer) handleCOSDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AccountID string `json:"account_id"`
		CloudName string `json:"cloud_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}

	m.mu.Lock()
	m.lastCOSDeleteAccountID = body.AccountID
	delete(m.cosBuckets, body.CloudName)
	m.mu.Unlock()

	writeJSONResp(w, map[string]any{"result": true, "code": 0, "message": ""})
}

// writeCOSValidationError 复刻 bk-hcm TCloudBizCreateCosBucketReq 的 required 校验报文。
func writeCOSValidationError(w http.ResponseWriter, missingManager, missingBakManager bool) {
	var msgs []string
	if missingManager {
		msgs = append(msgs,
			"Key: 'TCloudBizCreateCosBucketReq.manager' "+
				"Error:Field validation for 'manager' failed on the 'required' tag")
	}
	if missingBakManager {
		msgs = append(msgs,
			"Key: 'TCloudBizCreateCosBucketReq.bak_manager' "+
				"Error:Field validation for 'bak_manager' failed on the 'required' tag")
	}

	writeJSONResp(w, map[string]any{
		"result":  false,
		"code":    2000001,
		"message": strings.Join(msgs, "\n"),
	})
}

func writeJSONResp(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}
