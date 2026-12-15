// Package task provides package functionality.
package task

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/internal/task/action"
	"github.com/Tencent/bk-env-governance/internal/task/callback"
	"github.com/Tencent/bk-env-governance/internal/task/callback/componentinstance"
	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

// Integration test shared FastFlow (same process singleton as e2e).
var (
	sharedIntegrationFFManager *taskservice.FastFlowManager
	sharedIntegrationOnce      sync.Once
	sharedIntegrationLogger    *zap.Logger
	sharedIntegrationInitErr   error
)

// getDatabaseDSN returns DATABASE_DSN from env; if empty, skips the test.
func getDatabaseDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		t.Skip("DATABASE_DSN not set, skipping integration test")
	}
	return dsn
}

// setupIntegrationService creates a Service with real FastFlow (MySQL). Uses shared manager.
// Skip if DATABASE_DSN is not set.
func setupIntegrationService(
	t *testing.T,
	pluginClient plugin.Client,
	componentStore *mockComponentInstanceStore,
) (*Service, func()) {
	t.Helper()
	getDatabaseDSN(t) // skip if DATABASE_DSN not set

	sharedIntegrationOnce.Do(func() {
		sharedIntegrationLogger, sharedIntegrationInitErr = zap.NewDevelopment()
		if sharedIntegrationInitErr != nil {
			return
		}
		sharedIntegrationFFManager, sharedIntegrationInitErr = taskservice.NewFastFlowManager(&taskservice.FastFlowConfig{
			DatabaseDSN:   os.Getenv("DATABASE_DSN"),
			ServerName:    fmt.Sprintf("int-%d", time.Now().UnixNano()%100000000),
			Logger:        sharedIntegrationLogger,
			OnWorkflowEnd: callback.NewWorkflowEndDispatcher(sharedIntegrationLogger, nil, nil, nil, nil),
		})
	})
	require.NoError(t, sharedIntegrationInitErr, "Failed to create FastFlowManager")

	require.NoError(t, action.RegisterActions(pluginClient, componentStore, nil, nil, nil, nil))

	svc := NewService(
		WithLogger(sharedIntegrationLogger),
		WithFastFlowManager(sharedIntegrationFFManager),
		WithDatabaseDSN(os.Getenv("DATABASE_DSN")),
		WithPluginClient(pluginClient),
		WithComponentStore(componentStore),
	)
	require.NotNil(t, svc)
	return svc, func() {}
}

// TestOnWorkflowEnd_ComponentInstanceCallbackRuns verifies that the component_instance
// workflow-end callback (invoked by OnWorkflowEnd dispatcher) runs without panic.
func TestOnWorkflowEnd_ComponentInstanceCallbackRuns(t *testing.T) {
	ctx := context.Background()
	assert.NotPanics(t, func() {
		componentinstance.OnWorkflowEnd(ctx, "test-dag-ins-id", "success", "", nil, nil, nil, nil)
	})
	assert.NotPanics(t, func() {
		componentinstance.OnWorkflowEnd(ctx, "test-dag-ins-id", "failed", "some reason", nil, nil, nil, nil)
	})
}

// TestIntegration_OnWorkflowEnd_WithFastFlowInit_StartTask runs with real FastFlow init, creates and starts
// a component_instance task, waits for completion, and asserts OnWorkflowEnd callback was invoked.
func TestIntegration_OnWorkflowEnd_WithFastFlowInit_StartTask(t *testing.T) {
	getDatabaseDSN(t)

	var (
		mu      sync.Mutex
		invoked []struct{ DagInsID, Status, Reason string }
	)
	componentinstance.TestOnEndRecorder = func(dagInsID string, status string, reason string) {
		mu.Lock()
		invoked = append(invoked, struct{ DagInsID, Status, Reason string }{dagInsID, status, reason})
		mu.Unlock()
	}
	defer func() { componentinstance.TestOnEndRecorder = nil }()

	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-onend", "onend", "OnWorkflowEnd Test", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)}, nil,
	))
	mockClient := plugin.NewMockClientBuilder().Build()
	svc, cleanup := setupIntegrationService(t, mockClient, store)
	defer cleanup()

	ctx := WithUserID(context.Background(), "integration-user")

	envs, env := taskTestEnvironment(t, "space-test", "env-test-001")
	svc.envStore = envs
	store.instances["comp-onend"].EnvironmentID = &env.ID
	variables, err := structpb.NewStruct(map[string]interface{}{"environment_id": "env-test-001"})
	require.NoError(t, err)

	createResp, err := svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name:      "OnWorkflowEnd integration task",
		Type:      callback.TaskTypeComponentInstance,
		Variables: variables,
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-onend"},
		},
	})
	require.NoError(t, err)
	taskID := createResp.Task.TaskId
	require.NotEmpty(t, taskID)

	err = svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	require.NoError(t, err)

	finalResp := integrationWaitForTaskCompletion(t, svc, taskID, 30*time.Second)
	require.NotNil(t, finalResp)
	assert.Contains(t, []string{"success", "finished", "failed"}, finalResp.Task.Status)

	// WorkflowEndCallback runs in a goroutine inside scheduler; give it time to run
	time.Sleep(3 * time.Second)

	// Poll for OnWorkflowEnd callback (scheduler invokes it asynchronously after status update)
	deadline := time.Now().Add(10 * time.Second)
	var calls []struct{ DagInsID, Status, Reason string }
	for time.Now().Before(deadline) {
		mu.Lock()
		calls = invoked
		mu.Unlock()
		if len(calls) >= 1 {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if len(calls) < 1 {
		t.Logf(
			"OnWorkflowEnd was not invoked (invoked len=%d, taskID=%s, finalStatus=%s). "+
				"Ensure FastFlow Option.WorkflowEndCallback is set and scheduler calls it "+
				"when status.IsEnded().",
			len(invoked), taskID, finalResp.Task.Status)
	}
	require.GreaterOrEqual(t, len(calls), 1, "OnWorkflowEnd should be invoked at least once when workflow ends")
	// Assert the last invocation matches this task (in case of multiple workflows in shared env)
	var found bool
	for i := range calls {
		if calls[i].DagInsID == taskID {
			assert.Equal(t, finalResp.Task.Status, calls[i].Status, "callback status should match final task status")
			found = true
			break
		}
	}
	require.True(t, found, "OnWorkflowEnd should have been called with taskID %s", taskID)
}

func TestMain(m *testing.M) {
	code := m.Run()
	if sharedIntegrationFFManager != nil {
		_ = sharedIntegrationFFManager.Close()
	}
	os.Exit(code)
}

func integrationWaitForTaskCompletion(
	t *testing.T,
	svc *Service,
	taskID string,
	timeout time.Duration,
) *pb.GetTaskResponse {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := svc.GetTask(ctx, &pb.GetTaskRequest{TaskId: taskID})
		if err != nil {
			time.Sleep(1 * time.Second)
			continue
		}
		switch resp.Task.Status {
		case "success", "finished", "failed":
			return resp
		}
		time.Sleep(2 * time.Second)
	}
	resp, err := svc.GetTask(ctx, &pb.GetTaskRequest{TaskId: taskID})
	require.NoError(t, err)
	return resp
}

func integrationWaitForTaskStatus(
	t *testing.T,
	svc *Service,
	taskID string,
	targetStatuses []string,
	timeout time.Duration,
) *pb.GetTaskResponse {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		resp, err := svc.GetTask(ctx, &pb.GetTaskRequest{TaskId: taskID})
		if err != nil {
			time.Sleep(500 * time.Millisecond)
			continue
		}
		for _, target := range targetStatuses {
			if resp.Task.Status == target {
				return resp
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	resp, _ := svc.GetTask(ctx, &pb.GetTaskRequest{TaskId: taskID})
	return resp
}

// mockComponentInstanceStore implements componentstore.ComponentInstanceStore for testing.
// Only the methods needed for CreateTask resolution are implemented.
type mockComponentInstanceStore struct {
	instances map[string]*model.ComponentInstance // keyed by component_id
}

func newMockComponentStore() *mockComponentInstanceStore {
	return &mockComponentInstanceStore{
		instances: make(map[string]*model.ComponentInstance),
	}
}

func (m *mockComponentInstanceStore) addInstance(inst *model.ComponentInstance) {
	m.instances[inst.ComponentID] = inst
}

func (m *mockComponentInstanceStore) GetByComponentID(
	_ context.Context,
	componentID string,
) (*model.ComponentInstance, error) {
	inst, ok := m.instances[componentID]
	if !ok {
		return nil, fmt.Errorf("component instance not found: %s", componentID)
	}
	return inst, nil
}

func (m *mockComponentInstanceStore) Update(_ context.Context, inst *model.ComponentInstance) error {
	m.instances[inst.ComponentID] = inst
	return nil
}

// Remaining interface methods — not needed for current tests, stub them out.
func (m *mockComponentInstanceStore) Create(_ context.Context, _ *model.ComponentInstance) error {
	return nil
}
func (m *mockComponentInstanceStore) Get(_ context.Context, _ uint64) (*model.ComponentInstance, error) {
	return nil, nil
}
func (m *mockComponentInstanceStore) Delete(_ context.Context, _ uint64) error { return nil }
func (m *mockComponentInstanceStore) RestoreDeleted(
	_ context.Context,
	_ *model.ComponentInstance,
) error {
	return nil
}
func (m *mockComponentInstanceStore) List(
	_ context.Context,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) ListBySpace(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) ListByEnvironment(
	_ context.Context,
	_ uint64,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) ListSpaceScoped(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) ListByComponentIDs(
	_ context.Context,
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
func (m *mockComponentInstanceStore) UpdateStatus(_ context.Context, _ uint64, _ string) error {
	return nil
}
func (m *mockComponentInstanceStore) UpdateHealthStatus(_ context.Context, _ uint64, _, _ string) error {
	return nil
}
func (m *mockComponentInstanceStore) UpdateOutputValues(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *mockComponentInstanceStore) UpdateMetadata(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *mockComponentInstanceStore) UpdateDependencies(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *mockComponentInstanceStore) AddSharedRef(_ context.Context, _ uint64, _ uint64) error {
	return nil
}
func (m *mockComponentInstanceStore) RemoveSharedRef(_ context.Context, _ uint64, _ uint64) error {
	return nil
}
func (m *mockComponentInstanceStore) Exists(_ context.Context, _ string) (bool, error) {
	return false, nil
}
func (m *mockComponentInstanceStore) ExistsSpaceScopedName(_ context.Context, _, _ string) (bool, error) {
	return false, nil
}
func (m *mockComponentInstanceStore) CountBySpace(_ context.Context, _ string) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStore) CountByEnvironment(_ context.Context, _ uint64) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStore) CountByTemplate(_ context.Context, _ string) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStore) ListByStatus(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) ListByHealthStatus(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) BatchUpdateStatus(_ context.Context, _ []uint64, _ string) error {
	return nil
}
func (m *mockComponentInstanceStore) ListDerivedInstances(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) ListDerivableComponents(
	_ context.Context,
	_ string,
	_ *componentstore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, nil
}
func (m *mockComponentInstanceStore) UpdateDerivation(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *mockComponentInstanceStore) AddDerivedInstance(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *mockComponentInstanceStore) RemoveDerivedInstance(_ context.Context, _ uint64, _ string) error {
	return nil
}
func (m *mockComponentInstanceStore) CountDerivedInstances(_ context.Context, _ string) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStore) GetByComponentRef(
	_ context.Context,
	_ uint64,
	_ string,
) (*model.ComponentInstance, error) {
	return nil, nil
}
func (m *mockComponentInstanceStore) UpdateExternalInfo(_ context.Context, _ uint64, _ model.JSON) error {
	return nil
}
func (m *mockComponentInstanceStore) ListPendingChangesByEnvironment(
	_ context.Context,
	_ uint64,
) ([]*model.ComponentInstance, error) {
	return nil, nil
}
func (m *mockComponentInstanceStore) ListPendingChangesBySpace(
	_ context.Context,
	_ string,
) ([]*model.ComponentInstance, error) {
	return nil, nil
}
func (m *mockComponentInstanceStore) CountPendingChangesByEnvironment(_ context.Context, _ uint64) (int64, error) {
	return 0, nil
}
func (m *mockComponentInstanceStore) ClearPendingChanges(_ context.Context, _ uint64, _ []string) error {
	return nil
}
func (m *mockComponentInstanceStore) MarkForRemoval(_ context.Context, _ uint64, _ string) error {
	return nil
}
func (m *mockComponentInstanceStore) UpdateDesiredConfig(_ context.Context, _ uint64, _ model.JSON, _, _ string) error {
	return nil
}
func (m *mockComponentInstanceStore) DeletePendingAddComponents(_ context.Context, _ uint64, _ []string) error {
	return nil
}
func (m *mockComponentInstanceStore) ListComponentRefsByEnvironment(_ context.Context, _ uint64) ([]string, error) {
	return nil, nil
}

