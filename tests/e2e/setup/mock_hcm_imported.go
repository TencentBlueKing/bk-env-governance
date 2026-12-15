// Package setup 提供云资源导入纳管场景的 Mock HCM 处理器，
// 覆盖 CLB 实例列表/删除、WOA 设备按实例 ID/IP 查询与 COS Bucket 种子数据，
// 用于 CVM/COS/CLB 组件 imported 实例类型的 E2E 测试。
package setup

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
)

// MockCLBInstance 表示一个 mock 云上 CLB 实例。
type MockCLBInstance struct {
	ID          string
	CloudID     string
	Name        string
	Region      string
	Status      string
	PrivateIPv4 string
	PublicIPv4  string
}

// MockWOADevice 表示一台 mock 云上已交付主机（WOA 设备，服务 managed 流程的按工单查询）。
type MockWOADevice struct {
	OrderID    int
	BkBizID    int
	IP         string
	AssetID    string
	InstanceID string
	Region     string
	Delivered  bool
}

// MockCVMInstance 表示一台 mock 云上主机（bk-hcm cvms 接口，用于 CVM 导入纳管用例）。
type MockCVMInstance struct {
	ID            string
	CloudID       string
	Name          string
	Region        string
	Zone          string
	Status        string
	AccountID     string
	PrivateIPv4   string
	RecycleStatus string
	// BkHostID / BkCloudID CMDB 主机 ID 与管控区域（binary-app 经 JOB 按 bk_host_id 寻址）
	BkHostID  int64
	BkCloudID int64
}

// SeedCLBInstance 预置一个云上已存在的 CLB 实例（用于导入纳管用例）。
func (m *MockHCmServer) SeedCLBInstance(lb MockCLBInstance) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.clbInstances[lb.CloudID] = lb
}

// CLBInstanceExists 判断指定 cloud_id 的 CLB 实例在 mock 云上是否仍存在。
func (m *MockHCmServer) CLBInstanceExists(cloudID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.clbInstances[cloudID]
	return ok
}

// RemoveCLBInstance 直接从 mock 云上移除 CLB 实例，模拟实例已在平台之外被删除
// （如上次删除请求超时，但 bk-hcm 已删完）。
func (m *MockHCmServer) RemoveCLBInstance(cloudID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.clbInstances, cloudID)
}

// LastCLBDeletedIDs 返回最近一次 CLB 批量删除请求携带的 ID 列表（nil 表示从未删除）。
func (m *MockHCmServer) LastCLBDeletedIDs() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastCLBDeletedIDs
}

// SeedCVMInstance 预置一台云上已存在的主机（用于 CVM 导入纳管用例）。
func (m *MockHCmServer) SeedCVMInstance(cvm MockCVMInstance) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cvmInstances[cvm.CloudID] = cvm
}

// RecycleOrderCount 返回已提交的 CVM 回收工单数量（用于断言导入实例删除不回收云上主机）。
func (m *MockHCmServer) RecycleOrderCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	count := 0
	for _, order := range m.orders {
		if order.OrderType == "recycle" {
			count++
		}
	}
	return count
}

// SeedCOSBucket 预置一个云上已存在的 COS Bucket（用于导入纳管用例）。
func (m *MockHCmServer) SeedCOSBucket(cloudName, region, accountID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cosBuckets[cloudName] = mockCOSBucket{
		CloudName: cloudName,
		Region:    region,
		AccountID: accountID,
	}
}

// COSBucketExists 判断指定 cloud_name 的 Bucket 在 mock 云上是否仍存在。
func (m *MockHCmServer) COSBucketExists(cloudName string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.cosBuckets[cloudName]
	return ok
}

// handleCLBList 处理 CLB 实例列表查询（bk-hcm load_balancers/list），
// 支持按 filter 规则中的 cloud_id 过滤。
func (m *MockHCmServer) handleCLBList(w http.ResponseWriter, r *http.Request) {
	rules, err := decodeFilterRules(r)
	if err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}
	cloudIDFilter := newValueSet(rules["cloud_id"])

	m.mu.RLock()
	details := make([]map[string]any, 0, len(m.clbInstances))
	for _, lb := range m.clbInstances {
		if !cloudIDFilter.matchAll() && !cloudIDFilter.contains(lb.CloudID) {
			continue
		}
		detail := map[string]any{
			"id":           lb.ID,
			"cloud_id":     lb.CloudID,
			"name":         lb.Name,
			"vendor":       "tcloud",
			"lb_type":      "INTERNAL",
			"region":       lb.Region,
			"status":       lb.Status,
			"cloud_vpc_id": "vpc-mock",
		}
		if lb.PrivateIPv4 != "" {
			detail["private_ipv4_addresses"] = []string{lb.PrivateIPv4}
		}
		if lb.PublicIPv4 != "" {
			detail["public_ipv4_addresses"] = []string{lb.PublicIPv4}
		}
		details = append(details, detail)
	}
	m.mu.RUnlock()

	writeJSONResp(w, map[string]any{
		"code":    0,
		"message": "",
		"data":    map[string]any{"count": len(details), "details": details},
	})
}

