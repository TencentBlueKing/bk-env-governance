// Package task provides package functionality.
package task

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
)

func TestTaskStepsToProto_步骤字段映射为Proto顶层结构(t *testing.T) {
	startedAt := time.Date(2026, 4, 8, 10, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(2 * time.Minute)

	steps := []*taskservice.TaskStepInfo{
		{
			StepID:      "task-ins-1",
			InstanceID:  "deploy.mysql",
			Status:      "failed",
			Input:       map[string]any{"namespace": "default", "replicas": float64(2)},
			Output:      map[string]any{"result": "partial", "retry_count": float64(1)},
			StartedAt:   &startedAt,
			CompletedAt: &finishedAt,
			Error:       "plugin timeout",
		},
	}

	got := taskStepsToProto("task-123", steps, zap.NewNop())
	require.Len(t, got, 1)

	assert.Equal(t, "task-ins-1", got[0].StepId)
	assert.Equal(t, "deploy.mysql", got[0].Id)
	assert.Equal(t, "task-123", got[0].TaskId)
	assert.Equal(t, "failed", got[0].Status)
	assert.Equal(t, startedAt.Unix(), got[0].StartedAt.AsTime().Unix())
	assert.Equal(t, finishedAt.Unix(), got[0].FinishedAt.AsTime().Unix())
	require.NotNil(t, got[0].InputParams)
	assert.Equal(t, "default", got[0].InputParams.AsMap()["namespace"])
	require.NotNil(t, got[0].OutputResult)
	assert.Equal(t, "partial", got[0].OutputResult.AsMap()["result"])
	require.NotNil(t, got[0].Error)
	assert.Equal(t, "plugin timeout", got[0].Error.Message)
	assert.Equal(t, "task-ins-1", got[0].Name)
	assert.Empty(t, got[0].Description)
	assert.Zero(t, got[0].Sequence)
	assert.Zero(t, got[0].Level)
	assert.Empty(t, got[0].Action)
	assert.Nil(t, got[0].Target)
}

func TestTaskStepsToProto_输出无法转换时保留步骤主体(t *testing.T) {
	steps := []*taskservice.TaskStepInfo{
		{
			StepID:     "task-ins-2",
			InstanceID: "deploy.redis",
			Status:     "success",
			Output: map[string]any{
				"bad": func() {},
			},
		},
	}

	got := taskStepsToProto("task-456", steps, zap.NewNop())
	require.Len(t, got, 1)
	assert.Equal(t, "task-ins-2", got[0].StepId)
	assert.Equal(t, "deploy.redis", got[0].Id)
	assert.Equal(t, "task-456", got[0].TaskId)
	assert.Nil(t, got[0].OutputResult)
	assert.Nil(t, got[0].Error)
}

func TestTaskStepsToProto_回填展示字段与拓扑层级(t *testing.T) {
	steps := []*taskservice.TaskStepInfo{
		{
			StepID:     "cluster",
			InstanceID: "task-ins-cluster",
			Status:     "success",
			Input: map[string]any{
				"action":         "create",
				"component_id":   "cmp-cluster",
				"component_type": "cluster",
				"component_ref":  "cluster",
				"provider_type":  "system",
				"plugin_service": "platform-plugin",
				"dependencies":   nil,
			},
		},
		{
			StepID:     "namespace",
			InstanceID: "task-ins-namespace",
			Status:     "success",
			Input: map[string]any{
				"action":         "create",
				"component_id":   "cmp-namespace",
				"component_type": "namespace",
				"component_ref":  "namespace",
				"provider_type":  "system",
				"plugin_service": "platform-plugin",
				"dependencies":   []any{"cluster"},
			},
		},
		{
			StepID:     "deployment",
			InstanceID: "task-ins-deployment",
			Status:     "success",
			Input: map[string]any{
				"action":         "update",
				"component_id":   "cmp-deployment",
				"component_type": "deployment",
				"component_ref":  "deployment",
				"provider_type":  "system",
				"plugin_service": "platform-plugin",
				"dependencies":   []any{"namespace"},
			},
		},
	}

	got := taskStepsToProto("task-789", steps, zap.NewNop())
	require.Len(t, got, 3)

	assert.Equal(t, "create", got[0].Action)
	require.NotNil(t, got[0].Target)
	assert.Equal(t, "component", got[0].Target.Type)
	assert.Equal(t, "cmp-cluster", got[0].Target.Id)
	assert.Equal(t, "cluster", got[0].Target.Name)
	assert.Equal(t, "system", got[0].Target.Provider)
	assert.Equal(t, "cluster", got[0].Name)
	assert.Zero(t, got[0].Level)
	assert.Zero(t, got[0].Sequence)

	assert.Equal(t, "namespace", got[1].Name)
	assert.Equal(t, int32(1), got[1].Level)
	assert.Equal(t, int32(1), got[1].Sequence)

	assert.Equal(t, "update", got[2].Action)
	assert.Equal(t, "deployment", got[2].Name)
	assert.Equal(t, int32(2), got[2].Level)
	assert.Equal(t, int32(2), got[2].Sequence)
}
