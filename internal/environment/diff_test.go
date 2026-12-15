// Package environment provides package functionality.
package environment

import (
	"context"
	"fmt"
	"testing"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/space"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// ==================== Extended Mock for Draft Testing ====================

// mockComponentInstanceStoreWithDraft extends mockComponentInstanceStore with draft methods
type mockComponentInstanceStoreWithDraft struct {
	instances       map[string]*model.ComponentInstance
	pendingChanges  []*model.ComponentInstance
	deletedIDs      []uint64
	updatedInstance *model.ComponentInstance
}

func (m *mockComponentInstanceStoreWithDraft) RestoreDeleted(
	context.Context,
	*model.ComponentInstance,
) error {
	return nil
}

func newMockComponentInstanceStoreWithDraft() *mockComponentInstanceStoreWithDraft {
	return &mockComponentInstanceStoreWithDraft{
		instances:      make(map[string]*model.ComponentInstance),
		pendingChanges: make([]*model.ComponentInstance, 0),
		deletedIDs:     make([]uint64, 0),
	}
}

// Implement all base methods
func (m *mockComponentInstanceStoreWithDraft) Create(ctx context.Context, instance *model.ComponentInstance) error {
	m.instances[instance.ComponentID] = instance
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) Get(ctx context.Context, id uint64) (*model.ComponentInstance, error) {
	return nil, nil
}
func (m *mockComponentInstanceStoreWithDraft) GetByComponentID(
	ctx context.Context,
	componentID string,
) (*model.ComponentInstance, error) {
	if i, ok := m.instances[componentID]; ok {
		return i, nil
	}
	return nil, nil
}
func (m *mockComponentInstanceStoreWithDraft) Update(ctx context.Context, instance *model.ComponentInstance) error {
	m.instances[instance.ComponentID] = instance
	m.updatedInstance = instance
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) Delete(ctx context.Context, id uint64) error {
	m.deletedIDs = append(m.deletedIDs, id)
	for key, inst := range m.instances {
		if inst.ID == id {
			delete(m.instances, key)
			break
		}
	}
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) List(
	ctx context.Context,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) ListByEnvironment(
	ctx context.Context,
	envID uint64,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	var result []*model.ComponentInstance
	for _, inst := range m.instances {
		if inst.EnvironmentID != nil && *inst.EnvironmentID == envID {
			result = append(result, inst)
		}
	}
	return result, int64(len(result)), nil
}
func (m *mockComponentInstanceStoreWithDraft) ListSpaceScoped(
	ctx context.Context,
	spaceID string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) ListByComponentIDs(
	ctx context.Context,
	componentIDs []string,
) ([]*model.ComponentInstance, error) {
	idSet := make(map[string]bool, len(componentIDs))
	for _, id := range componentIDs {
		idSet[id] = true
	}
	var result []*model.ComponentInstance
	for _, inst := range m.instances {
		if idSet[inst.ComponentID] {
			result = append(result, inst)
		}
	}
	return result, nil
}
func (m *mockComponentInstanceStoreWithDraft) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) UpdateHealthStatus(
	ctx context.Context,
	id uint64,
	healthStatus,
	healthMessage string,
) error {
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) UpdateOutputValues(
	ctx context.Context,
	id uint64,
	outputValues model.JSON,
) error {
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) UpdateMetadata(
	ctx context.Context,
	id uint64,
	metadata model.JSON,
) error {
	for _, inst := range m.instances {
		if inst.ID == id {
			inst.Metadata = metadata
			return nil
		}
	}
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) UpdateDependencies(
	ctx context.Context,
	id uint64,
	dependencies model.JSON,
) error {
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) AddSharedRef(ctx context.Context, id uint64, envID uint64) error {
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) RemoveSharedRef(ctx context.Context, id uint64, envID uint64) error {
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) Exists(ctx context.Context, componentID string) (bool, error) {
	return false, nil
}
func (m *mockComponentInstanceStoreWithDraft) ExistsSpaceScopedName(ctx context.Context, spaceID, name string) (bool, error) {
	return false, nil
}
func (m *mockComponentInstanceStoreWithDraft) CountBySpace(ctx context.Context, spaceID string) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) CountByEnvironment(ctx context.Context, envID uint64) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) CountByTemplate(ctx context.Context, templateID string) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) ListByStatus(
	ctx context.Context,
	status string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) ListByHealthStatus(
	ctx context.Context,
	healthStatus string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) BatchUpdateStatus(
	ctx context.Context,
	ids []uint64,
	status string,
) error {
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) ListDerivedInstances(
	ctx context.Context,
	sourceComponentID string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) ListDerivableComponents(
	ctx context.Context,
	spaceID string,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) UpdateDerivation(
	ctx context.Context,
	id uint64,
	derivation model.JSON,
) error {
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) AddDerivedInstance(
	ctx context.Context,
	id uint64,
	derivedRef model.JSON,
) error {
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) RemoveDerivedInstance(
	ctx context.Context,
	id uint64,
	derivedComponentID string,
) error {
	return nil
}
func (m *mockComponentInstanceStoreWithDraft) CountDerivedInstances(
	ctx context.Context,
	sourceComponentID string,
) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStoreWithDraft) GetByComponentRef(
	ctx context.Context,
	envID uint64,
	componentRef string,
) (*model.ComponentInstance, error) {
	return nil, nil
}
func (m *mockComponentInstanceStoreWithDraft) ListComponentRefsByEnvironment(
	ctx context.Context,
	envID uint64,
) ([]string, error) {
	var refs []string
	for _, inst := range m.instances {
		if inst.EnvironmentID != nil && *inst.EnvironmentID == envID && inst.Name != "" {
			refs = append(refs, inst.Name)
		}
	}
	return refs, nil
}
func (m *mockComponentInstanceStoreWithDraft) UpdateExternalInfo(
	ctx context.Context,
	id uint64,
	externalInfo model.JSON,
) error {
	return nil
}

// Draft-specific methods
func (m *mockComponentInstanceStoreWithDraft) ListPendingChangesByEnvironment(
	ctx context.Context,
	envID uint64,
) ([]*model.ComponentInstance, error) {
	var result []*model.ComponentInstance
	for _, inst := range m.instances {
		if inst.EnvironmentID != nil && *inst.EnvironmentID == envID && inst.HasPendingChanges {
			result = append(result, inst)
		}
	}
	return result, nil
}

func (m *mockComponentInstanceStoreWithDraft) ListPendingChangesBySpace(
	ctx context.Context,
	spaceID string,
) ([]*model.ComponentInstance, error) {
	var result []*model.ComponentInstance
	for _, inst := range m.instances {
		if inst.SpaceID == spaceID && inst.HasPendingChanges {
			result = append(result, inst)
		}
	}
	return result, nil
}

