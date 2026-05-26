// Package engine provides package functionality.
package engine

// Lifecycle hook names (github.com/shiningrush/fastflow develop) used with
// SetDagInstanceLifecycleHook. Hooks run *before* the framework applies the next status,
// so DagInstance.Status at callback time is still the previous state — do not treat it as
// the terminal outcome when deciding user-visible status inside hook handlers.
//
// Reference: Phase 0 PoC notes in the migration plan (20260428-task-fastflow框架迁移.plan.md).
const (
	LifecycleHookBeforeSuccess = "BeforeSuccess"
	LifecycleHookAfterSuccess  = "AfterSuccess"
	LifecycleHookBeforeFail    = "BeforeFail"
	LifecycleHookAfterFail     = "AfterFail"
	LifecycleHookBeforeCancel  = "BeforeCancel"
	LifecycleHookAfterCancel   = "AfterCancel"
)

// TaskStatusFromLifecycleHook maps a lifecycle hook event to the project-facing workflow
// terminal (or pre-terminal) status string stored on task metadata / APIs.
//
// Rules:
//   - Prefer hookEvent; never assume dagIns.Status at hook time equals the final state.
//   - For success path, BeforeSuccess implies we are transitioning to success.
//   - For failure path, BeforeFail supplies reason on the instance; map to failed.
//   - Cancel hooks map to canceled.
//
// If hookEvent is unknown, ok is false and callers should fall back to store-read mapping
// (where develop status has already been committed).
func TaskStatusFromLifecycleHook(hookEvent string) (status string, ok bool) {
	switch hookEvent {
	case LifecycleHookBeforeSuccess, LifecycleHookAfterSuccess:
		return TaskMetaStatusSuccess, true
	case LifecycleHookBeforeFail, LifecycleHookAfterFail:
		return TaskMetaStatusFailed, true
	case LifecycleHookBeforeCancel, LifecycleHookAfterCancel:
		return TaskMetaStatusCanceled, true
	default:
		return "", false
	}
}
