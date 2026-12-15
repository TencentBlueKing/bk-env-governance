// Package componentinstance provides workflow-end callbacks for component_instance type tasks.
package componentinstance

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/config"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
	component "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// MockEnvironmentStore is a mock implementation of environment.EnvironmentStore for testing.
type MockEnvironmentStore struct {
	mock.Mock
	environment.EnvironmentStore
	lastEnvironment *model.Environment
}

func (m *MockEnvironmentStore) Create(ctx context.Context, env *model.Environment) error {
	args := m.Called(ctx, env)
	return args.Error(0)
}

func (m *MockEnvironmentStore) Get(ctx context.Context, id uint64) (*model.Environment, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Environment), args.Error(1)
}

func (m *MockEnvironmentStore) GetByEnvironmentID(ctx context.Context, envID string) (*model.Environment, error) {
	args := m.Called(ctx, envID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	m.lastEnvironment = args.Get(0).(*model.Environment)
	return m.lastEnvironment, args.Error(1)
}

func (m *MockEnvironmentStore) GetBySpaceAndName(
	ctx context.Context,
	spaceID string,
	name string,
) (*model.Environment, error) {
	args := m.Called(ctx, spaceID, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Environment), args.Error(1)
}

func (m *MockEnvironmentStore) Update(ctx context.Context, env *model.Environment) error {
	args := m.Called(ctx, env)
	return args.Error(0)
}

func (m *MockEnvironmentStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockEnvironmentStore) List(
	ctx context.Context,
	opts *environment.ListOptions,
) ([]*model.Environment, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Environment), args.Get(1).(int64), args.Error(2)
}

func (m *MockEnvironmentStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *environment.ListOptions,
) ([]*model.Environment, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Environment), args.Get(1).(int64), args.Error(2)
}

func (m *MockEnvironmentStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockEnvironmentStore) UpdateDeployInfo(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockEnvironmentStore) UpdateComponentCount(ctx context.Context, id uint64, delta int) error {
	args := m.Called(ctx, id, delta)
	return args.Error(0)
}

func (m *MockEnvironmentStore) Exists(ctx context.Context, spaceID string, name string) (bool, error) {
	args := m.Called(ctx, spaceID, name)
	return args.Bool(0), args.Error(1)
}

func (m *MockEnvironmentStore) ExistsByEnvID(ctx context.Context, envID string) (bool, error) {
	args := m.Called(ctx, envID)
	return args.Bool(0), args.Error(1)
}