func (m *mockComponentInstanceStoreWithDraft) CountPendingChangesByEnvironment(
	ctx context.Context,
	envID uint64,
) (int64, error) {
	count := int64(0)
	for _, inst := range m.instances {
		if inst.EnvironmentID != nil && *inst.EnvironmentID == envID && inst.HasPendingChanges {
			count++
		}
	}
	return count, nil
}

func (m *mockComponentInstanceStoreWithDraft) ClearPendingChanges(
	ctx context.Context,
	envID uint64,
	componentIDs []string,
) error {
	for _, inst := range m.instances {
		if inst.EnvironmentID != nil && *inst.EnvironmentID == envID {
			for _, id := range componentIDs {
				if inst.ComponentID == id {
					inst.ClearPendingChanges()
				}
			}
		}
	}
	return nil
}

func (m *mockComponentInstanceStoreWithDraft) MarkForRemoval(ctx context.Context, id uint64, editedBy string) error {
	for _, inst := range m.instances {
		if inst.ID == id {
			now := time.Now()
			inst.HasPendingChanges = true
			inst.PendingChangeType = model.PendingChangeTypeRemove
			inst.LastEditedAt = &now
			inst.LastEditedBy = editedBy
		}
	}
	return nil
}

func (m *mockComponentInstanceStoreWithDraft) UpdateDesiredConfig(
	ctx context.Context,
	id uint64,
	desiredConfig model.JSON,
	changeType,
	editedBy string,
) error {
	for _, inst := range m.instances {
		if inst.ID == id {
			now := time.Now()
			inst.DesiredConfig = desiredConfig
			inst.HasPendingChanges = true
			inst.PendingChangeType = changeType
			inst.LastEditedAt = &now
			inst.LastEditedBy = editedBy
		}
	}
	return nil
}

func (m *mockComponentInstanceStoreWithDraft) DeletePendingAddComponents(
	ctx context.Context,
	envID uint64,
	componentIDs []string,
) error {
	for _, id := range componentIDs {
		if inst, ok := m.instances[id]; ok {
			if inst.PendingChangeType == model.PendingChangeTypeAdd {
				delete(m.instances, id)
			}
		}
	}
	return nil
}

var _ componentStore.ComponentInstanceStore = (*mockComponentInstanceStoreWithDraft)(nil)

// ==================== computeConfigDiff Tests ====================

func TestComputeConfigDiff_BothNil(t *testing.T) {
	diff := computeConfigDiff(nil, nil)
	if diff != nil {
		t.Errorf("expected nil diff for both nil inputs, got %v", diff)
	}
}

func TestComputeConfigDiff_CurrentNil(t *testing.T) {
	desired := model.JSON(`{"port": 3306}`)
	diff := computeConfigDiff(nil, desired)

	if len(diff) != 1 {
		t.Errorf("expected 1 diff item, got %d", len(diff))
	}
	if diff[0].ChangeType != "added" {
		t.Errorf("expected 'added' change type, got %s", diff[0].ChangeType)
	}
}

func TestComputeConfigDiff_DesiredNil(t *testing.T) {
	current := model.JSON(`{"port": 3306}`)
	diff := computeConfigDiff(current, nil)

	if len(diff) != 1 {
		t.Errorf("expected 1 diff item, got %d", len(diff))
	}
	if diff[0].ChangeType != "removed" {
		t.Errorf("expected 'removed' change type, got %s", diff[0].ChangeType)
	}
}

func TestComputeConfigDiff_NoChange(t *testing.T) {
	config := model.JSON(`{"port": 3306, "host": "localhost"}`)
	diff := computeConfigDiff(config, config)

	if len(diff) != 0 {
		t.Errorf("expected 0 diff items for identical configs, got %d", len(diff))
	}
}

func TestComputeConfigDiff_FieldAdded(t *testing.T) {
	current := model.JSON(`{"port": 3306}`)
	desired := model.JSON(`{"port": 3306, "host": "localhost"}`)
	diff := computeConfigDiff(current, desired)

	if len(diff) != 1 {
		t.Errorf("expected 1 diff item, got %d", len(diff))
	}
	if diff[0].Field != "host" || diff[0].ChangeType != "added" {
		t.Errorf("expected host added, got field=%s, type=%s", diff[0].Field, diff[0].ChangeType)
	}
}

func TestComputeConfigDiff_FieldRemoved(t *testing.T) {
	current := model.JSON(`{"port": 3306, "host": "localhost"}`)
	desired := model.JSON(`{"port": 3306}`)
	diff := computeConfigDiff(current, desired)

	if len(diff) != 1 {
		t.Errorf("expected 1 diff item, got %d", len(diff))
	}
	if diff[0].Field != "host" || diff[0].ChangeType != "removed" {
		t.Errorf("expected host removed, got field=%s, type=%s", diff[0].Field, diff[0].ChangeType)
	}
}

func TestComputeConfigDiff_FieldModified(t *testing.T) {
	current := model.JSON(`{"port": 3306}`)
	desired := model.JSON(`{"port": 3307}`)
	diff := computeConfigDiff(current, desired)

	if len(diff) != 1 {
		t.Errorf("expected 1 diff item, got %d", len(diff))
	}
	if diff[0].Field != "port" || diff[0].ChangeType != "modified" {
		t.Errorf("expected port modified, got field=%s, type=%s", diff[0].Field, diff[0].ChangeType)
	}
}

func TestComputeConfigDiff_MultipleChanges(t *testing.T) {
	current := model.JSON(`{"port": 3306, "host": "localhost", "timeout": 30}`)
	desired := model.JSON(`{"port": 3307, "database": "test"}`)
	diff := computeConfigDiff(current, desired)

	// Should have: port modified, host removed, timeout removed, database added
	if len(diff) != 4 {
		t.Errorf("expected 4 diff items, got %d", len(diff))
	}

	changes := make(map[string]string)
	for _, d := range diff {
		changes[d.Field] = d.ChangeType
	}

	if changes["port"] != "modified" {
		t.Error("expected port to be modified")
	}
	if changes["host"] != "removed" {
		t.Error("expected host to be removed")
	}
	if changes["timeout"] != "removed" {
		t.Error("expected timeout to be removed")
	}
	if changes["database"] != "added" {
		t.Error("expected database to be added")
	}
}

// ==================== hasConfigChanged Tests ====================

func TestHasConfigChanged_BothNil(t *testing.T) {
	if hasConfigChanged(nil, nil) {
		t.Error("expected no change for both nil")
	}
}

func TestHasConfigChanged_CurrentNil(t *testing.T) {
	if !hasConfigChanged(nil, model.JSON(`{}`)) {
		t.Error("expected change when current is nil")
	}
}

func TestHasConfigChanged_DesiredNil(t *testing.T) {
	if !hasConfigChanged(model.JSON(`{}`), nil) {
		t.Error("expected change when desired is nil")
	}
}