// handleCLBBatchDelete 处理 CLB 批量删除（记录删除请求，用于断言导入实例不触发云上删除）；
// 实例不存在时与 bk-hcm 一致返回 2000003。
func (m *MockHCmServer) handleCLBBatchDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastCLBDeletedIDs = body.IDs
	cloudIDByID := make(map[string]string, len(m.clbInstances))
	for cloudID, lb := range m.clbInstances {
		cloudIDByID[lb.ID] = cloudID
	}
	// 与 bk-hcm 一致：任一实例不存在即整批拒绝，返回 2000003
	for _, id := range body.IDs {
		if _, ok := cloudIDByID[id]; !ok {
			writeJSONResp(w, map[string]any{
				"result": false, "code": 2000003, "message": fmt.Sprintf("load_balancer not found resource: [%s]", id),
			})
			return
		}
	}
	for _, id := range body.IDs {
		delete(m.clbInstances, cloudIDByID[id])
	}

	writeJSONResp(w, map[string]any{"code": 0, "message": ""})
}

// handleFindManyDevice 处理 WOA 设备查询（task/findmany/apply/device），
// 支持按 filter 规则中的 order_id 过滤（managed 流程按工单查询交付设备）。
// 候选设备 = 已完成（DONE）申领工单自动生成的设备。
func (m *MockHCmServer) handleFindManyDevice(w http.ResponseWriter, r *http.Request) {
	rules, err := decodeFilterRules(r)
	if err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}
	orderIDFilter := newValueSet(rules["order_id"])

	m.mu.RLock()
	candidates := make([]MockWOADevice, 0, 2*len(m.orders))
	for _, order := range m.orders {
		if order.OrderType != "apply" || order.Status != "DONE" {
			continue
		}
		candidates = append(candidates, m.doneOrderDevices(order)...)
	}
	m.mu.RUnlock()

	info := make([]map[string]any, 0, len(candidates))
	for _, device := range candidates {
		if !orderIDFilter.matchAll() && !orderIDFilter.contains(strconv.Itoa(device.OrderID)) {
			continue
		}
		info = append(info, map[string]any{
			"order_id":      device.OrderID,
			"bk_biz_id":     device.BkBizID,
			"ip":            device.IP,
			"asset_id":      device.AssetID,
			"instance_id":   device.InstanceID,
			"cloud_region":  device.Region,
			"resource_type": "QCLOUDCVM",
			"is_delivered":  device.Delivered,
		})
	}

	writeJSONResp(w, map[string]any{
		"result":  true,
		"code":    0,
		"message": "success",
		"data":    map[string]any{"count": len(info), "info": info},
	})
}

// handleCVMList 处理业务下主机列表查询（bk-hcm list_biz_cvm），
// 支持按 filter 规则中的 cloud_id / private_ipv4_addresses / account_id 过滤。
func (m *MockHCmServer) handleCVMList(w http.ResponseWriter, r *http.Request) {
	rules, err := decodeFilterRules(r)
	if err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}
	cloudIDFilter := newValueSet(rules["cloud_id"])
	ipFilter := newValueSet(rules["private_ipv4_addresses"])
	accountFilter := newValueSet(rules["account_id"])

	m.mu.RLock()
	details := make([]map[string]any, 0, len(m.cvmInstances))
	for _, cvm := range m.cvmInstances {
		if !cloudIDFilter.matchAll() && !cloudIDFilter.contains(cvm.CloudID) {
			continue
		}
		if !ipFilter.matchAll() && !ipFilter.contains(cvm.PrivateIPv4) {
			continue
		}
		if !accountFilter.matchAll() && !accountFilter.contains(cvm.AccountID) {
			continue
		}
		details = append(details, m.cvmDetail(cvm))
	}
	m.mu.RUnlock()

	writeJSONResp(w, map[string]any{
		"code":    0,
		"message": "",
		"data":    map[string]any{"count": len(details), "details": details},
	})
}

