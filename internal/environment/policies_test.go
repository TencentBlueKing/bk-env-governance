package environment

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/internal/application/testapp"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/internal/subresource/testplugin"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type memSubResourceStore struct {
	rows []*model.ComponentSubResource
}

func (m *memSubResourceStore) ListByParent(context.Context, string) ([]*model.ComponentSubResource, error) {
	return m.rows, nil
}

func TestApplyManifest_PoliciesRoundTrip(t *testing.T) {
	// AC-006：YAML 中 inputConfig 与 policies 同级，导入后再导出结构一致
	content := `version: "1"
kind: Environment
metadata:
  name: demo
components:
  - name: clb_main
    componentRef: policy-demo
    provider: system
    instanceType: managed
    inputConfig:
      region: ap-guangzhou
    policies:
      listeners:
        - protocol: HTTP
          port: 80
`
	manifest, err := ParseApplyManifest(content)
	require.NoError(t, err)
	desired, err := buildApplyDesiredConfig(manifest.Components[0])
	require.NoError(t, err)
	var stored map[string]any
	require.NoError(t, json.Unmarshal(desired, &stored))
	assert.Equal(t, "ap-guangzhou", stored["region"])
	assert.Contains(t, stored, "policies")

	tpl := &model.ComponentTemplate{TemplateID: "tpl-1", Name: "policy-demo", Provider: "system"}
	exported, err := buildApplyExportManifest(
		&model.Environment{Name: "demo"},
		[]*model.ComponentInstance{{
			Name: "clb_main", TemplateID: "tpl-1", InstanceType: "managed", InputConfig: desired,
		}},
		map[string]*model.ComponentTemplate{"tpl-1": tpl},
		manifestVersion1,
	)
	require.NoError(t, err)
	component := exported.Components[0]
	assert.Equal(t, map[string]any{"region": "ap-guangzhou"}, component.InputConfig)
	assert.Equal(t, stored["policies"], component.Policies)
}

func TestApplyManifest_RejectsNestedPolicies(t *testing.T) {
	content := `version: "1"
kind: Environment
metadata:
  name: demo
components:
  - name: clb_main
    componentRef: policy-demo
    provider: system
    instanceType: managed
    inputConfig:
      policies: {}
`
	_, err := ParseApplyManifest(content)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "inputConfig.policies is not allowed")
}

func TestApplyChangedBlocks_Policies(t *testing.T) {
	existing := &model.ComponentInstance{InputConfig: model.JSON(`{"region":"gz","policies":{"listeners":[]}}`)}
	blocks := applyChangedBlocks(existing, ApplyManifestComponent{}, model.JSON(
		`{"region":"gz","policies":{"listeners":[{"protocol":"HTTP","port":80}]}}`), nil)
	assert.Equal(t, []string{"policies"}, blocks)
}

func TestValidateApplyDraft_UniqueConflict(t *testing.T) {
	component := &ApplyManifestComponent{
		Name: "clb_main", InstanceType: "managed",
		InputConfig: map[string]any{"region": "gz"},
		Policies: map[string]any{"listeners": []any{
			map[string]any{"protocol": "HTTP", "port": 80},
			map[string]any{"protocol": "HTTP", "port": 80},
		}},
	}
	err := validateApplyDraft(component, testplugin.Template(), nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "唯一键")
}

func TestCarryOverPolicies(t *testing.T) {
	out, err := carryOverPolicies(model.JSON(`{"region":"gz"}`), model.JSON(`{"region":"gz","policies":{"a":[]}}`))
	require.NoError(t, err)
	assert.JSONEq(t, `{"region":"gz","policies":{"a":[]}}`, string(out))

	out, err = carryOverPolicies(nil, model.JSON(`{"policies":{"a":[]}}`))
	require.NoError(t, err)
	assert.Nil(t, out)
}