func (m *MockEnvironmentStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	args := m.Called(ctx, spaceID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockEnvironmentStore) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	args := m.Called(ctx, templateID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockEnvironmentStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *environment.ListOptions,
) ([]*model.Environment, int64, error) {
	args := m.Called(ctx, status, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.Environment), args.Get(1).(int64), args.Error(2)
}

func (m *MockEnvironmentStore) UpdateStatistics(
	ctx context.Context,
	id uint64,
	total, running, failed, healthScore int,
) error {
	args := m.Called(ctx, id, total, running, failed, healthScore)
	return args.Error(0)
}

func (m *MockEnvironmentStore) UpdateDeployedBy(ctx context.Context, id uint64, deployedBy string) error {
	args := m.Called(ctx, id, deployedBy)
	return args.Error(0)
}

func (m *MockEnvironmentStore) AcquireActiveTask(
	ctx context.Context,
	envID, expectedStatus, runningStatus string,
	task model.ActiveTask,
) (bool, error) {
	args := m.Called(ctx, envID, expectedStatus, runningStatus, task)
	return args.Bool(0), args.Error(1)
}

func (m *MockEnvironmentStore) ReleaseActiveTask(
	ctx context.Context,
	envID, taskID, fallbackStatus string,
) error {
	args := m.Called(ctx, envID, taskID, fallbackStatus)
	return args.Error(0)
}

func (m *MockEnvironmentStore) TransitionActiveTask(
	ctx context.Context, envID, expectedStatus string, expected *model.ActiveTask,
	nextStatus string, next model.ActiveTaskSlice,
) (bool, error) {
	env := m.lastEnvironment
	if env == nil || env.EnvironmentID != envID || env.Status != expectedStatus ||
		expected == nil || findTaskType(env.ActiveTasks, expected.TaskID) == "" {
		return false, nil
	}
	oldStatus, oldTasks := env.Status, env.ActiveTasks
	env.Status, env.ActiveTasks = nextStatus, next
	if err := m.Update(ctx, env); err != nil {
		env.Status, env.ActiveTasks = oldStatus, oldTasks
		return false, err
	}
	return true, nil
}

func (m *MockEnvironmentStore) DeleteWithActiveTask(
	ctx context.Context, envID, expectedStatus string, expected *model.ActiveTask,
) (bool, error) {
	env := m.lastEnvironment
	if env == nil || env.EnvironmentID != envID || env.Status != expectedStatus ||
		expected == nil || findTaskType(env.ActiveTasks, expected.TaskID) == "" {
		return false, nil
	}
	err := m.Delete(ctx, env.ID)
	return err == nil, err
}

// MockFastFlowManager is a mock implementation of FastFlowManager for testing.
type MockFastFlowManager struct {
	StartTaskInstanceCalled bool
	StartTaskInstanceTaskID string
	StartTaskInstanceError  error
}

func (m *MockFastFlowManager) StartTaskInstance(ctx context.Context, taskID string) error {
	m.StartTaskInstanceCalled = true
	m.StartTaskInstanceTaskID = taskID
	return m.StartTaskInstanceError
}

func TestOnWorkflowEndDoesNotLogTaskVariablesOrFailureReason(t *testing.T) {
	logPath := t.TempDir() + "/callback.log"
	logger, err := applog.New(&config.LogConfig{
		Level:  "info",
		Format: "json",
		Output: logPath,
	})
	require.NoError(t, err)
	ctx := applog.WithContext(context.Background(), logger)

	OnWorkflowEnd(
		ctx,
		"task-1",
		"failed",
		"password=reason-secret-canary",
		map[string]interface{}{
			"environment_id":    "env-1",
			"next_sync_task_id": "sync-1",
			"input_config": map[string]any{
				"secret_id": "vars-secret-canary",
			},
		},
		nil,
		nil,
		nil,
	)
	require.NoError(t, logger.Sync())
	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	text := string(content)
	require.NotContains(t, text, "reason-secret-canary")
	require.NotContains(t, text, "vars-secret-canary")
	require.NotContains(t, strings.ToLower(text), "input_config")
	require.Contains(t, text, "sync-1")
}

// TestOnWorkflowEnd_DeleteWithSync_ShouldTriggerSyncTask tests that when a delete task completes
// and a follow-up sync task is planned, the sync task should be triggered.
func TestOnWorkflowEnd_DeleteWithSync_ShouldTriggerSyncTask(t *testing.T) {
	// 测试场景：delete 任务完成，存在后续 sync 任务
	// 前置条件：环境状态为 deploying，ActiveTasks 仅包含已启动的 delete 任务
	// 预期结果：
	//   - 调用 fastflowMgr.StartTaskInstance(syncTaskID)
	//   - 环境状态不变
	//   - ActiveTasks 切换为 sync

	ctx := context.Background()
	deleteTaskID := "delete-task-123"
	syncTaskID := "sync-task-456"
	envID := "env-001"

	// Setup environment with only the started delete task
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	mockFastFlow := &MockFastFlowManager{}

	// Setup vars
	vars := map[string]interface{}{
		"environment_id":    envID,
		"task_type":         "component_instance",
		"next_sync_task_id": syncTaskID,
	}

	// Execute callback
	OnWorkflowEnd(ctx, deleteTaskID, "success", "", vars, mockEnvStore, nil, mockFastFlow)

	// Verify sync task was triggered
	assert.True(t, mockFastFlow.StartTaskInstanceCalled, "StartTaskInstance should be called")
	assert.Equal(t, syncTaskID, mockFastFlow.StartTaskInstanceTaskID, "Should trigger sync task")

	// Verify environment status unchanged
	assert.Equal(t, model.StatusDeploying, env.Status, "Environment status should not change")

	// Verify ActiveTasks remove delete task and keep sync task
	assert.Len(t, env.ActiveTasks, 1, "ActiveTasks should remove delete task")
	assert.Equal(t, model.TaskTypeSync, env.ActiveTasks[0].TaskType)
	assert.Equal(t, syncTaskID, env.ActiveTasks[0].TaskID)

	// Verify Update was called
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_DeleteWithSync_ShouldCleanupRemovedInstances tests that when delete succeeds
// during deploy flow, removed component rows are physically cleaned up before triggering sync.
func TestOnWorkflowEnd_DeleteWithSync_ShouldCleanupRemovedInstances(t *testing.T) {
	ctx := context.Background()
	deleteTaskID := "delete-task-cleanup-123"
	syncTaskID := "sync-task-cleanup-456"
	envID := "env-cleanup-001"

	env := &model.Environment{
		BaseModel:     model.BaseModel{ID: 101},
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
		},
	}

	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	mockComponentStore := new(MockComponentInstanceStore)
	mockComponentStore.On("ListByEnvironment", ctx, env.ID, mock.Anything).Return([]*model.ComponentInstance{
		{
			BaseModel:         model.BaseModel{ID: 1},
			ComponentID:       "cmp-removed",
			Name:              "deployment",
			Status:            model.StatusUndeployed,
			HasPendingChanges: false,
			DesiredConfig:     nil,
		},
		{
			BaseModel:         model.BaseModel{ID: 2},
			ComponentID:       "cmp-running",
			Name:              "namespace",
			Status:            model.StatusRunning,
			HasPendingChanges: false,
		},
		{
			BaseModel:         model.BaseModel{ID: 3},
			ComponentID:       "cmp-pending",
			Name:              "cluster",
			Status:            model.StatusUndeployed,
			HasPendingChanges: true,
		},
	}, int64(3), nil)
	mockComponentStore.On("Delete", ctx, uint64(1)).Return(nil)

	mockFastFlow := &MockFastFlowManager{}

	vars := map[string]interface{}{
		"environment_id":    envID,
		"task_type":         "component_instance",
		"next_sync_task_id": syncTaskID,
	}

	OnWorkflowEnd(ctx, deleteTaskID, "success", "", vars, mockEnvStore, mockComponentStore, mockFastFlow)

	assert.True(t, mockFastFlow.StartTaskInstanceCalled, "sync task should still be triggered")
	assert.Equal(t, syncTaskID, mockFastFlow.StartTaskInstanceTaskID)
	mockComponentStore.AssertCalled(t, "Delete", ctx, uint64(1))
	mockComponentStore.AssertNotCalled(t, "Delete", ctx, uint64(2))
	mockComponentStore.AssertNotCalled(t, "Delete", ctx, uint64(3))
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_DeleteFailedWithSync_ShouldUpdateToFailed tests that when a delete task fails
// and a follow-up sync task is planned, the environment status should be updated to failed
// and the sync task should NOT be triggered.
func TestOnWorkflowEnd_DeleteFailedWithSync_ShouldUpdateToFailed(t *testing.T) {
	// 测试场景：delete 任务失败，存在后续 sync 任务
	// 前置条件：环境状态为 deploying，ActiveTasks 仅包含已启动的 delete 任务
	// 预期结果：
	//   - 环境状态更新为 failed
	//   - 不触发 sync 任务（StartTaskInstance 不应被调用）
	//   - ActiveTasks 清空

	ctx := context.Background()
	deleteTaskID := "delete-task-fail-123"
	syncTaskID := "sync-task-456"
	envID := "env-delete-fail-001"

	// Setup environment with only the started delete task
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	mockFastFlow := &MockFastFlowManager{}

	// Setup vars
	vars := map[string]interface{}{
		"environment_id":    envID,
		"task_type":         "component_instance",
		"next_sync_task_id": syncTaskID,
	}

	// Execute callback with failed status
	OnWorkflowEnd(ctx, deleteTaskID, "failed", "delete failed", vars, mockEnvStore, nil, mockFastFlow)

	// Verify environment status updated to failed
	assert.Equal(t, model.StatusFailed, env.Status, "Environment status should be updated to failed")

	// Verify sync task was NOT triggered
	assert.False(t, mockFastFlow.StartTaskInstanceCalled, "StartTaskInstance should NOT be called when delete fails")

	// Verify ActiveTasks cleared
	assert.Nil(t, env.ActiveTasks, "ActiveTasks should be cleared")

	// Verify Update was called
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_DeleteFailedWithSync_ShouldCleanupAlreadyDeletedInstances tests that when a
// delete workflow fails during deploy flow, instances already transitioned to undeployed are still
// cleaned up from DB, while environment status remains failed and sync is not triggered.
func TestOnWorkflowEnd_DeleteFailedWithSync_ShouldCleanupAlreadyDeletedInstances(t *testing.T) {
	ctx := context.Background()
	deleteTaskID := "delete-task-fail-cleanup-123"
	syncTaskID := "sync-task-cleanup-456"
	envID := "env-delete-fail-cleanup-001"

	env := &model.Environment{
		BaseModel:     model.BaseModel{ID: 201},
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
		},
	}

	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	mockComponentStore := new(MockComponentInstanceStore)
	mockComponentStore.On("ListByEnvironment", ctx, env.ID, mock.Anything).Return([]*model.ComponentInstance{
		{
			BaseModel:         model.BaseModel{ID: 1},
			ComponentID:       "cmp-redis",
			Name:              "redis",
			Status:            model.StatusUndeployed,
			HasPendingChanges: false,
			DesiredConfig:     nil,
		},
		{
			BaseModel:         model.BaseModel{ID: 2},
			ComponentID:       "cmp-mysql",
			Name:              "mysql",
			Status:            model.StatusFailed,
			HasPendingChanges: true,
			DesiredConfig:     nil,
		},
	}, int64(2), nil)
	mockComponentStore.On("Delete", ctx, uint64(1)).Return(nil)

	mockFastFlow := &MockFastFlowManager{}
	vars := map[string]interface{}{
		"environment_id":    envID,
		"task_type":         "component_instance",
		"next_sync_task_id": syncTaskID,
	}

	OnWorkflowEnd(ctx, deleteTaskID, "failed", "mysql delete failed", vars, mockEnvStore, mockComponentStore, mockFastFlow)

	assert.Equal(t, model.StatusFailed, env.Status, "Environment status should still be updated to failed")
	assert.False(t, mockFastFlow.StartTaskInstanceCalled, "sync task should not be triggered when delete workflow fails")
	mockComponentStore.AssertCalled(t, "Delete", ctx, uint64(1))
	mockComponentStore.AssertNotCalled(t, "Delete", ctx, uint64(2))
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_DeleteWithStopping_ShouldUpdateToUndeployed tests that when a delete task completes,
// environment status is stopping, and no sync task exists, status should be updated to undeployed.
func TestOnWorkflowEnd_DeleteWithStopping_ShouldUpdateToUndeployed(t *testing.T) {
	// 测试场景：delete 任务完成，环境状态为 stopping，没有 sync 任务
	// 前置条件：环境状态为 stopping，ActiveTasks 只有 delete 任务
	// 预期结果：
	//   - 环境状态更新为 undeployed
	//   - ActiveTasks 清空

	ctx := context.Background()
	deleteTaskID := "delete-task-123"
	envID := "env-002"

	// Setup environment with only delete task and stopping status
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusStopping,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	// Setup vars
	vars := map[string]interface{}{
		"environment_id": envID,
	}

	// Execute callback
	OnWorkflowEnd(ctx, deleteTaskID, "success", "", vars, mockEnvStore, nil, nil)

	// Verify environment status updated to undeployed
	assert.Equal(t, model.StatusUndeployed, env.Status, "Environment status should be updated to undeployed")

	// Verify ActiveTasks cleared
	assert.Nil(t, env.ActiveTasks, "ActiveTasks should be cleared")

	// Verify Update was called
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_DeleteWithStoppingFailed_ShouldUpdateToFailed tests that when a delete task fails
// and environment status is stopping, status should be updated to failed.
func TestOnWorkflowEnd_DeleteWithStoppingFailed_ShouldUpdateToFailed(t *testing.T) {
	// 测试场景：delete 任务失败，环境状态为 stopping，没有 sync 任务
	// 前置条件：环境状态为 stopping，ActiveTasks 只有 delete 任务
	// 预期结果：
	//   - 环境状态更新为 failed

	ctx := context.Background()
	deleteTaskID := "delete-task-123"
	envID := "env-009"

	// Setup environment with only delete task and stopping status
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusStopping,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	// Setup vars
	vars := map[string]interface{}{
		"environment_id": envID,
	}

	// Execute callback with failed status
	OnWorkflowEnd(ctx, deleteTaskID, "failed", "delete failed", vars, mockEnvStore, nil, nil)

	// Verify environment status updated to failed
	assert.Equal(t, model.StatusFailed, env.Status, "Environment status should be updated to failed")

	// Verify ActiveTasks cleared
	assert.Nil(t, env.ActiveTasks, "ActiveTasks should be cleared")

	// Verify Update was called
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_DeleteOnlyDeploy_ShouldUpdateToRunning tests that when a delete task completes
// with status deploying and no sync task
// (e.g. user removed component(s) and redeployed), status should be updated
// to running.
func TestOnWorkflowEnd_DeleteOnlyDeploy_ShouldUpdateToRunning(t *testing.T) {
	// 测试场景：仅删除组件的部署
	// （编排中移除了组件后点部署），delete 任务完成，无 sync 任务。
	// 前置条件：环境状态为 deploying，ActiveTasks 只有 delete 任务
	// 预期结果：
	//   - 环境状态更新为 running
	//   - ActiveTasks 清空

	ctx := context.Background()
	deleteTaskID := "delete-task-123"
	envID := "env-003"

	// Setup environment with only delete task and deploying status
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	// Setup vars
	vars := map[string]interface{}{
		"environment_id": envID,
	}

	// Execute callback
	mockCompStore := new(MockComponentInstanceStore)
	mockCompStore.On("ListByEnvironment", ctx, env.ID, mock.Anything).Return(nil, int64(0), nil)
	mockCompStore.On("CountPendingChangesByEnvironment", ctx, env.ID).Return(int64(0), nil)
	OnWorkflowEnd(ctx, deleteTaskID, "success", "", vars, mockEnvStore, mockCompStore, nil)

	// Verify environment status updated to running (delete-only deployment is done)
	assert.Equal(t, model.StatusRunning, env.Status, "Environment status should be updated to running")

	// Verify ActiveTasks cleared
	assert.Nil(t, env.ActiveTasks, "ActiveTasks should be cleared")

	// Verify Update was called
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_SyncSuccess_ShouldUpdateToRunning tests that when a sync task succeeds,
// environment status should be updated to running.
func TestOnWorkflowEnd_SyncSuccess_ShouldUpdateToRunning(t *testing.T) {
	// 测试场景：sync 任务成功完成
	// 前置条件：环境状态为 deploying，ActiveTasks 有 sync 任务
	// 预期结果：
	//   - 环境状态更新为 running
	//   - ActiveTasks 清空

	ctx := context.Background()
	syncTaskID := "sync-task-456"
	envID := "env-004"

	// Setup environment with sync task
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: syncTaskID, TaskType: model.TaskTypeSync},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	// Setup vars
	vars := map[string]interface{}{
		"environment_id": envID,
	}

	// Execute callback
	mockCompStore := new(MockComponentInstanceStore)
	mockCompStore.On("CountPendingChangesByEnvironment", ctx, env.ID).Return(int64(0), nil)
	OnWorkflowEnd(ctx, syncTaskID, "success", "", vars, mockEnvStore, mockCompStore, nil)

	// Verify environment status updated to running
	assert.Equal(t, model.StatusRunning, env.Status, "Environment status should be updated to running")

	// Verify ActiveTasks cleared
	assert.Nil(t, env.ActiveTasks, "ActiveTasks should be cleared")

	// Verify Update was called
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_SyncFailed_ShouldUpdateToFailed tests that when a sync task fails,
// environment status should be updated to failed.
func TestOnWorkflowEnd_SyncFailed_ShouldUpdateToFailed(t *testing.T) {
	// 测试场景：sync 任务失败
	// 前置条件：环境状态为 deploying，ActiveTasks 有 sync 任务
	// 预期结果：
	//   - 环境状态更新为 failed
	//   - ActiveTasks 清空

	ctx := context.Background()
	syncTaskID := "sync-task-456"
	envID := "env-005"

	// Setup environment with sync task
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: syncTaskID, TaskType: model.TaskTypeSync},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	// Setup vars
	vars := map[string]interface{}{
		"environment_id": envID,
	}

	// Execute callback
	OnWorkflowEnd(ctx, syncTaskID, "failed", "deployment failed", vars, mockEnvStore, nil, nil)

	// Verify environment status updated to failed
	assert.Equal(t, model.StatusFailed, env.Status, "Environment status should be updated to failed")

	// Verify ActiveTasks cleared
	assert.Nil(t, env.ActiveTasks, "ActiveTasks should be cleared")

	// Verify Update was called
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_TaskNotInActiveTasks_ShouldSkipUpdate tests that when the callback taskID
// is not found in ActiveTasks, the environment should not be updated.
func TestOnWorkflowEnd_TaskNotInActiveTasks_ShouldSkipUpdate(t *testing.T) {
	// 测试场景：回调的 taskID 不在 ActiveTasks 中
	// 前置条件：ActiveTasks 为空或不包含回调的 taskID
	// 预期结果：
	//   - 记录警告日志
	//   - 不更新环境状态

	ctx := context.Background()
	unknownTaskID := "unknown-task-999"
	envID := "env-006"

	// Setup environment with no matching task
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: "other-task-123", TaskType: model.TaskTypeSync},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)

	// Setup vars
	vars := map[string]interface{}{
		"environment_id": envID,
	}

	// Execute callback
	OnWorkflowEnd(ctx, unknownTaskID, "success", "", vars, mockEnvStore, nil, nil)

	// Verify Update was NOT called
	mockEnvStore.AssertNotCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_EnvironmentNotFound_ShouldSkipUpdate tests that when environment is not found,
// the callback should skip update gracefully.
func TestOnWorkflowEnd_EnvironmentNotFound_ShouldSkipUpdate(t *testing.T) {
	// 测试场景：环境不存在
	// 前置条件：GetByEnvironmentID 返回 nil
	// 预期结果：
	//   - 记录日志
	//   - 不调用 Update

	ctx := context.Background()
	taskID := "task-123"
	envID := "env-not-exists"

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(nil, errors.New("environment not found"))

	// Setup vars
	vars := map[string]interface{}{
		"environment_id": envID,
	}

	// Execute callback
	OnWorkflowEnd(ctx, taskID, "success", "", vars, mockEnvStore, nil, nil)

	// Verify Update was NOT called
	mockEnvStore.AssertNotCalled(t, "Update")
}

// TestOnWorkflowEnd_NilEnvStore_ShouldSkipUpdate tests that when envStore is nil,
// the callback should return early without panic.
func TestOnWorkflowEnd_NilEnvStore_ShouldSkipUpdate(t *testing.T) {
	// 测试场景：envStore 为 nil
	// 预期结果：
	//   - 函数正常返回，不 panic

	ctx := context.Background()
	taskID := "task-123"
	vars := map[string]interface{}{
		"environment_id": "env-001",
	}

	// Execute callback with nil envStore (should not panic)
	OnWorkflowEnd(ctx, taskID, "success", "", vars, nil, nil, nil)

	// If we reach here, test passes (no panic occurred)
}

// TestOnWorkflowEnd_NilVars_ShouldSkipUpdate tests that when vars is nil,
// the callback should return early without panic.
func TestOnWorkflowEnd_NilVars_ShouldSkipUpdate(t *testing.T) {
	// 测试场景：vars 为 nil
	// 预期结果：
	//   - 函数正常返回，不 panic

	ctx := context.Background()
	taskID := "task-123"

	mockEnvStore := new(MockEnvironmentStore)

	// Execute callback with nil vars (should not panic)
	OnWorkflowEnd(ctx, taskID, "success", "", nil, mockEnvStore, nil, nil)

	// Verify no methods were called
	mockEnvStore.AssertNotCalled(t, "GetByEnvironmentID")
	mockEnvStore.AssertNotCalled(t, "Update")
}

// TestOnWorkflowEnd_MissingEnvironmentID_ShouldSkipUpdate tests that when environment_id is missing from vars,
// the callback should return early.
func TestOnWorkflowEnd_MissingEnvironmentID_ShouldSkipUpdate(t *testing.T) {
	// 测试场景：vars 中缺少 environment_id
	// 预期结果：
	//   - 函数正常返回
	//   - 不调用 GetByEnvironmentID

	ctx := context.Background()
	taskID := "task-123"
	vars := map[string]interface{}{
		"other_key": "value",
	}

	mockEnvStore := new(MockEnvironmentStore)

	// Execute callback
	OnWorkflowEnd(ctx, taskID, "success", "", vars, mockEnvStore, nil, nil)

	// Verify no methods were called
	mockEnvStore.AssertNotCalled(t, "GetByEnvironmentID")
	mockEnvStore.AssertNotCalled(t, "Update")
}

// TestOnWorkflowEnd_UpdateError_ShouldLogError tests that when Update fails,
// the error should be logged but not panic.
func TestOnWorkflowEnd_UpdateError_ShouldLogError(t *testing.T) {
	// 测试场景：Update 操作失败
	// 预期结果：
	//   - 记录错误日志
	//   - 函数正常返回，不 panic

	ctx := context.Background()
	syncTaskID := "sync-task-456"
	envID := "env-007"

	// Setup environment
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: syncTaskID, TaskType: model.TaskTypeSync},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(errors.New("database error"))

	// Setup vars
	vars := map[string]interface{}{
		"environment_id": envID,
	}

	// Execute callback (should not panic)
	OnWorkflowEnd(ctx, syncTaskID, "failed", "", vars, mockEnvStore, nil, nil)

	// Verify Update was called
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_StartTaskInstanceError_ShouldLogError tests that when StartTaskInstance fails,
// the error should be logged but not prevent status update.
func TestOnWorkflowEnd_StartTaskInstanceError_ShouldLogError(t *testing.T) {
	// 测试场景：StartTaskInstance 调用失败
	// 预期结果：
	//   - 记录错误日志
	//   - 继续执行后续逻辑
	//   - Update 仍然被调用

	logPath := t.TempDir() + "/follow-up.log"
	logger, err := applog.New(&config.LogConfig{Level: "info", Format: "json", Output: logPath})
	require.NoError(t, err)
	ctx := applog.WithContext(context.Background(), logger)
	deleteTaskID := "delete-task-123"
	syncTaskID := "sync-task-456"
	envID := "env-008"

	// Setup environment
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
			{TaskID: syncTaskID, TaskType: model.TaskTypeSync},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	mockFastFlow := &MockFastFlowManager{
		StartTaskInstanceError: errors.New(
			"secret_id=follow-up-kv-canary Bearer  header.payload.follow-up-jwt-canary token=follow-up-hook-canary",
		),
	}

	// Setup vars
	vars := map[string]interface{}{
		"environment_id": envID,
	}

	// Execute callback (should not panic)
	OnWorkflowEnd(ctx, deleteTaskID, "success", "", vars, mockEnvStore, nil, mockFastFlow)

	// Verify StartTaskInstance was attempted
	assert.True(t, mockFastFlow.StartTaskInstanceCalled, "StartTaskInstance should be called")
	assert.Equal(t, syncTaskID, mockFastFlow.StartTaskInstanceTaskID)
	assert.Equal(t, model.StatusDeploying, env.Status)
	require.Len(t, env.ActiveTasks, 1)
	assert.Equal(t, syncTaskID, env.ActiveTasks[0].TaskID)

	// 回包失败不证明任务没有启动，保留 sync 锁供读取对账。
	mockEnvStore.AssertNumberOfCalls(t, "Update", 1)
	require.NoError(t, logger.Sync())
	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.NotContains(t, string(content), "follow-up-kv-canary")
	require.NotContains(t, string(content), "follow-up-jwt-canary")
	require.NotContains(t, string(content), "follow-up-hook-canary")
}

// TestFindTaskType tests the findTaskType helper function.
func TestFindTaskType(t *testing.T) {
	tasks := model.ActiveTaskSlice{
		{TaskID: "task-1", TaskType: model.TaskTypeDelete},
		{TaskID: "task-2", TaskType: model.TaskTypeSync},
	}

	// Test finding existing task
	assert.Equal(t, model.TaskTypeDelete, findTaskType(tasks, "task-1"))
	assert.Equal(t, model.TaskTypeSync, findTaskType(tasks, "task-2"))

	// Test non-existing task
	assert.Equal(t, "", findTaskType(tasks, "task-not-exists"))

	// Test empty slice
	assert.Equal(t, "", findTaskType(model.ActiveTaskSlice{}, "task-1"))
}

// TestHasTaskType tests the hasTaskType helper function.
func TestHasTaskType(t *testing.T) {
	tasks := model.ActiveTaskSlice{
		{TaskID: "task-1", TaskType: model.TaskTypeDelete},
		{TaskID: "task-2", TaskType: model.TaskTypeSync},
	}

	// Test finding existing task type
	syncTask := hasTaskType(tasks, model.TaskTypeSync)
	assert.NotNil(t, syncTask)
	assert.Equal(t, "task-2", syncTask.TaskID)

	deleteTask := hasTaskType(tasks, model.TaskTypeDelete)
	assert.NotNil(t, deleteTask)
	assert.Equal(t, "task-1", deleteTask.TaskID)

	// Test non-existing task type
	assert.Nil(t, hasTaskType(tasks, "non-existing-type"))

	// Test empty slice
	assert.Nil(t, hasTaskType(model.ActiveTaskSlice{}, model.TaskTypeSync))
}

func TestRemoveTaskType(t *testing.T) {
	tasks := model.ActiveTaskSlice{
		{TaskID: "task-1", TaskType: model.TaskTypeDelete},
		{TaskID: "task-2", TaskType: model.TaskTypeSync},
	}

	filtered := removeTaskType(tasks, model.TaskTypeDelete)
	require.Len(t, filtered, 1)
	assert.Equal(t, "task-2", filtered[0].TaskID)
	assert.Equal(t, model.TaskTypeSync, filtered[0].TaskType)

	none := removeTaskType(tasks, "not-exist")
	require.Len(t, none, 2)
	assert.Equal(t, "task-1", none[0].TaskID)
	assert.Equal(t, "task-2", none[1].TaskID)

	empty := removeTaskType(model.ActiveTaskSlice{
		{TaskID: "task-1", TaskType: model.TaskTypeDelete},
	}, model.TaskTypeDelete)
	assert.Nil(t, empty)
}

// MockComponentInstanceStore is a mock implementation of component.ComponentInstanceStore for testing.
type MockComponentInstanceStore struct {
	mock.Mock
}

func (m *MockComponentInstanceStore) Create(ctx context.Context, instance *model.ComponentInstance) error {
	args := m.Called(ctx, instance)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) Get(ctx context.Context, id uint64) (*model.ComponentInstance, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ComponentInstance), args.Error(1)
}

func (m *MockComponentInstanceStore) GetByComponentID(
	ctx context.Context,
	componentID string,
) (*model.ComponentInstance, error) {
	args := m.Called(ctx, componentID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ComponentInstance), args.Error(1)
}

func (m *MockComponentInstanceStore) Update(ctx context.Context, instance *model.ComponentInstance) error {
	args := m.Called(ctx, instance)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) ListByComponentIDs(
	ctx context.Context,
	componentIDs []string,
) ([]*model.ComponentInstance, error) {
	args := m.Called(ctx, componentIDs)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Error(1)
}

func (m *MockComponentInstanceStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) RestoreDeleted(
	ctx context.Context,
	instance *model.ComponentInstance,
) error {
	args := m.Called(ctx, instance)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) List(
	ctx context.Context,
	opts *component.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Get(1).(int64), args.Error(2)
}

func (m *MockComponentInstanceStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *component.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Get(1).(int64), args.Error(2)
}

func (m *MockComponentInstanceStore) ListByEnvironment(
	ctx context.Context,
	envID uint64,
	opts *component.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, envID, mock.Anything)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Get(1).(int64), args.Error(2)
}

func (m *MockComponentInstanceStore) ListSpaceScoped(
	ctx context.Context,
	spaceID string,
	opts *component.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Get(1).(int64), args.Error(2)
}

func (m *MockComponentInstanceStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) UpdateHealthStatus(
	ctx context.Context,
	id uint64,
	healthStatus, healthMessage string,
) error {
	args := m.Called(ctx, id, healthStatus, healthMessage)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) UpdateOutputValues(ctx context.Context, id uint64, outputValues model.JSON) error {
	args := m.Called(ctx, id, outputValues)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) UpdateMetadata(ctx context.Context, id uint64, metadata model.JSON) error {
	args := m.Called(ctx, id, metadata)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) UpdateDependencies(ctx context.Context, id uint64, dependencies model.JSON) error {
	args := m.Called(ctx, id, dependencies)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) AddSharedRef(ctx context.Context, id uint64, envID uint64) error {
	args := m.Called(ctx, id, envID)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) RemoveSharedRef(ctx context.Context, id uint64, envID uint64) error {
	args := m.Called(ctx, id, envID)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) Exists(ctx context.Context, componentID string) (bool, error) {
	args := m.Called(ctx, componentID)
	return args.Bool(0), args.Error(1)
}

func (m *MockComponentInstanceStore) ExistsSpaceScopedName(ctx context.Context, spaceID, name string) (bool, error) {
	args := m.Called(ctx, spaceID, name)
	return args.Bool(0), args.Error(1)
}

func (m *MockComponentInstanceStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	args := m.Called(ctx, spaceID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockComponentInstanceStore) CountByEnvironment(ctx context.Context, envID uint64) (int64, error) {
	args := m.Called(ctx, envID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockComponentInstanceStore) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	args := m.Called(ctx, templateID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockComponentInstanceStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *component.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, status, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Get(1).(int64), args.Error(2)
}

func (m *MockComponentInstanceStore) ListByHealthStatus(
	ctx context.Context,
	healthStatus string,
	opts *component.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, healthStatus, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Get(1).(int64), args.Error(2)
}

func (m *MockComponentInstanceStore) BatchUpdateStatus(ctx context.Context, ids []uint64, status string) error {
	args := m.Called(ctx, ids, status)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) ListDerivedInstances(
	ctx context.Context,
	sourceComponentID string,
	opts *component.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, sourceComponentID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Get(1).(int64), args.Error(2)
}

func (m *MockComponentInstanceStore) ListDerivableComponents(
	ctx context.Context,
	spaceID string,
	opts *component.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	if args.Get(0) == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Get(1).(int64), args.Error(2)
}

func (m *MockComponentInstanceStore) UpdateDerivation(ctx context.Context, id uint64, derivation model.JSON) error {
	args := m.Called(ctx, id, derivation)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) AddDerivedInstance(ctx context.Context, id uint64, derivedRef model.JSON) error {
	args := m.Called(ctx, id, derivedRef)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) RemoveDerivedInstance(
	ctx context.Context,
	id uint64,
	derivedComponentID string,
) error {
	args := m.Called(ctx, id, derivedComponentID)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) CountDerivedInstances(
	ctx context.Context,
	sourceComponentID string,
) (int64, error) {
	args := m.Called(ctx, sourceComponentID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockComponentInstanceStore) GetByComponentRef(
	ctx context.Context,
	envID uint64,
	componentRef string,
) (*model.ComponentInstance, error) {
	args := m.Called(ctx, envID, componentRef)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ComponentInstance), args.Error(1)
}

func (m *MockComponentInstanceStore) ListComponentRefsByEnvironment(
	ctx context.Context,
	envID uint64,
) ([]string, error) {
	args := m.Called(ctx, envID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]string), args.Error(1)
}

func (m *MockComponentInstanceStore) UpdateExternalInfo(ctx context.Context, id uint64, externalInfo model.JSON) error {
	args := m.Called(ctx, id, externalInfo)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) ListPendingChangesByEnvironment(
	ctx context.Context,
	envID uint64,
) ([]*model.ComponentInstance, error) {
	args := m.Called(ctx, envID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Error(1)
}

func (m *MockComponentInstanceStore) ListPendingChangesBySpace(
	ctx context.Context,
	spaceID string,
) ([]*model.ComponentInstance, error) {
	args := m.Called(ctx, spaceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]*model.ComponentInstance), args.Error(1)
}

func (m *MockComponentInstanceStore) CountPendingChangesByEnvironment(
	ctx context.Context,
	envID uint64,
) (int64, error) {
	args := m.Called(ctx, envID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockComponentInstanceStore) ClearPendingChanges(
	ctx context.Context,
	envID uint64,
	componentIDs []string,
) error {
	args := m.Called(ctx, envID, componentIDs)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) MarkForRemoval(
	ctx context.Context,
	id uint64,
	editedBy string,
) error {
	args := m.Called(ctx, id, editedBy)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) UpdateDesiredConfig(
	ctx context.Context,
	id uint64,
	desiredConfig model.JSON,
	changeType, editedBy string,
) error {
	args := m.Called(ctx, id, desiredConfig, changeType, editedBy)
	return args.Error(0)
}

func (m *MockComponentInstanceStore) DeletePendingAddComponents(
	ctx context.Context,
	envID uint64,
	componentIDs []string,
) error {
	args := m.Called(ctx, envID, componentIDs)
	return args.Error(0)
}

// TestOnWorkflowEnd_RebuildDeleteSuccess_ShouldResetInstancesAndTriggerSync tests that when a
// rebuild_delete task succeeds, all instances are reset and the sync task is triggered.
func TestOnWorkflowEnd_RebuildDeleteSuccess_ShouldResetInstancesAndTriggerSync(t *testing.T) {
	// 测试场景：rebuild_delete 任务成功，应重置组件实例并触发 sync 任务
	// 前置条件：环境状态为 deploying，ActiveTasks 仅包含已启动的 rebuild_delete 任务
	// 预期结果：
	//   - 组件实例被重置：HasPendingChanges=true, PendingChangeType="add"
	//   - DesiredConfig 保持原值，不由系统回填
	//   - 调用 taskStarter.StartTaskInstance(syncTaskID)
	//   - 环境状态不变（仍为 deploying），ActiveTasks 切换为 sync

	ctx := context.Background()
	deleteTaskID := "rebuild-delete-task-123"
	syncTaskID := "rebuild-sync-task-456"
	envID := "env-rebuild-001"
	var envDBID uint64 = 100

	inputConfig := model.JSON(`{"port": 3306}`)

	// Setup environment
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeRebuildDelete},
		},
	}
	env.ID = envDBID

	// Setup component instances
	instances := []*model.ComponentInstance{
		{
			ComponentID:   "comp-001",
			InputConfig:   inputConfig,
			DesiredConfig: nil,
		},
		{
			ComponentID:   "comp-002",
			InputConfig:   model.JSON(`{"port": 6379}`),
			DesiredConfig: model.JSON(`{"port": 6380}`),
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	mockCompStore := new(MockComponentInstanceStore)
	mockCompStore.On("ListByEnvironment", ctx, envDBID, mock.Anything).Return(instances, int64(2), nil)
	mockCompStore.On("Update", ctx, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)

	mockFastFlow := &MockFastFlowManager{}

	// Setup vars
	vars := map[string]interface{}{
		"environment_id":    envID,
		"next_sync_task_id": syncTaskID,
	}

	// Execute callback
	OnWorkflowEnd(ctx, deleteTaskID, "success", "", vars, mockEnvStore, mockCompStore, mockFastFlow)

	// Verify instances were reset
	for _, inst := range instances {
		assert.True(t, inst.HasPendingChanges, "Instance %s should have HasPendingChanges=true", inst.ComponentID)
		assert.Equal(
			t,
			model.PendingChangeTypeAdd,
			inst.PendingChangeType,
			"Instance %s PendingChangeType should be 'add'",
			inst.ComponentID,
		)
	}
	assert.Nil(
		t,
		instances[0].DesiredConfig,
		"Instance %s DesiredConfig should remain nil",
		instances[0].ComponentID,
	)
	assert.Equal(
		t,
		model.JSON(`{"port": 6380}`),
		instances[1].DesiredConfig,
		"Instance %s DesiredConfig should be preserved",
		instances[1].ComponentID,
	)

	// Verify sync task was triggered
	assert.True(t, mockFastFlow.StartTaskInstanceCalled, "StartTaskInstance should be called")
	assert.Equal(t, syncTaskID, mockFastFlow.StartTaskInstanceTaskID, "Should trigger sync task")

	// Verify environment status unchanged (still deploying)
	assert.Equal(t, model.StatusDeploying, env.Status, "Environment status should remain deploying")
	assert.Len(t, env.ActiveTasks, 1, "ActiveTasks should switch to sync")
	assert.Equal(t, model.TaskTypeSync, env.ActiveTasks[0].TaskType)
	assert.Equal(t, syncTaskID, env.ActiveTasks[0].TaskID)

	// Verify Update was called on component instances (2 times, one per instance)
	mockCompStore.AssertNumberOfCalls(t, "Update", 2)

	// Verify environment Update was called
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

// TestOnWorkflowEnd_RebuildDeleteFailed_ShouldUpdateToFailed tests that when a rebuild_delete
// task fails, the environment status is updated to failed.
func TestOnWorkflowEnd_RebuildDeleteFailed_ShouldUpdateToFailed(t *testing.T) {
	// 测试场景：rebuild_delete 任务失败
	// 前置条件：环境状态为 deploying，ActiveTasks 仅包含已启动的 rebuild_delete 任务
	// 预期结果：
	//   - 环境状态更新为 failed
	//   - 不触发 sync 任务
	//   - 不重置组件实例，ActiveTasks 清空

	ctx := context.Background()
	deleteTaskID := "rebuild-delete-task-789"
	syncTaskID := "rebuild-sync-task-012"
	envID := "env-rebuild-002"

	// Setup environment
	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeRebuildDelete},
		},
	}

	// Setup mocks
	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	mockCompStore := new(MockComponentInstanceStore)

	mockFastFlow := &MockFastFlowManager{}

	// Setup vars
	vars := map[string]interface{}{
		"environment_id":    envID,
		"next_sync_task_id": syncTaskID,
	}

	// Execute callback with failed status
	OnWorkflowEnd(ctx, deleteTaskID, "failed", "delete failed", vars, mockEnvStore, mockCompStore, mockFastFlow)

	// Verify environment status updated to failed
	assert.Equal(t, model.StatusFailed, env.Status, "Environment status should be updated to failed")

	// Verify sync task was NOT triggered
	assert.False(t, mockFastFlow.StartTaskInstanceCalled, "StartTaskInstance should NOT be called")
	assert.Nil(t, env.ActiveTasks, "ActiveTasks should be cleared")

	// Verify component instances were NOT queried or updated
	mockCompStore.AssertNotCalled(t, "ListByEnvironment")
	mockCompStore.AssertNotCalled(t, "Update")

	// Verify environment Update was called
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

type mockSpaceCounter struct {
	deltaBySpace map[string]int
}

func (m *mockSpaceCounter) IncrementEnvironmentCountBySpaceID(_ context.Context, spaceID string, delta int) error {
	if m.deltaBySpace == nil {
		m.deltaBySpace = map[string]int{}
	}
	m.deltaBySpace[spaceID] += delta
	return nil
}

func TestOnWorkflowEnd_DeleteTeardownSuccess_DeletesEnvironment(t *testing.T) {
	ctx := context.Background()
	deleteTaskID := "delete-task-teardown"
	envID := "env-teardown"
	envDBID := uint64(42)

	env := &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envID,
		SpaceID:       "space-1",
		Status:        model.StatusStopping,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
		},
	}
	inst := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 7},
		ComponentID:   "cmp-1",
		EnvironmentID: &envDBID,
		Name:          "mysql",
	}

	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Delete", ctx, envDBID).Return(nil)

	mockCompStore := new(MockComponentInstanceStore)
	mockCompStore.On("ListByEnvironment", ctx, envDBID, mock.Anything).Return([]*model.ComponentInstance{inst}, int64(1), nil)
	mockCompStore.On("Delete", ctx, uint64(7)).Return(nil)

	counter := &mockSpaceCounter{}
	prev := OptionalSpaceCounter
	OptionalSpaceCounter = counter
	t.Cleanup(func() { OptionalSpaceCounter = prev })

	mockFastFlow := &MockFastFlowManager{}
	vars := map[string]interface{}{
		"environment_id":       envID,
		"space_id":             "space-1",
		"teardown_environment": true,
	}

	OnWorkflowEnd(ctx, deleteTaskID, "success", "", vars, mockEnvStore, mockCompStore, mockFastFlow)

	mockEnvStore.AssertCalled(t, "Delete", ctx, envDBID)
	mockEnvStore.AssertNotCalled(t, "Update")
	mockCompStore.AssertCalled(t, "Delete", ctx, uint64(7))
	assert.False(t, mockFastFlow.StartTaskInstanceCalled)
	assert.Equal(t, -1, counter.deltaBySpace["space-1"])
}

