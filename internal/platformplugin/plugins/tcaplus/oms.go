// Package tcaplus implements the Tcaplus platform plugin.
package tcaplus

import (
	"context"
	"errors"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
)

// ErrOMSZoneNotFound 表示 OMS 上不存在指定 Zone。
var ErrOMSZoneNotFound = errors.New("tcaplus oms: zone not found")

// OMSClient 描述 Tcaplus 插件 Create/Update/Delete/Get 依赖的 OMS 能力边界。
//
// 接口冻结后，Create 仅消费 GetZone/CreateZone/ListTables/ApplyTables/GetTransaction；
// Update/Delete 额外消费 CleanZoneTrans/TdrModifyCheck/ModifyTables/RebuildTables/
// DeleteTables/TruncateTables/DeleteZones。OMS 非零业务码以 *OMSBusinessError 返回。
type OMSClient interface {
	// GetZone 按 (appID, zoneID) 查询 Zone；ZoneID 在 App 内唯一，返回的 SetID 为 Zone 实际所属 Set。
	GetZone(ctx context.Context, appID, zoneID int64) (*ZoneInfo, error)
	// ListZones 列出 setID 下全部 Zone，纳管时 zone_ids 为空则调此方法自动发现。
	// 对应 OMS /v2/webservice/zone/zone-list（infinite=true 仅返回 zone_id/zone_name）。
	ListZones(ctx context.Context, setID, appID int64) ([]ZoneInfo, error)
	// ListAppZones 不带 set_id 列出 App 下全部 Zone，SetID 取自响应；ZoneTag 不在返回中，需按 ID 精确查询。
	ListAppZones(ctx context.Context, appID int64) ([]ZoneInfo, error)
	// ListSets 列出指定 App 下全部 Set（集群），供 UI 下拉选择。
	// 对应 OMS /v2/webservice/app/all-set-info-in-app。
	ListSets(ctx context.Context, appID int64) ([]SetInfo, error)
	CreateZone(ctx context.Context, req CreateZoneRequest) (*ZoneInfo, error)
	ListTables(ctx context.Context, setID, appID, zoneID int64) ([]TableInfo, error)
	ApplyTables(ctx context.Context, req ApplyTablesRequest) ([]TableApplyResult, error)
	// GetTransaction 查询单个 OMS 任务状态，taskID 来自各 apply 接口 task_list[*].task_id。
	// 对应 OMS /v2/webservice/task/task-info（POST body: {task_id}）。
	GetTransaction(ctx context.Context, taskID int64) (*TransactionStatus, error)

	// UploadAttachments 把一组 TableFile 上传到 OMS，返回 table_name -> attach_id。
	// Update 在 TdrModifyCheck/ModifyTables/RebuildTables 之前必须先上传文件。
	// 对应 OMS /v2/webservice/file/upload。
	UploadAttachments(ctx context.Context, req UploadAttachmentsRequest) (map[string]int64, error)

	// CleanZoneTrans 强制清理目标 Zone 的待审批工单（withdraw-table-apply）。
	// 是 Create/Update/Delete/ExecuteAction 进入前的"现网验证最关键的一步"。
	CleanZoneTrans(ctx context.Context, req CleanZoneTransRequest) (*CleanResult, error)

	// TdrModifyCheck 调 /apply/analyze-modify-table，把待变更表分成
	// invalid_modify/diff_field/only_file 三类，Update 据此决定走哪条分支。
	TdrModifyCheck(ctx context.Context, req TdrModifyCheckRequest) (*TdrCheckResult, error)

	// ModifyTables 调 /apply/apply-modify-table，对 diff_field_table 做兼容字段在线修改。
	ModifyTables(ctx context.Context, req TableMutationRequest) ([]TableTransactionResult, error)

	// RebuildTables 调 /apply/apply-rebuild-table，对 invalid_modify_table 且 keep_data=false 做重建。
	// Update 之后需要保留 ≥180s 的 deadline 再触发 TruncateTables。
	RebuildTables(ctx context.Context, req TableMutationRequest) ([]TableTransactionResult, error)

	// DeleteTables 调 /apply/apply-delete-table，managed/adopted 路径均使用。
	DeleteTables(ctx context.Context, req DeleteTablesRequest) ([]TableTransactionResult, error)

	// TruncateTables 调 /apply/apply-truncate-table，rebuild 后清档。
	TruncateTables(ctx context.Context, req TruncateTablesRequest) ([]TableTransactionResult, error)

	// DeleteZones 调 /zone/delete，仅 Delete 中 managed Zone 完整回收时使用。
	DeleteZones(ctx context.Context, req DeleteZonesRequest) ([]ZoneTransactionResult, error)
}

// ZoneInfo 是 OMS Zone 摘要。
type ZoneInfo struct {
	SetID    int64
	ZoneID   int64
	ZoneName string
	ZoneTag  string
}

// SetInfo 是 OMS Set（集群）摘要，对应 all-set-info-in-app 接口返回的 set_list 条目。
type SetInfo struct {
	SetID   int64
	SetName string
}

// CreateZoneRequest 是创建 managed Zone 的请求。
type CreateZoneRequest struct {
	SetID    int64
	AppID    int64
	ZoneID   int64
	ZoneName string
	ZoneTag  string
	// ZoneType 区类型：1=线上运营区（默认），2=非线上运营区。
	// 对应 OMS /zone/add 中的 zone_type 必填字段。
	ZoneType int
}

