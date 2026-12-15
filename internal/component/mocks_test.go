// Package component provides package functionality.
package component

import (
	"context"
	"fmt"

	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"

	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
)

// mockHookStore is a testify mock for hookexecution.Store.
type mockHookStore struct {
	mock.Mock
}

func (m *mockHookStore) Create(ctx context.Context, log *model.HookExecutionLog) error {
	args := m.Called(ctx, log)
	return args.Error(0)
}

func (m *mockHookStore) UpdateStatus(ctx context.Context, id uint64, update hookexecution.StatusUpdate) error {
	args := m.Called(ctx, id, update)
	return args.Error(0)
}

func (m *mockHookStore) LatestByComponent(ctx context.Context, componentID string) (*model.HookExecutionLog, error) {
	args := m.Called(ctx, componentID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.HookExecutionLog), args.Error(1)
}

func (m *mockHookStore) LatestByHookNames(ctx context.Context, componentID string, hookNames []string) (map[string]*model.HookExecutionLog, error) {
	args := m.Called(ctx, componentID, hookNames)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(map[string]*model.HookExecutionLog), args.Error(1)
}

func (m *mockHookStore) ListByEnvironment(ctx context.Context, environmentID uint64, opts *hookexecution.ListOptions) ([]*model.HookExecutionLog, int64, error) {
	args := m.Called(ctx, environmentID, opts)
	var list []*model.HookExecutionLog
	if v := args.Get(0); v != nil {
		list = v.([]*model.HookExecutionLog)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockHookStore) ListByComponent(ctx context.Context, componentID string, opts *hookexecution.ListOptions) ([]*model.HookExecutionLog, int64, error) {
	args := m.Called(ctx, componentID, opts)
	var list []*model.HookExecutionLog
	if v := args.Get(0); v != nil {
		list = v.([]*model.HookExecutionLog)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

type mockInstanceStore struct {
	mock.Mock
}

func (m *mockInstanceStore) WithUpdateTransaction(
	_ context.Context,
	_ []uint64,
	callback func(componentstore.ComponentInstanceStore) error,
) error {
	return callback(&mockTransactionBoundStore{
		ComponentInstanceStore: m,
		base:                   m,
	})
}

type mockTransactionBoundStore struct {
	componentstore.ComponentInstanceStore
	base *mockInstanceStore
}

func (s *mockTransactionBoundStore) GetByComponentID(
	ctx context.Context,
	componentID string,
) (*model.ComponentInstance, error) {
	for _, expected := range s.base.ExpectedCalls {
		if expected.Method != "GetByComponentID" ||
			len(expected.Arguments) < 2 ||
			expected.Arguments[1] != componentID {
			continue
		}
		if expected.ReturnArguments.Get(0) == nil {
			return nil, expected.ReturnArguments.Error(1)
		}
		return expected.ReturnArguments.Get(0).(*model.ComponentInstance), expected.ReturnArguments.Error(1)
	}
	return s.base.GetByComponentID(ctx, componentID)
}

func (m *mockInstanceStore) Create(ctx context.Context, instance *model.ComponentInstance) error {
	args := m.Called(ctx, instance)
	return args.Error(0)
}

func (m *mockInstanceStore) Get(ctx context.Context, id uint64) (*model.ComponentInstance, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ComponentInstance), args.Error(1)
}

func (m *mockInstanceStore) GetByComponentID(
	ctx context.Context,
	componentID string,
) (*model.ComponentInstance, error) {
	args := m.Called(ctx, componentID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ComponentInstance), args.Error(1)
}

func (m *mockInstanceStore) Update(ctx context.Context, instance *model.ComponentInstance) error {
	args := m.Called(ctx, instance)
	return args.Error(0)
}

func (m *mockInstanceStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockInstanceStore) RestoreDeleted(ctx context.Context, instance *model.ComponentInstance) error {
	args := m.Called(ctx, instance)
	return args.Error(0)
}

func (m *mockInstanceStore) List(
	ctx context.Context,
	opts *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, opts)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockInstanceStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockInstanceStore) ListByEnvironment(
	ctx context.Context,
	envID uint64,
	opts *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, envID, opts)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockInstanceStore) ListSpaceScoped(
	ctx context.Context,
	spaceID string,
	opts *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockInstanceStore) ListByComponentIDs(
	ctx context.Context,
	componentIDs []string,
) ([]*model.ComponentInstance, error) {
	args := m.Called(ctx, componentIDs)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Error(1)
}

