package environment

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/config"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
)

const applySingleComponentYAML = `version: "1"
kind: Environment
metadata:
  name: demo
  displayName: Demo
components:
  - name: mysql_main
    componentRef: mysql
    provider: system
    instanceType: managed
    inputConfig:
      size: small
`

func TestApplyEnvironmentRejectsMultipleYAMLDocumentsBeforeWrites(t *testing.T) {
	instanceStore := &applyWriteCountingInstanceStore{
		mockComponentInstanceStore: newMockComponentInstanceStore(),
	}
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(newMockEnvStore()),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(newMockComponentTemplateStore()),
	)

	_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
---
version: "1"
kind: Environment
metadata: {name: ignored}
components: []
`,
	})

	require.Equal(t, codes.InvalidArgument, grpcstatus.Code(err))
	require.ErrorContains(t, err, "multiple YAML documents")
	require.Zero(t, instanceStore.writes)
}

type failSecondCreateTaskClient struct {
	*mockTaskClient
}

type failFirstCreateTaskClient struct {
	*mockTaskClient
}

type identityRecordingTaskClient struct {
	*mockTaskClient
	userIDs []string
}

type statusTaskClient struct {
	*mockTaskClient
	status string
}

type applyOrderEnvStore struct {
	*mockEnvStore
	events *[]string
}

func (store *applyOrderEnvStore) Update(ctx context.Context, environment *model.Environment) error {
	*store.events = append(*store.events, "metadata")
	return store.mockEnvStore.Update(ctx, environment)
}

type applyOrderInstanceStore struct {
	*mockComponentInstanceStore
	events       *[]string
	failOnUpdate bool
}

type applyWriteCountingInstanceStore struct {
	*mockComponentInstanceStore
	writes int
}

type failOnceComponentCountSpaceStore struct {
	*mockSpaceStore
	failDelta int
	failed    bool
}

type failSecondComponentCreateStore struct {
	*mockComponentInstanceStore
	createCalls int
}

type sharedRefRecordingInstanceStore struct {
	*mockComponentInstanceStore
	spaceScoped []*model.ComponentInstance
	adds        []uint64
	removes     []uint64
}

type failNamedSharedRefUpdateStore struct {
	*sharedRefRecordingInstanceStore
	failName string
}

func (store *failNamedSharedRefUpdateStore) Update(
	ctx context.Context,
	instance *model.ComponentInstance,
) error {
	if instance != nil && instance.Name == store.failName {
		return errors.New("injected update failure")
	}
	return store.sharedRefRecordingInstanceStore.Update(ctx, instance)
}

type rollbackFailureSharedRefStore struct {
	*mockComponentInstanceStore
	addCalls    []uint64
	removeCalls []uint64
}

func (store *rollbackFailureSharedRefStore) Get(
	_ context.Context,
	id uint64,
) (*model.ComponentInstance, error) {
	return &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: id}, ComponentID: fmt.Sprintf("cmp-%d", id),
	}, nil
}

func (store *rollbackFailureSharedRefStore) ListByEnvironment(
	_ context.Context,
	_ uint64,
	_ *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return []*model.ComponentInstance{{
		Dependencies: model.JSON(
			`[{"component_id":"cmp-1","component_ref":"one"},{"component_id":"cmp-2","component_ref":"two"}]`,
		),
	}}, 1, nil
}

func (store *rollbackFailureSharedRefStore) AddSharedRef(
	_ context.Context,
	id uint64,
	_ uint64,
) error {
	store.addCalls = append(store.addCalls, id)
	if id == 2 {
		return errors.New("secret_id=original-shared-ref-canary")
	}
	return nil
}

func (store *rollbackFailureSharedRefStore) RemoveSharedRef(
	_ context.Context,
	id uint64,
	_ uint64,
) error {
	store.removeCalls = append(store.removeCalls, id)
	if id == 1 {
		return errors.New("Bearer rollback.header.rollback-shared-ref-canary")
	}
	return nil
}

type transientRestoreInstanceStore struct {
	*mockComponentInstanceStore
	restoreCalls int
}

func (store *transientRestoreInstanceStore) RestoreDeleted(
	ctx context.Context,
	instance *model.ComponentInstance,
) error {
	store.restoreCalls++
	if store.restoreCalls == 1 {
		return errors.New("transient restore failure")
	}
	return store.mockComponentInstanceStore.RestoreDeleted(ctx, instance)
}

func (store *sharedRefRecordingInstanceStore) ListSpaceScoped(
	context.Context,
	string,
	*componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return store.spaceScoped, int64(len(store.spaceScoped)), nil
}

func (store *sharedRefRecordingInstanceStore) Get(
	ctx context.Context,
	id uint64,
) (*model.ComponentInstance, error) {
	for _, instance := range store.spaceScoped {
		if instance != nil && instance.ID == id {
			return instance, nil
		}
	}
	return store.mockComponentInstanceStore.Get(ctx, id)
}

func (store *sharedRefRecordingInstanceStore) AddSharedRef(
	ctx context.Context,
	id uint64,
	envID uint64,
) error {
	store.adds = append(store.adds, id)
	envRef := strconv.FormatUint(envID, 10)
	for _, instance := range store.spaceScoped {
		if instance != nil && instance.ID == id {
			for _, existing := range instance.SharedRefs {
				if existing == envRef {
					return nil
				}
			}
			instance.SharedRefs = append(instance.SharedRefs, envRef)
			return nil
		}
	}
	return store.mockComponentInstanceStore.AddSharedRef(ctx, id, envID)
}

func (store *sharedRefRecordingInstanceStore) RemoveSharedRef(
	ctx context.Context,
	id uint64,
	envID uint64,
) error {
	store.removes = append(store.removes, id)
	envRef := strconv.FormatUint(envID, 10)
	for _, instance := range store.spaceScoped {
		if instance != nil && instance.ID == id {
			filtered := instance.SharedRefs[:0]
			for _, existing := range instance.SharedRefs {
				if existing != envRef {
					filtered = append(filtered, existing)
				}
			}
			instance.SharedRefs = filtered
			return nil
		}
	}
	return store.mockComponentInstanceStore.RemoveSharedRef(ctx, id, envID)
}

func (store *failSecondComponentCreateStore) Create(
	ctx context.Context,
	instance *model.ComponentInstance,
) error {
	store.createCalls++
	if store.createCalls == 2 {
		return errors.New("second create failed")
	}
	return store.mockComponentInstanceStore.Create(ctx, instance)
}

func (store *failOnceComponentCountSpaceStore) IncrementComponentCountBySpaceID(
	ctx context.Context,
	spaceID string,
	delta int,
) error {
	if delta == store.failDelta && !store.failed {
		store.failed = true
		return errors.New("count failed secret_id=count-secret-canary")
	}
	return store.mockSpaceStore.IncrementComponentCountBySpaceID(ctx, spaceID, delta)
}

type errorTemplateCandidateStore struct {
	*mockComponentTemplateStore
}

func (store *errorTemplateCandidateStore) ListTemplateCandidates(
	context.Context,
	string,
	string,
	string,
) ([]*model.ComponentTemplate, error) {
	return nil, errors.New("template db failed secret_id=template-secret-canary")
}

type errorSpaceScopedInstanceStore struct {
	*mockComponentInstanceStore
}

func (store *errorSpaceScopedInstanceStore) ListSpaceScoped(
	context.Context,
	string,
	*componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	return nil, 0, errors.New("dependency db failed secret_id=dependency-secret-canary")
}

func (store *applyWriteCountingInstanceStore) Create(
	ctx context.Context,
	instance *model.ComponentInstance,
) error {
	store.writes++
	return store.mockComponentInstanceStore.Create(ctx, instance)
}

func (store *applyWriteCountingInstanceStore) Update(
	ctx context.Context,
	instance *model.ComponentInstance,
) error {
	store.writes++
	return store.mockComponentInstanceStore.Update(ctx, instance)
}

func (store *applyWriteCountingInstanceStore) Delete(ctx context.Context, id uint64) error {
	store.writes++
	return store.mockComponentInstanceStore.Delete(ctx, id)
}

func (store *applyWriteCountingInstanceStore) MarkForRemoval(
	ctx context.Context,
	id uint64,
	editedBy string,
) error {
	store.writes++
	return store.mockComponentInstanceStore.MarkForRemoval(ctx, id, editedBy)
}

func (store *applyOrderInstanceStore) Create(ctx context.Context, instance *model.ComponentInstance) error {
	*store.events = append(*store.events, "create")
	return store.mockComponentInstanceStore.Create(ctx, instance)
}

func (store *applyOrderInstanceStore) Update(ctx context.Context, instance *model.ComponentInstance) error {
	if instance.ComponentID == "cmp-update" {
		*store.events = append(*store.events, "update")
		if store.failOnUpdate {
			return errors.New("update failed secret_id=execution-secret-canary")
		}
	} else {
		*store.events = append(*store.events, "create-dependencies")
	}
	return store.mockComponentInstanceStore.Update(ctx, instance)
}

func (store *applyOrderInstanceStore) MarkForRemoval(ctx context.Context, id uint64, editedBy string) error {
	*store.events = append(*store.events, "delete")
	return store.mockComponentInstanceStore.MarkForRemoval(ctx, id, editedBy)
}

func (client *identityRecordingTaskClient) CreateTask(
	ctx context.Context,
	request *taskpb.CreateTaskRequest,
	options ...grpc.CallOption,
) (*taskpb.CreateTaskResponse, error) {
	client.userIDs = append(client.userIDs, auth.GetUserInfo(ctx).UserID)
	return client.mockTaskClient.CreateTask(ctx, request, options...)
}

func (client *statusTaskClient) GetTask(
	ctx context.Context,
	request *taskpb.GetTaskRequest,
	options ...grpc.CallOption,
) (*taskpb.GetTaskResponse, error) {
	return &taskpb.GetTaskResponse{Task: &taskpb.Task{
		TaskId: request.TaskId,
		Status: client.status,
	}}, nil
}

func (client *failFirstCreateTaskClient) CreateTask(
	ctx context.Context,
	request *taskpb.CreateTaskRequest,
	options ...grpc.CallOption,
) (*taskpb.CreateTaskResponse, error) {
	client.createCalls = append(client.createCalls, request)
	return nil, errors.New("sync creation failed secret_id=sync-secret-canary")
}

func (client *failSecondCreateTaskClient) CreateTask(
	ctx context.Context,
	request *taskpb.CreateTaskRequest,
	options ...grpc.CallOption,
) (*taskpb.CreateTaskResponse, error) {
	if len(client.createCalls) == 1 {
		client.createCalls = append(client.createCalls, request)
		return nil, errors.New("delete creation failed secret_id=delete-secret-canary")
	}
	return client.mockTaskClient.CreateTask(ctx, request, options...)
}

func TestApplyEnvironmentNewEnvironmentDryRunThenSave(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1", Name: "space"}
	envStore := newMockEnvStore()
	instanceStore := newMockComponentInstanceStore()
	templateStore := newMockComponentTemplateStore()
	templateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Name: "mysql", Provider: "system", ComponentType: "mysql",
		Version: "1", Status: model.StatusPublished, Enabled: true,
		InputSchema: model.JSON(`{"type":"object","properties":{"size":{"type":"string"}}}`),
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(templateStore),
	)

	dryRun, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1", YamlContent: applySingleComponentYAML, DryRun: true, Deploy: true,
	})
	require.NoError(t, err)
	require.True(t, dryRun.DryRun)
	require.Empty(t, dryRun.EnvironmentId)
	require.Equal(t, "demo", dryRun.EnvironmentName)
	require.Len(t, dryRun.Diff.Create, 1)
	require.Empty(t, envStore.envs)
	require.Empty(t, instanceStore.instances)

	saved, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1", YamlContent: applySingleComponentYAML,
	})
	require.NoError(t, err)
	require.NotEmpty(t, saved.EnvironmentId)
	require.False(t, saved.DryRun)
	require.Len(t, saved.Diff.Create, 1)
	require.Len(t, envStore.envs, 1)
	require.Len(t, instanceStore.instances, 1)
	for _, instance := range instanceStore.instances {
		require.Equal(t, model.PendingChangeTypeAdd, instance.PendingChangeType)
		require.True(t, instance.HasPendingChanges)
		require.Empty(t, instance.InputConfig)
		require.JSONEq(t, `{"size":"small"}`, string(instance.DesiredConfig))
	}
}

func TestApplyEnvironmentRejectsInvalidManifestBeforeWrites(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1", Name: "space"}
	envStore := newMockEnvStore()
	instanceStore := newMockComponentInstanceStore()
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(newMockComponentTemplateStore()),
	)

	_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
`,
	})
	require.ErrorContains(t, err, "components")
	require.Empty(t, envStore.envs)
	require.Empty(t, instanceStore.instances)
}