// TableInfo 是 OMS Zone 内已有表摘要。
type TableInfo struct {
	Name string
	// Format 是 OMS 返回的表 fmt（"xml"/"proto"），用于 Update 决策是否允许 Rebuild。
	// 部分 OMS 接口不返回该字段，调用方需自行兜底（默认按 manifest 中记录的 Format）。
	Format string
}

// UploadAttachmentsRequest 描述一次批量上传请求。
type UploadAttachmentsRequest struct {
	SetID  int64
	AppID  int64
	ZoneID int64
	Tables []bkrepo.TableFile
}

// ApplyTablesRequest 是向单个 Zone 提交建表申请的请求。
type ApplyTablesRequest struct {
	SetID          int64
	AppID          int64
	ZoneID         int64
	Tables         []bkrepo.TableFile
	PackageSHA256  string
	ManifestHash   string
	ComponentID    string
	SchemaFullPath string
	// SkipExistenceCheck 为 true 时跳过建表前的 ListTables 幂等检查。
	// 用于 proto invalid_modify 的先删后建场景：Delete 事务异步执行，
	// 立即 Apply 时表在 OMS 中仍存在，幂等检查会错误跳过建表请求。
	SkipExistenceCheck bool
}

// TableApplyResult 是单表上传/建表申请结果。
// TableApplyResult 是 ApplyTables 返回的单表申请结果。
// TableName 为 OMS 从文件内容解析出的实际表名，与上传文件名无关。
type TableApplyResult struct {
	TableName     string
	SourceFile    string
	AttachmentID  int64
	TransactionID string
	Message       string
}

// CleanZoneTransRequest 描述 CleanZoneTrans 入参。
type CleanZoneTransRequest struct {
	SetID  int64
	AppID  int64
	ZoneID int64
}

// CleanResult 描述一次 CleanZoneTrans 的产物。
// AbortedApplyIDs 是 abortapply 取消的待审批工单 ID；
// AdvancedTransactionIDs 是 applyTran 推进的卡住事务 ID。
type CleanResult struct {
	AbortedApplyIDs        []string
	AdvancedTransactionIDs []string
}

// TdrModifyCheckRequest 描述 TdrModifyCheck 入参。
// Tables 复用 bkrepo.TableFile，承载本地解压后的文件路径以便走 multipart 上传。
type TdrModifyCheckRequest struct {
	SetID          int64
	AppID          int64
	ZoneID         int64
	Tables         []bkrepo.TableFile
	AttachmentIDs  map[string]int64
	PackageSHA256  string
	ManifestHash   string
	ComponentID    string
	SchemaFullPath string
}

// TdrCheckResult 是 TdrModifyCheck 的分类结果，对应 OMS 三段返回。
type TdrCheckResult struct {
	InvalidModifyTables []string
	DiffFieldTables     []string
	OnlyFileTables      []string
}

// TableMutationRequest 描述对一组已存在表的 modify/rebuild 申请。
// AttachmentIDs 必须与 Tables 一一对应；OMS 仅接受先上传后申请。
type TableMutationRequest struct {
	SetID         int64
	AppID         int64
	ZoneID        int64
	Tables        []bkrepo.TableFile
	AttachmentIDs map[string]int64
	ComponentID   string
}

// DeleteTablesRequest 描述对一组表的删除申请，不再需要 attachment。
type DeleteTablesRequest struct {
	SetID       int64
	AppID       int64
	ZoneID      int64
	TableNames  []string
	ComponentID string
}

// TruncateTablesRequest 描述对一组表的清档申请，OMS 会保留表结构。
type TruncateTablesRequest struct {
	SetID       int64
	AppID       int64
	ZoneID      int64
	TableNames  []string
	ComponentID string
}

// DeleteZonesRequest 描述对一组 managed Zone 的批量删除请求。
type DeleteZonesRequest struct {
	SetID       int64
	AppID       int64
	ZoneIDs     []int64
	ComponentID string
}

// TableTransactionResult 描述某张表事务级返回，复用于 modify/rebuild/delete/truncate。
type TableTransactionResult struct {
	TableName     string
	TransactionID string
	Message       string
}

// ZoneTransactionResult 描述某个 Zone 的事务级返回，用于 DeleteZones。
type ZoneTransactionResult struct {
	ZoneID        int64
	TransactionID string
	Message       string
}

// TransactionPhase 表示 OMS 事务阶段。
type TransactionPhase string

const (
	// TransactionPhaseRunning 表示事务仍在进行中。
	TransactionPhaseRunning TransactionPhase = "running"
	// TransactionPhaseSucceeded 表示事务成功结束。
	TransactionPhaseSucceeded TransactionPhase = "succeeded"
	// TransactionPhaseFailed 表示事务失败结束。
	TransactionPhaseFailed TransactionPhase = "failed"
)

// TransactionStatus 是 OMS 事务状态摘要。
type TransactionStatus struct {
	TransactionID string
	Phase         TransactionPhase
	Message       string
}

func errorsIsOMSZoneNotFound(err error) bool {
	return errors.Is(err, ErrOMSZoneNotFound)
}
