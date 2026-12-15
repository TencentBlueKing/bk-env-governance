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

	// 可选函数钩子，仅用于单元测试替换 FastFlow 全局依赖；生产环境为 nil 时走默认实现。
	getDagInstanceFn func(dagInsID string) (*entity.DagInstance, error)
	retryDagInsFn    func(dagInsID string) error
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
	// operator 由 req.Operator 单独传入，需并入 vars 快照，才能在运行期通过 GetVar("operator")
	// 供动作（如 lifecycle hook）读取部署发起人。
	vars := req.Vars
	if req.Operator != "" {
		if vars == nil {
			vars = make(map[string]any, 1)
		}
		if _, ok := vars["operator"]; !ok {
			vars["operator"] = req.Operator
		}
	}
	varsBytes, err := json.Marshal(vars)
	if err != nil {
		return nil, fmt.Errorf("marshal vars snapshot: %w", err)
	}

	spaceID := req.SpaceID
	if spaceID == "" && vars != nil {
		if v, ok := vars["space_id"]; ok {
			spaceID = fmt.Sprint(v)
		}
	}
	envID := req.EnvironmentID
	if envID == "" && vars != nil {
		if v, ok := vars["environment_id"]; ok {
			envID = fmt.Sprint(v)
		}
	}
	taskType := req.TaskType
	if taskType == "" && vars != nil {
		if v, ok := vars["task_type"]; ok {
			taskType = fmt.Sprint(v)
		}
	}
	name := req.Name
	if name == "" && req.DAG != nil {
		name = req.DAG.Name
	}
	createdBy := req.Operator
	if createdBy == "" && vars != nil {
		if v, ok := vars["operator"]; ok {
			createdBy = fmt.Sprint(v)
		}
	}
	triggerType := req.TriggerType
	if triggerType == "" {
		triggerType = "manual"
	}

	row := &model.TaskEngineMetadata{
		ProjectID:     projectID,
		TaskID:        req.TaskID,
		SpaceID:       spaceID,
		EnvironmentID: envID,
		Name:          name,
		Description:   req.Description,
		TaskType:      taskType,
		Priority:      req.Priority,
		TriggerType:   triggerType,
		TriggerSource: req.TriggerSource,
		CreatedBy:     createdBy,
		Status:        engine.TaskMetaStatusInit,
		DagJSON:       model.JSON(dagBytes),
		VarsJSON:      model.JSON(varsBytes),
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
		now := time.Now()
		row.Status = engine.TaskMetaStatusRunning
		if row.StartedAt == nil {
			row.StartedAt = &now
		}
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
	// Dag.Run 仅保留 DAG 定义中声明过的变量(d.Vars)，会静默丢弃未声明的 specVars。
	// 而本引擎的 DAG 未声明变量，故运行期 GetVar 取不到 operator/workflow_id 等。
	// 这里将 specVars 全量补写回实例变量，保证动作执行时可通过 GetVar 读取。
	if dagIns.Vars == nil {
		dagIns.Vars = entity.DagInstanceVars{}
	}
	for k, v := range specVars {
		if _, ok := dagIns.Vars[k]; !ok {
			dagIns.Vars[k] = entity.DagInstanceVar{Value: v}
		}
	}
	ensureShareDataDict(dagIns)
	if err := mod.GetStore().CreateDagIns(dagIns); err != nil {
		return a.markStartFailed(ctx, row, fmt.Errorf("create dag instance: %w", err))
	}
	now := time.Now()
	row.EngineDagInsID = &dagIns.ID
	row.Status = engine.TaskMetaStatusRunning
	row.Reason = ""
	if row.StartedAt == nil {
		row.StartedAt = &now
	}
	if err := a.metadataStore.Update(ctx, row); err != nil {
		return fmt.Errorf("persist running metadata: %w", err)
	}
	return nil
}

// CancelTask cancels a non-terminal workflow instance in the engine.
// 当任务尚未启动（Status == init 且 EngineDagInsID == nil）时，直接将元数据置为 canceled 返回，
// 不触碰 FastFlow 引擎且不触发 OnWorkflowEnd，用于建单后并发抢占失败的补偿清理。
func (a *Adapter) CancelTask(ctx context.Context, taskID string) error {
	row, err := a.metadataStore.GetByTaskID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("query metadata by taskID: %w", err)
	}
	if row != nil && row.Status == engine.TaskMetaStatusInit && row.EngineDagInsID == nil {
		won, err := a.cancelInitTask(ctx, row)
		if err != nil || won {
			return err
		}
		// 启动请求可能已经抢先写入 starting；不能用旧的 init 快照覆盖。
		row, err = a.metadataStore.GetByTaskID(ctx, taskID)
		if err != nil {
			return fmt.Errorf("reload task after cancel conflict: %w", err)
		}
		if row != nil && row.Status == engine.TaskMetaStatusCanceled && row.EngineDagInsID == nil {
			return nil
		}
	}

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

