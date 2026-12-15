// Package setup 提供 CLB 策略（监听器 / 规则 / 目标组 / RS）的 Mock HCM 处理器，用于 CLB 策略 E2E 测试。
package setup

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
)

// MockCLBListener 是 mock 云上的监听器；七层规则挂在 Rules 下，四层监听器直接绑定 TargetGroupID。
type MockCLBListener struct {
	ID            string
	LBID          string
	Name          string
	Protocol      string
	Port          int
	Scheduler     string
	TargetGroupID string
	Rules         []MockCLBRule
}

// MockCLBRule 是 mock 云上的七层转发规则。
type MockCLBRule struct {
	ID            string
	Domain        string
	URL           string
	Scheduler     string
	TargetGroupID string
}

// MockCLBTarget 是目标组中的后端：CVM 后端带实例 ID，ENI 后端只有 IP。
type MockCLBTarget struct {
	ID          string
	InstType    string
	CloudInstID string
	IP          string
	Port        int
	Weight      int
}

type mockCLBTargetGroup struct {
	ID          string
	Name        string
	Protocol    string
	Port        int
	HealthCheck map[string]any
	Targets     []MockCLBTarget
}

// mockCLBPolicyState 中 RS 变更立即生效，对应的异步任务查询直接返回 success。
type mockCLBPolicyState struct {
	seq       int
	listeners []*MockCLBListener
	tgs       map[string]*mockCLBTargetGroup
}

func (m *MockHCmServer) registerCLBPolicyRoutes(mux *http.ServeMux) {
	m.clbPolicy = mockCLBPolicyState{tgs: map[string]*mockCLBTargetGroup{}}
	const biz = "/api/v1/cloud/bizs/{bizID}"
	const sysBiz = "/api/v1/cloud/system/bizs/{bizID}"
	mux.HandleFunc("POST "+biz+"/load_balancers/{lbID}/listeners/list", m.handleListenerList)
	mux.HandleFunc("POST "+sysBiz+"/load_balancers/{lbID}/listeners/create", m.handleListenerCreate)
	mux.HandleFunc("PATCH "+biz+"/listeners/{id}", m.handleOK)
	mux.HandleFunc("DELETE "+sysBiz+"/listeners/batch", m.handleListenerDelete)
	mux.HandleFunc("POST "+biz+"/vendors/{vendor}/listeners/{lblID}/rules/list", m.handleRuleList)
	mux.HandleFunc("POST "+sysBiz+"/vendors/{vendor}/listeners/{lblID}/rules/create", m.handleRuleCreate)
	mux.HandleFunc("PATCH "+biz+"/vendors/{vendor}/listeners/{lblID}/rules/{id}", m.handleOK)
	mux.HandleFunc("DELETE "+biz+"/vendors/{vendor}/listeners/{lblID}/rules/batch", m.handleRuleDelete)
	mux.HandleFunc("POST "+biz+"/target_groups/create", m.handleTargetGroupCreate)
	mux.HandleFunc("GET "+biz+"/target_groups/{id}", m.handleTargetGroupGet)
	mux.HandleFunc("DELETE "+biz+"/target_groups/batch", m.handleTargetGroupDelete)
	mux.HandleFunc("PATCH "+biz+"/target_groups/{id}/health_check", m.handleTargetGroupHealthCheck)
	mux.HandleFunc("POST "+biz+"/target_groups/targets/create", m.handleTargetsCreate)
	mux.HandleFunc("DELETE "+sysBiz+"/target_groups/targets/batch", m.handleTargetsDelete)
	mux.HandleFunc("PATCH "+biz+"/targets/weight", m.handleTargetsWeight)
	mux.HandleFunc("POST "+biz+"/task_managements/list", m.handleTaskStates)
}

// CLBListeners 返回 mock 云上指定 CLB（HCM 内部 ID）的监听器快照。
func (m *MockHCmServer) CLBListeners(lbID string) []MockCLBListener {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []MockCLBListener
	for _, l := range m.clbPolicy.listeners {
		if l.LBID == lbID {
			cp := *l
			cp.Rules = slices.Clone(l.Rules)
			out = append(out, cp)
		}
	}
	return out
}

