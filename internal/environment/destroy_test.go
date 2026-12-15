package environment

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func setupDestroyFixture(status string) (*mockSpaceStore, *mockEnvStore, *mockComponentInstanceStoreWithDraft, uint64) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}
	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        status,
	}
	envStoreInstance.envs["env-456"].ID = envID
	return spaceStore, envStoreInstance, newMockComponentInstanceStoreWithDraft(), envID
}

func TestDestroyEnvironment_DryRun_ListsSortedComponentNamesZeroSideEffects(t *testing.T) {
	spaceStore, envStoreInstance, compStore, envID := setupDestroyFixture(model.StatusRunning)
	compStore.instances["cmp-b"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 2}, ComponentID: "cmp-b", EnvironmentID: &envID,
		Name: "zebra", InstanceType: model.InstanceTypeManaged, InputConfig: model.JSON(`{"x":1}`),
		OutputValues: model.JSON(`{"y":1}`),
	}
	compStore.instances["cmp-a"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 1}, ComponentID: "cmp-a", EnvironmentID: &envID,
		Name: "alpha", InstanceType: model.InstanceTypeManaged, InputConfig: model.JSON(`{"x":1}`),
		OutputValues: model.JSON(`{"y":1}`),
	}
	// space-scoped must be excluded
	compStore.instances["cmp-space"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 3}, ComponentID: "cmp-space", EnvironmentID: nil,
		Name: "space-comp", InstanceType: model.InstanceTypeManaged,
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), taskClient,
	)

	resp, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456", DryRun: true,
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.True(t, resp.DryRun)
	assert.False(t, resp.Deleted)
	assert.Empty(t, resp.TaskId)
	assert.Equal(t, "env-456", resp.EnvironmentId)
	assert.Equal(t, "test-env", resp.EnvironmentName)
	assert.Equal(t, []string{"alpha", "zebra"}, resp.ComponentNames)
	assert.Equal(t, int32(2), resp.ComponentCount)
	assert.Empty(t, taskClient.createCalls)
	assert.Contains(t, envStoreInstance.envs, "env-456")
	assert.Equal(t, 0, spaceStore.environmentCountDeltaBySpace["space-123"])
}

func TestDestroyEnvironment_EmptyEnv_SyncDelete(t *testing.T) {
	spaceStore, envStoreInstance, compStore, _ := setupDestroyFixture(model.StatusUndeployed)
	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), taskClient,
	)

	resp, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
	})
	require.NoError(t, err)
	assert.True(t, resp.Deleted)
	assert.Empty(t, resp.TaskId)
	assert.False(t, resp.DryRun)
	assert.Equal(t, "env-456", resp.EnvironmentId)
	assert.NotContains(t, envStoreInstance.envs, "env-456")
	assert.Equal(t, -1, spaceStore.environmentCountDeltaBySpace["space-123"])
	assert.Empty(t, taskClient.createCalls)
}

func TestDestroyEnvironment_WithComponents_CreatesTeardownDeleteTask(t *testing.T) {
	spaceStore, envStoreInstance, compStore, envID := setupDestroyFixture(model.StatusRunning)
	compStore.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 1}, ComponentID: "cmp-1", EnvironmentID: &envID,
		Name: "mysql", InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(`{"host":"db"}`), OutputValues: model.JSON(`{"id":"1"}`),
		Status: model.StatusRunning,
	}
	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), taskClient,
	)

	resp, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
	})
	require.NoError(t, err)
	assert.False(t, resp.Deleted)
	assert.Equal(t, "task-1", resp.TaskId)
	assert.Equal(t, []string{"mysql"}, resp.ComponentNames)

	env := envStoreInstance.envs["env-456"]
	require.NotNil(t, env)
	assert.Equal(t, model.StatusStopping, env.Status)
	require.Len(t, env.ActiveTasks, 1)
	assert.Equal(t, model.TaskTypeDelete, env.ActiveTasks[0].TaskType)
	assert.Equal(t, "task-1", env.ActiveTasks[0].TaskID)

	require.Len(t, taskClient.createCalls, 1)
	vars := taskClient.createCalls[0].GetVariables().GetFields()
	assert.Equal(t, "env-456", vars["environment_id"].GetStringValue())
	assert.Equal(t, "space-123", vars["space_id"].GetStringValue())
	assert.Equal(t, model.TaskTypeDelete, vars[model.TaskVarEnvTaskType].GetStringValue())
	assert.Equal(t, model.StatusStopping, vars[model.TaskVarEnvRunningStatus].GetStringValue())
	assert.True(t, vars["teardown_environment"].GetBoolValue())
	_, hasNext := vars["next_sync_task_id"]
	assert.False(t, hasNext)
	require.Len(t, taskClient.startCalls, 1)
	assert.Equal(t, "task-1", taskClient.startCalls[0])

	inst := compStore.instances["cmp-1"]
	require.True(t, inst.IsPendingRemove())
}

