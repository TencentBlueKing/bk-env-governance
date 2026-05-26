// Package engine provides package functionality.
package engine

import "testing"

func TestTaskStatusFromLifecycleHook(t *testing.T) {
	tests := []struct {
		hook   string
		want   string
		wantOK bool
	}{
		{LifecycleHookBeforeSuccess, TaskMetaStatusSuccess, true},
		{LifecycleHookBeforeFail, TaskMetaStatusFailed, true},
		{LifecycleHookBeforeCancel, TaskMetaStatusCanceled, true},
		{"UnknownHook", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.hook, func(t *testing.T) {
			got, ok := TaskStatusFromLifecycleHook(tt.hook)
			if ok != tt.wantOK || got != tt.want {
				t.Fatalf("TaskStatusFromLifecycleHook(%q) = (%q, %v), want (%q, %v)", tt.hook, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}
