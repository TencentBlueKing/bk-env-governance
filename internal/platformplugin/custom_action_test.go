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

// customActionMockPlugin 记录自定义动作调用并返回预置输出。
type customActionMockPlugin struct {
	*mockPlugin
	gotAction *pkgplugin.CustomActionContext
	gotConfig map[string]any
	output    any
	err       error
}

func (p *customActionMockPlugin) ExecuteCustomAction(
	_ context.Context, action *pkgplugin.CustomActionContext, config map[string]any,
) (any, error) {
	p.gotAction = action
	p.gotConfig = config
	return p.output, p.err
}

func newCustomActionHandler(p plugin.Plugin) *Handler {
	plugin.Clear()
	plugin.Register(p)
	logger, _ := zap.NewDevelopment()
	return NewHandler(&pluginconfig.Config{Plugin: pluginconfig.PluginInfoConfig{Name: "test-plugin"}}, logger)
}

func customActionParams(t *testing.T) *structpb.Struct {
	t.Helper()
	params, err := structpb.NewStruct(map[string]any{
		"provider":                      string(types.ProviderSystem),
		"component_type":                string(types.ComponentTypeCluster),
		"app_id":                        float64(2001),
		pkgplugin.ConfigKeyCustomAction: map[string]any{"name": "truncate"},
	})
	require.NoError(t, err)
	return params
}

func TestHandler_CustomAction_RoutesToExecutor(t *testing.T) {
	p := &customActionMockPlugin{
		mockPlugin: newMockPlugin(types.ComponentTypeCluster),
		output: map[string]any{
			"pending_tasks": []any{map[string]any{"ref_id": "1"}},
			"status":        map[string]any{"ready": false, "phase": "awaiting_transaction"},
		},
	}
	h := newCustomActionHandler(p)

	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionCustomAction, ComponentId: "cmp-1", InstanceType: "managed",
		InputParams: customActionParams(t),
	})
	require.NoError(t, err)
	require.True(t, resp.Success, resp.ErrorMessage)
	assert.False(t, resp.ComponentReady)
	assert.Equal(t, "awaiting_transaction", resp.ComponentPhase)
	assert.NotEmpty(t, resp.Output.AsMap()["pending_tasks"])

	require.NotNil(t, p.gotAction)
	assert.Equal(t, "truncate", p.gotAction.Name)
	assert.NotContains(t, p.gotConfig, pkgplugin.ConfigKeyCustomAction)
	assert.Equal(t, float64(2001), p.gotConfig["app_id"])
	assert.Equal(t, "managed", p.gotConfig["instance_type"])
	assert.Equal(t, "cmp-1", p.gotConfig["component_id"])
}

func TestHandler_CustomAction_ExecutorErrorFails(t *testing.T) {
	p := &customActionMockPlugin{
		mockPlugin: newMockPlugin(types.ComponentTypeCluster),
		err:        types.ErrPrerequisiteNotMet("存在进行中的清档操作"),
	}
	h := newCustomActionHandler(p)

	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionCustomAction, InputParams: customActionParams(t),
	})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Contains(t, resp.ErrorMessage, "存在进行中的清档操作")
}

func TestHandler_CustomAction_ErrorKeepsPartialOutput(t *testing.T) {
	p := &customActionMockPlugin{
		mockPlugin: newMockPlugin(types.ComponentTypeCluster),
		output:     map[string]any{"pending_tasks": []any{map[string]any{"ref_id": "1", "zone_id": float64(9001)}}},
		err:        types.ErrOperationFailed("truncate tcaplus tables in zone 9002", assert.AnError),
	}
	h := newCustomActionHandler(p)

	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionCustomAction, InputParams: customActionParams(t),
	})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	require.NotNil(t, resp.Output, "已提交的外部事务须随失败响应返回，供任务层落库")
	assert.NotEmpty(t, resp.Output.AsMap()["pending_tasks"])
}

func TestHandler_CustomAction_NotImplemented(t *testing.T) {
	h := newCustomActionHandler(newMockPlugin(types.ComponentTypeCluster))

	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionCustomAction, InputParams: customActionParams(t),
	})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, types.ErrCodeValidationError, resp.ErrorCode)
	assert.Contains(t, resp.ErrorMessage, "未实现自定义动作")
}

func TestHandler_CustomAction_MissingContext(t *testing.T) {
	p := &customActionMockPlugin{mockPlugin: newMockPlugin(types.ComponentTypeCluster)}
	h := newCustomActionHandler(p)
	params, err := structpb.NewStruct(map[string]any{
		"provider": string(types.ProviderSystem), "component_type": string(types.ComponentTypeCluster),
	})
	require.NoError(t, err)

	resp, err := h.ExecuteAction(context.Background(), &pb.ActionRequest{
		ActionName: pkgplugin.ActionCustomAction, InputParams: params,
	})
	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Nil(t, p.gotAction)
}

func TestHandler_AdvertisesCustomAction(t *testing.T) {
	h := newCustomActionHandler(newMockPlugin(types.ComponentTypeCluster))
	info, err := h.GetPluginInfo(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	assert.Contains(t, info.Capabilities.StandardActions, pkgplugin.ActionCustomAction)
}