// CancelInitTask 仅取消尚未启动的任务，和 StartTask 的 init -> starting 互斥。
func (a *Adapter) CancelInitTask(ctx context.Context, taskID string) error {
	row, err := a.metadataStore.GetByTaskID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("query task metadata: %w", err)
	}
	if row == nil {
		return engine.ErrGetTaskNotFound()
	}
	if row.Status == engine.TaskMetaStatusInit && row.EngineDagInsID == nil {
		won, err := a.cancelInitTask(ctx, row)
		if err != nil || won {
			return err
		}
		row, err = a.metadataStore.GetByTaskID(ctx, taskID)
		if err != nil {
			return fmt.Errorf("reload task after cancel conflict: %w", err)
		}
	}
	if row != nil && row.Status == engine.TaskMetaStatusCanceled && row.EngineDagInsID == nil {
		return nil
	}
	return status.Error(codes.FailedPrecondition, "任务已离开 init，不能执行补偿取消")
}

func (a *Adapter) cancelInitTask(ctx context.Context, row *model.TaskEngineMetadata) (bool, error) {
	won, err := a.metadataStore.TryTransitionStatus(
		ctx, row.ProjectID, row.TaskID, engine.TaskMetaStatusInit, engine.TaskMetaStatusCanceled,
	)
	if err != nil {
		return false, fmt.Errorf("transition init->canceled: %w", err)
	}
	return won, nil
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
// 在提交底层 RetryDagIns 之前先将 task_engine_metadata 原子复位为 starting 且 callback_notified=false，
// 避免并发 GetTask/GetEnvironment 在 FastFlow parser 消费重试命令前读到旧的 failed 状态并误触发回调；
// 引擎同步接收重试命令后，再条件推进元数据为 running；若引擎提交失败则补偿恢复原元数据状态。
func (a *Adapter) RetryTask(ctx context.Context, taskID string) error {
	row, err := a.metadataStore.GetByTaskID(ctx, taskID)
	if err != nil {
		return fmt.Errorf("query metadata by taskID: %w", err)
	}
	if row == nil || row.EngineDagInsID == nil || *row.EngineDagInsID == "" {
		return engine.ErrTaskNotStartedEngine()
	}
	dagInsID := *row.EngineDagInsID
	if a.dryRun {
		if row.Status != engine.TaskMetaStatusFailed && !row.CallbackNotified {
			return engine.ErrRetryTaskNotFailed()
		}
		ok, resetErr := a.metadataStore.TryResetForRetry(ctx, row.ProjectID, row.TaskID)
		if resetErr != nil {
			return fmt.Errorf("reset metadata for retry: %w", resetErr)
		}
		if !ok {
			return engine.ErrRetryTaskNotFailed()
		}
		_, _ = a.metadataStore.TryTransitionStatus(
			ctx,
			row.ProjectID,
			row.TaskID,
			engine.TaskMetaStatusStarting,
			engine.TaskMetaStatusRunning,
		)
		return nil
	}
	dagIns, err := a.getDagInstance(dagInsID)
	if err != nil {
		return fmt.Errorf("get dag instance: %w", err)
	}
	if dagIns == nil {
		return engine.ErrGetTaskNotFound()
	}
	if dagIns.Status != entity.DagInstanceStatusFailed {
		return engine.ErrRetryTaskNotFailed()
	}

	prevStatus := row.Status
	prevReason := row.Reason
	prevCallbackNotified := row.CallbackNotified
	needReset := prevStatus == engine.TaskMetaStatusFailed || prevCallbackNotified
	if needReset {
		ok, resetErr := a.metadataStore.TryResetForRetry(ctx, row.ProjectID, row.TaskID)
		if resetErr != nil {
			return fmt.Errorf("reset metadata for retry: %w", resetErr)
		}
		if !ok {
			return engine.ErrRetryTaskNotFailed()
		}
	}

	if err := a.retryDagIns(dagInsID); err != nil {
		if needReset {
			recoveryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			current, queryErr := a.getDagInstance(dagInsID)
			if queryErr == nil && current != nil {
				if current.Status != entity.DagInstanceStatusFailed ||
					(current.Cmd != nil && current.Cmd.Name == entity.CommandNameRetry) {
					if _, err := a.metadataStore.TryTransitionStatus(recoveryCtx, row.ProjectID, row.TaskID,
						engine.TaskMetaStatusStarting, engine.TaskMetaStatusRunning); err != nil {
						return fmt.Errorf("persist accepted retry status: %w", err)
					}
					return nil
				}
				if err := a.metadataStore.RestoreAfterRetryError(recoveryCtx, row.ProjectID, row.TaskID,
					prevStatus, prevReason, prevCallbackNotified, row.FinishedAt); err != nil {
					return fmt.Errorf("restore metadata after failed retry: %w", err)
				}
			}
		}
		return status.Errorf(codes.Internal, "任务引擎操作失败")
	}

	// 若重试尚未快速进入终态（onHook 尚未覆写 status），将 starting 推进为 running。
	if needReset {
		_, _ = a.metadataStore.TryTransitionStatus(
			ctx,
			row.ProjectID,
			row.TaskID,
			engine.TaskMetaStatusStarting,
			engine.TaskMetaStatusRunning,
		)
	}
	return nil
}

func (a *Adapter) getDagInstance(dagInsID string) (*entity.DagInstance, error) {
	if a.getDagInstanceFn != nil {
		return a.getDagInstanceFn(dagInsID)
	}
	return mod.GetStore().GetDagInstance(dagInsID)
}

func (a *Adapter) retryDagIns(dagInsID string) error {
	if a.retryDagInsFn != nil {
		return a.retryDagInsFn(dagInsID)
	}
	return mod.GetCommander().RetryDagIns(
		dagInsID,
		mod.CommSync(),
		mod.CommSyncTimeout(10*time.Second),
		mod.CommSyncInterval(100*time.Millisecond),
	)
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
	dagIns, err := a.getDagInstance(*row.EngineDagInsID)
	if err != nil {
		return nil, fmt.Errorf("get dag instance: %w", err)
	}
	// 重试提交窗口期内（元数据为 starting 或引擎 Cmd=retry 尚未被 parser 消费），
	// 底层 dagIns.Status 仍短暂保留旧的 failed，此处对外统一视为 running，
	// 防止并发 GetTask/GetEnvironment 将旧失败态误判为新终态并抢占回调。
	retryQueued := dagIns.Cmd != nil && dagIns.Cmd.Name == entity.CommandNameRetry
	retrySubmitting := row.Status == engine.TaskMetaStatusStarting && time.Since(row.UpdatedAt) < time.Minute
	if row.Status == engine.TaskMetaStatusStarting && !retrySubmitting && !retryQueued &&
		dagIns.Status == entity.DagInstanceStatusFailed {
		won, err := a.metadataStore.TryTransitionStatus(ctx, row.ProjectID, row.TaskID,
			engine.TaskMetaStatusStarting, engine.TaskMetaStatusFailed)
		if err != nil {
			return nil, fmt.Errorf("recover abandoned task retry: %w", err)
		}
		retrySubmitting = !won
	}
	if retrySubmitting || retryQueued {
		out.Status = engine.TaskMetaStatusRunning
		out.RetryPending = true
		out.Reason = ""
		out.CompletedAt = nil
	} else {
		out.Status = mapDagInstanceStatus(dagIns.Status)
		out.Reason = dagIns.Reason
		if out.Status == engine.TaskMetaStatusSuccess ||
			out.Status == engine.TaskMetaStatusFailed ||
			out.Status == engine.TaskMetaStatusCanceled {
			out.CompletedAt = unixSecondsPtr(dagIns.UpdatedAt)
		}
	}
	if len(out.Vars) == 0 {
		out.Vars = mapDagVars(dagIns.Vars)
	}
	out.CreatedAt = unixSecondsPtr(dagIns.CreatedAt)
	out.UpdatedAt = unixSecondsPtr(dagIns.UpdatedAt)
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
			StartedAt:  stepStartedAt(t),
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
	now := time.Now()
	row.Status = engine.TaskMetaStatusFailed
	row.Reason = reason.Error()
	row.FinishedAt = &now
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
	if terminal {
		now := time.Now()
		row.FinishedAt = &now
	}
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
