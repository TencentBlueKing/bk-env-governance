// Package environment provides package functionality.
package environment

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/mysql"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
)

// --- mock embedders ---

type envStoreListOverride struct {
	*mockEnvStore
	bySpace map[string][]*model.Environment
}

func (e *envStoreListOverride) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *envStore.ListOptions,
) ([]*model.Environment, int64, error) {
	if e.bySpace != nil {
		if list, ok := e.bySpace[spaceID]; ok {
			return list, int64(len(list)), nil
		}
	}
	return []*model.Environment{}, 0, nil
}

type envStoreExistsOverride struct {
	*mockEnvStore
	exists map[string]bool
}

func (e *envStoreExistsOverride) Exists(ctx context.Context, spaceID, name string) (bool, error) {
	if e.exists != nil {
		return e.exists[spaceID+":"+name], nil
	}
	return e.mockEnvStore.Exists(ctx, spaceID, name)
}

type compCountOverride struct {
	*mockComponentInstanceStore
	byEnv map[uint64]int64
}

func (c *compCountOverride) CountByEnvironment(ctx context.Context, envID uint64) (int64, error) {
	if c.byEnv != nil {
		if v, ok := c.byEnv[envID]; ok {
			return v, nil
		}
	}
	return c.mockComponentInstanceStore.CountByEnvironment(ctx, envID)
}

type compListErrOverride struct {
	*mockComponentInstanceStore
	listErr error
}

func (c *compListErrOverride) ListByEnvironment(
	ctx context.Context,
	envID uint64,
	opts *componentStore.ListOptions,
) ([]*model.ComponentInstance, int64, error) {
	if c.listErr != nil {
		return nil, 0, c.listErr
	}
	return c.mockComponentInstanceStore.ListByEnvironment(ctx, envID, opts)
}

type spaceStoreErr struct {
	*mockSpaceStore
	getErr error
}

func (s *spaceStoreErr) GetBySpaceID(ctx context.Context, spaceID string) (*model.Space, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return s.mockSpaceStore.GetBySpaceID(ctx, spaceID)
}

// --- reconcile task client ---

type reconcileTaskClient struct {
	*mockTaskClient
	status       string
	statusByTask map[string]string
}

func (r *reconcileTaskClient) GetTask(
	ctx context.Context,
	in *taskpb.GetTaskRequest,
	opts ...grpc.CallOption,
) (*taskpb.GetTaskResponse, error) {
	st := ""
	if r.statusByTask != nil {
		st = r.statusByTask[in.TaskId]
	}
	if st == "" {
		st = r.status
	}
	if st == "" {
		st = "success"
	}
	return &taskpb.GetTaskResponse{Task: &taskpb.Task{TaskId: in.TaskId, Status: st}}, nil
}

func baseSpaceAndEnv() (*mockSpaceStore, *mockEnvStore, uint64) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{BaseModel: model.BaseModel{ID: 1}, SpaceID: "space-001"}
	envStoreInst := newMockEnvStore()
	envID := uint64(100)
	now := time.Now()
	envStoreInst.envs["env-001"] = &model.Environment{
		BaseModel:     model.BaseModel{ID: envID, CreatedAt: now, UpdatedAt: now},
		EnvironmentID: "env-001",
		SpaceID:       "space-001",
		Name:          "demo",
		Status:        model.StatusRunning,
		Type:          "blank",
	}
	return spaceStore, envStoreInst, envID
}

func TestNewHandler_WithAllOptions(t *testing.T) {
	spaceStore, envStoreInst, _ := baseSpaceAndEnv()
	comp := newMockComponentInstanceStore()
	tpl := newMockComponentTemplateStore()
	taskClient := newMockTaskClient()
	db := &mysql.Client{}

	h := NewHandler(envStoreInst, spaceStore, comp,
		WithHandlerComponentTemplateStore(tpl),
		WithHandlerDepValidator(depgraph.NewValidator()),
		WithHandlerDBClient(db),
		WithHandlerTaskClient(taskClient),
		WithHandlerSpaceBcsProjectStore(newStubSpaceBcsProjectStore()),
	)
	require.NotNil(t, h)
	require.NotNil(t, h.svc)
}

func TestNewService_WithTemplateStore(t *testing.T) {
	tpl := &mockEnvTemplateStore{}
	svc := NewService(WithTemplateStore(tpl), WithDBClient(&mysql.Client{}))
	require.NotNil(t, svc)
}