func TestHasConfigChanged_Equal(t *testing.T) {
	config := model.JSON(`{"key": "value"}`)
	if hasConfigChanged(config, config) {
		t.Error("expected no change for equal configs")
	}
}

func TestHasConfigChanged_Different(t *testing.T) {
	current := model.JSON(`{"key": "value1"}`)
	desired := model.JSON(`{"key": "value2"}`)
	if !hasConfigChanged(current, desired) {
		t.Error("expected change for different configs")
	}
}

func TestHasConfigChanged_EquivalentJSON(t *testing.T) {
	current := model.JSON(`{"port":3306,"host":"db.example.com"}`)
	desired := model.JSON(`{"host":"db.example.com","port":3306}`)
	if hasConfigChanged(current, desired) {
		t.Error("expected no change for semantically equal json")
	}
}

// ==================== Mock Task Client ====================

// mockTaskClient implements taskpb.TaskServiceClient for testing.
type mockTaskClient struct {
	createCalls []*taskpb.CreateTaskRequest
	startCalls  []string // task IDs that were started
	nextTaskID  int
}

type startOrderSnapshot struct {
	taskID      string
	envStatus   string
	activeTasks model.ActiveTaskSlice
}

type orderAwareTaskClient struct {
	*mockTaskClient
	envStore     *mockEnvStore
	envID        string
	startRecords []startOrderSnapshot
}

func newMockTaskClient() *mockTaskClient {
	return &mockTaskClient{}
}

func newOrderAwareTaskClient(envStore *mockEnvStore, envID string) *orderAwareTaskClient {
	return &orderAwareTaskClient{
		mockTaskClient: newMockTaskClient(),
		envStore:       envStore,
		envID:          envID,
	}
}

func (m *mockTaskClient) CreateTask(
	ctx context.Context,
	in *taskpb.CreateTaskRequest,
	opts ...grpc.CallOption,
) (*taskpb.CreateTaskResponse, error) {
	m.createCalls = append(m.createCalls, in)
	m.nextTaskID++
	return &taskpb.CreateTaskResponse{
		Task: &taskpb.Task{
			TaskId: fmt.Sprintf("task-%d", m.nextTaskID),
			Name:   in.Name,
			Status: "init",
		},
	}, nil
}

func (m *mockTaskClient) StartTask(
	ctx context.Context,
	in *taskpb.StartTaskRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	m.startCalls = append(m.startCalls, in.TaskId)
	return &emptypb.Empty{}, nil
}

func (m *orderAwareTaskClient) StartTask(
	ctx context.Context,
	in *taskpb.StartTaskRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	if env := m.envStore.envs[m.envID]; env != nil {
		m.startRecords = append(m.startRecords, startOrderSnapshot{
			taskID:      in.TaskId,
			envStatus:   env.Status,
			activeTasks: cloneActiveTasks(env.ActiveTasks),
		})
	}
	return m.mockTaskClient.StartTask(ctx, in, opts...)
}

func cloneActiveTasks(tasks model.ActiveTaskSlice) model.ActiveTaskSlice {
	if len(tasks) == 0 {
		return nil
	}
	cloned := make(model.ActiveTaskSlice, len(tasks))
	copy(cloned, tasks)
	return cloned
}

func findCreateTaskRequestByResourceID(calls []*taskpb.CreateTaskRequest, resourceID string) *taskpb.CreateTaskRequest {
	for _, call := range calls {
		for _, step := range call.GetSteps() {
			if step.GetResourceId() == resourceID {
				return call
			}
		}
	}
	return nil
}

func findCreateTaskRequestWithVariable(calls []*taskpb.CreateTaskRequest, key string) *taskpb.CreateTaskRequest {
	for _, call := range calls {
		if call.GetVariables() == nil {
			continue
		}
		if _, ok := call.GetVariables().GetFields()[key]; ok {
			return call
		}
	}
	return nil
}

func (m *mockTaskClient) GetTask(
	ctx context.Context,
	in *taskpb.GetTaskRequest,
	opts ...grpc.CallOption,
) (*taskpb.GetTaskResponse, error) {
	return &taskpb.GetTaskResponse{}, nil
}

func (m *mockTaskClient) ListTasks(
	ctx context.Context,
	in *taskpb.ListTasksRequest,
	opts ...grpc.CallOption,
) (*taskpb.ListTasksResponse, error) {
	return &taskpb.ListTasksResponse{}, nil
}

func (m *mockTaskClient) CancelTask(
	ctx context.Context,
	in *taskpb.CancelTaskRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

func (m *mockTaskClient) PauseTask(
	ctx context.Context,
	in *taskpb.PauseTaskRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

func (m *mockTaskClient) ResumeTask(
	ctx context.Context,
	in *taskpb.ResumeTaskRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

func (m *mockTaskClient) RetryTask(
	ctx context.Context,
	in *taskpb.RetryTaskRequest,
	opts ...grpc.CallOption,
) (*taskpb.RetryTaskResponse, error) {
	return &taskpb.RetryTaskResponse{}, nil
}

func (m *mockTaskClient) RollbackTask(
	ctx context.Context,
	in *taskpb.RollbackTaskRequest,
	opts ...grpc.CallOption,
) (*taskpb.RollbackTaskResponse, error) {
	return &taskpb.RollbackTaskResponse{}, nil
}

// ==================== GetPendingChanges Tests ====================

func createTestServiceWithDraft(
	spaceStore space.SpaceStore,
	envStoreInstance envStore.EnvironmentStore,
	componentInstanceStore componentStore.ComponentInstanceStore,
	componentTemplateStore componentStore.ComponentTemplateStore,
) *Service {
	return NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInstance),
		WithComponentInstanceStore(componentInstanceStore),
		WithComponentTemplateStore(componentTemplateStore),
		WithDepValidator(depgraph.NewValidator()),
	)
}

func createTestServiceWithTaskClient(
	spaceStore space.SpaceStore,
	envStoreInstance envStore.EnvironmentStore,
	componentInstanceStore componentStore.ComponentInstanceStore,
	componentTemplateStore componentStore.ComponentTemplateStore,
	taskClient taskpb.TaskServiceClient,
) *Service {
	return NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInstance),
		WithComponentInstanceStore(componentInstanceStore),
		WithComponentTemplateStore(componentTemplateStore),
		WithDepValidator(depgraph.NewValidator()),
		WithTaskClient(taskClient),
	)
}