func TestPreviewDeploy_SubResourcePlan(t *testing.T) {
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envID := uint64(7)
	envs := newMockEnvStore()
	envs.envs["env-1"] = &model.Environment{EnvironmentID: "env-1", SpaceID: "space-1"}
	envs.envs["env-1"].ID = envID

	tpl := testplugin.Template()
	templates := newMockComponentTemplateStore()
	templates.templates[tpl.TemplateID] = tpl

	instances := newMockComponentInstanceStoreWithDraft()
	instances.instances["cmp-app"] = &model.ComponentInstance{
		ComponentID: "cmp-app", Name: "app_svr", EnvironmentID: &envID,
		OutputValues: model.JSON(`{"instances":[{"ip":"10.0.0.2","cloud_inst_id":"ins-b"}],"instance_ids":"ins-b"}`),
	}
	instances.instances["cmp-clb"] = &model.ComponentInstance{
		ComponentID: "cmp-clb", Name: "clb_main", EnvironmentID: &envID, TemplateID: tpl.TemplateID,
		ComponentType: testplugin.ComponentType, InstanceType: model.InstanceTypeManaged,
		InputConfig: model.JSON(`{"region":"gz"}`),
		DesiredConfig: model.JSON(`{"region":"gz","policies":{
			"listeners":[{"protocol":"HTTP","port":80}],
			"rules":[{"listener":"HTTP-80","backends":"{{ .app_svr.instance_ids }}","backend_port":8080}]}}`),
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeConfigUpdate,
	}

	svc := createTestServiceWithDraft(spaceStore, envs, instances, templates)
	svc.subResourcePlanner = &subresource.Planner{
		Expander: subresource.LocalExpander{Impl: &testplugin.Plugin{}},
		Store:    &memSubResourceStore{},
	}
	resp, err := svc.PreviewDeploy(context.Background(), &pb.PreviewDeployRequest{
		SpaceId: "space-1", EnvironmentId: "env-1",
	})
	require.NoError(t, err)
	require.Len(t, resp.Changes, 1)
	change := resp.Changes[0]
	assert.Empty(t, change.PlanError)
	assert.Equal(t, "none", change.BaseOp)
	var ops []string
	for _, op := range change.SubPlan {
		ops = append(ops, op.Op+":"+op.SubType+":"+op.SlotKey)
	}
	assert.Equal(t, []string{
		"create:listener:HTTP-80",
		"create:target_group:HTTP-80/default",
		"create:rs:HTTP-80/default/ins-b:8080",
	}, ops)

	// 上游运行端点尚未产生 → 运行时待定，不按空后端计算删除
	instances.instances["cmp-app"].OutputValues = nil
	resp, err = svc.PreviewDeploy(context.Background(), &pb.PreviewDeployRequest{
		SpaceId: "space-1", EnvironmentId: "env-1",
	})
	require.NoError(t, err)
	assert.Contains(t, resp.Changes[0].PlanError, "运行时待定")
	assert.Empty(t, resp.Changes[0].SubPlan)
}

func TestValidateCanvasApplications_Carrier(t *testing.T) {
	svc := NewService()
	appTpl := testapp.Template()
	cvmTpl := &model.ComponentTemplate{TemplateID: "tpl-cvm", ComponentType: "cvm"}
	cache := map[string]*model.ComponentTemplate{appTpl.TemplateID: appTpl, cvmTpl.TemplateID: cvmTpl}
	app := func(ref string) *pb.CanvasComponentSpec {
		cfg, _ := structpb.NewStruct(map[string]any{"carrier": map[string]any{"type": "cvm", "name": ref}})
		return &pb.CanvasComponentSpec{TemplateId: appTpl.TemplateID, Name: "app_svr", ComponentId: "cmp-app", InputConfig: cfg}
	}
	cvm := &pb.CanvasComponentSpec{TemplateId: cvmTpl.TemplateID, Name: "cvm_group"}

	result := svc.validateCanvasApplications(context.Background(), []*pb.CanvasComponentSpec{cvm, app("cvm_group")}, cache, nil)
	assert.True(t, result.IsValid)

	result = svc.validateCanvasApplications(context.Background(), []*pb.CanvasComponentSpec{cvm, app("cvm_other")}, cache, nil)
	require.False(t, result.IsValid)
	assert.Contains(t, result.Errors[0].Message, "不存在")

	existing := map[string]*model.ComponentInstance{
		"cmp-app": {InputConfig: model.JSON(`{"carrier":{"type":"cvm","name":"cvm_old"}}`)},
	}
	result = svc.validateCanvasApplications(context.Background(), []*pb.CanvasComponentSpec{cvm, app("cvm_group")}, cache, existing)
	require.False(t, result.IsValid)
	assert.Contains(t, result.Errors[0].Message, "不可修改")
}

// canvasAppValidator 记录插件校验调用；sandbox 载体未开启根盘重置时判定配置不合法。
type canvasAppValidator struct {
	target  plugin.ApplicationTarget
	carrier *plugin.CarrierRef
	err     error
}

func (v *canvasAppValidator) ValidateConfig(
	_ context.Context, target plugin.ApplicationTarget, _, _ map[string]any, carrier *plugin.CarrierRef,
) error {
	v.target, v.carrier = target, carrier
	if v.err != nil {
		return v.err
	}
	if carrier != nil {
		if carrier.Config["image_update_policy"] != "reset" {
			return &plugin.ConfigInvalidError{Message: "要求沙箱载体配置 image_update_policy: reset"}
		}
	}
	return nil
}

