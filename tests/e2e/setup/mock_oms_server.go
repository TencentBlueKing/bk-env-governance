package setup

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
)

// MockOMSServer 提供一个内存版 Tcaplus OMS HTTP 端点，覆盖 Plugin 在
// Create/Update/Delete/Get 流程中调用的所有路径。所有写操作都会维护内部状态机：
//
//   - CreateZone / DeleteZones 改变 zone 集合
//   - ApplyTables / ModifyTables / RebuildTables / DeleteTables / TruncateTables
//     生成一个唯一数字 task_id，首次 GetTransaction 返回 running，再次返回
//     succeeded（可通过 SetTransactionPolling 改变轮询轮数）
//   - CleanZoneTrans 两步：apply-list 查询待处理工单，withdraw-table-apply 撤回
//     默认无挂起工单（CleanZoneTrans 为 noop）；可通过 SeedPendingApplies 注入
//
// 与 OMS 一致，ZoneID 在 App 内唯一，写接口只按 zone_id 定位 Zone；Zone 记录所属 Set，
// zone/add 遇到已存在的 zone_id（无论哪个 Set）返回业务错误。zone-list 精确查询返回 set_id，
// infinite=true 时按请求 set_id 筛选且只返回 zone_id/zone_name；apply-list 按 set_id 筛选。
//
// 该实现 thread-safe，可被并发 e2e 用例使用。
type MockOMSServer struct {
	Server *httptest.Server

	mu               sync.RWMutex
	dockerReachable  bool
	zones            map[int64]*mockOMSZone     // zone_id -> zone
	tables           map[zoneTableKey]struct{}  // (zone_id, table_name) 当前存在的表
	transactionCalls map[string]int             // task_id(str) -> 已查询次数
	transactionPolls map[string]int             // task_id(str) -> 需要多少次才返回 succeeded（默认 1）
	tdrResults       map[int64]*mockTdrResponse // zone_id -> TdrModifyCheck 强制返回
	pendingApplies   map[int64][]int64          // zone_id -> 待审核工单 ID 列表（execute_status=0）
	attachFiles      map[int64]string           // attach_id -> 文件名（去掉扩展名），用于 analyze 返回真实表名
	fileTables       map[string][]string        // 文件名（去掉扩展名）-> 文件内定义的表名，缺省为文件名本身
	truncateTables   []string                   // 历次清档请求中的表名（按提交顺序）
	tableParams      map[zoneTableKey]mockTableParams
	deleteRejects    int           // 新建 Zone 在前若干次 zone/delete 时返回 102（模拟建区事务未完结）
	pendingRejects   map[int64]int // zone_id -> 剩余需要拒绝的 zone/delete 次数
	addZoneHook      func(zoneID int64)
	addZoneFailures  []mockOMSError // zone/add 依次返回的业务错误（先进先出）
	secretIDs        map[string]int // 请求头 X-Tcaplus-secretid -> 请求次数

	nextTransaction atomic.Int64
}

type mockOMSZone struct {
	setID    int64
	zoneID   int64
	zoneName string
	zoneTag  string
}

type mockTableParams struct {
	tableType int64
	maxNum    int64
}

type mockOMSError struct {
	code int
	msg  string
}

type zoneTableKey struct {
	zoneID int64
	name   string
}

type mockTdrResponse struct {
	InvalidModify []string
	DiffField     []string
	OnlyFile      []string
}