func TestOnWorkflowEnd_DeleteTeardownFailed_KeepsEnvironment(t *testing.T) {
	ctx := context.Background()
	deleteTaskID := "delete-task-teardown-fail"
	envID := "env-teardown-fail"

	env := &model.Environment{
		EnvironmentID: envID,
		SpaceID:       "space-1",
		Status:        model.StatusStopping,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
		},
	}

	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	mockFastFlow := &MockFastFlowManager{}
	vars := map[string]interface{}{
		"environment_id":       envID,
		"teardown_environment": true,
	}

	OnWorkflowEnd(ctx, deleteTaskID, "failed", "boom", vars, mockEnvStore, nil, mockFastFlow)

	assert.Equal(t, model.StatusFailed, env.Status)
	assert.Nil(t, env.ActiveTasks)
	assert.False(t, mockFastFlow.StartTaskInstanceCalled)
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
	mockEnvStore.AssertNotCalled(t, "Delete")
}

func TestOnWorkflowEnd_DeleteTeardownEnvDeleteFailure_ClearsActiveTasks(t *testing.T) {
	ctx := context.Background()
	deleteTaskID := "delete-task-teardown-env-fail"
	envID := "env-teardown-env-fail"
	envDBID := uint64(99)

	env := &model.Environment{
		BaseModel:     model.BaseModel{ID: envDBID},
		EnvironmentID: envID,
		SpaceID:       "space-1",
		Status:        model.StatusStopping,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
		},
	}

	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Delete", ctx, envDBID).Return(assert.AnError)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	mockCompStore := new(MockComponentInstanceStore)
	mockCompStore.On("ListByEnvironment", ctx, envDBID, mock.Anything).Return([]*model.ComponentInstance{}, int64(0), nil)

	mockFastFlow := &MockFastFlowManager{}
	vars := map[string]interface{}{
		"environment_id":       envID,
		"space_id":             "space-1",
		"teardown_environment": true,
	}

	OnWorkflowEnd(ctx, deleteTaskID, "success", "", vars, mockEnvStore, mockCompStore, mockFastFlow)

	assert.Equal(t, model.StatusFailed, env.Status)
	assert.Nil(t, env.ActiveTasks)
	assert.False(t, mockFastFlow.StartTaskInstanceCalled)
	mockEnvStore.AssertCalled(t, "Delete", ctx, envDBID)
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