func TestApplyEnvironmentDeletesPendingAddDraftAndDecrementsSpaceCount(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1", Name: "space"}
	envStore := newMockEnvStore()
	environment := &model.Environment{
		BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
		SpaceID: "space-1", Name: "demo", Status: model.StatusUndeployed,
	}
	envStore.envs[environment.EnvironmentID] = environment
	instanceStore := newMockComponentInstanceStore()
	envID := environment.ID
	instanceStore.instances["draft-1"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 20}, ComponentID: "draft-1",
		SpaceID: "space-1", EnvironmentID: &envID, Name: "draft",
		TemplateID: "tpl-mysql", InstanceType: model.InstanceTypeManaged,
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeAdd,
	}
	templateStore := newMockComponentTemplateStore()
	templateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(templateStore),
	)

	response, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
	})
	require.NoError(t, err)
	require.Len(t, response.Diff.Delete, 1)
	require.False(t, response.Diff.Delete[0].Pending)
	require.Empty(t, instanceStore.instances)
	require.Equal(t, -1, spaceStore.componentCountDeltaBySpace["space-1"])
}

func TestApplyEnvironmentLifecycleDryRunBypassesWriteLock(t *testing.T) {
	for _, state := range []string{
		model.StatusDeploying,
		model.StatusStopping,
		model.StatusArchived,
	} {
		t.Run(state, func(t *testing.T) {
			spaceStore := newMockSpaceStore()
			spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
			envStore := newMockEnvStore()
			envStore.envs["env-1"] = &model.Environment{
				BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
				SpaceID: "space-1", Name: "demo", Status: state,
			}
			service := NewService(
				WithSpaceStore(spaceStore),
				WithEnvStore(envStore),
				WithComponentInstanceStore(newMockComponentInstanceStore()),
				WithComponentTemplateStore(newMockComponentTemplateStore()),
			)
			request := &pb.ApplyEnvironmentRequest{
				SpaceId: "space-1",
				YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
			}
			request.DryRun = true
			_, err := service.ApplyEnvironment(context.Background(), request)
			require.NoError(t, err)

			request.DryRun = false
			_, err = service.ApplyEnvironment(context.Background(), request)
			require.ErrorContains(t, err, "cannot be applied")
		})
	}
}

func TestApplyEnvironmentAllowsAllCanvasWritableStatusesAndRejectsActiveTask(t *testing.T) {
	for _, state := range []string{
		model.StatusUndeployed,
		model.StatusRunning,
		model.StatusOutOfSync,
		model.StatusStopped,
		model.StatusFailed,
	} {
		t.Run(state, func(t *testing.T) {
			spaceStore := newMockSpaceStore()
			spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
			envStore := newMockEnvStore()
			envStore.envs["env-1"] = &model.Environment{
				BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
				SpaceID: "space-1", Name: "demo", Status: state,
			}
			service := NewService(
				WithSpaceStore(spaceStore),
				WithEnvStore(envStore),
				WithComponentInstanceStore(newMockComponentInstanceStore()),
				WithComponentTemplateStore(newMockComponentTemplateStore()),
			)
			_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
				SpaceId: "space-1",
				YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
			})
			require.NoError(t, err)
		})
	}

	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envStore := newMockEnvStore()
	envStore.envs["env-1"] = &model.Environment{
		BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
		SpaceID: "space-1", Name: "demo", Status: model.StatusDeploying,
		ActiveTasks: model.ActiveTaskSlice{{
			TaskID:   "task-active",
			TaskType: model.TaskTypeSync,
		}},
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(newMockComponentInstanceStore()),
		WithComponentTemplateStore(newMockComponentTemplateStore()),
		WithTaskClient(&statusTaskClient{mockTaskClient: newMockTaskClient(), status: "running"}),
	)
	_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
	})
	require.ErrorContains(t, err, "task-active")
	require.ErrorContains(t, err, "(running)")
	require.NotContains(t, err.Error(), "("+model.TaskTypeSync+")")
	require.ErrorContains(t, err, "query the task")
}