// NewMockOMSServer 创建一个 mock OMS server，监听 0.0.0.0:随机端口；
// 失败时退化到 127.0.0.1（DockerReachable 返回 false）。
func NewMockOMSServer() *MockOMSServer {
	m := &MockOMSServer{
		zones:            make(map[int64]*mockOMSZone),
		tables:           make(map[zoneTableKey]struct{}),
		transactionCalls: make(map[string]int),
		transactionPolls: make(map[string]int),
		tdrResults:       make(map[int64]*mockTdrResponse),
		pendingApplies:   make(map[int64][]int64),
		attachFiles:      make(map[int64]string),
		fileTables:       make(map[string][]string),
		tableParams:      make(map[zoneTableKey]mockTableParams),
		pendingRejects:   make(map[int64]int),
		secretIDs:        make(map[string]int),
	}

	mux := http.NewServeMux()
	// 查询接口
	mux.HandleFunc("POST /v2/webservice/zone/zone-list", m.handleGetZoneList)
	mux.HandleFunc("POST /v2/webservice/table/table-list", m.handleTableList)
	mux.HandleFunc("POST /v2/webservice/app/all-set-info-in-app", m.handleAllSetInfoInApp)
	mux.HandleFunc("POST /v2/webservice/task/task-info", m.handleTaskInfo)
	// Zone 写操作
	mux.HandleFunc("POST /v2/webservice/zone/add", m.handleAddZone)
	mux.HandleFunc("POST /v2/webservice/zone/delete", m.handleDeleteZones)
	// 文件上传 & 校验
	mux.HandleFunc("POST /v2/webservice/file/upload", m.handleFileUpload)
	mux.HandleFunc("POST /v2/webservice/apply/analyze-add-table-file", m.handleAnalyzeAddTableFile)
	// TDR 修改预检
	mux.HandleFunc("POST /v2/webservice/apply/analyze-modify-table", m.handleAnalyzeModifyTable)
	// 表 apply 操作
	mux.HandleFunc("POST /v2/webservice/apply/apply-add-table", m.handleApplyAddTable)
	mux.HandleFunc("POST /v2/webservice/apply/apply-modify-table", m.handleApplyModifyTable)
	mux.HandleFunc("POST /v2/webservice/apply/apply-rebuild-table", m.handleApplyRebuildTable)
	mux.HandleFunc("POST /v2/webservice/apply/apply-delete-table", m.handleApplyDeleteTable)
	mux.HandleFunc("POST /v2/webservice/apply/apply-truncate-table", m.handleApplyTruncateTable)
	// 工单管理（CleanZoneTrans）
	mux.HandleFunc("POST /v2/webservice/apply/apply-list", m.handleApplyList)
	mux.HandleFunc("POST /v2/webservice/apply/withdraw-table-apply", m.handleWithdrawTableApply)
	handler := m.recordSecretID(mux)

	ln, err := listenAllInterfaces()
	if err != nil {
		m.Server = httptest.NewServer(handler)
		return m
	}
	srv := &httptest.Server{
		Listener: ln,
		Config:   &http.Server{Handler: handler},
	}
	srv.Start()
	m.Server = srv
	m.dockerReachable = true
	return m
}

// URL returns a loopback base URL for HTTP clients.
func (m *MockOMSServer) URL() string {
	return loopbackURL(m.Server.URL)
}

// recordSecretID 记录每个请求签名使用的 SecretId，不校验签名。
func (m *MockOMSServer) recordSecretID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		m.secretIDs[r.Header.Get("X-Tcaplus-secretid")]++
		m.mu.Unlock()
		next.ServeHTTP(w, r)
	})
}

// SecretIDs 返回收到过的请求签名 SecretId（去重、升序；未携带时为空串）。
func (m *MockOMSServer) SecretIDs() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := make([]string, 0, len(m.secretIDs))
	for id := range m.secretIDs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// DockerReachable reports whether the server bound to 0.0.0.0 (so docker can reach it).
func (m *MockOMSServer) DockerReachable() bool { return m.dockerReachable }

// Close 关闭 server。
func (m *MockOMSServer) Close() {
	if m.Server != nil {
		m.Server.Close()
	}
}

// SeedZone 直接把一个已存在 Zone 写入 mock state（用于纳管与跨 Set 同号 Zone 冲突场景）。
func (m *MockOMSServer) SeedZone(setID, zoneID int64, name, tag string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.zones[zoneID] = &mockOMSZone{setID: setID, zoneID: zoneID, zoneName: name, zoneTag: tag}
}

