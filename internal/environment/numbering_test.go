package environment

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
	"gorm.io/gorm"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type stubTaskClientForNumbering struct {
	taskpb.TaskServiceClient
	createErr error
	created   int
}

func (c *stubTaskClientForNumbering) CreateTask(
	_ context.Context,
	_ *taskpb.CreateTaskRequest,
	_ ...grpc.CallOption,
) (*taskpb.CreateTaskResponse, error) {
	if c.createErr != nil {
		return nil, c.createErr
	}
	c.created++
	return &taskpb.CreateTaskResponse{Task: &taskpb.Task{TaskId: "task-num-1"}}, nil
}

func (c *stubTaskClientForNumbering) StartTask(
	_ context.Context,
	_ *taskpb.StartTaskRequest,
	_ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

func (c *stubTaskClientForNumbering) GetTask(
	_ context.Context,
	req *taskpb.GetTaskRequest,
	_ ...grpc.CallOption,
) (*taskpb.GetTaskResponse, error) {
	return &taskpb.GetTaskResponse{Task: &taskpb.Task{TaskId: req.GetTaskId(), Status: "running"}}, nil
}

func setupEnvNumberingServiceFixture(t *testing.T) (
	*Service,
	envStore.EnvironmentNumberingStore,
	componentStore.ComponentInstanceStore,
	*stubTaskClientForNumbering,
	*gorm.DB,
) {
	t.Helper()
	db := testutil.SetupTestDB(
		t,
		&model.Space{},
		&model.Environment{},
		&model.SpaceEnvironmentNumbering{},
		&model.EnvironmentNumberRange{},
		&model.EnvironmentNumberBinding{},
		&model.EnvironmentNumberBindingHistory{},
		&model.ComponentInstance{},
		&model.ComponentTemplate{},
	)
	spStore := spacestore.NewMySQLStore(db)
	eStore := envStore.NewMySQLEnvironmentStore(db)
	numStore := envStore.NewMySQLEnvironmentNumberingStore(db)
	compStore := componentStore.NewMySQLComponentInstanceStore(db)
	tmplStore := componentStore.NewMySQLComponentTemplateStore(db)

	require.NoError(t, spStore.Create(context.Background(), &model.Space{
		SpaceID: "space-sgame",
		Name:    "sgame",
		Status:  model.StatusActive,
		Owner:   "sheenwang",
	}))
	require.NoError(t, tmplStore.Create(context.Background(), &model.ComponentTemplate{
		TemplateID:    "tpl-app",
		Name:          "binary-app",
		DisplayName:   "Binary App",
		Version:       "1.0.0",
		Category:      model.CategoryApplication,
		Provider:      "system",
		ComponentType: "binary_app",
		Layer:         "application",
		Status:        model.StatusPublished,
		Enabled:       true,
	}))

	tc := &stubTaskClientForNumbering{}
	svc := NewService(
		WithEnvStore(eStore),
		WithSpaceStore(spStore),
		WithNumberingStore(numStore),
		WithComponentInstanceStore(compStore),
		WithComponentTemplateStore(tmplStore),
		WithTaskClient(tc),
	)
	return svc, numStore, compStore, tc, db
}

func TestEnvironmentService_Numbering_FullLifecycle(t *testing.T) {
	ctx := testutil.MockContext("sheenwang", "sheenwang", "Sheen")
	svc, numStore, compStore, tc, _ := setupEnvNumberingServiceFixture(t)

	// 1. 空间未开启开关时：普通环境可创建，带 numbering.count 的创建被拒绝
	plainResp, err := svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
		SpaceId:     "space-sgame",
		Name:        "plain-env",
		DisplayName: "Plain Env",
	})
	require.NoError(t, err)
	assert.Nil(t, plainResp.GetEnvironment().GetNumbering())

	_, err = svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
		SpaceId:     "space-sgame",
		Name:        "num-env-fail",
		DisplayName: "Fail Env",
		Numbering:   &pb.EnvironmentNumberingSpec{Count: 4},
	})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))

	// 2. 开启空间编号开关并登记号段 10000~10005（共 6 个号）
	_, err = numStore.UpsertSpaceConfig(ctx, envStore.UpdateSpaceNumberingParams{
		SpaceID:   "space-sgame",
		Enabled:   true,
		MaxCount:  32,
		UpdatedBy: "admin",
	})
	require.NoError(t, err)
	_, err = numStore.CreateRange(ctx, envStore.CreateNumberRangeParams{
		SpaceID:     "space-sgame",
		StartNumber: 10000,
		EndNumber:   10005,
		Operator:    "admin",
	})
	require.NoError(t, err)

	// 3. 创建带 numbering.count=4 的环境 -> PENDING 且未消耗号段
	createResp, err := svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
		SpaceId:     "space-sgame",
		Name:        "sgame-01",
		DisplayName: "Sgame 01",
		Numbering:   &pb.EnvironmentNumberingSpec{Count: 4},
	})
	require.NoError(t, err)
	envID := createResp.GetEnvironment().GetEnvironmentId()
	require.NotNil(t, createResp.GetEnvironment().GetNumbering())
	assert.Equal(t, model.NumberingStatusPending, createResp.GetEnvironment().GetNumbering().GetStatus())
	assert.Equal(t, int32(4), createResp.GetEnvironment().GetNumbering().GetRequestedCount())
	assert.Nil(t, createResp.GetEnvironment().GetNumbering().Number)

	// 空画布发布不分配编号，保持 PENDING
	_, err = svc.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: envID,
	})
	require.NoError(t, err)
	overview, err := numStore.GetSpaceOverview(ctx, "space-sgame")
	require.NoError(t, err)
	assert.Equal(t, int64(0), overview.Summary.AllocatedCount)

	// 4. 添加一个引用 .__env.number 的待部署组件，PreviewDeploy 返回 PENDING 预览且校验通过
	envRow, err := svc.envStore.GetByEnvironmentID(ctx, envID)
	require.NoError(t, err)
	cfgBytes, _ := json.Marshal(map[string]any{"env_id": "{{ .__env.number }}"})
	require.NoError(t, compStore.Create(ctx, &model.ComponentInstance{
		ComponentID:       "cmp-app-1",
		SpaceID:           "space-sgame",
		EnvironmentID:     &envRow.ID,
		TemplateID:        "tpl-app",
		Name:              "game_app",
		ComponentType:     "binary_app",
		InstanceType:      model.InstanceTypeManaged,
		DesiredConfig:     cfgBytes,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Status:            model.StatusUndeployed,
	}))

	previewResp, err := svc.PreviewDeploy(ctx, &pb.PreviewDeployRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: envID,
	})
	require.NoError(t, err)
	require.NotNil(t, previewResp.GetNumbering())
	assert.Equal(t, model.NumberingStatusPending, previewResp.GetNumbering().GetStatus())

	// 5. 首次有效发布遇到 CreateTask 失败 -> 编号已提交绑定（10000~10003），重试发布幂等复用不双扣
	tc.createErr = errors.New("task-server transient error")
	_, err = svc.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: envID,
	})
	require.Error(t, err)

	// 重试发布成功，复用 10000~10003
	tc.createErr = nil
	deployResp, err := svc.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: envID,
	})
	require.NoError(t, err)
	require.NotNil(t, deployResp.GetEnvironment().GetNumbering())
	assert.Equal(t, model.NumberingStatusBound, deployResp.GetEnvironment().GetNumbering().GetStatus())
	assert.Equal(t, int32(10000), deployResp.GetEnvironment().GetNumbering().GetNumber())
	assert.Equal(t, []int32{10000, 10001, 10002, 10003}, deployResp.GetEnvironment().GetNumbering().GetNumbers())

	// GetEnvironment & ListEnvironments 均返回 BOUND 编号
	getResp, err := svc.GetEnvironment(ctx, &pb.GetEnvironmentRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: envID,
	})
	require.NoError(t, err)
	assert.Equal(t, int32(10000), getResp.GetEnvironment().GetNumbering().GetNumber())

	// 6. 剩余 2 个号，创建新环境申请 4 个号 -> PreviewDeploy 返回 RESOURCE_EXHAUSTED
	env2Resp, err := svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
		SpaceId:     "space-sgame",
		Name:        "sgame-02",
		DisplayName: "Sgame 02",
		Numbering:   &pb.EnvironmentNumberingSpec{Count: 4},
	})
	require.NoError(t, err)
	env2Row, err := svc.envStore.GetByEnvironmentID(ctx, env2Resp.GetEnvironment().GetEnvironmentId())
	require.NoError(t, err)
	require.NoError(t, compStore.Create(ctx, &model.ComponentInstance{
		ComponentID:       "cmp-app-2",
		SpaceID:           "space-sgame",
		EnvironmentID:     &env2Row.ID,
		TemplateID:        "tpl-app",
		Name:              "game_app",
		ComponentType:     "binary_app",
		InstanceType:      model.InstanceTypeManaged,
		DesiredConfig:     cfgBytes,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Status:            model.StatusUndeployed,
	}))
	_, err = svc.PreviewDeploy(ctx, &pb.PreviewDeployRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: env2Row.EnvironmentID,
	})
	require.Equal(t, codes.ResourceExhausted, status.Code(err))
	assert.Contains(t, err.Error(), "当前申请数量为 4")
	assert.Contains(t, err.Error(), "当前空间最大可用连续长度为 2")

	// 7. 未声明 numbering 的普通环境在画布引用 .__env.number 被静态校验拦截，但引用基础元数据直接放行
	badCfg, _ := structpb.NewStruct(map[string]any{"env_id": "{{ .__env.number }}"})
	err = validateCanvasEnvNumbering([]*pb.CanvasComponentSpec{
		{Name: "app", InputConfig: badCfg},
	}, false)
	require.Equal(t, codes.InvalidArgument, status.Code(err))

	metaCfg, _ := structpb.NewStruct(map[string]any{
		"env_id":      "{{ .__env.id }}",
		"env_name":    "{{ .__env.name }}",
		"created_by":  "{{ .__env.created_by }}",
		"space_id":    "{{ .__env.space_id }}",
		"bcs_project": "{{ .__env.bcs_project_code }}",
	})
	require.NoError(t, validateCanvasEnvNumbering([]*pb.CanvasComponentSpec{
		{Name: "app", InputConfig: metaCfg},
	}, false))

	// 8. Manifest 导出只导出 metadata.numbering.count，不含具体数字 10000
	exportResp, err := svc.ExportEnvironment(ctx, &pb.ExportEnvironmentRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: envID,
	})
	require.NoError(t, err)
	assert.Contains(t, exportResp.GetYamlContent(), "numbering:")
	assert.Contains(t, exportResp.GetYamlContent(), "count: 4")
	assert.NotContains(t, exportResp.GetYamlContent(), "10000")
}

