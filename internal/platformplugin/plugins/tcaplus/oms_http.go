package tcaplus

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const omsBasePath = "/v2/webservice"

const (
	omsPathZoneList           = omsBasePath + "/zone/zone-list"
	omsPathAllSetInfoInApp    = omsBasePath + "/app/all-set-info-in-app"
	omsPathAddZone            = omsBasePath + "/zone/add"
	omsPathDeleteZones        = omsBasePath + "/zone/delete"
	omsPathFileUpload         = omsBasePath + "/file/upload"
	omsPathAnalyzeAddTable    = omsBasePath + "/apply/analyze-add-table-file"
	omsPathAnalyzeModifyTable = omsBasePath + "/apply/analyze-modify-table"
	omsPathApplyAddTable      = omsBasePath + "/apply/apply-add-table"
	omsPathApplyModifyTable   = omsBasePath + "/apply/apply-modify-table"
	omsPathApplyRebuildTable  = omsBasePath + "/apply/apply-rebuild-table"
	omsPathApplyDeleteTable   = omsBasePath + "/apply/apply-delete-table"
	omsPathApplyTruncateTable = omsBasePath + "/apply/apply-truncate-table"
	omsPathTableList          = omsBasePath + "/table/table-list"
	omsPathTaskInfo           = omsBasePath + "/task/task-info"
	omsPathApplyList          = omsBasePath + "/apply/apply-list"
	omsPathWithdrawTableApply = omsBasePath + "/apply/withdraw-table-apply"
)

// omsFieldSetID 是 OMS 请求与响应条目中标识 Set 的字段名。
// OMS 写接口只按 (app_id, zone_id) 定位 Zone，ZoneID 在 App 内唯一；
// 该字段只用于查询类接口按 Set 筛选，以及核验已存在 Zone 的归属 Set。
const omsFieldSetID = "set_id"

// OMSConfig 是 Tcaplus OMS HTTP 客户端配置。
// 签名密钥按 App 授权，不在客户端配置中，由调用方经 WithOMSCredential 按次传入。
type OMSConfig struct {
	APIURL  string
	Timeout time.Duration
}

// OMSCredential 是 Tcaplus 控制台生成的密钥对，用于 HMAC-SHA256 请求签名。
type OMSCredential struct {
	SecretID  string
	SecretKey string
}

type omsCredentialKey struct{}

// WithOMSCredential 返回携带 OMS 签名密钥的 ctx，经该 ctx 发出的 OMS 请求均以此密钥签名。
func WithOMSCredential(ctx context.Context, cred OMSCredential) context.Context {
	return context.WithValue(ctx, omsCredentialKey{}, cred)
}

// OMSCredentialFrom 返回 ctx 携带的 OMS 签名密钥；未携带或不完整时 ok=false。
func OMSCredentialFrom(ctx context.Context) (OMSCredential, bool) {
	cred, ok := ctx.Value(omsCredentialKey{}).(OMSCredential)
	return cred, ok && cred.SecretID != "" && cred.SecretKey != ""
}

type httpOMSClient struct {
	cfg        OMSConfig
	httpClient *http.Client
	logger     *zap.Logger
	// nowFunc/nonceFunc 支持测试注入，生产默认实现见 NewHTTPOMSClient。
	nowFunc   func() time.Time
	nonceFunc func() string
}

// nonce 生成器：包级单例，sync.Mutex 保护并发安全。
var (
	nonceMu   sync.Mutex
	nonceRand = rand.New(rand.NewSource(time.Now().UnixNano())) //nolint:gosec
)

// defaultNonceFunc 生成格式为 "{unix_ts}-{rand6}" 的 nonce，总长度 ≤ 20 字符。
func defaultNonceFunc() string {
	nonceMu.Lock()
	n := nonceRand.Intn(900000) + 100000
	nonceMu.Unlock()
	return strconv.FormatInt(time.Now().Unix(), 10) + "-" + strconv.Itoa(n)
}

