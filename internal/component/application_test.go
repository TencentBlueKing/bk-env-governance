package component

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/application/testapp"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func appDefinition() *pb.ApplicationDefinition {
	return &pb.ApplicationDefinition{
		Flow: "binary", CarrierTypes: []string{"cvm"}, EndpointKind: "instances",
		ReleaseSteps: []*pb.ReleaseStepDefinition{{Name: "render"}, {Name: "job_push"}, {Name: "run_flow"}},
	}
}

func TestRegisterTemplate_ApplicationLayer(t *testing.T) {
	svc, _ := newTemplateDeclarationService(t)
	ctx := context.Background()

	resp, err := svc.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		SpaceId: "-", Name: "binary-app", Version: "1.0.0", Provider: "system", ComponentType: "binary_app",
		Layer: "application", Application: appDefinition(),
	})
	require.NoError(t, err)
	got, err := svc.GetTemplate(ctx, &pb.GetTemplateRequest{TemplateId: resp.Template.TemplateId})
	require.NoError(t, err)
	require.NotNil(t, got.Template.Application)
	assert.Equal(t, []string{"cvm"}, got.Template.Application.CarrierTypes)
	assert.Len(t, got.Template.Application.ReleaseSteps, 3)

	// 运行端点固定结构写入 OutputSchema
	props := got.Template.OutputSchema.AsMap()["properties"].(map[string]any)
	instances := props["instances"].(map[string]any)
	assert.Equal(t, "array", instances["type"])

	// 应用层模板未声明 ApplicationDefinition（如 helm-release）允许注册，且不注入运行端点结构
	helmResp, err := svc.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		SpaceId: "-", Name: "helm-release", Version: "1.0.3", Provider: "system", ComponentType: "helm_release",
		Layer:        "application",
		OutputSchema: mustPB(t, map[string]any{"type": "object", "properties": map[string]any{"release_name": map[string]any{"type": "string"}}}),
	})
	require.NoError(t, err)
	helmGot, err := svc.GetTemplate(ctx, &pb.GetTemplateRequest{TemplateId: helmResp.Template.TemplateId})
	require.NoError(t, err)
	assert.Equal(t, "application", helmGot.Template.Layer)
	assert.Nil(t, helmGot.Template.Application)
	helmProps := helmGot.Template.OutputSchema.AsMap()["properties"].(map[string]any)
	assert.NotContains(t, helmProps, "services")
	assert.NotContains(t, helmProps, "instances")
}

func TestRegisterTemplate_ApplicationDeclarationsRejected(t *testing.T) {
	svc, _ := newTemplateDeclarationService(t)
	ctx := context.Background()
	cases := map[string]*pb.RegisterTemplateRequest{
		"非应用层声明 application": {Layer: "resource", Application: appDefinition()},
		"应用层声明策略": {
			Layer: "application", Application: appDefinition(), SubResourceTypes: clbSubResourceTypes(t),
			PolicyContracts: clbPolicyContracts(t),
		},
		"无 application 的应用层声明策略": {
			Layer: "application", SubResourceTypes: clbSubResourceTypes(t),
			PolicyContracts: clbPolicyContracts(t),
		},
	}
	for name, req := range cases {
		t.Run(name, func(t *testing.T) {
			req.SpaceId, req.Name, req.Version, req.Provider, req.ComponentType = "-", "binary-app", "1.0.0", "system", "binary_app"
			_, err := svc.RegisterTemplate(ctx, req)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "模板声明校验失败")
		})
	}
}

func newApplicationService(t *testing.T, envInstances []*model.ComponentInstance) *Service {
	t.Helper()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	env := new(mockEnvStore)
	tpl := testapp.Template()
	sp.On("GetBySpaceID", mock.Anything, "s").Return(&model.Space{SpaceID: "s"}, nil).Maybe()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s", 1).Return(nil).Maybe()
	env.On("GetByEnvironmentID", mock.Anything, "env-1").
		Return(&model.Environment{BaseModel: model.BaseModel{ID: 9}, EnvironmentID: "env-1", SpaceID: "s"}, nil).Maybe()
	env.On("UpdateComponentCount", mock.Anything, uint64(9), 1).Return(nil).Maybe()
	tplS.On("GetByTemplateID", mock.Anything, tpl.TemplateID).Return(tpl, nil).Maybe()
	inst.On("ListByEnvironment", mock.Anything, uint64(9), mock.Anything).
		Return(envInstances, int64(len(envInstances)), nil).Maybe()
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Maybe()
	return NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(env))
}

