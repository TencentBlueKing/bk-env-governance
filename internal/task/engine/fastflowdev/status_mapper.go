// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"github.com/shiningrush/fastflow/pkg/entity"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	hookBeforeSuccess = "BeforeSuccess"
	hookBeforeFail    = "BeforeFail"
	hookBeforeCancel  = "BeforeCancel"
	hookBeforeBlock   = "BeforeBlock"
)

func mapStatusFromHook(hookEvent string) (status string, isTerminal bool) {
	switch hookEvent {
	case hookBeforeSuccess:
		return engine.TaskMetaStatusSuccess, true
	case hookBeforeFail:
		return engine.TaskMetaStatusFailed, true
	case hookBeforeCancel:
		return engine.TaskMetaStatusCanceled, true
	case hookBeforeBlock:
		return engine.TaskMetaStatusSuspended, false
	default:
		return "", false
	}
}

func mapDagInstanceStatus(status entity.DagInstanceStatus) string {
	switch status {
	case entity.DagInstanceStatusInit:
		return engine.TaskMetaStatusInit
	case entity.DagInstanceStatusScheduled, entity.DagInstanceStatusRunning:
		return engine.TaskMetaStatusRunning
	case entity.DagInstanceStatusBlocked:
		return engine.TaskMetaStatusSuspended
	case entity.DagInstanceStatusSuccess:
		return engine.TaskMetaStatusSuccess
	case entity.DagInstanceStatusFailed:
		return engine.TaskMetaStatusFailed
	case entity.DagInstanceStatusCanceled:
		return engine.TaskMetaStatusCanceled
	default:
		return string(status)
	}
}

func mapTaskInstanceStatus(status entity.TaskInstanceStatus) string {
	switch status {
	case entity.TaskInstanceStatusInit:
		return engine.TaskMetaStatusInit
	case entity.TaskInstanceStatusRunning, entity.TaskInstanceStatusEnding:
		return engine.TaskMetaStatusRunning
	case entity.TaskInstanceStatusBlocked, entity.TaskInstanceStatusContinue:
		return engine.TaskMetaStatusSuspended
	case entity.TaskInstanceStatusSuccess, entity.TaskInstanceStatusSkipped:
		return engine.TaskMetaStatusSuccess
	case entity.TaskInstanceStatusFailed:
		return engine.TaskMetaStatusFailed
	case entity.TaskInstanceStatusCanceled:
		return engine.TaskMetaStatusCanceled
	default:
		return string(status)
	}
}

func metadataToWorkflowInstance(row *model.TaskEngineMetadata) *engine.WorkflowInstance {
	var dagInsID string
	if row.EngineDagInsID != nil {
		dagInsID = *row.EngineDagInsID
	}
	createdAt := row.CreatedAt
	updatedAt := row.UpdatedAt
	return &engine.WorkflowInstance{
		ProjectID:        row.ProjectID,
		TaskID:           row.TaskID,
		EngineDagInsID:   dagInsID,
		Status:           row.Status,
		Reason:           row.Reason,
		CreatedAt:        &createdAt,
		UpdatedAt:        &updatedAt,
		CallbackNotified: row.CallbackNotified,
	}
}
