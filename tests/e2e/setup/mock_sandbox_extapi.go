package setup

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/extapi/txcmdb"
)

type sandboxCondition struct {
	Operator string   `json:"operator"`
	Value    []string `json:"value"`
}

func sandboxContainerRecord(container *txcmdb.Container) map[string]any {
	ips := []map[string]string{}
	for _, ip := range container.IPs {
		ips = append(ips, map[string]string{"ip": ip})
	}
	return map[string]any{"serverId": container.ServerID, "serverAssetId": container.AssetID,
		"innerServerIpv4": ips}
}

func (m *MockSandboxServer) serveCMDB(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("X-App-Id") == "" ||
		r.Header.Get("X-Signature") == "" || r.Header.Get("X-Timestamp") == "" {
		http.Error(w, "内部 CMDB 请求缺少签名", http.StatusUnauthorized)
		return
	}
	queryPath := strings.HasPrefix(r.URL.Path, "/cmdb-service-federal-query/")
	if queryPath {
		var query struct {
			Condition    map[string]sandboxCondition `json:"condition"`
			ResultColumn []string                    `json:"resultColumn"`
		}
		if !sandboxDecode(w, r, &query) {
			return
		}
		list := []any{}
		switch r.URL.Path {
		case "/cmdb-service-federal-query/queryContainerByBaseCondition":
			condition := query.Condition["serverAssetId"]
			if len(condition.Value) != 1 || condition.Operator != "IN" {
				http.Error(w, "必须精确查询固资", 400)
				return
			}
			asset := condition.Value[0]
			if container := m.containers[asset]; container != nil {
				list = append(list, sandboxContainerRecord(container))
			}
			m.calls = append(m.calls, SandboxCall{Action: "cmdb.query", AssetID: asset,
				Body: map[string]any{"resultColumn": query.ResultColumn}})
		case "/cmdb-service-federal-query/queryVirtualMachineByBaseCondition":
			condition := query.Condition["serverIp"]
			if len(condition.Value) != 1 || condition.Value[0] != "10.200.0.10" {
				http.Error(w, "母机 IP 不匹配", 400)
				return
			}
			list = append(list, map[string]any{"serverAssetId": "PARENT-E2E-ASSET"})
			m.calls = append(m.calls, SandboxCall{Action: "cmdb.parent", IP: condition.Value[0]})
		default:
			http.NotFound(w, r)
			return
		}
		sandboxJSON(w, 200, map[string]any{"code": "0", "data": map[string]any{"list": list}})
		return
	}
	var body struct {
		Operator  string           `json:"operator"`
		Data      []map[string]any `json:"data"`
		Condition []struct {
			AssetID   string   `json:"serverAssetId"`
			ServerID  int64    `json:"serverId"`
			IP        string   `json:"ip"`
			Addresses []string `json:"addressList"`
			Assets    []string `json:"assetIdList"`
			Version   string   `json:"ipVersionEnum"`
			Device    string   `json:"deviceType"`
		} `json:"condition"`
	}
	if !sandboxDecode(w, r, &body) {
		return
	}
	if body.Operator == "" {
		http.Error(w, "缺少操作人", 400)
		return
	}
	var container *txcmdb.Container
	call := SandboxCall{Operator: body.Operator}
	switch r.URL.Path {
	case "/cmdb-service-container-domain/addContainer":
		if len(body.Data) != 1 {
			http.Error(w, "必须单条新增", 400)
			return
		}
		row := body.Data[0]
		asset, _ := row["serverAssetId"].(string)
		if asset == "" || m.containers[asset] != nil {
			http.Error(w, "固资为空或重复", http.StatusConflict)
			return
		}
		container = &txcmdb.Container{AssetID: asset, ServerID: 10000 + int64(len(m.calls))}
		m.containers[asset] = container
		call.Action, call.AssetID, call.Body = "cmdb.add", asset, row
	case "/cmdb-service-network-domain/addIpv4EquipmentRelationForBG":
		if len(body.Data) != 1 {
			http.Error(w, "必须单条绑定", 400)
			return
		}
		row := body.Data[0]
		assets, ok := row["assetId"].([]any)
		ip, _ := row["ip"].(string)
		if !ok || len(assets) != 1 || ip == "" {
			http.Error(w, "绑定条件为空", 400)
			return
		}
		asset, ok := assets[0].(string)
		if !ok || m.containers[asset] == nil {
			http.Error(w, "固资不存在", 400)
			return
		}
		container = m.containers[asset]
		container.IPs = []string{ip}
		call.Action, call.AssetID, call.IP = "cmdb.bind", asset, ip
	case "/cmdb-service-network-domain/deleteIpv4EquipmentRelationForBG":
		if len(body.Condition) != 1 {
			http.Error(w, "必须单条解绑", 400)
			return
		}
		row := body.Condition[0]
		if len(row.Assets) != 1 || len(row.Addresses) != 1 || row.IP != row.Addresses[0] ||
			row.Version != "IPV4" || row.Device != "SERVER" {
			http.Error(w, "解绑条件必须精确", 400)
			return
		}
		container = m.containers[row.Assets[0]]
		if container == nil || len(container.IPs) != 1 || container.IPs[0] != row.IP {
			http.Error(w, "绑定资产不匹配", 400)
			return
		}
		container.IPs = nil
		call.Action, call.AssetID, call.IP = "cmdb.unbind", container.AssetID, row.IP
	case "/cmdb-service-container-domain/deleteContainer":
		if len(body.Condition) != 1 {
			http.Error(w, "必须单条删除", 400)
			return
		}
		row := body.Condition[0]
		container = m.containers[row.AssetID]
		if container == nil || row.ServerID != container.ServerID || len(container.IPs) != 0 {
			http.Error(w, "资产未解绑或标识不匹配", http.StatusConflict)
			return
		}
		delete(m.containers, row.AssetID)
		for _, obj := range m.instances {
			status, _ := obj.Object["status"].(map[string]any)
			ip, _ := status["sandboxIP"].(string)
			asset, err := txcmdb.AssetIDForIP(ip)
			if err == nil && asset == row.AssetID {
				m.removed[asset] = ip
				call.IP = ip
			}
		}
		call.Action, call.AssetID = "cmdb.delete", row.AssetID
	default:
		http.NotFound(w, r)
		return
	}
	m.calls = append(m.calls, call)
	sandboxJSON(w, 200, map[string]any{"code": "0", "data": map[string]any{"errorRows": 0, "result": []any{
		map[string]any{"code": "0", "data": sandboxContainerRecord(container)},
	}}})
}

