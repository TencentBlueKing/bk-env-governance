package plugin

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func mustStruct(t *testing.T, m map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(m)
	require.NoError(t, err)
	return s
}

// recordingClient 记录请求并返回预置响应的插件客户端。
type recordingClient struct {
	req  *ExecuteComponentRequest
	resp *ExecuteComponentResponse
	err  error
}

func (c *recordingClient) ExecuteComponent(_ context.Context, req *ExecuteComponentRequest) (*ExecuteComponentResponse, error) {
	c.req = req
	return c.resp, c.err
}

var testTarget = ApplicationTarget{
	PluginService: "platform-plugin", Provider: "system", ComponentType: "binary_app",
	ComponentID: "cmp-1", InstanceType: "managed", Timeout: 30,
}

func TestClientApplication_PlanReleaseSteps_RoundTrip(t *testing.T) {
	out, err := ReleasePlanToOutput([]ReleaseStepPlan{{Name: "prepare_package", TimeoutSeconds: 1800}, {Name: "deploy"}})
	require.NoError(t, err)
	client := &recordingClient{resp: &ExecuteComponentResponse{Success: true, Output: mustStruct(t, out)}}

	steps, err := ClientApplication{Client: client}.PlanReleaseSteps(context.Background(), testTarget, "create",
		map[string]any{"package": map[string]any{"version": "1.0"}})
	require.NoError(t, err)
	assert.Equal(t, []ReleaseStepPlan{{Name: "prepare_package", TimeoutSeconds: 1800}, {Name: "deploy"}}, steps)

	assert.Equal(t, ActionReleasePlan, client.req.Action)
	assert.Equal(t, "platform-plugin", client.req.PluginService)
	assert.Equal(t, "binary_app", client.req.ComponentType)
	assert.Equal(t, int32(30), client.req.Timeout)
	fields := client.req.Config.AsMap()
	assert.Equal(t, "system", fields["provider"], "按 provider / component_type 路由到组件插件")
	assert.Equal(t, "binary_app", fields["component_type"])
	req, err := ApplicationRequestFromConfig(fields)
	require.NoError(t, err)
	assert.Equal(t, "create", req.Action)
	assert.Equal(t, map[string]any{"version": "1.0"}, req.Config["package"])
}

func TestClientApplication_ValidateConfig_ErrorMapping(t *testing.T) {
	carrier := &CarrierRef{Type: "sandbox", Config: map[string]any{"replicas": float64(1)}}

	client := &recordingClient{resp: &ExecuteComponentResponse{Success: true}}
	app := ClientApplication{Client: client}
	require.NoError(t, app.ValidateConfig(context.Background(), testTarget,
		map[string]any{"a": "1"}, map[string]any{"a": "0"}, carrier))
	assert.Equal(t, ActionValidateConfig, client.req.Action)
	req, err := ApplicationRequestFromConfig(client.req.Config.AsMap())
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"a": "1"}, req.Config)
	assert.Equal(t, map[string]any{"a": "0"}, req.Applied)
	assert.Equal(t, carrier, req.Carrier)

	client.resp = &ExecuteComponentResponse{ErrorCode: ErrorCodeValidation, ErrorMessage: "package.source 非法"}
	err = app.ValidateConfig(context.Background(), testTarget, nil, nil, nil)
	require.True(t, IsConfigInvalid(err), "插件校验错误映射为配置不合法")
	assert.EqualError(t, err, "package.source 非法")

	client.resp = &ExecuteComponentResponse{ErrorCode: "INTERNAL_ERROR", ErrorMessage: "boom"}
	err = app.ValidateConfig(context.Background(), testTarget, nil, nil, nil)
	require.Error(t, err)
	assert.False(t, IsConfigInvalid(err), "插件内部错误不是配置错误")

	client.resp, client.err = nil, errors.New("unavailable")
	err = app.ValidateConfig(context.Background(), testTarget, nil, nil, nil)
	require.ErrorContains(t, err, "unavailable")
	assert.False(t, IsConfigInvalid(err))

	assert.ErrorContains(t, ClientApplication{}.ValidateConfig(context.Background(), testTarget, nil, nil, nil),
		"not configured")
}

func TestReleasePlanFromOutput_Invalid(t *testing.T) {
	_, err := ReleasePlanFromOutput(nil)
	assert.Error(t, err)
	_, err = ReleasePlanFromOutput(mustStruct(t, map[string]any{}))
	assert.ErrorContains(t, err, OutputKeyReleaseSteps)
	_, err = ApplicationRequestFromConfig(map[string]any{})
	assert.ErrorContains(t, err, "missing "+ConfigKeyApplicationRequest)
}