// NewHTTPOMSClient 创建 Tcaplus OMS HTTP 客户端。
func NewHTTPOMSClient(cfg OMSConfig, logger *zap.Logger) (OMSClient, error) {
	if strings.TrimSpace(cfg.APIURL) == "" {
		return nil, fmt.Errorf("tcaplus oms api_url is required")
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &httpOMSClient{
		cfg: cfg,
		httpClient: httplog.WrapHTTPClient(&http.Client{
			Timeout: cfg.Timeout,
		}, "tcaplus-oms", logger),
		logger:    logger,
		nowFunc:   time.Now,
		nonceFunc: defaultNonceFunc,
	}, nil
}

// signHeaders 计算本次请求的 HMAC-SHA256 签名四元组。
// 签名内容：secretID + "\n" + timestamp + "\n" + nonce。
func (c *httpOMSClient) signHeaders(cred OMSCredential) (secretID, timestamp, nonce, signature string) {
	secretID = cred.SecretID
	timestamp = strconv.FormatInt(c.nowFunc().Unix(), 10)
	nonce = c.nonceFunc()
	h := hmac.New(sha256.New, []byte(cred.SecretKey))
	_, _ = h.Write([]byte(secretID + "\n" + timestamp + "\n" + nonce))
	signature = hex.EncodeToString(h.Sum(nil))
	return
}

// listZoneItems 调 /zone/zone-list 查询 Zone 列表。
// zoneIDs 非空时精确过滤（完整字段，含 set_id/zone_tag）；为空时 infinite=true（仅 zone_id/zone_name）。
func (c *httpOMSClient) listZoneItems(ctx context.Context, reqBody map[string]any) ([]map[string]any, error) {
	var body map[string]any
	if err := c.postJSON(ctx, omsPathZoneList, reqBody, &body); err != nil {
		return nil, err
	}
	return extractMapSlice(body, "data", "list"), nil
}

// GetZone 按 (app_id, zone_id) 查询 Zone，不按 Set 过滤；返回的 SetID 取自 OMS 响应，
// 由调用方核验是否属于目标 Set。
func (c *httpOMSClient) GetZone(ctx context.Context, appID, zoneID int64) (*ZoneInfo, error) {
	items, err := c.listZoneItems(ctx, map[string]any{"app_id": appID, "zone_id": []int64{zoneID}})
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		id := extractInt64(item, "zone_id", "ZoneID", "id")
		if id != zoneID {
			continue
		}
		setID, ok := anyToInt64(item[omsFieldSetID])
		if !ok {
			return nil, fmt.Errorf("tcaplus OMS zone list item for zone %d missing %s", zoneID, omsFieldSetID)
		}
		return &ZoneInfo{
			SetID:    setID,
			ZoneID:   zoneID,
			ZoneName: extractString(item, "zone_name", "ZoneName", "name"),
			ZoneTag:  extractString(item, "zone_tag", "ZoneTag", "tag"),
		}, nil
	}
	return nil, ErrOMSZoneNotFound
}

// ListZones 列出 Set 下全部 Zone，由 OMS 按请求中的 set_id 筛选。
func (c *httpOMSClient) ListZones(ctx context.Context, setID, appID int64) ([]ZoneInfo, error) {
	items, err := c.listZoneItems(ctx, map[string]any{"app_id": appID, omsFieldSetID: setID, "infinite": true})
	if err != nil {
		return nil, err
	}
	result := make([]ZoneInfo, 0, len(items))
	for _, item := range items {
		zoneID := extractInt64(item, "zone_id", "ZoneID", "id")
		result = append(result, ZoneInfo{
			SetID:    setID,
			ZoneID:   zoneID,
			ZoneName: extractString(item, "zone_name", "ZoneName", "name"),
			ZoneTag:  extractString(item, "zone_tag", "ZoneTag", "tag"),
		})
	}
	return result, nil
}

// ListAppZones 不带 set_id 列出 App 下全部 Zone；zone-list 默认每页 30 条，infinite=true 才返回全量。
func (c *httpOMSClient) ListAppZones(ctx context.Context, appID int64) ([]ZoneInfo, error) {
	items, err := c.listZoneItems(ctx, map[string]any{"app_id": appID, "infinite": true})
	if err != nil {
		return nil, err
	}
	result := make([]ZoneInfo, 0, len(items))
	for _, item := range items {
		zoneID := extractInt64(item, "zone_id", "ZoneID", "id")
		setID, ok := anyToInt64(item[omsFieldSetID])
		if !ok {
			return nil, fmt.Errorf("tcaplus OMS zone list item for zone %d missing %s", zoneID, omsFieldSetID)
		}
		result = append(result, ZoneInfo{
			SetID:    setID,
			ZoneID:   zoneID,
			ZoneName: extractString(item, "zone_name", "ZoneName", "name"),
		})
	}
	return result, nil
}

// ListSets 列出指定 App 下的全部 Set（集群），对应 OMS /app/all-set-info-in-app。
func (c *httpOMSClient) ListSets(ctx context.Context, appID int64) ([]SetInfo, error) {
	var body map[string]any
	if err := c.postJSON(ctx, omsPathAllSetInfoInApp, map[string]any{
		"app_id": appID,
	}, &body); err != nil {
		return nil, err
	}
	setList := extractMapSlice(body, "data", "set_list")
	result := make([]SetInfo, 0, len(setList))
	for _, item := range setList {
		result = append(result, SetInfo{
			SetID:   extractInt64(item, "set_id", "SetID"),
			SetName: extractString(item, "set_name", "SetName"),
		})
	}
	return result, nil
}

func (c *httpOMSClient) ListTables(ctx context.Context, _ int64, appID, zoneID int64) ([]TableInfo, error) {
	if appID <= 0 {
		return nil, fmt.Errorf("tcaplus oms app_id is required for list tables")
	}
	var body map[string]any
	if err := c.postJSON(ctx, omsPathTableList, map[string]any{
		"app_id":   appID,
		"zone_id":  zoneID,
		"infinite": true,
	}, &body); err != nil {
		return nil, err
	}
	tables, found, err := extractTableInfos(body, "data", "list")
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("tcaplus OMS table list response missing table list")
	}
	return tables, nil
}