func TestGetPendingChanges_Success(t *testing.T) {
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
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	componentInstanceStore.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-1",
		EnvironmentID:     &envID,
		Name:              "mysql-main",
		DisplayName:       "MySQL",
		Category:          "database",
		InputConfig:       model.JSON(`{"port": 3306}`),
		DesiredConfig:     model.JSON(`{"port": 3307}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		LastEditedAt:      &now,
		LastEditedBy:      "user1",
	}

	svc := createTestServiceWithDraft(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
	)

	req := &pb.GetPendingChangesRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	}

	resp, err := svc.GetPendingChanges(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !resp.HasPendingChanges {
		t.Error("expected HasPendingChanges to be true")
	}
	if resp.PendingCount != 1 {
		t.Errorf("expected PendingCount=1, got %d", resp.PendingCount)
	}
	if len(resp.Changes) != 1 {
		t.Errorf("expected 1 change, got %d", len(resp.Changes))
	}

	change := resp.Changes[0]
	if change.ComponentId != "cmp-1" {
		t.Errorf("expected component_id=cmp-1, got %s", change.ComponentId)
	}
	if change.PendingChangeType != model.PendingChangeTypeConfigUpdate {
		t.Errorf("expected pending_change_type=%s, got %s", model.PendingChangeTypeConfigUpdate, change.PendingChangeType)
	}
	if len(change.Diff) == 0 {
		t.Error("expected diff to be populated")
	}
}

func TestGetPendingChanges_NoPendingChanges(t *testing.T) {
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
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	// No pending changes

	svc := createTestServiceWithDraft(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
	)

	req := &pb.GetPendingChangesRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	}

	resp, err := svc.GetPendingChanges(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.HasPendingChanges {
		t.Error("expected HasPendingChanges to be false")
	}
	if resp.PendingCount != 0 {
		t.Errorf("expected PendingCount=0, got %d", resp.PendingCount)
	}
}

func TestGetPendingChanges_SpaceNotFound(t *testing.T) {
	spaceStore := newMockSpaceStore()
	// No space added

	svc := createTestServiceWithDraft(
		spaceStore,
		newMockEnvStore(),
		newMockComponentInstanceStoreWithDraft(),
		newMockComponentTemplateStore(),
	)

	req := &pb.GetPendingChangesRequest{
		SpaceId:       "space-nonexistent",
		EnvironmentId: "env-456",
	}

	_, err := svc.GetPendingChanges(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for nonexistent space")
	}

	st, ok := status.FromError(err)
	if !ok {
		t.Fatalf("expected gRPC status error, got %v", err)
	}
	if st.Code() != codes.NotFound {
		t.Errorf("expected NotFound code, got %v", st.Code())
	}
}

// ==================== DiscardConfigDraft Tests ====================

func TestDiscardConfigDraft_SingleComponent(t *testing.T) {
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
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	componentInstanceStore.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-1",
		EnvironmentID:     &envID,
		Name:              "mysql-main",
		InputConfig:       model.JSON(`{"port": 3306}`),
		DesiredConfig:     model.JSON(`{"port": 3307}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		LastEditedAt:      &now,
		LastEditedBy:      "user1",
	}

	svc := createTestServiceWithDraft(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
	)

	req := &pb.DiscardConfigDraftRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		ComponentIds:  []string{"cmp-1"},
	}

	resp, err := svc.DiscardConfigDraft(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.DiscardedCount != 1 {
		t.Errorf("expected DiscardedCount=1, got %d", resp.DiscardedCount)
	}
	if len(resp.DiscardedComponentIds) != 1 || resp.DiscardedComponentIds[0] != "cmp-1" {
		t.Errorf("expected discarded component cmp-1, got %v", resp.DiscardedComponentIds)
	}

	// Verify the component's pending changes were cleared
	inst := componentInstanceStore.instances["cmp-1"]
	if inst.HasPendingChanges {
		t.Error("expected HasPendingChanges to be false after discard")
	}
}

func TestDiscardConfigDraft_PendingAdd(t *testing.T) {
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
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	componentInstanceStore.instances["cmp-new"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 2},
		ComponentID:       "cmp-new",
		EnvironmentID:     &envID,
		Name:              "redis-new",
		DesiredConfig:     model.JSON(`{"port": 6379}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		LastEditedAt:      &now,
		LastEditedBy:      "user1",
	}

	svc := createTestServiceWithDraft(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
	)

	req := &pb.DiscardConfigDraftRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		ComponentIds:  []string{"cmp-new"},
	}

	resp, err := svc.DiscardConfigDraft(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.DiscardedCount != 1 {
		t.Errorf("expected DiscardedCount=1, got %d", resp.DiscardedCount)
	}

	// Verify the pending add component was deleted
	if len(componentInstanceStore.deletedIDs) != 1 {
		t.Errorf("expected 1 deleted component, got %d", len(componentInstanceStore.deletedIDs))
	}
	if got := spaceStore.componentCountDeltaBySpace["space-123"]; got != -1 {
		t.Errorf("expected space component count delta -1, got %d", got)
	}
}

func TestDiscardConfigDraft_AllComponents(t *testing.T) {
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
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	componentInstanceStore.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-1",
		EnvironmentID:     &envID,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		LastEditedAt:      &now,
	}
	componentInstanceStore.instances["cmp-2"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 2},
		ComponentID:       "cmp-2",
		EnvironmentID:     &envID,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		LastEditedAt:      &now,
	}

	svc := createTestServiceWithDraft(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
	)

	// Empty ComponentIds means discard all
	req := &pb.DiscardConfigDraftRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
		ComponentIds:  []string{}, // Empty - discard all
	}

	resp, err := svc.DiscardConfigDraft(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.DiscardedCount != 2 {
		t.Errorf("expected DiscardedCount=2, got %d", resp.DiscardedCount)
	}
}

// ==================== PreviewDeploy Tests ====================

func TestPreviewDeploy_Success(t *testing.T) {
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
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	componentInstanceStore.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-1",
		EnvironmentID:     &envID,
		Name:              "mysql-main",
		DisplayName:       "MySQL Database",
		Category:          "database",
		InputConfig:       model.JSON(`{"port": 3306}`),
		DesiredConfig:     model.JSON(`{"port": 3307}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		LastEditedAt:      &now,
		LastEditedBy:      "user1",
	}

	svc := createTestServiceWithDraft(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
	)

	req := &pb.PreviewDeployRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	}

	resp, err := svc.PreviewDeploy(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(resp.Changes) != 1 {
		t.Errorf("expected 1 change, got %d", len(resp.Changes))
	}

	change := resp.Changes[0]
	if change.ComponentId != "cmp-1" {
		t.Errorf("expected component_id=cmp-1, got %s", change.ComponentId)
	}
	if change.Name != "mysql-main" {
		t.Errorf("expected name=mysql-main, got %s", change.Name)
	}
	if len(change.Diff) == 0 {
		t.Error("expected diff to be populated")
	}
}

// ==================== DeployEnvironment Tests ====================