// SetZoneDeleteRejects 让此后新建的每个 Zone 在前 n 次 zone/delete 时返回 102「存在未完结的事务」，
// 模拟建区事务尚未完成时删区被拒。
func (m *MockOMSServer) SetZoneDeleteRejects(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deleteRejects = n
}

// SetAddZoneHook 在每次 zone/add 校验前调用 hook（持锁外调用），用于模拟并发建区抢占同一 ID。
func (m *MockOMSServer) SetAddZoneHook(hook func(zoneID int64)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.addZoneHook = hook
}

// FailNextAddZone 让下一次 zone/add 返回指定业务错误（错误信息放在 msg 字段，与真实 OMS 一致）。
func (m *MockOMSServer) FailNextAddZone(code int, msg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.addZoneFailures = append(m.addZoneFailures, mockOMSError{code: code, msg: msg})
}

// TableParams 返回 apply-add-table 时某表携带的 table_type / table_maxnum，未携带时 ok=false。
func (m *MockOMSServer) TableParams(zoneID int64, name string) (tableType, maxNum int64, ok bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.tableParams[zoneTableKey{zoneID: zoneID, name: name}]
	return p.tableType, p.maxNum, ok
}

// SeedTable 把 Zone 内已存在表写入 mock state。
func (m *MockOMSServer) SeedTable(zoneID int64, name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tables[zoneTableKey{zoneID: zoneID, name: name}] = struct{}{}
}

// SetFileTables 声明某个表结构文件（文件名去掉扩展名）内定义的表，模拟单文件多表。
func (m *MockOMSServer) SetFileTables(fileBase string, tables []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fileTables[fileBase] = append([]string{}, tables...)
}

// SetTdrResult 覆盖某个 Zone 的 TdrModifyCheck 返回，便于触发 invalid_modify / diff_field 分支。
func (m *MockOMSServer) SetTdrResult(zoneID int64, invalidModify, diffField, onlyFile []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tdrResults[zoneID] = &mockTdrResponse{
		InvalidModify: append([]string{}, invalidModify...),
		DiffField:     append([]string{}, diffField...),
		OnlyFile:      append([]string{}, onlyFile...),
	}
}

// SetTransactionPolling 控制某个 task_id 需要查询多少次才返回 succeeded。
// 0 表示立刻 succeeded；默认 1（首次 running，第二次 succeeded）。
func (m *MockOMSServer) SetTransactionPolling(taskID int64, polls int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.transactionPolls[strconv.FormatInt(taskID, 10)] = polls
}

// SeedPendingApplies 为指定 Zone 注入待审核工单（execute_status=0），
// 用于测试 CleanZoneTrans 两步流程（apply-list → withdraw-table-apply）。
// 不调用时默认无挂起工单，CleanZoneTrans 为 noop。
func (m *MockOMSServer) SeedPendingApplies(zoneID int64, applyIDs []int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pendingApplies[zoneID] = append([]int64{}, applyIDs...)
}

// PendingApplies 返回指定 Zone 当前仍未撤回的待审核工单。
func (m *MockOMSServer) PendingApplies(zoneID int64) []int64 {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]int64{}, m.pendingApplies[zoneID]...)
}

// ZoneSet 返回指定 Zone 所属 Set 与 zone_tag，Zone 不存在时第三个返回值为 false。
func (m *MockOMSServer) ZoneSet(zoneID int64) (int64, string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	zone, ok := m.zones[zoneID]
	if !ok {
		return 0, "", false
	}
	return zone.setID, zone.zoneTag, true
}

// ZoneCount returns the number of zones currently tracked.
func (m *MockOMSServer) ZoneCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.zones)
}

// TableCount returns the total number of (zone_id, table_name) entries.
func (m *MockOMSServer) TableCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.tables)
}

