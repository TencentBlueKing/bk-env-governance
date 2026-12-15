package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestIsDynamic(t *testing.T) {
	assert.True(t, application.IsDynamic(&componentpb.ApplicationDefinition{Flow: "binary", DynamicReleaseSteps: true}))
	assert.False(t, application.IsDynamic(appDef()))
	assert.False(t, application.IsDynamic(nil))
}

func TestCarrierRefFor(t *testing.T) {
	lookup := func(name string) (application.CarrierInfo, bool) {
		if name == "sbx_game" {
			return application.CarrierInfo{ComponentType: "sandbox", Config: map[string]any{"replicas": 2}}, true
		}
		return application.CarrierInfo{}, false
	}
	assert.Equal(t, &plugin.CarrierRef{Type: "sandbox", Config: map[string]any{"replicas": 2}},
		application.CarrierRefFor(carrierConfig("sandbox", "sbx_game"), lookup))
	assert.Nil(t, application.CarrierRefFor(carrierConfig("sandbox", "missing"), lookup), "载体不存在")
	assert.Nil(t, application.CarrierRefFor(map[string]any{}, lookup), "未填写载体")
	assert.Nil(t, application.CarrierRefFor(carrierConfig(1, 2), lookup), "载体结构非法")
	assert.Nil(t, application.CarrierRefFor(carrierConfig("sandbox", "sbx_game"), nil))
}

// fakeValidator 记录插件校验调用并返回预置结果。
type fakeValidator struct {
	calls   int
	target  plugin.ApplicationTarget
	carrier *plugin.CarrierRef
	err     error
}

func (f *fakeValidator) ValidateConfig(
	_ context.Context, target plugin.ApplicationTarget, _, _ map[string]any, carrier *plugin.CarrierRef,
) error {
	f.calls++
	f.target, f.carrier = target, carrier
	return f.err
}

func TestValidateConfig(t *testing.T) {
	dynamic := &componentpb.ApplicationDefinition{
		Flow: "binary", CarrierTypes: []string{"cvm"}, EndpointKind: "instances", DynamicReleaseSteps: true,
	}
	lookup := func(name string) (application.CarrierInfo, bool) {
		if name == "cvm_group" {
			return application.CarrierInfo{ComponentType: "cvm", Config: map[string]any{"region": "gz"}}, true
		}
		return application.CarrierInfo{}, false
	}
	tpl := &model.ComponentTemplate{Provider: "system", ComponentType: "binary_app"}
	target := application.TargetFor(tpl, "cmp-1", "managed")
	assert.Equal(t, "platform-plugin", target.PluginService, "模板未声明 source 时路由到 platform-plugin")
	ctx := context.Background()

	v := &fakeValidator{}
	require.NoError(t, application.ValidateConfig(ctx, v, target, dynamic, carrierConfig("cvm", "cvm_group"), nil, lookup))
	assert.Equal(t, 1, v.calls)
	assert.Equal(t, target, v.target)
	assert.Equal(t, &plugin.CarrierRef{Type: "cvm", Config: map[string]any{"region": "gz"}}, v.carrier)

	// 载体错误先于插件校验，且归为配置不合法
	v = &fakeValidator{}
	err := application.ValidateConfig(ctx, v, target, dynamic, carrierConfig("cvm", "cvm_x"), nil, lookup)
	require.True(t, plugin.IsConfigInvalid(err))
	assert.ErrorContains(t, err, "不存在")
	assert.Zero(t, v.calls)

	// 插件判定配置不合法 / 插件不可用原样透传
	v = &fakeValidator{err: &plugin.ConfigInvalidError{Message: "仅支持 sandbox"}}
	err = application.ValidateConfig(ctx, v, target, dynamic, carrierConfig("cvm", "cvm_group"), nil, lookup)
	assert.True(t, plugin.IsConfigInvalid(err))
	v = &fakeValidator{err: errors.New("unavailable")}
	err = application.ValidateConfig(ctx, v, target, dynamic, carrierConfig("cvm", "cvm_group"), nil, lookup)
	assert.False(t, plugin.IsConfigInvalid(err))
	err = application.ValidateConfig(ctx, nil, target, dynamic, carrierConfig("cvm", "cvm_group"), nil, lookup)
	assert.ErrorContains(t, err, "未配置插件客户端")

	// 非动态应用只做载体校验，不调用插件；非应用模板不校验
	v = &fakeValidator{}
	require.NoError(t, application.ValidateConfig(ctx, v, target, appDef(), carrierConfig("cvm", "cvm_group"), nil, lookup))
	require.NoError(t, application.ValidateConfig(ctx, v, target, nil, map[string]any{}, nil, lookup))
	assert.Zero(t, v.calls)
}