// mockEnvTemplateStore minimal stub for EnvironmentTemplateStore
type mockEnvTemplateStore struct{}

func (m *mockEnvTemplateStore) Create(ctx context.Context, env *model.EnvironmentTemplate) error {
	return nil
}
func (m *mockEnvTemplateStore) Get(ctx context.Context, id uint64) (*model.EnvironmentTemplate, error) {
	return nil, nil
}
func (m *mockEnvTemplateStore) GetByTemplateID(
	ctx context.Context,
	templateID string,
) (*model.EnvironmentTemplate, error) {
	return nil, nil
}
func (m *mockEnvTemplateStore) Update(ctx context.Context, env *model.EnvironmentTemplate) error {
	return nil
}
func (m *mockEnvTemplateStore) Delete(ctx context.Context, id uint64) error { return nil }
func (m *mockEnvTemplateStore) List(
	ctx context.Context,
	opts *envStore.ListOptions,
) ([]*model.EnvironmentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockEnvTemplateStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *envStore.ListOptions,
) ([]*model.EnvironmentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockEnvTemplateStore) ListPublished(
	ctx context.Context,
	opts *envStore.ListOptions,
) ([]*model.EnvironmentTemplate, int64, error) {
	return nil, 0, nil
}
func (m *mockEnvTemplateStore) UpdateStatus(ctx context.Context, id uint64, status string) error {
	return nil
}
func (m *mockEnvTemplateStore) IncrementUsageCount(ctx context.Context, id uint64) error { return nil }
func (m *mockEnvTemplateStore) Exists(ctx context.Context, templateID string) (bool, error) {
	return false, nil
}

var _ envStore.EnvironmentTemplateStore = (*mockEnvTemplateStore)(nil)

