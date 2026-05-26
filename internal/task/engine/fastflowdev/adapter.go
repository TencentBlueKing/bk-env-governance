// Package fastflowdev provides the FastFlow-backed workflow engine adapter.
package fastflowdev

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	driverMySQL "github.com/go-sql-driver/mysql"
	fastflow "github.com/shiningrush/fastflow"
	mysqlKeeper "github.com/shiningrush/fastflow/keeper/mysql"
	"github.com/shiningrush/fastflow/pkg/entity"
	"github.com/shiningrush/fastflow/pkg/entity/run"
	"github.com/shiningrush/fastflow/pkg/mod"
	ffData "github.com/shiningrush/fastflow/pkg/utils/data"
	mysqlStore "github.com/shiningrush/fastflow/store/mysql"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
)

const defaultProjectID = "default"

var registerActionOnce sync.Once

// Adapter implements engine.WorkflowEngine with the FastFlow develop runtime.
type Adapter struct {
	initialized bool
	dryRun      bool
	cfg         engine.EngineConfig

	metadataDB    *gorm.DB
	metadataStore taskengine.MetadataStore
}

var _ engine.WorkflowEngine = (*Adapter)(nil)

// NewAdapter creates a FastFlow workflow engine adapter.
func NewAdapter() *Adapter {
	return &Adapter{}
}

// Init initializes metadata storage and, when enabled, the FastFlow runtime.
func (a *Adapter) Init(_ context.Context, cfg engine.EngineConfig) error {
	if a.initialized {
		return nil
	}
	if cfg.DatabaseDSN == "" {
		return fmt.Errorf("DatabaseDSN is required")
	}
	a.cfg = cfg
	a.dryRun = cfg.DryRun

	metaDB, err := gorm.Open(mysql.Open(cfg.DatabaseDSN), &gorm.Config{})
	if err != nil {
		return fmt.Errorf("init metadata db: %w", err)
	}
	a.metadataDB = metaDB
	a.metadataStore = taskengine.NewMySQLMetadataStore(metaDB)

	if a.dryRun {
		a.initialized = true
		return nil
	}

	mysqlCfg, err := driverMySQL.ParseDSN(cfg.DatabaseDSN)
	if err != nil {
		return fmt.Errorf("parse mysql dsn: %w", err)
	}
	workerKey := normalizeWorkerKey(cfg.ServerName)

	keeper := mysqlKeeper.NewKeeper(&mysqlKeeper.KeeperOption{
		Key:             workerKey,
		MySQLConfig:     mysqlCfg,
		MigrationSwitch: true,
	})
	if err := keeper.Init(); err != nil {
		return fmt.Errorf("init fastflow mysql keeper: %w", err)
	}

	store := mysqlStore.NewStore(&mysqlStore.StoreOption{
		MySQLConfig:     mysqlCfg,
		MigrationSwitch: true,
	})
	if err := store.Init(); err != nil {
		keeper.Close()
		return fmt.Errorf("init fastflow mysql store: %w", err)
	}

	fastflow.SetDagInstanceLifecycleHook(entity.DagInstanceLifecycleHook{
		BeforeSuccess: func(dagIns *entity.DagInstance) { a.onHook(dagIns, hookBeforeSuccess) },
		BeforeFail:    func(dagIns *entity.DagInstance) { a.onHook(dagIns, hookBeforeFail) },
		BeforeCancel:  func(dagIns *entity.DagInstance) { a.onHook(dagIns, hookBeforeCancel) },
		BeforeBlock:   func(dagIns *entity.DagInstance) { a.onHook(dagIns, hookBeforeBlock) },
	})

	registerActionOnce.Do(func() {
		fastflow.RegisterAction([]run.Action{&componentInstanceBridgeAction{}})
	})
	if err := fastflow.Init(&fastflow.InitialOption{
		Keeper: keeper,
		Store:  store,
	}); err != nil {
		store.Close()
		keeper.Close()
		return fmt.Errorf("init fastflow core: %w", err)
	}

	a.initialized = true
	return nil
}

