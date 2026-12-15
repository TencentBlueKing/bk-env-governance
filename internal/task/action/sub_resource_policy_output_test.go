package action

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestMergePolicyOutputsIntoResponse_UpdateWithoutPassword_ShouldKeepPreviousOutputs(t *testing.T) {
	// 测试场景：账号创建成功时插件输出 user / password 写入策略输出；后续 update 只回传 user，密码保持不变
	inst := &storemodel.ComponentInstance{}
	resp := &plugin.ExecuteComponentResponse{}
	createOp := plugin.SubOp{
		Op: plugin.SubOpCreate, SubType: "account", SlotKey: "account/app_user", PolicyKey: "account/app_user",
	}
	created := plugin.SubResult{
		State: plugin.SubStateDone, Outputs: map[string]any{"user": "app_user", "password": "P@ss"},
	}

	require.NoError(t, mergePolicyOutputsIntoResponse(inst, resp,
		[]subResourceOutcome{{op: createOp, result: created}}, time.Now()))

	policies := resp.Output.AsMap()[subresource.ConfigKeyPolicies].(map[string]any)
	outputs := policies["account/app_user"].(map[string]any)["outputs"].(map[string]any)
	assert.Equal(t, map[string]any{"user": "app_user", "password": "P@ss"}, outputs)

	persisted, err := json.Marshal(map[string]any{subresource.ConfigKeyPolicies: policies})
	require.NoError(t, err)
	inst.OutputValues = persisted
	updateResp := &plugin.ExecuteComponentResponse{}
	updateOp := createOp
	updateOp.Op = plugin.SubOpUpdate
	updated := plugin.SubResult{State: plugin.SubStateDone, Outputs: map[string]any{"user": "app_user"}}

	require.NoError(t, mergePolicyOutputsIntoResponse(inst, updateResp,
		[]subResourceOutcome{{op: updateOp, result: updated}}, time.Now()))

	got := updateResp.Output.AsMap()[subresource.ConfigKeyPolicies].(map[string]any)
	assert.Equal(t, "P@ss", got["account/app_user"].(map[string]any)["outputs"].(map[string]any)["password"])
}

func TestMergePolicyOutputsIntoResponse_DeleteDone_ShouldRemovePolicyEntry(t *testing.T) {
	// 测试场景：账号删除成功后，策略输出中对应条目被移除
	persisted, err := json.Marshal(map[string]any{subresource.ConfigKeyPolicies: map[string]any{
		"account/app_user": map[string]any{"status": "effective", "outputs": map[string]any{"user": "app_user"}},
	}})
	require.NoError(t, err)
	inst := &storemodel.ComponentInstance{OutputValues: persisted}
	resp := &plugin.ExecuteComponentResponse{}
	deleteOp := plugin.SubOp{
		Op: plugin.SubOpDelete, SubType: "account", SlotKey: "account/app_user", PolicyKey: "account/app_user",
	}

	require.NoError(t, mergePolicyOutputsIntoResponse(inst, resp,
		[]subResourceOutcome{{op: deleteOp, result: plugin.SubResult{State: plugin.SubStateDone}}}, time.Now()))

	policies := resp.Output.AsMap()[subresource.ConfigKeyPolicies].(map[string]any)
	assert.NotContains(t, policies, "account/app_user")
}

func TestMergePolicyOutputsIntoResponse_SealedSpec_ShouldPersistCiphertext(t *testing.T) {
	// 测试场景：插件回传解密后的密码，平台以 Spec 中的密文写入策略输出，OutputValues 不出现明文
	inst := &storemodel.ComponentInstance{}
	resp := &plugin.ExecuteComponentResponse{}
	op := plugin.SubOp{
		Op: plugin.SubOpCreate, SubType: "account", SlotKey: "account/app_user", PolicyKey: "account/app_user",
		Spec: map[string]any{"name": "app_user", "password": "enc:v1:k1:c2VhbGVk"},
	}
	done := plugin.SubResult{
		State: plugin.SubStateDone, Outputs: map[string]any{"user": "app_user", "password": "Secr3t_Pwd"},
	}

	require.NoError(t, mergePolicyOutputsIntoResponse(inst, resp,
		[]subResourceOutcome{{op: op, result: done}}, time.Now()))

	policies := resp.Output.AsMap()[subresource.ConfigKeyPolicies].(map[string]any)
	outputs := policies["account/app_user"].(map[string]any)["outputs"].(map[string]any)
	assert.Equal(t, map[string]any{"user": "app_user", "password": "enc:v1:k1:c2VhbGVk"}, outputs)
}
