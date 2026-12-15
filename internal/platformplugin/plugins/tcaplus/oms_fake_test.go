package tcaplus

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"sync"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
)

// fakeOMSClient 是 Tcaplus 测试共用的 OMSClient 假实现。
//
// 字段命名约定：
//   - "Calls" 列表记录每次入参，便于断言 OMS 调用顺序；
//   - "Results" 与 "Error" map 按 zone_id（或事务 ID）查找预置返回值；
//   - 未配置返回值时给出"成功"默认值（生成可预测的 trans_id）。
//
// fake 是线程安全的；现网测试基本单 goroutine，但 Update 内对多 Zone 串行
// 处理时若加入并发可不必再额外加锁。
type fakeOMSClient struct {
	mu     sync.Mutex
	nextID int64 // 用于生成唯一数字 task_id（需持有 mu 访问）

	// Zone 状态
	zones        map[int64]*ZoneInfo
	createdZones map[int64]bool
	deletedZones []DeleteZonesRequest
	getZoneErr   map[int64]error

	listAppZoneCalls    int
	listAppZonesErr     error
	listZonesWithoutTag bool // 模拟真实 OMS：按 Set 列举时不返回 zone_tag

	createZoneRequests []CreateZoneRequest
	createZoneErrs     []error                 // 依次返回的建区错误（先进先出）
	createZoneHook     func(CreateZoneRequest) // 建区前回调（不持锁），用于模拟并发抢占
	deleteZoneErrs     []error                 // 依次返回的删区错误（先进先出）

	// 已有表
	existingTables    map[int64][]TableInfo
	listTablesErr     error
	listTablesErrZone map[int64]error
	listTableCalls    []int64

	// Apply / Modify / Rebuild / Delete / Truncate
	applyResults     map[int64][]TableApplyResult
	applyRequests    []ApplyTablesRequest
	applyErr         map[int64]error
	modifyResults    map[int64][]TableTransactionResult
	modifyRequests   []TableMutationRequest
	rebuildResults   map[int64][]TableTransactionResult
	rebuildRequests  []TableMutationRequest
	deleteResults    map[int64][]TableTransactionResult
	deleteRequests   []DeleteTablesRequest
	truncateResults  map[int64][]TableTransactionResult
	truncateRequests []TruncateTablesRequest

	// UploadAttachments
	uploadResults  map[int64]map[string]int64
	uploadErr      map[int64]error
	uploadRequests []UploadAttachmentsRequest

	// CleanZoneTrans
	cleanResults map[int64]*CleanResult
	cleanErr     map[int64]error
	cleanCalls   []int64

	// TdrModifyCheck
	tdrResults  map[int64]*TdrCheckResult
	tdrErr      map[int64]error
	tdrRequests []TdrModifyCheckRequest

	// Transaction 状态轮询
	transactionStatuses map[string]TransactionStatus
	transactionErr      map[string]error
}

// newFakeOMSClient 显式初始化所有 map，便于调用方直接 setter 注入数据。
// 也支持 `&fakeOMSClient{}` 简洁 literal 风格，方法内已有 init() 兜底。
func newFakeOMSClient() *fakeOMSClient {
	c := &fakeOMSClient{}
	c.init()
	return c
}