func TestOnWorkflowEnd_SyncCanceled_ShouldUpdateToFailed(t *testing.T) {
	ctx := context.Background()
	syncTaskID := "sync-task-canceled"
	envID := "env-sync-canceled"

	env := &model.Environment{
		EnvironmentID: envID,
		Status:        model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{
			{TaskID: syncTaskID, TaskType: model.TaskTypeSync},
		},
	}

	mockEnvStore := new(MockEnvironmentStore)
	mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
	mockEnvStore.On("Update", ctx, env).Return(nil)

	vars := map[string]interface{}{
		"environment_id": envID,
		"task_type":      "component_instance",
	}

	OnWorkflowEnd(ctx, syncTaskID, "canceled", "user canceled", vars, mockEnvStore, nil, nil)

	assert.Equal(t, model.StatusFailed, env.Status)
	assert.Nil(t, env.ActiveTasks)
	mockEnvStore.AssertCalled(t, "Update", ctx, env)
}

func TestOnWorkflowEnd_DeleteCanceled_ShouldNotTriggerSyncOrTeardown(t *testing.T) {
	ctx := context.Background()

	t.Run("delete with next sync task canceled marks failed without starting sync", func(t *testing.T) {
		deleteTaskID := "delete-task-canceled-sync"
		envID := "env-delete-canceled-sync"
		env := &model.Environment{
			EnvironmentID: envID,
			Status:        model.StatusDeploying,
			ActiveTasks: model.ActiveTaskSlice{
				{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
			},
		}

		mockEnvStore := new(MockEnvironmentStore)
		mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
		mockEnvStore.On("Update", ctx, env).Return(nil)
		mockFastFlow := &MockFastFlowManager{}

		vars := map[string]interface{}{
			"environment_id":    envID,
			"next_sync_task_id": "sync-should-not-start",
		}

		OnWorkflowEnd(ctx, deleteTaskID, "canceled", "user canceled", vars, mockEnvStore, nil, mockFastFlow)

		assert.Equal(t, model.StatusFailed, env.Status)
		assert.Nil(t, env.ActiveTasks)
		assert.False(t, mockFastFlow.StartTaskInstanceCalled)
		mockEnvStore.AssertCalled(t, "Update", ctx, env)
	})

	t.Run("teardown delete canceled keeps environment and marks failed", func(t *testing.T) {
		deleteTaskID := "delete-task-canceled-teardown"
		envID := "env-delete-canceled-teardown"
		env := &model.Environment{
			EnvironmentID: envID,
			Status:        model.StatusStopping,
			ActiveTasks: model.ActiveTaskSlice{
				{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
			},
		}

		mockEnvStore := new(MockEnvironmentStore)
		mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
		mockEnvStore.On("Update", ctx, env).Return(nil)
		mockFastFlow := &MockFastFlowManager{}

		vars := map[string]interface{}{
			"environment_id":       envID,
			"teardown_environment": true,
		}

		OnWorkflowEnd(ctx, deleteTaskID, "canceled", "user canceled", vars, mockEnvStore, nil, mockFastFlow)

		assert.Equal(t, model.StatusFailed, env.Status)
		assert.Nil(t, env.ActiveTasks)
		assert.False(t, mockFastFlow.StartTaskInstanceCalled)
		mockEnvStore.AssertCalled(t, "Update", ctx, env)
		mockEnvStore.AssertNotCalled(t, "Delete")
	})

	t.Run("rebuild_delete canceled marks failed without resetting or starting sync", func(t *testing.T) {
		deleteTaskID := "rebuild-delete-canceled"
		envID := "env-rebuild-canceled"
		env := &model.Environment{
			EnvironmentID: envID,
			Status:        model.StatusDeploying,
			ActiveTasks: model.ActiveTaskSlice{
				{TaskID: deleteTaskID, TaskType: model.TaskTypeRebuildDelete},
			},
		}

		mockEnvStore := new(MockEnvironmentStore)
		mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
		mockEnvStore.On("Update", ctx, env).Return(nil)
		mockCompStore := new(MockComponentInstanceStore)
		mockFastFlow := &MockFastFlowManager{}

		vars := map[string]interface{}{
			"environment_id":    envID,
			"next_sync_task_id": "sync-rebuild-should-not-start",
		}

		OnWorkflowEnd(ctx, deleteTaskID, "canceled", "user canceled", vars, mockEnvStore, mockCompStore, mockFastFlow)

		assert.Equal(t, model.StatusFailed, env.Status)
		assert.Nil(t, env.ActiveTasks)
		assert.False(t, mockFastFlow.StartTaskInstanceCalled)
		mockCompStore.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
		mockEnvStore.AssertCalled(t, "Update", ctx, env)
	})
}

type stubNumberingReleaser struct {
	calls []struct {
		spaceID  string
		envID    string
		operator string
		reason   string
	}
}

func (s *stubNumberingReleaser) ReleaseForEnvironment(
	_ context.Context,
	spaceID, envID, operator, reason string,
) (bool, error) {
	s.calls = append(s.calls, struct {
		spaceID  string
		envID    string
		operator string
		reason   string
	}{spaceID: spaceID, envID: envID, operator: operator, reason: reason})
	return true, nil
}

func TestOnWorkflowEnd_TeardownReleasesNumberingOnlyOnSuccess(t *testing.T) {
	ctx := context.Background()

	origReleaser := OptionalNumberingReleaser
	defer func() { OptionalNumberingReleaser = origReleaser }()

	t.Run("teardown success releases environment numbering", func(t *testing.T) {
		releaser := &stubNumberingReleaser{}
		OptionalNumberingReleaser = releaser

		deleteTaskID := "teardown-release-ok"
		envID := "env-teardown-num-ok"
		env := &model.Environment{
			BaseModel:     model.BaseModel{ID: 42},
			SpaceID:       "space-sgame",
			EnvironmentID: envID,
			Status:        model.StatusStopping,
			ActiveTasks: model.ActiveTaskSlice{
				{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
			},
		}

		mockEnvStore := new(MockEnvironmentStore)
		mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
		mockEnvStore.On("Delete", ctx, uint64(42)).Return(nil)

		vars := map[string]interface{}{
			"environment_id":       envID,
			"teardown_environment": true,
		}

		OnWorkflowEnd(ctx, deleteTaskID, "success", "", vars, mockEnvStore, nil, nil)

		require.Len(t, releaser.calls, 1)
		assert.Equal(t, "space-sgame", releaser.calls[0].spaceID)
		assert.Equal(t, envID, releaser.calls[0].envID)
		assert.Equal(t, "destroy_teardown", releaser.calls[0].reason)
	})

	t.Run("teardown failed does not release environment numbering", func(t *testing.T) {
		releaser := &stubNumberingReleaser{}
		OptionalNumberingReleaser = releaser

		deleteTaskID := "teardown-release-fail"
		envID := "env-teardown-num-fail"
		env := &model.Environment{
			BaseModel:     model.BaseModel{ID: 43},
			SpaceID:       "space-sgame",
			EnvironmentID: envID,
			Status:        model.StatusStopping,
			ActiveTasks: model.ActiveTaskSlice{
				{TaskID: deleteTaskID, TaskType: model.TaskTypeDelete},
			},
		}

		mockEnvStore := new(MockEnvironmentStore)
		mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
		mockEnvStore.On("Update", ctx, env).Return(nil)

		vars := map[string]interface{}{
			"environment_id":       envID,
			"teardown_environment": true,
		}

		OnWorkflowEnd(ctx, deleteTaskID, "failed", "plugin error", vars, mockEnvStore, nil, nil)

		assert.Empty(t, releaser.calls)
	})
}

func TestHandleSyncTaskComplete_PendingChangesDeterminesFinalStatus(t *testing.T) {
	ctx := context.Background()

	t.Run("剩余待部署变更大于 0 时置为 out_of_sync", func(t *testing.T) {
		envID := "env-sync-partial"
		taskID := "task-sync-partial"
		env := &model.Environment{
			BaseModel:     model.BaseModel{ID: 71},
			EnvironmentID: envID,
			Status:        model.StatusDeploying,
			ActiveTasks: model.ActiveTaskSlice{
				{TaskID: taskID, TaskType: model.TaskTypeSync},
			},
		}
		mockEnvStore := new(MockEnvironmentStore)
		mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
		mockEnvStore.On("Update", ctx, env).Return(nil)

		mockCompStore := new(MockComponentInstanceStore)
		mockCompStore.On("CountPendingChangesByEnvironment", ctx, uint64(71)).Return(int64(2), nil)

		OnWorkflowEnd(ctx, taskID, "success", "", map[string]interface{}{"environment_id": envID}, mockEnvStore, mockCompStore, nil)

		assert.Equal(t, model.StatusOutOfSync, env.Status)
		assert.Nil(t, env.ActiveTasks)
		mockEnvStore.AssertExpectations(t)
		mockCompStore.AssertExpectations(t)
	})

	t.Run("剩余待部署变更为 0 时置为 running", func(t *testing.T) {
		envID := "env-sync-clean"
		taskID := "task-sync-clean"
		env := &model.Environment{
			BaseModel:     model.BaseModel{ID: 72},
			EnvironmentID: envID,
			Status:        model.StatusDeploying,
			ActiveTasks: model.ActiveTaskSlice{
				{TaskID: taskID, TaskType: model.TaskTypeSync},
			},
		}
		mockEnvStore := new(MockEnvironmentStore)
		mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
		mockEnvStore.On("Update", ctx, env).Return(nil)

		mockCompStore := new(MockComponentInstanceStore)
		mockCompStore.On("CountPendingChangesByEnvironment", ctx, uint64(72)).Return(int64(0), nil)

		OnWorkflowEnd(ctx, taskID, "success", "", map[string]interface{}{"environment_id": envID}, mockEnvStore, mockCompStore, nil)

		assert.Equal(t, model.StatusRunning, env.Status)
		assert.Nil(t, env.ActiveTasks)
		mockEnvStore.AssertExpectations(t)
		mockCompStore.AssertExpectations(t)
	})

	t.Run("查询剩余待部署变更失败时保留 deploying 和锁", func(t *testing.T) {
		envID := "env-sync-err"
		taskID := "task-sync-err"
		env := &model.Environment{
			BaseModel:     model.BaseModel{ID: 73},
			EnvironmentID: envID,
			Status:        model.StatusDeploying,
			ActiveTasks: model.ActiveTaskSlice{
				{TaskID: taskID, TaskType: model.TaskTypeSync},
			},
		}
		mockEnvStore := new(MockEnvironmentStore)
		mockEnvStore.On("GetByEnvironmentID", ctx, envID).Return(env, nil)
		mockCompStore := new(MockComponentInstanceStore)
		mockCompStore.On("CountPendingChangesByEnvironment", ctx, uint64(73)).Return(int64(0), errors.New("db error"))

		OnWorkflowEnd(ctx, taskID, "success", "", map[string]interface{}{"environment_id": envID}, mockEnvStore, mockCompStore, nil)

		assert.Equal(t, model.StatusDeploying, env.Status)
		require.Len(t, env.ActiveTasks, 1)
		assert.Equal(t, taskID, env.ActiveTasks[0].TaskID)
		mockEnvStore.AssertNotCalled(t, "Update")
		mockEnvStore.AssertExpectations(t)
		mockCompStore.AssertExpectations(t)
	})
}