func (c *httpOMSClient) CreateZone(ctx context.Context, req CreateZoneRequest) (*ZoneInfo, error) {
	zoneType := req.ZoneType
	if zoneType <= 0 {
		zoneType = 1 // 默认线上运营区
	}
	zoneTag := []string{}
	if req.ZoneTag != "" {
		zoneTag = []string{req.ZoneTag}
	}
	var body map[string]any
	if err := c.postJSON(ctx, omsPathAddZone, map[string]any{
		"app_id": req.AppID,
		"zone_list": []map[string]any{
			{
				"zone_id":     req.ZoneID,
				"zone_name":   req.ZoneName,
				omsFieldSetID: req.SetID,
				"zone_type":   zoneType,
				"zone_tag":    zoneTag,
			},
		},
	}, &body); err != nil {
		return nil, err
	}
	// 新版接口仅返回 {total: 1}，用入参构造返回值。
	c.logger.Info("tcaplus zone created",
		zap.Int64("app_id", req.AppID),
		zap.Int64("set_id", req.SetID),
		zap.Int64("zone_id", req.ZoneID),
		zap.String("zone_name", req.ZoneName),
	)
	return &ZoneInfo{
		SetID:    req.SetID,
		ZoneID:   req.ZoneID,
		ZoneName: req.ZoneName,
		ZoneTag:  req.ZoneTag,
	}, nil
}

func (c *httpOMSClient) UploadAttachments(
	ctx context.Context,
	req UploadAttachmentsRequest,
) (map[string]int64, error) {
	result := make(map[string]int64, len(req.Tables))
	for _, table := range req.Tables {
		attachID, err := c.uploadTable(ctx, req.AppID, req.ZoneID, table.Name, table.LocalPath)
		if err != nil {
			return nil, err
		}
		result[table.Name] = attachID
	}
	c.logger.Info("tcaplus schema files uploaded",
		zap.Int64("app_id", req.AppID),
		zap.Int64("zone_id", req.ZoneID),
		zap.Int("file_count", len(req.Tables)),
	)
	return result, nil
}

func (c *httpOMSClient) ApplyTables(ctx context.Context, req ApplyTablesRequest) ([]TableApplyResult, error) {
	attachmentByTable, err := c.UploadAttachments(ctx, UploadAttachmentsRequest{
		AppID:  req.AppID,
		ZoneID: req.ZoneID,
		Tables: req.Tables,
	})
	if err != nil {
		return nil, err
	}

	// 逐个附件调 analyze-add-table-file，获取文件内实际定义的表名（OMS 解析结果）并标记来源文件。
	// 实际表名可能与文件名不同，且一个 TDR 文件可定义多张表；批量 analyze 的响应无法对应回文件。
	attachIDs := make([]int64, 0, len(req.Tables))
	analyzedEntries := make([]analyzeTableEntry, 0, len(req.Tables))
	legacyListNum := map[string]int64{}
	for _, t := range req.Tables {
		lists, err := legacyListTables(t)
		if err != nil {
			return nil, err
		}
		for name, num := range lists {
			legacyListNum[name] = num
		}
	}
	for _, t := range req.Tables {
		attachID := attachmentByTable[t.Name]
		attachIDs = append(attachIDs, attachID)
		entries, err := c.validateAndAnalyzeAttachments(ctx, req.AppID, []int64{attachID})
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			e.SourceFile = t.SourceFile
			analyzedEntries = append(analyzedEntries, e)
		}
	}
	analyzedNames := make([]string, 0, len(analyzedEntries))
	for _, e := range analyzedEntries {
		analyzedNames = append(analyzedNames, e.TableName)
	}
	c.logger.Info("tcaplus schema files analyzed",
		zap.Int64("zone_id", req.ZoneID),
		zap.Int("file_count", len(req.Tables)),
		zap.Strings("tables", analyzedNames),
	)

	// 幂等检查：先查询 Zone 内已存在的表，只对不存在的表提交 apply-add-table。
	// 这保证多区创建时某区失败重试不会因"表已存在"报 code=102。
	//
	// 注意：proto invalid_modify 的先删后建场景（SkipExistenceCheck=true）必须跳过此检查：
	// DeleteTables 是异步事务，立即 Apply 时表在 OMS 中仍存在，若此处检查到就会错误跳过建表。
	results := make([]TableApplyResult, 0, len(analyzedEntries))
	toApplyEntries := analyzedEntries

	if !req.SkipExistenceCheck {
		existingTables, listErr := c.ListTables(ctx, req.SetID, req.AppID, req.ZoneID)
		if listErr != nil {
			return nil, fmt.Errorf("list tables before apply: %w", listErr)
		}
		existingByName := make(map[string]struct{}, len(existingTables))
		for _, t := range existingTables {
			existingByName[t.Name] = struct{}{}
		}

		toApplyEntries = toApplyEntries[:0]
		for _, entry := range analyzedEntries {
			if _, exists := existingByName[entry.TableName]; exists {
				results = append(results, TableApplyResult{TableName: entry.TableName, SourceFile: entry.SourceFile})
				continue
			}
			toApplyEntries = append(toApplyEntries, entry)
		}

		if len(toApplyEntries) == 0 {
			c.logger.Info("tcaplus tables all already exist (idempotent)",
				zap.Int64("zone_id", req.ZoneID),
				zap.Strings("tables", analyzedNames),
			)
			return results, nil
		}
		if len(results) > 0 {
			alreadyNames := make([]string, 0, len(results))
			for _, r := range results {
				alreadyNames = append(alreadyNames, r.TableName)
			}
			c.logger.Info("tcaplus tables partially exist (idempotent skip)",
				zap.Int64("zone_id", req.ZoneID),
				zap.Strings("already_exist", alreadyNames),
			)
		}
	}

	tablesReq := make([]map[string]any, 0, len(toApplyEntries))
	for _, entry := range toApplyEntries {
		item := map[string]any{
			"zone_id":    req.ZoneID,
			"table_name": entry.TableName,
		}
		if num, ok := legacyListNum[entry.TableName]; ok {
			item["table_type"] = omsTableTypeList
			item["table_maxnum"] = num
		}
		tablesReq = append(tablesReq, item)
	}

	var body map[string]any
	if err := c.postJSON(ctx, omsPathApplyAddTable, map[string]any{
		"app_id":    req.AppID,
		"attach_id": attachIDs,
		"tables":    tablesReq,
	}, &body); err != nil {
		return nil, err
	}

	// 以 OMS 返回的实际表名为准，不关联 bkrepo 文件名。
	taskByTable := extractTaskIDsByTable(body)
	newTableNames := make([]string, 0, len(toApplyEntries))
	for _, entry := range toApplyEntries {
		results = append(results, TableApplyResult{
			TableName:     entry.TableName,
			SourceFile:    entry.SourceFile,
			TransactionID: taskIDToString(taskByTable[entry.TableName]),
		})
		newTableNames = append(newTableNames, entry.TableName)
	}
	c.logger.Info("tcaplus tables apply submitted",
		zap.Int64("zone_id", req.ZoneID),
		zap.Strings("tables", newTableNames),
		zap.Int("task_count", len(taskByTable)),
	)
	return results, nil
}

