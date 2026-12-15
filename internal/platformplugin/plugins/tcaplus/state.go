package tcaplus

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// Tcaplus 组件生命周期通用 phase 常量。
const (
	phasePending             = "pending"
	phaseCreating            = "creating"
	phaseReady               = "ready"
	phaseFailed              = "failed"
	phaseApplying            = "applying"
	phaseAwaitingTransaction = "awaiting_transaction"
	phaseDeleting            = "deleting"
	phaseDeleted             = "deleted"
	phaseDrift               = "drift"
	phaseOrphaned            = "orphaned"
)

// Pending task kinds 在 Get 中按 kind 分派。
const (
	// pendingKindTransaction：Create/Update 表操作事务，完成后更新 tables_state.phase。
	pendingKindTransaction = "transaction"
	// pendingKindDeleteTransaction：Delete 表删除事务，完成后直接从 tables_state 移除该行。
	// 使用独立 Kind 避免依赖 tables_state.operation 判断是否为删除操作。
	pendingKindDeleteTransaction = "delete_transaction"
	pendingKindPostRebuild       = "post_rebuild_wait"
	pendingKindZoneDeletion      = "zone_deletion"
	pendingKindDeleteWaitZone    = "delete_wait_zone"
)

// pendingScopeTable 标记 pending task 作用于单张表。
const pendingScopeTable = "table"

// Lifecycle action 标识，用于 LastApply.Action。
const (
	lifecycleActionCreate = "create"
	lifecycleActionUpdate = "update"
	lifecycleActionDelete = "delete"
	lifecycleActionGet    = "get"
)

// TableOperation 描述某张表在 last_apply 中的变更类型。
const (
	tableOperationCreate   = "create"
	tableOperationModify   = "modify"
	tableOperationRebuild  = "rebuild"
	tableOperationDelete   = "delete"
	tableOperationTruncate = "truncate"
	tableOperationNoop     = "noop"
)

// TcaplusOutput 是 Create/Update/Delete/Get 返回给任务层持久化的状态骨架。
type TcaplusOutput struct {
	SetID int64 `json:"set_id"`
	// AppID 是业务在 Tcaplus OMS 上的 App ID（即 ProjectInfo），从 Create 阶段写入并在
	// Get/Update/Delete 全链路复用，避免每次都从 rawConfig 重新解析。
	AppID int64 `json:"app_id"`
	// ZoneID 是本组件的 Zone（zone_id_list 的第一个元素），供游戏服直接引用。
	ZoneID         int64               `json:"zone_id"`
	ZoneIDList     []int64             `json:"zone_id_list"`
	SchemaResolved *SchemaResolved     `json:"schema_resolved,omitempty"`
	ZonesState     []ZoneState         `json:"zones_state,omitempty"`
	TablesState    []TableState        `json:"tables_state,omitempty"`
	PendingTasks   []PendingTask       `json:"pending_tasks"`
	LastApply      *LastApply          `json:"last_apply,omitempty"`
	Status         types.UnifiedStatus `json:"status"`
}

// SchemaResolved 保存 bkrepo 表结构包摘要，不保存原始文件内容。
type SchemaResolved struct {
	FullPath      string                `json:"full_path"`
	PackageSHA256 string                `json:"package_sha256"`
	ManifestHash  string                `json:"manifest_hash"`
	Tables        []SchemaResolvedTable `json:"tables"`
}

// SchemaResolvedTable 是输出中可展示的表清单。
type SchemaResolvedTable struct {
	Name       string `json:"name"`
	Format     string `json:"format"`
	SourceFile string `json:"source_file"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
}

// ZoneState 记录单个 Zone 的来源与当前阶段。
// CreateToken 仅 managed Zone 写入，作为长期稳定指纹用于重试时识别"该 Zone 是不是上一次我们创建的"。
type ZoneState struct {
	ZoneKey        string `json:"zone_key"`
	ZoneID         int64  `json:"zone_id"`
	ZoneName       string `json:"zone_name,omitempty"`
	Source         string `json:"source"`
	ZoneTag        string `json:"zone_tag,omitempty"`
	CreateToken    string `json:"create_token,omitempty"`
	Phase          string `json:"phase"`
	Message        string `json:"message,omitempty"`
	LastModifiedAt string `json:"last_modified_at,omitempty"`
}

// TableState 记录单个 Zone 内单张表的申请状态。
// Owned 标记该表是否由本组件创建：managed Zone 内表全 true；adopted Zone 内仅本组件 AddTable 的表为 true。
// Delete 时 adopted Zone 只删 Owned=true 的表。
type TableState struct {
	ZoneID        int64  `json:"zone_id"`
	TableName     string `json:"table_name"`
	Format        string `json:"format,omitempty"`
	SourceFile    string `json:"source_file,omitempty"`
	SchemaHash    string `json:"schema_hash,omitempty"`
	AttachmentID  int64  `json:"attachment_id,omitempty"`
	Operation     string `json:"operation,omitempty"`
	TransactionID string `json:"transaction_id,omitempty"`
	Owned         bool   `json:"owned"`
	Phase         string `json:"phase"`
	Message       string `json:"message,omitempty"`
}

// PendingTask 记录需要 Get 继续推进的异步事务或 deadline。
// Kind=transaction：等 OMS 事务终态；Kind=post_rebuild_wait：等到 DeadlineUnix 后触发 TruncateTables；
// Kind=delete_wait_zone：等 ≥180s 后触发 DelZone。
type PendingTask struct {
	Kind         string `json:"kind"`
	RefID        string `json:"ref_id,omitempty"`
	Scope        string `json:"scope,omitempty"`
	ZoneID       int64  `json:"zone_id"`
	TableName    string `json:"table_name,omitempty"`
	DeadlineUnix int64  `json:"deadline_unix,omitempty"`
}

// LastApply 是最近一次 Create/Update/Delete 的摘要。
// Result 取值 success / failed / partial / noop。
type LastApply struct {
	TaskID         string         `json:"task_id,omitempty"`
	Action         string         `json:"action"`
	PackageSHA256  string         `json:"package_sha256,omitempty"`
	ManifestHash   string         `json:"manifest_hash,omitempty"`
	Operator       string         `json:"operator,omitempty"`
	StartedAt      string         `json:"started_at,omitempty"`
	FinishedAt     string         `json:"finished_at,omitempty"`
	CheckedAt      string         `json:"checked_at,omitempty"`
	Result         string         `json:"result,omitempty"`
	Message        string         `json:"message,omitempty"`
	DiffSummary    *DiffSummary   `json:"diff_summary,omitempty"`
	RemainingZones []int64        `json:"remaining_zones,omitempty"`
	Extras         map[string]any `json:"extras,omitempty"`
}

// DiffSummary 摘要 Update 决策时计算出的表级 diff。
type DiffSummary struct {
	Added     []string `json:"added,omitempty"`
	Modified  []string `json:"modified,omitempty"`
	Rebuilt   []string `json:"rebuilt,omitempty"`
	Deleted   []string `json:"deleted,omitempty"`
	Orphaned  []string `json:"orphaned,omitempty"`
	Unchanged []string `json:"unchanged,omitempty"`
}