// Close shuts down the FastFlow runtime and closes the metadata database handle.
func (a *Adapter) Close(_ context.Context) error {
	if !a.initialized {
		return nil
	}
	if !a.dryRun {
		fastflow.Close()
	}
	if a.metadataDB != nil {
		sqlDB, err := a.metadataDB.DB()
		if err == nil {
			_ = sqlDB.Close()
		}
	}
	a.initialized = false
	return nil
}

// SaveDAG upserts the workflow DAG definition into the FastFlow store.
func (a *Adapter) SaveDAG(ctx context.Context, dag *engine.WorkflowDAG) error {
	if dag == nil {
		return fmt.Errorf("dag is required")
	}
	if a.dryRun {
		return nil
	}
	ffDag, err := toFastflowDAG(dag)
	if err != nil {
		return err
	}
	oldDag, err := mod.GetStore().GetDag(ffDag.ID)
	if err != nil && !errors.Is(err, ffData.ErrDataNotFound) {
		return fmt.Errorf("get dag %q: %w", ffDag.ID, err)
	}
	if oldDag == nil {
		if err := mod.GetStore().CreateDag(ffDag); err != nil {
			return fmt.Errorf("create dag %q: %w", ffDag.ID, err)
		}
		return nil
	}
	if err := mod.GetStore().UpdateDag(ffDag); err != nil {
		return fmt.Errorf("update dag %q: %w", ffDag.ID, err)
	}
	return nil
}

// CreateTask persists task metadata for a workflow before engine start.
func (a *Adapter) CreateTask(ctx context.Context, req engine.CreateWorkflowRequest) (*engine.WorkflowInstance, error) {
	if req.TaskID == "" || req.DAG == nil {
		return nil, fmt.Errorf("TaskID and DAG are required")
	}
	projectID := req.ProjectID
	if projectID == "" {
		projectID = defaultProjectID
	}

	old, err := a.metadataStore.GetByProjectAndTask(ctx, projectID, req.TaskID)
	if err != nil {
		return nil, fmt.Errorf("query metadata: %w", err)
	}
	if old != nil {
		return metadataToWorkflowInstance(old), nil
	}

	dagBytes, err := engine.MarshalDAGJSON(req.DAG)
	if err != nil {
		return nil, fmt.Errorf("marshal dag snapshot: %w", err)
	}
	varsBytes, err := json.Marshal(req.Vars)
	if err != nil {
		return nil, fmt.Errorf("marshal vars snapshot: %w", err)
	}

	row := &model.TaskEngineMetadata{
		ProjectID: projectID,
		TaskID:    req.TaskID,
		Status:    engine.TaskMetaStatusInit,
		DagJSON:   model.JSON(dagBytes),
		VarsJSON:  model.JSON(varsBytes),
	}
	if err := a.metadataStore.Create(ctx, row); err != nil {
		return nil, fmt.Errorf("create metadata: %w", err)
	}
	return metadataToWorkflowInstance(row), nil
}

