package setup

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// JOB 作业 / 主机状态（与 pkg/extapi/job 一致）。
const (
	mockJOBStatusRunning     = 2
	mockJOBStatusSuccess     = 3
	mockJOBStatusFailed      = 4
	mockJOBHostStatusSuccess = 9
	mockJOBHostStatusFailed  = 4
)

// MockJOBKind 作业类型。
type MockJOBKind string

// 作业类型取值。
const (
	MockJOBScript   MockJOBKind = "script"
	MockJOBTransfer MockJOBKind = "transfer"
	MockJOBPush     MockJOBKind = "push_config"
)

// MockJOBHost 作业目标主机。
type MockJOBHost struct {
	HostID  int64
	CloudID int64
	IP      string
}

// MockJOBRule 脚本正文（或分发 / 下发作业名）含 Fragment 时，命中主机以 ExitCode 失败并输出 Log。
// HostID / HostIP 非零值时只作用于按该主机 ID / IP 寻址的主机；Times 为 0 表示一直生效。
// HostStatus 非零时替代默认失败状态（如 102 脚本执行超时）；LogErr 为 true 时该作业的日志查询返回 5xx。
type MockJOBRule struct {
	Fragment   string
	HostID     int64
	HostIP     string
	ExitCode   int
	HostStatus int
	Log        string
	LogErr     bool
	Times      int
}

// MockJOBInstance 一次作业提交的记录（脚本与配置文件内容已 base64 解码）。
type MockJOBInstance struct {
	ID         int64
	Name       string
	Kind       MockJOBKind
	BizID      string
	Script     string
	TargetPath string
	Files      map[string]string
	Source     map[string]any
	Hosts      []MockJOBHost
	CreateTime int64

	polls    int
	failures map[int]MockJOBRule
}

// mockJOB 内存版蓝鲸作业平台：脚本执行与作业查询为 v4 接口，文件分发与配置下发为 v3 接口。
// 不执行真实脚本，作业默认成功；可配置「前 N 次状态查询仍在运行」与按脚本片段失败。
type mockJOB struct {
	mu           sync.Mutex
	nextID       int64
	jobs         []*MockJOBInstance
	rules        []MockJOBRule
	runningPolls int
}

func (m *MockExtAPIServer) registerJOBRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/jobv3-cloud/{stage}/api/v4/fast_execute_script", m.handleJOBExecuteScript)
	mux.HandleFunc("POST /api/jobv3-cloud/{stage}/api/v3/fast_transfer_file/", m.handleJOBTransferFile)
	mux.HandleFunc("POST /api/jobv3-cloud/{stage}/api/v3/push_config_file/", m.handleJOBPushConfig)
	mux.HandleFunc("GET /api/jobv3-cloud/{stage}/api/v4/get_job_instance_status", m.handleJOBStatus)
	mux.HandleFunc("POST /api/jobv3-cloud/{stage}/api/v4/batch_get_job_instance_execute_object_log",
		m.handleJOBExecuteObjectLog)
	mux.HandleFunc("GET /api/jobv3-cloud/{stage}/api/v4/get_job_instance_list", m.handleJOBList)
}

// writeJOBv4 按 JOB v4 信封响应：成功为 {"data": ...}。
func writeJOBv4(w http.ResponseWriter, data any) {
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"data": data})
}

// writeJOBv4Error 按 JOB v4 信封响应失败：非 2xx + {"error": {code, message}}。
func writeJOBv4Error(w http.ResponseWriter, status int, code, message string) {
	writeExtAPIJSON(w, status, map[string]any{"error": map[string]any{"code": code, "message": message}})
}

// mockJOBExecuteObject v4 结果项中的执行对象（主机）。
func mockJOBExecuteObject(h MockJOBHost) map[string]any {
	return map[string]any{
		"type": 1, "resource_id": strconv.FormatInt(h.HostID, 10),
		"host": map[string]any{"bk_host_id": h.HostID, "bk_cloud_id": h.CloudID, "ip": h.IP},
	}
}

// JOBReset 清空作业记录与规则。
func (m *MockExtAPIServer) JOBReset() {
	m.job.mu.Lock()
	defer m.job.mu.Unlock()
	m.job.jobs, m.job.rules, m.job.runningPolls = nil, nil, 0
}

