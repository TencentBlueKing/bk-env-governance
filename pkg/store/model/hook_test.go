package model

import "testing"

func TestHookExecutionLog_TableName(t *testing.T) {
	var log HookExecutionLog
	if got := log.TableName(); got != "hook_execution_logs" {
		t.Fatalf("TableName() = %q, want hook_execution_logs", got)
	}
}

func TestHookEventConstantsIncludeAllLifecycleEvents(t *testing.T) {
	want := map[string]bool{
		HookEventBeforeCreate: false,
		HookEventAfterCreate:  false,
		HookEventBeforeUpdate: false,
		HookEventAfterUpdate:  false,
		HookEventBeforeDelete: false,
		HookEventAfterDelete:  false,
	}

	for event := range want {
		if event == "" {
			t.Fatal("hook event constant must not be empty")
		}
		want[event] = true
	}

	for event, seen := range want {
		if !seen {
			t.Fatalf("missing hook event %s", event)
		}
	}
}

func TestHookStatusConstants(t *testing.T) {
	for _, status := range []string{
		HookStatusPending,
		HookStatusRunning,
		HookStatusExecuted,
		HookStatusFailed,
		HookStatusSkipped,
		StatusDeletedWithHookFailure,
	} {
		if status == "" {
			t.Fatal("hook status constant must not be empty")
		}
	}
}