func sandboxOperator(w http.ResponseWriter, r *http.Request) string {
	var auth map[string]string
	if err := json.Unmarshal([]byte(r.Header.Get("X-Bkapi-Authorization")), &auth); err != nil ||
		auth["bk_app_code"] == "" || auth["bk_app_secret"] == "" || auth["bk_username"] == "" {
		http.Error(w, "缺少网关应用凭证或操作人", http.StatusUnauthorized)
		return ""
	}
	return auth["bk_username"]
}

func (m *MockSandboxServer) serveBKCC(w http.ResponseWriter, r *http.Request) {
	operator := sandboxOperator(w, r)
	if operator == "" {
		return
	}
	var query struct {
		Filter struct {
			Rules []struct{ Field, Operator, Value string } `json:"rules"`
		} `json:"host_property_filter"`
	}
	if !sandboxDecode(w, r, &query) {
		return
	}
	rules := query.Filter.Rules
	if len(rules) != 1 || rules[0].Field != "bk_host_innerip" || rules[0].Operator != "equal" {
		http.Error(w, "BKCC 必须精确查询 IP", 400)
		return
	}
	ip := rules[0].Value
	asset, err := txcmdb.AssetIDForIP(ip)
	if err != nil {
		http.Error(w, "非法 IP", 400)
		return
	}
	info := []any{}
	action := "bkcc.query"
	if container := m.containers[asset]; container != nil {
		if len(container.IPs) == 1 && container.IPs[0] == ip {
			info = append(info, map[string]any{"bk_host_id": container.ServerID, "bk_host_innerip": ip, "bk_asset_id": asset})
		}
	} else if m.removed[asset] != "" {
		m.removalChecks[ip]++
		if m.removalChecks[ip] == 1 {
			info = append(info, map[string]any{"bk_host_id": 1, "bk_host_innerip": ip, "bk_asset_id": asset})
			action = "bkcc.stale"
		} else {
			action = "bkcc.empty"
		}
	}
	m.calls = append(m.calls, SandboxCall{Action: action, IP: ip, AssetID: asset, Operator: operator})
	sandboxJSON(w, 200, map[string]any{"result": true, "code": 0,
		"data": map[string]any{"count": len(info), "info": info}})
}