// CLBTargets 返回目标组中的后端快照。
func (m *MockHCmServer) CLBTargets(targetGroupID string) []MockCLBTarget {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if tg, ok := m.clbPolicy.tgs[targetGroupID]; ok {
		return slices.Clone(tg.Targets)
	}
	return nil
}

// CLBTargetGroupCount 返回 mock 云上目标组数量。
func (m *MockHCmServer) CLBTargetGroupCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.clbPolicy.tgs)
}

func (m *MockHCmServer) nextCLBID(prefix string) string {
	m.clbPolicy.seq++
	return fmt.Sprintf("%s-%d", prefix, m.clbPolicy.seq)
}

func (m *MockHCmServer) newCLBTask() string {
	return m.nextCLBID("task")
}

func (m *MockHCmServer) findCLBListener(id string) *MockCLBListener {
	for _, l := range m.clbPolicy.listeners {
		if l.ID == id {
			return l
		}
	}
	return nil
}

func (m *MockHCmServer) handleOK(w http.ResponseWriter, _ *http.Request) {
	writeJSONResp(w, map[string]any{"code": 0, "message": ""})
}

func (m *MockHCmServer) handleListenerList(w http.ResponseWriter, r *http.Request) {
	m.mu.RLock()
	details := []map[string]any{}
	for _, l := range m.clbPolicy.listeners {
		if l.LBID == r.PathValue("lbID") {
			details = append(details, map[string]any{
				"id": l.ID, "cloud_id": "cloud-" + l.ID, "name": l.Name,
				"protocol": l.Protocol, "port": l.Port, "scheduler": l.Scheduler,
				"target_group_id": l.TargetGroupID, "binding_status": "success",
			})
		}
	}
	m.mu.RUnlock()
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{"details": details}})
}

func (m *MockHCmServer) handleListenerCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name          string `json:"name"`
		Protocol      string `json:"protocol"`
		Port          int    `json:"port"`
		Scheduler     string `json:"scheduler"`
		TargetGroupID string `json:"target_group_id"`
		Domain        string `json:"domain"`
		URL           string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.TargetGroupID == "" {
		writeHCmError(w, 400, "target_group_id is required")
		return
	}
	m.mu.Lock()
	for _, l := range m.clbPolicy.listeners {
		if l.LBID == r.PathValue("lbID") && l.Port == req.Port && (l.Protocol == "UDP") == (req.Protocol == "UDP") {
			m.mu.Unlock()
			writeHCmError(w, 400, fmt.Sprintf("port %d is already in use", req.Port))
			return
		}
	}
	l := &MockCLBListener{
		ID: m.nextCLBID("lbl"), LBID: r.PathValue("lbID"), Name: req.Name,
		Protocol: req.Protocol, Port: req.Port, Scheduler: req.Scheduler,
	}
	if req.Protocol == "HTTP" || req.Protocol == "HTTPS" {
		l.Rules = []MockCLBRule{{
			ID: m.nextCLBID("rule"), Domain: req.Domain, URL: req.URL,
			Scheduler: req.Scheduler, TargetGroupID: req.TargetGroupID,
		}}
	} else {
		l.TargetGroupID = req.TargetGroupID
	}
	m.clbPolicy.listeners = append(m.clbPolicy.listeners, l)
	m.mu.Unlock()
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{"ids": []string{l.ID}}})
}

func (m *MockHCmServer) handleListenerDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, l := range m.clbPolicy.listeners {
		if !slices.Contains(req.IDs, l.ID) {
			continue
		}
		tgIDs := []string{l.TargetGroupID}
		for _, rule := range l.Rules {
			tgIDs = append(tgIDs, rule.TargetGroupID)
		}
		if m.hasWeightedCLBTargets(tgIDs...) {
			writeHCmError(w, 400, "listener "+l.ID+" has targets with non-zero weight")
			return
		}
	}
	m.clbPolicy.listeners = slices.DeleteFunc(m.clbPolicy.listeners, func(l *MockCLBListener) bool {
		return slices.Contains(req.IDs, l.ID)
	})
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{"task_management_id": m.newCLBTask()}})
}