func TestCreateInstance_ApplicationCarrier(t *testing.T) {
	envInstances := []*model.ComponentInstance{
		{Name: "cvm_group", ComponentType: "cvm"},
		{Name: "mysql_main", ComponentType: "mysql"},
	}

	t.Run("AC-001 载体存在且类型匹配", func(t *testing.T) {
		svc := newApplicationService(t, envInstances)
		resp, err := svc.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
			SpaceId: "s", EnvironmentId: "env-1", TemplateId: "tpl-demo-app", Name: "app_svr",
			InputConfig: mustPB(t, map[string]any{"carrier": map[string]any{"type": "cvm", "name": "cvm_group"}}),
		})
		require.NoError(t, err)
		carrier := resp.Instance.DesiredConfig.AsMap()["carrier"].(map[string]any)
		assert.Equal(t, "cvm", carrier["type"])
		assert.Equal(t, "cvm_group", carrier["name"])
	})

	cases := map[string]string{
		"cvm_missing": "不存在于当前环境",
		"mysql_main":  "与声明的 carrier.type",
	}
	for ref, want := range cases {
		t.Run("AC-002 "+ref, func(t *testing.T) {
			svc := newApplicationService(t, envInstances)
			_, err := svc.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
				SpaceId: "s", EnvironmentId: "env-1", TemplateId: "tpl-demo-app", Name: "app_svr",
				InputConfig: mustPB(t, map[string]any{"carrier": map[string]any{"type": "cvm", "name": ref}}),
			})
			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
			assert.Contains(t, err.Error(), "部署载体校验失败")
			assert.Contains(t, err.Error(), want)
		})
	}
}

// stubAppValidator 返回预置结果并记录插件校验调用。
type stubAppValidator struct {
	calls   int
	target  plugin.ApplicationTarget
	carrier *plugin.CarrierRef
	err     error
}

func (v *stubAppValidator) ValidateConfig(
	_ context.Context, target plugin.ApplicationTarget, _, _ map[string]any, carrier *plugin.CarrierRef,
) error {
	v.calls++
	v.target, v.carrier = target, carrier
	return v.err
}

// TestCreateInstance_DynamicApplicationValidatedByPlugin 动态应用的流程语义由插件校验：
// 组件服务不解析应用配置，按模板路由调用插件；插件判定不合法返回 InvalidArgument，插件不可用返回 Unavailable。
func TestCreateInstance_DynamicApplicationValidatedByPlugin(t *testing.T) {
	envInstances := []*model.ComponentInstance{{Name: "cvm_group", ComponentType: "cvm", DesiredConfig: model.JSON(`{"region":"gz"}`)}}
	create := func(v *stubAppValidator) error {
		svc := newApplicationService(t, envInstances)
		tpl := testapp.Template()
		tpl.Application = model.JSON(`{"flow":"binary","carrierTypes":["cvm"],"endpointKind":"instances",` +
			`"dynamicReleaseSteps":true}`)
		tplS := new(mockTemplateStore)
		tplS.On("GetByTemplateID", mock.Anything, tpl.TemplateID).Return(tpl, nil).Maybe()
		svc.templateStore = tplS
		svc.appValidator = v
		_, err := svc.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
			SpaceId: "s", EnvironmentId: "env-1", TemplateId: tpl.TemplateID, Name: "app_svr",
			InputConfig: mustPB(t, map[string]any{"carrier": map[string]any{"type": "cvm", "name": "cvm_group"}}),
		})
		return err
	}

	v := &stubAppValidator{}
	require.NoError(t, create(v))
	assert.Equal(t, 1, v.calls)
	assert.Equal(t, "platform-plugin", v.target.PluginService)
	assert.Equal(t, model.InstanceTypeManaged, v.target.InstanceType)
	assert.Equal(t, &plugin.CarrierRef{Type: "cvm", Config: map[string]any{"region": "gz"}}, v.carrier)

	err := create(&stubAppValidator{err: &plugin.ConfigInvalidError{Message: "package.source=image 仅支持 sandbox 载体"}})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "应用配置校验失败")
	assert.Contains(t, err.Error(), "仅支持 sandbox")

	err = create(&stubAppValidator{err: errors.New("plugin unavailable")})
	assert.Equal(t, codes.Unavailable, status.Code(err))
}