func TestApplyEnvironmentDeployReusesInProcessDeploy(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1", Name: "space"}
	envStore := newMockEnvStore()
	instanceStore := newMockComponentInstanceStore()
	templateStore := newMockComponentTemplateStore()
	templateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Name: "mysql", Provider: "system", ComponentType: "mysql",
		Version: "1", Status: model.StatusPublished, Enabled: true,
	}
	taskClient := &identityRecordingTaskClient{mockTaskClient: newMockTaskClient()}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(templateStore),
		WithTaskClient(taskClient),
	)

	ctx := testutil.MockContext("apply-user", "alice", "Alice")
	response, err := service.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1", YamlContent: applySingleComponentYAML, Deploy: true,
	})
	require.NoError(t, err)
	require.Empty(t, response.DeleteTaskId)
	require.Equal(t, "task-1", response.TaskId)
	require.Len(t, taskClient.createCalls, 1)
	require.Equal(t, []string{"task-1"}, taskClient.startCalls)
	require.Equal(t, []string{"apply-user"}, taskClient.userIDs)
}

func TestDeployEnvironmentDeleteCreateFailureExposesCreatedSyncTaskID(t *testing.T) {
	logPath := t.TempDir() + "/deploy-delete-failure.log"
	logger, err := applog.New(&config.LogConfig{Level: "info", Format: "json", Output: logPath})
	require.NoError(t, err)
	ctx := applog.WithContext(context.Background(), logger)
	auditStub := &auditStubClient{done: make(chan struct{}, 4)}
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envStore := newMockEnvStore()
	environment := &model.Environment{
		BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
		SpaceID: "space-1", Name: "demo", Status: model.StatusOutOfSync,
	}
	envStore.envs[environment.EnvironmentID] = environment
	instanceStore := newMockComponentInstanceStore()
	envID := environment.ID
	instanceStore.instances["sync"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 20}, ComponentID: "sync",
		EnvironmentID: &envID, SpaceID: "space-1", Name: "sync",
		InputConfig: model.JSON(`{"v":1}`), DesiredConfig: model.JSON(`{"v":2}`),
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeConfigUpdate,
	}
	instanceStore.instances["delete"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 21}, ComponentID: "delete",
		EnvironmentID: &envID, SpaceID: "space-1", Name: "delete",
		InputConfig: model.JSON(`{"v":1}`), OutputValues: model.JSON(`{"id":"external"}`),
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
	}
	taskClient := &failSecondCreateTaskClient{mockTaskClient: newMockTaskClient()}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithTaskClient(taskClient),
		WithAuditHelper(audithelper.NewHelper(auditStub, applog.NewNop())),
	)

	_, err = service.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{
		SpaceId: "space-1", EnvironmentId: "env-1",
	})
	require.ErrorContains(t, err, "syncTaskId=task-1")
	require.NotContains(t, err.Error(), "delete-secret-canary")
	require.Empty(t, taskClient.startCalls)
	require.Len(t, taskClient.createCalls, 2)
	waitAudit(t, auditStub.done)
	record := auditStub.last()
	require.Equal(t, "task-1", record.GetLabels()[audithelper.LabelTaskID])
	require.NotContains(t, record.String(), "delete-secret-canary")
	require.NoError(t, logger.Sync())
	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.Contains(t, string(content), "task-1")
	require.NotContains(t, string(content), "delete-secret-canary")
}

func TestDeployEnvironmentDeleteStartFailureExposesCreatedSyncTaskID(t *testing.T) {
	logPath := t.TempDir() + "/deploy-delete-start-failure.log"
	logger, err := applog.New(&config.LogConfig{Level: "info", Format: "json", Output: logPath})
	require.NoError(t, err)
	ctx := applog.WithContext(context.Background(), logger)
	auditStub := &auditStubClient{done: make(chan struct{}, 4)}
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envStore := newMockEnvStore()
	environment := &model.Environment{
		BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
		SpaceID: "space-1", Name: "demo", Status: model.StatusOutOfSync,
	}
	envStore.envs[environment.EnvironmentID] = environment
	instanceStore := newMockComponentInstanceStore()
	envID := environment.ID
	instanceStore.instances["sync"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 20}, ComponentID: "sync",
		EnvironmentID: &envID, SpaceID: "space-1", Name: "sync",
		InputConfig: model.JSON(`{"v":1}`), DesiredConfig: model.JSON(`{"v":2}`),
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeConfigUpdate,
	}
	instanceStore.instances["delete"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 21}, ComponentID: "delete",
		EnvironmentID: &envID, SpaceID: "space-1", Name: "delete",
		InputConfig: model.JSON(`{"v":1}`), OutputValues: model.JSON(`{"id":"external"}`),
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
	}
	taskClient := &startErrTaskClient{
		mockTaskClient: newMockTaskClient(),
		failTaskID:     "task-2",
		alwaysFail:     true,
		failureMessage: "secret_id=delete-start-canary Bearer header.payload.signature",
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithTaskClient(taskClient),
		WithAuditHelper(audithelper.NewHelper(auditStub, applog.NewNop())),
	)

	_, err = service.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{
		SpaceId: "space-1", EnvironmentId: "env-1",
	})
	require.ErrorContains(t, err, "syncTaskId=task-1")
	require.NotContains(t, err.Error(), "delete-start-canary")
	require.Equal(t, []string{"task-2", "task-2", "task-2"}, taskClient.startCalls)
	waitAudit(t, auditStub.done)
	record := auditStub.last()
	require.Equal(t, "task-1", record.GetLabels()[audithelper.LabelTaskID])
	require.Equal(t, "task-2", record.GetLabels()[audithelper.LabelDeleteTaskID])
	require.NotContains(t, record.String(), "delete-start-canary")
	require.NoError(t, logger.Sync())
	content, err := os.ReadFile(logPath)
	require.NoError(t, err)
	require.Contains(t, string(content), "task-1")
	require.Contains(t, string(content), "task-2")
	require.NotContains(t, string(content), "delete-start-canary")
}

func TestDeployEnvironmentSyncCreateFailurePreservesPendingAndRedactsError(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envStore := newMockEnvStore()
	environment := &model.Environment{
		BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
		SpaceID: "space-1", Name: "demo", Status: model.StatusOutOfSync,
	}
	envStore.envs[environment.EnvironmentID] = environment
	instanceStore := newMockComponentInstanceStore()
	envID := environment.ID
	instanceStore.instances["sync"] = &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 20}, ComponentID: "sync",
		EnvironmentID: &envID, SpaceID: "space-1", Name: "sync",
		InputConfig: model.JSON(`{"v":1}`), DesiredConfig: model.JSON(`{"v":2}`),
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeConfigUpdate,
	}
	taskClient := &failFirstCreateTaskClient{mockTaskClient: newMockTaskClient()}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithTaskClient(taskClient),
	)

	_, err := service.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{
		SpaceId: "space-1", EnvironmentId: "env-1",
	})

	require.ErrorContains(t, err, "failed to create DAG task")
	require.NotContains(t, err.Error(), "sync-secret-canary")
	require.Equal(t, model.StatusOutOfSync, environment.Status)
	require.True(t, instanceStore.instances["sync"].HasPendingChanges)
	require.Equal(t, model.PendingChangeTypeConfigUpdate, instanceStore.instances["sync"].PendingChangeType)
	require.Empty(t, taskClient.startCalls)
}

func TestApplyEnvironmentSchemaFailureHasZeroWrites(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envStore := newMockEnvStore()
	instanceStore := newMockComponentInstanceStore()
	templateStore := newMockComponentTemplateStore()
	templateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Name: "mysql", Provider: "system",
		Version: "1", Status: model.StatusPublished, Enabled: true,
		InputSchema: model.JSON(`{
			"type":"object",
			"required":["ttl"],
			"properties":{"ttl":{"type":"integer"}}
		}`),
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(templateStore),
	)
	_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: mysql_main
    componentRef: mysql
    provider: system
    instanceType: managed
    inputConfig: {ttl: invalid}
`,
	})
	require.ErrorContains(t, err, "ttl")
	require.Empty(t, envStore.envs)
	require.Empty(t, instanceStore.instances)
}

func TestApplyEnvironmentRejectsChangedReadOnlyAndSchemaExternalFieldsBeforeWrites(t *testing.T) {
	tests := []struct {
		name          string
		inputConfig   string
		errorContains string
		secretValue   string
	}{
		{
			name: "readOnly value changed",
			inputConfig: `      immutable: readonly-changed-canary
      mutable: new
      server: existing`,
			errorContains: `readOnly field "immutable"`,
			secretValue:   "readonly-changed-canary",
		},
		{
			name: "schema external value changed",
			inputConfig: `      immutable: keep
      mutable: new
      server: external-changed-canary`,
			errorContains: `field "server" is not declared in update schema`,
			secretValue:   "external-changed-canary",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, instanceStore, instance := newApplyUpdateSchemaTestService()
			yamlContent := `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: mysql_main
    componentRef: mysql
    provider: system
    instanceType: managed
    inputConfig:
` + test.inputConfig + "\n"

			_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
				SpaceId: "space-1", YamlContent: yamlContent,
			})

			require.ErrorContains(t, err, test.errorContains)
			require.NotContains(t, err.Error(), test.secretValue)
			require.Zero(t, instanceStore.writes)
			require.Empty(t, instance.DesiredConfig)
			require.False(t, instance.HasPendingChanges)
		})
	}
}

func TestApplyEnvironmentAllowsUnchangedBaselineFieldsAndPersistsMergedUpdate(t *testing.T) {
	service, instanceStore, instance := newApplyUpdateSchemaTestService()
	yamlContent := `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: mysql_main
    componentRef: mysql
    provider: system
    instanceType: managed
    inputConfig:
      immutable: keep
      mutable: new
      server: existing
`

	_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1", YamlContent: yamlContent,
	})

	require.NoError(t, err)
	require.Equal(t, 1, instanceStore.writes)
	persisted := instanceStore.instances[instance.ComponentID]
	require.JSONEq(
		t,
		`{"immutable":"keep","mutable":"new","server":"existing"}`,
		string(persisted.DesiredConfig),
	)
	require.True(t, persisted.HasPendingChanges)
	require.Equal(t, model.PendingChangeTypeConfigUpdate, persisted.PendingChangeType)
}

func newApplyUpdateSchemaTestService() (
	*Service,
	*applyWriteCountingInstanceStore,
	*model.ComponentInstance,
) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envStore := newMockEnvStore()
	environment := &model.Environment{
		BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
		SpaceID: "space-1", Name: "demo", Status: model.StatusUndeployed,
	}
	envStore.envs[environment.EnvironmentID] = environment
	baseInstanceStore := newMockComponentInstanceStore()
	instance := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 20}, ComponentID: "cmp-1",
		EnvironmentID: &environment.ID, SpaceID: "space-1", Name: "mysql_main",
		TemplateID: "tpl", InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(`{"immutable":"keep","mutable":"old","server":"existing"}`),
	}
	baseInstanceStore.instances[instance.ComponentID] = instance
	instanceStore := &applyWriteCountingInstanceStore{mockComponentInstanceStore: baseInstanceStore}
	templateStore := newMockComponentTemplateStore()
	templateStore.templates["tpl"] = &model.ComponentTemplate{
		TemplateID: "tpl", Name: "mysql", Provider: "system", ComponentType: "mysql",
		Status: model.StatusPublished, Enabled: true,
		InstanceTypes: model.JSON(`{
			"managed": {
				"lifecycle": {
					"update": {
						"inputSchema": {
							"type": "object",
							"properties": {
								"mutable": {"type": "string"},
								"immutable": {"type": "string", "readOnly": true}
							}
						}
					}
				}
			}
		}`),
	}
	return NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(templateStore),
	), instanceStore, instance
}

func TestApplyEnvironmentCompensatesComponentCountFailuresAndRetriesConsistently(t *testing.T) {
	t.Run("create succeeds then count fails", func(t *testing.T) {
		baseSpaceStore := newMockSpaceStore()
		baseSpaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
		spaceStore := &failOnceComponentCountSpaceStore{
			mockSpaceStore: baseSpaceStore,
			failDelta:      1,
		}
		envStore := newMockEnvStore()
		envStore.envs["env-1"] = &model.Environment{
			BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
			SpaceID: "space-1", Name: "demo", Status: model.StatusUndeployed,
		}
		instanceStore := newMockComponentInstanceStore()
		templateStore := newMockComponentTemplateStore()
		templateStore.templates["tpl"] = &model.ComponentTemplate{
			TemplateID: "tpl", Name: "mysql", Provider: "system",
			Status: model.StatusPublished, Enabled: true,
		}
		service := NewService(
			WithSpaceStore(spaceStore),
			WithEnvStore(envStore),
			WithComponentInstanceStore(instanceStore),
			WithComponentTemplateStore(templateStore),
		)
		request := &pb.ApplyEnvironmentRequest{SpaceId: "space-1", YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: mysql_main
    componentRef: mysql
    provider: system
    instanceType: managed
`}

		_, err := service.ApplyEnvironment(context.Background(), request)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "count-secret-canary")
		require.Empty(t, instanceStore.instances)
		require.Zero(t, baseSpaceStore.componentCountDeltaBySpace["space-1"])

		_, err = service.ApplyEnvironment(context.Background(), request)
		require.NoError(t, err)
		require.Len(t, instanceStore.instances, 1)
		require.Equal(t, 1, baseSpaceStore.componentCountDeltaBySpace["space-1"])
	})

	t.Run("delete succeeds then count fails", func(t *testing.T) {
		baseSpaceStore := newMockSpaceStore()
		baseSpaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
		spaceStore := &failOnceComponentCountSpaceStore{
			mockSpaceStore: baseSpaceStore,
			failDelta:      -1,
		}
		envStore := newMockEnvStore()
		environment := &model.Environment{
			BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
			SpaceID: "space-1", Name: "demo", Status: model.StatusUndeployed,
		}
		envStore.envs[environment.EnvironmentID] = environment
		instanceStore := newMockComponentInstanceStore()
		instanceStore.instances["draft"] = &model.ComponentInstance{
			BaseModel: model.BaseModel{ID: 20}, ComponentID: "draft",
			EnvironmentID: &environment.ID, SpaceID: "space-1", Name: "draft",
			TemplateID: "tpl", InstanceType: model.InstanceTypeManaged,
			HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeAdd,
		}
		templateStore := newMockComponentTemplateStore()
		templateStore.templates["tpl"] = &model.ComponentTemplate{
			TemplateID: "tpl", Name: "mysql", Provider: "system",
			Status: model.StatusPublished, Enabled: true,
		}
		service := NewService(
			WithSpaceStore(spaceStore),
			WithEnvStore(envStore),
			WithComponentInstanceStore(instanceStore),
			WithComponentTemplateStore(templateStore),
		)
		request := &pb.ApplyEnvironmentRequest{SpaceId: "space-1", YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`}

		_, err := service.ApplyEnvironment(context.Background(), request)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "count-secret-canary")
		require.Contains(t, instanceStore.instances, "draft")
		require.Zero(t, baseSpaceStore.componentCountDeltaBySpace["space-1"])

		_, err = service.ApplyEnvironment(context.Background(), request)
		require.NoError(t, err)
		require.Empty(t, instanceStore.instances)
		require.Equal(t, -1, baseSpaceStore.componentCountDeltaBySpace["space-1"])
	})
}

func TestRestoreApplyDeletedComponentRetriesTransientStoreFailure(t *testing.T) {
	store := &transientRestoreInstanceStore{
		mockComponentInstanceStore: newMockComponentInstanceStore(),
	}
	instance := &model.ComponentInstance{ComponentID: "cmp-restore"}

	err := restoreApplyDeletedComponent(context.Background(), store, instance)

	require.NoError(t, err)
	require.Equal(t, 2, store.restoreCalls)
	require.Same(t, instance, store.instances[instance.ComponentID])
}

func TestExecuteApplyPlanPersistsCompleteDependenciesBeforeLaterCreateFails(t *testing.T) {
	envID := uint64(10)
	manifest := &ApplyManifest{
		Metadata: ApplyManifestMetadata{Name: "demo"},
		Components: []ApplyManifestComponent{
			{
				Name: "alpha", ComponentRef: "mysql", Provider: "system",
				InstanceType: model.InstanceTypeManaged,
				Dependencies: []ManifestDependency{{ComponentRef: "beta", IsRequired: true}},
			},
			{
				Name: "beta", ComponentRef: "mysql", Provider: "system",
				InstanceType: model.InstanceTypeManaged,
			},
		},
		ComponentsPresent: true,
	}
	template := &model.ComponentTemplate{
		TemplateID: "tpl", Name: "mysql", Provider: "system", Version: "1",
	}
	plan, err := buildApplyPlan(
		"space-1",
		manifest,
		&model.Environment{BaseModel: model.BaseModel{ID: envID}, Name: "demo", Status: model.StatusStopped},
		nil,
		map[string]*model.ComponentTemplate{"alpha": template, "beta": template},
		map[string]model.JSON{
			"alpha": model.JSON(`[{"component_ref":"beta","is_required":true}]`),
			"beta":  model.JSON(`[]`),
		},
	)
	require.NoError(t, err)
	instanceStore := &failSecondComponentCreateStore{
		mockComponentInstanceStore: newMockComponentInstanceStore(),
	}
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	svc := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(newMockEnvStore()),
		WithComponentInstanceStore(instanceStore),
	)

	err = svc.executeApplyPlan(context.Background(), plan, plan.Environment)
	require.ErrorContains(t, err, "second create failed")
	require.Len(t, instanceStore.instances, 1)
	var created *model.ComponentInstance
	for _, instance := range instanceStore.instances {
		created = instance
	}
	require.Equal(t, "alpha", created.Name)
	dependencies, err := created.GetDependencies()
	require.NoError(t, err)
	require.Len(t, dependencies, 1)
	require.Equal(t, "beta", dependencies[0].ComponentRef)
	require.NotEmpty(t, dependencies[0].ComponentID)
}

func TestApplyEnvironmentSynchronizesSpaceScopedSharedRefs(t *testing.T) {
	newService := func(existing *model.ComponentInstance) (*Service, *sharedRefRecordingInstanceStore) {
		spaceStore := newMockSpaceStore()
		spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
		envStore := newMockEnvStore()
		environment := &model.Environment{
			BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
			SpaceID: "space-1", Name: "demo", Status: model.StatusStopped,
		}
		envStore.envs[environment.EnvironmentID] = environment
		baseStore := newMockComponentInstanceStore()
		if existing != nil {
			existing.EnvironmentID = &environment.ID
			baseStore.instances[existing.ComponentID] = existing
		}
		target := &model.ComponentInstance{
			BaseModel: model.BaseModel{ID: 99}, ComponentID: "cmp-shared",
			SpaceID: "space-1", Name: "shared_db", SharedRefs: model.StringSlice{"10"},
		}
		instanceStore := &sharedRefRecordingInstanceStore{
			mockComponentInstanceStore: baseStore,
			spaceScoped:                []*model.ComponentInstance{target},
		}
		templateStore := newMockComponentTemplateStore()
		templateStore.templates["tpl"] = &model.ComponentTemplate{
			TemplateID: "tpl", Name: "mysql", Provider: "system",
			Status: model.StatusPublished, Enabled: true,
		}
		return NewService(
			WithSpaceStore(spaceStore),
			WithEnvStore(envStore),
			WithComponentInstanceStore(instanceStore),
			WithComponentTemplateStore(templateStore),
		), instanceStore
	}

	t.Run("create adds environment ref", func(t *testing.T) {
		service, store := newService(nil)
		_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId: "space-1",
			YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: app
    componentRef: mysql
    provider: system
    instanceType: managed
    dependencies:
      - componentRef: shared_db
        isRequired: true
`,
		})
		require.NoError(t, err)
		require.Equal(t, []uint64{99}, store.adds)
		require.Empty(t, store.removes)
	})

	for _, test := range []struct {
		name        string
		yamlContent string
	}{
		{
			name: "update removes environment ref",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: app
    componentRef: mysql
    provider: system
    instanceType: managed
`,
		},
		{
			name: "delete removes environment ref",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			existing := &model.ComponentInstance{
				BaseModel: model.BaseModel{ID: 20}, ComponentID: "cmp-app", Name: "app",
				TemplateID: "tpl", InstanceType: model.InstanceTypeManaged,
				InputConfig: model.JSON(`{}`),
				Dependencies: model.JSON(
					`[{"component_id":"cmp-shared","component_ref":"shared_db","is_required":true}]`,
				),
			}
			service, store := newService(existing)
			_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
				SpaceId: "space-1", YamlContent: test.yamlContent,
			})
			require.NoError(t, err)
			require.Empty(t, store.adds)
			require.Equal(t, []uint64{99}, store.removes)
		})
	}
}

func TestApplyEnvironmentKeepsSharedRefWhenLaterDependentUpdateFails(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envStore := newMockEnvStore()
	environment := &model.Environment{
		BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
		SpaceID: "space-1", Name: "demo", Status: model.StatusStopped,
	}
	envStore.envs[environment.EnvironmentID] = environment
	envID := environment.ID
	baseStore := newMockComponentInstanceStore()
	for index, name := range []string{"alpha", "beta"} {
		baseStore.instances[name] = &model.ComponentInstance{
			BaseModel: model.BaseModel{ID: uint64(index + 20)}, ComponentID: "cmp-" + name,
			EnvironmentID: &envID, SpaceID: "space-1", Name: name,
			TemplateID: "tpl", InstanceType: model.InstanceTypeManaged,
			InputConfig: model.JSON(`{}`),
			Dependencies: model.JSON(
				`[{"component_id":"cmp-shared","component_ref":"shared_db","is_required":true}]`,
			),
		}
	}
	recordingStore := &sharedRefRecordingInstanceStore{
		mockComponentInstanceStore: baseStore,
		spaceScoped: []*model.ComponentInstance{{
			BaseModel: model.BaseModel{ID: 99}, ComponentID: "cmp-shared",
			SpaceID: "space-1", Name: "shared_db", SharedRefs: model.StringSlice{"10"},
		}},
	}
	instanceStore := &failNamedSharedRefUpdateStore{
		sharedRefRecordingInstanceStore: recordingStore,
		failName:                        "beta",
	}
	templateStore := newMockComponentTemplateStore()
	templateStore.templates["tpl"] = &model.ComponentTemplate{
		TemplateID: "tpl", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(templateStore),
	)

	_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - {name: alpha, componentRef: mysql, provider: system, instanceType: managed}
  - {name: beta, componentRef: mysql, provider: system, instanceType: managed}
`,
	})

	require.ErrorContains(t, err, "injected update failure")
	require.Empty(t, recordingStore.removes, "beta 仍持久化依赖时不得过早删除环境共享引用")
	require.Equal(t, []uint64{99}, recordingStore.adds, "实际引用仍存在时应确保共享引用存在")
	require.Equal(
		t,
		model.StringSlice{"10"},
		recordingStore.spaceScoped[0].SharedRefs,
		"S.SharedRefs 仍须包含该环境",
	)
}