func TestHandler_AllMethods_CallService(t *testing.T) {
	spaceStore, envStoreInst, envID := baseSpaceAndEnv()
	comp := newMockComponentInstanceStore()
	tplStore := newMockComponentTemplateStore()
	taskClient := newMockTaskClient()

	h := NewHandler(envStoreInst, spaceStore, comp,
		WithHandlerComponentTemplateStore(tplStore),
		WithHandlerDepValidator(depgraph.NewValidator()),
		WithHandlerTaskClient(taskClient),
		WithHandlerSpaceBcsProjectStore(newStubSpaceBcsProjectStore()),
	)
	ctx := context.Background()

	t.Run("ArchiveEnvironment", func(t *testing.T) {
		envStoreInst.envs["env-001"].Status = model.StatusStopped
		err := h.ArchiveEnvironment(
			ctx,
			&pb.ArchiveEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
			&emptypb.Empty{},
		)
		require.NoError(t, err)
		envStoreInst.envs["env-001"].Status = model.StatusRunning
	})
	t.Run("CloneEnvironment", func(t *testing.T) {
		var rsp pb.CreateEnvironmentResponse
		require.NoError(t, h.CloneEnvironment(ctx, &pb.CloneEnvironmentRequest{}, &rsp))
	})
	t.Run("CreateEnvironment", func(t *testing.T) {
		var rsp pb.CreateEnvironmentResponse
		err := h.CreateEnvironment(
			ctx,
			&pb.CreateEnvironmentRequest{SpaceId: "space-001", Name: "new-env-abc", DisplayName: "N"},
			&rsp,
		)
		require.NoError(t, err)
	})
	t.Run("CreateEnvironmentFromTemplate", func(t *testing.T) {
		var rsp pb.CreateEnvironmentResponse
		require.Error(t, h.CreateEnvironmentFromTemplate(ctx, &pb.CreateEnvironmentFromTemplateRequest{}, &rsp))
	})
	t.Run("DeleteEnvironment", func(t *testing.T) {
		envStoreInst.envs["env-del"] = &model.Environment{
			BaseModel: model.BaseModel{ID: 200}, EnvironmentID: "env-del", SpaceID: "space-001", Status: model.StatusStopped,
		}
		require.NoError(
			t,
			h.DeleteEnvironment(
				ctx,
				&pb.DeleteEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-del"},
				&emptypb.Empty{},
			),
		)
		delete(envStoreInst.envs, "env-del")
	})
	t.Run("DeleteTemplate", func(t *testing.T) {
		require.Error(t, h.DeleteTemplate(ctx, &pb.DeleteTemplateRequest{}, &emptypb.Empty{}))
	})
	t.Run("PreviewDeploy", func(t *testing.T) {
		var rsp pb.PreviewDeployResponse
		require.NoError(
			t,
			h.PreviewDeploy(
				ctx,
				&pb.PreviewDeployRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
				&rsp,
			),
		)
	})
	t.Run("DeployEnvironment", func(t *testing.T) {
		var rsp pb.DeployEnvironmentResponse
		require.NoError(
			t,
			h.DeployEnvironment(
				ctx,
				&pb.DeployEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
				&rsp,
			),
		)
	})
	t.Run("DeprecateTemplate", func(t *testing.T) {
		require.NoError(t, h.DeprecateTemplate(ctx, &pb.DeprecateTemplateRequest{}, &emptypb.Empty{}))
	})
	t.Run("DestroyEnvironment", func(t *testing.T) {
		envStoreInst.envs["env-destroy"] = &model.Environment{
			BaseModel:     model.BaseModel{ID: 201},
			EnvironmentID: "env-destroy",
			SpaceID:       "space-001",
			Name:          "destroy-me",
			Status:        model.StatusUndeployed,
		}
		var rsp pb.DestroyEnvironmentResponse
		require.NoError(t, h.DestroyEnvironment(
			ctx,
			&pb.DestroyEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-destroy"},
			&rsp,
		))
		assert.True(t, rsp.Deleted)
		delete(envStoreInst.envs, "env-destroy")
	})
	t.Run("GetEnvironment", func(t *testing.T) {
		var rsp pb.GetEnvironmentResponse
		require.NoError(
			t,
			h.GetEnvironment(
				ctx,
				&pb.GetEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
				&rsp,
			),
		)
	})
	t.Run("GetEnvironmentStatistics", func(t *testing.T) {
		var rsp pb.GetEnvironmentStatisticsResponse
		require.NoError(t, h.GetEnvironmentStatistics(ctx, &pb.GetEnvironmentStatisticsRequest{}, &rsp))
	})
	t.Run("GetEnvironmentTopology", func(t *testing.T) {
		var rsp pb.GetEnvironmentTopologyResponse
		require.NoError(t, h.GetEnvironmentTopology(ctx, &pb.GetEnvironmentTopologyRequest{}, &rsp))
	})
	t.Run("GetTemplate", func(t *testing.T) {
		var rsp pb.GetTemplateResponse
		require.Error(t, h.GetTemplate(ctx, &pb.GetTemplateRequest{}, &rsp))
	})
	t.Run("ListEnvironmentComponents", func(t *testing.T) {
		var rsp pb.ListEnvironmentComponentsResponse
		require.NoError(t, h.ListEnvironmentComponents(ctx, &pb.ListEnvironmentComponentsRequest{}, &rsp))
	})
	t.Run("ListEnvironments", func(t *testing.T) {
		var rsp pb.ListEnvironmentsResponse
		require.NoError(t, h.ListEnvironments(ctx, &pb.ListEnvironmentsRequest{SpaceId: "space-001"}, &rsp))
	})
	t.Run("ListTemplates", func(t *testing.T) {
		var rsp pb.ListTemplatesResponse
		require.Error(t, h.ListTemplates(ctx, &pb.ListTemplatesRequest{}, &rsp))
	})
	t.Run("PublishTemplate", func(t *testing.T) {
		require.NoError(t, h.PublishTemplate(ctx, &pb.PublishTemplateRequest{}, &emptypb.Empty{}))
	})
	t.Run("RegisterTemplate", func(t *testing.T) {
		var rsp pb.RegisterTemplateResponse
		require.Error(t, h.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{}, &rsp))
	})
	t.Run("RestartEnvironment", func(t *testing.T) {
		comp.instances["c1"] = &model.ComponentInstance{
			ComponentID: "c1", EnvironmentID: &envID, Name: "x", Status: model.StatusRunning,
		}
		var rsp pb.RestartEnvironmentResponse
		err := h.RestartEnvironment(ctx, &pb.RestartEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"}, &rsp)
		require.NoError(t, err)
		delete(comp.instances, "c1")
		// Restart leaves env deploying; restore for subsequent subtests
		envStoreInst.envs["env-001"].Status = model.StatusRunning
		envStoreInst.envs["env-001"].ActiveTasks = nil
	})
	t.Run("SaveEnvironmentAsTemplate", func(t *testing.T) {
		var rsp pb.SaveEnvironmentAsTemplateResponse
		require.Error(t, h.SaveEnvironmentAsTemplate(ctx, &pb.SaveEnvironmentAsTemplateRequest{}, &rsp))
	})
	t.Run("SetTemplateEnabled", func(t *testing.T) {
		require.Error(t, h.SetTemplateEnabled(ctx, &pb.SetTemplateEnabledRequest{}, &emptypb.Empty{}))
	})
	t.Run("StopEnvironment", func(t *testing.T) {
		envStoreInst.envs["env-001"].Status = model.StatusRunning
		envStoreInst.envs["env-001"].ActiveTasks = nil
		comp.instances["s1"] = &model.ComponentInstance{
			ComponentID: "s1", EnvironmentID: &envID, Name: "y", Status: model.StatusRunning,
		}
		var rsp pb.StopEnvironmentResponse
		err := h.StopEnvironment(ctx, &pb.StopEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"}, &rsp)
		require.NoError(t, err)
		delete(comp.instances, "s1")
	})
	t.Run("SyncEnvironmentStatus", func(t *testing.T) {
		var rsp pb.SyncEnvironmentStatusResponse
		require.NoError(t, h.SyncEnvironmentStatus(ctx, &pb.SyncEnvironmentStatusRequest{}, &rsp))
	})
	t.Run("UnarchiveEnvironment", func(t *testing.T) {
		envStoreInst.envs["env-001"].Status = model.StatusArchived
		envStoreInst.envs["env-001"].ActiveTasks = nil
		err := h.UnarchiveEnvironment(
			ctx,
			&pb.UnarchiveEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
			&emptypb.Empty{},
		)
		require.NoError(t, err)
		envStoreInst.envs["env-001"].Status = model.StatusRunning
	})
	t.Run("UpdateEnvironment", func(t *testing.T) {
		var rsp pb.UpdateEnvironmentResponse
		require.NoError(t, h.UpdateEnvironment(ctx, &pb.UpdateEnvironmentRequest{
			SpaceId: "space-001", EnvironmentId: "env-001", DisplayName: "U",
		}, &rsp))
	})
	t.Run("UpdateTemplate", func(t *testing.T) {
		var rsp pb.UpdateTemplateResponse
		require.Error(t, h.UpdateTemplate(ctx, &pb.UpdateTemplateRequest{}, &rsp))
	})
	t.Run("SaveCanvas", func(t *testing.T) {
		tplStore.templates["tpl-a"] = &model.ComponentTemplate{
			TemplateID:    "tpl-a",
			Status:        model.StatusPublished,
			Enabled:       true,
			ComponentType: "mysql",
			Category:      "db",
			Version:       "1",
		}
		st, _ := structpb.NewStruct(map[string]interface{}{"port": float64(3306)})
		var rsp pb.SaveCanvasResponse
		err := h.SaveCanvas(ctx, &pb.SaveCanvasRequest{
			SpaceId: "space-001", EnvironmentId: "env-001",
			Components: []*pb.CanvasComponentSpec{{
				TemplateId: "tpl-a", Name: "db", ComponentRef: "db",
				InputConfig: st,
			}},
		}, &rsp)
		require.NoError(t, err)
	})
	t.Run("ExportEnvironment", func(t *testing.T) {
		var rsp pb.ExportEnvironmentResponse
		require.NoError(t, h.ExportEnvironment(ctx, &pb.ExportEnvironmentRequest{
			SpaceId: "space-001", EnvironmentId: "env-001", ManifestVersion: manifestVersion1,
		}, &rsp))
		assert.NotEmpty(t, rsp.YamlContent)
	})
	t.Run("ApplyEnvironment", func(t *testing.T) {
		var rsp pb.ApplyEnvironmentResponse
		require.NoError(t, h.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
			SpaceId:     "space-001",
			DryRun:      true,
			YamlContent: "version: \"1\"\nkind: Environment\nmetadata:\n  name: env\ncomponents: []\n",
		}, &rsp))
		assert.True(t, rsp.DryRun)
	})
	t.Run("GetPendingChanges", func(t *testing.T) {
		var rsp pb.GetPendingChangesResponse
		require.NoError(
			t,
			h.GetPendingChanges(
				ctx,
				&pb.GetPendingChangesRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
				&rsp,
			),
		)
	})
	t.Run("DiscardConfigDraft", func(t *testing.T) {
		var rsp pb.DiscardConfigDraftResponse
		require.NoError(
			t,
			h.DiscardConfigDraft(
				ctx,
				&pb.DiscardConfigDraftRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
				&rsp,
			),
		)
	})
}