type mockTemplateStore struct {
	templates map[string]*model.ComponentTemplate
	getCalls  int
	listCalls int
	listErr   error
}

func newMockTemplateStore() *mockTemplateStore {
	return &mockTemplateStore{templates: make(map[string]*model.ComponentTemplate)}
}

func (m *mockTemplateStore) add(tmpl *model.ComponentTemplate) {
	m.templates[tmpl.TemplateID] = tmpl
}

func (m *mockTemplateStore) GetByTemplateID(
	_ context.Context,
	templateID string,
) (*model.ComponentTemplate, error) {
	m.getCalls++
	tmpl, ok := m.templates[templateID]
	if !ok {
		return nil, nil
	}
	return tmpl, nil
}

func (m *mockTemplateStore) ListByTemplateIDs(
	_ context.Context,
	templateIDs []string,
) ([]*model.ComponentTemplate, error) {
	m.listCalls++
	if m.listErr != nil {
		return nil, m.listErr
	}
	var result []*model.ComponentTemplate
	for _, id := range templateIDs {
		if tmpl, ok := m.templates[id]; ok {
			result = append(result, tmpl)
		}
	}
	return result, nil
}

func (m *mockTemplateStore) Create(_ context.Context, _ *model.ComponentTemplate) error { return nil }
func (m *mockTemplateStore) Get(_ context.Context, _ uint64) (*model.ComponentTemplate, error) {
	return nil, nil
}
func (m *mockTemplateStore) Update(_ context.Context, _ *model.ComponentTemplate) error { return nil }
func (m *mockTemplateStore) Delete(_ context.Context, _ uint64) error                   { return nil }
func (m *mockTemplateStore) List(
	_ context.Context, _ *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockTemplateStore) ListBySpace(
	_ context.Context, _ string, _ *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockTemplateStore) ListByCategory(
	_ context.Context, _ string, _ *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockTemplateStore) ListByProvider(
	_ context.Context, _ string, _ *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockTemplateStore) ListPublished(
	_ context.Context, _ *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockTemplateStore) UpdateStatus(_ context.Context, _ uint64, _ string) error { return nil }
func (m *mockTemplateStore) Exists(_ context.Context, _ string) (bool, error)         { return false, nil }
func (m *mockTemplateStore) ListByComponentType(
	_ context.Context, _ string, _ *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockTemplateStore) GetByProviderAndComponentType(
	_ context.Context, _, _ string,
) (*model.ComponentTemplate, error) {
	return nil, nil
}
func (m *mockTemplateStore) ListTemplateCandidates(
	_ context.Context, _, _, _ string,
) ([]*model.ComponentTemplate, error) {
	return nil, nil
}
func (m *mockTemplateStore) ListDerivable(
	_ context.Context, _ *componentstore.ListOptions,
) ([]*model.ComponentTemplate, int64, error) {
	return nil, 0, nil
}

// Helper to create a test ComponentInstance with pending add state.
func newTestComponentInstance(
	componentID, componentRef, displayName, componentType, pluginType string,
	config map[string]any,
	deps []model.ComponentDependency,
) *model.ComponentInstance {
	var desiredConfig model.JSON
	if config != nil {
		desiredConfig, _ = json.Marshal(config)
	}
	var depsJSON model.JSON
	if deps != nil {
		depsJSON, _ = json.Marshal(deps)
	}

	return &model.ComponentInstance{
		SpaceID:           "space-test",
		ComponentID:       componentID,
		Name:              componentRef,
		DisplayName:       displayName,
		ComponentType:     componentType,
		Provider:          pluginType,
		DesiredConfig:     desiredConfig,
		Dependencies:      depsJSON,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
	}
}

func TestService_CreateTask_SingleStep(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-mysql-001", "mysql", "MySQL Instance", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306), "database": "testdb"},
		nil,
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	req := &pb.CreateTaskRequest{
		Name:        "Deploy MySQL",
		Description: "Deploy a MySQL instance",
		Type:        "deployment",
		Priority:    "high",
		Steps: []*pb.TaskStepSpec{
			{
				ActionType: "component_instance",
				ResourceId: "comp-mysql-001",
			},
		},
	}

	ctx := WithUserID(context.Background(), "test-user")
	resp, err := svc.CreateTask(ctx, req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Task)
	assert.NotEmpty(t, resp.Task.TaskId)
	assert.Equal(t, "init", resp.Task.Status, "CreateTask only creates; call StartTask to run")
	assert.Equal(t, "deployment", resp.Task.Type)
	assert.Equal(t, "test-user", resp.Task.CreatedBy)

	t.Logf("Created task: %s (status init)", resp.Task.TaskId)
}

func TestService_CreateTask_MultiStep_WithDeps(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-mysql", "mysql", "MySQL", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)},
		nil,
	))
	store.addInstance(newTestComponentInstance(
		"comp-redis", "redis", "Redis", "redis", "redis-plugin",
		map[string]any{"port": float64(6379)},
		[]model.ComponentDependency{{ComponentID: "comp-mysql", ComponentRef: "mysql", IsRequired: true}},
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	req := &pb.CreateTaskRequest{
		Name:        "Deploy MySQL and Redis",
		Description: "Deploy database stack",
		Type:        "deployment",
		Priority:    "high",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-mysql"},
			{ActionType: "component_instance", ResourceId: "comp-redis"},
		},
	}

	ctx := WithUserID(context.Background(), "test-user")
	resp, err := svc.CreateTask(ctx, req)

	require.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Task)
	assert.NotEmpty(t, resp.Task.TaskId)
	assert.Equal(t, "Deploy MySQL and Redis", resp.Task.Name)
	assert.Equal(t, "init", resp.Task.Status, "CreateTask only creates; call StartTask to run")

	t.Logf("Created task with dependencies: %s", resp.Task.TaskId)
}

func TestService_CreateTask_NilRequest(t *testing.T) {
	svc := NewService()
	require.NotNil(t, svc)

	ctx := context.Background()
	resp, err := svc.CreateTask(ctx, nil)

	assert.Error(t, err)
	assert.Nil(t, resp)
}

func TestService_CreateTask_NoSteps(t *testing.T) {
	svc := NewService()
	require.NotNil(t, svc)

	req := &pb.CreateTaskRequest{
		Name:  "Empty Task",
		Steps: []*pb.TaskStepSpec{},
	}

	ctx := context.Background()
	resp, err := svc.CreateTask(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "at least one step")
}

func TestService_CreateTask_MissingComponentStore(t *testing.T) {
	// No component store set
	svc := NewService()
	require.NotNil(t, svc)

	req := &pb.CreateTaskRequest{
		Name: "Deploy MySQL",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-mysql-001"},
		},
	}

	ctx := context.Background()
	resp, err := svc.CreateTask(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "componentStore is required")
}

func TestService_CreateTask_ComponentNotFound(t *testing.T) {
	store := newMockComponentStore()
	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	req := &pb.CreateTaskRequest{
		Name: "Deploy MySQL",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-nonexistent"},
		},
	}

	ctx := context.Background()
	resp, err := svc.CreateTask(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "not found")
}

