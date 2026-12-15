package action

import (
	"encoding/json"
	"fmt"
	"time"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	policyStateKeyStatus  = "status"
	policyStatusEffective = "effective"
)

// mergePolicyOutputsIntoResponse 将已生效子资源的策略输出合并到 resp.Output.policies。
func mergePolicyOutputsIntoResponse(
	inst *storemodel.ComponentInstance,
	resp *plugin.ExecuteComponentResponse,
	outcomes []subResourceOutcome,
	now time.Time,
) error {
	policies, err := persistedPolicies(inst)
	if err != nil {
		return err
	}

	changed := false
	updatedAt := now.UTC().Format(time.RFC3339)
	for _, o := range outcomes {
		if o.op.PolicyKey == "" || o.result.State != plugin.SubStateDone {
			continue
		}
		if o.op.Op == plugin.SubOpDelete {
			if _, exists := policies[o.op.PolicyKey]; exists {
				delete(policies, o.op.PolicyKey)
				changed = true
			}
			continue
		}
		outputs := map[string]any{}
		if prev, ok := policies[o.op.PolicyKey].(map[string]any); ok {
			if prevOutputs, ok := prev["outputs"].(map[string]any); ok {
				for k, v := range prevOutputs {
					outputs[k] = v
				}
			}
		}
		for k, v := range o.result.Outputs {
			outputs[k] = v
		}
		// Spec 中同名为密文时保留密文落库
		for k := range o.result.Outputs {
			if sealed, ok := o.op.Spec[k].(string); ok && subresource.IsSealed(sealed) {
				outputs[k] = sealed
			}
		}
		state := map[string]any{policyStateKeyStatus: policyStatusEffective, "updated_at": updatedAt}
		if len(outputs) > 0 {
			state["outputs"] = outputs
		}
		policies[o.op.PolicyKey] = state
		changed = true
	}
	if !changed {
		return nil
	}

	val, err := structpb.NewValue(policies)
	if err != nil {
		return fmt.Errorf("编码策略输出失败: %w", err)
	}
	if resp.Output == nil {
		resp.Output = &structpb.Struct{}
	}
	if resp.Output.Fields == nil {
		resp.Output.Fields = make(map[string]*structpb.Value)
	}
	resp.Output.Fields[subresource.ConfigKeyPolicies] = val
	return nil
}

// persistedPolicies 返回组件已持久化输出中的 policies（副本）。
func persistedPolicies(inst *storemodel.ComponentInstance) (map[string]any, error) {
	policies := map[string]any{}
	if inst == nil || len(inst.OutputValues) == 0 {
		return policies, nil
	}
	var out map[string]any
	if err := json.Unmarshal(inst.OutputValues, &out); err != nil {
		return nil, fmt.Errorf("解析组件输出失败: %w", err)
	}
	if prev, ok := out[subresource.ConfigKeyPolicies].(map[string]any); ok {
		for k, v := range prev {
			policies[k] = v
		}
	}
	return policies, nil
}