// TestApplicationWithoutDefinition_SkipsCarrierValidation 验证未声明 ApplicationDefinition 的应用层模板
// （如 helm-release）在创建与更新实例时不要求填写 carrier。
func TestApplicationWithoutDefinition_SkipsCarrierValidation(t *testing.T) {
	tplS := new(mockTemplateStore)
	instS := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	env := new(mockEnvStore)

	helmTpl := &model.ComponentTemplate{
		TemplateID:    "tpl-helm-release",
		Name:          "helm-release",
		Provider:      "system",
		ComponentType: "helm_release",
		Layer:         "application",
		Status:        model.StatusPublished,
		Enabled:       true,
	}
	envID := uint64(9)
	existingInst := &model.ComponentInstance{
		ComponentID:   "cmp-helm-1",
		SpaceID:       "s",
		EnvironmentID: &envID,
		TemplateID:    helmTpl.TemplateID,
		Name:          "helm_demo",
		ComponentType: "helm_release",
		InstanceType:  model.InstanceTypeManaged,
		Status:        model.StatusRunning,
		InputConfig:   model.JSON(`{"cluster_id":"BCS-K8S-00001","namespace":"demo","release_name":"demo"}`),
		DesiredConfig: model.JSON(`{"cluster_id":"BCS-K8S-00001","namespace":"demo","release_name":"demo"}`),
	}

	sp.On("GetBySpaceID", mock.Anything, "s").Return(&model.Space{SpaceID: "s"}, nil).Maybe()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s", 1).Return(nil).Maybe()
	env.On("GetByEnvironmentID", mock.Anything, "env-1").
		Return(&model.Environment{BaseModel: model.BaseModel{ID: envID}, EnvironmentID: "env-1", SpaceID: "s"}, nil).Maybe()
	env.On("UpdateComponentCount", mock.Anything, envID, 1).Return(nil).Maybe()
	tplS.On("GetByTemplateID", mock.Anything, helmTpl.TemplateID).Return(helmTpl, nil).Maybe()
	instS.On("ListByEnvironment", mock.Anything, envID, mock.Anything).Return([]*model.ComponentInstance{}, int64(0), nil).Maybe()
	instS.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Maybe()
	instS.On("GetByComponentID", mock.Anything, existingInst.ComponentID).Return(existingInst, nil).Maybe()
	instS.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Maybe()

	svc := NewService(WithTemplateStore(tplS), WithInstanceStore(instS), WithSpaceStore(sp), WithEnvStore(env))

	createResp, err := svc.CreateInstance(context.Background(), &pb.CreateInstanceRequest{
		SpaceId: "s", EnvironmentId: "env-1", TemplateId: helmTpl.TemplateID, Name: "helm_demo",
		InputConfig: mustPB(t, map[string]any{
			"cluster_id": "BCS-K8S-00001", "namespace": "demo", "release_name": "demo",
		}),
	})
	require.NoError(t, err)
	assert.NotContains(t, createResp.Instance.DesiredConfig.AsMap(), "carrier")

	updateResp, err := svc.UpdateInstance(context.Background(), &pb.UpdateInstanceRequest{
		ComponentId: existingInst.ComponentID,
		InputConfig: mustPB(t, map[string]any{
			"cluster_id": "BCS-K8S-00001", "namespace": "demo", "release_name": "demo", "version": "1.1.0",
		}),
	})
	require.NoError(t, err)
	assert.Equal(t, "1.1.0", updateResp.Instance.DesiredConfig.AsMap()["version"])
}
