// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
)

// Workflow-end callback trigger order (new develop engine + task_engine_metadata):
//  1. Primary: DagInstance lifecycle hooks in Adapter (BeforeSuccess / BeforeFail / BeforeCancel).
//  2. Fallback: GetTask polling path (dispatchWorkflowEndIfNeeded) when hook or scheduler callback was missed.
//  3. Legacy FastFlow v2 continues to use WorkflowEndCallback only;
//     those tasks have no metadata row and rely on in-process dedupe.
//
// All metadata-backed paths share the same idempotency key:
// (project_id, task_id) on task_engine_metadata.callback_notified via
// TryClaimCallbackNotified (CAS UPDATE ... WHERE callback_notified = false).

// NotifyWorkflowEndIfUnclaimed atomically sets callback_notified=true; only the caller that wins the CAS
// should invoke onEnd.
func NotifyWorkflowEndIfUnclaimed(
	ctx context.Context,
	store taskengine.MetadataStore,
	projectID, businessTaskID string,
	onEnd func(taskID, taskType, status, reason string, vars map[string]any),
	taskType, status, reason string,
	vars map[string]any,
) (claimed bool, err error) {
	if store == nil || projectID == "" || businessTaskID == "" {
		return false, nil
	}
	claimed, err = store.TryClaimCallbackNotified(ctx, projectID, businessTaskID)
	if err != nil || !claimed {
		return claimed, err
	}
	if onEnd != nil {
		onEnd(businessTaskID, taskType, status, reason, vars)
	}
	return true, nil
}

// VarsAnyToInterface copies workflow vars for legacy dispatchers that still use map[string]interface{}.
func VarsAnyToInterface(m map[string]any) map[string]interface{} {
	if m == nil {
		return nil
	}
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