// CleanZoneTrans 清理目标 Zone 下的残留待审核工单，防止 OMS 因"工单未关闭"拒绝新申请。
//
// 实现分两步：
//  1. 调 /apply/apply-list（execute_status=0，待审核）查询该 Set 下该 Zone 的挂起工单 ID；
//  2. 若存在，调 /apply/withdraw-table-apply 批量撤回。
//
// 若该 Zone 下无挂起工单（首次 Create 或已被处理），直接返回空 CleanResult（noop）。
func (c *httpOMSClient) CleanZoneTrans(ctx context.Context, req CleanZoneTransRequest) (*CleanResult, error) {
	var listBody map[string]any
	if err := c.postJSON(ctx, omsPathApplyList, map[string]any{
		"app_id":         req.AppID,
		omsFieldSetID:    req.SetID,
		"zone_id":        []int64{req.ZoneID},
		"execute_status": 0, // 0=待审核（可撤回状态）
		"infinite":       true,
	}, &listBody); err != nil {
		return nil, err
	}

	applyIDs := extractApplyIDs(listBody)
	if len(applyIDs) == 0 {
		return &CleanResult{}, nil
	}

	var withdrawBody map[string]any
	if err := c.postJSON(ctx, omsPathWithdrawTableApply, map[string]any{
		"apply_ids": applyIDs,
		"memo":      "bk-env-governance: auto clean pending applies before zone operation",
	}, &withdrawBody); err != nil {
		// code=102（单据不是待处理状态）视为幂等成功。
		if isOMSCode102(withdrawBody) {
			c.logger.Info("tcaplus withdraw apply: some applies already non-pending, treated as clean",
				zap.Int64("zone_id", req.ZoneID),
				zap.Int("apply_count", len(applyIDs)),
			)
		} else {
			return nil, err
		}
	}

	abortedIDs := make([]string, 0, len(applyIDs))
	for _, id := range applyIDs {
		abortedIDs = append(abortedIDs, strconv.FormatInt(id, 10))
	}
	return &CleanResult{
		AbortedApplyIDs: abortedIDs,
	}, nil
}

func (c *httpOMSClient) TdrModifyCheck(
	ctx context.Context,
	req TdrModifyCheckRequest,
) (*TdrCheckResult, error) {
	if len(req.AttachmentIDs) == 0 {
		return nil, fmt.Errorf("tcaplus OMS TdrModifyCheck requires uploaded attachment_ids")
	}
	tables := tableNamesFromFiles(req.Tables)
	attachIDs := uniqueAttachmentIDs(req.AttachmentIDs)

	var body map[string]any
	if err := c.postJSON(ctx, omsPathAnalyzeModifyTable, map[string]any{
		"app_id":     req.AppID,
		"attach_ids": attachIDs,
		"tables": []map[string]any{
			{
				"zone_id":     req.ZoneID,
				"table_names": tables,
			},
		},
	}, &body); err != nil {
		return nil, err
	}

	// 响应 data 为数组，每个元素对应一个 zone 的结果；取第一个（单 zone 调用）。
	rawData, _ := body["data"].([]any)
	if len(rawData) == 0 {
		return &TdrCheckResult{}, nil
	}
	zoneResult, ok := rawData[0].(map[string]any)
	if !ok {
		return &TdrCheckResult{}, nil
	}

	result := &TdrCheckResult{
		InvalidModifyTables: extractStringSlice(zoneResult, "invaild_modify_table"),
		DiffFieldTables:     extractStringSlice(zoneResult, "diff_field_table"),
		OnlyFileTables:      extractStringSlice(zoneResult, "only_file_table"),
	}
	c.logger.Info("tcaplus modify check result",
		zap.Int64("zone_id", req.ZoneID),
		zap.Strings("diff_field", result.DiffFieldTables),
		zap.Strings("invalid_modify", result.InvalidModifyTables),
		zap.Strings("only_file", result.OnlyFileTables),
	)
	return result, nil
}

