package setup

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// MockExtAPIProject 是 BCS 容器项目 mock 记录。
type MockExtAPIProject struct {
	ProjectID   string
	ProjectCode string
	ProjectName string
	BusinessID  string
	Kind        string
	IsOffline   bool
}

// MockSharedCluster 是 BCS 共享集群 mock 记录。
type MockSharedCluster struct {
	ClusterID   string
	ClusterName string
	Region      string
	Provider    string
}

// MockExtAPIUpdateProjectCall 记录一次 BCS UpdateProject。
type MockExtAPIUpdateProjectCall struct {
	ProjectID  string
	BusinessID string
	Kind       string
	UseBKRes   bool
}

// MockWebConsoleCall 记录一次 BCS create_web_console_sessions 调用。
type MockWebConsoleCall struct {
	ProjectID       string
	ClusterID       string
	Namespace       string
	PodName         string
	ContainerName   string
	Operator        string
	AppCode         string
	SessionTimeout  int64
	ConnIdleTimeout int64
	Command         string
	HasUserCred     bool
}

type mockUserGroup struct {
	ID   int
	Name string
}

// MockExtAPIServer 模拟蓝鲸 APIGW：按 apiName 分发 BCS 项目、蓝盾创建、IAM management 与作业平台。
type MockExtAPIServer struct {
	Server *httptest.Server

	mu                 sync.Mutex
	authorized         []MockExtAPIProject
	sharedClusters     []MockSharedCluster
	created            map[string]MockExtAPIProject
	getDelay           map[string]int
	occupied           map[string]struct{}
	createProjectCount int
	updateCalls        []MockExtAPIUpdateProjectCall
	webConsoleCalls    []MockWebConsoleCall
	lastAuth           map[string]string
	gradeManagers      []string
	userGroups         []string
	userGroupsByGM     map[int][]mockUserGroup
	grantedActions     []string
	members            map[int][]string
	nextGradeID        int
	nextGroupID        int
	failIAM            atomic.Bool
	failUpdate         atomic.Bool
	// authAPI 蓝鲸内部版 auth_api（environment-server 托管用户 access_token）
	authAPI *mockAuthAPI
	// job 蓝鲸作业平台（binary-app 的 cvm 载体执行通道）
	job                 *mockJOB
	jobRequireUserToken atomic.Bool
}

var currentMockExtAPI atomic.Pointer[MockExtAPIServer]

// NewMockExtAPIServer 创建并启动 APIGW mock。
func NewMockExtAPIServer() *MockExtAPIServer {
	return newMockExtAPIServer(false)
}

// NewCurrentMockExtAPIServer 创建 mock 并登记为当前 E2E 轮次实例。
func NewCurrentMockExtAPIServer() *MockExtAPIServer {
	return newMockExtAPIServer(true)
}

// CurrentMockExtAPIServer 返回当前 E2E 轮次的 APIGW mock。
func CurrentMockExtAPIServer() *MockExtAPIServer {
	return currentMockExtAPI.Load()
}