// hasWeightedCLBTargets 对应 bk-hcm 约束：仍挂有非零权重后端的监听器 / 规则不允许删除。
func (m *MockHCmServer) hasWeightedCLBTargets(tgIDs ...string) bool {
	for _, id := range tgIDs {
		tg, ok := m.clbPolicy.tgs[id]
		if ok && slices.ContainsFunc(tg.Targets, func(t MockCLBTarget) bool { return t.Weight != 0 }) {
			return true
		}
	}
	return false
}

func (m *MockHCmServer) handleRuleList(w http.ResponseWriter, r *http.Request) {
	m.mu.RLock()
	details := []map[string]any{}
	if l := m.findCLBListener(r.PathValue("lblID")); l != nil {
		for _, rule := range l.Rules {
			details = append(details, map[string]any{
				"id": rule.ID, "cloud_id": "cloud-" + rule.ID, "domain": rule.Domain, "url": rule.URL,
				"scheduler": rule.Scheduler, "target_group_id": rule.TargetGroupID,
			})
		}
	}
	m.mu.RUnlock()
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{"details": details}})
}

func (m *MockHCmServer) handleRuleCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		URL           string   `json:"url"`
		Domains       []string `json:"domains"`
		TargetGroupID string   `json:"target_group_id"`
		Scheduler     string   `json:"scheduler"`
	}
	err := json.NewDecoder(r.Body).Decode(&in)
	if err != nil || in.URL == "" || len(in.Domains) == 0 || in.TargetGroupID == "" {
		writeHCmError(w, 400, "url, domains and target_group_id are required")
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.findCLBListener(r.PathValue("lblID"))
	if l == nil {
		writeHCmError(w, 404, "listener not found")
		return
	}
	l.Rules = append(l.Rules, MockCLBRule{
		ID: m.nextCLBID("rule"), Domain: in.Domains[0], URL: in.URL, Scheduler: in.Scheduler, TargetGroupID: in.TargetGroupID,
	})
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{}})
}

func (m *MockHCmServer) handleRuleDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RuleIDs []string `json:"rule_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.RuleIDs) == 0 {
		writeHCmError(w, 400, "rule_ids is required")
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	l := m.findCLBListener(r.PathValue("lblID"))
	if l == nil {
		m.handleOK(w, r)
		return
	}
	for _, rule := range l.Rules {
		if slices.Contains(req.RuleIDs, rule.ID) && m.hasWeightedCLBTargets(rule.TargetGroupID) {
			writeHCmError(w, 400, "rule "+rule.ID+" has targets with non-zero weight")
			return
		}
	}
	l.Rules = slices.DeleteFunc(l.Rules, func(rule MockCLBRule) bool { return slices.Contains(req.RuleIDs, rule.ID) })
	m.handleOK(w, r)
}

func (m *MockHCmServer) handleTargetGroupCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string         `json:"name"`
		Protocol    string         `json:"protocol"`
		Port        int            `json:"port"`
		HealthCheck map[string]any `json:"health_check"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}
	m.mu.Lock()
	tg := &mockCLBTargetGroup{
		ID: m.nextCLBID("tg"), Name: req.Name, Protocol: req.Protocol, Port: req.Port, HealthCheck: req.HealthCheck,
	}
	m.clbPolicy.tgs[tg.ID] = tg
	m.mu.Unlock()
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{"ids": []string{tg.ID}}})
}

func (m *MockHCmServer) handleTargetGroupGet(w http.ResponseWriter, r *http.Request) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	tg, ok := m.clbPolicy.tgs[r.PathValue("id")]
	if !ok {
		writeJSONResp(w, map[string]any{"code": 404, "message": "target group not found"})
		return
	}
	targets := []map[string]any{}
	for _, t := range tg.Targets {
		// 与线上 bk-hcm 一致：ENI 后端只回填 ip，private_ip_address 为空数组
		privateIPs := []string{t.IP}
		if t.InstType == "ENI" {
			privateIPs = []string{}
		}
		targets = append(targets, map[string]any{
			"id": t.ID, "inst_type": t.InstType, "cloud_inst_id": t.CloudInstID, "ip": t.IP, "port": t.Port,
			"weight": t.Weight, "target_group_id": tg.ID, "private_ip_address": privateIPs,
		})
	}
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{
		"id": tg.ID, "name": tg.Name, "protocol": tg.Protocol, "port": tg.Port, "target_list": targets,
	}})
}