func TestDeployEnvironment_CreatesDAGTask(t *testing.T) {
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
		Status:        model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	componentInstanceStore.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-1",
		EnvironmentID:     &envID,
		Name:              "mysql-main",
		InputConfig:       model.JSON(`{"port": 3306}`),
		DesiredConfig:     model.JSON(`{"port": 3307}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		LastEditedAt:      &now,
		LastEditedBy:      "user1",
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	req := &pb.DeployEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	}

	resp, err := svc.DeployEnvironment(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify DAG task was created (only DAG, no deletes)
	if resp.TaskId == "" {
		t.Error("expected task_id (DAG) to be set")
	}
	if resp.DeleteTaskId != "" {
		t.Error("expected delete_task_id to be empty when no deletes")
	}

	// Verify one CreateTask call (DAG task only)
	if len(taskClient.createCalls) != 1 {
		t.Fatalf("expected 1 CreateTask call, got %d", len(taskClient.createCalls))
	}

	dagReq := taskClient.createCalls[0]
	if len(dagReq.Steps) != 1 {
		t.Errorf("expected 1 step in DAG task, got %d", len(dagReq.Steps))
	}
	if dagReq.Steps[0].ResourceId != "cmp-1" {
		t.Errorf("expected step resource_id=cmp-1, got %s", dagReq.Steps[0].ResourceId)
	}
	if dagReq.Steps[0].ActionType != "component_instance" {
		t.Errorf("expected action_type=component_instance, got %s", dagReq.Steps[0].ActionType)
	}

	// One StartTask call to start the DAG task (no delete task, so DAG is started immediately)
	if len(taskClient.startCalls) != 1 {
		t.Errorf("expected 1 StartTask call (DAG), got %d", len(taskClient.startCalls))
	}
	if len(taskClient.startCalls) > 0 && taskClient.startCalls[0] != resp.TaskId {
		t.Errorf("expected StartTask called with DAG task_id=%s, got %s", resp.TaskId, taskClient.startCalls[0])
	}

	// Verify environment status updated to deploying
	env := envStoreInstance.envs["env-456"]
	if env.Status != model.StatusDeploying {
		t.Errorf("expected env status=deploying, got %s", env.Status)
	}
	if len(env.ActiveTasks) != 1 {
		t.Errorf("expected 1 active task, got %d", len(env.ActiveTasks))
	}
	if len(env.ActiveTasks) > 0 && env.ActiveTasks[0].TaskType != model.TaskTypeSync {
		t.Errorf("expected task type=sync, got %s", env.ActiveTasks[0].TaskType)
	}
}

func TestDeployEnvironment_InjectsBcsProjectCodeIntoTaskVars(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID:  "env-456",
		SpaceID:        "space-123",
		Name:           "test-env",
		Status:         model.StatusUndeployed,
		BcsProjectCode: "alpha",
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	componentInstanceStore.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-1",
		EnvironmentID:     &envID,
		Name:              "mysql-main",
		InputConfig:       model.JSON(`{"port": 3306}`),
		DesiredConfig:     model.JSON(`{"port": 3307}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		LastEditedAt:      &now,
		LastEditedBy:      "user1",
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	_, err := svc.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(taskClient.createCalls) != 1 {
		t.Fatalf("expected 1 CreateTask call, got %d", len(taskClient.createCalls))
	}

	got, ok := taskClient.createCalls[0].GetVariables().GetFields()["bcs_project_code"]
	if !ok {
		t.Fatal("expected CreateTask vars to contain bcs_project_code")
	}
	if got.GetStringValue() != "alpha" {
		t.Errorf("expected bcs_project_code=alpha, got %s", got.GetStringValue())
	}
}

func TestDeployEnvironment_OmitsBcsProjectCodeWhenEmpty(t *testing.T) {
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
		Status:        model.StatusUndeployed,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	componentInstanceStore.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-1",
		EnvironmentID:     &envID,
		Name:              "mysql-main",
		InputConfig:       model.JSON(`{"port": 3306}`),
		DesiredConfig:     model.JSON(`{"port": 3307}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		LastEditedAt:      &now,
		LastEditedBy:      "user1",
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	_, err := svc.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(taskClient.createCalls) != 1 {
		t.Fatalf("expected 1 CreateTask call, got %d", len(taskClient.createCalls))
	}

	if _, ok := taskClient.createCalls[0].GetVariables().GetFields()["bcs_project_code"]; ok {
		t.Error("expected CreateTask vars not to contain bcs_project_code when env.BcsProjectCode is empty")
	}
}

func TestDeployEnvironment_CreatesDeleteAndDAGTasks(t *testing.T) {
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
		Status:        model.StatusOutOfSync,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	// A component to delete (InputConfig set to simulate a successfully deployed component)
	componentInstanceStore.instances["cmp-delete"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 3},
		ComponentID:       "cmp-delete",
		EnvironmentID:     &envID,
		Name:              "to-delete",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		InputConfig:       model.JSON(`{"host":"redis.example.com","port":6379}`),
		LastEditedAt:      &now,
	}
	// An unchanged component (part of DAG)
	componentInstanceStore.instances["cmp-unchanged"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 4},
		ComponentID:       "cmp-unchanged",
		EnvironmentID:     &envID,
		Name:              "mysql-main",
		InputConfig:       model.JSON(`{"port": 3306}`),
		HasPendingChanges: false,
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	req := &pb.DeployEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	}

	resp, err := svc.DeployEnvironment(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify both task IDs are returned
	if resp.DeleteTaskId == "" {
		t.Error("expected delete_task_id to be set")
	}
	if resp.TaskId == "" {
		t.Error("expected task_id (DAG) to be set")
	}

	// Verify two CreateTask calls (delete + DAG)
	if len(taskClient.createCalls) != 2 {
		t.Fatalf("expected 2 CreateTask calls, got %d", len(taskClient.createCalls))
	}

	deleteReq := findCreateTaskRequestByResourceID(taskClient.createCalls, "cmp-delete")
	if deleteReq == nil {
		t.Fatal("expected delete task request for cmp-delete")
	} else {
		if len(deleteReq.Steps) != 1 {
			t.Errorf("expected 1 step in delete task, got %d", len(deleteReq.Steps))
		}
		if deleteReq.Steps[0].ResourceId != "cmp-delete" {
			t.Errorf("expected delete step resource_id=cmp-delete, got %s", deleteReq.Steps[0].ResourceId)
		}
	}

	dagReq := findCreateTaskRequestByResourceID(taskClient.createCalls, "cmp-unchanged")
	if dagReq == nil {
		t.Fatal("expected DAG task request for cmp-unchanged")
	} else {
		if len(dagReq.Steps) != 1 {
			t.Errorf("expected 1 step in DAG task, got %d", len(dagReq.Steps))
		}
		if dagReq.Steps[0].ResourceId != "cmp-unchanged" {
			t.Errorf("expected DAG step resource_id=cmp-unchanged, got %s", dagReq.Steps[0].ResourceId)
		}
	}

	// Verify delete task was started
	if len(taskClient.startCalls) != 1 {
		t.Fatalf("expected 1 StartTask call, got %d", len(taskClient.startCalls))
	}
	if taskClient.startCalls[0] != resp.DeleteTaskId {
		t.Errorf("expected StartTask called with delete_task_id=%s, got %s", resp.DeleteTaskId, taskClient.startCalls[0])
	}

	// Verify environment status and active task IDs
	env := envStoreInstance.envs["env-456"]
	if env.Status != model.StatusDeploying {
		t.Errorf("expected env status=deploying, got %s", env.Status)
	}
	if len(env.ActiveTasks) != 1 {
		t.Errorf("expected 1 active task, got %d", len(env.ActiveTasks))
	}
	if len(env.ActiveTasks) > 0 {
		if env.ActiveTasks[0].TaskType != model.TaskTypeDelete {
			t.Errorf("expected active task type=delete, got %s", env.ActiveTasks[0].TaskType)
		}
		if env.ActiveTasks[0].TaskID != resp.DeleteTaskId {
			t.Errorf("expected active task id=%s, got %s", resp.DeleteTaskId, env.ActiveTasks[0].TaskID)
		}
	}
	if deleteReq.GetVariables().GetFields()["next_sync_task_id"].GetStringValue() != resp.TaskId {
		t.Errorf(
			"expected delete task next_sync_task_id=%s, got %s",
			resp.TaskId,
			deleteReq.GetVariables().GetFields()["next_sync_task_id"].GetStringValue(),
		)
	}
}

func TestDeployEnvironment_DeleteTaskIncludesRenderDependencies(t *testing.T) {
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
		Status:        model.StatusOutOfSync,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	componentInstanceStore.instances["cmp-cluster"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-cluster",
		EnvironmentID:     &envID,
		Name:              "cluster-main",
		InputConfig:       model.JSON(`{"cluster_id":"BCS-K8S-00001"}`),
		OutputValues:      model.JSON(`{"cluster_id":"BCS-K8S-00001"}`),
		HasPendingChanges: false,
		LastEditedAt:      &now,
	}
	componentInstanceStore.instances["cmp-namespace"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 2},
		ComponentID:       "cmp-namespace",
		EnvironmentID:     &envID,
		Name:              "namespace-main",
		InputConfig:       model.JSON(`{"name":"default"}`),
		OutputValues:      model.JSON(`{"name":"default"}`),
		HasPendingChanges: false,
		Dependencies:      model.JSON(`[{"component_id":"cmp-cluster","component_ref":"cluster","is_required":true}]`),
		LastEditedAt:      &now,
	}
	componentInstanceStore.instances["cmp-deployment"] = &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 3},
		ComponentID:   "cmp-deployment",
		EnvironmentID: &envID,
		Name:          "deployment-main",
		InputConfig: model.JSON(
			`{"cluster_id":"{{ .cluster.cluster_id }}","namespace":"{{ .namespace.name }}","name":"nginx","image":"nginx"}`,
		),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		Dependencies:      model.JSON(`[{"component_id":"cmp-namespace","component_ref":"namespace","is_required":true}]`),
		LastEditedAt:      &now,
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	resp, err := svc.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.DeleteTaskId == "" {
		t.Fatal("expected delete_task_id to be set")
	}
	if len(taskClient.createCalls) < 1 {
		t.Fatal("expected delete task to be created")
	}

	deleteReq := findCreateTaskRequestByResourceID(taskClient.createCalls, "cmp-deployment")
	if deleteReq == nil {
		t.Fatal("expected delete task request for cmp-deployment")
	} else {
		if len(deleteReq.Steps) != 3 {
			t.Fatalf(
				"expected delete task to include delete target plus render dependencies, got %d step(s)",
				len(deleteReq.Steps),
			)
		}
	}

	stepIDs := make(map[string]bool, len(deleteReq.Steps))
	for _, step := range deleteReq.Steps {
		stepIDs[step.ResourceId] = true
	}
	if !stepIDs["cmp-deployment"] {
		t.Error("expected delete task to include deployment delete step")
	}
	if !stepIDs["cmp-namespace"] {
		t.Error("expected delete task to include namespace dependency step")
	}
	if !stepIDs["cmp-cluster"] {
		t.Error("expected delete task to include cluster dependency step")
	}
}

func TestDeployEnvironment_PrunesUndeployedPendingRemoveBeforeTaskCreation(t *testing.T) {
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
		Status:        model.StatusOutOfSync,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()

	// 无效待删除实例：未部署且无配置，应在 Deploy 前直接清理
	componentInstanceStore.instances["cmp-stale-remove"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 11},
		ComponentID:       "cmp-stale-remove",
		EnvironmentID:     &envID,
		Name:              "old-cluster",
		Status:            model.StatusUndeployed,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		LastEditedAt:      &now,
	}

	// 正常待部署实例
	componentInstanceStore.instances["cmp-add"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 12},
		ComponentID:       "cmp-add",
		EnvironmentID:     &envID,
		Name:              "cluster",
		Status:            model.StatusUndeployed,
		DesiredConfig:     model.JSON(`{"cluster_id":"BCS-K8S-00001"}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		LastEditedAt:      &now,
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	resp, err := svc.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(componentInstanceStore.deletedIDs) != 1 {
		t.Fatalf("expected 1 stale component to be pruned, got %d", len(componentInstanceStore.deletedIDs))
	}
	if componentInstanceStore.deletedIDs[0] != 11 {
		t.Errorf("expected pruned component id=11, got %d", componentInstanceStore.deletedIDs[0])
	}
	if got := spaceStore.componentCountDeltaBySpace["space-123"]; got != -1 {
		t.Errorf("expected space component count delta -1, got %d", got)
	}

	if resp.DeleteTaskId != "" {
		t.Errorf("expected no delete task after pruning stale removes, got %s", resp.DeleteTaskId)
	}

	if len(taskClient.createCalls) != 1 {
		t.Fatalf("expected only 1 DAG task creation, got %d", len(taskClient.createCalls))
	}
	if len(taskClient.createCalls[0].Steps) != 1 {
		t.Fatalf("expected 1 DAG step, got %d", len(taskClient.createCalls[0].Steps))
	}
	if taskClient.createCalls[0].Steps[0].ResourceId != "cmp-add" {
		t.Errorf("expected DAG step resource_id=cmp-add, got %s", taskClient.createCalls[0].Steps[0].ResourceId)
	}
}

func TestDeployEnvironment_PrunesFailedPendingRemove(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{SpaceID: "space-123", Name: "test-space"}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusOutOfSync,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()

	// 初次部署失败的组件：Status=failed，InputConfig 和 OutputValues 均为空
	componentInstanceStore.instances["cmp-failed-remove"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 20},
		ComponentID:       "cmp-failed-remove",
		EnvironmentID:     &envID,
		Name:              "mysql-failed",
		Status:            model.StatusFailed,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		LastEditedAt:      &now,
	}
	// 正常待部署实例
	componentInstanceStore.instances["cmp-add"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 21},
		ComponentID:       "cmp-add",
		EnvironmentID:     &envID,
		Name:              "redis-new",
		Status:            model.StatusUndeployed,
		DesiredConfig:     model.JSON(`{"host":"redis.example.com"}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		LastEditedAt:      &now,
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, componentInstanceStore,
		newMockComponentTemplateStore(), taskClient,
	)

	resp, err := svc.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 失败组件应被 prune（从 DB 删除）
	if len(componentInstanceStore.deletedIDs) != 1 {
		t.Fatalf("expected 1 failed component to be pruned, got %d", len(componentInstanceStore.deletedIDs))
	}
	if componentInstanceStore.deletedIDs[0] != 20 {
		t.Errorf("expected pruned component id=20, got %d", componentInstanceStore.deletedIDs[0])
	}
	if got := spaceStore.componentCountDeltaBySpace["space-123"]; got != -1 {
		t.Errorf("expected space component count delta -1, got %d", got)
	}

	// 不应创建 delete task
	if resp.DeleteTaskId != "" {
		t.Errorf("expected no delete task after pruning failed component, got %s", resp.DeleteTaskId)
	}

	// 只应创建一个 DAG task（包含 cmp-add）
	if len(taskClient.createCalls) != 1 {
		t.Fatalf("expected 1 DAG task creation, got %d", len(taskClient.createCalls))
	}
	if taskClient.createCalls[0].Steps[0].ResourceId != "cmp-add" {
		t.Errorf("expected DAG step resource_id=cmp-add, got %s", taskClient.createCalls[0].Steps[0].ResourceId)
	}
}

func TestDeployEnvironment_KeepsDeleteWhenOutputExists(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{SpaceID: "space-123", Name: "test-space"}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID: "env-456",
		SpaceID:       "space-123",
		Name:          "test-env",
		Status:        model.StatusOutOfSync,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()

	// 部署失败但已有 OutputValues（外部系统可能已创建资源）：不应 prune，应下发 delete
	componentInstanceStore.instances["cmp-partial"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 30},
		ComponentID:       "cmp-partial",
		EnvironmentID:     &envID,
		Name:              "mysql-partial",
		Status:            model.StatusFailed,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		OutputValues:      model.JSON(`{"resource_id":"db-instance-001"}`),
		LastEditedAt:      &now,
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore, envStoreInstance, componentInstanceStore,
		newMockComponentTemplateStore(), taskClient,
	)

	resp, err := svc.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 不应 prune（有 OutputValues 意味着可能有外部资源）
	if len(componentInstanceStore.deletedIDs) != 0 {
		t.Errorf("expected 0 pruned components, got %d", len(componentInstanceStore.deletedIDs))
	}

	// 应创建 delete task
	if resp.DeleteTaskId == "" {
		t.Error("expected delete task to be created for component with OutputValues")
	}
}

func TestDeployEnvironment_IncludesUnchangedInDAG(t *testing.T) {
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
		Status:        model.StatusOutOfSync,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	// A pending add component
	componentInstanceStore.instances["cmp-new"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-new",
		EnvironmentID:     &envID,
		Name:              "redis-cache",
		DesiredConfig:     model.JSON(`{"port": 6379}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		LastEditedAt:      &now,
	}
	// An unchanged component
	componentInstanceStore.instances["cmp-stable"] = &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 2},
		ComponentID:   "cmp-stable",
		EnvironmentID: &envID,
		Name:          "mysql-main",
		InputConfig:   model.JSON(`{"port": 3306}`),
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	req := &pb.DeployEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	}

	resp, err := svc.DeployEnvironment(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Only DAG task, no delete task
	if resp.DeleteTaskId != "" {
		t.Error("expected no delete_task_id")
	}
	if resp.TaskId == "" {
		t.Error("expected task_id (DAG) to be set")
	}

	// Verify one CreateTask call with 2 steps (add + unchanged)
	if len(taskClient.createCalls) != 1 {
		t.Fatalf("expected 1 CreateTask call, got %d", len(taskClient.createCalls))
	}

	dagReq := taskClient.createCalls[0]
	if len(dagReq.Steps) != 2 {
		t.Errorf("expected 2 steps in DAG task (add + unchanged), got %d", len(dagReq.Steps))
	}

	// Verify both component IDs are present in steps
	stepIDs := make(map[string]bool)
	for _, step := range dagReq.Steps {
		stepIDs[step.ResourceId] = true
	}
	if !stepIDs["cmp-new"] {
		t.Error("expected cmp-new in DAG task steps")
	}
	if !stepIDs["cmp-stable"] {
		t.Error("expected cmp-stable (unchanged) in DAG task steps")
	}

	// No delete task, so DAG task must be started immediately
	if len(taskClient.startCalls) != 1 {
		t.Errorf("expected 1 StartTask call (DAG), got %d", len(taskClient.startCalls))
	}
	if len(taskClient.startCalls) > 0 && taskClient.startCalls[0] != resp.TaskId {
		t.Errorf("expected StartTask called with DAG task_id=%s, got %s", resp.TaskId, taskClient.startCalls[0])
	}
}