func TestService_CreateEnvironment_ValidationErrors(t *testing.T) {
	svc := NewService(WithSpaceStore(newMockSpaceStore()), WithEnvStore(newMockEnvStore()))
	ctx := context.Background()

	_, err := svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{Name: ""})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, grpcstatus.Code(err))

	_, err = svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{Name: "Invalid_Name", SpaceId: "s"})
	require.Error(t, err)

	_, err = svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{Name: "valid-name", SpaceId: ""})
	require.Error(t, err)

	_, err = svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{Name: "valid-name", SpaceId: "missing-space"})
	require.Error(t, err)
	assert.Equal(t, codes.NotFound, grpcstatus.Code(err))
}

func TestService_CreateEnvironment_AlreadyExists(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{BaseModel: model.BaseModel{ID: 1}, SpaceID: "space-001"}
	base := newMockEnvStore()
	envWrap := &envStoreExistsOverride{mockEnvStore: base, exists: map[string]bool{"space-001:dup": true}}
	svc := NewService(WithSpaceStore(spaceStore), WithEnvStore(envWrap))
	_, err := svc.CreateEnvironment(context.Background(), &pb.CreateEnvironmentRequest{SpaceId: "space-001", Name: "dup"})
	require.Error(t, err)
	assert.Equal(t, codes.AlreadyExists, grpcstatus.Code(err))
}