// HasTable reports whether a (zone_id, table_name) entry exists.
func (m *MockOMSServer) HasTable(zoneID int64, name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.tables[zoneTableKey{zoneID: zoneID, name: name}]
	return ok
}

// TruncatedTables returns table names from all truncate requests in submission order.
func (m *MockOMSServer) TruncatedTables() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]string{}, m.truncateTables...)
}

// ─── handlers ────────────────────────────────────────────────────────────

// handleGetZoneList 处理 POST /zone/zone-list。
// 请求体：{app_id, set_id?, zone_id?:[id,...], infinite?:bool}
// 响应：{data: {list: [...]}}；infinite=true 时仅含 zone_id/zone_name/set_id，否则另含 zone_tag。
func (m *MockOMSServer) handleGetZoneList(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	filterIDs := readInt64Slice(body, "zone_id")
	setID := readInt64(body, "set_id")
	infinite, _ := body["infinite"].(bool)
	m.mu.RLock()
	defer m.mu.RUnlock()
	zones := make([]map[string]any, 0, len(m.zones))
	for _, z := range m.zones {
		if len(filterIDs) > 0 && !containsInt64(filterIDs, z.zoneID) {
			continue
		}
		if setID > 0 && z.setID != setID {
			continue
		}
		if infinite {
			zones = append(zones, map[string]any{"zone_id": z.zoneID, "zone_name": z.zoneName, "set_id": z.setID})
			continue
		}
		zones = append(zones, map[string]any{
			"set_id": z.setID, "zone_id": z.zoneID, "zone_name": z.zoneName, "zone_tag": z.zoneTag,
		})
	}
	writeOMSJSON(w, map[string]any{"data": map[string]any{"list": zones}})
}

// handleTableList 处理 POST /table/table-list。
// 请求体：{app_id, zone_id, infinite?:bool}
// 响应：{data: {list: [{table_name}]}}
func (m *MockOMSServer) handleTableList(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	zoneID := readInt64(body, "zone_id")
	m.mu.RLock()
	defer m.mu.RUnlock()
	tables := make([]map[string]any, 0)
	for k := range m.tables {
		if k.zoneID == zoneID {
			tables = append(tables, map[string]any{"table_name": k.name})
		}
	}
	writeOMSJSON(w, map[string]any{"data": map[string]any{"list": tables}})
}

// handleAllSetInfoInApp 处理 POST /app/all-set-info-in-app。
// 响应：{data: {set_list: []}}（mock 返回空集合，测试按需覆盖）
func (m *MockOMSServer) handleAllSetInfoInApp(w http.ResponseWriter, _ *http.Request) {
	writeOMSJSON(w, map[string]any{
		"data": map[string]any{"set_list": []map[string]any{}},
	})
}

// handleTaskInfo 处理 POST /task/task-info。
// 请求体：{task_id: int64}
// 响应：{data: {status: 9|1}}（9=succeeded, 1=running）
func (m *MockOMSServer) handleTaskInfo(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	taskID := readInt64(body, "task_id")
	taskKey := strconv.FormatInt(taskID, 10)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.transactionCalls[taskKey]++
	// 0 means immediate success; default 1 (first running, second succeeded)
	polls := m.transactionPolls[taskKey]
	statusCode := 9 // succeeded
	if m.transactionCalls[taskKey] <= polls {
		statusCode = 4 // executing
	}
	writeOMSJSON(w, map[string]any{
		"data": map[string]any{
			"task_id": taskID,
			"status":  statusCode,
			"reason":  "",
		},
	})
}