func TestDestroyEnvironment_InjectsBcsProjectCode(t *testing.T) {
	spaceStore, envStoreInstance, compStore, envID := setupDestroyFixture(model.StatusRunning)
	envStoreInstance.envs["env-456"].BcsProjectCode = "alpha"
	compStore.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 1}, ComponentID: "cmp-1", EnvironmentID: &envID,
		Name: "mysql", InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(`{"host":"db"}`), OutputValues: model.JSON(`{"id":"1"}`),
		Status: model.StatusRunning,
	}
	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), taskClient,
	)

	_, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
	})
	require.NoError(t, err)
	require.Len(t, taskClient.createCalls, 1)
	got, hasKey := taskClient.createCalls[0].GetVariables().GetFields()["bcs_project_code"]
	assert.True(t, hasKey)
	assert.Equal(t, "alpha", got.GetStringValue())
}

func TestDestroyEnvironment_ActiveTasksRejected(t *testing.T) {
	spaceStore, envStoreInstance, compStore, _ := setupDestroyFixture(model.StatusRunning)
	envStoreInstance.envs["env-456"].ActiveTasks = model.ActiveTaskSlice{
		{TaskID: "task-active-1", TaskType: model.TaskTypeSync},
	}
	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), taskClient,
	)

	_, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
	})
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, grpcstatus.Code(err))
	assert.Contains(t, err.Error(), "task-active-1")
	assert.Empty(t, taskClient.createCalls)
	assert.Contains(t, envStoreInstance.envs, "env-456")
}

func TestDestroyEnvironment_StatusGateTable(t *testing.T) {
	cases := []struct {
		status  string
		allowed bool
	}{
		{model.StatusUndeployed, true},
		{model.StatusRunning, true},
		{model.StatusOutOfSync, true},
		{model.StatusStopped, true},
		{model.StatusFailed, true},
		{model.StatusArchived, true},
		{model.StatusDeploying, false},
		{model.StatusStopping, false},
	}
	for _, tc := range cases {
		t.Run(tc.status, func(t *testing.T) {
			spaceStore, envStoreInstance, compStore, _ := setupDestroyFixture(tc.status)
			svc := createTestServiceWithTaskClient(
				spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), newMockTaskClient(),
			)
			resp, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
				SpaceId: "space-123", EnvironmentId: "env-456",
			})
			if tc.allowed {
				require.NoError(t, err)
				assert.True(t, resp.Deleted)
			} else {
				require.Error(t, err)
				assert.Equal(t, codes.FailedPrecondition, grpcstatus.Code(err))
				assert.Contains(t, err.Error(), tc.status)
			}
		})
	}
}

func TestDestroyEnvironment_SpaceScopedExcludedAndImportedPruned(t *testing.T) {
	spaceStore, envStoreInstance, compStore, envID := setupDestroyFixture(model.StatusRunning)
	compStore.instances["cmp-imported"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 1}, ComponentID: "cmp-imported", EnvironmentID: &envID,
		Name: "imported-db", InstanceType: model.InstanceTypeImported,
		InputConfig: model.JSON(`{"host":"ext"}`), Status: model.StatusRunning,
	}
	compStore.instances["cmp-space"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 2}, ComponentID: "cmp-space", EnvironmentID: nil,
		Name: "space-comp", InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(`{"x":1}`), OutputValues: model.JSON(`{"y":1}`),
	}
	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), taskClient,
	)

	resp, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
	})
	require.NoError(t, err)
	// imported pruned without external destroy task → empty env sync delete
	assert.True(t, resp.Deleted)
	assert.Empty(t, resp.TaskId)
	assert.Empty(t, taskClient.createCalls)
	assert.NotContains(t, envStoreInstance.envs, "env-456")
	assert.NotContains(t, compStore.instances, "cmp-imported")
	assert.Contains(t, compStore.instances, "cmp-space")
}

func TestDestroyEnvironment_ManagedCreatesDeleteSteps(t *testing.T) {
	spaceStore, envStoreInstance, compStore, envID := setupDestroyFixture(model.StatusRunning)
	compStore.instances["cmp-managed"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 1}, ComponentID: "cmp-managed", EnvironmentID: &envID,
		Name: "managed-db", InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(`{"host":"db"}`), OutputValues: model.JSON(`{"id":"1"}`),
		Status: model.StatusRunning,
	}
	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), taskClient,
	)

	resp, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
	})
	require.NoError(t, err)
	assert.False(t, resp.Deleted)
	require.NotEmpty(t, resp.TaskId)
	require.Len(t, taskClient.createCalls, 1)
	require.Len(t, taskClient.createCalls[0].Steps, 1)
	assert.Equal(t, "cmp-managed", taskClient.createCalls[0].Steps[0].ResourceId)
}