func TestSyncApplySharedRefsReturnsRollbackFailures(t *testing.T) {
	store := &rollbackFailureSharedRefStore{
		mockComponentInstanceStore: newMockComponentInstanceStore(),
	}
	service := NewService(WithComponentInstanceStore(store))

	err := service.syncApplySharedRefs(context.Background(), 10, &plannedComponent{
		Name:          "app",
		SharedRefAdds: []uint64{1, 2},
	})

	require.Error(t, err)
	safeErr := applyExecutionError("app", "shared refs", err)
	require.ErrorContains(t, safeErr, "rollback")
	require.NotContains(t, safeErr.Error(), "original-shared-ref-canary")
	require.NotContains(t, safeErr.Error(), "rollback-shared-ref-canary")
	require.Equal(t, []uint64{1, 2}, store.addCalls)
	require.Equal(t, []uint64{1}, store.removeCalls)
}

func TestApplyEnvironment_TcaplusZoneRangeWithoutArtifactCheck(t *testing.T) {
	// 测试场景：托管 Tcaplus 组件只声明 zone_range（无 zone_ids），引用业务仓库与空间凭证。
	// 预期结果：环境服务不再校验 Tcaplus 制品与 zone_ids（改由插件拉包时校验），保存成功并写入组件。
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envStore := newMockEnvStore()
	instanceStore := &applyWriteCountingInstanceStore{
		mockComponentInstanceStore: newMockComponentInstanceStore(),
	}
	templateStore := newMockComponentTemplateStore()
	templateStore.templates["tpl"] = &model.ComponentTemplate{
		TemplateID: "tpl", Name: "tcaplus", Provider: "system",
		ComponentType: "tcaplus",
		Status:        model.StatusPublished, Enabled: true,
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(templateStore),
	)

	_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId: "space-1",
		YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: tcaplus_main
    componentRef: tcaplus
    provider: system
    instanceType: managed
    inputConfig:
      bk_biz_id: 639
      app_id: 440
      set_id: 2
      zone_range: {min: 10001, max: 10999}
      create_tables: true
      schema_source:
        type: bkrepo
        credential_id: cred-1
        project: game-proj
        repo: tcaplus-schema
        branch: main
        version: 1.0.0
        artifact: schema.tgz
`,
	})

	require.NoError(t, err)
	require.NotZero(t, instanceStore.writes)
}

func TestApplyEnvironmentReconcilesOutOfSyncAfterPendingChanges(t *testing.T) {
	for _, initialStatus := range []string{
		model.StatusOutOfSync,
		model.StatusUndeployed,
		model.StatusStopped,
		model.StatusFailed,
	} {
		t.Run(initialStatus, func(t *testing.T) {
			spaceStore := newMockSpaceStore()
			spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
			envStore := newMockEnvStore()
			environment := &model.Environment{
				BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
				SpaceID: "space-1", Name: "demo", Status: initialStatus,
			}
			envStore.envs[environment.EnvironmentID] = environment
			instanceStore := newMockComponentInstanceStore()
			instanceStore.instances["cmp"] = &model.ComponentInstance{
				BaseModel: model.BaseModel{ID: 20}, ComponentID: "cmp",
				EnvironmentID: &environment.ID, SpaceID: "space-1", Name: "mysql_main",
				TemplateID: "tpl", InstanceType: model.InstanceTypeManaged,
				InputConfig:       model.JSON(`{}`),
				HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
			}
			templateStore := newMockComponentTemplateStore()
			templateStore.templates["tpl"] = &model.ComponentTemplate{
				TemplateID: "tpl", Name: "mysql", Provider: "system",
				Status: model.StatusPublished, Enabled: true,
			}
			service := NewService(
				WithSpaceStore(spaceStore),
				WithEnvStore(envStore),
				WithComponentInstanceStore(instanceStore),
				WithComponentTemplateStore(templateStore),
			)

			_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
				SpaceId: "space-1", YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: mysql_main
    componentRef: mysql
    provider: system
    instanceType: managed
`,
			})

			require.NoError(t, err)
			expected := initialStatus
			if initialStatus == model.StatusOutOfSync {
				expected = model.StatusRunning
			}
			require.Equal(t, expected, environment.Status)
		})
	}
}