// handleAddZone 处理 POST /zone/add。
// 请求体：{app_id, zone_list:[{zone_id, zone_name, set_id, zone_type, zone_tag}]}
// 响应：{data: {total: 1}}
func (m *MockOMSServer) handleAddZone(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	zoneList, _ := body["zone_list"].([]any)
	m.mu.RLock()
	hook := m.addZoneHook
	m.mu.RUnlock()
	if hook != nil {
		for _, item := range zoneList {
			if zone, ok := item.(map[string]any); ok {
				hook(readInt64(zone, "zone_id"))
			}
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.addZoneFailures) > 0 {
		failure := m.addZoneFailures[0]
		m.addZoneFailures = m.addZoneFailures[1:]
		writeOMSJSON(w, map[string]any{"code": failure.code, "msg": failure.msg})
		return
	}
	for _, item := range zoneList {
		zone, ok := item.(map[string]any)
		if !ok {
			continue
		}
		zoneID := readInt64(zone, "zone_id")
		zoneName := readString(zone, "zone_name")
		if _, exists := m.zones[zoneID]; exists {
			writeOMSJSON(w, map[string]any{"code": 102, "msg": fmt.Sprintf("这些zone_id已存在: %d", zoneID)})
			return
		}
		for _, existing := range m.zones {
			if existing.zoneName == zoneName {
				writeOMSJSON(w, map[string]any{"code": 102, "msg": fmt.Sprintf("这些zone_name已存在: %s", zoneName)})
				return
			}
		}
		m.zones[zoneID] = &mockOMSZone{
			setID:    readInt64(zone, "set_id"),
			zoneID:   zoneID,
			zoneName: zoneName,
			zoneTag:  readFirstStringSliceItem(zone, "zone_tag"),
		}
		if m.deleteRejects > 0 {
			m.pendingRejects[zoneID] = m.deleteRejects
		}
	}
	writeOMSJSON(w, map[string]any{"data": map[string]any{"total": len(zoneList)}})
}

// handleDeleteZones 处理 POST /zone/delete。
// 请求体：{app_id, zone_ids:[int64]}
// 响应：{data: {message, data: {success:[{zone_id, trans_id}], failed:[]}}}
func (m *MockOMSServer) handleDeleteZones(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	zoneIDs := readInt64Slice(body, "zone_ids")
	success := make([]map[string]any, 0, len(zoneIDs))
	m.mu.Lock()
	for _, zoneID := range zoneIDs {
		if m.pendingRejects[zoneID] > 0 {
			m.pendingRejects[zoneID]--
			m.mu.Unlock()
			writeOMSJSON(w, map[string]any{"code": 102, "message": "存在未完结的事务"})
			return
		}
	}
	for _, zoneID := range zoneIDs {
		delete(m.zones, zoneID)
		for k := range m.tables {
			if k.zoneID == zoneID {
				delete(m.tables, k)
			}
		}
		taskID := m.newTaskLocked()
		success = append(success, map[string]any{
			"zone_id":  zoneID,
			"trans_id": taskID,
			"result":   "success",
		})
	}
	m.mu.Unlock()
	writeOMSJSON(w, map[string]any{"data": map[string]any{
		"message": "提交事务成功, 请查看事务执行情况",
		"data":    map[string]any{"success": success, "failed": []any{}},
	}})
}

// handleFileUpload 处理 POST /file/upload（multipart）。
// 响应：{attach_id: int64}（顶层字段，非嵌套在 data 中）
// 同时将 multipart 文件名（去掉扩展名）存储为 attach_id → table_name 映射，
// 供 handleAnalyzeAddTableFile 返回真实表名。
func (m *MockOMSServer) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id := m.nextTransaction.Add(1)

	// 从 multipart "file" 字段提取文件名，去掉扩展名后作为表名存储。
	tableName := ""
	if fhs := r.MultipartForm.File["file"]; len(fhs) > 0 {
		fname := fhs[0].Filename
		if ext := filepath.Ext(fname); ext != "" {
			fname = fname[:len(fname)-len(ext)]
		}
		tableName = fname
	}
	m.mu.Lock()
	m.attachFiles[id] = tableName
	m.mu.Unlock()

	writeOMSJSON(w, map[string]any{"attach_id": id})
}