func (c *httpOMSClient) ModifyTables(
	ctx context.Context,
	req TableMutationRequest,
) ([]TableTransactionResult, error) {
	return c.tableMutation(ctx, omsPathApplyModifyTable, req)
}

func (c *httpOMSClient) RebuildTables(
	ctx context.Context,
	req TableMutationRequest,
) ([]TableTransactionResult, error) {
	return c.tableMutation(ctx, omsPathApplyRebuildTable, req)
}

func (c *httpOMSClient) DeleteTables(
	ctx context.Context,
	req DeleteTablesRequest,
) ([]TableTransactionResult, error) {
	if len(req.TableNames) == 0 {
		return nil, nil
	}
	tablesReq := make([]map[string]any, 0, len(req.TableNames))
	for _, name := range req.TableNames {
		tablesReq = append(tablesReq, map[string]any{
			"zone_id":           req.ZoneID,
			"table_name":        name,
			"auto_execute_task": true,
		})
	}
	var body map[string]any
	if err := c.postJSON(ctx, omsPathApplyDeleteTable, map[string]any{
		"app_id": req.AppID,
		"tables": tablesReq,
	}, &body); err != nil {
		return nil, err
	}
	c.logger.Info("tcaplus tables delete submitted",
		zap.Int64("app_id", req.AppID),
		zap.Int64("zone_id", req.ZoneID),
		zap.Strings("tables", req.TableNames),
	)
	return buildTableTransactionResultsFromTasks(body, req.TableNames), nil
}

func (c *httpOMSClient) TruncateTables(
	ctx context.Context,
	req TruncateTablesRequest,
) ([]TableTransactionResult, error) {
	if len(req.TableNames) == 0 {
		return nil, nil
	}
	var body map[string]any
	if err := c.postJSON(ctx, omsPathApplyTruncateTable, map[string]any{
		"app_id": req.AppID,
		"tables": []map[string]any{
			{
				"zone_id":           req.ZoneID,
				"table_names":       req.TableNames,
				"auto_execute_task": true,
			},
		},
	}, &body); err != nil {
		return nil, err
	}
	c.logger.Info("tcaplus tables truncate submitted",
		zap.Int64("app_id", req.AppID),
		zap.Int64("zone_id", req.ZoneID),
		zap.Strings("tables", req.TableNames),
	)
	return buildTableTransactionResultsFromTasks(body, req.TableNames), nil
}

func (c *httpOMSClient) DeleteZones(
	ctx context.Context,
	req DeleteZonesRequest,
) ([]ZoneTransactionResult, error) {
	var body map[string]any
	if err := c.postJSON(ctx, omsPathDeleteZones, map[string]any{
		"app_id":   req.AppID,
		"zone_ids": req.ZoneIDs,
	}, &body); err != nil {
		return nil, err
	}

	// 响应：data.success[*].{zone_id, trans_id, result}
	// trans_id 可为整数或字符串。
	successItems := extractMapSlice(body, "data", "success")
	transIDByZone := make(map[int64]string, len(successItems))
	for _, item := range successItems {
		zoneID := extractInt64(item, "zone_id")
		if zoneID <= 0 {
			continue
		}
		transID := extractString(item, "trans_id")
		if transID == "" {
			if n := extractInt64(item, "trans_id"); n > 0 {
				transID = strconv.FormatInt(n, 10)
			}
		}
		if transID != "" {
			transIDByZone[zoneID] = transID
		}
	}

	results := make([]ZoneTransactionResult, 0, len(req.ZoneIDs))
	for _, zoneID := range req.ZoneIDs {
		results = append(results, ZoneTransactionResult{
			ZoneID:        zoneID,
			TransactionID: transIDByZone[zoneID],
		})
	}
	c.logger.Info("tcaplus zones delete submitted",
		zap.Int64("app_id", req.AppID),
		zap.Int64s("zone_ids", req.ZoneIDs),
	)
	return results, nil
}