func TestApplyEnvironmentInfrastructureErrorsUseInternalCodeAndRedaction(t *testing.T) {
	t.Run("template store", func(t *testing.T) {
		spaceStore := newMockSpaceStore()
		spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
		service := NewService(
			WithSpaceStore(spaceStore),
			WithEnvStore(newMockEnvStore()),
			WithComponentInstanceStore(newMockComponentInstanceStore()),
			WithComponentTemplateStore(&errorTemplateCandidateStore{
				mockComponentTemplateStore: newMockComponentTemplateStore(),
			}),
		)
		_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId: "space-1", YamlContent: applySingleComponentYAML,
		})
		require.Equal(t, codes.Internal, grpcstatus.Code(err))
		require.NotContains(t, err.Error(), "template-secret-canary")
	})

	t.Run("dependency store", func(t *testing.T) {
		spaceStore := newMockSpaceStore()
		spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
		templateStore := newMockComponentTemplateStore()
		templateStore.templates["tpl"] = &model.ComponentTemplate{
			TemplateID: "tpl", Name: "mysql", Provider: "system",
			Status: model.StatusPublished, Enabled: true,
		}
		service := NewService(
			WithSpaceStore(spaceStore),
			WithEnvStore(newMockEnvStore()),
			WithComponentInstanceStore(&errorSpaceScopedInstanceStore{
				mockComponentInstanceStore: newMockComponentInstanceStore(),
			}),
			WithComponentTemplateStore(templateStore),
		)
		_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId: "space-1", YamlContent: applySingleComponentYAML,
		})
		require.Equal(t, codes.Internal, grpcstatus.Code(err))
		require.NotContains(t, err.Error(), "dependency-secret-canary")
	})
}

func TestApplyEnvironmentExecutesInOrderAndStopsAfterPartialFailure(t *testing.T) {
	run := func(t *testing.T, failOnUpdate bool) ([]string, *applyOrderInstanceStore, error) {
		t.Helper()
		events := make([]string, 0, 5)
		spaceStore := newMockSpaceStore()
		spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
		baseEnvStore := newMockEnvStore()
		environment := &model.Environment{
			BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
			SpaceID: "space-1", Name: "demo", DisplayName: "old",
			Status: model.StatusUndeployed,
		}
		baseEnvStore.envs[environment.EnvironmentID] = environment
		envStore := &applyOrderEnvStore{mockEnvStore: baseEnvStore, events: &events}
		baseInstanceStore := newMockComponentInstanceStore()
		envID := environment.ID
		baseInstanceStore.instances["cmp-update"] = &model.ComponentInstance{
			BaseModel: model.BaseModel{ID: 20}, ComponentID: "cmp-update",
			EnvironmentID: &envID, SpaceID: "space-1", Name: "update",
			TemplateID: "tpl", InstanceType: model.InstanceTypeManaged,
		}
		baseInstanceStore.instances["cmp-delete"] = &model.ComponentInstance{
			BaseModel: model.BaseModel{ID: 21}, ComponentID: "cmp-delete",
			EnvironmentID: &envID, SpaceID: "space-1", Name: "delete",
			TemplateID: "tpl", InstanceType: model.InstanceTypeManaged,
		}
		instanceStore := &applyOrderInstanceStore{
			mockComponentInstanceStore: baseInstanceStore,
			events:                     &events,
			failOnUpdate:               failOnUpdate,
		}
		templateStore := newMockComponentTemplateStore()
		templateStore.templates["tpl"] = &model.ComponentTemplate{
			TemplateID: "tpl", Name: "mysql", Provider: "system",
			Status: model.StatusPublished, Enabled: true,
		}
		service := NewService(
			WithSpaceStore(spaceStore),
			WithEnvStore(envStore),
			WithComponentInstanceStore(instanceStore),
			WithComponentTemplateStore(templateStore),
		)
		_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId: "space-1",
			YamlContent: `version: "1"
kind: Environment
metadata:
  name: demo
  displayName: new
components:
  - name: create
    componentRef: mysql
    provider: system
    instanceType: managed
    dependencies:
      - componentRef: update
        isRequired: true
  - name: update
    displayName: changed
    componentRef: mysql
    provider: system
    instanceType: managed
`,
		})
		return events, instanceStore, err
	}

	t.Run("success order", func(t *testing.T) {
		events, _, err := run(t, false)
		require.NoError(t, err)
		require.Equal(t, []string{"metadata", "create", "update", "delete"}, events)
	})
	t.Run("partial failure", func(t *testing.T) {
		events, store, err := run(t, true)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "execution-secret-canary")
		require.Equal(t, []string{"metadata", "create", "update"}, events)
		require.Len(t, store.instances, 3, "已成功 CREATE 的记录应保留，后续 DELETE 不执行")
		require.False(t, store.instances["cmp-delete"].HasPendingChanges)
		for _, instance := range store.instances {
			if instance.Name == "create" {
				require.JSONEq(
					t,
					`[{"component_id":"cmp-update","component_ref":"update","is_required":true}]`,
					string(instance.Dependencies),
				)
			}
		}
	})
}

func TestApplyEnvironmentRejectsComponentQuotaBeforeWrites(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{
		SpaceID: "space-1",
		Quota: model.SpaceQuota{
			MaxEnvironments: 10,
			MaxComponents:   1,
		},
		Statistics: model.SpaceStatistics{ComponentCount: 1},
	}
	envStore := newMockEnvStore()
	instanceStore := newMockComponentInstanceStore()
	templateStore := newMockComponentTemplateStore()
	templateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
		TemplateID: "tpl-mysql", Name: "mysql", Provider: "system",
		Status: model.StatusPublished, Enabled: true,
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(instanceStore),
		WithComponentTemplateStore(templateStore),
	)

	_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId:     "space-1",
		YamlContent: applySingleComponentYAML,
	})

	require.ErrorContains(t, err, "component quota")
	require.Empty(t, envStore.envs)
	require.Empty(t, instanceStore.instances)
	require.Zero(t, spaceStore.componentCountDeltaBySpace["space-1"])
}

