// Package model provides package functionality.
package model

import (
	"testing"
	"time"
)

// TestEnvironment_IsRunning tests the IsRunning method.
func TestEnvironment_IsRunning(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		expected bool
	}{
		{"running status", StatusRunning, true},
		{"undeployed status", StatusUndeployed, false},
		{"deploying status", StatusDeploying, false},
		{"out_of_sync status", StatusOutOfSync, false},
		{"stopping status", StatusStopping, false},
		{"stopped status", StatusStopped, false},
		{"failed status", StatusFailed, false},
		{"archived status", StatusArchived, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := &Environment{Status: tt.status}
			if got := env.IsRunning(); got != tt.expected {
				t.Errorf("IsRunning() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestEnvironment_IsArchived tests the IsArchived method.
func TestEnvironment_IsArchived(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		expected bool
	}{
		{"archived status", StatusArchived, true},
		{"undeployed status", StatusUndeployed, false},
		{"deploying status", StatusDeploying, false},
		{"running status", StatusRunning, false},
		{"out_of_sync status", StatusOutOfSync, false},
		{"stopping status", StatusStopping, false},
		{"stopped status", StatusStopped, false},
		{"failed status", StatusFailed, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := &Environment{Status: tt.status}
			if got := env.IsArchived(); got != tt.expected {
				t.Errorf("IsArchived() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestEnvironment_CanUpdate tests the CanUpdate method.
// Only archived environments cannot be updated.
func TestEnvironment_CanUpdate(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		expected bool
	}{
		{"undeployed can update", StatusUndeployed, true},
		{"deploying can update", StatusDeploying, true},
		{"running can update", StatusRunning, true},
		{"out_of_sync can update", StatusOutOfSync, true},
		{"stopping can update", StatusStopping, true},
		{"stopped can update", StatusStopped, true},
		{"failed can update", StatusFailed, true},
		{"archived cannot update", StatusArchived, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := &Environment{Status: tt.status}
			if got := env.CanUpdate(); got != tt.expected {
				t.Errorf("CanUpdate() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestEnvironment_CanDelete tests the CanDelete method.
// Running is allowed at model layer so empty running envs can be deleted; component count is enforced in service.
func TestEnvironment_CanDelete(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		expected bool
	}{
		{"undeployed can delete", StatusUndeployed, true},
		{"deploying cannot delete", StatusDeploying, false},
		{"running can delete at model layer", StatusRunning, true},
		{"out_of_sync cannot delete", StatusOutOfSync, false},
		{"stopping cannot delete", StatusStopping, false},
		{"stopped can delete", StatusStopped, true},
		{"failed can delete", StatusFailed, true},
		{"archived can delete", StatusArchived, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := &Environment{Status: tt.status}
			if got := env.CanDelete(); got != tt.expected {
				t.Errorf("CanDelete() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestEnvironment_CanSaveCanvas tests the CanSaveCanvas method.
// Cannot save canvas when deploying, stopping, or archived.
func TestEnvironment_CanSaveCanvas(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		expected bool
	}{
		{"undeployed can save canvas", StatusUndeployed, true},
		{"deploying cannot save canvas", StatusDeploying, false},
		{"running can save canvas", StatusRunning, true},
		{"out_of_sync can save canvas", StatusOutOfSync, true},
		{"stopping cannot save canvas", StatusStopping, false},
		{"stopped can save canvas", StatusStopped, true},
		{"failed can save canvas", StatusFailed, true},
		{"archived cannot save canvas", StatusArchived, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := &Environment{Status: tt.status}
			if got := env.CanSaveCanvas(); got != tt.expected {
				t.Errorf("CanSaveCanvas() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestEnvironment_CanDeploy tests the CanDeploy method.
// Can deploy when undeployed, out_of_sync, stopped, or failed.
func TestEnvironment_CanDeploy(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		expected bool
	}{
		{"undeployed can deploy", StatusUndeployed, true},
		{"deploying cannot deploy", StatusDeploying, false},
		{"running cannot deploy", StatusRunning, false},
		{"out_of_sync can deploy", StatusOutOfSync, true},
		{"stopping cannot deploy", StatusStopping, false},
		{"stopped can deploy", StatusStopped, true},
		{"failed can deploy", StatusFailed, true},
		{"archived cannot deploy", StatusArchived, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := &Environment{Status: tt.status}
			if got := env.CanDeploy(); got != tt.expected {
				t.Errorf("CanDeploy() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestEnvironment_CanStop tests the CanStop method.
// Can stop when running or out_of_sync.
func TestEnvironment_CanStop(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		expected bool
	}{
		{"undeployed cannot stop", StatusUndeployed, false},
		{"deploying cannot stop", StatusDeploying, false},
		{"running can stop", StatusRunning, true},
		{"out_of_sync can stop", StatusOutOfSync, true},
		{"stopping cannot stop", StatusStopping, false},
		{"stopped cannot stop", StatusStopped, false},
		{"failed cannot stop", StatusFailed, false},
		{"archived cannot stop", StatusArchived, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := &Environment{Status: tt.status}
			if got := env.CanStop(); got != tt.expected {
				t.Errorf("CanStop() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestEnvironment_CanArchive tests the CanArchive method.
// Can archive only when stopped.
func TestEnvironment_CanArchive(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		expected bool
	}{
		{"undeployed cannot archive", StatusUndeployed, false},
		{"deploying cannot archive", StatusDeploying, false},
		{"running cannot archive", StatusRunning, false},
		{"out_of_sync cannot archive", StatusOutOfSync, false},
		{"stopping cannot archive", StatusStopping, false},
		{"stopped can archive", StatusStopped, true},
		{"failed cannot archive", StatusFailed, false},
		{"archived cannot archive", StatusArchived, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := &Environment{Status: tt.status}
			if got := env.CanArchive(); got != tt.expected {
				t.Errorf("CanArchive() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestEnvironment_CanRebuild tests the CanRebuild method.
// Can rebuild when running, out_of_sync, or failed.
func TestEnvironment_CanRebuild(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		expected bool
	}{
		{"undeployed cannot rebuild", StatusUndeployed, false},
		{"deploying cannot rebuild", StatusDeploying, false},
		{"running can rebuild", StatusRunning, true},
		{"out_of_sync can rebuild", StatusOutOfSync, true},
		{"stopping cannot rebuild", StatusStopping, false},
		{"stopped cannot rebuild", StatusStopped, false},
		{"failed can rebuild", StatusFailed, true},
		{"archived cannot rebuild", StatusArchived, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := &Environment{Status: tt.status}
			if got := env.CanRebuild(); got != tt.expected {
				t.Errorf("CanRebuild() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestEnvironment_TableName tests the table name.
func TestEnvironment_TableName(t *testing.T) {
	env := Environment{}
	if got := env.TableName(); got != "environments" {
		t.Errorf("TableName() = %v, want %v", got, "environments")
	}
}

// TestEnvironment_ArchivedFields tests that archive fields are properly set.
func TestEnvironment_ArchivedFields(t *testing.T) {
	now := time.Now()
	env := &Environment{
		Status:     StatusArchived,
		ArchivedAt: &now,
		ArchivedBy: "user-123",
	}

	if !env.IsArchived() {
		t.Error("expected IsArchived() to be true")
	}
	if env.ArchivedAt == nil {
		t.Error("expected ArchivedAt to be set")
	}
	if env.ArchivedBy != "user-123" {
		t.Errorf("ArchivedBy = %v, want user-123", env.ArchivedBy)
	}
}

// TestEnvironmentTemplate_IsPublished tests the IsPublished method.
func TestEnvironmentTemplate_IsPublished(t *testing.T) {
	tests := []struct {
		name     string
		status   string
		enabled  bool
		expected bool
	}{
		{"published and enabled", StatusPublished, true, true},
		{"published but disabled", StatusPublished, false, false},
		{"draft and enabled", "draft", true, false},
		{"deprecated and enabled", "deprecated", true, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpl := &EnvironmentTemplate{Status: tt.status, Enabled: tt.enabled}
			if got := tmpl.IsPublished(); got != tt.expected {
				t.Errorf("IsPublished() = %v, want %v", got, tt.expected)
			}
		})
	}
}

// TestEnvironmentTemplate_TableName tests the table name.
func TestEnvironmentTemplate_TableName(t *testing.T) {
	tmpl := EnvironmentTemplate{}
	if got := tmpl.TableName(); got != "environment_templates" {
		t.Errorf("TableName() = %v, want %v", got, "environment_templates")
	}
}