func newMockExtAPIServer(registerAsCurrent bool) *MockExtAPIServer {
	m := &MockExtAPIServer{
		created:        make(map[string]MockExtAPIProject),
		getDelay:       make(map[string]int),
		occupied:       make(map[string]struct{}),
		members:        make(map[int][]string),
		userGroupsByGM: make(map[int][]mockUserGroup),
		nextGradeID:    1,
		nextGroupID:    1,
		authAPI:        newMockAuthAPI(),
		job:            &mockJOB{},
	}
	mux := http.NewServeMux()
	m.registerAuthAPIRoutes(mux)
	m.registerJOBRoutes(mux)
	mux.HandleFunc("GET /api/bcs-api-gateway/{stage}/bcsproject/v1/authorized_projects", m.handleAuthorizedProjects)
	mux.HandleFunc("GET /api/bcs-api-gateway/{stage}/clustermanager/v1/sharedclusters", m.handleSharedClusters)
	mux.HandleFunc("GET /api/bcs-api-gateway/{stage}/bcsproject/v1/projects/{id}", m.handleGetProject)
	mux.HandleFunc("PUT /api/bcs-api-gateway/{stage}/bcsproject/v1/projects/{id}", m.handleUpdateProject)
	mux.HandleFunc(
		"POST /api/bcs-api-gateway/{stage}/system/webconsole/api/portal/"+
			"projects/{project}/clusters/{cluster}/web_console/sessions/",
		m.handleCreateWebConsoleSession,
	)
	mux.HandleFunc("POST /api/devops/{stage}/v4/apigw-user/projects/project_create", m.handleCreateProject)
	mux.HandleFunc("POST /api/bk-iam/{stage}/api/v1/open/management/grade_managers/", m.handleCreateGradeManager)
	mux.HandleFunc("GET /api/bk-iam/{stage}/api/v1/open/management/grade_managers/", m.handleListGradeManagers)
	mux.HandleFunc(
		"POST /api/bk-iam/{stage}/api/v2/open/management/systems/{system}/grade_managers/{id}/groups/",
		m.handleCreateUserGroups,
	)
	mux.HandleFunc(
		"GET /api/bk-iam/{stage}/api/v2/open/management/systems/{system}/grade_managers/{id}/groups/",
		m.handleListUserGroups,
	)
	mux.HandleFunc("POST /api/bk-iam/{stage}/api/v1/open/management/groups/{id}/policies/", m.handleGrantPolicies)
	mux.HandleFunc(
		"POST /api/bk-iam/{stage}/api/v2/open/management/systems/{system}/groups/{id}/members/",
		m.handleAddMembers,
	)
	mux.HandleFunc(
		"GET /api/bk-iam/{stage}/api/v2/open/management/systems/{system}/groups/{id}/members/",
		m.handleListMembers,
	)
	mux.HandleFunc(
		"DELETE /api/bk-iam/{stage}/api/v2/open/management/systems/{system}/groups/{id}/members/",
		m.handleDeleteMembers,
	)
	mux.HandleFunc("POST /api/bk-cmdb/{stage}/api/v3/open/biz/search/0", m.handleSearchBusinesses)
	mux.HandleFunc("/api/bk-sops/", serveSandboxExternalAPI)
	mux.HandleFunc("POST /api/bk-cmdb/prod/api/v3/hosts/list_hosts_without_app", serveSandboxExternalAPI)
	mux.HandleFunc("/cmdb-service-federal-query/", serveSandboxExternalAPI)
	mux.HandleFunc("/cmdb-service-container-domain/", serveSandboxExternalAPI)
	mux.HandleFunc("/cmdb-service-network-domain/", serveSandboxExternalAPI)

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
	if registerAsCurrent {
		currentMockExtAPI.Store(m)
	}
	return m
}

// URL 返回本机可直连的 base URL。
func (m *MockExtAPIServer) URL() string {
	return loopbackURL(m.Server.URL)
}

// URLTmpl 返回写入 environment-server 的网关地址模板。
func (m *MockExtAPIServer) URLTmpl() string {
	return m.URL() + "/api/{{ apiName }}/{{ stage }}"
}

// Close 关闭 mock。
func (m *MockExtAPIServer) Close() {
	if CurrentMockExtAPIServer() == m {
		currentMockExtAPI.Store(nil)
	}
	m.Server.Close()
}

// AddAuthorizedProject 播种授权列表项目。
func (m *MockExtAPIServer) AddAuthorizedProject(p MockExtAPIProject) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.authorized = append(m.authorized, p)
}

// AddSharedCluster 播种 BCS 共享集群列表项。
func (m *MockExtAPIServer) AddSharedCluster(c MockSharedCluster) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sharedClusters = append(m.sharedClusters, c)
}

// AddCreatedProject 登记可通过 GetProject 查到的项目。
func (m *MockExtAPIServer) AddCreatedProject(p MockExtAPIProject) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.created[p.ProjectCode] = p
	if p.ProjectID != "" {
		m.created[p.ProjectID] = p
	}
}

// SetGetProjectDelay 让指定标识的 GetProject 先返回若干次 404。
func (m *MockExtAPIServer) SetGetProjectDelay(projectCode string, times int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.getDelay[projectCode] = times
}

// OccupyProjectCode 将蓝盾 englishName 标为已占用。
func (m *MockExtAPIServer) OccupyProjectCode(code string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.occupied[code] = struct{}{}
}

// LastAuthorization 返回最近一次解析到的 X-Bkapi-Authorization。
func (m *MockExtAPIServer) LastAuthorization() map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]string, len(m.lastAuth))
	for k, v := range m.lastAuth {
		out[k] = v
	}
	return out
}

// ResetLastAuthorization 清空最近一次解析到的 X-Bkapi-Authorization。
func (m *MockExtAPIServer) ResetLastAuthorization() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastAuth = nil
}

// CreateProjectCount 返回蓝盾创建成功次数。
func (m *MockExtAPIServer) CreateProjectCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.createProjectCount
}

