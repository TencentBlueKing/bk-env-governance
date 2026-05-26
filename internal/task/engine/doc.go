// Package engine defines the project-side workflow engine boundary for FastFlow migration.
//
// # DAG snapshot (dag_json)
//
// CreateTask persists pending metadata only. The dag_json column stores a JSON snapshot of
// the workflow DAG at creation time (equivalent to today’s CreateTaskInstance + SaveDag).
// StartTask loads dag_json, upserts the DAG into the target engine store, then Dag.Run +
// CreateDagIns. If the service binary changes between Create and Start, the pending row still
// runs the snapshotted definition; forcing “latest DAG” is out of scope for this migration.
//
// # Table initialization
//
// Application-owned table task_engine_metadata is created via GORM AutoMigrate from
// cmd/migrate (alongside other models). Target develop engine tables (keeper/store) are
// created when the FastFlow develop adapter runs Init with AutoMigrate (Phase 2), not by
// any legacy workflow-engine SQL bundle.
//
// # Phase 5: gRPC 错误语义（develop 适配器）
//
// 对外错误使用 google.golang.org/grpc/status（见 grpc_errors.go），
// 避免将 commander 原始错误串透传给 API。
// Rollback / Pause → Unimplemented；
// Cancel 终态 / Retry 非 failed / Resume 非 blocked / 未启动 → FailedPrecondition；
// 无 metadata 的 Get / Start → NotFound（文案见各构造函数）。
package engine