func (m *mockInstanceStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *mockInstanceStore) UpdateHealthStatus(
	ctx context.Context,
	id uint64,
	healthStatus, healthMessage string,
) error {
	args := m.Called(ctx, id, healthStatus, healthMessage)
	return args.Error(0)
}

func (m *mockInstanceStore) UpdateOutputValues(ctx context.Context, id uint64, outputValues model.JSON) error {
	args := m.Called(ctx, id, outputValues)
	return args.Error(0)
}

func (m *mockInstanceStore) UpdateMetadata(ctx context.Context, id uint64, metadata model.JSON) error {
	args := m.Called(ctx, id, metadata)
	return args.Error(0)
}

func (m *mockInstanceStore) UpdateDependencies(ctx context.Context, id uint64, dependencies model.JSON) error {
	args := m.Called(ctx, id, dependencies)
	return args.Error(0)
}

func (m *mockInstanceStore) AddSharedRef(ctx context.Context, id uint64, envID uint64) error {
	args := m.Called(ctx, id, envID)
	return args.Error(0)
}

func (m *mockInstanceStore) RemoveSharedRef(ctx context.Context, id uint64, envID uint64) error {
	args := m.Called(ctx, id, envID)
	return args.Error(0)
}

func (m *mockInstanceStore) Exists(ctx context.Context, componentID string) (bool, error) {
	args := m.Called(ctx, componentID)
	return args.Bool(0), args.Error(1)
}

func (m *mockInstanceStore) ExistsSpaceScopedName(ctx context.Context, spaceID, name string) (bool, error) {
	args := m.Called(ctx, spaceID, name)
	return args.Bool(0), args.Error(1)
}

func (m *mockInstanceStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	args := m.Called(ctx, spaceID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockInstanceStore) CountByEnvironment(ctx context.Context, envID uint64) (int64, error) {
	args := m.Called(ctx, envID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockInstanceStore) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	args := m.Called(ctx, templateID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockInstanceStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, status, opts)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockInstanceStore) ListByHealthStatus(
	ctx context.Context,
	healthStatus string,
	opts *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, healthStatus, opts)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockInstanceStore) BatchUpdateStatus(ctx context.Context, ids []uint64, status string) error {
	args := m.Called(ctx, ids, status)
	return args.Error(0)
}

func (m *mockInstanceStore) ListDerivedInstances(
	ctx context.Context,
	sourceComponentID string,
	opts *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, sourceComponentID, opts)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockInstanceStore) ListDerivableComponents(
	ctx context.Context,
	spaceID string,
	opts *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockInstanceStore) UpdateDerivation(ctx context.Context, id uint64, derivation model.JSON) error {
	args := m.Called(ctx, id, derivation)
	return args.Error(0)
}

func (m *mockInstanceStore) AddDerivedInstance(ctx context.Context, id uint64, derivedRef model.JSON) error {
	args := m.Called(ctx, id, derivedRef)
	return args.Error(0)
}

func (m *mockInstanceStore) RemoveDerivedInstance(ctx context.Context, id uint64, derivedComponentID string) error {
	args := m.Called(ctx, id, derivedComponentID)
	return args.Error(0)
}