// StartTask creates the engine dag instance and transitions metadata to running.
func (a *Adapter) StartTask(ctx context.Context, taskID string) error {
	if taskID == "" {
		return fmt.Errorf("taskID is required")
	}
	row, err := a.metadataStore.GetByTaskID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("query metadata by taskID: %w", err)
	}
	if row == nil {
		return engine.ErrStartTaskMetadataNotFound(taskID)
	}
	if row.Status != engine.TaskMetaStatusInit {
		return engine.ErrStartTaskAlreadyStarted()
	}
	ok, err := a.metadataStore.TryTransitionStatus(
		ctx,
		row.ProjectID,
		row.TaskID,
		engine.TaskMetaStatusInit,
		engine.TaskMetaStatusStarting,
	)
	if err != nil {
		return fmt.Errorf("transition init->starting: %w", err)
	}
	if !ok {
		return engine.ErrStartTaskAlreadyStarted()
	}
	if a.dryRun {
		row.Status = engine.TaskMetaStatusRunning
		return a.metadataStore.Update(ctx, row)
	}

	dag, err := engine.UnmarshalDAGJSON(row.DagJSON)
	if err != nil {
		return a.markStartFailed(ctx, row, fmt.Errorf("unmarshal dag_json: %w", err))
	}
	if err := a.SaveDAG(ctx, dag); err != nil {
		return a.markStartFailed(ctx, row, err)
	}
	ffDag, err := toFastflowDAG(dag)
	if err != nil {
		return a.markStartFailed(ctx, row, err)
	}
	specVars, err := decodeSpecVars(row.VarsJSON)
	if err != nil {
		return a.markStartFailed(ctx, row, err)
	}
	if specVars == nil {
		specVars = make(map[string]string)
	}
	if specVars["workflow_id"] == "" {
		specVars["workflow_id"] = row.TaskID
	}
	dagIns, err := ffDag.Run(entity.TriggerManually, specVars)
	if err != nil {
		return a.markStartFailed(ctx, row, fmt.Errorf("dag run: %w", err))
	}
	ensureShareDataDict(dagIns)
	if err := mod.GetStore().CreateDagIns(dagIns); err != nil {
		return a.markStartFailed(ctx, row, fmt.Errorf("create dag instance: %w", err))
	}
	row.EngineDagInsID = &dagIns.ID
	row.Status = engine.TaskMetaStatusRunning
	row.Reason = ""
	if err := a.metadataStore.Update(ctx, row); err != nil {
		return fmt.Errorf("persist running metadata: %w", err)
	}
	return nil
}

// CancelTask cancels a non-terminal workflow instance in the engine.
func (a *Adapter) CancelTask(ctx context.Context, taskID string) error {
	dagInsID, err := a.resolveDagInsID(ctx, taskID)
	if err != nil {
		return engine.ErrTaskNotStartedEngine()
	}
	if a.dryRun {
		return nil
	}
	if err := a.requireDagInsNonTerminal(ctx, dagInsID); err != nil {
		return err
	}
	if err := mod.GetCommander().CancelDagIns(dagInsID); err != nil {
		return status.Errorf(codes.Internal, "任务引擎操作失败")
	}
	return nil
}

// PauseTask reports that pause semantics are not implemented by the adapter.
func (a *Adapter) PauseTask(_ context.Context, _ string) error {
	return engine.ErrPauseUnimplemented()
}

// ResumeTask resumes a blocked workflow instance in the engine.
func (a *Adapter) ResumeTask(ctx context.Context, taskID string) error {
	dagInsID, err := a.resolveDagInsID(ctx, taskID)
	if err != nil {
		return engine.ErrTaskNotStartedEngine()
	}
	if a.dryRun {
		return nil
	}
	dagIns, err := mod.GetStore().GetDagInstance(dagInsID)
	if err != nil {
		return fmt.Errorf("get dag instance: %w", err)
	}
	if dagIns == nil {
		return engine.ErrGetTaskNotFound()
	}
	if dagIns.Status != entity.DagInstanceStatusBlocked {
		return engine.ErrResumeTaskNotBlocked()
	}
	if err := mod.GetCommander().ContinueDagIns(dagInsID); err != nil {
		return status.Errorf(codes.Internal, "任务引擎操作失败")
	}
	return nil
}

// RetryTask retries a failed workflow instance in the engine.
func (a *Adapter) RetryTask(ctx context.Context, taskID string) error {
	dagInsID, err := a.resolveDagInsID(ctx, taskID)
	if err != nil {
		return engine.ErrTaskNotStartedEngine()
	}
	if a.dryRun {
		return nil
	}
	dagIns, err := mod.GetStore().GetDagInstance(dagInsID)
	if err != nil {
		return fmt.Errorf("get dag instance: %w", err)
	}
	if dagIns == nil {
		return engine.ErrGetTaskNotFound()
	}
	if dagIns.Status != entity.DagInstanceStatusFailed {
		return engine.ErrRetryTaskNotFailed()
	}
	if err := mod.GetCommander().RetryDagIns(dagInsID); err != nil {
		return status.Errorf(codes.Internal, "任务引擎操作失败")
	}
	return nil
}