func TestService_ListEnvironments_WithSortAndFilters(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-001"] = &model.Space{BaseModel: model.BaseModel{ID: 1}, SpaceID: "space-001"}
	base := newMockEnvStore()
	listed := []*model.Environment{{Name: "a", EnvironmentID: "e1", SpaceID: "space-001"}}
	envWrap := &envStoreListOverride{mockEnvStore: base, bySpace: map[string][]*model.Environment{"space-001": listed}}
	svc := NewService(WithSpaceStore(spaceStore), WithEnvStore(envWrap))
	resp, err := svc.ListEnvironments(context.Background(), &pb.ListEnvironmentsRequest{
		SpaceId: "space-001", Page: 1, PageSize: 10, Status: "running", Type: "blank", Keyword: "a",
		SortBy: "name", SortOrder: "asc",
	})
	require.NoError(t, err)
	assert.Len(t, resp.Environments, 1)
}

func TestService_GetEnvironment_ReconcileSuccess(t *testing.T) {
	spaceStore, envStoreInst, envID := baseSpaceAndEnv()
	comp := newMockComponentInstanceStore()
	rt := &reconcileTaskClient{mockTaskClient: newMockTaskClient(), status: "success"}
	svc := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInst),
		WithComponentInstanceStore(comp),
		WithDepValidator(depgraph.NewValidator()),
		WithTaskClient(rt),
	)
	env := envStoreInst.envs["env-001"]
	env.Status = model.StatusDeploying
	env.ActiveTasks = model.ActiveTaskSlice{{TaskID: "task-1", TaskType: model.TaskTypeSync}}

	_, err := svc.GetEnvironment(
		context.Background(),
		&pb.GetEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
	)
	require.NoError(t, err)
	assert.Equal(t, model.StatusRunning, env.Status)
	assert.Nil(t, env.ActiveTasks)

	// stopping -> undeployed
	env.Status = model.StatusStopping
	env.ActiveTasks = model.ActiveTaskSlice{{TaskID: "task-2", TaskType: model.TaskTypeDelete}}
	_, err = svc.GetEnvironment(
		context.Background(),
		&pb.GetEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
	)
	require.NoError(t, err)
	assert.Equal(t, model.StatusUndeployed, env.Status)
	_ = envID
}

func TestService_GetEnvironment_ReconcileFailed(t *testing.T) {
	spaceStore, envStoreInst, _ := baseSpaceAndEnv()
	comp := newMockComponentInstanceStore()
	rt := &reconcileTaskClient{mockTaskClient: newMockTaskClient(), status: "failed"}
	svc := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInst),
		WithComponentInstanceStore(comp),
		WithTaskClient(rt),
	)
	env := envStoreInst.envs["env-001"]
	env.Status = model.StatusDeploying
	env.ActiveTasks = model.ActiveTaskSlice{{TaskID: "t1", TaskType: model.TaskTypeSync}}

	_, err := svc.GetEnvironment(
		context.Background(),
		&pb.GetEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
	)
	require.NoError(t, err)
	assert.Equal(t, model.StatusFailed, env.Status)
}

