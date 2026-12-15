package clb

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// referenceConfig 构造环境引用实例的运行时配置：source_component 来自实例配置，
// bk_biz_id / load_balancer_id 由任务层从源 CLB 合并。
func referenceConfig(t *testing.T, plan []pkgplugin.SubOp, baseOp string) map[string]any {
	return map[string]any{
		"instance_type":    string(types.InstanceTypeReference),
		"source_component": "shared_clb",
		"bk_biz_id":        float64(100),
		"load_balancer_id": "lb-cloud",
		pkgplugin.ConfigKeyPlatform: map[string]any{
			"base_op": baseOp, "sub_plan": toAnySlice(t, plan),
		},
	}
}

func TestTemplate_DeclaresReferenceInstanceType(t *testing.T) {
	tmpl := New(nil, zap.NewNop()).Template()
	def := tmpl.InstanceTypes[types.InstanceTypeReference]
	require.NotNil(t, def, "clb 声明环境引用实例类型")

	props := def.SpecSchema["properties"].(map[string]any)
	assert.Equal(t, []string{"source_component"}, mapKeys(props))
	assert.Equal(t, "immutable", props["source_component"].(map[string]any)["x-update"])
	assert.Equal(t, "forbid", props["source_component"].(map[string]any)["x-ref"])
	assert.Equal(t, []string{"source_component"}, def.SpecSchema["required"])
	require.NotNil(t, def.Lifecycle.Create)
	require.NotNil(t, def.Lifecycle.Update)
	require.NotNil(t, def.Lifecycle.Delete)
	assert.Equal(t, []string{"source_component"}, def.Lifecycle.Create.InputSchema["required"])
}

func TestCreate_ReferenceVerifiesSourceCLBAndRunsSubPlan(t *testing.T) {
	f := newFakeHCM()
	subs, err := expandReq(t, &pkgplugin.ExpandRequest{
		OwnerComponentID: "cmp-env-a",
		Policies: []pkgplugin.ResolvedPolicy{
			namedListenerPolicy("dirsvr", "TCP", map[string]any{"port": float64(10000)}),
			rulePolicy("dirsvr/", map[string]any{"listener": "dirsvr"}),
		},
	})
	require.NoError(t, err)
	plan := []pkgplugin.SubOp{createOp(t, subs[0]), createOp(t, subs[1])}

	out, err := newPolicyPlugin(f).Create(context.Background(), referenceConfig(t, plan, pkgplugin.BaseOpCreate))
	require.NoError(t, err)
	clbOut := out.(*types.CLBOutput)
	assert.Equal(t, "lb-cloud", clbOut.LoadBalancerID, "继承源 CLB 的基础输出")
	assert.True(t, clbOut.Status.Ready)
	require.Len(t, clbOut.SubResults, 2)
	assert.Equal(t, pkgplugin.SubStateDone, clbOut.SubResults[0].State)
	require.Len(t, f.listeners, 1)
	assert.Equal(t, "bkenv-cmp-env-a-dirsvr", f.listeners[0].Name)
}

func TestDelete_ReferenceReclaimsOwnSubResourcesWithoutDeletingCLB(t *testing.T) {
	f := newFakeHCM()
	f.listeners = []hcm.ListenerInfo{{ID: "lbl-1", Name: "bkenv-cmp-env-a-dirsvr", Protocol: "TCP", Port: 10000}}
	op := deleteOp(subListener, "cmp-env-a/dirsvr", listenerApplied("TCP", 0))
	op.AllocValue = 10000

	out, err := newPolicyPlugin(f).Delete(context.Background(),
		referenceConfig(t, []pkgplugin.SubOp{op}, pkgplugin.BaseOpDelete))
	require.NoError(t, err)
	clbOut := out.(*types.CLBOutput)
	require.Len(t, clbOut.SubResults, 1)
	assert.Equal(t, pkgplugin.SubStatePending, clbOut.SubResults[0].State, "删除监听器为异步任务")
	assert.Contains(t, f.calls, "delete_listener")
	assert.Empty(t, f.deletedLB, "引用实例删除不销毁共享 CLB")

	f.finishTasks(hcm.TaskManagementSuccess)
	out, err = newPolicyPlugin(f).Delete(context.Background(),
		referenceConfig(t, nextRound([]pkgplugin.SubOp{op}, clbOut.SubResults), pkgplugin.BaseOpDelete))
	require.NoError(t, err)
	clbOut = out.(*types.CLBOutput)
	assert.Equal(t, pkgplugin.SubStateDone, clbOut.SubResults[0].State)
	assert.True(t, clbOut.Status.Ready)
	assert.Empty(t, f.deletedLB)
}

func TestDelete_ReferenceWithoutSubPlanIsNoop(t *testing.T) {
	f := newFakeHCM()
	cfg := referenceConfig(t, nil, pkgplugin.BaseOpDelete)
	delete(cfg, pkgplugin.ConfigKeyPlatform)
	_, err := newPolicyPlugin(f).Delete(context.Background(), cfg)
	require.NoError(t, err)
	assert.Empty(t, f.deletedLB)
	assert.Empty(t, f.calls)
}