// RollbackTask reports that rollback semantics are not implemented by the adapter.
func (a *Adapter) RollbackTask(_ context.Context, _ string) error {
	return engine.ErrRollbackUnimplemented()
}

// GetWorkflow returns workflow state from metadata and engine runtime state.
func (a *Adapter) GetWorkflow(ctx context.Context, taskID string) (*engine.WorkflowInstance, error) {
	row, err := a.metadataStore.GetByTaskID(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("query metadata by taskID: %w", err)
	}
	if row == nil {
		return nil, engine.ErrGetTaskNotFound()
	}
	out := metadataToWorkflowInstance(row)

	// Always populate Vars from metadata VarsJSON (which stores all vars from CreateTask).
	// dagIns.Vars may be empty because Dag.Run only includes vars declared in the DAG definition.
	out.Vars = decodeVarsJSONToAny(row.VarsJSON)

	if row.EngineDagInsID == nil || a.dryRun {
		return out, nil
	}
	dagIns, err := mod.GetStore().GetDagInstance(*row.EngineDagInsID)
	if err != nil {
		return nil, fmt.Errorf("get dag instance: %w", err)
	}
	out.Status = mapDagInstanceStatus(dagIns.Status)
	out.Reason = dagIns.Reason
	if len(out.Vars) == 0 {
		out.Vars = mapDagVars(dagIns.Vars)
	}
	out.CreatedAt = unixSecondsPtr(dagIns.CreatedAt)
	out.UpdatedAt = unixSecondsPtr(dagIns.UpdatedAt)
	if out.Status == engine.TaskMetaStatusSuccess ||
		out.Status == engine.TaskMetaStatusFailed ||
		out.Status == engine.TaskMetaStatusCanceled {
		out.CompletedAt = unixSecondsPtr(dagIns.UpdatedAt)
	}
	return out, nil
}

// ListSteps returns the task instances belonging to a workflow execution.
func (a *Adapter) ListSteps(ctx context.Context, taskID string) ([]*engine.WorkflowStep, error) {
	row, err := a.metadataStore.GetByTaskID(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("query metadata by taskID: %w", err)
	}
	if row == nil {
		// Task not in metadata: may be a legacy (pre-migration) task; signal NotFound so
		// TaskService.getLegacyTaskStepsOnNotFound can fall back to t_task_instance.
		return nil, engine.ErrGetTaskNotFound()
	}
	if row.EngineDagInsID == nil || a.dryRun {
		return []*engine.WorkflowStep{}, nil
	}
	taskIns, err := mod.GetStore().ListTaskInstance(&mod.ListTaskInstanceInput{DagInsID: *row.EngineDagInsID})
	if err != nil {
		return nil, fmt.Errorf("list task instances: %w", err)
	}
	dagIns, err := mod.GetStore().GetDagInstance(*row.EngineDagInsID)
	if err != nil {
		return nil, fmt.Errorf("get dag instance for share data: %w", err)
	}
	shareData := map[string]string{}
	if dagIns != nil && dagIns.ShareData != nil && dagIns.ShareData.Dict != nil {
		shareData = dagIns.ShareData.Dict
	}
	steps := make([]*engine.WorkflowStep, 0, len(taskIns))
	for _, t := range taskIns {
		output := map[string]any{}
		if raw, ok := shareData[t.TaskID]; ok {
			output = parseStepOutput(raw)
		}
		var finishedAt *time.Time
		switch t.Status {
		case entity.TaskInstanceStatusSuccess,
			entity.TaskInstanceStatusFailed,
			entity.TaskInstanceStatusCanceled,
			entity.TaskInstanceStatusSkipped:
			finishedAt = unixSecondsPtr(t.UpdatedAt)
		}
		steps = append(steps, &engine.WorkflowStep{
			ID:         t.ID,
			Name:       t.Name,
			Key:        t.TaskID,
			Status:     mapTaskInstanceStatus(t.Status),
			Reason:     t.Reason,
			Input:      t.Params,
			Output:     output,
			StartedAt:  unixSecondsPtr(t.CreatedAt),
			FinishedAt: finishedAt,
		})
	}
	return steps, nil
}