// handleAnalyzeAddTableFile 处理 POST /apply/analyze-add-table-file。
// 请求体：{app_id, attach_id:[int64]}
// 响应：{data:[{table_name, status}]}（status>=1 表示合法）
// 每个附件返回其文件内定义的全部表（SetFileTables 声明，缺省为文件名本身）。
func (m *MockOMSServer) handleAnalyzeAddTableFile(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	attachIDs := readInt64Slice(body, "attach_id")

	m.mu.RLock()
	data := make([]map[string]any, 0, len(attachIDs))
	for _, id := range attachIDs {
		fileBase := m.attachFiles[id]
		if fileBase == "" {
			fileBase = strconv.FormatInt(id, 10) // 兜底：用 attach_id 字符串作表名
		}
		names := m.fileTables[fileBase]
		if len(names) == 0 {
			names = []string{fileBase}
		}
		for _, name := range names {
			data = append(data, map[string]any{
				"table_name": name,
				"status":     1,
			})
		}
	}
	m.mu.RUnlock()

	writeOMSJSON(w, map[string]any{"data": data})
}

// handleAnalyzeModifyTable 处理 POST /apply/analyze-modify-table（旧：TdrModifyCheck）。
// 请求体：{app_id, attach_ids:[int64], tables:[{zone_id, table_names:[]}]}
// 响应：{data:[{zone_id, invaild_modify_table, diff_field_table, only_file_table}]}
func (m *MockOMSServer) handleAnalyzeModifyTable(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	tablesParam, _ := body["tables"].([]any)
	dataItems := make([]map[string]any, 0, len(tablesParam))
	for _, item := range tablesParam {
		zoneSpec, ok := item.(map[string]any)
		if !ok {
			continue
		}
		zoneID := readInt64(zoneSpec, "zone_id")
		tableNames := readStringSlice(zoneSpec, "table_names")
		m.mu.RLock()
		forced, ok := m.tdrResults[zoneID]
		m.mu.RUnlock()
		resp := map[string]any{
			"zone_id":              zoneID,
			"invaild_modify_table": []string{},
			"diff_field_table":     []string{},
			"only_file_table":      []string{},
		}
		if ok && forced != nil {
			resp["invaild_modify_table"] = forced.InvalidModify
			resp["diff_field_table"] = forced.DiffField
			resp["only_file_table"] = forced.OnlyFile
		} else {
			// 默认全部判为 diff_field（兼容字段修改），让单测主路径走 ModifyTables
			resp["diff_field_table"] = tableNames
		}
		dataItems = append(dataItems, resp)
	}
	writeOMSJSON(w, map[string]any{"data": dataItems})
}

// handleApplyAddTable 处理 POST /apply/apply-add-table。
// 请求体：{app_id, attach_id:[int64], tables:[{zone_id, table_name}]}
// 响应：{data: {task_list:[{table_name, task_id}]}}
func (m *MockOMSServer) handleApplyAddTable(w http.ResponseWriter, r *http.Request) {
	m.handleTableMutation(w, r, true)
}

// handleApplyModifyTable 处理 POST /apply/apply-modify-table。
func (m *MockOMSServer) handleApplyModifyTable(w http.ResponseWriter, r *http.Request) {
	m.handleTableMutation(w, r, false)
}

// handleApplyRebuildTable 处理 POST /apply/apply-rebuild-table。
func (m *MockOMSServer) handleApplyRebuildTable(w http.ResponseWriter, r *http.Request) {
	m.handleTableMutation(w, r, false)
}