// JOBSetRunningPolls 之后提交的作业在前 n 次状态查询中保持运行中。
func (m *MockExtAPIServer) JOBSetRunningPolls(n int) {
	m.job.mu.Lock()
	defer m.job.mu.Unlock()
	m.job.runningPolls = n
}

// JOBAddRule 追加一条失败规则。
func (m *MockExtAPIServer) JOBAddRule(rule MockJOBRule) {
	m.job.mu.Lock()
	defer m.job.mu.Unlock()
	m.job.rules = append(m.job.rules, rule)
}

// JOBInstances 返回作业记录副本（按提交顺序）。
func (m *MockExtAPIServer) JOBInstances() []MockJOBInstance {
	m.job.mu.Lock()
	defer m.job.mu.Unlock()
	out := make([]MockJOBInstance, 0, len(m.job.jobs))
	for _, j := range m.job.jobs {
		out = append(out, *j)
	}
	return out
}

// JOBInstancesByPrefix 返回作业名以 prefix 开头的记录（作业名形如 bkenv-{task_id}-{step}）。
func (m *MockExtAPIServer) JOBInstancesByPrefix(prefix string) []MockJOBInstance {
	var out []MockJOBInstance
	for _, j := range m.JOBInstances() {
		if strings.HasPrefix(j.Name, prefix) {
			out = append(out, j)
		}
	}
	return out
}

type mockJOBCloudIP struct {
	CloudID int64  `json:"bk_cloud_id"`
	IP      string `json:"ip"`
}

// mockJOBTargetServer v3 target_server；也用于 v4 日志接口的 host_id_list / ip_list。
type mockJOBTargetServer struct {
	HostIDList []int64          `json:"host_id_list"`
	IPList     []mockJOBCloudIP `json:"ip_list"`
}

func (t mockJOBTargetServer) hosts() []MockJOBHost {
	hosts := make([]MockJOBHost, 0, len(t.HostIDList)+len(t.IPList))
	for _, id := range t.HostIDList {
		hosts = append(hosts, MockJOBHost{HostID: id})
	}
	for _, h := range t.IPList {
		hosts = append(hosts, MockJOBHost{CloudID: h.CloudID, IP: h.IP})
	}
	return hosts
}

// mockJOBExecuteTarget v4 execute_target。
type mockJOBExecuteTarget struct {
	HostList []struct {
		HostID int64 `json:"bk_host_id"`
		mockJOBCloudIP
	} `json:"host_list"`
}

func (t mockJOBExecuteTarget) hosts() []MockJOBHost {
	hosts := make([]MockJOBHost, 0, len(t.HostList))
	for _, h := range t.HostList {
		if h.HostID > 0 {
			hosts = append(hosts, MockJOBHost{HostID: h.HostID})
			continue
		}
		hosts = append(hosts, MockJOBHost{CloudID: h.CloudID, IP: h.IP})
	}
	return hosts
}

type mockJOBSubmit struct {
	ScopeID        string               `json:"bk_scope_id"`
	TaskName       string               `json:"task_name"`
	ScriptContent  string               `json:"script_content"`
	FileTargetPath string               `json:"file_target_path"`
	FileSourceList []map[string]any     `json:"file_source_list"`
	FileList       []map[string]string  `json:"file_list"`
	TargetServer   mockJOBTargetServer  `json:"target_server"`
	ExecuteTarget  mockJOBExecuteTarget `json:"execute_target"`
}

// decodeJOBV3Submit 解析 v3 提交类请求；失败按 v3 信封返回业务码。
func (m *MockExtAPIServer) decodeJOBV3Submit(w http.ResponseWriter, r *http.Request) (*mockJOBSubmit, bool) {
	if !m.requireJOBAuth(w, r) {
		return nil, false
	}
	var body mockJOBSubmit
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 1244001, "result": false, "message": err.Error()})
		return nil, false
	}
	if len(body.TargetServer.hosts()) == 0 {
		writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 1244002, "result": false, "message": "no target"})
		return nil, false
	}
	return &body, true
}

