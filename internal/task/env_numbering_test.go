package task

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/task"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	configsetstore "github.com/Tencent/bk-env-governance/pkg/store/configset"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func setupTaskEnvNumberingFixture(t *testing.T) (
	*Service,
	environmentstore.EnvironmentStore,
	environmentstore.EnvironmentNumberingStore,
	componentstore.ComponentInstanceStore,
	configsetstore.Store,
) {
	t.Helper()
	db := testutil.SetupTestDB(
		t,
		&model.Environment{},
		&model.SpaceEnvironmentNumbering{},
		&model.EnvironmentNumberRange{},
		&model.EnvironmentNumberBinding{},
		&model.EnvironmentNumberBindingHistory{},
		&model.ComponentInstance{},
		&model.ComponentTemplate{},
		&model.ConfigSet{},
		&model.ConfigSetVersion{},
	)
	envStore := environmentstore.NewMySQLEnvironmentStore(db)
	numStore := environmentstore.NewMySQLEnvironmentNumberingStore(db)
	compStore := componentstore.NewMySQLComponentInstanceStore(db)
	tmplStore := componentstore.NewMySQLComponentTemplateStore(db)
	csStore := configsetstore.NewMySQLStore(db)

	svc := &Service{
		componentStore:  compStore,
		templateStore:   tmplStore,
		envStore:        envStore,
		numberingStore:  numStore,
		configSetSource: csStore,
	}
	return svc, envStore, numStore, compStore, csStore
}

func intPtrTask(v int) *int { return &v }

