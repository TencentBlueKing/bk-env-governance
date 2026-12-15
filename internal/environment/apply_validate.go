package environment

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/Tencent/bk-env-governance/internal/componentconfig"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/jsonutil"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func validateApplyCommittedConfig(
	instance *model.ComponentInstance,
	template *model.ComponentTemplate,
	desired model.JSON,
) (model.JSON, error) {
	if instance == nil || len(instance.InputConfig) == 0 {
		return desired, nil
	}
	// 策略与 inputConfig 同级，按整体替换处理；以下仅校验与合并基础配置。
	desired, policies, err := splitPoliciesJSON(desired)
	if err != nil {
		return nil, fmt.Errorf("component %q input config: %w", instance.Name, err)
	}
	baseline, _, err := splitPoliciesJSON(instance.InputConfig)
	if err != nil {
		return nil, fmt.Errorf("component %q input config: %w", instance.Name, err)
	}
	merged, err := mergeApplyCommittedBaseConfig(instance, template, baseline, desired)
	if err != nil {
		return nil, err
	}
	return withPoliciesJSON(merged, policies)
}

func mergeApplyCommittedBaseConfig(
	instance *model.ComponentInstance,
	template *model.ComponentTemplate,
	baseline model.JSON,
	desired model.JSON,
) (model.JSON, error) {
	schema, err := componentconfig.ResolveInputSchema(template, instance.InstanceType, true)
	if err != nil {
		return nil, fmt.Errorf("component %q update schema: %w", instance.Name, err)
	}
	if schema == nil {
		changed, err := componentconfig.HasResourceConfigChanged(baseline, desired)
		if err != nil {
			return nil, fmt.Errorf("component %q input config: %w", instance.Name, err)
		}
		if changed {
			return nil, fmt.Errorf("component %q does not support updating deployed inputConfig", instance.Name)
		}
		return desired, nil
	}
	desiredMap, err := componentconfig.DecodeObject(desired)
	if err != nil {
		return nil, fmt.Errorf("component %q input config: %w", instance.Name, err)
	}
	if err := validateApplyImmutableFields(instance, desiredMap, schema); err != nil {
		return nil, err
	}
	merged, err := componentconfig.MergeSchemaFieldsReplacingLifecycleHooks(
		baseline,
		desiredMap,
		schema,
	)
	if err != nil {
		return nil, fmt.Errorf("component %q update input config: %w", instance.Name, err)
	}
	return merged, nil
}

func validateApplyImmutableFields(
	instance *model.ComponentInstance,
	desired map[string]any,
	schema map[string]any,
) error {
	baseline, err := componentconfig.DecodeObject(instance.InputConfig)
	if err != nil {
		return fmt.Errorf("component %q input config: %w", instance.Name, err)
	}
	properties, _ := schema["properties"].(map[string]any)
	keys := make([]string, 0, len(desired))
	for key := range desired {
		if key != applyHooksKey && key != subresource.ConfigKeyPolicies {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		definition, declared := properties[key].(map[string]any)
		readOnly, _ := definition["readOnly"].(bool)
		if declared && !readOnly {
			continue
		}
		baselineValue, exists := baseline[key]
		if exists && applyConfigValuesEqual(baselineValue, desired[key]) {
			continue
		}
		if readOnly {
			return fmt.Errorf("component %q readOnly field %q cannot be changed", instance.Name, key)
		}
		return fmt.Errorf(
			"component %q field %q is not declared in update schema and cannot be changed",
			instance.Name,
			key,
		)
	}
	return nil
}

func applyConfigValuesEqual(left, right any) bool {
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && jsonutil.SemanticEqual(leftJSON, rightJSON)
}

func applyMergedDesiredConfig(component *ApplyManifestComponent, desired model.JSON) error {
	config, err := componentconfig.DecodeObject(desired)
	if err != nil {
		return err
	}
	hooksRaw := config["hooks"]
	delete(config, "hooks")
	if policies, ok := config[subresource.ConfigKeyPolicies].(map[string]any); ok {
		component.Policies = policies
	}
	delete(config, subresource.ConfigKeyPolicies)
	component.InputConfig = config
	if hooksRaw == nil {
		component.Hooks = nil
		return nil
	}
	encoded, err := json.Marshal(hooksRaw)
	if err != nil {
		return err
	}
	var hooks []ManifestHook
	if err := json.Unmarshal(encoded, &hooks); err != nil {
		return err
	}
	component.Hooks = hooks
	return nil
}

// splitPoliciesJSON 拆出配置中的 policies 保留字段，返回去掉策略的配置与策略本身（无策略时为 nil）。
func splitPoliciesJSON(raw model.JSON) (model.JSON, any, error) {
	config, err := componentconfig.DecodeObject(raw)
	if err != nil {
		return nil, nil, err
	}
	policies, ok := config[subresource.ConfigKeyPolicies]
	if !ok {
		return raw, nil, nil
	}
	delete(config, subresource.ConfigKeyPolicies)
	encoded, err := json.Marshal(config)
	if err != nil {
		return nil, nil, err
	}
	return model.JSON(encoded), policies, nil
}

// withPoliciesJSON 将策略写回配置的 policies 保留字段；policies 为 nil 时原样返回。
func withPoliciesJSON(raw model.JSON, policies any) (model.JSON, error) {
	if policies == nil {
		return raw, nil
	}
	config, err := componentconfig.DecodeObject(raw)
	if err != nil {
		return nil, err
	}
	config[subresource.ConfigKeyPolicies] = policies
	encoded, err := json.Marshal(config)
	if err != nil {
		return nil, err
	}
	return model.JSON(encoded), nil
}
