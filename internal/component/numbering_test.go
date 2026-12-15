package component

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	envStore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func intPtrComp(v int) *int { return &v }

func TestComponentService_EnvNumberingValidationAndActionGuard(t *testing.T) {
	ctx := testutil.MockContext("sheenwang", "sheenwang", "Sheen")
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
	instStore := componentStore.NewMySQLComponentInstanceStore(db)
	tmplStore := componentStore.NewMySQLComponentTemplateStore(db)
	tc := &fakeTaskClient{}

	require.NoError(t, spStore.Create(ctx, &model.Space{
		SpaceID: "space-1",
		Name:    "s1",
		Status:  model.StatusActive,
		Owner:   "sheenwang",
	}))

	instTypesJSON, _ := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"customActions": []map[string]any{
					{"name": "reload", "title": "Reload", "allowedStatuses": []string{"running"}},
				},
			},
		},
	})
	require.NoError(t, tmplStore.Create(ctx, &model.ComponentTemplate{
		TemplateID:    "tpl-app",
		Name:          "binary-app",
		Version:       "1.0.0",
		Category:      model.CategoryApplication,
		Provider:      "system",
		ComponentType: "binary_app",
		Status:        model.StatusPublished,
		Enabled:       true,
		InstanceTypes: instTypesJSON,
	}))

	svc := NewService(
		WithTemplateStore(tmplStore),
		WithInstanceStore(instStore),
		WithSpaceStore(spStore),
		WithEnvStore(eStore),
		WithEnvironmentNumberingStore(numStore),
		WithTaskClient(tc),
	)

	// 1. 空间级公共组件引用 .__env.number -> InvalidArgument 拦截
	envRefCfg, _ := structpb.NewStruct(map[string]any{"env_id": "{{ .__env.number }}"})
	_, err := svc.CreateSpaceScopedComponent(ctx, &pb.CreateSpaceScopedComponentRequest{
		SpaceId:     "space-1",
		TemplateId:  "tpl-app",
		Name:        "shared_app",
		InputConfig: envRefCfg,
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "空间级公共组件")

	// 2. 普通环境（未声明 numbering）组件引用 .__env.number -> InvalidArgument 拦截
	plainEnv := &model.Environment{
		EnvironmentID: "env-plain",
		SpaceID:       "space-1",
		Name:          "plain",
		Status:        model.StatusUndeployed,
	}
	require.NoError(t, eStore.Create(ctx, plainEnv))
	_, err = svc.CreateInstance(ctx, &pb.CreateInstanceRequest{
		SpaceId:       "space-1",
		EnvironmentId: plainEnv.EnvironmentID,
		TemplateId:    "tpl-app",
		Name:          "app_plain",
		InputConfig:   envRefCfg,
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "metadata.numbering.count")

	// 2.1 普通环境引用基础元数据（.__env.name / .__env.created_by）允许创建；空间级公共组件依然拦截
	metaRefCfg, _ := structpb.NewStruct(map[string]any{
		"env_name": "{{ .__env.name }}",
		"creator":  "{{ .__env.created_by }}",
	})
	_, err = svc.CreateInstance(ctx, &pb.CreateInstanceRequest{
		SpaceId:       "space-1",
		EnvironmentId: plainEnv.EnvironmentID,
		TemplateId:    "tpl-app",
		Name:          "app_plain_meta",
		InputConfig:   metaRefCfg,
	})
	require.NoError(t, err)
	_, err = svc.CreateSpaceScopedComponent(ctx, &pb.CreateSpaceScopedComponentRequest{
		SpaceId:     "space-1",
		TemplateId:  "tpl-app",
		Name:        "shared_app_meta",
		InputConfig: metaRefCfg,
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "空间级公共组件")

	// 3. 声明了 numbering 但尚未首次发布绑定的环境：允许创建草稿，但单组件 ExecuteAction 被拦截
	numEnv := &model.Environment{
		EnvironmentID:        "env-num-pending",
		SpaceID:              "space-1",
		Name:                 "num-pending",
		Status:               model.StatusUndeployed,
		RequestedNumberCount: intPtrComp(2),
	}
	require.NoError(t, eStore.Create(ctx, numEnv))
	createResp, err := svc.CreateInstance(ctx, &pb.CreateInstanceRequest{
		SpaceId:       "space-1",
		EnvironmentId: numEnv.EnvironmentID,
		TemplateId:    "tpl-app",
		Name:          "app_num",
		InputConfig:   envRefCfg,
	})
	require.NoError(t, err)
	compID := createResp.GetInstance().GetComponentId()

	// 模拟已部署状态尝试绕过环境发布直接执行单组件动作 -> FailedPrecondition 拦截
	instRow, err := instStore.GetByComponentID(ctx, compID)
	require.NoError(t, err)
	instRow.Status = model.StatusRunning
	instRow.InputConfig = instRow.DesiredConfig
	instRow.OutputValues = model.JSON(`{"status":{"ready":true,"phase":"ready"}}`)
	require.NoError(t, instStore.Update(ctx, instRow))

	_, err = svc.ExecuteAction(ctx, &pb.ExecuteActionRequest{
		SpaceId:     "space-1",
		ComponentId: compID,
		ActionName:  "reload",
	})
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	assert.Contains(t, err.Error(), "请先执行环境发布")

	// 4. 完成首次发布编号绑定后，单组件 ExecuteAction 正常放行
	_, err = numStore.UpsertSpaceConfig(ctx, envStore.UpdateSpaceNumberingParams{
		SpaceID: "space-1", Enabled: true, MaxCount: 32, UpdatedBy: "admin",
	})
	require.NoError(t, err)
	_, err = numStore.CreateRange(ctx, envStore.CreateNumberRangeParams{
		SpaceID: "space-1", StartNumber: 10000, EndNumber: 10010, Operator: "admin",
	})
	require.NoError(t, err)
	_, err = numStore.AllocateForEnvironment(ctx, "space-1", numEnv.EnvironmentID, "sheenwang")
	require.NoError(t, err)

	actResp, err := svc.ExecuteAction(ctx, &pb.ExecuteActionRequest{
		SpaceId:     "space-1",
		ComponentId: compID,
		ActionName:  "reload",
	})
	require.NoError(t, err)
	assert.True(t, actResp.GetSuccess())
}