func TestApplyManifest_NumberingParseAndImmutableCheck(t *testing.T) {
	ctx := testutil.MockContext("sheenwang", "sheenwang", "Sheen")
	svc, numStore, _, _, _ := setupEnvNumberingServiceFixture(t)

	_, err := numStore.UpsertSpaceConfig(ctx, envStore.UpdateSpaceNumberingParams{
		SpaceID:   "space-sgame",
		Enabled:   true,
		MaxCount:  32,
		UpdatedBy: "admin",
	})
	require.NoError(t, err)
	_, err = numStore.CreateRange(ctx, envStore.CreateNumberRangeParams{
		SpaceID:     "space-sgame",
		StartNumber: 10000,
		EndNumber:   10099,
		Operator:    "admin",
	})
	require.NoError(t, err)

	yamlV2 := `version: "2"
kind: Environment
metadata:
  name: sgame-apply-01
  displayName: Sgame Apply 01
  numbering:
    count: 4
applications: []
`
	applyResp, err := svc.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId:     "space-sgame",
		YamlContent: yamlV2,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, applyResp.GetEnvironmentId())

	// 再次 Apply 省略 numbering 字段 -> 自动沿用原值
	yamlOmit := `version: "2"
kind: Environment
metadata:
  name: sgame-apply-01
  displayName: Sgame Apply 01 Updated
applications: []
`
	_, err = svc.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId:     "space-sgame",
		YamlContent: yamlOmit,
	})
	require.NoError(t, err)

	// 再次 Apply 修改 numbering.count -> FailedPrecondition 拦截
	yamlChanged := `version: "2"
kind: Environment
metadata:
  name: sgame-apply-01
  displayName: Sgame Apply 01 Updated
  numbering:
    count: 6
applications: []
`
	_, err = svc.ApplyEnvironment(ctx, &pb.ApplyEnvironmentRequest{
		SpaceId:     "space-sgame",
		YamlContent: yamlChanged,
	})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
}