func TestDeployEnvironment_UpdatesEnvironmentBeforeStartingDeleteTask(t *testing.T) {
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
		Status:        model.StatusOutOfSync,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	now := time.Now()
	componentInstanceStore.instances["cmp-delete"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-delete",
		EnvironmentID:     &envID,
		Name:              "mysql-main",
		Status:            model.StatusRunning,
		InputConfig:       model.JSON(`{"port":3306}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		LastEditedAt:      &now,
	}

	taskClient := newOrderAwareTaskClient(envStoreInstance, "env-456")
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	_, err := svc.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(taskClient.startRecords) != 1 {
		t.Fatalf("expected 1 StartTask snapshot, got %d", len(taskClient.startRecords))
	}

	record := taskClient.startRecords[0]
	if record.envStatus != model.StatusDeploying {
		t.Fatalf("expected env status to be deploying before StartTask, got %s", record.envStatus)
	}
	if len(record.activeTasks) != 1 {
		t.Fatalf("expected 1 active task before StartTask, got %d", len(record.activeTasks))
	}
	if record.activeTasks[0].TaskType != model.TaskTypeDelete {
		t.Fatalf("expected delete task to be persisted before StartTask, got %s", record.activeTasks[0].TaskType)
	}
	if record.activeTasks[0].TaskID != record.taskID {
		t.Fatalf("expected active delete task ID %s, got %s", record.taskID, record.activeTasks[0].TaskID)
	}
}

func TestRestartEnvironment_UpdatesEnvironmentBeforeStartingDeleteTask(t *testing.T) {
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
		Status:        model.StatusRunning,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	componentInstanceStore.instances["cmp-running"] = &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 1},
		ComponentID:   "cmp-running",
		EnvironmentID: &envID,
		Name:          "mysql-main",
		Status:        model.StatusRunning,
		InputConfig:   model.JSON(`{"port":3306}`),
	}

	taskClient := newOrderAwareTaskClient(envStoreInstance, "env-456")
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	_, err := svc.RestartEnvironment(context.Background(), &pb.RestartEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(taskClient.startRecords) != 1 {
		t.Fatalf("expected 1 StartTask snapshot, got %d", len(taskClient.startRecords))
	}

	record := taskClient.startRecords[0]
	if record.envStatus != model.StatusDeploying {
		t.Fatalf("expected env status to be deploying before StartTask, got %s", record.envStatus)
	}
	if len(record.activeTasks) != 1 {
		t.Fatalf("expected 1 active task before StartTask, got %d", len(record.activeTasks))
	}
	if record.activeTasks[0].TaskType != model.TaskTypeRebuildDelete {
		t.Fatalf("expected active task to be rebuild_delete, got %s", record.activeTasks[0].TaskType)
	}
	if record.activeTasks[0].TaskID != record.taskID {
		t.Fatalf("expected rebuild_delete task ID %s, got %s", record.taskID, record.activeTasks[0].TaskID)
	}
	deleteReq := findCreateTaskRequestWithVariable(taskClient.createCalls, "next_sync_task_id")
	if deleteReq == nil {
		t.Fatalf("expected rebuild delete task to include next_sync_task_id")
	} else {
		if deleteReq.GetVariables().GetFields()["next_sync_task_id"].GetStringValue() != "task-1" {
			t.Fatalf("expected rebuild delete task to reference next sync task id task-1")
		}
	}
}

func TestRestartEnvironment_InjectsBcsProjectCodeIntoSyncTaskVars(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID:  "env-456",
		SpaceID:        "space-123",
		Name:           "test-env",
		Status:         model.StatusRunning,
		BcsProjectCode: "alpha",
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	componentInstanceStore.instances["cmp-running"] = &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 1},
		ComponentID:   "cmp-running",
		EnvironmentID: &envID,
		Name:          "mysql-main",
		Status:        model.StatusRunning,
		InputConfig:   model.JSON(`{"port":3306}`),
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	_, err := svc.RestartEnvironment(context.Background(), &pb.RestartEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var syncReq *taskpb.CreateTaskRequest
	for _, call := range taskClient.createCalls {
		if _, hasNext := call.GetVariables().GetFields()["next_sync_task_id"]; !hasNext {
			syncReq = call
			break
		}
	}
	if syncReq == nil {
		t.Fatal("expected a sync CreateTask without next_sync_task_id")
	}

	got, ok := syncReq.GetVariables().GetFields()["bcs_project_code"]
	if !ok {
		t.Fatal("expected sync task vars to contain bcs_project_code")
	}
	if got.GetStringValue() != "alpha" {
		t.Errorf("expected bcs_project_code=alpha, got %s", got.GetStringValue())
	}
}

func TestStopEnvironment_UpdatesEnvironmentBeforeStartingDeleteTask(t *testing.T) {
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
		Status:        model.StatusRunning,
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	componentInstanceStore.instances["cmp-running"] = &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 1},
		ComponentID:   "cmp-running",
		EnvironmentID: &envID,
		Name:          "redis-cache",
		Status:        model.StatusRunning,
		InputConfig:   model.JSON(`{"port":6379}`),
	}

	taskClient := newOrderAwareTaskClient(envStoreInstance, "env-456")
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	_, err := svc.StopEnvironment(context.Background(), &pb.StopEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(taskClient.startRecords) != 1 {
		t.Fatalf("expected 1 StartTask snapshot, got %d", len(taskClient.startRecords))
	}

	record := taskClient.startRecords[0]
	if record.envStatus != model.StatusStopping {
		t.Fatalf("expected env status to be stopping before StartTask, got %s", record.envStatus)
	}
	if len(record.activeTasks) != 1 {
		t.Fatalf("expected 1 active task before StartTask, got %d", len(record.activeTasks))
	}
	if record.activeTasks[0].TaskType != model.TaskTypeDelete {
		t.Fatalf("expected delete task to be persisted before StartTask, got %s", record.activeTasks[0].TaskType)
	}
	if record.activeTasks[0].TaskID != record.taskID {
		t.Fatalf("expected active delete task ID %s, got %s", record.taskID, record.activeTasks[0].TaskID)
	}
}

func TestStopEnvironment_InjectsBcsProjectCode(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-123"] = &model.Space{
		SpaceID: "space-123",
		Name:    "test-space",
	}

	envID := uint64(1)
	envStoreInstance := newMockEnvStore()
	envStoreInstance.envs["env-456"] = &model.Environment{
		EnvironmentID:  "env-456",
		SpaceID:        "space-123",
		Name:           "test-env",
		Status:         model.StatusRunning,
		BcsProjectCode: "alpha",
	}
	envStoreInstance.envs["env-456"].ID = envID

	componentInstanceStore := newMockComponentInstanceStoreWithDraft()
	componentInstanceStore.instances["cmp-running"] = &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 1},
		ComponentID:   "cmp-running",
		EnvironmentID: &envID,
		Name:          "redis-cache",
		Status:        model.StatusRunning,
		InputConfig:   model.JSON(`{"port":6379}`),
	}

	taskClient := newMockTaskClient()
	svc := createTestServiceWithTaskClient(
		spaceStore,
		envStoreInstance,
		componentInstanceStore,
		newMockComponentTemplateStore(),
		taskClient,
	)

	_, err := svc.StopEnvironment(context.Background(), &pb.StopEnvironmentRequest{
		SpaceId:       "space-123",
		EnvironmentId: "env-456",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(taskClient.createCalls) == 0 {
		t.Fatal("expected at least 1 CreateTask call")
	}
	for i, call := range taskClient.createCalls {
		got, ok := call.GetVariables().GetFields()["bcs_project_code"]
		if !ok {
			t.Errorf("createCalls[%d] missing bcs_project_code", i)
			continue
		}
		if got.GetStringValue() != "alpha" {
			t.Errorf("createCalls[%d] bcs_project_code=%s, want alpha", i, got.GetStringValue())
		}
	}
}

// ==================== formatValue Tests ====================

func TestFormatValue_Nil(t *testing.T) {
	result := formatValue(nil)
	if result != "" {
		t.Errorf("expected empty string for nil, got %s", result)
	}
}

func TestFormatValue_String(t *testing.T) {
	result := formatValue("hello")
	if result != "hello" {
		t.Errorf("expected 'hello', got %s", result)
	}
}

func TestFormatValue_Number(t *testing.T) {
	result := formatValue(3.14)
	// JSON marshaling of float
	if result != "3.14" {
		t.Errorf("expected '3.14', got %s", result)
	}
}

func TestFormatValue_Map(t *testing.T) {
	result := formatValue(map[string]interface{}{"key": "value"})
	if result != `{"key":"value"}` {
		t.Errorf("expected '{\"key\":\"value\"}', got %s", result)
	}
}