func TestService_GetEnvironment_ReconcileDeleteFailedWhileSyncInit(t *testing.T) {
	spaceStore, envStoreInst, _ := baseSpaceAndEnv()
	comp := newMockComponentInstanceStore()
	rt := &reconcileTaskClient{
		mockTaskClient: newMockTaskClient(),
		statusByTask: map[string]string{
			"delete-task": "failed",
			"sync-task":   "init",
		},
	}
	svc := NewService(
		WithSpaceStore(spaceStore),
		WithEnvStore(envStoreInst),
		WithComponentInstanceStore(comp),
		WithTaskClient(rt),
	)
	env := envStoreInst.envs["env-001"]
	env.Status = model.StatusDeploying
	env.ActiveTasks = model.ActiveTaskSlice{
		{TaskID: "delete-task", TaskType: model.TaskTypeDelete},
		{TaskID: "sync-task", TaskType: model.TaskTypeSync},
	}

	_, err := svc.GetEnvironment(
		context.Background(),
		&pb.GetEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
	)
	require.NoError(t, err)
	assert.Equal(t, model.StatusFailed, env.Status)
	assert.Nil(t, env.ActiveTasks)
}

func TestService_GetEnvironment_ListComponentsError(t *testing.T) {
	spaceStore, envStoreInst, envID := baseSpaceAndEnv()
	inner := newMockComponentInstanceStore()
	comp := &compListErrOverride{mockComponentInstanceStore: inner, listErr: errors.New("db down")}
	svc := NewService(WithSpaceStore(spaceStore), WithEnvStore(envStoreInst), WithComponentInstanceStore(comp))
	_, err := svc.GetEnvironment(
		context.Background(),
		&pb.GetEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
	)
	require.Error(t, err)
	assert.Equal(t, codes.Internal, grpcstatus.Code(err))
	_ = envID
}

func TestService_DeleteEnvironment_HasComponents(t *testing.T) {
	spaceStore, envStoreInst, envID := baseSpaceAndEnv()
	inner := newMockComponentInstanceStore()
	comp := &compCountOverride{mockComponentInstanceStore: inner, byEnv: map[uint64]int64{envID: 3}}
	svc := NewService(WithSpaceStore(spaceStore), WithEnvStore(envStoreInst), WithComponentInstanceStore(comp))
	err := svc.DeleteEnvironment(
		context.Background(),
		&pb.DeleteEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
	)
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, grpcstatus.Code(err))
}

func TestService_ResolveSpace_InternalError(t *testing.T) {
	base := newMockSpaceStore()
	ss := &spaceStoreErr{mockSpaceStore: base, getErr: errors.New("db")}
	svc := NewService(WithSpaceStore(ss), WithEnvStore(newMockEnvStore()))
	_, err := svc.ListEnvironments(context.Background(), &pb.ListEnvironmentsRequest{SpaceId: "x"})
	require.Error(t, err)
	assert.Equal(t, codes.Internal, grpcstatus.Code(err))
}

func TestCreateTaskViaClient_NilClient(t *testing.T) {
	_, err := createTaskViaClient(context.Background(), nil, "n", "d", "t", nil, nil)
	require.Error(t, err)
}

func TestCreateTaskViaClient_InvalidVariables(t *testing.T) {
	mc := newMockTaskClient()
	bad := map[string]interface{}{"ch": make(chan int)}
	_, err := createTaskViaClient(context.Background(), mc, "n", "d", "t", nil, bad)
	require.Error(t, err)
}

func TestStartTaskViaClient_NilClient(t *testing.T) {
	require.Error(t, startTaskViaClient(context.Background(), nil, "id"))
}

func TestToGRPCError_AllBranches(t *testing.T) {
	assert.Nil(t, toGRPCError(nil))
	st, ok := grpcstatus.FromError(toGRPCError(ErrEnvironmentNotFound))
	require.True(t, ok)
	assert.Equal(t, codes.NotFound, st.Code())

	st, _ = grpcstatus.FromError(toGRPCError(ErrEnvironmentExists))
	assert.Equal(t, codes.AlreadyExists, st.Code())

	st, _ = grpcstatus.FromError(toGRPCError(ErrHasComponents))
	assert.Equal(t, codes.FailedPrecondition, st.Code())

	st, _ = grpcstatus.FromError(toGRPCError(ErrNameRequired))
	assert.Equal(t, codes.InvalidArgument, st.Code())

	st, _ = grpcstatus.FromError(toGRPCError(ErrSpaceMismatch))
	assert.Equal(t, codes.PermissionDenied, st.Code())

	st, _ = grpcstatus.FromError(toGRPCError(errors.New("other")))
	assert.Equal(t, codes.Internal, st.Code())
}

