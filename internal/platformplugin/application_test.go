package platformplugin

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// dynamicAppMockPlugin 实现发布步骤规划与配置校验的应用插件。
type dynamicAppMockPlugin struct {
	*mockPlugin
	gotAction  string
	gotConfig  map[string]any
	gotApplied map[string]any
	gotCarrier *pkgplugin.CarrierRef
}

func (p *dynamicAppMockPlugin) PlanReleaseSteps(
	_ context.Context, action string, config map[string]any,
) ([]pkgplugin.ReleaseStepPlan, error) {
	p.gotAction, p.gotConfig = action, config
	if config["bad"] != nil {
		return nil, types.ErrValidation("deploy", "sequences 引用的脚本未定义")
	}
	return []pkgplugin.ReleaseStepPlan{{Name: "prepare_package", TimeoutSeconds: 1800}, {Name: "start"}}, nil
}

func (p *dynamicAppMockPlugin) ValidateApplicationConfig(
	_ context.Context, config, applied map[string]any, carrier *pkgplugin.CarrierRef,
) error {
	p.gotConfig, p.gotApplied, p.gotCarrier = config, applied, carrier
	if config["bad"] != nil {
		return types.ErrValidation("package", "package.source 非法")
	}
	return nil
}

func newDynamicAppHandler(t *testing.T, implement bool) (*Handler, *dynamicAppMockPlugin) {
	t.Helper()
	plugin.Clear()
	base := newMockPlugin(types.ComponentTypeCluster)
	app := &dynamicAppMockPlugin{mockPlugin: base}
	if implement {
		plugin.Register(app)
	} else {
		plugin.Register(base)
	}
	logger, _ := zap.NewDevelopment()
	return NewHandler(&pluginconfig.Config{Plugin: pluginconfig.PluginInfoConfig{Name: "test-plugin"}}, logger), app
}

func applicationParams(t *testing.T, req map[string]any) *structpb.Struct {
	t.Helper()
	params, err := structpb.NewStruct(map[string]any{
		"provider": string(types.ProviderSystem), "component_type": string(types.ComponentTypeCluster),
		pkgplugin.ConfigKeyApplicationRequest: req,
	})
	require.NoError(t, err)
	return params
}

func TestHandler_ReleasePlan(t *testing.T) {
	h, app := newDynamicAppHandler(t, true)
	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:  pkgplugin.ActionReleasePlan,
		InputParams: applicationParams(t, map[string]any{"action": "update", "config": map[string]any{"v": "1"}}),
	})
	require.NoError(t, err)
	require.True(t, resp.Success, resp.ErrorMessage)
	steps, err := pkgplugin.ReleasePlanFromOutput(resp.Output)
	require.NoError(t, err)
	assert.Equal(t, []pkgplugin.ReleaseStepPlan{{Name: "prepare_package", TimeoutSeconds: 1800}, {Name: "start"}}, steps)
	assert.Equal(t, "update", app.gotAction)
	assert.Equal(t, map[string]any{"v": "1"}, app.gotConfig)

	resp, err = h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName:  pkgplugin.ActionReleasePlan,
		InputParams: applicationParams(t, map[string]any{"action": "create", "config": map[string]any{"bad": true}}),
	})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, pkgplugin.ErrorCodeValidation, resp.ErrorCode, "配置错误以校验错误码返回")

	h, _ = newDynamicAppHandler(t, false)
	resp, err = h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionReleasePlan, InputParams: applicationParams(t, map[string]any{"action": "create"}),
	})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Contains(t, resp.ErrorMessage, "未实现发布步骤规划")
}

func TestHandler_ValidateConfig(t *testing.T) {
	h, app := newDynamicAppHandler(t, true)
	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionValidateConfig,
		InputParams: applicationParams(t, map[string]any{
			"config": map[string]any{"v": "2"}, "applied": map[string]any{"v": "1"},
			"carrier": map[string]any{"type": "sandbox", "config": map[string]any{"replicas": 1}},
		}),
	})
	require.NoError(t, err)
	require.True(t, resp.Success, resp.ErrorMessage)
	assert.Equal(t, map[string]any{"v": "2"}, app.gotConfig)
	assert.Equal(t, map[string]any{"v": "1"}, app.gotApplied)
	assert.Equal(t, "sandbox", app.gotCarrier.Type)

	resp, err = h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionValidateConfig, InputParams: applicationParams(t, map[string]any{"config": map[string]any{"bad": true}}),
	})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, pkgplugin.ErrorCodeValidation, resp.ErrorCode)
	assert.Contains(t, resp.ErrorMessage, "package.source 非法")

	h, _ = newDynamicAppHandler(t, false)
	resp, err = h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionValidateConfig, InputParams: applicationParams(t, map[string]any{}),
	})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Contains(t, resp.ErrorMessage, "未实现应用配置校验")
}

func TestHandler_AdvertisesApplicationActions(t *testing.T) {
	h, _ := newDynamicAppHandler(t, true)
	info, err := h.GetPluginInfo(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	assert.Contains(t, info.Capabilities.StandardActions, pkgplugin.ActionReleasePlan)
	assert.Contains(t, info.Capabilities.StandardActions, pkgplugin.ActionValidateConfig)
}