func (m *MockHCmServer) handleTargetGroupDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	m.mu.Lock()
	for _, id := range req.IDs {
		delete(m.clbPolicy.tgs, id)
	}
	m.mu.Unlock()
	m.handleOK(w, r)
}

func (m *MockHCmServer) handleTargetGroupHealthCheck(w http.ResponseWriter, r *http.Request) {
	var req struct {
		HealthCheck map[string]any `json:"health_check"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	m.mu.Lock()
	if tg, ok := m.clbPolicy.tgs[r.PathValue("id")]; ok {
		tg.HealthCheck = req.HealthCheck
	}
	m.mu.Unlock()
	m.handleOK(w, r)
}

func (m *MockHCmServer) handleTargetsCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetGroups []struct {
			TargetGroupID string `json:"target_group_id"`
			Targets       []struct {
				InstType    string `json:"inst_type"`
				CloudInstID string `json:"cloud_inst_id"`
				IP          string `json:"ip"`
				Port        int    `json:"port"`
				Weight      int    `json:"weight"`
			} `json:"targets"`
		} `json:"target_groups"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}
	for _, g := range req.TargetGroups {
		for _, t := range g.Targets {
			if t.IP == "" {
				writeHCmError(w, 400, "ip is required")
				return
			}
		}
	}
	m.mu.Lock()
	// 与线上 bk-hcm 一致：目标组中已存在同 IP:端口 的后端时整批拒绝（code=2000011 has exist）
	for _, g := range req.TargetGroups {
		tg, ok := m.clbPolicy.tgs[g.TargetGroupID]
		if !ok {
			continue
		}
		for _, t := range g.Targets {
			if slices.ContainsFunc(tg.Targets, func(e MockCLBTarget) bool { return e.IP == t.IP && e.Port == t.Port }) {
				m.mu.Unlock()
				writeJSONResp(w, map[string]any{
					"code": 2000011, "message": fmt.Sprintf("targetGroupID: %s, cloudInstIDs: [] has exist", tg.ID),
				})
				return
			}
		}
	}
	for _, g := range req.TargetGroups {
		tg, ok := m.clbPolicy.tgs[g.TargetGroupID]
		if !ok {
			continue
		}
		for _, t := range g.Targets {
			tg.Targets = append(tg.Targets, MockCLBTarget{
				ID: m.nextCLBID("target"), InstType: t.InstType, CloudInstID: t.CloudInstID, IP: t.IP,
				Port: t.Port, Weight: t.Weight,
			})
		}
	}
	task := m.newCLBTask()
	m.mu.Unlock()
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{"task_management_id": task}})
}

func (m *MockHCmServer) handleTargetsDelete(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetIDs []string `json:"target_ids"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	m.mu.Lock()
	for _, tg := range m.clbPolicy.tgs {
		tg.Targets = slices.DeleteFunc(tg.Targets, func(t MockCLBTarget) bool { return slices.Contains(req.TargetIDs, t.ID) })
	}
	task := m.newCLBTask()
	m.mu.Unlock()
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{"task_management_id": task}})
}

func (m *MockHCmServer) handleTargetsWeight(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TargetIDs []string `json:"target_ids"`
		NewWeight int      `json:"new_weight"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	m.mu.Lock()
	for _, tg := range m.clbPolicy.tgs {
		for i := range tg.Targets {
			if slices.Contains(req.TargetIDs, tg.Targets[i].ID) {
				tg.Targets[i].Weight = req.NewWeight
			}
		}
	}
	task := m.newCLBTask()
	m.mu.Unlock()
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{"task_management_id": task}})
}

func (m *MockHCmServer) handleTaskStates(w http.ResponseWriter, r *http.Request) {
	rules, err := decodeFilterRules(r)
	if err != nil {
		writeHCmError(w, 400, "invalid JSON")
		return
	}
	ids := rules["id"]
	details := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		details = append(details, map[string]any{"id": id, "state": "success"})
	}
	writeJSONResp(w, map[string]any{"code": 0, "data": map[string]any{"details": details}})
}