// TestValidateCanvasApplications_Dynamic 动态应用的流程语义由插件校验：平台传入本次提交中载体的配置，
// 插件判定不合法时阻断保存；插件不可用时同样阻断并提示稍后重试。
func TestValidateCanvasApplications_Dynamic(t *testing.T) {
	appTpl := &model.ComponentTemplate{
		TemplateID: "tpl-bin", Provider: "system", ComponentType: "binary-app", Layer: "application",
		Application: model.JSON(`{"flow":"binary","carrierTypes":["cvm","sandbox"],` +
			`"endpointKind":"instances","dynamicReleaseSteps":true}`),
	}
	sbxTpl := &model.ComponentTemplate{TemplateID: "tpl-sbx", ComponentType: "sandbox"}
	cache := map[string]*model.ComponentTemplate{appTpl.TemplateID: appTpl, sbxTpl.TemplateID: sbxTpl}
	appCfg, _ := structpb.NewStruct(map[string]any{
		"carrier": map[string]any{"type": "sandbox", "name": "sbx_game"},
		"package": map[string]any{"source": "image", "version": "1.0.0"},
	})
	app := &pb.CanvasComponentSpec{
		TemplateId: appTpl.TemplateID, Name: "game_svr", ComponentId: "cmp-game", InstanceType: "managed", InputConfig: appCfg,
	}
	sbx := func(policy string) *pb.CanvasComponentSpec {
		cfg, _ := structpb.NewStruct(map[string]any{"image_update_policy": policy})
		return &pb.CanvasComponentSpec{TemplateId: sbxTpl.TemplateID, Name: "sbx_game", InputConfig: cfg}
	}
	validator := &canvasAppValidator{}
	svc := NewService(WithApplicationValidator(validator))
	ctx := context.Background()

	assert.True(t, svc.validateCanvasApplications(ctx, []*pb.CanvasComponentSpec{sbx("reset"), app}, cache, nil).IsValid)
	assert.Equal(t, plugin.ApplicationTarget{
		PluginService: "platform-plugin", Provider: "system", ComponentType: "binary-app",
		ComponentID: "cmp-game", InstanceType: "managed", Timeout: 30,
	}, validator.target)
	assert.Equal(t, "sandbox", validator.carrier.Type, "载体信息取本次提交中的配置")

	result := svc.validateCanvasApplications(ctx, []*pb.CanvasComponentSpec{sbx("keep"), app}, cache, nil)
	require.False(t, result.IsValid)
	assert.Equal(t, "ENV-CVS-CFG-INVALID", result.Errors[0].Code)
	assert.Contains(t, result.Errors[0].Message, "应用配置校验失败")
	assert.Contains(t, result.Errors[0].Message, "image_update_policy: reset")

	validator.err = errors.New("plugin unavailable")
	result = svc.validateCanvasApplications(ctx, []*pb.CanvasComponentSpec{sbx("reset"), app}, cache, nil)
	require.False(t, result.IsValid)
	assert.Equal(t, "ENV-CVS-APP-CHECK-UNAVAILABLE", result.Errors[0].Code)
	assert.Contains(t, result.Errors[0].Message, "稍后重试")
}

func TestValidateCanvasDAG_ReferenceCycle(t *testing.T) {
	// AC-002：app_web 引用 clb_main，clb_main（沿用已有策略）规则引用 app_web → 成环
	appCfg, _ := structpb.NewStruct(map[string]any{"values": "{{ .clb_main.load_balancer_id }}"})
	clbCfg, _ := structpb.NewStruct(map[string]any{"region": "gz"})
	specs := []*pb.CanvasComponentSpec{
		{Name: "app_web", InputConfig: appCfg},
		{Name: "clb_main", ComponentId: "cmp-clb", InputConfig: clbCfg},
	}
	existing := map[string]*model.ComponentInstance{"cmp-clb": {
		InputConfig: model.JSON(`{"region":"gz","policies":{"rules":[{"backends":"{{ .app_web.service_endpoints }}"}]}}`),
	}}
	result := validateCanvasDAG(specs, existingPolicies(existing))
	require.False(t, result.IsValid)
	assert.Equal(t, depgraph.ErrCodeCyclicDependency, result.Errors[0].Code)
	assert.Contains(t, result.Errors[0].Message, "clb_main")
	assert.Contains(t, result.Errors[0].Message, "app_web")

	assert.True(t, validateCanvasDAG(specs, nil).IsValid)
}