// UpdateProjectCalls 返回 BCS UpdateProject 调用记录。
func (m *MockExtAPIServer) UpdateProjectCalls() []MockExtAPIUpdateProjectCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]MockExtAPIUpdateProjectCall, len(m.updateCalls))
	copy(out, m.updateCalls)
	return out
}

// WebConsoleCalls 返回记录的 BCS WebConsole 会话创建调用快照。
func (m *MockExtAPIServer) WebConsoleCalls() []MockWebConsoleCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]MockWebConsoleCall, len(m.webConsoleCalls))
	copy(out, m.webConsoleCalls)
	return out
}

func (m *MockExtAPIServer) handleCreateWebConsoleSession(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, false) {
		return
	}
	authMap := m.LastAuthorization()
	var body struct {
		AppCode         string `json:"app_code"`
		Namespace       string `json:"namespace"`
		PodName         string `json:"pod_name"`
		ContainerName   string `json:"container_name"`
		Operator        string `json:"operator"`
		Command         string `json:"command"`
		SessionTimeout  int64  `json:"session_timeout"`
		ConnIdleTimeout int64  `json:"conn_idle_timeout"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	hasUserCred := authMap["bk_ticket"] != "" || authMap["bk_token"] != "" ||
		authMap["access_token"] != "" || authMap["bk_username"] != ""
	call := MockWebConsoleCall{
		ProjectID:       r.PathValue("project"),
		ClusterID:       r.PathValue("cluster"),
		Namespace:       body.Namespace,
		PodName:         body.PodName,
		ContainerName:   body.ContainerName,
		Operator:        body.Operator,
		AppCode:         body.AppCode,
		SessionTimeout:  body.SessionTimeout,
		ConnIdleTimeout: body.ConnIdleTimeout,
		Command:         body.Command,
		HasUserCred:     hasUserCred,
	}
	m.mu.Lock()
	m.webConsoleCalls = append(m.webConsoleCalls, call)
	seq := len(m.webConsoleCalls)
	m.mu.Unlock()

	sid := "e2e-wc-session-" + strconv.Itoa(seq)
	consoleURL := "https://bcs.example.com/backend/web_console/?session_id=" + sid +
		"&container_name=" + body.ContainerName
	writeExtAPIJSON(w, http.StatusOK, map[string]any{
		"code":       0,
		"message":    "创建session成功",
		"request_id": "e2e-wc-req-" + strconv.Itoa(seq),
		"data": map[string]any{
			"session_id":      sid,
			"web_console_url": consoleURL,
		},
	})
}

// LastGradeManagerName 返回最近创建的分级管理员名称。
func (m *MockExtAPIServer) LastGradeManagerName() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.gradeManagers) == 0 {
		return ""
	}
	return m.gradeManagers[len(m.gradeManagers)-1]
}

// UserGroupNames 返回已创建用户组名称。
func (m *MockExtAPIServer) UserGroupNames() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.userGroups))
	copy(out, m.userGroups)
	return out
}

// GrantedActionIDs 返回已授权的 action id。
func (m *MockExtAPIServer) GrantedActionIDs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.grantedActions))
	copy(out, m.grantedActions)
	return out
}

// UserGroupMembers 返回指定用户组成员。
func (m *MockExtAPIServer) UserGroupMembers(groupID int) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	src := m.members[groupID]
	out := make([]string, len(src))
	copy(out, src)
	return out
}

// SetIAMFail 使后续 IAM 调用返回失败。
func (m *MockExtAPIServer) SetIAMFail(fail bool) {
	m.failIAM.Store(fail)
}

// SetUpdateProjectFail 使后续 UpdateProject 返回失败。
func (m *MockExtAPIServer) SetUpdateProjectFail(fail bool) {
	m.failUpdate.Store(fail)
}

// GradeManagerCount 返回已创建分级管理员数量。
func (m *MockExtAPIServer) GradeManagerCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.gradeManagers)
}

// HasGradeManager 判断是否已创建指定名称的分级管理员。
func (m *MockExtAPIServer) HasGradeManager(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, n := range m.gradeManagers {
		if n == name {
			return true
		}
	}
	return false
}

// HasUserGroup 判断是否已创建指定名称的用户组。
func (m *MockExtAPIServer) HasUserGroup(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, n := range m.userGroups {
		if n == name {
			return true
		}
	}
	return false
}

// LastUserGroupID 返回最近创建的用户组 ID；尚无用户组时返回 0。
func (m *MockExtAPIServer) LastUserGroupID() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.nextGroupID <= 1 {
		return 0
	}
	return m.nextGroupID - 1
}

func (m *MockExtAPIServer) requireAuth(w http.ResponseWriter, r *http.Request, needUsername bool) bool {
	raw := r.Header.Get("X-Bkapi-Authorization")
	var payload map[string]string
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	if payload["bk_app_code"] == "" || payload["bk_app_secret"] == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	if needUsername && payload["bk_username"] == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return false
	}
	m.mu.Lock()
	m.lastAuth = payload
	m.mu.Unlock()
	return true
}

func writeExtAPIJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (m *MockExtAPIServer) handleSharedClusters(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, false) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	data := make([]map[string]any, 0, len(m.sharedClusters))
	for _, c := range m.sharedClusters {
		data = append(data, map[string]any{
			"clusterID":   c.ClusterID,
			"clusterName": c.ClusterName,
			"region":      c.Region,
			"provider":    c.Provider,
		})
	}
	writeExtAPIJSON(w, http.StatusOK, map[string]any{
		"code":    0,
		"message": "success",
		"data":    data,
	})
}

func (m *MockExtAPIServer) handleAuthorizedProjects(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, true) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	results := make([]map[string]any, 0, len(m.authorized))
	for _, p := range m.authorized {
		results = append(results, projectJSON(p))
	}
	writeExtAPIJSON(w, http.StatusOK, map[string]any{
		"code":    0,
		"message": "ok",
		"data":    map[string]any{"total": len(results), "results": results},
	})
}

func (m *MockExtAPIServer) handleGetProject(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, true) {
		return
	}
	id := r.PathValue("id")
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := m.getDelay[id]; n > 0 {
		m.getDelay[id] = n - 1
		writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 40404, "message": "项目不存在"})
		return
	}
	p, ok := m.created[id]
	if !ok {
		writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 40404, "message": "项目不存在"})
		return
	}
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 0, "message": "ok", "data": projectJSON(p)})
}

func (m *MockExtAPIServer) handleUpdateProject(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, true) {
		return
	}
	if m.failUpdate.Load() {
		writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 1, "message": "update failed"})
		return
	}
	var body struct {
		ProjectID  string `json:"projectID"`
		BusinessID string `json:"businessID"`
		Kind       string `json:"kind"`
		UseBKRes   bool   `json:"useBKRes"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	m.mu.Lock()
	m.updateCalls = append(m.updateCalls, MockExtAPIUpdateProjectCall{
		ProjectID:  body.ProjectID,
		BusinessID: body.BusinessID,
		Kind:       body.Kind,
		UseBKRes:   body.UseBKRes,
	})
	m.mu.Unlock()
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 0, "message": "ok", "data": true})
}