// tableMutation 是 ModifyTables/RebuildTables 共用的批量提交逻辑。
func (c *httpOMSClient) tableMutation(
	ctx context.Context,
	reqPath string,
	req TableMutationRequest,
) ([]TableTransactionResult, error) {
	if len(req.AttachmentIDs) == 0 {
		return nil, fmt.Errorf("tcaplus OMS table mutation requires uploaded attachment_ids")
	}
	tables := tableNamesFromFiles(req.Tables)
	attachIDs := uniqueAttachmentIDs(req.AttachmentIDs)

	tablesReq := make([]map[string]any, 0, len(tables))
	for _, name := range tables {
		tablesReq = append(tablesReq, map[string]any{
			"zone_id":    req.ZoneID,
			"table_name": name,
		})
	}

	var body map[string]any
	if err := c.postJSON(ctx, reqPath, map[string]any{
		"app_id":     req.AppID,
		"attach_ids": attachIDs,
		"tables":     tablesReq,
	}, &body); err != nil {
		return nil, err
	}
	// 从 path 截取操作名用于日志（如 apply-modify-table → modify）。
	opName := path.Base(reqPath)
	c.logger.Info("tcaplus tables mutation submitted",
		zap.String("operation", opName),
		zap.Int64("zone_id", req.ZoneID),
		zap.Strings("tables", tables),
	)
	return buildTableTransactionResultsFromTasks(body, tables), nil
}

func (c *httpOMSClient) GetTransaction(ctx context.Context, taskID int64) (*TransactionStatus, error) {
	var body map[string]any
	if err := c.postJSON(ctx, omsPathTaskInfo, map[string]any{
		"task_id": taskID,
	}, &body); err != nil {
		return nil, err
	}

	// 状态在 data.status
	var code int64
	var msg string
	if dataMap, ok := body["data"].(map[string]any); ok {
		code = extractInt64(dataMap, "status")
		msg = extractString(dataMap, "reason", "message", "msg", "err_msg")
	}

	// 任务状态字典：1=待点击执行, 2=等待执行队列中, 3=执行前准备中, 4=执行中, 5=已挂起,
	// 6=待恢复, 7=待回滚, 8=回滚中, 9=已成功完成, 10=异常结束。
	var phase TransactionPhase
	switch code {
	case 1, 2, 3, 4, 6, 7, 8:
		phase = TransactionPhaseRunning
	case 9:
		phase = TransactionPhaseSucceeded
	case 5, 10:
		// 5=已挂起需人工介入，插件无法继续推进，按失败处理
		phase = TransactionPhaseFailed
	default:
		return nil, fmt.Errorf("tcaplus OMS task %d returned unknown status %d", taskID, code)
	}
	return &TransactionStatus{
		TransactionID: strconv.FormatInt(taskID, 10),
		Phase:         phase,
		Message:       msg,
	}, nil
}

func (c *httpOMSClient) uploadTable(
	ctx context.Context,
	appID int64,
	zoneID int64,
	tableName string,
	localPath string,
) (int64, error) {
	file, err := os.Open(localPath)
	if err != nil {
		return 0, fmt.Errorf("open tcaplus table file %s: %w", tableName, err)
	}
	defer file.Close()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writer.WriteField("app_id", strconv.FormatInt(appID, 10)); err != nil {
		return 0, err
	}
	if err := writer.WriteField("zone_id", strconv.FormatInt(zoneID, 10)); err != nil {
		return 0, err
	}
	part, err := writer.CreateFormFile("file", path.Base(localPath))
	if err != nil {
		return 0, err
	}
	if _, err := io.Copy(part, file); err != nil {
		return 0, err
	}
	if err := writer.Close(); err != nil {
		return 0, err
	}

	var body map[string]any
	if err := c.do(ctx, http.MethodPost, omsPathFileUpload, &buf, writer.FormDataContentType(), &body); err != nil {
		return 0, err
	}
	// 新版接口返回字段为 attach_id（兼容旧版 attachment_id/id/data）
	attachID := extractInt64(body, "attach_id", "attachment_id", "id", "data")
	if attachID <= 0 {
		return 0, fmt.Errorf("tcaplus OMS upload returned empty attach_id for table %s", tableName)
	}
	return attachID, nil
}

// analyzeTableEntry 是 analyze-add-table-file 接口返回的单表解析结果。
type analyzeTableEntry struct {
	// TableName 是 OMS 从文件内容解析出的实际表名，可能与上传时的文件名不同。
	TableName string
	TableType int64
	// SourceFile 是定义该表的表结构文件在制品包内的路径，由调用方按附件回填。
	SourceFile string
}

// validateAndAnalyzeAttachments 调 /apply/analyze-add-table-file 校验已上传的表文件，
// 并返回 OMS 解析的实际表名列表。
// status=-1 的表视为无效，返回错误；status>=1 或 status=-2（白名单）允许通过。
func (c *httpOMSClient) validateAndAnalyzeAttachments(
	ctx context.Context,
	appID int64,
	attachIDs []int64,
) ([]analyzeTableEntry, error) {
	var body map[string]any
	if err := c.postJSON(ctx, omsPathAnalyzeAddTable, map[string]any{
		"app_id":    appID,
		"attach_id": attachIDs,
	}, &body); err != nil {
		return nil, err
	}

	// 响应 data 为数组，每个元素是一张表的解析结果（顺序与提交的 attach_id 一致）。
	rawData, _ := body["data"].([]any)
	entries := make([]analyzeTableEntry, 0, len(rawData))
	for _, item := range rawData {
		tableMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		status := extractInt64(tableMap, "status")
		tableName := extractString(tableMap, "table_name")
		if status == -1 {
			return nil, fmt.Errorf("tcaplus OMS analyze-add-table-file: table %q is invalid (status=-1)", tableName)
		}
		entries = append(entries, analyzeTableEntry{
			TableName: tableName,
			TableType: extractInt64(tableMap, "table_type"),
		})
	}
	return entries, nil
}