func (c *fakeOMSClient) init() {
	if c.zones == nil {
		c.zones = map[int64]*ZoneInfo{}
	}
	if c.createdZones == nil {
		c.createdZones = map[int64]bool{}
	}
	if c.getZoneErr == nil {
		c.getZoneErr = map[int64]error{}
	}
	if c.existingTables == nil {
		c.existingTables = map[int64][]TableInfo{}
	}
	if c.listTablesErrZone == nil {
		c.listTablesErrZone = map[int64]error{}
	}
	if c.applyResults == nil {
		c.applyResults = map[int64][]TableApplyResult{}
	}
	if c.applyErr == nil {
		c.applyErr = map[int64]error{}
	}
	if c.modifyResults == nil {
		c.modifyResults = map[int64][]TableTransactionResult{}
	}
	if c.rebuildResults == nil {
		c.rebuildResults = map[int64][]TableTransactionResult{}
	}
	if c.deleteResults == nil {
		c.deleteResults = map[int64][]TableTransactionResult{}
	}
	if c.truncateResults == nil {
		c.truncateResults = map[int64][]TableTransactionResult{}
	}
	if c.uploadResults == nil {
		c.uploadResults = map[int64]map[string]int64{}
	}
	if c.uploadErr == nil {
		c.uploadErr = map[int64]error{}
	}
	if c.cleanResults == nil {
		c.cleanResults = map[int64]*CleanResult{}
	}
	if c.cleanErr == nil {
		c.cleanErr = map[int64]error{}
	}
	if c.tdrResults == nil {
		c.tdrResults = map[int64]*TdrCheckResult{}
	}
	if c.tdrErr == nil {
		c.tdrErr = map[int64]error{}
	}
	if c.transactionStatuses == nil {
		c.transactionStatuses = map[string]TransactionStatus{}
	}
	if c.transactionErr == nil {
		c.transactionErr = map[string]error{}
	}
}

func (c *fakeOMSClient) GetZone(_ context.Context, _, zoneID int64) (*ZoneInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	if err := c.getZoneErr[zoneID]; err != nil {
		return nil, err
	}
	zone, ok := c.zones[zoneID]
	if !ok || zone == nil {
		return nil, ErrOMSZoneNotFound
	}
	return zone, nil
}

func (c *fakeOMSClient) ListZones(_ context.Context, _, _ int64) ([]ZoneInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	result := make([]ZoneInfo, 0, len(c.zones))
	for _, zone := range c.zones {
		if zone != nil {
			item := *zone
			if c.listZonesWithoutTag {
				item.ZoneTag = ""
			}
			result = append(result, item)
		}
	}
	return result, nil
}

func (c *fakeOMSClient) ListAppZones(_ context.Context, _ int64) ([]ZoneInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.listAppZoneCalls++
	if c.listAppZonesErr != nil {
		return nil, c.listAppZonesErr
	}
	result := make([]ZoneInfo, 0, len(c.zones))
	for _, zone := range c.zones {
		if zone != nil {
			result = append(result, ZoneInfo{SetID: zone.SetID, ZoneID: zone.ZoneID, ZoneName: zone.ZoneName})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ZoneID < result[j].ZoneID })
	return result, nil
}

func (c *fakeOMSClient) ListSets(_ context.Context, _ int64) ([]SetInfo, error) {
	return []SetInfo{
		{SetID: 100, SetName: "test-set"},
	}, nil
}