func (m *MockExtAPIServer) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, true) {
		return
	}
	var body struct {
		EnglishName string `json:"englishName"`
		ProjectName string `json:"projectName"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, occupied := m.occupied[body.EnglishName]; occupied {
		writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 1, "message": "project already exists"})
		return
	}
	m.occupied[body.EnglishName] = struct{}{}
	m.createProjectCount++
	if _, ok := m.created[body.EnglishName]; !ok {
		p := MockExtAPIProject{
			ProjectID:   "pid-" + body.EnglishName,
			ProjectCode: body.EnglishName,
			ProjectName: body.ProjectName,
		}
		m.created[body.EnglishName] = p
		m.created[p.ProjectID] = p
	}
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 0, "message": "ok", "data": true})
}

func (m *MockExtAPIServer) handleCreateGradeManager(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, false) {
		return
	}
	if m.failIAM.Load() {
		writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 1, "message": "iam failed"})
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	m.mu.Lock()
	id := m.nextGradeID
	m.nextGradeID++
	m.gradeManagers = append(m.gradeManagers, body.Name)
	m.mu.Unlock()
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 0, "message": "ok", "data": map[string]any{"id": id}})
}

func (m *MockExtAPIServer) handleListGradeManagers(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, false) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	results := make([]map[string]any, 0, len(m.gradeManagers))
	for i, name := range m.gradeManagers {
		results = append(results, map[string]any{"id": i + 1, "name": name})
	}
	writeExtAPIJSON(w, http.StatusOK, map[string]any{
		"code": 0, "message": "ok", "data": map[string]any{"results": results},
	})
}

func (m *MockExtAPIServer) handleCreateUserGroups(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, false) {
		return
	}
	if m.failIAM.Load() {
		writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 1, "message": "iam failed"})
		return
	}
	var body struct {
		Groups []struct {
			Name string `json:"name"`
		} `json:"groups"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	gradeManagerID, _ := strconv.Atoi(r.PathValue("id"))
	m.mu.Lock()
	ids := make([]int, 0, len(body.Groups))
	for _, g := range body.Groups {
		id := m.nextGroupID
		m.nextGroupID++
		m.userGroups = append(m.userGroups, g.Name)
		m.userGroupsByGM[gradeManagerID] = append(m.userGroupsByGM[gradeManagerID], mockUserGroup{
			ID: id, Name: g.Name,
		})
		ids = append(ids, id)
	}
	m.mu.Unlock()
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 0, "message": "ok", "data": ids})
}