func TestService_CreateTask_NoPendingChanges_ShouldSucceed(t *testing.T) {
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"comp-mysql-001", "mysql", "MySQL", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)}, nil,
	)
	inst.HasPendingChanges = false
	inst.PendingChangeType = `\`
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	req := &pb.CreateTaskRequest{
		Name: "Deploy MySQL",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-mysql-001"},
		},
	}

	ctx := context.Background()
	resp, err := svc.CreateTask(ctx, req)

	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.NotNil(t, resp.Task)
	assert.NotEmpty(t, resp.Task.TaskId)
}

func TestPendingChangeTypeToAction(t *testing.T) {
	tests := []struct {
		changeType string
		expected   string
		wantErr    bool
	}{
		{model.PendingChangeTypeAdd, "create", false},
		{model.PendingChangeTypeConfigUpdate, "update", false},
		{model.PendingChangeTypeRemove, "delete", false},
		{"", "", true},
		{"unknown", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.changeType, func(t *testing.T) {
			action, err := pendingChangeTypeToAction(tt.changeType)
			if tt.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.expected, action)
			}
		})
	}
}

func TestResolvePluginAction_NoPendingChanges_UseGet(t *testing.T) {
	inst := newTestComponentInstance(
		"comp-noop", "mysql", "MySQL", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)}, nil,
	)
	inst.HasPendingChanges = false
	inst.PendingChangeType = ""

	action, fallbackUsed, err := resolvePluginAction(inst)
	require.NoError(t, err)
	assert.Equal(t, "get", action)
	assert.True(t, fallbackUsed)
}

func TestResolvePluginAction_DirtyPendingType_FallbackByConfigState(t *testing.T) {
	inst := newTestComponentInstance(
		"comp-dirty", "mysql", "MySQL", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3307)}, nil,
	)
	// 模拟脏数据：pending_change_type 被错误写入为 "\"。
	inst.PendingChangeType = `\`
	inst.InputConfig = model.JSON(`{"port":3306}`)
	inst.DesiredConfig = model.JSON(`{"port":3307}`)
	inst.HasPendingChanges = true

	action, fallbackUsed, err := resolvePluginAction(inst)
	require.NoError(t, err)
	assert.Equal(t, "update", action)
	assert.True(t, fallbackUsed)
}

func TestService_ResolveComponentInstanceSteps_DeleteFallbackToInputConfig(t *testing.T) {
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"comp-cluster-001", "cluster", "Cluster", "cluster", "custom",
		nil, nil,
	)
	inst.PendingChangeType = model.PendingChangeTypeRemove
	inst.DesiredConfig = nil
	inst.InputConfig = model.JSON(`{"cluster_id":"BCS-K8S-00001"}`)
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{
			ActionType: "component_instance",
			ResourceId: "comp-cluster-001",
		},
	})
	require.NoError(t, err)
	require.Len(t, steps, 1)

	assert.Equal(t, "delete", steps[0].Action)
	config, ok := steps[0].Params["config"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-00001", config["cluster_id"])
}

func TestService_ResolveComponentInstanceSteps_IncludesOperatorContext(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-mysql-001", "mysql", "MySQL Instance", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)},
		nil,
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"x-user-id", "uid-001",
		"x-user-name", "zhangsan",
		"x-user-display-name", "张三",
	))

	steps, err := svc.resolveComponentInstanceSteps(ctx, []*pb.TaskStepSpec{
		{
			ActionType: "component_instance",
			ResourceId: "comp-mysql-001",
		},
	})
	require.NoError(t, err)
	require.Len(t, steps, 1)

	execContext, ok := steps[0].Params["context"].(map[string]string)
	require.True(t, ok)
	assert.Equal(t, "uid-001", execContext["operator_user_id"])
	assert.Equal(t, "zhangsan", execContext["operator_username"])
	assert.Equal(t, "张三", execContext["operator_display_name"])
}

func TestService_ResolveComponentInstanceSteps_CopiesBcsProjectCodeIntoContext(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-mysql-001", "mysql", "MySQL Instance", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)},
		nil,
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{
			ActionType: "component_instance",
			ResourceId: "comp-mysql-001",
		},
	}, map[string]any{"bcs_project_code": "alpha"})
	require.NoError(t, err)
	require.Len(t, steps, 1)

	execContext, ok := steps[0].Params["context"].(map[string]string)
	require.True(t, ok)
	assert.Equal(t, "alpha", execContext["bcs_project_code"])
}

// TestService_ResolveComponentInstanceSteps_CopiesEnvironmentIDIntoContext 覆盖：
// 环境任务变量中的 environment_id 透传到插件执行上下文。
func TestService_ResolveComponentInstanceSteps_CopiesEnvironmentIDIntoContext(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-sbx-001", "sbx_game", "Sandbox", "sandbox", "platform-plugin",
		map[string]any{"replicas": float64(1)},
		nil,
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-sbx-001"},
	}, map[string]any{"environment_id": "env-p3q8n5yz"})
	require.NoError(t, err)
	require.Len(t, steps, 1)

	execContext, ok := steps[0].Params["context"].(map[string]string)
	require.True(t, ok)
	assert.Equal(t, "env-p3q8n5yz", execContext["environment_id"])
}

// TestService_ResolveComponentInstanceSteps_CopiesSpaceIDFromInstance 覆盖：
// 空间业务 ID 取自组件实例本身，即使任务变量里没有 space_id（如销毁、空间级组件部署）也会注入。
func TestService_ResolveComponentInstanceSteps_CopiesSpaceIDFromInstance(t *testing.T) {
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"comp-sbx-002", "sbx_game", "Sandbox", "sandbox", "platform-plugin",
		map[string]any{"replicas": float64(1)},
		nil,
	)
	inst.SpaceID = "space-ehoyfkoz"
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-sbx-002"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 1)

	execContext, ok := steps[0].Params["context"].(map[string]string)
	require.True(t, ok)
	assert.Equal(t, "space-ehoyfkoz", execContext["space_id"])
}

func TestService_ResolveComponentInstanceSteps_OmitsBcsProjectCodeWhenVarsLackKey(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-mysql-001", "mysql", "MySQL Instance", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)},
		nil,
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{
			ActionType: "component_instance",
			ResourceId: "comp-mysql-001",
		},
	}, map[string]any{})
	require.NoError(t, err)
	require.Len(t, steps, 1)

	execContext, _ := steps[0].Params["context"].(map[string]string)
	_, hasKey := execContext["bcs_project_code"]
	assert.False(t, hasKey)
}

func TestService_ResolveComponentInstanceSteps_IncludesTransitiveRenderDependencies(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-cluster-001", "cluster", "Cluster", "cluster", "platform-plugin",
		map[string]any{"cluster_id": "BCS-K8S-00001"},
		nil,
	))
	store.addInstance(newTestComponentInstance(
		"comp-namespace-001", "namespace", "Namespace", "namespace", "platform-plugin",
		map[string]any{"name": "default"},
		[]model.ComponentDependency{
			{ComponentID: "comp-cluster-001", ComponentRef: "cluster", IsRequired: true},
		},
	))
	store.addInstance(newTestComponentInstance(
		"comp-deployment-001", "deployment", "Deployment", "deployment", "platform-plugin",
		map[string]any{
			"cluster_id": "{{ .cluster.cluster_id }}",
			"namespace":  "{{ .namespace.name }}",
			"name":       "nginx-default",
			"image":      "nginx",
		},
		[]model.ComponentDependency{
			{ComponentID: "comp-namespace-001", ComponentRef: "namespace", IsRequired: true},
		},
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-cluster-001"},
		{ActionType: "component_instance", ResourceId: "comp-namespace-001"},
		{ActionType: "component_instance", ResourceId: "comp-deployment-001"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 3)

	var deploymentStep *taskservice.StepSpec
	for _, step := range steps {
		if step.StepKey == "deployment" {
			deploymentStep = step
			break
		}
	}
	require.NotNil(t, deploymentStep)
	// 显式依赖 namespace，另因配置直接引用 {{ .cluster.cluster_id }} 推导出 cluster → deployment
	assert.Equal(t, []string{"namespace", "cluster"}, deploymentStep.Dependencies)

	renderDeps, ok := deploymentStep.Params["render_dependencies"].([]string)
	require.True(t, ok, "render_dependencies should be passed to action params")
	assert.ElementsMatch(t, []string{"namespace", "cluster"}, renderDeps)
}

// AC-001：仅靠配置引用（无画布连线）推导执行顺序 mysql_main → app_svr → clb_main。
func TestService_ResolveComponentInstanceSteps_DerivesDependenciesFromReferences(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-clb", "clb_main", "CLB", "clb", "platform-plugin",
		map[string]any{"policies": map[string]any{"rules": []any{
			map[string]any{"listener": "HTTP-80", "backends": "{{ .app_svr.instance_ids }}"},
		}}},
		nil,
	))
	store.addInstance(newTestComponentInstance(
		"comp-app", "app_svr", "App", "binary_app", "platform-plugin",
		map[string]any{"db": "{{ .mysql_main.host }}"},
		nil,
	))
	store.addInstance(newTestComponentInstance(
		"comp-mysql", "mysql_main", "MySQL", "mysql", "platform-plugin",
		map[string]any{"port": 3306},
		nil,
	))
	svc := NewService(WithComponentStore(store))

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-clb"},
		{ActionType: "component_instance", ResourceId: "comp-app"},
		{ActionType: "component_instance", ResourceId: "comp-mysql"},
	})
	require.NoError(t, err)
	deps := map[string][]string{}
	for _, step := range steps {
		deps[step.StepKey] = step.Dependencies
	}
	assert.Equal(t, []string{"app_svr"}, deps["clb_main"])
	assert.Equal(t, []string{"mysql_main"}, deps["app_svr"])
	assert.Empty(t, deps["mysql_main"])

	// 内存推导不落库
	stored, err := store.GetByComponentID(context.Background(), "comp-clb")
	require.NoError(t, err)
	assert.Empty(t, stored.Dependencies)
}

func TestService_ResolveComponentInstanceSteps_UsesInstanceNameAsStepKey(t *testing.T) {
	store := newMockComponentStore()
	inst := newTestComponentInstance(
		"comp-udns-001", "udns-1", "UDNS Api 域名", "udns", "udns-plugin",
		map[string]any{"sub_domain": "demo"},
		nil,
	)
	inst.Name = "udns_api"
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-udns-001"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.Equal(t, "udns_api", steps[0].StepKey)
}

func TestService_ResolveComponentInstanceSteps_SingleUpdateIncludesPersistedRenderData(t *testing.T) {
	// 测试场景：单独更新带模板变量的组件时，也应注入依赖组件的持久化渲染上下文
	// 前置条件：cluster 和 namespace 组件不在本次 task steps 中，但数据库里已有已部署配置/输出
	// 预期结果：render_dependencies 包含 transitive 依赖，render_data 携带 cluster 和 bkenv_test_ns 的值

	store := newMockComponentStore()

	cluster := newTestComponentInstance(
		"comp-cluster-001", "cluster", "Cluster", "cluster", "platform-plugin",
		map[string]any{"cluster_id": "BCS-K8S-00001"},
		nil,
	)
	cluster.InputConfig = model.JSON(`{"cluster_id":"BCS-K8S-00001"}`)
	cluster.OutputValues = model.JSON(`{"cluster_id":"BCS-K8S-00001"}`)
	cluster.DesiredConfig = nil
	cluster.HasPendingChanges = false
	cluster.PendingChangeType = ""
	store.addInstance(cluster)

	namespace := newTestComponentInstance(
		"comp-namespace-001", "bkenv_test_ns", "Namespace", "namespace", "platform-plugin",
		map[string]any{"name": "bkenv-test-ns"},
		[]model.ComponentDependency{
			{ComponentID: "comp-cluster-001", ComponentRef: "cluster", IsRequired: true},
		},
	)
	namespace.Name = "bkenv_test_ns"
	namespace.InputConfig = model.JSON(`{"cluster_id":"BCS-K8S-00001","name":"bkenv-test-ns"}`)
	namespace.OutputValues = model.JSON(`{"cluster_id":"BCS-K8S-00001","name":"bkenv-test-ns"}`)
	namespace.DesiredConfig = nil
	namespace.HasPendingChanges = false
	namespace.PendingChangeType = ""
	store.addInstance(namespace)

	helmRelease := newTestComponentInstance(
		"comp-helm-001", "my_release", "Helm Release", "helm_release", "platform-plugin",
		map[string]any{
			"project_code": "bkenv",
			"cluster_id":   "{{ .cluster.cluster_id }}",
			"namespace":    "{{ .bkenv_test_ns.name }}",
			"release_name": "demo-release",
			"repository":   "repo",
			"chart":        "demo-chart",
		},
		[]model.ComponentDependency{
			{ComponentID: "comp-namespace-001", ComponentRef: "bkenv_test_ns", IsRequired: true},
		},
	)
	helmRelease.InputConfig = model.JSON(
		"{\"project_code\":\"bkenv\",\"cluster_id\":\"BCS-K8S-00001\"," +
			"\"namespace\":\"bkenv-test-ns\",\"release_name\":\"demo-release\"," +
			"\"repository\":\"repo\",\"chart\":\"demo-chart\"}",
	)
	helmRelease.PendingChangeType = model.PendingChangeTypeConfigUpdate
	store.addInstance(helmRelease)

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-helm-001"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 1)

	renderDeps, ok := steps[0].Params["render_dependencies"].([]string)
	require.True(t, ok, "render_dependencies should be passed to action params")
	assert.ElementsMatch(t, []string{"bkenv_test_ns", "cluster"}, renderDeps)

	renderData, ok := steps[0].Params["render_data"].(map[string]any)
	require.True(t, ok, "render_data should be passed to action params")

	clusterData, ok := renderData["cluster"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "BCS-K8S-00001", clusterData["cluster_id"])

	namespaceData, ok := renderData["bkenv_test_ns"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "bkenv-test-ns", namespaceData["name"])
}

// TestComponentRenderData_PreservesNestedTemplateStructure 覆盖 AC-002 / AC-004 / AC-008：
// 顶层未解析模板维持既有过滤语义，嵌套结构原样保留并由提交边界统一转义。
func TestComponentRenderData_PreservesNestedTemplateStructure(t *testing.T) {
	inst := &model.ComponentInstance{
		Name: "udns",
		InputConfig: model.JSON(`{
			"sub_domain": "hello",
			"host": "{{ .mysql.host }}",
			"config": [
				{"content": "{{ .bkenv_test_clb.private_ipv4_address }}", "route": "0-0-0"},
				{"content": "10.0.0.1", "route": "0-0-1"}
			],
			"meta": {"extra": {"url": "{{ .cluster.endpoint }}", "region": "ap-guangzhou"}},
			"hooks": [{"inputConfig": {"url": "{{ .udns.full_domain }}"}}]
		}`),
		OutputValues: model.JSON(`{"full_domain":"hello.example.com."}`),
	}

	data, ok := componentRenderData(inst)
	require.True(t, ok)

	// 顶层：普通字符串保留（AC-008），含模板的字符串剔除（AC-007 同源语义）
	assert.Equal(t, "hello", data["sub_domain"])
	assert.NotContains(t, data, "host")
	// hooks 整段不进入渲染上下文
	assert.NotContains(t, data, "hooks")
	// 输出值正常合并，供 Hook / 后续步骤引用（AC-003）
	assert.Equal(t, "hello.example.com.", data["full_domain"])

	config, ok := data["config"].([]any)
	require.True(t, ok)
	require.Len(t, config, 2)

	first, ok := config[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "{{ .bkenv_test_clb.private_ipv4_address }}", first["content"])
	assert.Equal(t, "0-0-0", first["route"], "同级已解析值必须保留")

	second, ok := config[1].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "10.0.0.1", second["content"], "已填好的 IP 不得被丢弃")

	meta, ok := data["meta"].(map[string]any)
	require.True(t, ok)
	extra, ok := meta["extra"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "{{ .cluster.endpoint }}", extra["url"])
	assert.Equal(t, "ap-guangzhou", extra["region"])
}

// TestTaskStepsToProto_UnescapesTemplateDelimiters 覆盖对外展示对称性：
// 模板载荷在提交编排引擎前转义，任务详情必须还原，不得出现 \{\{ 残留。
func TestTaskStepsToProto_UnescapesTemplateDelimiters(t *testing.T) {
	input := map[string]any{
		"action":        "create",
		"component_ref": "udns",
		"display_name":  `UDNS \{\{ literal \}\}`,
		"target_name":   "udns",
		"config": map[string]any{
			"config": []any{
				map[string]any{"content": `\{\{ .bkenv_test_clb.private_ipv4_address \}\}`},
			},
		},
	}
	steps := []*taskservice.TaskStepInfo{
		{StepID: "udns", InstanceID: "ins-1", Status: "success", Input: input},
	}

	result := taskStepsToProto("task-1", steps, nil)
	require.Len(t, result, 1)

	params := result[0].InputParams.AsMap()
	assert.Equal(t, `UDNS \{\{ literal \}\}`, params["display_name"], "元数据不得反转义")
	config, ok := params["config"].(map[string]any)
	require.True(t, ok)
	records, ok := config["config"].([]any)
	require.True(t, ok)
	record, ok := records[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "{{ .bkenv_test_clb.private_ipv4_address }}", record["content"])

	// 原始 step.Input 不得被就地修改
	nestedConfig := input["config"].(map[string]any)["config"].([]any)[0].(map[string]any)
	assert.Equal(t, `\{\{ .bkenv_test_clb.private_ipv4_address \}\}`, nestedConfig["content"])
}

func TestService_DispatchWorkflowEndIfNeeded(t *testing.T) {
	svc := &Service{}
	called := 0
	var gotTaskID string
	var gotTaskType string
	var gotStatus string

	svc.onWorkflowEnd = func(taskID, taskType, status, reason string, vars map[string]interface{}) {
		called++
		gotTaskID = taskID
		gotTaskType = taskType
		gotStatus = status
	}

	resp := &taskservice.GetTaskResponse{
		TaskID:    "task-1",
		Status:    "failed",
		Variables: map[string]any{"task_type": "component_instance"},
	}

	svc.dispatchWorkflowEndIfNeeded(context.Background(), resp)
	assert.Equal(t, 1, called)
	assert.Equal(t, "task-1", gotTaskID)
	assert.Equal(t, "component_instance", gotTaskType)
	assert.Equal(t, "failed", gotStatus)

	// 同一个 task_id 只允许分发一次
	svc.dispatchWorkflowEndIfNeeded(context.Background(), resp)
	assert.Equal(t, 1, called)
}

func TestService_DispatchWorkflowEndIfNeeded_NonTerminal(t *testing.T) {
	svc := &Service{}
	called := 0
	svc.onWorkflowEnd = func(taskID, taskType, status, reason string, vars map[string]interface{}) {
		called++
	}

	svc.dispatchWorkflowEndIfNeeded(context.Background(), &taskservice.GetTaskResponse{
		TaskID: "task-2",
		Status: "running",
	})
	assert.Equal(t, 0, called)
}

// TestService_DispatchWorkflowEndIfNeeded_MetadataStore_Dedupes 覆盖 develop 路径：存在 task_engine_metadata 时
// 通过 TryClaimCallbackNotified CAS 去重，多次 GetTask 轮询终态不会重复触发 onWorkflowEnd。
func TestService_DispatchWorkflowEndIfNeeded_MetadataStore_Dedupes(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	store := taskengine.NewMySQLMetadataStore(db)
	ctx := context.Background()

	taskID := "meta-dedupe-task-1"
	row := &model.TaskEngineMetadata{
		ProjectID: "space-1",
		TaskID:    taskID,
		Status:    "success",
		DagJSON:   model.JSON([]byte(`{"id":"` + taskID + `","name":"n","tasks":[]}`)),
	}
	require.NoError(t, store.Create(ctx, row))

	svc := &Service{taskMetadataStore: store}
	called := 0
	svc.onWorkflowEnd = func(string, string, string, string, map[string]interface{}) {
		called++
	}

	resp := &taskservice.GetTaskResponse{
		TaskID:    taskID,
		Status:    "success",
		Variables: map[string]any{"task_type": "component_instance"},
	}
	svc.dispatchWorkflowEndIfNeeded(ctx, resp)
	assert.Equal(t, 1, called)

	svc.dispatchWorkflowEndIfNeeded(ctx, resp)
	assert.Equal(t, 1, called, "second dispatch must be skipped after callback_notified CAS")

	got, err := store.GetByTaskID(ctx, taskID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.True(t, got.CallbackNotified)
}

func TestDeriveTaskStatusFromSteps_RunningWithFailedStep(t *testing.T) {
	steps := []*taskservice.TaskStepInfo{
		{StepID: "s-1", Status: "success"},
		{StepID: "s-2", Status: "failed"},
	}

	got := deriveTaskStatusFromSteps("running", steps)
	assert.Equal(t, "failed", got)
}

func TestDeriveTaskStatusFromSteps_RunningWithUnfinishedStep(t *testing.T) {
	steps := []*taskservice.TaskStepInfo{
		{StepID: "s-1", Status: "success"},
		{StepID: "s-2", Status: "running"},
	}

	got := deriveTaskStatusFromSteps("running", steps)
	assert.Equal(t, "running", got)
}

func TestDeriveTaskStatusFromSteps_RunningWithInitAndFailedSteps(t *testing.T) {
	// Virtual root node stays "init" while other branches fail.
	// This reproduces the bug where FastFlow does not update the virtual
	// root node after branch failures, leaving the task stuck as "running".
	steps := []*taskservice.TaskStepInfo{
		{StepID: "s-init", Status: "init"},
		{StepID: "s-1", Status: "success"},
		{StepID: "s-2", Status: "failed"},
	}

	got := deriveTaskStatusFromSteps("running", steps)
	assert.Equal(t, "failed", got)
}

func TestService_GetTask(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-mysql-001", "mysql", "MySQL", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)}, nil,
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	// Create a task first
	createReq := &pb.CreateTaskRequest{
		Name: "Deploy MySQL",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-mysql-001"},
		},
	}

	ctx := WithUserID(context.Background(), "test-user")
	createResp, err := svc.CreateTask(ctx, createReq)
	require.NoError(t, err)
	require.NotNil(t, createResp)

	taskID := createResp.Task.TaskId

	// Now get the task
	getResp, err := svc.GetTask(ctx, &pb.GetTaskRequest{TaskId: taskID})

	require.NoError(t, err)
	assert.NotNil(t, getResp)
	assert.NotNil(t, getResp.Task)
	assert.Equal(t, taskID, getResp.Task.TaskId)
	assert.NotEmpty(t, getResp.Task.Status)
	assert.Empty(t, getResp.Steps)

	t.Logf("Retrieved task: %s, status: %s", taskID, getResp.Task.Status)
}

func TestService_GetTask_IncludeSteps_InitTaskReturnsEmptyTopLevelSteps(t *testing.T) {
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-mysql-steps-init", "mysql", "MySQL", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)}, nil,
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	ctx := WithUserID(context.Background(), "test-user")
	createResp, err := svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name: "Deploy MySQL With Steps",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-mysql-steps-init"},
		},
	})
	require.NoError(t, err)

	getResp, err := svc.GetTask(ctx, &pb.GetTaskRequest{
		TaskId:       createResp.Task.TaskId,
		IncludeSteps: true,
	})
	require.NoError(t, err)
	require.NotNil(t, getResp.Task)
	assert.Equal(t, createResp.Task.TaskId, getResp.Task.TaskId)
	assert.Empty(t, getResp.Steps)
}

func TestApplyTaskFieldsFromVariables_MapsSpaceAndTaskType(t *testing.T) {
	task := &pb.Task{}

	applyTaskFieldsFromVariables(task, map[string]any{
		"space_id":  "space-123",
		"task_type": "component_instance",
	})

	assert.Equal(t, "space-123", task.SpaceId)
	assert.Equal(t, "component_instance", task.Type)
}

// ==================== Task Lifecycle Tests ====================

// createTestTask is a helper that creates a task and returns the task ID.
func createTestTask(t *testing.T, svc *Service, store *mockComponentInstanceStore) string {
	t.Helper()
	store.addInstance(newTestComponentInstance(
		"comp-lifecycle", "lifecycle", "Lifecycle Component", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)}, nil,
	))

	ctx := WithUserID(context.Background(), "test-user")
	resp, err := svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name: "Lifecycle Test Task",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-lifecycle"},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.NotEmpty(t, resp.Task.TaskId)
	return resp.Task.TaskId
}

// --- StartTask ---

func TestService_StartTask_Success(t *testing.T) {
	// 测试场景：启动已创建的任务应成功
	store := newMockComponentStore()
	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	taskID := createTestTask(t, svc, store)
	ctx := context.Background()

	err := svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	assert.NoError(t, err)

	// Verify task can be retrieved after start
	getResp, err := svc.GetTask(ctx, &pb.GetTaskRequest{TaskId: taskID})
	require.NoError(t, err)
	assert.NotNil(t, getResp.Task)
	assert.NotEmpty(t, getResp.Task.Status)

	t.Logf("Started task: %s, status: %s", taskID, getResp.Task.Status)
}

func TestService_StartTask_NilRequest(t *testing.T) {
	// 测试场景：nil 请求应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	err := svc.StartTask(context.Background(), nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "task_id is required")
}

func TestService_StartTask_EmptyTaskID(t *testing.T) {
	// 测试场景：空 task_id 应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	err := svc.StartTask(context.Background(), &pb.StartTaskRequest{TaskId: ""})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "task_id is required")
}

// --- CancelTask ---

func TestService_CancelTask_Success(t *testing.T) {
	// 测试场景：取消已启动的任务应成功
	store := newMockComponentStore()
	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	taskID := createTestTask(t, svc, store)
	ctx := context.Background()

	// Start the task first
	err := svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	require.NoError(t, err)

	// Cancel the task
	err = svc.CancelTask(ctx, &pb.CancelTaskRequest{TaskId: taskID, Reason: "test cancellation"})
	assert.NoError(t, err)

	t.Logf("Cancelled task: %s", taskID)
}

func TestService_CancelTask_NilRequest(t *testing.T) {
	// 测试场景：nil 请求应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	err := svc.CancelTask(context.Background(), nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "task_id is required")
}

func TestService_CancelTask_EmptyTaskID(t *testing.T) {
	// 测试场景：空 task_id 应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	err := svc.CancelTask(context.Background(), &pb.CancelTaskRequest{TaskId: ""})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "task_id is required")
}

// --- PauseTask ---

func TestService_PauseTask_ShouldReturnUnimplemented(t *testing.T) {
	// 测试场景：当前引擎不支持显式暂停运行中任务
	store := newMockComponentStore()
	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	taskID := createTestTask(t, svc, store)
	ctx := context.Background()

	// Start the task
	err := svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	require.NoError(t, err)

	err = svc.PauseTask(ctx, &pb.PauseTaskRequest{TaskId: taskID, Reason: "test pause"})
	require.Error(t, err)
	assert.Equal(t, codes.Unimplemented, status.Code(err))
}

func TestService_PauseTask_NilRequest(t *testing.T) {
	// 测试场景：nil 请求应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	err := svc.PauseTask(context.Background(), nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "task_id is required")
}

func TestService_PauseTask_EmptyTaskID(t *testing.T) {
	// 测试场景：空 task_id 应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	err := svc.PauseTask(context.Background(), &pb.PauseTaskRequest{TaskId: ""})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "task_id is required")
}

// --- ResumeTask ---

func TestService_ResumeTask_WithoutBlockedState_ShouldReturnFailedPrecondition(t *testing.T) {
	// 测试场景：未进入 blocked 状态的任务不可恢复
	store := newMockComponentStore()
	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	taskID := createTestTask(t, svc, store)
	ctx := context.Background()

	err := svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	require.NoError(t, err)

	err = svc.ResumeTask(ctx, &pb.ResumeTaskRequest{TaskId: taskID})
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestService_ResumeTask_NilRequest(t *testing.T) {
	// 测试场景：nil 请求应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	err := svc.ResumeTask(context.Background(), nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "task_id is required")
}

func TestService_ResumeTask_EmptyTaskID(t *testing.T) {
	// 测试场景：空 task_id 应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	err := svc.ResumeTask(context.Background(), &pb.ResumeTaskRequest{TaskId: ""})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "task_id is required")
}

// --- RetryTask ---

func TestService_RetryTask_NonFailedTask_ShouldReturnFailedPrecondition(t *testing.T) {
	// 测试场景：仅失败任务可重试
	store := newMockComponentStore()
	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	taskID := createTestTask(t, svc, store)
	ctx := context.Background()

	resp, err := svc.RetryTask(ctx, &pb.RetryTaskRequest{TaskId: taskID})
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestService_RetryTask_NilRequest(t *testing.T) {
	// 测试场景：nil 请求应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	resp, err := svc.RetryTask(context.Background(), nil)
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "task_id is required")
}

func TestService_RetryTask_EmptyTaskID(t *testing.T) {
	// 测试场景：空 task_id 应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	resp, err := svc.RetryTask(context.Background(), &pb.RetryTaskRequest{TaskId: ""})
	assert.Error(t, err)
	assert.Nil(t, resp)
}

// --- RollbackTask ---

func TestService_RollbackTask_ShouldReturnUnimplemented(t *testing.T) {
	// 测试场景：当前引擎不支持任务回滚
	store := newMockComponentStore()
	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	taskID := createTestTask(t, svc, store)
	ctx := context.Background()

	resp, err := svc.RollbackTask(ctx, &pb.RollbackTaskRequest{TaskId: taskID, Reason: "test rollback"})
	require.Error(t, err)
	assert.Nil(t, resp)
	assert.Equal(t, codes.Unimplemented, status.Code(err))
}

func TestService_RollbackTask_NilRequest(t *testing.T) {
	// 测试场景：nil 请求应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	resp, err := svc.RollbackTask(context.Background(), nil)
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "task_id is required")
}

func TestService_RollbackTask_EmptyTaskID(t *testing.T) {
	// 测试场景：空 task_id 应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	resp, err := svc.RollbackTask(context.Background(), &pb.RollbackTaskRequest{TaskId: ""})
	assert.Error(t, err)
	assert.Nil(t, resp)
}

// --- GetTask parameter validation ---

func TestService_GetTask_NilRequest(t *testing.T) {
	// 测试场景：nil 请求应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	resp, err := svc.GetTask(context.Background(), nil)
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "task_id is required")
}

func TestService_GetTask_EmptyTaskID(t *testing.T) {
	// 测试场景：空 task_id 应返回错误
	svc := NewService()
	require.NotNil(t, svc)

	resp, err := svc.GetTask(context.Background(), &pb.GetTaskRequest{TaskId: ""})
	assert.Error(t, err)
	assert.Nil(t, resp)
}

// --- Full Lifecycle: Create → Start → GetTask ---

func TestService_TaskLifecycle_CreateStartGet(t *testing.T) {
	// 测试场景：完整任务生命周期 Create → Start → GetTask
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-full-lc", "full-lc", "Full Lifecycle", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)}, nil,
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)
	ctx := WithUserID(context.Background(), "test-user")

	// 1. Create
	createResp, err := svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name: "Full Lifecycle Task",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-full-lc"},
		},
	})
	require.NoError(t, err)
	taskID := createResp.Task.TaskId
	assert.Equal(t, "init", createResp.Task.Status)

	// 2. Start
	err = svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	require.NoError(t, err)

	// 3. GetTask — verify task exists and has status
	getResp, err := svc.GetTask(ctx, &pb.GetTaskRequest{TaskId: taskID})
	require.NoError(t, err)
	assert.Equal(t, taskID, getResp.Task.TaskId)
	assert.NotEmpty(t, getResp.Task.Status)
	assert.NotNil(t, getResp.Task.CreatedAt)

	t.Logf("Lifecycle: created=%s, started, final_status=%s", taskID, getResp.Task.Status)
}

// --- Full Lifecycle: Create → Start → Cancel ---

func TestService_TaskLifecycle_CreateStartCancel(t *testing.T) {
	// 测试场景：任务取消流程 Create → Start → Cancel
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-cancel-lc", "cancel-lc", "Cancel Lifecycle", "redis", "redis-plugin",
		map[string]any{"port": float64(6379)}, nil,
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)
	ctx := WithUserID(context.Background(), "test-user")

	// 1. Create
	createResp, err := svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name: "Cancel Lifecycle Task",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-cancel-lc"},
		},
	})
	require.NoError(t, err)
	taskID := createResp.Task.TaskId

	// 2. Start
	err = svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	require.NoError(t, err)

	// 3. Cancel
	err = svc.CancelTask(ctx, &pb.CancelTaskRequest{TaskId: taskID, Reason: "no longer needed"})
	assert.NoError(t, err)

	t.Logf("Lifecycle: created=%s, started, cancelled", taskID)
}

// --- Full Lifecycle: Create → Start → Pause → Resume ---

func TestService_TaskLifecycle_CreateStartPauseResume_ShouldExposeUnsupportedOperations(t *testing.T) {
	// 测试场景：Create → Start 后，Pause/Resume 需反映当前真实能力约束
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-pause-lc", "pause-lc", "Pause Lifecycle", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)}, nil,
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)
	ctx := WithUserID(context.Background(), "test-user")

	// 1. Create
	createResp, err := svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name: "Pause Resume Task",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-pause-lc"},
		},
	})
	require.NoError(t, err)
	taskID := createResp.Task.TaskId

	// 2. Start
	err = svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	require.NoError(t, err)

	err = svc.PauseTask(ctx, &pb.PauseTaskRequest{TaskId: taskID, Reason: "maintenance window"})
	require.Error(t, err)
	assert.Equal(t, codes.Unimplemented, status.Code(err))

	err = svc.ResumeTask(ctx, &pb.ResumeTaskRequest{TaskId: taskID})
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}

// ==================== Integration Tests ====================
// These tests require DATABASE_DSN env var and test against real FastFlow + MySQL.
// They will be skipped automatically when DATABASE_DSN is not set.

func TestIntegration_TaskLifecycle_CreateStartComplete(t *testing.T) {
	// 测试场景：[集成测试] 完整任务生命周期，等待 FastFlow 执行完成
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-int-mysql", "mysql", "MySQL", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306), "database": "testdb"},
		nil,
	))

	mockClient := plugin.NewMockClientBuilder().Build()
	svc, cleanup := setupIntegrationService(t, mockClient, store)
	defer cleanup()

	ctx := WithUserID(context.Background(), "integration-user")

	// 1. Create
	createResp, err := svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name: "Integration Deploy MySQL",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-int-mysql"},
		},
	})
	require.NoError(t, err)
	taskID := createResp.Task.TaskId
	assert.Equal(t, "init", createResp.Task.Status)
	t.Logf("Created task: %s (init)", taskID)

	// 2. Start
	err = svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	require.NoError(t, err)
	t.Logf("Started task: %s", taskID)

	// 3. Wait for completion (mock plugin returns success immediately)
	finalResp := integrationWaitForTaskCompletion(t, svc, taskID, 30*time.Second)
	require.NotNil(t, finalResp)
	t.Logf("Task completed: %s, status: %s", taskID, finalResp.Task.Status)
	assert.Contains(t, []string{"success", "finished"}, finalResp.Task.Status)
}

func TestIntegration_TaskLifecycle_CreateStartCancel(t *testing.T) {
	// 测试场景：[集成测试] 创建→启动→取消任务
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-int-cancel", "cancel-test", "Cancel Test", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306)}, nil,
	))

	// Use a slow plugin to ensure we can cancel before it completes
	mockClient := plugin.NewMockClientBuilder().
		WithLatency(5000).
		Build()
	svc, cleanup := setupIntegrationService(t, mockClient, store)
	defer cleanup()

	ctx := WithUserID(context.Background(), "integration-user")

	// 1. Create
	createResp, err := svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name: "Integration Cancel Task",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-int-cancel"},
		},
	})
	require.NoError(t, err)
	taskID := createResp.Task.TaskId
	t.Logf("Created task: %s", taskID)

	// 2. Start
	err = svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	require.NoError(t, err)

	// 3. Wait briefly for task to start running
	time.Sleep(500 * time.Millisecond)

	// 4. Cancel
	err = svc.CancelTask(ctx, &pb.CancelTaskRequest{TaskId: taskID, Reason: "integration test cancel"})
	assert.NoError(t, err)
	t.Logf("Cancelled task: %s", taskID)

	// 5. Verify final status includes cancelled
	finalResp := integrationWaitForTaskStatus(
		t,
		svc,
		taskID,
		[]string{"cancelled", "failed", "success", "finished"},
		10*time.Second,
	)
	require.NotNil(t, finalResp)
	t.Logf("Task final status: %s", finalResp.Task.Status)
}

// appConfigEchoClient 包装 plugin.Client，
// 对 component_type=app 将请求的 Config 作为 Output 回显，
// 便于测试验证变量渲染。
type appConfigEchoClient struct{ plugin.Client }

func (c *appConfigEchoClient) ExecuteComponent(
	ctx context.Context,
	req *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	resp, err := c.Client.ExecuteComponent(ctx, req)
	if err != nil || resp == nil {
		return resp, err
	}
	if req.ComponentType == "app" && resp.Success && req.Config != nil {
		resp.Output = req.Config
	}
	return resp, nil
}

// TestIntegration_TaskLifecycle_ThreeComponents_WithVariableReference
// 集成测试：MySQL、Redis、App 三个组件。
// App 通过变量引用前两个组件的输出作为输入
// （config 中的 {{.mysql.host}}、{{.redis.host}} 等）。
// 使用 appConfigEchoClient 将 app 收到的 Config 回显为 Output，用于断言变量已被正确渲染。
func TestIntegration_TaskLifecycle_ThreeComponents_WithVariableReference(t *testing.T) {
	store := newMockComponentStore()
	// MySQL：无依赖，输出 host/port
	store.addInstance(newTestComponentInstance(
		"comp-var-mysql", "mysql", "MySQL", "mysql", "mysql-plugin",
		map[string]any{"port": float64(3306), "database": "testdb"},
		nil,
	))
	// Redis：无依赖，输出 host/port
	store.addInstance(newTestComponentInstance(
		"comp-var-redis", "redis", "Redis", "redis", "redis-plugin",
		map[string]any{"port": float64(6379)},
		nil,
	))
	// App：依赖 mysql、redis，config 中引用二者输出变量
	store.addInstance(newTestComponentInstance(
		"comp-var-app", "app", "App", "app", "app-plugin",
		map[string]any{
			"mysql_host": "{{.mysql.host}}",
			"mysql_port": "{{.mysql.port}}",
			"redis_host": "{{.redis.host}}",
			"redis_port": "{{.redis.port}}",
		},
		[]model.ComponentDependency{
			{ComponentID: "comp-var-mysql", ComponentRef: "mysql", IsRequired: true},
			{ComponentID: "comp-var-redis", ComponentRef: "redis", IsRequired: true},
		},
	))

	mockClient := &appConfigEchoClient{Client: plugin.NewMockClientBuilder().Build()}
	svc, cleanup := setupIntegrationService(t, mockClient, store)
	defer cleanup()

	ctx := WithUserID(context.Background(), "integration-user")

	// 1. Create：三步骤，顺序 mysql → redis → app（app 依赖前两个）
	createResp, err := svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name: "Integration Deploy MySQL + Redis + App (variable ref)",
		Type: "deployment",
		Steps: []*pb.TaskStepSpec{
			{ActionType: "component_instance", ResourceId: "comp-var-mysql"},
			{ActionType: "component_instance", ResourceId: "comp-var-redis"},
			{ActionType: "component_instance", ResourceId: "comp-var-app"},
		},
	})
	require.NoError(t, err)
	taskID := createResp.Task.TaskId
	assert.Equal(t, "init", createResp.Task.Status)
	t.Logf("Created task: %s (init)", taskID)

	// 2. Start
	err = svc.StartTask(ctx, &pb.StartTaskRequest{TaskId: taskID})
	require.NoError(t, err)
	t.Logf("Started task: %s", taskID)

	// 3. Wait for completion（mock 中 mysql/redis 会写入 ShareData，app 的 RunBefore 用其渲染 config）
	finalResp := integrationWaitForTaskCompletion(t, svc, taskID, 60*time.Second)
	require.NotNil(t, finalResp)
	t.Logf("Task completed: %s, status: %s", taskID, finalResp.Task.Status)
	assert.Contains(
		t,
		[]string{"success", "finished"},
		finalResp.Task.Status,
		"task with variable reference should complete successfully",
	)
}

func TestBuildReverseDependencies(t *testing.T) {
	// 测试场景：正向依赖 A→B→C（A 上游，C 下游，C 依赖 B 依赖 A）
	// 反转后：B 等待 C，A 等待 B → 删除顺序 C→B→A
	forward := map[string][]string{
		"C": {"B"},
		"B": {"A"},
		"A": {},
	}
	reverse := buildReverseDependencies(forward)
	assert.ElementsMatch(t, []string{"C"}, reverse["B"])
	assert.ElementsMatch(t, []string{"B"}, reverse["A"])
	assert.Nil(t, reverse["C"])
}

func TestService_ResolveComponentInstanceSteps_DeleteReversesDependencies(t *testing.T) {
	// 测试场景：A→B→C 链式依赖（A 上游，C 下游），三者都 pending remove
	// 预期结果：删除时依赖反转，C 不等待任何人，B 等待 C，A 等待 B
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-a", "a_ref", "Component A", "mysql", "mysql-plugin",
		map[string]any{"port": 3306},
		nil,
	))
	store.addInstance(newTestComponentInstance(
		"comp-b", "b_ref", "Component B", "redis", "redis-plugin",
		map[string]any{"port": 6379},
		[]model.ComponentDependency{
			{ComponentID: "comp-a", ComponentRef: "a_ref", IsRequired: true},
		},
	))
	store.addInstance(newTestComponentInstance(
		"comp-c", "c_ref", "Component C", "app", "app-plugin",
		map[string]any{"name": "myapp"},
		[]model.ComponentDependency{
			{ComponentID: "comp-b", ComponentRef: "b_ref", IsRequired: true},
		},
	))

	// Mark all as pending remove
	for _, inst := range store.instances {
		inst.HasPendingChanges = true
		inst.PendingChangeType = model.PendingChangeTypeRemove
	}

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-a"},
		{ActionType: "component_instance", ResourceId: "comp-b"},
		{ActionType: "component_instance", ResourceId: "comp-c"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 3)

	stepByKey := make(map[string]*taskservice.StepSpec, len(steps))
	for _, s := range steps {
		stepByKey[s.StepKey] = s
	}

	// Delete: C has no reverse deps (no one depends on C), B waits for C, A waits for B
	assert.Nil(t, stepByKey["c_ref"].Dependencies, "C (downstream) should have no DependOn in delete")
	assert.Equal(t, []string{"c_ref"}, stepByKey["b_ref"].Dependencies, "B should wait for C in delete")
	assert.Equal(t, []string{"b_ref"}, stepByKey["a_ref"].Dependencies, "A should wait for B in delete")
}

func TestService_ResolveComponentInstanceSteps_DeleteParallelBranches(t *testing.T) {
	// 测试场景：两条独立依赖链 A→B 和 C→D，全部 pending remove
	// 预期结果：B 等待 A，D 等待 C，但跨分支无依赖
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-a", "a", "A", "mysql", "p1",
		map[string]any{"p": 1}, nil,
	))
	instB := newTestComponentInstance(
		"comp-b", "b", "B", "redis", "p2",
		map[string]any{"p": 2},
		[]model.ComponentDependency{{ComponentID: "comp-a", ComponentRef: "a", IsRequired: true}},
	)
	instB.HasPendingChanges = true
	instB.PendingChangeType = model.PendingChangeTypeRemove
	store.addInstance(instB)

	store.addInstance(newTestComponentInstance(
		"comp-c", "c", "C", "mysql", "p1",
		map[string]any{"p": 3}, nil,
	))
	instD := newTestComponentInstance(
		"comp-d", "d", "D", "redis", "p2",
		map[string]any{"p": 4},
		[]model.ComponentDependency{{ComponentID: "comp-c", ComponentRef: "c", IsRequired: true}},
	)
	instD.HasPendingChanges = true
	instD.PendingChangeType = model.PendingChangeTypeRemove
	store.addInstance(instD)

	// Mark A and C as remove too
	for _, id := range []string{"comp-a", "comp-c"} {
		store.instances[id].HasPendingChanges = true
		store.instances[id].PendingChangeType = model.PendingChangeTypeRemove
	}

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-a"},
		{ActionType: "component_instance", ResourceId: "comp-b"},
		{ActionType: "component_instance", ResourceId: "comp-c"},
		{ActionType: "component_instance", ResourceId: "comp-d"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 4)

	stepByKey := make(map[string]*taskservice.StepSpec, len(steps))
	for _, s := range steps {
		stepByKey[s.StepKey] = s
	}

	// Delete: B waits for A, D waits for C; no cross-branch deps
	assert.Equal(t, []string{"b"}, stepByKey["a"].Dependencies)
	assert.Nil(t, stepByKey["b"].Dependencies)
	assert.Equal(t, []string{"d"}, stepByKey["c"].Dependencies)
	assert.Nil(t, stepByKey["d"].Dependencies)
}

func TestService_ResolveComponentInstanceSteps_DeleteKeepsRenderDependencies(t *testing.T) {
	// 测试场景：C 依赖 B，C pending remove，B 无 pending change（占位 get 节点）
	// 预期结果：C 的 FastFlow 依赖反转，但 render_dependencies 仍包含 B（渲染语义不变）
	store := newMockComponentStore()
	instB := newTestComponentInstance(
		"comp-b", "b_ref", "B", "mysql", "mysql-plugin",
		map[string]any{"port": 3306},
		nil,
	)
	instB.HasPendingChanges = false // placeholder get node
	instB.OutputValues = model.JSON(`{"host":"mysql-svc","port":3306}`)
	store.addInstance(instB)

	instC := newTestComponentInstance(
		"comp-c", "c_ref", "C", "app", "app-plugin",
		map[string]any{"name": "myapp"},
		[]model.ComponentDependency{
			{ComponentID: "comp-b", ComponentRef: "b_ref", IsRequired: true},
		},
	)
	instC.HasPendingChanges = true
	instC.PendingChangeType = model.PendingChangeTypeRemove
	store.addInstance(instC)

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-b"},
		{ActionType: "component_instance", ResourceId: "comp-c"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 2)

	stepByKey := make(map[string]*taskservice.StepSpec, len(steps))
	for _, s := range steps {
		stepByKey[s.StepKey] = s
	}

	cStep := stepByKey["c_ref"]
	// B is a get placeholder (not delete), so it uses forward deps which are empty.
	// The get node's purpose is to publish upstream outputs for template rendering;
	// its execution order relative to C does not affect delete safety.
	assert.Nil(t, stepByKey["b_ref"].Dependencies, "B (get placeholder) has no forward deps")
	assert.Nil(t, cStep.Dependencies, "C should have no DependOn in delete (reverse deps empty: no one depends on C)")

	// Render dependencies should still include B (rendering semantics unchanged)
	renderDeps, ok := cStep.Params["render_dependencies"].([]string)
	require.True(t, ok, "render_dependencies should be present")
	assert.Contains(t, renderDeps, "b_ref", "render_dependencies should still include B for template rendering")
}

func TestService_ResolveComponentInstanceSteps_CreateDependenciesUnchanged(t *testing.T) {
	// 测试场景：C 依赖 B，两者 pending add
	// 预期结果：创建时 C 的 Dependencies == [B_ref]（正向依赖不变）
	store := newMockComponentStore()
	store.addInstance(newTestComponentInstance(
		"comp-b", "b_ref", "B", "mysql", "mysql-plugin",
		map[string]any{"port": 3306},
		nil,
	))
	store.addInstance(newTestComponentInstance(
		"comp-c", "c_ref", "C", "app", "app-plugin",
		map[string]any{"name": "myapp"},
		[]model.ComponentDependency{
			{ComponentID: "comp-b", ComponentRef: "b_ref", IsRequired: true},
		},
	))

	svc := NewService(WithComponentStore(store))
	require.NotNil(t, svc)

	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-b"},
		{ActionType: "component_instance", ResourceId: "comp-c"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 2)

	stepByKey := make(map[string]*taskservice.StepSpec, len(steps))
	for _, s := range steps {
		stepByKey[s.StepKey] = s
	}

	// Create: C depends on B (forward), B has no deps
	assert.Nil(t, stepByKey["b_ref"].Dependencies, "B should have no DependOn in create")
	assert.Equal(t, []string{"b_ref"}, stepByKey["c_ref"].Dependencies, "C should depend on B in create")
}

// ==================== Hook Step Orchestration Tests ====================

// buildHookConfig creates JSON config with hooks embedded.
func buildHookConfig(baseKV map[string]any, hooks []model.ComponentHook) model.JSON {
	m := make(map[string]any)
	for k, v := range baseKV {
		m[k] = v
	}
	if len(hooks) > 0 {
		m["hooks"] = hooks
	}
	b, _ := json.Marshal(m)
	return model.JSON(b)
}

func makeHook(id, event string, order int) model.ComponentHook {
	return model.ComponentHook{
		Name:        id,
		HookEvent:   event,
		OrderIndex:  order,
		TemplateRef: "tmpl-" + id,
		DisplayName: "Hook " + id,
		Required:    true,
	}
}

// TestResolveComponentInstanceSteps_HookBeforeCreate serialises beforeCreate hooks before host.
func TestResolveComponentInstanceSteps_HookBeforeCreate(t *testing.T) {
	store := newMockComponentStore()
	hooks := []model.ComponentHook{
		makeHook("hk-pre1", model.HookEventBeforeCreate, 0),
		makeHook("hk-pre2", model.HookEventBeforeCreate, 1),
	}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-a",
		Name:              "a",
		DisplayName:       "A",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		DesiredConfig:     buildHookConfig(map[string]any{"port": 8080}, hooks),
	}
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-a"},
	})
	require.NoError(t, err)
	// expect: hook0, hook1, host = 3 steps
	require.Len(t, steps, 3, "should expand 2 before hooks + 1 host step")

	// hook0: no dependencies
	assert.Equal(t, "create#before#hk-pre1", steps[0].StepKey)
	assert.Empty(t, steps[0].Dependencies, "first before hook should have no deps")

	// hook1: depends on hook0
	assert.Equal(t, "create#before#hk-pre2", steps[1].StepKey)
	assert.Equal(t, []string{"create#before#hk-pre1"}, steps[1].Dependencies)

	// host: depends on hook1 (appends to original forward deps)
	assert.Equal(t, "a", steps[2].StepKey)
	assert.Contains(t, steps[2].Dependencies, "create#before#hk-pre2", "host step should depend on last before hook")

	// Verify hook step fields
	assert.Equal(t, "hook", steps[0].Target.ResourceType)
	assert.Equal(t, "lifecycle-hook", steps[0].Target.PluginService)
	assert.Equal(t, "comp-a", steps[0].Target.ResourceID)
	assert.Equal(t, "A", steps[0].Target.ResourceName)
	assert.Equal(t, "Hook hk-pre1-create-hook-hk-pre1", steps[0].Name)
	hookParams := steps[0].Params
	assert.Equal(t, "hk-pre1", hookParams["name"])
	assert.Equal(t, model.HookEventBeforeCreate, hookParams["hook_event"])
}

func TestResolveComponentInstanceSteps_HookInheritsHostRenderContext(t *testing.T) {
	store := newMockComponentStore()
	cluster := &model.ComponentInstance{
		ComponentID:       "comp-cluster",
		Name:              "cluster",
		DisplayName:       "Cluster",
		ComponentType:     "cluster",
		HasPendingChanges: false,
		OutputValues:      model.JSON(`{"cluster_id":"BCS-K8S-00001"}`),
	}
	hooks := []model.ComponentHook{
		{
			Name:        "hk-pre",
			HookEvent:   model.HookEventBeforeCreate,
			OrderIndex:  0,
			TemplateRef: "http-hook",
			InputConfig: map[string]any{
				"headers": map[string]any{
					"cluster": "{{ .cluster.cluster_id }}",
				},
			},
		},
		{
			Name:        "hk-post",
			HookEvent:   model.HookEventAfterCreate,
			OrderIndex:  0,
			TemplateRef: "http-hook",
			InputConfig: map[string]any{
				"body": map[string]any{
					"host": "{{ .mysql.host }}",
				},
			},
		},
	}
	deps, _ := json.Marshal([]model.ComponentDependency{{ComponentID: "comp-cluster"}})
	mysql := &model.ComponentInstance{
		ComponentID:       "comp-mysql",
		Name:              "mysql",
		DisplayName:       "MySQL",
		ComponentType:     "mysql",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Dependencies:      deps,
		DesiredConfig:     buildHookConfig(map[string]any{"cluster_id": "{{ .cluster.cluster_id }}"}, hooks),
	}
	store.addInstance(cluster)
	store.addInstance(mysql)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-cluster"},
		{ActionType: "component_instance", ResourceId: "comp-mysql"},
	})
	require.NoError(t, err)

	stepByKey := make(map[string]*taskservice.StepSpec, len(steps))
	for _, step := range steps {
		stepByKey[step.StepKey] = step
	}

	preHook := stepByKey["create#before#hk-pre"]
	require.NotNil(t, preHook)
	assert.ElementsMatch(t, []string{"cluster"}, preHook.Params["render_dependencies"])
	assert.Equal(t, map[string]any{
		"cluster": map[string]any{
			"cluster_id": "BCS-K8S-00001",
		},
	}, preHook.Params["render_data"])

	postHook := stepByKey["create#after#hk-post"]
	require.NotNil(t, postHook)
	assert.ElementsMatch(t, []string{"mysql", "cluster"}, postHook.Params["render_dependencies"])
	assert.Equal(t, map[string]any{
		"cluster": map[string]any{
			"cluster_id": "BCS-K8S-00001",
		},
	}, postHook.Params["render_data"])
}

// TestResolveComponentInstanceSteps_HookAfterCreate serialises afterCreate hooks after host.
func TestResolveComponentInstanceSteps_HookAfterCreate(t *testing.T) {
	store := newMockComponentStore()
	hooks := []model.ComponentHook{
		makeHook("hk-post1", model.HookEventAfterCreate, 0),
		makeHook("hk-post2", model.HookEventAfterCreate, 1),
	}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-b",
		Name:              "b",
		DisplayName:       "B",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		DesiredConfig:     buildHookConfig(map[string]any{"port": 9090}, hooks),
	}
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-b"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 3, "host + 2 after hooks")

	// host step first
	assert.Equal(t, "b", steps[0].StepKey)
	// hook0 depends on host
	assert.Equal(t, "create#after#hk-post1", steps[1].StepKey)
	assert.Equal(t, []string{"b"}, steps[1].Dependencies)
	// hook1 depends on hook0
	assert.Equal(t, "create#after#hk-post2", steps[2].StepKey)
	assert.Equal(t, []string{"create#after#hk-post1"}, steps[2].Dependencies)
}

// TestResolveComponentInstanceSteps_HooksOnlyCreate_NoopHost 验证新建组件 DesiredConfig
// 仅含 hooks、无宿主字段时，create 宿主 step 标记 noop，afterCreate Hook 链仍展开。
func TestResolveComponentInstanceSteps_HooksOnlyCreate_NoopHost(t *testing.T) {
	store := newMockComponentStore()
	hooks := []model.ComponentHook{
		makeHook("hk-notify", model.HookEventAfterCreate, 0),
	}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-hooks-only-create",
		Name:              "hooks_only_ref",
		DisplayName:       "HooksOnly",
		ComponentType:     "mysql",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		DesiredConfig:     buildHookConfig(nil, hooks),
	}
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-hooks-only-create"},
	})
	require.NoError(t, err)
	require.Len(t, steps, 2, "noop host + afterCreate hook")

	hostStep := steps[0]
	assert.Equal(t, "hooks_only_ref", hostStep.StepKey)
	noop, _ := hostStep.Params["noop"].(bool)
	assert.True(t, noop, "hooks-only create must mark host step noop")

	assert.Equal(t, "create#after#hk-notify", steps[1].StepKey)
	assert.Equal(t, []string{"hooks_only_ref"}, steps[1].Dependencies)
}

// TestResolveComponentInstanceSteps_HookConfigUpdate_BeforeAndAfter tests beforeUpdate + afterUpdate.
func TestResolveComponentInstanceSteps_HookConfigUpdate_BeforeAndAfter(t *testing.T) {
	store := newMockComponentStore()
	hooks := []model.ComponentHook{
		makeHook("hk-bu", model.HookEventBeforeUpdate, 0),
		makeHook("hk-au", model.HookEventAfterUpdate, 0),
	}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-c",
		Name:              "c",
		DisplayName:       "C",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		InputConfig:       model.JSON(`{"port":8080}`),
		DesiredConfig:     buildHookConfig(map[string]any{"port": 9090}, hooks),
	}
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-c"},
	})
	require.NoError(t, err)
	// beforeUpdate + host + afterUpdate = 3
	require.Len(t, steps, 3)

	assert.Equal(t, "update#before#hk-bu", steps[0].StepKey)
	assert.Empty(t, steps[0].Dependencies)
	assert.Equal(t, "c", steps[1].StepKey)
	assert.Contains(t, steps[1].Dependencies, "update#before#hk-bu")
	assert.Equal(t, "update#after#hk-au", steps[2].StepKey)
	assert.Equal(t, []string{"c"}, steps[2].Dependencies)
}

func TestResolveComponentInstanceSteps_UpdateDependencyWaitsForUpstreamAfterHooks(t *testing.T) {
	store := newMockComponentStore()
	clusterHooks := []model.ComponentHook{
		makeHook("hk-cluster-before", model.HookEventBeforeUpdate, 0),
		makeHook("hk-cluster-after-0", model.HookEventAfterUpdate, 0),
		makeHook("hk-cluster-after-1", model.HookEventAfterUpdate, 1),
	}
	namespaceHooks := []model.ComponentHook{
		makeHook("hk-namespace-before", model.HookEventBeforeUpdate, 0),
		makeHook("hk-namespace-after", model.HookEventAfterUpdate, 0),
	}
	cluster := &model.ComponentInstance{
		ComponentID:       "comp-cluster",
		Name:              "cluster",
		DisplayName:       "Cluster",
		ComponentType:     "cluster",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		InputConfig:       model.JSON(`{"cluster_id":"BCS-K8S-1"}`),
		DesiredConfig:     buildHookConfig(map[string]any{"cluster_id": "BCS-K8S-1"}, clusterHooks),
	}
	namespace := &model.ComponentInstance{
		ComponentID:       "comp-namespace",
		Name:              "namespace",
		DisplayName:       "Namespace",
		ComponentType:     "namespace",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		InputConfig:       model.JSON(`{"name":"default"}`),
		DesiredConfig:     buildHookConfig(map[string]any{"name": "default"}, namespaceHooks),
		Dependencies: func() model.JSON {
			b, _ := json.Marshal([]model.ComponentDependency{{
				ComponentID: "comp-cluster", ComponentRef: "cluster", IsRequired: true,
			}})
			return model.JSON(b)
		}(),
	}
	store.addInstance(cluster)
	store.addInstance(namespace)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-cluster"},
		{ActionType: "component_instance", ResourceId: "comp-namespace"},
	})
	require.NoError(t, err)

	stepByKey := make(map[string]*taskservice.StepSpec)
	for _, s := range steps {
		stepByKey[s.StepKey] = s
	}

	clusterAfterLast := "update#after#hk-cluster-after-1"
	namespaceBefore := stepByKey["update#before#hk-namespace-before"]
	require.NotNil(t, namespaceBefore)
	assert.Equal(t, []string{clusterAfterLast}, namespaceBefore.Dependencies)

	namespaceHost := stepByKey["namespace"]
	require.NotNil(t, namespaceHost)
	assert.Equal(t, []string{"update#before#hk-namespace-before"}, namespaceHost.Dependencies)
}

// TestResolveComponentInstanceSteps_HookBeforeDelete_InheritsReverseDeps
// tests that beforeDelete[0] inherits the host's reversed dependencies.
func TestResolveComponentInstanceSteps_HookBeforeDelete_InheritsReverseDeps(t *testing.T) {
	store := newMockComponentStore()
	// A is upstream; B depends on A → delete order: B first, then A
	hooks := []model.ComponentHook{
		makeHook("hk-bd", model.HookEventBeforeDelete, 0),
	}
	instA := &model.ComponentInstance{
		ComponentID:       "comp-a",
		Name:              "a_ref",
		DisplayName:       "A",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		InputConfig:       buildHookConfig(map[string]any{"x": 1}, hooks),
	}
	instB := &model.ComponentInstance{
		ComponentID:       "comp-b",
		Name:              "b_ref",
		DisplayName:       "B",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		InputConfig:       model.JSON(`{"y":2}`),
		Dependencies: func() model.JSON {
			b, _ := json.Marshal([]model.ComponentDependency{{ComponentID: "comp-a", ComponentRef: "a_ref"}})
			return model.JSON(b)
		}(),
	}
	store.addInstance(instA)
	store.addInstance(instB)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-a"},
		{ActionType: "component_instance", ResourceId: "comp-b"},
	})
	require.NoError(t, err)

	stepByKey := make(map[string]*taskservice.StepSpec)
	for _, s := range steps {
		stepByKey[s.StepKey] = s
	}

	// A.beforeDelete[0] should inherit reverseDeps: ["b_ref"] (B depends on A → B deleted first → A waits for B)
	bdStep := stepByKey["delete#before#hk-bd"]
	require.NotNil(t, bdStep, "beforeDelete hook step should exist")
	assert.Equal(t, []string{"b_ref"}, bdStep.Dependencies, "beforeDelete[0] should inherit reverseDeps")

	// A.delete should depend on beforeDelete last (not directly on b_ref)
	aDeleteStep := stepByKey["a_ref"]
	require.NotNil(t, aDeleteStep)
	assert.Equal(t, []string{"delete#before#hk-bd"}, aDeleteStep.Dependencies, "host delete should depend on last beforeDelete hook")
}

// TestResolveComponentInstanceSteps_HookAfterDelete_AppendsRowCleanup
// tests that afterDelete hooks run after host.delete, followed by row_cleanup.
func TestResolveComponentInstanceSteps_HookAfterDelete_AppendsRowCleanup(t *testing.T) {
	store := newMockComponentStore()
	hooks := []model.ComponentHook{
		makeHook("hk-ad1", model.HookEventAfterDelete, 0),
		makeHook("hk-ad2", model.HookEventAfterDelete, 1),
	}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-d",
		Name:              "d_ref",
		DisplayName:       "D",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		InputConfig:       buildHookConfig(map[string]any{"endpoint": "svc"}, hooks),
	}
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-d"},
	})
	require.NoError(t, err)
	// host + afterDelete[0] + afterDelete[1] + row_cleanup = 4
	require.Len(t, steps, 4)

	assert.Equal(t, "d_ref", steps[0].StepKey)
	require.NotNil(t, steps[0].Params)
	assert.Equal(t, true, steps[0].Params["await_row_cleanup"], "host delete with afterDelete hooks should await row_cleanup in RunAfter")
	assert.Equal(t, "delete#after#hk-ad1", steps[1].StepKey)
	assert.Equal(t, []string{"d_ref"}, steps[1].Dependencies)
	assert.Equal(t, "delete#after#hk-ad2", steps[2].StepKey)
	assert.Equal(t, []string{"delete#after#hk-ad1"}, steps[2].Dependencies)
	assert.Equal(t, "delete#row_cleanup#d_ref", steps[3].StepKey)
	assert.Equal(t, []string{"delete#after#hk-ad2"}, steps[3].Dependencies)
}

// TestResolveComponentInstanceSteps_HookBeforeAndAfterDelete chains beforeDelete→delete→afterDelete→row_cleanup.
func TestResolveComponentInstanceSteps_HookBeforeAndAfterDelete(t *testing.T) {
	store := newMockComponentStore()
	hooks := []model.ComponentHook{
		makeHook("hk-bd", model.HookEventBeforeDelete, 0),
		makeHook("hk-ad", model.HookEventAfterDelete, 0),
	}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-e",
		Name:              "e_ref",
		DisplayName:       "E",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		InputConfig:       buildHookConfig(map[string]any{"x": 1}, hooks),
	}
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-e"},
	})
	require.NoError(t, err)
	// beforeDelete + host + afterDelete + row_cleanup = 4
	require.Len(t, steps, 4)

	bdKey := "delete#before#hk-bd"
	hostKey := "e_ref"
	adKey := "delete#after#hk-ad"
	cleanupKey := "delete#row_cleanup#e_ref"

	assert.Equal(t, bdKey, steps[0].StepKey)
	assert.Equal(t, hostKey, steps[1].StepKey)
	assert.Equal(t, []string{bdKey}, steps[1].Dependencies)
	assert.Equal(t, adKey, steps[2].StepKey)
	assert.Equal(t, []string{hostKey}, steps[2].Dependencies)
	assert.Equal(t, cleanupKey, steps[3].StepKey)
	assert.Equal(t, []string{adKey}, steps[3].Dependencies)
}

func TestHookReplaceAndNoop(t *testing.T) {
	// Hook-only pending：资源字段不变时宿主 step 标记 noop，Hook 链仍展开。
	store := newMockComponentStore()
	oldHooks := []model.ComponentHook{makeHook("hk-old", model.HookEventAfterUpdate, 0)}
	newHooks := []model.ComponentHook{makeHook("hk-new", model.HookEventAfterUpdate, 0)}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-hook-noop",
		Name:              "hook_noop_ref",
		DisplayName:       "HookNoop",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		InputConfig:       buildHookConfig(map[string]any{"port": 8080}, oldHooks),
		DesiredConfig:     buildHookConfig(map[string]any{"port": 8080}, newHooks),
	}
	store.addInstance(inst)
	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-hook-noop"},
	})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(steps), 2)
	noop, _ := steps[0].Params["noop"].(bool)
	assert.True(t, noop, "Hook-only update must mark host step noop")
}

// TestResolveComponentInstanceSteps_HooksOnlyDiff_NoopHost tests that when the only diff is hooks,
// the host step params.noop=true.
func TestResolveComponentInstanceSteps_HooksOnlyDiff_NoopHost(t *testing.T) {
	store := newMockComponentStore()
	oldHooks := []model.ComponentHook{makeHook("hk-old", model.HookEventAfterUpdate, 0)}
	newHooks := []model.ComponentHook{makeHook("hk-new", model.HookEventAfterUpdate, 0)}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-noop",
		Name:              "noop_ref",
		DisplayName:       "Noop",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
		InputConfig:       buildHookConfig(map[string]any{"port": 8080}, oldHooks),
		DesiredConfig:     buildHookConfig(map[string]any{"port": 8080}, newHooks),
	}
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-noop"},
	})
	require.NoError(t, err)
	// host + afterUpdate = 2
	require.Len(t, steps, 2)

	// host step should be noop
	hostStep := steps[0]
	assert.Equal(t, "noop_ref", hostStep.StepKey)
	noop, _ := hostStep.Params["noop"].(bool)
	assert.True(t, noop, "host step should be noop when only hooks differ")
}

// TestResolveComponentInstanceSteps_ImportedWithBeforeDelete_NoopDelete tests that imported
// instances with beforeDelete hooks get a noop host delete step.
func TestResolveComponentInstanceSteps_ImportedWithBeforeDelete_NoopDelete(t *testing.T) {
	store := newMockComponentStore()
	hooks := []model.ComponentHook{makeHook("hk-bd", model.HookEventBeforeDelete, 0)}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-imported",
		Name:              "imp_ref",
		DisplayName:       "Imported",
		ComponentType:     "test",
		InstanceType:      model.InstanceTypeImported,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		InputConfig:       buildHookConfig(map[string]any{"endpoint": "ext-svc"}, hooks),
	}
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-imported"},
	})
	require.NoError(t, err)
	// beforeDelete + host(noop) = 2
	require.Len(t, steps, 2)

	hostStep := steps[1]
	assert.Equal(t, "imp_ref", hostStep.StepKey)
	noop, _ := hostStep.Params["noop"].(bool)
	assert.True(t, noop, "imported instance delete step should be noop")
}

// TestResolveComponentInstanceSteps_ImportedWithAfterDelete_NoopDeleteAndRowCleanup tests
// imported + afterDelete: noop delete + afterDelete hook chain + row_cleanup.
func TestResolveComponentInstanceSteps_ImportedWithAfterDelete_NoopDeleteAndRowCleanup(t *testing.T) {
	store := newMockComponentStore()
	hooks := []model.ComponentHook{makeHook("hk-ad", model.HookEventAfterDelete, 0)}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-imp2",
		Name:              "imp2_ref",
		DisplayName:       "Imported2",
		ComponentType:     "test",
		InstanceType:      model.InstanceTypeImported,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		InputConfig:       buildHookConfig(map[string]any{"endpoint": "ext-svc"}, hooks),
	}
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-imp2"},
	})
	require.NoError(t, err)
	// host(noop) + afterDelete + row_cleanup = 3
	require.Len(t, steps, 3)

	hostStep := steps[0]
	noop, _ := hostStep.Params["noop"].(bool)
	assert.True(t, noop)
	assert.Equal(t, "delete#after#hk-ad", steps[1].StepKey)
	assert.Equal(t, "delete#row_cleanup#imp2_ref", steps[2].StepKey)
}

// TestResolveComponentInstanceSteps_DeletedWithHookFailure_IdempotentSkip verifies
// that when a component is in deleted_with_hook_failure state, host step gets idempotent_skip=true.
func TestResolveComponentInstanceSteps_DeletedWithHookFailure_IdempotentSkip(t *testing.T) {
	store := newMockComponentStore()
	hooks := []model.ComponentHook{makeHook("hk-ad", model.HookEventAfterDelete, 0)}
	inst := &model.ComponentInstance{
		ComponentID:       "comp-dhf",
		Name:              "dhf_ref",
		DisplayName:       "DHF",
		ComponentType:     "test",
		Status:            model.StatusDeletedWithHookFailure,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		InputConfig:       buildHookConfig(map[string]any{"x": 1}, hooks),
	}
	store.addInstance(inst)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-dhf"},
	})
	require.NoError(t, err)
	// host + afterDelete + row_cleanup = 3
	require.Len(t, steps, 3)

	hostStep := steps[0]
	skip, _ := hostStep.Params["idempotent_skip"].(bool)
	assert.True(t, skip, "host step should have idempotent_skip=true when status=deleted_with_hook_failure")
}

// TestResolveComponentInstanceSteps_AfterDelete_AnchoredReverseDeps verifies
// that when A has afterDelete hooks, B (which depends on A) waits for A's row_cleanup,
// not just A's delete step.
func TestResolveComponentInstanceSteps_AfterDelete_AnchoredReverseDeps(t *testing.T) {
	store := newMockComponentStore()
	// A is upstream, has afterDelete hooks
	hooksA := []model.ComponentHook{makeHook("hk-ad-a", model.HookEventAfterDelete, 0)}
	instA := &model.ComponentInstance{
		ComponentID:       "comp-aa",
		Name:              "aa_ref",
		DisplayName:       "AA",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		InputConfig:       buildHookConfig(map[string]any{"x": 1}, hooksA),
	}
	// B depends on A, no hooks
	instB := &model.ComponentInstance{
		ComponentID:       "comp-bb",
		Name:              "bb_ref",
		DisplayName:       "BB",
		ComponentType:     "test",
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		InputConfig:       model.JSON(`{"y":2}`),
		Dependencies: func() model.JSON {
			b, _ := json.Marshal([]model.ComponentDependency{{ComponentID: "comp-aa", ComponentRef: "aa_ref"}})
			return model.JSON(b)
		}(),
	}
	store.addInstance(instA)
	store.addInstance(instB)

	svc := NewService(WithComponentStore(store))
	steps, err := svc.resolveComponentInstanceSteps(context.Background(), []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: "comp-aa"},
		{ActionType: "component_instance", ResourceId: "comp-bb"},
	})
	require.NoError(t, err)

	stepByKey := make(map[string]*taskservice.StepSpec)
	for _, s := range steps {
		stepByKey[s.StepKey] = s
	}

	// B is deleted first (no deps)
	bbStep := stepByKey["bb_ref"]
	require.NotNil(t, bbStep)
	assert.Nil(t, bbStep.Dependencies, "B (downstream) should have no delete deps")

	// A should depend on B's anchor = bb_ref (no afterDelete on B → anchor = bb_ref)
	aaStep := stepByKey["aa_ref"]
	require.NotNil(t, aaStep)
	assert.Equal(t, []string{"bb_ref"}, aaStep.Dependencies)

	// A has afterDelete: verify row_cleanup exists
	cleanupStep := stepByKey["delete#row_cleanup#aa_ref"]
	require.NotNil(t, cleanupStep, "row_cleanup should exist for A's afterDelete")
}

// 供步骤展开用例使用，不创建引擎任务。
func (s *Service) resolveComponentInstanceSteps(ctx context.Context, steps []*pb.TaskStepSpec, taskVars ...map[string]any) ([]*taskservice.StepSpec, error) {
	var vars map[string]any
	if len(taskVars) > 0 {
		vars = taskVars[0]
	}
	return s.resolveSteps(ctx, steps, vars)
}
func (s *Service) resolveSteps(ctx context.Context, steps []*pb.TaskStepSpec, vars map[string]any) ([]*taskservice.StepSpec, error) {
	plan, _, err := s.resolveTaskPlan(ctx, pb.TaskOrdering_TASK_ORDERING_DEPENDENCY, steps, vars)
	return plan, err
}
func (s *Service) resolveSequentialPlan(ctx context.Context, steps []*pb.TaskStepSpec, vars map[string]any) ([]*taskservice.StepSpec, error) {
	plan, _, err := s.resolveTaskPlan(ctx, pb.TaskOrdering_TASK_ORDERING_SEQUENTIAL, steps, vars)
	return plan, err
}
