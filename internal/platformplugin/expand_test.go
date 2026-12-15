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
	"github.com/Tencent/bk-env-governance/internal/application/testapp"
	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/internal/subresource/testplugin"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// expanderMockPlugin 在 mockPlugin 基础上委托测试插件实现策略展开。
type expanderMockPlugin struct {
	*mockPlugin
	impl *testplugin.Plugin
}

func (p *expanderMockPlugin) ExpandSubResources(
	ctx context.Context, req *pkgplugin.ExpandRequest,
) (*pkgplugin.ExpandResult, error) {
	return p.impl.ExpandSubResources(ctx, req)
}

func newExpandTestHandler(withExpander bool) *Handler {
	plugin.Clear()
	base := newMockPlugin(types.ComponentTypeCluster)
	if withExpander {
		plugin.Register(&expanderMockPlugin{mockPlugin: base, impl: &testplugin.Plugin{}})
	} else {
		plugin.Register(base)
	}
	logger, _ := zap.NewDevelopment()
	return NewHandler(&pluginconfig.Config{Plugin: pluginconfig.PluginInfoConfig{Name: "test-plugin"}}, logger)
}

func expandParams(t *testing.T) *structpb.Struct {
	t.Helper()
	params, err := structpb.NewStruct(map[string]any{
		"provider":       string(types.ProviderSystem),
		"component_type": string(types.ComponentTypeCluster),
		pkgplugin.ConfigKeyExpandRequest: map[string]any{
			"instance_type": "managed",
			"policies": []any{map[string]any{
				"field": "listeners", "key": "HTTP-80",
				"item": map[string]any{"protocol": "HTTP", "port": 80},
			}},
		},
	})
	require.NoError(t, err)
	return params
}

func TestHandler_ExpandSubResources(t *testing.T) {
	h := newExpandTestHandler(true)
	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionExpandSubResources, InputParams: expandParams(t),
	})
	require.NoError(t, err)
	require.True(t, resp.Success, resp.ErrorMessage)

	result, err := pkgplugin.ExpandResultFromOutput(resp.Output)
	require.NoError(t, err)
	require.Len(t, result.Resources, 1)
	assert.Equal(t, "listener", result.Resources[0].SubType)
	assert.Equal(t, "HTTP-80", result.Resources[0].SlotKey)
}

func TestHandler_ExpandSubResources_NotImplemented(t *testing.T) {
	h := newExpandTestHandler(false)
	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionExpandSubResources, InputParams: expandParams(t),
	})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Contains(t, resp.ErrorMessage, "未实现策略展开能力")
}

func TestHandler_AdvertisesExpandAction(t *testing.T) {
	h := newExpandTestHandler(true)
	info, err := h.GetPluginInfo(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	assert.Contains(t, info.Capabilities.StandardActions, pkgplugin.ActionExpandSubResources)
	assert.Contains(t, info.Capabilities.StandardActions, pkgplugin.ActionReleaseStep)
}

// releaseMockPlugin 在 mockPlugin 基础上委托示例应用执行发布步骤。
type releaseMockPlugin struct {
	*mockPlugin
	app *testapp.App
}

func (p *releaseMockPlugin) ExecuteReleaseStep(
	ctx context.Context, step *pkgplugin.ReleaseStepContext, config map[string]any,
) (map[string]any, error) {
	return p.app.ExecuteReleaseStep(ctx, step, config)
}

func TestHandler_ReleaseStep(t *testing.T) {
	plugin.Clear()
	app := &testapp.App{}
	plugin.Register(&releaseMockPlugin{mockPlugin: newMockPlugin(types.ComponentTypeCluster), app: app})
	logger, _ := zap.NewDevelopment()
	h := NewHandler(&pluginconfig.Config{Plugin: pluginconfig.PluginInfoConfig{Name: "test-plugin"}}, logger)

	params, err := structpb.NewStruct(map[string]any{
		"provider": string(types.ProviderSystem), "component_type": string(types.ComponentTypeCluster),
		"version":                      "2.0",
		pkgplugin.ConfigKeyReleaseStep: map[string]any{"step": "render", "index": 0, "action": "create"},
	})
	require.NoError(t, err)
	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionReleaseStep, InputParams: params,
	})
	require.NoError(t, err)
	require.True(t, resp.Success, resp.ErrorMessage)
	assert.Equal(t, "2.0", resp.Output.AsMap()["rendered_version"])
	assert.Equal(t, []string{"render"}, app.Executed)

	// 未实现发布步骤的组件返回失败
	h = newExpandTestHandler(false)
	resp, err = h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionReleaseStep, InputParams: params,
	})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Contains(t, resp.ErrorMessage, "未实现应用发布步骤")
}

// enrichingReleasePlugin 同时实现发布步骤与 ConfigEnricher，记录收到的上下文与配置。
type enrichingReleasePlugin struct {
	*mockPlugin
	action types.ActionType
	actx   plugin.ActionContext
	config map[string]any
}

func (p *enrichingReleasePlugin) EnrichConfig(
	action types.ActionType, config map[string]interface{}, actx plugin.ActionContext,
) {
	p.action, p.actx = action, actx
	config["_operator"] = actx.Operator
}

func (p *enrichingReleasePlugin) ExecuteReleaseStep(
	_ context.Context, _ *pkgplugin.ReleaseStepContext, config map[string]any,
) (map[string]any, error) {
	p.config = config
	return map[string]any{}, nil
}

func TestHandler_ReleaseStepEnrichesConfig(t *testing.T) {
	plugin.Clear()
	p := &enrichingReleasePlugin{mockPlugin: newMockPlugin(types.ComponentTypeCluster)}
	plugin.Register(p)
	logger, _ := zap.NewDevelopment()
	h := NewHandler(&pluginconfig.Config{Plugin: pluginconfig.PluginInfoConfig{Name: "test-plugin"}}, logger)

	params, err := structpb.NewStruct(map[string]any{
		"provider": string(types.ProviderSystem), "component_type": string(types.ComponentTypeCluster),
		pkgplugin.ConfigKeyReleaseStep: map[string]any{"step": "push_config", "index": 1, "action": "update"},
	})
	require.NoError(t, err)
	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionReleaseStep, InputParams: params, ComponentId: "cmp-game",
		Context: map[string]string{"space_id": "sp-1", "created_by": "alice", "last_edited_by": "bob"},
	})
	require.NoError(t, err)
	require.True(t, resp.Success, resp.ErrorMessage)
	assert.Equal(t, types.ActionUpdate, p.action)
	assert.Equal(t, "cmp-game", p.actx.ComponentID)
	assert.Equal(t, "sp-1", p.actx.RequestContext["space_id"])
	assert.NotEmpty(t, p.actx.Operator)
	assert.Equal(t, p.actx.Operator, p.config["_operator"], "发布步骤拿到补全后的 config")
}
