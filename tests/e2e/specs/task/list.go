// Package task contains E2E coverage for task APIs.
package task

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// TestTask_ListBySpaceAndEnvironment 验证 ListTasks 支持按空间、环境、状态与关键词真实查询。
func TestTask_ListBySpaceAndEnvironment(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	spaceID, envID, componentIDs := setupSpaceEnvWithComponents(t)
	if len(componentIDs) == 0 {
		t.Skip("no component instances available, skipping list tasks test")
	}

	payload := fixtures.NewTaskPayloadWithSteps(componentIDs)
	// 仅凭组件步骤建单也应进入所属空间和环境的列表。
	createResp, err := client.Task.Create(ctx, payload)
	require.NoError(t, err)
	require.NotNil(t, createResp.JSON)

	createdTask := getMap(t, createResp.JSON, "task")
	taskID := getStringAny(t, createdTask, "taskId", "task_id")
	require.NotEmpty(t, taskID)

	// 1. 按 spaceId 查询应命中新建任务
	listResp, err := client.Task.List(ctx, map[string]string{
		"spaceId":  spaceID,
		"page":     "1",
		"pageSize": "20",
	})
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)

	tasks := getSliceOptional(listResp.JSON, "tasks")
	assert.NotEmpty(t, tasks, "expected created task to appear in ListTasks by spaceId")
	found := false
	for _, item := range tasks {
		if m, ok := item.(map[string]interface{}); ok {
			if getStringAny(t, m, "taskId", "task_id") == taskID {
				found = true
				assert.Equal(t, spaceID, getStringAny(t, m, "spaceId", "space_id"))
				break
			}
		}
	}
	assert.True(t, found, "created task %s should be returned in space task list", taskID)

	// 2. 按 spaceId + environmentId + keyword 组合筛选应精确命中
	envListResp, err := client.Task.List(ctx, map[string]string{
		"spaceId":       spaceID,
		"environmentId": envID,
		"keyword":       taskID,
		"page":          "1",
		"pageSize":      "10",
	})
	require.NoError(t, err)
	require.NotNil(t, envListResp.JSON)

	envTasks := getSliceOptional(envListResp.JSON, "tasks")
	require.Len(t, envTasks, 1)
}