// handleCVMGet 处理业务下主机详情查询（bk-hcm get_biz_cvm，按 HCM 主机 ID）。
func (m *MockHCmServer) handleCVMGet(w http.ResponseWriter, r *http.Request) {
	cvmID := r.PathValue("cvmID")

	m.mu.RLock()
	var found *MockCVMInstance
	for _, cvm := range m.cvmInstances {
		if cvm.ID == cvmID {
			matched := cvm
			found = &matched
			break
		}
	}
	m.mu.RUnlock()

	if found == nil {
		writeJSONResp(w, map[string]any{"code": 404, "message": "cvm not found"})
		return
	}

	writeJSONResp(w, map[string]any{
		"code":    0,
		"message": "",
		"data":    m.cvmDetail(*found),
	})
}

// cvmDetail 构造 bk-hcm CVMInfo 形态的响应体。
func (m *MockHCmServer) cvmDetail(cvm MockCVMInstance) map[string]any {
	detail := map[string]any{
		"id":             cvm.ID,
		"cloud_id":       cvm.CloudID,
		"name":           cvm.Name,
		"vendor":         "tcloud",
		"account_id":     cvm.AccountID,
		"region":         cvm.Region,
		"zone":           cvm.Zone,
		"status":         cvm.Status,
		"recycle_status": cvm.RecycleStatus,
		"bk_host_id":     cvm.BkHostID,
		"bk_cloud_id":    cvm.BkCloudID,
	}
	if cvm.PrivateIPv4 != "" {
		detail["private_ipv4_addresses"] = []string{cvm.PrivateIPv4}
	}
	return detail
}

// doneOrderDevices 为已完成的申领工单生成交付设备（与 buildDeliveryDetail 的资产保持一致）。
func (m *MockHCmServer) doneOrderDevices(order *MockHCmOrder) []MockWOADevice {
	return []MockWOADevice{
		{
			OrderID:   order.OrderID,
			BkBizID:   order.BkBizID,
			IP:        "10.0.0.11",
			AssetID:   "asset-mock-001",
			Region:    "ap-shanghai",
			Delivered: true,
		},
		{
			OrderID:   order.OrderID,
			BkBizID:   order.BkBizID,
			IP:        "10.0.0.12",
			AssetID:   "asset-mock-002",
			Region:    "ap-shanghai",
			Delivered: true,
		},
	}
}

// decodeFilterRules 解析 bk-hcm 通用 filter 请求体，按 field 归组规则值。
func decodeFilterRules(r *http.Request) (map[string][]string, error) {
	var body struct {
		Filter struct {
			Rules []struct {
				Field string          `json:"field"`
				Op    string          `json:"op"`
				Value json.RawMessage `json:"value"`
			} `json:"rules"`
		} `json:"filter"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return nil, err
	}

	rules := make(map[string][]string, len(body.Filter.Rules))
	for _, rule := range body.Filter.Rules {
		rules[rule.Field] = append(rules[rule.Field], rawFilterValues(rule.Value)...)
	}
	return rules, nil
}

// rawFilterValues 将 filter 规则值统一转换为字符串列表（支持标量与数组、字符串与数字）。
func rawFilterValues(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}

	var list []any
	if err := json.Unmarshal(raw, &list); err == nil {
		values := make([]string, 0, len(list))
		for _, item := range list {
			if s := filterScalarToString(item); s != "" {
				values = append(values, s)
			}
		}
		return values
	}

	var scalar any
	if err := json.Unmarshal(raw, &scalar); err == nil {
		if s := filterScalarToString(scalar); s != "" {
			return []string{s}
		}
	}
	return nil
}

func filterScalarToString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatInt(int64(v), 10)
	default:
		return ""
	}
}

// filterValueSet 过滤值集合；空集合表示未提供该过滤条件（匹配全部）。
type filterValueSet struct {
	values map[string]struct{}
}

func newValueSet(values []string) filterValueSet {
	set := filterValueSet{values: make(map[string]struct{}, len(values))}
	for _, v := range values {
		set.values[v] = struct{}{}
	}
	return set
}

func (s filterValueSet) matchAll() bool {
	return len(s.values) == 0
}

func (s filterValueSet) contains(value string) bool {
	_, ok := s.values[value]
	return ok
}