func (m *MockExtAPIServer) handleJOBExecuteScript(w http.ResponseWriter, r *http.Request) {
	if !m.requireJOBAuth(w, r) {
		return
	}
	var body mockJOBSubmit
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJOBv4Error(w, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
		return
	}
	hosts := body.ExecuteTarget.hosts()
	if len(hosts) == 0 {
		writeJOBv4Error(w, http.StatusBadRequest, "INVALID_ARGUMENT", "execute_target is empty")
		return
	}
	script, err := base64.StdEncoding.DecodeString(body.ScriptContent)
	if err != nil {
		writeJOBv4Error(w, http.StatusBadRequest, "INVALID_ARGUMENT", "bad base64")
		return
	}
	inst := m.submitJOB(&MockJOBInstance{
		Name: body.TaskName, Kind: MockJOBScript, BizID: body.ScopeID, Script: string(script), Hosts: hosts,
	})
	writeJOBv4(w, mockJOBSubmitData(inst))
}

func (m *MockExtAPIServer) handleJOBTransferFile(w http.ResponseWriter, r *http.Request) {
	body, ok := m.decodeJOBV3Submit(w, r)
	if !ok {
		return
	}
	var source map[string]any
	if len(body.FileSourceList) > 0 {
		source = body.FileSourceList[0]
	}
	inst := m.submitJOB(&MockJOBInstance{
		Name: body.TaskName, Kind: MockJOBTransfer, BizID: body.ScopeID, TargetPath: body.FileTargetPath,
		Source: source, Hosts: body.TargetServer.hosts(),
	})
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 0, "result": true, "data": mockJOBSubmitData(inst)})
}

func (m *MockExtAPIServer) handleJOBPushConfig(w http.ResponseWriter, r *http.Request) {
	body, ok := m.decodeJOBV3Submit(w, r)
	if !ok {
		return
	}
	files := make(map[string]string, len(body.FileList))
	for _, f := range body.FileList {
		content, err := base64.StdEncoding.DecodeString(f["content"])
		if err != nil {
			writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 1244001, "result": false, "message": "bad base64"})
			return
		}
		files[f["file_name"]] = string(content)
	}
	inst := m.submitJOB(&MockJOBInstance{
		Name: body.TaskName, Kind: MockJOBPush, BizID: body.ScopeID, TargetPath: body.FileTargetPath,
		Files: files, Hosts: body.TargetServer.hosts(),
	})
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 0, "result": true, "data": mockJOBSubmitData(inst)})
}

func mockJOBSubmitData(inst *MockJOBInstance) map[string]any {
	return map[string]any{
		"job_instance_id": inst.ID, "job_instance_name": inst.Name, "step_instance_id": inst.ID*10 + 1,
	}
}

// submitJOB 登记作业并按规则预先决定各主机结果。
func (m *MockExtAPIServer) submitJOB(inst *MockJOBInstance) *MockJOBInstance {
	j := m.job
	j.mu.Lock()
	j.nextID++
	inst.ID = 1000 + j.nextID
	inst.CreateTime = time.Now().UnixMilli()
	inst.polls = j.runningPolls
	inst.failures = map[int]MockJOBRule{}
	matchText := inst.Script + "\n" + inst.Name
	for i := range j.rules {
		rule := &j.rules[i]
		if rule.Times < 0 || !strings.Contains(matchText, rule.Fragment) {
			continue
		}
		hit := false
		for idx, h := range inst.Hosts {
			if (rule.HostIP != "" && rule.HostIP != h.IP) || (rule.HostID != 0 && rule.HostID != h.HostID) {
				continue
			}
			if _, done := inst.failures[idx]; !done {
				inst.failures[idx] = *rule
				hit = true
			}
		}
		if hit && rule.Times > 0 {
			if rule.Times--; rule.Times == 0 {
				rule.Times = -1
			}
		}
	}
	j.jobs = append(j.jobs, inst)
	j.mu.Unlock()
	return inst
}

func (j *mockJOB) find(id int64) *MockJOBInstance {
	for _, inst := range j.jobs {
		if inst.ID == id {
			return inst
		}
	}
	return nil
}