func TestApplyEnvironmentPreflightMatrixHasZeroWritesAndTasks(t *testing.T) {
	tests := []struct {
		name                 string
		yamlContent          string
		existing             *model.ComponentInstance
		disableBoundTemplate bool
		addAmbiguousTemplate bool
	}{
		{
			name: "template identity conflict",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - {name: app, componentRef: redis, provider: system, instanceType: managed}
`,
			existing: &model.ComponentInstance{
				ComponentID: "cmp-app", Name: "app", TemplateID: "tpl-mysql",
				InstanceType: model.InstanceTypeManaged, InputConfig: model.JSON(`{}`),
			},
		},
		{
			name: "instance type conflict",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - {name: app, componentRef: mysql, provider: system, instanceType: derived}
`,
			existing: &model.ComponentInstance{
				ComponentID: "cmp-app", Name: "app", TemplateID: "tpl-mysql",
				InstanceType: model.InstanceTypeManaged, InputConfig: model.JSON(`{}`),
			},
		},
		{
			name: "duplicate hook name",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: app
    componentRef: mysql
    provider: system
    instanceType: managed
    hooks:
      - {name: notify, hookEvent: afterCreate, templateRef: http-hook, inputConfig: {url: "https://example.invalid"}}
      - {name: notify, hookEvent: afterUpdate, templateRef: http-hook, inputConfig: {url: "https://example.invalid"}}
`,
		},
		{
			name: "invalid hook schema",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: app
    componentRef: mysql
    provider: system
    instanceType: managed
    hooks:
      - {name: notify, hookEvent: afterCreate, templateRef: http-hook, inputConfig: {}}
`,
		},
		{
			name: "invalid hook variable reference",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: app
    componentRef: mysql
    provider: system
    instanceType: managed
    hooks:
      - name: notify
        hookEvent: afterCreate
        templateRef: http-hook
        inputConfig: {url: "{{ .missing.url }}"}
`,
		},
		{
			name: "missing dependency",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: app
    componentRef: mysql
    provider: system
    instanceType: managed
    dependencies:
      - {componentRef: missing, isRequired: true}
`,
		},
		{
			name: "dependency cycle",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components:
  - name: app-a
    componentRef: mysql
    provider: system
    instanceType: managed
    dependencies:
      - {componentRef: app-b, isRequired: true}
  - name: app-b
    componentRef: mysql
    provider: system
    instanceType: managed
    dependencies:
      - {componentRef: app-a, isRequired: true}
`,
		},
		{
			name:        "disabled bound template on unchanged",
			yamlContent: applySingleComponentYAML,
			existing: &model.ComponentInstance{
				ComponentID: "cmp-app", Name: "mysql_main", TemplateID: "tpl-mysql",
				InstanceType: model.InstanceTypeManaged, InputConfig: model.JSON(`{"size":"small"}`),
			},
			disableBoundTemplate: true,
		},
		{
			name: "disabled bound template on delete",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
			existing: &model.ComponentInstance{
				ComponentID: "cmp-app", Name: "app", TemplateID: "tpl-mysql",
				InstanceType: model.InstanceTypeManaged, InputConfig: model.JSON(`{}`),
			},
			disableBoundTemplate: true,
		},
		{
			name: "ambiguous bound template on delete",
			yamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
components: []
`,
			existing: &model.ComponentInstance{
				ComponentID: "cmp-app", Name: "app", TemplateID: "tpl-mysql",
				InstanceType: model.InstanceTypeManaged, InputConfig: model.JSON(`{}`),
			},
			addAmbiguousTemplate: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spaceStore := newMockSpaceStore()
			spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
			envStore := newMockEnvStore()
			environment := &model.Environment{
				BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
				SpaceID: "space-1", Name: "demo", Status: model.StatusStopped,
			}
			envStore.envs[environment.EnvironmentID] = environment
			baseStore := newMockComponentInstanceStore()
			if test.existing != nil {
				test.existing.EnvironmentID = &environment.ID
				baseStore.instances[test.existing.ComponentID] = test.existing
			}
			instanceStore := &applyWriteCountingInstanceStore{mockComponentInstanceStore: baseStore}
			templateStore := newMockComponentTemplateStore()
			templateStore.templates["tpl-mysql"] = &model.ComponentTemplate{
				TemplateID: "tpl-mysql", Name: "mysql", Provider: "system", ComponentType: "mysql",
				Status: model.StatusPublished, Enabled: true,
			}
			templateStore.templates["tpl-redis"] = &model.ComponentTemplate{
				TemplateID: "tpl-redis", Name: "redis", Provider: "system", ComponentType: "redis",
				Status: model.StatusPublished, Enabled: true,
			}
			if test.disableBoundTemplate {
				templateStore.templates["tpl-mysql"].Enabled = false
			}
			if test.addAmbiguousTemplate {
				templateStore.templates["tpl-mysql-duplicate"] = &model.ComponentTemplate{
					TemplateID: "tpl-mysql-duplicate", Name: "mysql", Provider: "system",
					ComponentType: "mysql", Status: model.StatusPublished, Enabled: true,
				}
			}
			taskClient := newMockTaskClient()
			service := NewService(
				WithSpaceStore(spaceStore),
				WithEnvStore(envStore),
				WithComponentInstanceStore(instanceStore),
				WithComponentTemplateStore(templateStore),
				WithTaskClient(taskClient),
				WithHookTemplateRegistry(testHookTemplateRegistry()),
			)

			_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
				SpaceId: "space-1", YamlContent: test.yamlContent,
			})

			require.Error(t, err)
			require.Zero(t, instanceStore.writes)
			require.Empty(t, taskClient.createCalls)
		})
	}
}

func TestApplyEnvironmentAuditContainsOnlySafeMetadata(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	auditHelper := audithelper.NewHelper(stub, applog.NewNop())
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envStore := newMockEnvStore()
	envStore.envs["env-1"] = &model.Environment{
		BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
		SpaceID: "space-1", Name: "demo", Status: model.StatusUndeployed,
		Labels: model.StringMap{"secret_id": "existing-label-secret-canary"},
	}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStore),
		WithComponentInstanceStore(newMockComponentInstanceStore()),
		WithComponentTemplateStore(newMockComponentTemplateStore()),
		WithAuditHelper(auditHelper),
	)
	ctx := testutil.MockContext("user-1", "alice", "Alice")
	yamlWithSecret := `version: "1"
kind: Environment
metadata:
  name: demo
  labels:
    secret_id: submitted-label-secret-canary
secret_id: audit-secret-canary
components: []
`

	response, err := service.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId:     "space-1",
		YamlContent: yamlWithSecret,
		DryRun:      true,
	})
	require.NoError(t, err)
	require.True(t, response.DryRun)

	waitAudit(t, stub.done)
	record := stub.last()
	require.NotNil(t, record)
	require.Equal(t, audithelper.ActionApply, record.GetAction())
	require.Equal(t, audithelper.ResultSuccess, record.GetResult())
	require.Equal(t, "demo", record.GetResourceName())
	require.NotContains(t, record.String(), "audit-secret-canary")
	require.NotContains(t, record.String(), "existing-label-secret-canary")
	require.NotContains(t, record.String(), "submitted-label-secret-canary")
	require.Equal(t, true, record.GetMetadata().GetFields()["dry_run"].GetBoolValue())
}

func TestApplyEnvironmentAuditRecordsManifestParseFailuresWithFallbackResource(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	service := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(newMockEnvStore()),
		WithComponentInstanceStore(newMockComponentInstanceStore()),
		WithComponentTemplateStore(newMockComponentTemplateStore()),
		WithAuditHelper(audithelper.NewHelper(stub, applog.NewNop())),
	)

	_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
		SpaceId:     "space-1",
		YamlContent: "not: valid: yaml: [",
	})

	require.Error(t, err)
	waitAudit(t, stub.done)
	record := stub.last()
	require.NotNil(t, record)
	require.Equal(t, audithelper.ResultFailed, record.GetResult())
	require.Equal(t, audithelper.ActionApply, record.GetAction())
	require.Equal(t, "space-1", record.GetResourceId())
	require.Equal(t, "未解析环境声明", record.GetResourceName())
	require.NotContains(t, record.String(), "not: valid: yaml")
}

