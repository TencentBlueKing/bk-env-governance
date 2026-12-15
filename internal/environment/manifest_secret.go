package environment

import (
	"fmt"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const schemaAnnotationSecret = "x-secret"

// secretFieldFunc 处理 data 中名为 name 的密文字段；previous 为已有配置中同一位置的对象，可能为 nil。
type secretFieldFunc func(data, previous map[string]any, name string)

// maskManifestSecrets 按模板 specSchema 与策略 itemSchema 中的 x-secret 注解对导出配置脱敏（原地修改）。
func maskManifestSecrets(
	component *ApplyManifestComponent,
	config map[string]any,
	template *model.ComponentTemplate,
	instanceType string,
) error {
	decls, err := subresource.FromTemplate(template, instanceType)
	if err != nil {
		return err
	}
	return walkManifestSecrets(decls, config, component.Policies, nil, func(data, _ map[string]any, name string) {
		data[name] = redact.Masked
	})
}

// restoreMaskedSecrets 处理导入 YAML 中的脱敏占位值：已有实例沿用当前生效配置中的值，
// 新建实例移除该字段（由 Schema 默认值或必填校验决定后续行为）。策略条目按条目 key 对齐。
func restoreMaskedSecrets(
	component *ApplyManifestComponent,
	template *model.ComponentTemplate,
	instance *model.ComponentInstance,
) error {
	decls, err := subresource.FromTemplate(template, component.InstanceType)
	if err != nil {
		return fmt.Errorf("component %q template declarations: %w", component.Name, err)
	}
	var applied map[string]any
	if instance != nil {
		if applied, err = subresource.DecodeConfig(instance.GetEffectiveConfig()); err != nil {
			return fmt.Errorf("component %q input config: %w", component.Name, err)
		}
	}
	component.InputConfig = normalizeYAMLMap(component.InputConfig)
	component.Policies = normalizeYAMLMap(component.Policies)
	err = walkManifestSecrets(decls, component.InputConfig, component.Policies, applied,
		func(data, previous map[string]any, name string) {
			if data[name] != redact.Masked {
				return
			}
			if prev, ok := previous[name]; ok && prev != redact.Masked {
				data[name] = prev
			} else {
				delete(data, name)
			}
		})
	if err != nil {
		return fmt.Errorf("component %q: %w", component.Name, err)
	}
	return nil
}

// walkManifestSecrets 遍历基础配置与全部策略条目中的密文字段；previous 为已有生效配置（含 policies），
// 策略条目按条目 key 与已有条目对齐。
func walkManifestSecrets(
	decls *subresource.Declarations,
	base, policies, previous map[string]any,
	fn secretFieldFunc,
) error {
	previousBase, previousPolicies := subresource.SplitConfig(previous)
	walkSecretFields(base, previousBase, decls.SpecSchema, fn)
	for _, contract := range decls.Contracts {
		items, err := subresource.PolicyItems(policies, contract.GetField())
		if err != nil {
			return err
		}
		previousItems, _ := subresource.PolicyItems(previousPolicies, contract.GetField())
		byKey := make(map[string]map[string]any, len(previousItems))
		for _, item := range previousItems {
			byKey[subresource.PolicyKey(contract, item)] = item
		}
		schema := contract.GetItemSchema().AsMap()
		for _, item := range items {
			walkSecretFields(item, byKey[subresource.PolicyKey(contract, item)], schema, fn)
		}
	}
	return nil
}

// walkSecretFields 按 schema 的 properties 下钻 data（previous 同步下钻），对标注 x-secret 且有值的字段调用 fn。
func walkSecretFields(data, previous, schema map[string]any, fn secretFieldFunc) {
	props, _ := schema["properties"].(map[string]any)
	for name, raw := range props {
		def, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		value := data[name]
		if value == nil {
			continue
		}
		if secret, _ := def[schemaAnnotationSecret].(bool); secret {
			fn(data, previous, name)
			continue
		}
		if nested, ok := value.(map[string]any); ok {
			previousNested, _ := previous[name].(map[string]any)
			walkSecretFields(nested, previousNested, def, fn)
		}
	}
}