func (m *mockInstanceStore) CountDerivedInstances(ctx context.Context, sourceComponentID string) (int64, error) {
	args := m.Called(ctx, sourceComponentID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockInstanceStore) GetByComponentRef(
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

func (m *mockInstanceStore) ListComponentRefsByEnvironment(ctx context.Context, envID uint64) ([]string, error) {
	args := m.Called(ctx, envID)
	var ss []string
	if v := args.Get(0); v != nil {
		ss = v.([]string)
	}
	return ss, args.Error(1)
}

func (m *mockInstanceStore) UpdateExternalInfo(ctx context.Context, id uint64, externalInfo model.JSON) error {
	args := m.Called(ctx, id, externalInfo)
	return args.Error(0)
}

func (m *mockInstanceStore) ListPendingChangesByEnvironment(
	ctx context.Context,
	envID uint64,
) ([]*model.ComponentInstance, error) {
	args := m.Called(ctx, envID)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Error(1)
}

func (m *mockInstanceStore) ListPendingChangesBySpace(
	ctx context.Context,
	spaceID string,
) ([]*model.ComponentInstance, error) {
	args := m.Called(ctx, spaceID)
	var list []*model.ComponentInstance
	if v := args.Get(0); v != nil {
		list = v.([]*model.ComponentInstance)
	}
	return list, args.Error(1)
}

func (m *mockInstanceStore) CountPendingChangesByEnvironment(ctx context.Context, envID uint64) (int64, error) {
	args := m.Called(ctx, envID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockInstanceStore) ClearPendingChanges(ctx context.Context, envID uint64, componentIDs []string) error {
	args := m.Called(ctx, envID, componentIDs)
	return args.Error(0)
}

func (m *mockInstanceStore) MarkForRemoval(ctx context.Context, id uint64, editedBy string) error {
	args := m.Called(ctx, id, editedBy)
	return args.Error(0)
}

func (m *mockInstanceStore) UpdateDesiredConfig(
	ctx context.Context,
	id uint64,
	desiredConfig model.JSON,
	changeType, editedBy string,
) error {
	args := m.Called(ctx, id, desiredConfig, changeType, editedBy)
	return args.Error(0)
}

func (m *mockInstanceStore) DeletePendingAddComponents(ctx context.Context, envID uint64, componentIDs []string) error {
	args := m.Called(ctx, envID, componentIDs)
	return args.Error(0)
}

type mockSpaceStore struct {
	mock.Mock
}

func (m *mockSpaceStore) Create(ctx context.Context, space *model.Space) error {
	args := m.Called(ctx, space)
	return args.Error(0)
}

func (m *mockSpaceStore) Get(ctx context.Context, id uint64) (*model.Space, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Space), args.Error(1)
}

func (m *mockSpaceStore) GetBySpaceID(ctx context.Context, spaceID string) (*model.Space, error) {
	args := m.Called(ctx, spaceID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Space), args.Error(1)
}

func (m *mockSpaceStore) GetByName(ctx context.Context, name string) (*model.Space, error) {
	args := m.Called(ctx, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Space), args.Error(1)
}

func (m *mockSpaceStore) GetByBkBizID(ctx context.Context, bkBizID int) (*model.Space, error) {
	args := m.Called(ctx, bkBizID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Space), args.Error(1)
}

func (m *mockSpaceStore) Update(ctx context.Context, space *model.Space) error {
	args := m.Called(ctx, space)
	return args.Error(0)
}

func (m *mockSpaceStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockSpaceStore) List(ctx context.Context, opts *spacestore.ListOptions) ([]*model.Space, int64, error) {
	args := m.Called(ctx, opts)
	var list []*model.Space
	if v := args.Get(0); v != nil {
		list = v.([]*model.Space)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockSpaceStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *mockSpaceStore) UpdateQuota(ctx context.Context, id uint64, maxEnvs, maxComps, maxMembers int) error {
	args := m.Called(ctx, id, maxEnvs, maxComps, maxMembers)
	return args.Error(0)
}

func (m *mockSpaceStore) UpdateStatistics(ctx context.Context, id uint64, envCount, compCount, memberCount int) error {
	args := m.Called(ctx, id, envCount, compCount, memberCount)
	return args.Error(0)
}

func (m *mockSpaceStore) IncrementEnvironmentCount(ctx context.Context, id uint64, delta int) error {
	args := m.Called(ctx, id, delta)
	return args.Error(0)
}

func (m *mockSpaceStore) IncrementComponentCount(ctx context.Context, id uint64, delta int) error {
	args := m.Called(ctx, id, delta)
	return args.Error(0)
}

func (m *mockSpaceStore) IncrementMemberCount(ctx context.Context, id uint64, delta int) error {
	args := m.Called(ctx, id, delta)
	return args.Error(0)
}

func (m *mockSpaceStore) Exists(ctx context.Context, name string) (bool, error) {
	args := m.Called(ctx, name)
	return args.Bool(0), args.Error(1)
}

func (m *mockSpaceStore) ListByOwner(
	ctx context.Context,
	owner string,
	opts *spacestore.ListOptions,
) ([]*model.Space, int64, error) {
	args := m.Called(ctx, owner, opts)
	var list []*model.Space
	if v := args.Get(0); v != nil {
		list = v.([]*model.Space)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockSpaceStore) DeleteBySpaceID(ctx context.Context, spaceID string) error {
	args := m.Called(ctx, spaceID)
	return args.Error(0)
}

func (m *mockSpaceStore) UpdateStatusBySpaceID(ctx context.Context, spaceID, status string) error {
	args := m.Called(ctx, spaceID, status)
	return args.Error(0)
}

func (m *mockSpaceStore) UpdateQuotaBySpaceID(
	ctx context.Context,
	spaceID string,
	maxEnvs, maxComps, maxMembers int,
) error {
	args := m.Called(ctx, spaceID, maxEnvs, maxComps, maxMembers)
	return args.Error(0)
}

func (m *mockSpaceStore) UpdateStatisticsBySpaceID(
	ctx context.Context,
	spaceID string,
	envCount, compCount, memberCount int,
) error {
	args := m.Called(ctx, spaceID, envCount, compCount, memberCount)
	return args.Error(0)
}

func (m *mockSpaceStore) IncrementEnvironmentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	args := m.Called(ctx, spaceID, delta)
	return args.Error(0)
}

func (m *mockSpaceStore) IncrementComponentCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	args := m.Called(ctx, spaceID, delta)
	return args.Error(0)
}

func (m *mockSpaceStore) IncrementMemberCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	args := m.Called(ctx, spaceID, delta)
	return args.Error(0)
}

type mockEnvStore struct {
	mock.Mock
	envstore.EnvironmentStore
}

func (m *mockEnvStore) Create(ctx context.Context, env *model.Environment) error {
	args := m.Called(ctx, env)
	return args.Error(0)
}

func (m *mockEnvStore) Get(ctx context.Context, id uint64) (*model.Environment, error) {
	args := m.Called(ctx, id)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Environment), args.Error(1)
}

