package fastflowdev

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/shiningrush/fastflow/pkg/entity"
	"gorm.io/gorm"
)

// ReconcileFailedTasks 在分页、计数之前同步已失败的运行中任务，也用于详情确认失败后的回写。
// 归属和引擎事实在同一次条件更新中判断，避免用查询到的旧快照覆盖重试中的任务。
func (a *Adapter) ReconcileFailedTasks(ctx context.Context, spaceID, envID, taskID string) error {
	db := a.metadataDB.WithContext(ctx)
	query := db.Model(&model.TaskEngineMetadata{}).Where("status = ?", engine.TaskMetaStatusRunning)
	if taskID != "" {
		query = query.Where("task_id = ?", taskID)
	} else {
		query = query.Where("space_id = ?", spaceID)
		if envID != "" {
			query = query.Where("environment_id = ?", envID)
		}
	}
	// init 包含 FastFlow 的虚拟根节点。仍有运行、阻塞或重试中的步骤时不得提前结束。
	terminal := []entity.TaskInstanceStatus{entity.TaskInstanceStatusSuccess, entity.TaskInstanceStatusFailed,
		entity.TaskInstanceStatusCanceled, entity.TaskInstanceStatusSkipped, entity.TaskInstanceStatusInit}
	steps := func() *gorm.DB {
		return db.Model(&entity.TaskInstance{}).Select("1").Where("dag_ins_id = dag_instances.id")
	}
	failed := steps().Where("status = ?", entity.TaskInstanceStatusFailed)
	unfinished := steps().Where("status NOT IN ?", terminal)
	dags := db.Model(&entity.DagInstance{}).Select("1").Where("dag_instances.id = task_engine_metadata.engine_dag_ins_id").
		Where("JSON_EXTRACT(cmd, '$.Name') IS NULL").
		Where("(status = ? OR (status IN ? AND EXISTS (?) AND NOT EXISTS (?)))", entity.DagInstanceStatusFailed,
			[]entity.DagInstanceStatus{entity.DagInstanceStatusScheduled, entity.DagInstanceStatusRunning}, failed, unfinished)
	return query.Where("EXISTS (?)", dags).Updates(map[string]any{"status": engine.TaskMetaStatusFailed,
		"finished_at": gorm.Expr("COALESCE(finished_at, ?)", time.Now())}).Error
}