func (m *MockExtAPIServer) handleJOBStatus(w http.ResponseWriter, r *http.Request) {
	if !m.requireJOBAuth(w, r) {
		return
	}
	id, _ := strconv.ParseInt(r.URL.Query().Get("job_instance_id"), 10, 64)
	j := m.job
	j.mu.Lock()
	defer j.mu.Unlock()
	inst := j.find(id)
	if inst == nil {
		writeJOBv4Error(w, http.StatusNotFound, "NOT_FOUND", "job not found")
		return
	}
	if inst.polls > 0 {
		inst.polls--
		writeJOBv4(w, map[string]any{
			"finished":     false,
			"job_instance": map[string]any{"job_instance_id": inst.ID, "status": mockJOBStatusRunning},
			"step_instance_list": []any{map[string]any{
				"step_instance_id": inst.ID*10 + 1, "status": mockJOBStatusRunning,
			}},
		})
		return
	}
	status := mockJOBStatusSuccess
	hosts := make([]any, 0, len(inst.Hosts))
	for idx, h := range inst.Hosts {
		result := map[string]any{
			"execute_object": mockJOBExecuteObject(h), "status": mockJOBHostStatusSuccess, "exit_code": 0,
		}
		if rule, failed := inst.failures[idx]; failed {
			status = mockJOBStatusFailed
			result["status"], result["exit_code"] = mockJOBHostStatusFailed, rule.ExitCode
			if rule.HostStatus != 0 {
				result["status"] = rule.HostStatus
			}
		}
		hosts = append(hosts, result)
	}
	writeJOBv4(w, map[string]any{
		"finished":     true,
		"job_instance": map[string]any{"job_instance_id": inst.ID, "status": status},
		"step_instance_list": []any{map[string]any{
			"step_instance_id": inst.ID*10 + 1, "status": status, "step_execute_object_result_list": hosts,
		}},
	})
}

// handleJOBExecuteObjectLog host_id_list 非空时忽略 ip_list（与 JOB v4 一致）。
func (m *MockExtAPIServer) handleJOBExecuteObjectLog(w http.ResponseWriter, r *http.Request) {
	if !m.requireJOBAuth(w, r) {
		return
	}
	var body struct {
		JobInstanceID int64 `json:"job_instance_id"`
		mockJOBTargetServer
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJOBv4Error(w, http.StatusBadRequest, "INVALID_ARGUMENT", err.Error())
		return
	}
	if len(body.HostIDList) > 0 {
		body.IPList = nil
	}
	j := m.job
	j.mu.Lock()
	defer j.mu.Unlock()
	inst := j.find(body.JobInstanceID)
	if inst != nil {
		for _, rule := range inst.failures {
			if rule.LogErr {
				writeJOBv4Error(w, http.StatusBadGateway, "INTERNAL", "mock log backend unavailable")
				return
			}
		}
	}
	logs := []any{}
	if inst != nil {
		want := body.hosts()
		for idx, h := range inst.Hosts {
			if !mockJOBHostIn(h, want) {
				continue
			}
			content := ""
			if rule, failed := inst.failures[idx]; failed {
				content = rule.Log
			}
			logs = append(logs, map[string]any{"execute_object": mockJOBExecuteObject(h), "log_content": content})
		}
	}
	writeJOBv4(w, map[string]any{
		"job_instance_id": body.JobInstanceID, "log_type": 1, "script_step_execute_object_logs": logs,
	})
}

func mockJOBHostIn(h MockJOBHost, hosts []MockJOBHost) bool {
	for _, o := range hosts {
		if (h.HostID > 0 && h.HostID == o.HostID) || (h.IP != "" && h.IP == o.IP && h.CloudID == o.CloudID) {
			return true
		}
	}
	return false
}

// handleJOBList name 模糊匹配，结果按从新到老排序（与 JOB v4 一致）。
func (m *MockExtAPIServer) handleJOBList(w http.ResponseWriter, r *http.Request) {
	if !m.requireJOBAuth(w, r) {
		return
	}
	name := r.URL.Query().Get("name")
	j := m.job
	j.mu.Lock()
	defer j.mu.Unlock()
	items := []any{}
	for i := len(j.jobs) - 1; i >= 0; i-- {
		inst := j.jobs[i]
		if name != "" && !strings.Contains(inst.Name, name) {
			continue
		}
		status := mockJOBStatusSuccess
		if inst.polls > 0 {
			status = mockJOBStatusRunning
		} else if len(inst.failures) > 0 {
			status = mockJOBStatusFailed
		}
		items = append(items, map[string]any{
			"job_instance_id": inst.ID, "name": inst.Name, "status": status, "create_time": inst.CreateTime,
		})
	}
	writeJOBv4(w, map[string]any{"job_instance_list": items})
}