func (m *mockEnvStore) GetByEnvironmentID(ctx context.Context, envID string) (*model.Environment, error) {
	args := m.Called(ctx, envID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Environment), args.Error(1)
}

func (m *mockEnvStore) GetBySpaceAndName(ctx context.Context, spaceID, name string) (*model.Environment, error) {
	args := m.Called(ctx, spaceID, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.Environment), args.Error(1)
}

func (m *mockEnvStore) Update(ctx context.Context, env *model.Environment) error {
	args := m.Called(ctx, env)
	return args.Error(0)
}

func (m *mockEnvStore) Delete(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockEnvStore) List(ctx context.Context, opts *envstore.ListOptions) ([]*model.Environment, int64, error) {
	args := m.Called(ctx, opts)
	var list []*model.Environment
	if v := args.Get(0); v != nil {
		list = v.([]*model.Environment)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockEnvStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *envstore.ListOptions,
) ([]*model.Environment, int64, error) {
	args := m.Called(ctx, spaceID, opts)
	var list []*model.Environment
	if v := args.Get(0); v != nil {
		list = v.([]*model.Environment)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockEnvStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	args := m.Called(ctx, id, status)
	return args.Error(0)
}

func (m *mockEnvStore) UpdateDeployInfo(ctx context.Context, id uint64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *mockEnvStore) UpdateComponentCount(ctx context.Context, id uint64, delta int) error {
	args := m.Called(ctx, id, delta)
	return args.Error(0)
}

func (m *mockEnvStore) Exists(ctx context.Context, spaceID, name string) (bool, error) {
	args := m.Called(ctx, spaceID, name)
	return args.Bool(0), args.Error(1)
}

func (m *mockEnvStore) ExistsByEnvID(ctx context.Context, envID string) (bool, error) {
	args := m.Called(ctx, envID)
	return args.Bool(0), args.Error(1)
}

func (m *mockEnvStore) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	args := m.Called(ctx, spaceID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockEnvStore) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	args := m.Called(ctx, templateID)
	return args.Get(0).(int64), args.Error(1)
}

func (m *mockEnvStore) ListByStatus(
	ctx context.Context,
	status string,
	opts *envstore.ListOptions,
) ([]*model.Environment, int64, error) {
	args := m.Called(ctx, status, opts)
	var list []*model.Environment
	if v := args.Get(0); v != nil {
		list = v.([]*model.Environment)
	}
	return list, args.Get(1).(int64), args.Error(2)
}

func (m *mockEnvStore) UpdateStatistics(ctx context.Context, id uint64, total, running, failed, healthScore int) error {
	args := m.Called(ctx, id, total, running, failed, healthScore)
	return args.Error(0)
}

func (m *mockEnvStore) UpdateDeployedBy(ctx context.Context, id uint64, deployedBy string) error {
	args := m.Called(ctx, id, deployedBy)
	return args.Error(0)
}

func (m *mockEnvStore) AcquireActiveTask(
	ctx context.Context,
	envID, expectedStatus, runningStatus string,
	task model.ActiveTask,
) (bool, error) {
	args := m.Called(ctx, envID, expectedStatus, runningStatus, task)
	return args.Bool(0), args.Error(1)
}

func (m *mockEnvStore) ReleaseActiveTask(
	ctx context.Context,
	envID, taskID, fallbackStatus string,
) error {
	args := m.Called(ctx, envID, taskID, fallbackStatus)
	return args.Error(0)
}

// fakeTaskClient is a lightweight taskpb.TaskServiceClient fake for DeploySpaceScopedComponent
// tests: it records CreateTask/StartTask calls without needing a real task-server.
type fakeTaskClient struct {
	createCalls    []*taskpb.CreateTaskRequest
	startCalls     []string
	nextTaskID     int
	createTaskErr  error
	startTaskErr   error
	createRespTask *taskpb.Task // when set, overrides the auto-generated Task in CreateTask response
	getTaskByID    map[string]*taskpb.Task
	getTaskErr     error
}

func (m *fakeTaskClient) CreateTask(
	ctx context.Context, in *taskpb.CreateTaskRequest, opts ...grpc.CallOption,
) (*taskpb.CreateTaskResponse, error) {
	if m.createTaskErr != nil {
		return nil, m.createTaskErr
	}
	m.createCalls = append(m.createCalls, in)
	if m.createRespTask != nil {
		return &taskpb.CreateTaskResponse{Task: m.createRespTask}, nil
	}
	m.nextTaskID++
	return &taskpb.CreateTaskResponse{
		Task: &taskpb.Task{TaskId: fmt.Sprintf("task-%d", m.nextTaskID), Name: in.Name, Status: "init"},
	}, nil
}

func (m *fakeTaskClient) StartTask(
	ctx context.Context, in *taskpb.StartTaskRequest, opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	if m.startTaskErr != nil {
		return nil, m.startTaskErr
	}
	m.startCalls = append(m.startCalls, in.TaskId)
	return &emptypb.Empty{}, nil
}

func (m *fakeTaskClient) GetTask(
	ctx context.Context, in *taskpb.GetTaskRequest, opts ...grpc.CallOption,
) (*taskpb.GetTaskResponse, error) {
	if m.getTaskErr != nil {
		return nil, m.getTaskErr
	}
	if m.getTaskByID != nil {
		if t, ok := m.getTaskByID[in.GetTaskId()]; ok {
			return &taskpb.GetTaskResponse{Task: t}, nil
		}
	}
	return &taskpb.GetTaskResponse{}, nil
}

func (m *fakeTaskClient) ListTasks(
	ctx context.Context, in *taskpb.ListTasksRequest, opts ...grpc.CallOption,
) (*taskpb.ListTasksResponse, error) {
	return &taskpb.ListTasksResponse{}, nil
}

func (m *fakeTaskClient) CancelTask(
	ctx context.Context, in *taskpb.CancelTaskRequest, opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

func (m *fakeTaskClient) PauseTask(
	ctx context.Context, in *taskpb.PauseTaskRequest, opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

func (m *fakeTaskClient) ResumeTask(
	ctx context.Context, in *taskpb.ResumeTaskRequest, opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

func (m *fakeTaskClient) RetryTask(
	ctx context.Context, in *taskpb.RetryTaskRequest, opts ...grpc.CallOption,
) (*taskpb.RetryTaskResponse, error) {
	return &taskpb.RetryTaskResponse{}, nil
}

func (m *fakeTaskClient) RollbackTask(
	ctx context.Context, in *taskpb.RollbackTaskRequest, opts ...grpc.CallOption,
) (*taskpb.RollbackTaskResponse, error) {
	return &taskpb.RollbackTaskResponse{}, nil
}
