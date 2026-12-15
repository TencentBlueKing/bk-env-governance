package environment

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/jsonutil"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const (
	// applyHooksKey 是生命周期 Hook 在配置中的保留字段名。
	applyHooksKey      = "hooks"
	applyBlockMetadata = "metadata"
)

var applyChangedBlockOrder = []string{
	applyBlockMetadata, "inputConfig", subresource.ConfigKeyPolicies, applyHooksKey, "dependencies",
}

func buildApplyDesiredConfig(component ApplyManifestComponent) (model.JSON, error) {
	config := normalizeYAMLMap(component.InputConfig)
	if config == nil {
		config = make(map[string]any)
	}
	hooks := append([]ManifestHook(nil), component.Hooks...)
	sort.SliceStable(hooks, func(i, j int) bool {
		if hooks[i].OrderIndex == hooks[j].OrderIndex {
			return hooks[i].Name < hooks[j].Name
		}
		return hooks[i].OrderIndex < hooks[j].OrderIndex
	})
	if len(hooks) > 0 {
		config["hooks"] = hooks
	}
	if policies := normalizeYAMLMap(component.Policies); len(policies) > 0 {
		config[subresource.ConfigKeyPolicies] = policies
	}
	if len(config) == 0 {
		return model.JSON([]byte(`{}`)), nil
	}
	encoded, err := json.Marshal(config)
	return model.JSON(encoded), err
}

func applyChangedBlocks(
	existing *model.ComponentInstance,
	component ApplyManifestComponent,
	desiredConfig model.JSON,
	dependencies model.JSON,
) []string {
	if existing == nil {
		return nil
	}
	changed := make(map[string]bool, len(applyChangedBlockOrder))
	if existing.DisplayName != component.DisplayName || existing.Description != component.Description {
		changed["metadata"] = true
	}
	existingWithPolicies, existingHooks := splitApplyConfig(existing.InputConfig)
	desiredWithPolicies, desiredHooks := splitApplyConfig(desiredConfig)
	existingConfig, existingPolicies, _ := splitPoliciesJSON(existingWithPolicies)
	desiredConfigWithoutHooks, desiredPolicies, _ := splitPoliciesJSON(desiredWithPolicies)
	if !jsonutil.SemanticEqual(existingConfig, desiredConfigWithoutHooks) {
		changed["inputConfig"] = true
	}
	if !applyConfigValuesEqual(existingPolicies, desiredPolicies) {
		changed["policies"] = true
	}
	if !jsonutil.SemanticEqual(existingHooks, desiredHooks) {
		changed["hooks"] = true
	}
	existingDependencies := normalizeApplyDependencies(existing.Dependencies)
	desiredDependencies := normalizeApplyDependencies(dependencies)
	if !jsonutil.SemanticEqual(existingDependencies, desiredDependencies) {
		changed["dependencies"] = true
	}

	result := make([]string, 0, len(changed))
	for _, block := range applyChangedBlockOrder {
		if changed[block] {
			result = append(result, block)
		}
	}
	return result
}

func splitApplyConfig(config model.JSON) (model.JSON, model.JSON) {
	var decoded map[string]any
	if len(config) > 0 {
		_ = json.Unmarshal(config, &decoded)
	}
	if decoded == nil {
		decoded = make(map[string]any)
	}
	hooks := decoded["hooks"]
	delete(decoded, "hooks")
	configBytes, _ := json.Marshal(decoded)
	hooksBytes, _ := json.Marshal(normalizeApplyHooks(hooks))
	return model.JSON(configBytes), model.JSON(hooksBytes)
}

func normalizeApplyHooks(value any) []map[string]any {
	encoded, _ := json.Marshal(value)
	var hooks []map[string]any
	_ = json.Unmarshal(encoded, &hooks)
	sort.SliceStable(hooks, func(i, j int) bool {
		leftOrder, _ := hooks[i]["orderIndex"].(float64)
		rightOrder, _ := hooks[j]["orderIndex"].(float64)
		if leftOrder == rightOrder {
			leftName, _ := hooks[i]["name"].(string)
			rightName, _ := hooks[j]["name"].(string)
			return leftName < rightName
		}
		return leftOrder < rightOrder
	})
	return hooks
}

func normalizeApplyDependencies(data model.JSON) model.JSON {
	var dependencies []model.ComponentDependency
	if len(data) > 0 {
		_ = json.Unmarshal(data, &dependencies)
	}
	type semanticDependency struct {
		ComponentRef string `json:"component_ref"`
		IsRequired   bool   `json:"is_required"`
	}
	semantic := make([]semanticDependency, 0, len(dependencies))
	for _, dependency := range dependencies {
		semantic = append(semantic, semanticDependency{
			ComponentRef: strings.ToLower(strings.TrimSpace(dependency.ComponentRef)),
			IsRequired:   dependency.IsRequired,
		})
	}
	sort.SliceStable(semantic, func(i, j int) bool {
		if semantic[i].ComponentRef == semantic[j].ComponentRef {
			return !semantic[i].IsRequired && semantic[j].IsRequired
		}
		return semantic[i].ComponentRef < semantic[j].ComponentRef
	})
	encoded, _ := json.Marshal(semantic)
	return model.JSON(encoded)
}