// handleApplyDeleteTable 处理 POST /apply/apply-delete-table。
// 请求体：{app_id, tables:[{zone_id, table_name, auto_execute_task}]}
// 响应：{data: {task_list:[{table_name, task_id}]}}
func (m *MockOMSServer) handleApplyDeleteTable(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	tablesParam, _ := body["tables"].([]any)
	taskList := make([]map[string]any, 0, len(tablesParam))
	m.mu.Lock()
	for _, item := range tablesParam {
		t, ok := item.(map[string]any)
		if !ok {
			continue
		}
		zoneID := readInt64(t, "zone_id")
		name := readString(t, "table_name")
		if name == "" {
			continue
		}
		delete(m.tables, zoneTableKey{zoneID: zoneID, name: name})
		taskID := m.newTaskLocked()
		taskList = append(taskList, map[string]any{
			"table_name": name,
			"task_id":    taskID,
		})
	}
	m.mu.Unlock()
	writeOMSJSON(w, map[string]any{"data": map[string]any{"task_list": taskList}})
}

// handleApplyTruncateTable 处理 POST /apply/apply-truncate-table。
// 请求体：{app_id, tables:[{zone_id, table_names:[], auto_execute_task}]}
// 响应：{data: {task_list:[{table_name, task_id}]}}
func (m *MockOMSServer) handleApplyTruncateTable(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	tablesParam, _ := body["tables"].([]any)
	taskList := make([]map[string]any, 0)
	m.mu.Lock()
	for _, item := range tablesParam {
		t, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tableNames := readStringSlice(t, "table_names")
		m.truncateTables = append(m.truncateTables, tableNames...)
		for _, name := range tableNames {
			taskID := m.newTaskLocked()
			taskList = append(taskList, map[string]any{
				"table_name": name,
				"task_id":    taskID,
			})
		}
	}
	m.mu.Unlock()
	writeOMSJSON(w, map[string]any{"data": map[string]any{"task_list": taskList}})
}

// handleApplyList 返回指定 Zone 的待审核工单列表（execute_status=0），请求带 set_id 时只返回该 Set 下的工单。
// 支持 zone_id 传 number[] 格式，取第一个匹配；infinite=true 时返回全量。
func (m *MockOMSServer) handleApplyList(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	zoneIDs := readInt64Slice(body, "zone_id")
	setID := readInt64(body, "set_id")
	m.mu.Lock()
	defer m.mu.Unlock()
	list := make([]map[string]any, 0)
	for _, zoneID := range zoneIDs {
		zone, ok := m.zones[zoneID]
		if !ok || (setID > 0 && zone.setID != setID) {
			continue
		}
		for _, id := range m.pendingApplies[zoneID] {
			list = append(list, map[string]any{
				"id":             id,
				"set_id":         zone.setID,
				"zone_id":        fmt.Sprintf("%d", zoneID),
				"execute_status": 0,
			})
		}
	}
	writeOMSJSON(w, map[string]any{
		"code": 0,
		"data": map[string]any{"list": list, "total": len(list)},
	})
}

// handleWithdrawTableApply 撤回 apply_ids 指定的工单，从内部 pending 状态中删除。
func (m *MockOMSServer) handleWithdrawTableApply(w http.ResponseWriter, r *http.Request) {
	body := readJSONBody(r)
	applyIDs := readInt64Slice(body, "apply_ids")
	m.mu.Lock()
	removeSet := make(map[int64]struct{}, len(applyIDs))
	for _, id := range applyIDs {
		removeSet[id] = struct{}{}
	}
	for zoneID, ids := range m.pendingApplies {
		filtered := ids[:0]
		for _, id := range ids {
			if _, remove := removeSet[id]; !remove {
				filtered = append(filtered, id)
			}
		}
		m.pendingApplies[zoneID] = filtered
	}
	m.mu.Unlock()
	writeOMSJSON(w, map[string]any{
		"code": 0,
		"data": map[string]any{"effect_rows": len(applyIDs), "msg": "成功"},
	})
}