func (c *httpOMSClient) postJSON(ctx context.Context, reqPath string, body any, target any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal tcaplus OMS request: %w", err)
	}
	return c.do(ctx, http.MethodPost, reqPath, bytes.NewReader(data), "application/json", target)
}

func (c *httpOMSClient) do(
	ctx context.Context,
	method string,
	reqPath string,
	body io.Reader,
	contentType string,
	target any,
) error {
	cred, ok := OMSCredentialFrom(ctx)
	if !ok {
		return ErrOMSCredentialMissing
	}
	url := strings.TrimRight(c.cfg.APIURL, "/") + reqPath
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return fmt.Errorf("create tcaplus OMS request: %w", err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	sid, ts, nonce, sig := c.signHeaders(cred)
	req.Header.Set("X-Tcaplus-secretid", sid)
	req.Header.Set("X-Tcaplus-timestamp", ts)
	req.Header.Set("X-Tcaplus-nonce", nonce)
	req.Header.Set("X-Tcaplus-signature", sig)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("execute tcaplus OMS request: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read tcaplus OMS response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		c.logger.Error("tcaplus OMS HTTP error",
			zap.String("path", reqPath),
			zap.Int("status_code", resp.StatusCode),
			zap.String("body", string(respBody)),
		)
		return fmt.Errorf("tcaplus OMS status %d: %s", resp.StatusCode, string(respBody))
	}
	if len(respBody) == 0 {
		return nil
	}

	// 先解析顶层结构，检查 OMS 业务码（code != 0 表示业务失败，HTTP 仍为 200）。
	// zone/add 的错误信息在 msg，zone/delete 等接口在 message。
	var base struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Msg     string `json:"msg"`
	}
	if err := json.Unmarshal(respBody, &base); err != nil {
		return fmt.Errorf("decode tcaplus OMS response: %w", err)
	}
	if base.Message == "" {
		base.Message = base.Msg
	}
	// 先把完整响应体解析到 target（即使业务码非零，调用方可能需要检查响应字段）。
	if target != nil {
		if err := json.Unmarshal(respBody, target); err != nil {
			return fmt.Errorf("decode tcaplus OMS response body: %w", err)
		}
	}
	if base.Code != 0 {
		c.logger.Error("tcaplus OMS business error",
			zap.String("path", reqPath),
			zap.Int("code", base.Code),
			zap.String("message", base.Message),
			zap.String("body", string(respBody)),
		)
		return &OMSBusinessError{RawCode: base.Code, Message: base.Message}
	}
	return nil
}

// ─── 响应解析辅助函数 ────────────────────────────────────────────────────────

// buildTableTransactionResultsFromTasks 从新版 apply 响应的 task_list 中提取 task_id，
// 映射到各表名。task_id 以字符串形式存入 TransactionID 字段（与 PendingTask.RefID 兼容）。
func buildTableTransactionResultsFromTasks(body map[string]any, tables []string) []TableTransactionResult {
	taskList := extractMapSlice(body, "data", "task_list")
	taskByTable := make(map[string]int64, len(taskList))
	for _, task := range taskList {
		name := extractString(task, "table_name")
		// OMS 某些接口的 table_name 末尾有分号（如清空表），做兼容处理。
		name = strings.TrimRight(name, ";")
		taskID := extractInt64(task, "task_id")
		if name != "" && taskID > 0 {
			taskByTable[name] = taskID
		}
	}
	results := make([]TableTransactionResult, 0, len(tables))
	for _, name := range tables {
		results = append(results, TableTransactionResult{
			TableName:     name,
			TransactionID: taskIDToString(taskByTable[name]),
		})
	}
	return results
}

// extractTaskIDsByTable 从 apply-add-table 响应的 task_list 提取 table_name -> task_id 映射。
func extractTaskIDsByTable(body map[string]any) map[string]int64 {
	taskList := extractMapSlice(body, "data", "task_list")
	result := make(map[string]int64, len(taskList))
	for _, task := range taskList {
		name := strings.TrimRight(extractString(task, "table_name"), ";")
		taskID := extractInt64(task, "task_id")
		if name != "" && taskID > 0 {
			result[name] = taskID
		}
	}
	return result
}

// taskIDToString 把 task_id int64 转为字符串；0 返回空字符串（表示无任务）。
func taskIDToString(taskID int64) string {
	if taskID <= 0 {
		return ""
	}
	return strconv.FormatInt(taskID, 10)
}

