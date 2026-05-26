// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"testing"

	"github.com/shiningrush/fastflow/pkg/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestMapStatusFromHook(t *testing.T) {
	st, term := mapStatusFromHook(hookBeforeSuccess)
	assert.Equal(t, engine.TaskMetaStatusSuccess, st)
	assert.True(t, term)

	st, term = mapStatusFromHook(hookBeforeFail)
	assert.Equal(t, engine.TaskMetaStatusFailed, st)
	assert.True(t, term)

	st, term = mapStatusFromHook(hookBeforeCancel)
	assert.Equal(t, engine.TaskMetaStatusCanceled, st)
	assert.True(t, term)

	st, term = mapStatusFromHook(hookBeforeBlock)
	assert.Equal(t, engine.TaskMetaStatusSuspended, st)
	assert.False(t, term)

	st, term = mapStatusFromHook("unknown")
	assert.Empty(t, st)
	assert.False(t, term)
}

func TestMapDagInstanceStatus(t *testing.T) {
	assert.Equal(t, engine.TaskMetaStatusRunning, mapDagInstanceStatus(entity.DagInstanceStatusRunning))
	assert.Equal(t, engine.TaskMetaStatusSuccess, mapDagInstanceStatus(entity.DagInstanceStatusSuccess))
	assert.Equal(t, engine.TaskMetaStatusFailed, mapDagInstanceStatus(entity.DagInstanceStatusFailed))
	assert.Equal(t, engine.TaskMetaStatusSuspended, mapDagInstanceStatus(entity.DagInstanceStatusBlocked))
}

func TestMetadataToWorkflowInstance(t *testing.T) {
	id := "dag-ins-1"
	row := &model.TaskEngineMetadata{
		ProjectID:        "p1",
		TaskID:           "t1",
		Status:           engine.TaskMetaStatusRunning,
		Reason:           "r",
		EngineDagInsID:   &id,
		CallbackNotified: true,
	}
	wf := metadataToWorkflowInstance(row)
	require.NotNil(t, wf)
	assert.Equal(t, "p1", wf.ProjectID)
	assert.Equal(t, "t1", wf.TaskID)
	assert.Equal(t, id, wf.EngineDagInsID)
	assert.Equal(t, engine.TaskMetaStatusRunning, wf.Status)
	assert.Equal(t, "r", wf.Reason)
	assert.True(t, wf.CallbackNotified)
}

func TestMetadataToWorkflowInstance_NilDagInsID(t *testing.T) {
	row := &model.TaskEngineMetadata{ProjectID: "p", TaskID: "t", Status: engine.TaskMetaStatusInit}
	wf := metadataToWorkflowInstance(row)
	assert.Empty(t, wf.EngineDagInsID)
}