func (m *MockSandboxServer) serveSOPS(w http.ResponseWriter, r *http.Request) {
	operator := sandboxOperator(w, r)
	if operator == "" {
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 6 || parts[2] != "prod" {
		http.NotFound(w, r)
		return
	}
	action := parts[3]
	var id string
	if action == "operate_node" {
		if parts[4] != "5001454" {
			http.NotFound(w, r)
			return
		}
		id = parts[5]
	} else {
		if parts[5] != "5001454" {
			http.NotFound(w, r)
			return
		}
		id = parts[4]
	}
	var body struct {
		Scope      string            `json:"scope"`
		Source     string            `json:"template_source"`
		Constants  map[string]string `json:"constants"`
		NodeID     string            `json:"node_id"`
		NodeAction string            `json:"action"`
	}
	if r.Method == http.MethodPost {
		if !sandboxDecode(w, r, &body) {
			return
		}
	} else {
		body.Scope = r.URL.Query().Get("scope")
	}
	if body.Scope != "project" {
		http.Error(w, "scope 必须为 project", 400)
		return
	}
	call := SandboxCall{Action: "sops." + action, Name: id, Operator: operator, Scope: body.Scope}
	switch action {
	case "create_task":
		if id != "80337" || r.Method != http.MethodPost || body.Source != "business" ||
			body.Constants["${password}"] != SandboxE2EPassword {
			http.Error(w, "交付模板或密钥不匹配", 400)
			return
		}
		ip := body.Constants["${ip_list}"]
		asset, err := txcmdb.AssetIDForIP(ip)
		container := m.containers[asset]
		if err != nil || container == nil || len(container.IPs) != 1 || container.IPs[0] != ip {
			http.Error(w, "主机未完成固资绑定", http.StatusConflict)
			return
		}
		id = strconv.Itoa(80000 + len(m.tasks) + 1)
		m.tasks[id] = &sandboxTask{IP: ip, AssetID: asset}
		call.Name, call.IP, call.AssetID = id, ip, asset
		call.Constants = body.Constants
		call.Constants["${password}"] = "[REDACTED]"
		m.calls = append(m.calls, call)
		sandboxJSON(w, 200, map[string]any{"result": true, "data": map[string]any{
			"task_id": 80000 + len(m.tasks), "task_url": "http://sops-e2e/task/" + id}})
	case "get_task_status", "start_task":
		task := m.tasks[id]
		if task == nil {
			http.NotFound(w, r)
			return
		}
		call.IP, call.AssetID = task.IP, task.AssetID
		if action == "start_task" {
			if r.Method != http.MethodPost {
				http.Error(w, "启动必须 POST", http.StatusMethodNotAllowed)
				return
			}
			task.Started = true
			task.Failed = m.sopsFailure || m.sopsFailures > 0
			if m.sopsFailures > 0 {
				m.sopsFailures--
			}
			m.calls = append(m.calls, call)
			sandboxJSON(w, 200, map[string]any{"result": true})
			return
		}
		state := "CREATED"
		if task.Started {
			state = "FINISHED"
			if task.Failed {
				state = "FAILED"
			}
		}
		data := map[string]any{"id": "root-" + id, "state": state}
		if state == "FAILED" {
			nodeID := "node-agent-" + id
			data["children"] = map[string]any{
				"node-pwd": map[string]any{
					"id": "node-pwd", "name": "修改密码", "state": "FINISHED", "retry": 0, "children": map[string]any{},
				},
				nodeID: map[string]any{
					"id": nodeID, "name": "蓝鲸-Agent安装", "state": "FAILED", "retry": task.Retries, "children": map[string]any{},
				},
			}
		}
		call.Body = map[string]any{"state": state}
		m.calls = append(m.calls, call)
		sandboxJSON(w, 200, map[string]any{"result": true, "data": data})
	case "operate_node":
		if r.Method != http.MethodPost || r.URL.Query().Get("scope") != "project" {
			http.Error(w, "operate_node 必须 POST 且带 scope=project", http.StatusBadRequest)
			return
		}
		task := m.tasks[id]
		if task == nil {
			http.NotFound(w, r)
			return
		}
		wantNodeID := "node-agent-" + id
		if !task.Started || !task.Failed || body.NodeAction != "retry" || body.NodeID != wantNodeID {
			http.Error(w, "仅允许对失败节点发起 retry", http.StatusBadRequest)
			return
		}
		task.Retries++
		task.Failed = m.sopsFailure || m.sopsFailures > 0
		if m.sopsFailures > 0 {
			m.sopsFailures--
		}
		call.IP, call.AssetID = task.IP, task.AssetID
		call.Body = map[string]any{"node_id": body.NodeID, "action": body.NodeAction}
		m.calls = append(m.calls, call)
		sandboxJSON(w, 200, map[string]any{"result": true, "data": "success", "code": 0})
	case "get_template_info":
		if id != "80337" {
			http.NotFound(w, r)
			return
		}
		m.calls = append(m.calls, call)
		sandboxJSON(w, 200, map[string]any{"result": true, "data": map[string]any{
			"pipeline_tree": map[string]any{"constants": map[string]any{}}}})
	default:
		http.Error(w, fmt.Sprintf("未实现 SOPS 接口 %s", action), 404)
	}
}
