// Package taskengine provides persistence for workflow engine metadata (pending Create / Start).
package taskengine

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// MetadataStore is CRUD + conditional updates for task_engine_metadata.
type MetadataStore interface {
	Create(ctx context.Context, row *model.TaskEngineMetadata) error
	GetByProjectAndTask(ctx context.Context, projectID, taskID string) (*model.TaskEngineMetadata, error)
	GetByTaskID(ctx context.Context, taskID string) (*model.TaskEngineMetadata, error)
	GetByEngineDagInsID(ctx context.Context, engineDagInsID string) (*model.TaskEngineMetadata, error)
	Update(ctx context.Context, row *model.TaskEngineMetadata) error

	// TryTransitionStatus runs UPDATE ... WHERE project_id AND task_id AND status = fromStatus.
	// Returns true if one row was updated.
	TryTransitionStatus(ctx context.Context, projectID, taskID, fromStatus, toStatus string) (bool, error)

	// TryClaimCallbackNotified sets callback_notified=true if it was false (CAS). Returns true if claimed.
	TryClaimCallbackNotified(ctx context.Context, projectID, taskID string) (bool, error)
}