func TestApplyEnvironmentAuditRecordsPreflightAndExecutionFailuresWithoutManifest(t *testing.T) {
	t.Run("preflight failure", func(t *testing.T) {
		stub := &auditStubClient{done: make(chan struct{}, 4)}
		spaceStore := newMockSpaceStore()
		spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
		service := NewService(
			WithSpaceStore(spaceStore),
			WithEnvStore(newMockEnvStore()),
			WithComponentInstanceStore(newMockComponentInstanceStore()),
			WithComponentTemplateStore(newMockComponentTemplateStore()),
			WithAuditHelper(audithelper.NewHelper(stub, applog.NewNop())),
		)
		_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId: "space-1",
			YamlContent: `version: "1"
kind: Environment
metadata: {name: demo}
secret_id: preflight-audit-canary
components:
  - name: missing_template
    componentRef: missing
    provider: system
    instanceType: managed
`,
		})
		require.Error(t, err)
		waitAudit(t, stub.done)
		record := stub.last()
		require.Equal(t, audithelper.ResultFailed, record.GetResult())
		require.Equal(t, audithelper.ActionApply, record.GetAction())
		require.Equal(t, "space-1/demo", record.GetResourceId())
		require.NotContains(t, record.String(), "preflight-audit-canary")
	})

	t.Run("execution failure", func(t *testing.T) {
		stub := &auditStubClient{done: make(chan struct{}, 4)}
		spaceStore := newMockSpaceStore()
		spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
		baseEnvStore := newMockEnvStore()
		baseEnvStore.envs["env-1"] = &model.Environment{
			BaseModel: model.BaseModel{ID: 10}, EnvironmentID: "env-1",
			SpaceID: "space-1", Name: "demo", DisplayName: "old",
			Status: model.StatusUndeployed,
		}
		service := NewService(
			WithSpaceStore(spaceStore),
			WithEnvStore(&errUpdateEnvStore{mockEnvStore: baseEnvStore}),
			WithComponentInstanceStore(newMockComponentInstanceStore()),
			WithComponentTemplateStore(newMockComponentTemplateStore()),
			WithAuditHelper(audithelper.NewHelper(stub, applog.NewNop())),
		)
		_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId: "space-1",
			YamlContent: `version: "1"
kind: Environment
metadata:
  name: demo
  displayName: new
secret_id: execution-audit-canary
components: []
`,
		})
		require.Error(t, err)
		waitAudit(t, stub.done)
		record := stub.last()
		require.Equal(t, audithelper.ResultFailed, record.GetResult())
		require.Equal(t, audithelper.ActionApply, record.GetAction())
		require.NotContains(t, record.String(), "execution-audit-canary")
	})
}

func TestApplyEnvironmentBcsProject(t *testing.T) {
	newService := func(envStore *mockEnvStore, extra ...ServiceOption) *Service {
		spaceStore := newMockSpaceStore()
		spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1", Name: "space"}
		opts := []ServiceOption{
			WithSpaceStore(spaceStore),
			WithEnvStore(envStore),
			WithComponentInstanceStore(newMockComponentInstanceStore()),
			WithComponentTemplateStore(newMockComponentTemplateStore()),
		}
		return NewService(append(opts, extra...)...)
	}
	applyYAML := func(metadataExtra string) string {
		return `version: "1"
kind: Environment
metadata:
  name: demo
` + metadataExtra + "components: []\n"
	}
	seedEnv := func(envStore *mockEnvStore, bcsProjectCode string) *model.Environment {
		environment := &model.Environment{
			BaseModel:      model.BaseModel{ID: 10},
			EnvironmentID:  "env-1",
			SpaceID:        "space-1",
			Name:           "demo",
			Status:         model.StatusUndeployed,
			BcsProjectCode: bcsProjectCode,
		}
		envStore.envs[environment.EnvironmentID] = environment
		return environment
	}

	t.Run("create with bound project writes bcs_project_code", func(t *testing.T) {
		envStore := newMockEnvStore()
		bcsStore := newStubSpaceBcsProjectStore(existingProject("space-1", "alpha", "Alpha"))
		service := newService(envStore, WithSpaceBcsProjectStore(bcsStore))

		response, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId:     "space-1",
			YamlContent: applyYAML("  bcsProject: alpha\n"),
		})
		require.NoError(t, err)
		require.Len(t, envStore.envs, 1)
		require.Equal(t, "alpha", envStore.envs[response.EnvironmentId].BcsProjectCode)
		require.Len(t, bcsStore.bindings["space-1"], 1)
	})

	t.Run("create omit leaves bcs_project_code empty", func(t *testing.T) {
		envStore := newMockEnvStore()
		service := newService(envStore)

		response, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId:     "space-1",
			YamlContent: applyYAML(""),
		})
		require.NoError(t, err)
		require.Len(t, envStore.envs, 1)
		require.Empty(t, envStore.envs[response.EnvironmentId].BcsProjectCode)
	})

	t.Run("create unbound project rejected and not persisted", func(t *testing.T) {
		envStore := newMockEnvStore()
		service := newService(envStore, WithSpaceBcsProjectStore(
			newStubSpaceBcsProjectStore(existingProject("space-1", "alpha", "Alpha")),
		))

		_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId:     "space-1",
			YamlContent: applyYAML("  bcsProject: not-bound\n"),
		})
		require.Equal(t, codes.InvalidArgument, grpcstatus.Code(err))
		require.ErrorContains(t, err, "未关联")
		require.Empty(t, envStore.envs)
	})

	t.Run("dry-run unbound project rejected and not persisted", func(t *testing.T) {
		envStore := newMockEnvStore()
		service := newService(envStore, WithSpaceBcsProjectStore(
			newStubSpaceBcsProjectStore(existingProject("space-1", "alpha", "Alpha")),
		))

		_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId:     "space-1",
			YamlContent: applyYAML("  bcsProject: not-bound\n"),
			DryRun:      true,
		})
		require.Equal(t, codes.InvalidArgument, grpcstatus.Code(err))
		require.ErrorContains(t, err, "未关联")
		require.Empty(t, envStore.envs)
	})

	t.Run("dry-run valid bound project succeeds without creating env", func(t *testing.T) {
		envStore := newMockEnvStore()
		service := newService(envStore, WithSpaceBcsProjectStore(
			newStubSpaceBcsProjectStore(existingProject("space-1", "alpha", "Alpha")),
		))

		response, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId:     "space-1",
			YamlContent: applyYAML("  bcsProject: alpha\n"),
			DryRun:      true,
		})
		require.NoError(t, err)
		require.True(t, response.DryRun)
		require.Empty(t, envStore.envs)
	})

	t.Run("existing matching value succeeds without rewrite", func(t *testing.T) {
		envStore := newMockEnvStore()
		environment := seedEnv(envStore, "alpha")
		service := newService(envStore)

		_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId:     "space-1",
			YamlContent: applyYAML("  bcsProject: alpha\n"),
		})
		require.NoError(t, err)
		require.Equal(t, "alpha", environment.BcsProjectCode)
	})

	t.Run("existing omit with empty env succeeds", func(t *testing.T) {
		envStore := newMockEnvStore()
		environment := seedEnv(envStore, "")
		service := newService(envStore)

		_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
			SpaceId:     "space-1",
			YamlContent: applyYAML(""),
		})
		require.NoError(t, err)
		require.Empty(t, environment.BcsProjectCode)
	})

	t.Run("existing mismatch rejected", func(t *testing.T) {
		cases := []struct {
			name          string
			stored        string
			metadataExtra string
			dryRun        bool
			wantUnchanged string
			wantMessage   string
		}{
			{
				name: "omit vs stored", stored: "alpha", metadataExtra: "", wantUnchanged: "alpha",
				wantMessage: `环境已绑定 BCS 项目 "alpha"，metadata.bcsProject 必须显式声明为该值`,
			},
			{
				name: "other code", stored: "alpha", metadataExtra: "  bcsProject: beta\n", wantUnchanged: "alpha",
				wantMessage: `metadata.bcsProject "beta" 与环境已绑定的 BCS 项目 "alpha" 不一致`,
			},
			{
				name: "value vs env empty", stored: "", metadataExtra: "  bcsProject: alpha\n", wantUnchanged: "",
				wantMessage: `暂不支持通过 manifest 为存量环境补绑`,
			},
			{
				name: "omit vs stored dry-run", stored: "alpha", metadataExtra: "", dryRun: true, wantUnchanged: "alpha",
				wantMessage: `metadata.bcsProject 必须显式声明为该值`,
			},
			{
				name: "other code dry-run", stored: "alpha", metadataExtra: "  bcsProject: beta\n",
				dryRun: true, wantUnchanged: "alpha", wantMessage: `不一致`,
			},
			{
				name: "value vs env empty dry-run", stored: "", metadataExtra: "  bcsProject: alpha\n",
				dryRun: true, wantUnchanged: "", wantMessage: `暂不支持通过 manifest 为存量环境补绑`,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				envStore := newMockEnvStore()
				environment := seedEnv(envStore, tc.stored)
				service := newService(envStore)

				_, err := service.ApplyEnvironment(context.Background(), &pb.ApplyEnvironmentRequest{
					SpaceId:     "space-1",
					YamlContent: applyYAML(tc.metadataExtra),
					DryRun:      tc.dryRun,
				})
				require.Equal(t, codes.InvalidArgument, grpcstatus.Code(err))
				require.NotContains(t, err.Error(), "未关联")
				require.ErrorContains(t, err, tc.wantMessage)
				require.Equal(t, tc.wantUnchanged, environment.BcsProjectCode)
				require.Equal(t, tc.wantUnchanged, envStore.envs[environment.EnvironmentID].BcsProjectCode)
			})
		}
	})
}