func TestDestroyEnvironment_ValidationOrder(t *testing.T) {
	svc := createTestServiceWithTaskClient(
		newMockSpaceStore(), newMockEnvStore(), newMockComponentInstanceStoreWithDraft(),
		newMockComponentTemplateStore(), newMockTaskClient(),
	)

	_, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		EnvironmentId: "env-456",
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, grpcstatus.Code(err))

	_, err = svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123",
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, grpcstatus.Code(err))

	spaceStore := newMockSpaceStore()
	svc = createTestServiceWithTaskClient(
		spaceStore, newMockEnvStore(), newMockComponentInstanceStoreWithDraft(),
		newMockComponentTemplateStore(), newMockTaskClient(),
	)
	_, err = svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "missing-space", EnvironmentId: "env-456",
	})
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, grpcstatus.Code(err))
}

func TestDestroyEnvironment_KeepDataIgnored(t *testing.T) {
	spaceStore, envStoreInstance, compStore, _ := setupDestroyFixture(model.StatusUndeployed)
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), newMockTaskClient(),
	)
	resp, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456", KeepData: true,
	})
	require.NoError(t, err)
	assert.True(t, resp.Deleted)
	assert.NotContains(t, envStoreInstance.envs, "env-456")
}

func TestDestroyEnvironment_IdempotentResumeAfterPartialCleanup(t *testing.T) {
	spaceStore, envStoreInstance, compStore, envID := setupDestroyFixture(model.StatusFailed)
	compStore.instances["cmp-left"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 1}, ComponentID: "cmp-left", EnvironmentID: &envID,
		Name: "left", InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(`{"host":"db"}`), OutputValues: model.JSON(`{"id":"1"}`),
		Status: model.StatusRunning,
	}
	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), taskClient,
	)

	resp, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
	})
	require.NoError(t, err)
	assert.False(t, resp.Deleted)
	assert.NotEmpty(t, resp.TaskId)

	// Simulate callback failure: clear active tasks, keep remaining component.
	envStoreInstance.envs["env-456"].Status = model.StatusFailed
	envStoreInstance.envs["env-456"].ActiveTasks = nil
	taskClient.createCalls = nil
	taskClient.startCalls = nil
	taskClient.nextTaskID = 0

	resp2, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
	})
	require.NoError(t, err)
	assert.False(t, resp2.Deleted)
	assert.NotEmpty(t, resp2.TaskId)
}

func TestDestroyEnvironment_CreateTaskFailure_NoInconsistentActiveTasks(t *testing.T) {
	spaceStore, envStoreInstance, compStore, envID := setupDestroyFixture(model.StatusRunning)
	compStore.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 1}, ComponentID: "cmp-1", EnvironmentID: &envID,
		Name: "mysql", InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(`{"host":"db"}`), OutputValues: model.JSON(`{"id":"1"}`),
		Status: model.StatusRunning,
	}
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, compStore, newMockComponentTemplateStore(), nil,
	)

	_, err := svc.DestroyEnvironment(context.Background(), &pb.DestroyEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
	})
	require.Error(t, err)
	assert.Equal(t, codes.Internal, grpcstatus.Code(err))
	env := envStoreInstance.envs["env-456"]
	require.NotNil(t, env)
	assert.Equal(t, model.StatusRunning, env.Status)
	assert.Nil(t, env.ActiveTasks)
}

func TestDeleteEnvironment_ForceSkipsTeardownTask(t *testing.T) {
	spaceStore, envStoreInstance, _, envID := setupDestroyFixture(model.StatusRunning)
	inner := newMockComponentInstanceStore()
	comp := &compCountOverride{mockComponentInstanceStore: inner, byEnv: map[uint64]int64{envID: 2}}
	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, comp, newMockComponentTemplateStore(), taskClient,
	)

	err := svc.DeleteEnvironment(context.Background(), &pb.DeleteEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456", Force: true,
	})
	require.NoError(t, err)
	assert.NotContains(t, envStoreInstance.envs, "env-456")
	assert.Empty(t, taskClient.createCalls)
}

func TestDeleteEnvironment_WithComponentsWithoutForceRejected(t *testing.T) {
	spaceStore, envStoreInstance, _, envID := setupDestroyFixture(model.StatusUndeployed)
	inner := newMockComponentInstanceStore()
	comp := &compCountOverride{mockComponentInstanceStore: inner, byEnv: map[uint64]int64{envID: 1}}
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, comp, newMockComponentTemplateStore(), newMockTaskClient(),
	)

	err := svc.DeleteEnvironment(context.Background(), &pb.DeleteEnvironmentRequest{
		SpaceId: "space-123", EnvironmentId: "env-456",
	})
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, grpcstatus.Code(err))
	assert.Contains(t, envStoreInstance.envs, "env-456")
}