func TestShouldPrunePendingRemoveInstance(t *testing.T) {
	assert.False(t, shouldPrunePendingRemoveInstance(nil))
	assert.False(t, shouldPrunePendingRemoveInstance(&model.ComponentInstance{}))
	inst := &model.ComponentInstance{
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
		InstanceType: model.InstanceTypeImported,
	}
	assert.True(t, shouldPrunePendingRemoveInstance(inst))
	// Status=undeployed + empty InputConfig/OutputValues: should prune (unchanged behavior)
	inst2 := &model.ComponentInstance{
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
		Status: model.StatusUndeployed,
	}
	assert.True(t, shouldPrunePendingRemoveInstance(inst2))
	// Status=failed + empty InputConfig/OutputValues: should prune (bug fix target)
	inst3 := &model.ComponentInstance{
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
		Status: model.StatusFailed,
	}
	assert.True(t, shouldPrunePendingRemoveInstance(inst3))
	// Status=failed + non-empty InputConfig: should NOT prune (deployed resource exists)
	inst4 := &model.ComponentInstance{
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
		Status:      model.StatusFailed,
		InputConfig: model.JSON(`{"host":"db.example.com"}`),
	}
	assert.False(t, shouldPrunePendingRemoveInstance(inst4))
	// Status=failed + empty InputConfig but non-empty OutputValues: should NOT prune (partial resource may exist)
	inst5 := &model.ComponentInstance{
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
		Status:       model.StatusFailed,
		OutputValues: model.JSON(`{"resource_id":"res-123"}`),
	}
	assert.False(t, shouldPrunePendingRemoveInstance(inst5))

	// Imported + beforeDelete hook: should NOT prune (hooks must run via noop delete + hook chain)
	instImportedBD := &model.ComponentInstance{
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
		InstanceType: model.InstanceTypeImported,
		InputConfig:  model.JSON(`{"hooks":[{"name":"hk-bd","hookEvent":"beforeDelete","templateRef":"tmpl-bd","orderIndex":0}]}`),
	}
	assert.False(t, shouldPrunePendingRemoveInstance(instImportedBD), "imported with beforeDelete hook should NOT be pruned")

	// Imported + afterDelete hook: should NOT prune
	instImportedAD := &model.ComponentInstance{
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
		InstanceType: model.InstanceTypeImported,
		InputConfig:  model.JSON(`{"hooks":[{"name":"hk-ad","hookEvent":"afterDelete","templateRef":"tmpl-ad","orderIndex":0}]}`),
	}
	assert.False(t, shouldPrunePendingRemoveInstance(instImportedAD), "imported with afterDelete hook should NOT be pruned")

	// Imported + only afterCreate hook (not a delete hook): should still prune
	instImportedAC := &model.ComponentInstance{
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
		InstanceType: model.InstanceTypeImported,
		InputConfig:  model.JSON(`{"hooks":[{"name":"hk-ac","hookEvent":"afterCreate","templateRef":"tmpl-ac","orderIndex":0}]}`),
	}
	assert.True(t, shouldPrunePendingRemoveInstance(instImportedAC), "imported with only non-delete hooks should still be pruned")
}

func TestResolveInstanceType(t *testing.T) {
	assert.Equal(t, "managed", resolveInstanceType(""))
	assert.Equal(t, "custom", resolveInstanceType("custom"))
}

func TestTruncateString(t *testing.T) {
	assert.Equal(t, "hi", truncateString("hi", 10))
	long := strings.Repeat("z", 120)
	out := truncateString(long, 100)
	assert.Len(t, out, 103)
	assert.True(t, strings.HasSuffix(out, "..."))
}

func TestLogCanvasChanges_Structured(t *testing.T) {
	logCanvasChanges(context.Background(), "env-x", "user-1", []*ComponentChangeDetail{
		{
			ComponentID: "c1", Name: "n", Operation: pb.CanvasOperation_CANVAS_OPERATION_UPDATE,
			FieldChanges: []*FieldChange{{
				FieldPath: "x", OldValue: strings.Repeat("o", 150), NewValue: "n",
			}},
		},
	})
}