// extractApplyIDs 从 apply-list 响应中提取工单 ID 列表（data.list[*].id）。
func extractApplyIDs(body map[string]any) []int64 {
	list := extractMapSlice(body, "data", "list")
	ids := make([]int64, 0, len(list))
	for _, item := range list {
		if id := extractInt64(item, "id"); id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// isOMSCode102 检查响应体的业务码是否为 102（单据不是待处理状态）。
func isOMSCode102(body map[string]any) bool {
	if body == nil {
		return false
	}
	code := extractInt64(body, "code")
	return code == 102
}

func extractMapSlice(root map[string]any, keys ...string) []map[string]any {
	for _, key := range keys {
		value, ok := root[key]
		if !ok {
			continue
		}
		if nested, ok := value.(map[string]any); ok {
			if items := extractMapSlice(nested, keys...); len(items) > 0 {
				return items
			}
		}
		items, ok := value.([]any)
		if !ok {
			continue
		}
		result := make([]map[string]any, 0, len(items))
		for _, item := range items {
			if m, ok := item.(map[string]any); ok {
				result = append(result, m)
			}
		}
		return result
	}
	return nil
}

func extractTableInfos(root map[string]any, keys ...string) ([]TableInfo, bool, error) {
	for _, key := range keys {
		value, ok := root[key]
		if !ok {
			continue
		}
		tables, found, err := tableInfosFromValue(value, keys...)
		if err != nil {
			return nil, true, err
		}
		if found {
			return tables, true, nil
		}
	}
	return nil, false, nil
}

func tableInfosFromValue(value any, keys ...string) ([]TableInfo, bool, error) {
	switch v := value.(type) {
	case []any:
		tables := make([]TableInfo, 0, len(v))
		for i, item := range v {
			switch table := item.(type) {
			case string:
				if table != "" {
					tables = append(tables, TableInfo{Name: table})
					continue
				}
				return nil, true, fmt.Errorf("tcaplus OMS table list item %d missing table name", i)
			case map[string]any:
				if name := extractString(table, "table_name", "TableName", "name"); name != "" {
					tables = append(tables, TableInfo{Name: name})
					continue
				}
				return nil, true, fmt.Errorf("tcaplus OMS table list item %d missing table name", i)
			default:
				return nil, true, fmt.Errorf("tcaplus OMS table list item %d has unsupported type %T", i, item)
			}
		}
		return tables, true, nil
	case map[string]any:
		for _, key := range keys {
			if nested, ok := v[key]; ok {
				tables, found, err := tableInfosFromValue(nested, keys...)
				if err != nil {
					return nil, true, err
				}
				if found {
					return tables, true, nil
				}
			}
		}
	}
	return nil, false, nil
}

func extractString(root map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := root[key]; ok {
			if s := anyToString(value); s != "" {
				return s
			}
			if nested, ok := value.(map[string]any); ok {
				if s := extractString(nested, keys...); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func extractInt64(root map[string]any, keys ...string) int64 {
	for _, key := range keys {
		if value, ok := root[key]; ok {
			if n, ok := anyToInt64(value); ok {
				return n
			}
			if nested, ok := value.(map[string]any); ok {
				if n := extractInt64(nested, keys...); n > 0 {
					return n
				}
			}
		}
	}
	return 0
}

func anyToString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case float64:
		return strconv.FormatInt(int64(v), 10)
	default:
		return ""
	}
}

// extractStringSlice 在嵌套 map 中按 keys 顺序查找首个能解析为字符串列表的字段。
// 列表元素支持 string、map（提取 "table_name"/"name"/"id"）或数字类型。
func extractStringSlice(root map[string]any, keys ...string) []string {
	for _, key := range keys {
		value, ok := root[key]
		if !ok {
			continue
		}
		if items := stringSliceFromAny(value); len(items) > 0 {
			return items
		}
		if nested, ok := value.(map[string]any); ok {
			if items := extractStringSlice(nested, keys...); len(items) > 0 {
				return items
			}
		}
	}
	if dataValue, ok := root["data"]; ok {
		if dataMap, ok := dataValue.(map[string]any); ok {
			return extractStringSlice(dataMap, keys...)
		}
	}
	return nil
}

func stringSliceFromAny(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		switch v := item.(type) {
		case string:
			if v != "" {
				result = append(result, v)
			}
		case map[string]any:
			if name := extractString(v, "table_name", "name", "TableName", "id"); name != "" {
				result = append(result, name)
			}
		default:
			if s := anyToString(item); s != "" {
				result = append(result, s)
			}
		}
	}
	return result
}

// tableNamesFromFiles 取出 TableFile.Name 序列，便于 OMS body 拼装。
// uniqueAttachmentIDs 返回去重排序后的附件 ID；一个文件定义多张表时各表共用同一附件。
func uniqueAttachmentIDs(byTable map[string]int64) []int64 {
	seen := make(map[int64]struct{}, len(byTable))
	ids := make([]int64, 0, len(byTable))
	for _, id := range byTable {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func tableNamesFromFiles(files []bkrepo.TableFile) []string {
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Name)
	}
	return names
}

func anyToInt64(value any) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case float64:
		return int64(v), true
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(v, 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}
