package environment

import (
	"context"
	"testing"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvironmentTaskVars(t *testing.T) {
	bizID := 1001
	env := &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
	}

	t.Run("always includes environment and space ids", func(t *testing.T) {
		svc := &Service{spaceStore: newMockSpaceStore()}
		vars := svc.environmentTaskVars(context.Background(), env)
		assert.Equal(t, "env-456", vars["environment_id"])
		assert.Equal(t, "space-123", vars["space_id"])
		_, hasBiz := vars["bk_biz_id"]
		assert.False(t, hasBiz)
		_, hasProject := vars["bcs_project_code"]
		assert.False(t, hasProject)
	})

	t.Run("injects optional fields when set", func(t *testing.T) {
		spaceStore := newMockSpaceStore()
		spaceStore.spaces["space-123"] = &model.Space{SpaceID: "space-123", BkBizID: &bizID}
		svc := &Service{spaceStore: spaceStore}
		bound := *env
		bound.Name = "qa-daily"
		bound.BcsProjectCode = "alpha"
		vars := svc.environmentTaskVars(context.Background(), &bound)
		assert.Equal(t, "qa-daily", vars["environment_name"])
		assert.Equal(t, "1001", vars["bk_biz_id"])
		assert.Equal(t, "alpha", vars["bcs_project_code"])
	})

	t.Run("returned map is caller-owned", func(t *testing.T) {
		svc := &Service{spaceStore: newMockSpaceStore()}
		vars := svc.environmentTaskVars(context.Background(), env)
		vars["teardown_environment"] = true
		again := svc.environmentTaskVars(context.Background(), env)
		_, hasTeardown := again["teardown_environment"]
		require.False(t, hasTeardown)
	})
}

func TestWithEnvironmentTaskMeta(t *testing.T) {
	base := map[string]interface{}{
		"environment_id": "env-456",
		"space_id":       "space-123",
	}

	got := withEnvironmentTaskMeta(base, model.TaskTypeDelete, model.StatusStopping)
	assert.Equal(t, "env-456", got["environment_id"])
	assert.Equal(t, "space-123", got["space_id"])
	assert.Equal(t, model.TaskTypeDelete, got[model.TaskVarEnvTaskType])
	assert.Equal(t, model.StatusStopping, got[model.TaskVarEnvRunningStatus])

	// 不应污染原 base map
	_, hasType := base[model.TaskVarEnvTaskType]
	_, hasStatus := base[model.TaskVarEnvRunningStatus]
	assert.False(t, hasType)
	assert.False(t, hasStatus)
}