func TestTaskService_EnvNumbering_InjectionHooksConfigSetAndGuards(t *testing.T) {
	ctx := context.Background()
	svc, envStore, numStore, compStore, csStore := setupTaskEnvNumberingFixture(t)

	// 准备空间编号与号段
	_, err := numStore.UpsertSpaceConfig(ctx, environmentstore.UpdateSpaceNumberingParams{
		SpaceID:   "space-1",
		Enabled:   true,
		MaxCount:  32,
		UpdatedBy: "admin",
	})
	require.NoError(t, err)
	_, err = numStore.CreateRange(ctx, environmentstore.CreateNumberRangeParams{
		SpaceID:     "space-1",
		StartNumber: 10000,
		EndNumber:   10099,
		Operator:    "admin",
	})
	require.NoError(t, err)

	// 创建环境并完成编号绑定（10000~10003）
	env := &model.Environment{
		EnvironmentID:        "env-bound-1",
		SpaceID:              "space-1",
		Name:                 "sgame-01",
		Status:               model.StatusUndeployed,
		RequestedNumberCount: intPtrTask(4),
	}
	require.NoError(t, envStore.Create(ctx, env))
	allocRes, err := numStore.AllocateForEnvironment(ctx, "space-1", env.EnvironmentID, "user1")
	require.NoError(t, err)
	assert.Equal(t, int64(10000), allocRes.Binding.FirstNumber)

	// 准备包含 .__env.number 的配置集
	err = csStore.Create(ctx, &model.ConfigSet{
		ConfigSetID: "configset-1",
		SpaceID:     "space-1",
		Name:        "sgame-cfg",
	}, &model.ConfigSetVersion{
		ConfigSetID: "configset-1",
		Version:     1,
		Files: model.ConfigSetFiles{
			{Name: ".avatar.env", Content: "export GAME_ENV_ID={{ .__env.number }}\nexport ALL={{ join \",\" .__env.numbers }}"},
		},
	})
	require.NoError(t, err)

	// 1. 仅引用 .__env（通过 ConfigSet）的无依赖根组件 -> 可作为根节点独立启动且 render_data 包含 __env
	cfgBytes, _ := json.Marshal(map[string]any{
		"avatar_env": `{{ configSetFile "sgame-cfg/.avatar.env" }}`,
	})
	rootInst := &model.ComponentInstance{
		ComponentID:       "cmp-root",
		SpaceID:           "space-1",
		EnvironmentID:     &env.ID,
		Name:              "game_app",
		ComponentType:     "binary_app",
		InstanceType:      model.InstanceTypeManaged,
		DesiredConfig:     cfgBytes,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Status:            model.StatusUndeployed,
	}
	require.NoError(t, compStore.Create(ctx, rootInst))

	steps, err := svc.resolveComponentInstanceSteps(ctx, []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: rootInst.ComponentID},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.Empty(t, steps[0].Dependencies, "仅引用 .__env 的组件应作为 DAG 根节点无依赖")
	rd, ok := steps[0].Params["render_data"].(map[string]any)
	require.True(t, ok)
	envData, ok := rd["__env"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, int64(10000), envData["number"])
	assert.Equal(t, []int64{10000, 10001, 10002, 10003}, envData["numbers"])

	// 2. afterDelete Hook 冻结 render_data 必须保留 __env
	delCfgBytes, _ := json.Marshal(map[string]any{
		"env_id": "{{ .__env.number }}",
		"hooks": []map[string]any{
			{
				"name":        "cleanup_polaris",
				"hookEvent":   model.HookEventAfterDelete,
				"orderIndex":  1,
				"templateRef": "shell-exec",
				"inputConfig": map[string]any{
					"script": "cleanup {{ .__env.number }}",
				},
			},
		},
	})
	delInst := &model.ComponentInstance{
		ComponentID:       "cmp-del",
		SpaceID:           "space-1",
		EnvironmentID:     &env.ID,
		Name:              "polaris_svc",
		ComponentType:     "binary_app",
		InstanceType:      model.InstanceTypeManaged,
		InputConfig:       delCfgBytes,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeRemove,
		Status:            model.StatusRunning,
	}
	require.NoError(t, compStore.Create(ctx, delInst))

	delSteps, err := svc.resolveComponentInstanceSteps(ctx, []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: delInst.ComponentID},
	}, nil)
	require.NoError(t, err)
	var foundAfterHook bool
	for _, st := range delSteps {
		if st.Target != nil && st.Target.ResourceType == resourceTypeHook {
			foundAfterHook = true
			hookRD, ok := st.Params["render_data"].(map[string]any)
			require.True(t, ok, "afterDelete hook render_data should exist")
			hookEnv, ok := hookRD["__env"].(map[string]any)
			require.True(t, ok, "afterDelete hook frozen render_data must preserve __env")
			assert.Equal(t, int64(10000), hookEnv["number"])
		}
	}
	assert.True(t, foundAfterHook)

	// 3. 未绑定编号的草稿环境组件引用 .__env -> FailedPrecondition 拦截
	pendingEnv := &model.Environment{
		EnvironmentID:        "env-pending-1",
		SpaceID:              "space-1",
		Name:                 "sgame-pending",
		Status:               model.StatusUndeployed,
		RequestedNumberCount: intPtrTask(1),
	}
	require.NoError(t, envStore.Create(ctx, pendingEnv))
	pendingCfg, _ := json.Marshal(map[string]any{"env_id": "{{ .__env.number }}"})
	pendingInst := &model.ComponentInstance{
		ComponentID:       "cmp-pending",
		SpaceID:           "space-1",
		EnvironmentID:     &pendingEnv.ID,
		Name:              "app_pending",
		ComponentType:     "binary_app",
		InstanceType:      model.InstanceTypeManaged,
		DesiredConfig:     pendingCfg,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Status:            model.StatusUndeployed,
	}
	require.NoError(t, compStore.Create(ctx, pendingInst))

	_, err = svc.resolveComponentInstanceSteps(ctx, []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: pendingInst.ComponentID},
	}, nil)
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	// 4. 空间级公共组件引用 .__env -> FailedPrecondition 拦截
	spaceScopedInst := &model.ComponentInstance{
		ComponentID:       "cmp-space-scoped",
		SpaceID:           "space-1",
		EnvironmentID:     nil,
		Name:              "shared_clb",
		ComponentType:     "clb",
		InstanceType:      model.InstanceTypeManaged,
		DesiredConfig:     pendingCfg,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Status:            model.StatusUndeployed,
	}
	require.NoError(t, compStore.Create(ctx, spaceScopedInst))

	_, err = svc.resolveComponentInstanceSteps(ctx, []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: spaceScopedInst.ComponentID},
	}, nil)
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	// 5. CreateTask 禁止通过 Variables 覆盖保留根 __env
	badVars, err := structpb.NewStruct(map[string]any{"__env": map[string]any{"number": 999}})
	require.NoError(t, err)
	_, err = svc.CreateTask(ctx, &pb.CreateTaskRequest{
		Name:      "bad-vars",
		Steps:     []*pb.TaskStepSpec{{ActionType: "component_instance", ResourceId: rootInst.ComponentID}},
		Variables: badVars,
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestTaskService_EnvMetadata_PlainEnvironmentAndSpaceScopedGuard(t *testing.T) {
	ctx := context.Background()
	svc, envStore, _, compStore, _ := setupTaskEnvNumberingFixture(t)

	// 创建未启用编号的普通环境
	plainEnv := &model.Environment{
		EnvironmentID:  "env-plain-meta",
		SpaceID:        "space-plain",
		Name:           "qz-demo-single-001",
		DisplayName:    "轻舟 demo 通用单服 001",
		BcsProjectCode: "proj-qz",
		Status:         model.StatusUndeployed,
		AuditFields: model.AuditFields{
			CreatedBy: "sheenwang",
		},
	}
	require.NoError(t, envStore.Create(ctx, plainEnv))

	cfgBytes, _ := json.Marshal(map[string]any{
		"env_id":           "{{ .__env.id }}",
		"env_name":         "{{ .__env.name }}",
		"env_display_name": "{{ .__env.display_name }}",
		"creator":          "{{ .__env.created_by }}",
		"space_id":         "{{ .__env.space_id }}",
		"bcs_project":      "{{ .__env.bcs_project_code }}",
	})
	inst := &model.ComponentInstance{
		ComponentID:       "cmp-plain-meta",
		SpaceID:           "space-plain",
		EnvironmentID:     &plainEnv.ID,
		Name:              "demo_app",
		ComponentType:     "binary_app",
		InstanceType:      model.InstanceTypeManaged,
		DesiredConfig:     cfgBytes,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Status:            model.StatusUndeployed,
	}
	require.NoError(t, compStore.Create(ctx, inst))

	steps, err := svc.resolveComponentInstanceSteps(ctx, []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: inst.ComponentID},
	}, nil)
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.Empty(t, steps[0].Dependencies, "仅引用 .__env 基础元数据的组件应作为 DAG 根节点")
	rd, ok := steps[0].Params["render_data"].(map[string]any)
	require.True(t, ok)
	envData, ok := rd["__env"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "env-plain-meta", envData["id"])
	assert.Equal(t, "qz-demo-single-001", envData["name"])
	assert.Equal(t, "轻舟 demo 通用单服 001", envData["display_name"])
	assert.Equal(t, "sheenwang", envData["created_by"])
	assert.Equal(t, "space-plain", envData["space_id"])
	assert.Equal(t, "proj-qz", envData["bcs_project_code"])
	_, hasNumber := envData["number"]
	assert.False(t, hasNumber, "普通环境不应包含 number 字段")

	// 空间级公共组件引用 .__env.name -> FailedPrecondition 拦截
	spaceMetaCfg, _ := json.Marshal(map[string]any{"env_name": "{{ .__env.name }}"})
	spaceInst := &model.ComponentInstance{
		ComponentID:       "cmp-space-meta",
		SpaceID:           "space-plain",
		EnvironmentID:     nil,
		Name:              "shared_gateway",
		ComponentType:     "clb",
		InstanceType:      model.InstanceTypeManaged,
		DesiredConfig:     spaceMetaCfg,
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeAdd,
		Status:            model.StatusUndeployed,
	}
	require.NoError(t, compStore.Create(ctx, spaceInst))

	_, err = svc.resolveComponentInstanceSteps(ctx, []*pb.TaskStepSpec{
		{ActionType: "component_instance", ResourceId: spaceInst.ComponentID},
	}, nil)
	require.Error(t, err)
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))
}