func TestValidateCanvasDAG_ExplicitDependencyAndReferenceCycle(t *testing.T) {
	// 画布连线 clb_main → app_web（app_web 依赖 clb_main），clb_main 已有策略引用 app_web：
	// 单看连线或单看引用均无环，合并后成环
	specs := []*pb.CanvasComponentSpec{
		{Name: "app_web", ComponentId: "cmp-app", Dependencies: []*pb.CanvasDependency{{ComponentId: "cmp-clb"}}},
		{Name: "clb_main", ComponentId: "cmp-clb"},
	}
	existing := map[string]*model.ComponentInstance{"cmp-clb": {
		InputConfig: model.JSON(`{"policies":{"rules":[{"backends":"{{ .app_web.instance_ids }}"}]}}`),
	}}
	result := validateCanvasDAG(specs, existingPolicies(existing))
	require.False(t, result.IsValid)
	assert.Equal(t, depgraph.ErrCodeCyclicDependency, result.Errors[0].Code)
	assert.ElementsMatch(t, []string{"app_web", "clb_main"}, result.Errors[0].CyclePath[:2])

	assert.True(t, validateCanvasDAG(specs, nil).IsValid)
}

func dagTestService(t *testing.T, instances map[string]*model.ComponentInstance) *Service {
	t.Helper()
	spaceStore := newMockSpaceStore()
	spaceStore.spaces["space-1"] = &model.Space{SpaceID: "space-1"}
	envs := newMockEnvStore()
	envs.envs["env-1"] = &model.Environment{EnvironmentID: "env-1", SpaceID: "space-1"}
	envs.envs["env-1"].ID = 7
	store := newMockComponentInstanceStoreWithDraft()
	for id, inst := range instances {
		envID := uint64(7)
		inst.ComponentID = id
		inst.EnvironmentID = &envID
		store.instances[id] = inst
	}
	return createTestServiceWithDraft(spaceStore, envs, store, newMockComponentTemplateStore())
}

func TestPreviewDeploy_DeployOrderFromReferences(t *testing.T) {
	svc := dagTestService(t, map[string]*model.ComponentInstance{
		"c-clb":   {Name: "clb_main", InputConfig: model.JSON(`{"policies":{"rules":[{"backends":"{{ .app_svr.instance_ids }}"}]}}`)},
		"c-app":   {Name: "app_svr", InputConfig: model.JSON(`{"db":"{{ .mysql_main.host }}"}`)},
		"c-mysql": {Name: "mysql_main", InputConfig: model.JSON(`{}`)},
	})
	resp, err := svc.PreviewDeploy(context.Background(), &pb.PreviewDeployRequest{SpaceId: "space-1", EnvironmentId: "env-1"})
	require.NoError(t, err)
	require.Len(t, resp.DeployOrder, 3)
	assert.Equal(t, []string{"c-mysql"}, resp.DeployOrder[0].ComponentIds)
	assert.Equal(t, []string{"c-app"}, resp.DeployOrder[1].ComponentIds)
	assert.Equal(t, []string{"c-clb"}, resp.DeployOrder[2].ComponentIds)
}

func TestDeployEnvironment_RejectsReferenceCycle(t *testing.T) {
	svc := dagTestService(t, map[string]*model.ComponentInstance{
		"c-clb": {Name: "clb_main", InputConfig: model.JSON(`{"policies":{"rules":[{"backends":"{{ .app_web.service_endpoints }}"}]}}`)},
		"c-app": {Name: "app_web", InputConfig: model.JSON(`{"lb":"{{ .clb_main.load_balancer_id }}"}`)},
	})
	svc.auditHelper = nil
	_, err := svc.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{SpaceId: "space-1", EnvironmentId: "env-1"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "循环依赖")
}

func TestPreviewDeploy_DeployOrderIncludesExplicitDependencies(t *testing.T) {
	// cache 与 app 之间只有显式依赖，发布顺序同样计入
	svc := dagTestService(t, map[string]*model.ComponentInstance{
		"c-app":   {Name: "app_svr", InputConfig: model.JSON(`{}`), Dependencies: model.JSON(`[{"component_id":"c-cache"}]`)},
		"c-cache": {Name: "cache", InputConfig: model.JSON(`{}`)},
	})
	resp, err := svc.PreviewDeploy(context.Background(), &pb.PreviewDeployRequest{SpaceId: "space-1", EnvironmentId: "env-1"})
	require.NoError(t, err)
	require.Len(t, resp.DeployOrder, 2)
	assert.Equal(t, []string{"c-cache"}, resp.DeployOrder[0].ComponentIds)
	assert.Equal(t, []string{"c-app"}, resp.DeployOrder[1].ComponentIds)
}