func (m *MockExtAPIServer) handleListUserGroups(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, false) {
		return
	}
	gradeManagerID, _ := strconv.Atoi(r.PathValue("id"))
	m.mu.Lock()
	defer m.mu.Unlock()
	groups := m.userGroupsByGM[gradeManagerID]
	results := make([]map[string]any, 0, len(groups))
	for _, g := range groups {
		results = append(results, map[string]any{"id": g.ID, "name": g.Name})
	}
	writeExtAPIJSON(w, http.StatusOK, map[string]any{
		"code": 0, "message": "ok", "data": map[string]any{"results": results},
	})
}

func (m *MockExtAPIServer) handleGrantPolicies(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, false) {
		return
	}
	if m.failIAM.Load() {
		writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 1, "message": "iam failed"})
		return
	}
	raw, _ := io.ReadAll(r.Body)
	var body struct {
		Actions []struct {
			ID string `json:"id"`
		} `json:"actions"`
	}
	_ = json.Unmarshal(raw, &body)
	m.mu.Lock()
	for _, a := range body.Actions {
		m.grantedActions = append(m.grantedActions, a.ID)
	}
	m.mu.Unlock()
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 0, "message": "ok", "data": true})
}

func (m *MockExtAPIServer) handleAddMembers(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, false) {
		return
	}
	if m.failIAM.Load() {
		writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 1, "message": "iam failed"})
		return
	}
	groupID, _ := strconv.Atoi(r.PathValue("id"))
	var body struct {
		Members []struct {
			ID string `json:"id"`
		} `json:"members"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	m.mu.Lock()
	for _, mem := range body.Members {
		m.members[groupID] = append(m.members[groupID], mem.ID)
	}
	m.mu.Unlock()
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 0, "message": "ok", "data": true})
}

func (m *MockExtAPIServer) handleListMembers(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, false) {
		return
	}
	groupID, _ := strconv.Atoi(r.PathValue("id"))
	m.mu.Lock()
	defer m.mu.Unlock()
	results := make([]map[string]any, 0, len(m.members[groupID]))
	for _, id := range m.members[groupID] {
		results = append(results, map[string]any{"type": "user", "id": id})
	}
	writeExtAPIJSON(w, http.StatusOK, map[string]any{
		"code": 0, "message": "ok", "data": map[string]any{"results": results},
	})
}

func (m *MockExtAPIServer) handleDeleteMembers(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, false) {
		return
	}
	groupID, _ := strconv.Atoi(r.PathValue("id"))
	ids := strings.Split(r.URL.Query().Get("ids"), ",")
	remove := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id != "" {
			remove[id] = struct{}{}
		}
	}
	m.mu.Lock()
	kept := make([]string, 0, len(m.members[groupID]))
	for _, id := range m.members[groupID] {
		if _, drop := remove[id]; !drop {
			kept = append(kept, id)
		}
	}
	m.members[groupID] = kept
	m.mu.Unlock()
	writeExtAPIJSON(w, http.StatusOK, map[string]any{"code": 0, "message": "ok", "data": true})
}

func (m *MockExtAPIServer) handleSearchBusinesses(w http.ResponseWriter, r *http.Request) {
	if !m.requireAuth(w, r, true) {
		return
	}
	writeExtAPIJSON(w, http.StatusOK, map[string]any{
		"result":  true,
		"code":    0,
		"message": "ok",
		"data":    map[string]any{"count": 0, "info": []any{}},
	})
}

func projectJSON(p MockExtAPIProject) map[string]any {
	kind := p.Kind
	if kind == "" {
		kind = "k8s"
	}
	return map[string]any{
		"projectID":   p.ProjectID,
		"projectCode": p.ProjectCode,
		"name":        p.ProjectName,
		"kind":        kind,
		"businessID":  p.BusinessID,
		"isOffline":   p.IsOffline,
	}
}