func TestEnvironmentService_Numbering_ReleaseOnDestroyAndDelete_RetainOnStop(t *testing.T) {
	ctx := testutil.MockContext("sheenwang", "sheenwang", "Sheen")
	svc, numStore, compStore, _, db := setupEnvNumberingServiceFixture(t)

	// 开启空间编号并设冷却时间为 0，方便验证释放后立刻回归空闲池复用
	zero := 0
	_, err := numStore.UpsertSpaceConfig(ctx, envStore.UpdateSpaceNumberingParams{
		SpaceID:         "space-sgame",
		Enabled:         true,
		MaxCount:        32,
		CooldownSeconds: &zero,
		UpdatedBy:       "admin",
	})
	require.NoError(t, err)
	_, err = numStore.CreateRange(ctx, envStore.CreateNumberRangeParams{
		SpaceID:     "space-sgame",
		StartNumber: 10000,
		EndNumber:   10003,
		Operator:    "admin",
	})
	require.NoError(t, err)

	// 1. 创建并发布 env-1（占用全部 10000~10003）
	createResp, err := svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
		SpaceId:     "space-sgame",
		Name:        "sgame-recycle-1",
		DisplayName: "Recycle 1",
		Numbering:   &pb.EnvironmentNumberingSpec{Count: 4},
	})
	require.NoError(t, err)
	envID := createResp.GetEnvironment().GetEnvironmentId()
	envRow, err := svc.envStore.GetByEnvironmentID(ctx, envID)
	require.NoError(t, err)

	cfgBytes, _ := json.Marshal(map[string]any{"zone_id": "{{ .__env.number }}"})
	require.NoError(t, compStore.Create(ctx, &model.ComponentInstance{
		ComponentID:       "cmp-recycle-1",
		SpaceID:           "space-sgame",
		EnvironmentID:     &envRow.ID,
		TemplateID:        "tpl-app",
		Name:              "game_app",
		ComponentType:     "binary_app",
		InstanceType:      model.InstanceTypeManaged,
		DesiredConfig:     cfgBytes,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Status:            model.StatusUndeployed,
	}))
	deployResp, err := svc.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: envID,
	})
	require.NoError(t, err)
	assert.Equal(t, int32(10000), deployResp.GetEnvironment().GetNumbering().GetNumber())

	// 2. 停止环境（StopEnvironment）-> 不释放编号绑定，保留环境壳
	envRow, err = svc.envStore.GetByEnvironmentID(ctx, envID)
	require.NoError(t, err)
	require.Len(t, envRow.ActiveTasks, 1)
	settled, err := svc.envStore.TransitionActiveTask(ctx, envID, envRow.Status, &envRow.ActiveTasks[0], model.StatusRunning, nil)
	require.NoError(t, err)
	require.True(t, settled)

	_, err = svc.StopEnvironment(ctx, &pb.StopEnvironmentRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: envID,
	})
	require.NoError(t, err)
	bindingAfterStop, err := numStore.GetBindingByEnvironmentID(ctx, envID)
	require.NoError(t, err)
	require.NotNil(t, bindingAfterStop, "StopEnvironment 不应释放环境编号")

	// 3. 强制删除环境（DeleteEnvironment force=true）-> 释放编号并归档，号码立刻可供新环境复用
	err = svc.DeleteEnvironment(ctx, &pb.DeleteEnvironmentRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: envID,
		Force:         true,
	})
	require.NoError(t, err)

	bindingAfterDel, err := numStore.GetBindingByEnvironmentID(ctx, envID)
	require.NoError(t, err)
	assert.Nil(t, bindingAfterDel)

	var history []*model.EnvironmentNumberBindingHistory
	require.NoError(t, db.Where("space_id = ?", "space-sgame").Order("released_at DESC, id DESC").Find(&history).Error)
	require.Len(t, history, 1)
	assert.Equal(t, "force_delete_environment", history[0].ReleaseReason)

	// 4. 新建 env-2 申请 4 个号 -> 成功复用 10000~10003，并验证 DestroyEnvironment（空环境）同样释放编号
	createResp2, err := svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
		SpaceId:     "space-sgame",
		Name:        "sgame-recycle-2",
		DisplayName: "Recycle 2",
		Numbering:   &pb.EnvironmentNumberingSpec{Count: 4},
	})
	require.NoError(t, err)
	envID2 := createResp2.GetEnvironment().GetEnvironmentId()
	resAlloc, err := numStore.AllocateForEnvironment(ctx, "space-sgame", envID2, "sheenwang")
	require.NoError(t, err)
	assert.Equal(t, int64(10000), resAlloc.Binding.FirstNumber)

	destroyResp, err := svc.DestroyEnvironment(ctx, &pb.DestroyEnvironmentRequest{
		SpaceId:       "space-sgame",
		EnvironmentId: envID2,
	})
	require.NoError(t, err)
	assert.True(t, destroyResp.GetDeleted())

	bindingAfterDestroy, err := numStore.GetBindingByEnvironmentID(ctx, envID2)
	require.NoError(t, err)
	assert.Nil(t, bindingAfterDestroy)
}