func TestService_PreviewDeploy_ConfigDiffBranch(t *testing.T) {
	spaceStore, envStoreInst, envID := baseSpaceAndEnv()
	comp := newMockComponentInstanceStore()
	comp.instances["pc1"] = &model.ComponentInstance{
		ComponentID: "pc1", EnvironmentID: &envID, Name: "mysql",
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeConfigUpdate,
		InputConfig:   model.JSON(`{"a":1}`),
		DesiredConfig: model.JSON(`{"a":2}`),
	}
	svc := NewService(WithSpaceStore(spaceStore), WithEnvStore(envStoreInst), WithComponentInstanceStore(comp))
	resp, err := svc.PreviewDeploy(
		context.Background(),
		&pb.PreviewDeployRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
	)
	require.NoError(t, err)
	require.Len(t, resp.Changes, 1)
	assert.NotNil(t, resp.Changes[0].Diff)
}

func TestService_DeployEnvironment_PruneAndEmpty(t *testing.T) {
	spaceStore, envStoreInst, envID := baseSpaceAndEnv()
	comp := newMockComponentInstanceStore()
	comp.instances["pr"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "pr",
		EnvironmentID:     &envID,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		Status:            model.StatusUndeployed,
	}
	taskClient := newMockTaskClient()
	svc := NewService(
		WithSpaceStore(spaceStore), WithEnvStore(envStoreInst),
		WithComponentInstanceStore(comp), WithTaskClient(taskClient),
	)
	_, err := svc.DeployEnvironment(
		context.Background(),
		&pb.DeployEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
	)
	require.NoError(t, err)
}

func TestService_RestartEnvironment_NoComponents(t *testing.T) {
	spaceStore, envStoreInst, _ := baseSpaceAndEnv()
	svc := NewService(
		WithSpaceStore(spaceStore), WithEnvStore(envStoreInst),
		WithComponentInstanceStore(newMockComponentInstanceStore()), WithTaskClient(newMockTaskClient()),
	)
	_, err := svc.RestartEnvironment(
		context.Background(),
		&pb.RestartEnvironmentRequest{SpaceId: "space-001", EnvironmentId: "env-001"},
	)
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, grpcstatus.Code(err))
}

func TestCreateTaskViaClient_NilTaskInResponse(t *testing.T) {
	badClient := &taskClientNilTask{}
	_, err := createTaskViaClient(context.Background(), badClient, "n", "d", "t", nil, nil)
	require.Error(t, err)
}

type taskClientNilTask struct{}

func (taskClientNilTask) CreateTask(
	ctx context.Context,
	in *taskpb.CreateTaskRequest,
	opts ...grpc.CallOption,
) (*taskpb.CreateTaskResponse, error) {
	return &taskpb.CreateTaskResponse{Task: nil}, nil
}
func (taskClientNilTask) StartTask(
	ctx context.Context,
	in *taskpb.StartTaskRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}
func (taskClientNilTask) GetTask(
	ctx context.Context,
	in *taskpb.GetTaskRequest,
	opts ...grpc.CallOption,
) (*taskpb.GetTaskResponse, error) {
	return &taskpb.GetTaskResponse{}, nil
}
func (taskClientNilTask) ListTasks(
	ctx context.Context,
	in *taskpb.ListTasksRequest,
	opts ...grpc.CallOption,
) (*taskpb.ListTasksResponse, error) {
	return &taskpb.ListTasksResponse{}, nil
}
func (taskClientNilTask) CancelTask(
	ctx context.Context,
	in *taskpb.CancelTaskRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}
func (taskClientNilTask) PauseTask(
	ctx context.Context,
	in *taskpb.PauseTaskRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}
func (taskClientNilTask) ResumeTask(
	ctx context.Context,
	in *taskpb.ResumeTaskRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}
func (taskClientNilTask) RetryTask(
	ctx context.Context,
	in *taskpb.RetryTaskRequest,
	opts ...grpc.CallOption,
) (*taskpb.RetryTaskResponse, error) {
	return &taskpb.RetryTaskResponse{}, nil
}
func (taskClientNilTask) RollbackTask(
	ctx context.Context,
	in *taskpb.RollbackTaskRequest,
	opts ...grpc.CallOption,
) (*taskpb.RollbackTaskResponse, error) {
	return &taskpb.RollbackTaskResponse{}, nil
}

var _ taskpb.TaskServiceClient = (*taskClientNilTask)(nil)