func (c *fakeOMSClient) CreateZone(_ context.Context, req CreateZoneRequest) (*ZoneInfo, error) {
	if c.createZoneHook != nil {
		c.createZoneHook(req)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.createZoneRequests = append(c.createZoneRequests, req)
	if len(c.createZoneErrs) > 0 {
		err := c.createZoneErrs[0]
		c.createZoneErrs = c.createZoneErrs[1:]
		return nil, err
	}
	for _, zone := range c.zones {
		if zone != nil && (zone.ZoneID == req.ZoneID || zone.ZoneName == req.ZoneName) {
			return nil, &OMSBusinessError{RawCode: 102, Message: "这些zone_id或zone_name已存在"}
		}
	}
	c.createdZones[req.ZoneID] = true
	zone := &ZoneInfo{SetID: req.SetID, ZoneID: req.ZoneID, ZoneName: req.ZoneName, ZoneTag: req.ZoneTag}
	c.zones[req.ZoneID] = zone
	return zone, nil
}

func (c *fakeOMSClient) ListTables(_ context.Context, _, _, zoneID int64) ([]TableInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.listTableCalls = append(c.listTableCalls, zoneID)
	if err := c.listTablesErrZone[zoneID]; err != nil {
		return nil, err
	}
	if c.listTablesErr != nil {
		return nil, c.listTablesErr
	}
	tables := c.existingTables[zoneID]
	out := make([]TableInfo, len(tables))
	copy(out, tables)
	return out, nil
}

func (c *fakeOMSClient) ApplyTables(_ context.Context, req ApplyTablesRequest) ([]TableApplyResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.applyRequests = append(c.applyRequests, req)
	if err := c.applyErr[req.ZoneID]; err != nil {
		return nil, err
	}
	if results, ok := c.applyResults[req.ZoneID]; ok && len(results) > 0 {
		return cloneApplyResults(results), nil
	}
	results := make([]TableApplyResult, 0, len(req.Tables))
	for i, table := range req.Tables {
		c.nextID++
		results = append(results, TableApplyResult{
			TableName:     table.Name,
			SourceFile:    table.SourceFile,
			AttachmentID:  int64(i + 1),
			TransactionID: strconv.FormatInt(c.nextID, 10),
		})
	}
	return results, nil
}

func (c *fakeOMSClient) GetTransaction(_ context.Context, taskID int64) (*TransactionStatus, error) {
	transactionID := strconv.FormatInt(taskID, 10)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	if err := c.transactionErr[transactionID]; err != nil {
		return nil, err
	}
	status, ok := c.transactionStatuses[transactionID]
	if !ok {
		return nil, errors.New("transaction not found")
	}
	return &status, nil
}

func (c *fakeOMSClient) UploadAttachments(
	_ context.Context,
	req UploadAttachmentsRequest,
) (map[string]int64, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.uploadRequests = append(c.uploadRequests, req)
	if err := c.uploadErr[req.ZoneID]; err != nil {
		return nil, err
	}
	if existing, ok := c.uploadResults[req.ZoneID]; ok && len(existing) > 0 {
		out := make(map[string]int64, len(existing))
		for k, v := range existing {
			out[k] = v
		}
		return out, nil
	}
	out := make(map[string]int64, len(req.Tables))
	for i, table := range req.Tables {
		out[table.Name] = req.ZoneID*1000 + int64(i+1)
	}
	return out, nil
}

func (c *fakeOMSClient) CleanZoneTrans(_ context.Context, req CleanZoneTransRequest) (*CleanResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.cleanCalls = append(c.cleanCalls, req.ZoneID)
	if err := c.cleanErr[req.ZoneID]; err != nil {
		return nil, err
	}
	if res, ok := c.cleanResults[req.ZoneID]; ok && res != nil {
		return cloneCleanResult(res), nil
	}
	return &CleanResult{}, nil
}

func (c *fakeOMSClient) TdrModifyCheck(_ context.Context, req TdrModifyCheckRequest) (*TdrCheckResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.tdrRequests = append(c.tdrRequests, req)
	if err := c.tdrErr[req.ZoneID]; err != nil {
		return nil, err
	}
	if res, ok := c.tdrResults[req.ZoneID]; ok && res != nil {
		return cloneTdrResult(res), nil
	}
	return &TdrCheckResult{
		DiffFieldTables: tableNamesFromFiles(req.Tables),
	}, nil
}

func (c *fakeOMSClient) ModifyTables(_ context.Context, req TableMutationRequest) ([]TableTransactionResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.modifyRequests = append(c.modifyRequests, req)
	if results, ok := c.modifyResults[req.ZoneID]; ok && len(results) > 0 {
		return cloneTableTransResults(results), nil
	}
	return autoTransResults("tr-mod", req.ZoneID, tableNamesFromFiles(req.Tables)), nil
}

func (c *fakeOMSClient) RebuildTables(_ context.Context, req TableMutationRequest) ([]TableTransactionResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.rebuildRequests = append(c.rebuildRequests, req)
	if results, ok := c.rebuildResults[req.ZoneID]; ok && len(results) > 0 {
		return cloneTableTransResults(results), nil
	}
	return autoTransResults("tr-reb", req.ZoneID, tableNamesFromFiles(req.Tables)), nil
}

func (c *fakeOMSClient) DeleteTables(_ context.Context, req DeleteTablesRequest) ([]TableTransactionResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.deleteRequests = append(c.deleteRequests, req)
	if results, ok := c.deleteResults[req.ZoneID]; ok && len(results) > 0 {
		return cloneTableTransResults(results), nil
	}
	return autoTransResults("tr-del", req.ZoneID, req.TableNames), nil
}

func (c *fakeOMSClient) TruncateTables(_ context.Context, req TruncateTablesRequest) ([]TableTransactionResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.truncateRequests = append(c.truncateRequests, req)
	if results, ok := c.truncateResults[req.ZoneID]; ok && len(results) > 0 {
		return cloneTableTransResults(results), nil
	}
	return autoTransResults("tr-trunc", req.ZoneID, req.TableNames), nil
}

func (c *fakeOMSClient) DeleteZones(_ context.Context, req DeleteZonesRequest) ([]ZoneTransactionResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	if len(c.deleteZoneErrs) > 0 {
		err := c.deleteZoneErrs[0]
		c.deleteZoneErrs = c.deleteZoneErrs[1:]
		return nil, err
	}
	c.deletedZones = append(c.deletedZones, req)
	results := make([]ZoneTransactionResult, 0, len(req.ZoneIDs))
	for _, zoneID := range req.ZoneIDs {
		results = append(results, ZoneTransactionResult{
			ZoneID:        zoneID,
			TransactionID: fmt.Sprintf("tr-delzone-%d", zoneID),
		})
	}
	return results, nil
}

// setExistingTableNames 是测试便捷方法：把字符串列表写入 existingTables。
func setExistingTableNames(client *fakeOMSClient, zoneID int64, names []string) {
	client.mu.Lock()
	defer client.mu.Unlock()
	client.init()
	tables := make([]TableInfo, 0, len(names))
	for _, name := range names {
		tables = append(tables, TableInfo{Name: name})
	}
	client.existingTables[zoneID] = tables
}

func cloneApplyResults(in []TableApplyResult) []TableApplyResult {
	out := make([]TableApplyResult, len(in))
	copy(out, in)
	return out
}

func cloneCleanResult(in *CleanResult) *CleanResult {
	if in == nil {
		return nil
	}
	out := *in
	if in.AbortedApplyIDs != nil {
		out.AbortedApplyIDs = append([]string{}, in.AbortedApplyIDs...)
	}
	if in.AdvancedTransactionIDs != nil {
		out.AdvancedTransactionIDs = append([]string{}, in.AdvancedTransactionIDs...)
	}
	return &out
}

func cloneTdrResult(in *TdrCheckResult) *TdrCheckResult {
	if in == nil {
		return nil
	}
	return &TdrCheckResult{
		InvalidModifyTables: append([]string{}, in.InvalidModifyTables...),
		DiffFieldTables:     append([]string{}, in.DiffFieldTables...),
		OnlyFileTables:      append([]string{}, in.OnlyFileTables...),
	}
}

func cloneTableTransResults(in []TableTransactionResult) []TableTransactionResult {
	out := make([]TableTransactionResult, len(in))
	copy(out, in)
	return out
}

func autoTransResults(prefix string, zoneID int64, tableNames []string) []TableTransactionResult {
	results := make([]TableTransactionResult, 0, len(tableNames))
	for _, name := range tableNames {
		results = append(results, TableTransactionResult{
			TableName:     name,
			TransactionID: fmt.Sprintf("%s-%d-%s", prefix, zoneID, name),
		})
	}
	return results
}

// ensureZone 是测试便捷方法：把一个已存在 Zone 直接塞进 fake state，模拟纳管场景。
func (c *fakeOMSClient) ensureZone(zoneID, setID int64, name, tag string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.init()
	c.zones[zoneID] = &ZoneInfo{SetID: setID, ZoneID: zoneID, ZoneName: name, ZoneTag: tag}
}

// 编译期检查：fakeOMSClient 必须始终实现 OMSClient。
var _ OMSClient = (*fakeOMSClient)(nil)

// ensure bkrepo import is used in test helpers (tableNamesFromFiles already references bkrepo).
var _ = bkrepo.TableFile{}