// handleTableMutation 是 apply-add/modify/rebuild 共用路径：
// 读取 tables:[{zone_id, table_name}]，每个表生成一个 task_id，
// apply-add-table 同时把表写入存在集合。
func (m *MockOMSServer) handleTableMutation(w http.ResponseWriter, r *http.Request, register bool) {
	body := readJSONBody(r)
	tablesParam, _ := body["tables"].([]any)
	taskList := make([]map[string]any, 0, len(tablesParam))
	m.mu.Lock()
	for _, item := range tablesParam {
		t, ok := item.(map[string]any)
		if !ok {
			continue
		}
		zoneID := readInt64(t, "zone_id")
		name := readString(t, "table_name")
		if name == "" {
			continue
		}
		if register {
			key := zoneTableKey{zoneID: zoneID, name: name}
			m.tables[key] = struct{}{}
			if _, ok := t["table_type"]; ok {
				m.tableParams[key] = mockTableParams{tableType: readInt64(t, "table_type"), maxNum: readInt64(t, "table_maxnum")}
			}
		}
		taskID := m.newTaskLocked()
		taskList = append(taskList, map[string]any{
			"table_name": name,
			"task_id":    taskID,
		})
	}
	m.mu.Unlock()
	writeOMSJSON(w, map[string]any{"data": map[string]any{"task_list": taskList}})
}

// newTaskLocked 调用前必须持有 m.mu.Lock；生成自增 task_id 并初始化轮询状态。
func (m *MockOMSServer) newTaskLocked() int64 {
	taskID := m.nextTransaction.Add(1)
	taskKey := strconv.FormatInt(taskID, 10)
	// 若已通过 SetTransactionPolling 预设则保留，否则默认 1（首次 running，第二次 succeeded）
	if _, exists := m.transactionPolls[taskKey]; !exists {
		m.transactionPolls[taskKey] = 1
	}
	m.transactionCalls[taskKey] = 0
	return taskID
}

// ─── helpers ─────────────────────────────────────────────────────────────

// writeOMSJSON 序列化响应体并写入 HTTP 响应。
// 若 body 中没有 "code" 字段，自动注入 code=0（表示业务成功），
// 与真实 OMS 返回格式对齐，保证 oms_http.go 的业务码校验能正常通过。
func writeOMSJSON(w http.ResponseWriter, body map[string]any) {
	if _, hasCode := body["code"]; !hasCode {
		body["code"] = 0
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func readJSONBody(r *http.Request) map[string]any {
	defer func() { _ = r.Body.Close() }()
	raw, _ := io.ReadAll(r.Body)
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func readInt64(body map[string]any, key string) int64 {
	switch v := body[key].(type) {
	case float64:
		return int64(v)
	case int64:
		return v
	case json.Number:
		i, _ := v.Int64()
		return i
	case string:
		i, _ := strconv.ParseInt(v, 10, 64)
		return i
	}
	return 0
}

func readString(body map[string]any, key string) string {
	if s, ok := body[key].(string); ok {
		return s
	}
	return ""
}

// readFirstStringSliceItem 读取字段值，若是字符串数组则返回第一个元素；
// 若是字符串则直接返回，用于兼容 zone_tag 的两种格式。
func readFirstStringSliceItem(body map[string]any, key string) string {
	switch v := body[key].(type) {
	case string:
		return v
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func readInt64Slice(body map[string]any, key string) []int64 {
	raw, ok := body[key].([]any)
	if !ok {
		return nil
	}
	out := make([]int64, 0, len(raw))
	for _, item := range raw {
		switch v := item.(type) {
		case float64:
			out = append(out, int64(v))
		case int64:
			out = append(out, v)
		case json.Number:
			i, _ := v.Int64()
			out = append(out, i)
		}
	}
	return out
}

func readStringSlice(body map[string]any, key string) []string {
	raw, ok := body[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func containsInt64(slice []int64, val int64) bool {
	for _, v := range slice {
		if v == val {
			return true
		}
	}
	return false
}

func phaseFromCode(code int) string {
	switch code {
	case 9:
		return "succeeded"
	case 5, 10:
		return "failed"
	default:
		return "running"
	}
}

// PhaseFromCode exposes status code → phase string for test assertions.
var PhaseFromCode = phaseFromCode