func (a *Adapter) resolveDagInsID(ctx context.Context, taskID string) (string, error) {
	row, err := a.metadataStore.GetByTaskID(ctx, taskID)
	if err != nil {
		return "", fmt.Errorf("query metadata by taskID: %w", err)
	}
	if row == nil || row.EngineDagInsID == nil || *row.EngineDagInsID == "" {
		return "", fmt.Errorf("task %s is not started yet", taskID)
	}
	return *row.EngineDagInsID, nil
}

func (a *Adapter) markStartFailed(ctx context.Context, row *model.TaskEngineMetadata, reason error) error {
	row.Status = engine.TaskMetaStatusFailed
	row.Reason = reason.Error()
	_ = a.metadataStore.Update(ctx, row)
	return reason
}

func (a *Adapter) requireDagInsNonTerminal(_ context.Context, dagInsID string) error {
	if a.dryRun {
		return nil
	}
	dagIns, err := mod.GetStore().GetDagInstance(dagInsID)
	if err != nil {
		return fmt.Errorf("get dag instance: %w", err)
	}
	if dagIns == nil {
		return engine.ErrGetTaskNotFound()
	}
	switch dagIns.Status {
	case entity.DagInstanceStatusSuccess, entity.DagInstanceStatusFailed, entity.DagInstanceStatusCanceled:
		return engine.ErrCancelTaskAlreadyEnded()
	default:
		return nil
	}
}

func (a *Adapter) onHook(dagIns *entity.DagInstance, hookEvent string) {
	if dagIns == nil || dagIns.ID == "" {
		return
	}
	status, terminal := mapStatusFromHook(hookEvent)
	if status == "" {
		return
	}
	ctx := context.Background()
	row, err := a.metadataStore.GetByEngineDagInsID(ctx, dagIns.ID)
	if err != nil || row == nil {
		return
	}
	row.Status = status
	row.Reason = dagIns.Reason
	_ = a.metadataStore.Update(ctx, row)

	if terminal && a.cfg.OnWorkflowEnd != nil {
		// Read vars from metadata VarsJSON (which stores all vars from CreateTask).
		// dagIns.Vars may be empty because Dag.Run only includes vars declared in the
		// DAG definition, silently dropping specVars not present in d.Vars.
		vars := decodeVarsJSONToAny(row.VarsJSON)
		if len(vars) == 0 {
			vars = mapVarsToAny(dagIns.Vars)
		}
		taskType := ""
		if v, ok := vars["task_type"]; ok {
			taskType = fmt.Sprint(v)
		}
		_, _ = NotifyWorkflowEndIfUnclaimed(
			ctx,
			a.metadataStore,
			row.ProjectID,
			row.TaskID,
			func(taskID, tt, st, reason string, v map[string]any) {
				a.cfg.OnWorkflowEnd(taskID, tt, st, reason, v)
			},
			taskType,
			status,
			dagIns.Reason,
			vars,
		)
	}
}

func normalizeWorkerKey(raw string) string {
	base := strings.TrimSpace(raw)
	if base == "" {
		return "task-worker-1"
	}
	parts := strings.Split(base, "-")
	if len(parts) >= 2 {
		if _, err := strconv.Atoi(parts[len(parts)-1]); err == nil {
			return base
		}
	}
	return base + "-1"
}
