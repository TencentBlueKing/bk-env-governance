package component

import (
	"encoding/json"
	"fmt"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/structpb"
)

// normalizeComponentHooks validates and normalizes hooks via the shared template package.
// It depends only on hook/template Registry and model — never on environment package/service.
func (s *Service) normalizeComponentHooks(
	componentType string,
	specs []*pb.ComponentHookSpec,
) ([]model.ComponentHook, error) {
	registry := s.hookRegistry
	if registry == nil {
		registry = hooktemplate.DefaultRegistry()
	}
	out, err := hooktemplate.Normalize(hooktemplate.ConfigInput{
		Hooks:         componentHooksFromProto(specs),
		ComponentType: componentType,
		Registry:      registry,
	})
	if err != nil {
		return nil, err
	}
	return out.Hooks, nil
}

func componentHooksFromProto(specs []*pb.ComponentHookSpec) []model.ComponentHook {
	hooks := make([]model.ComponentHook, 0, len(specs))
	for _, spec := range specs {
		if spec == nil {
			continue
		}
		hook := model.ComponentHook{
			Name:            spec.GetName(),
			HookEvent:       spec.GetHookEvent(),
			OrderIndex:      int(spec.GetOrderIndex()),
			TemplateRef:     spec.GetTemplateRef(),
			TemplateVersion: spec.GetTemplateVersion(),
			DisplayName:     spec.GetDisplayName(),
			Required:        spec.GetRequired(),
			TimeoutSeconds:  int(spec.GetTimeoutSeconds()),
			RetryCount:      int(spec.GetRetryCount()),
		}
		if spec.GetInputConfig() != nil {
			hook.InputConfig = spec.GetInputConfig().AsMap()
		}
		hooks = append(hooks, hook)
	}
	return hooks
}

func mergeHooksIntoDesiredConfig(desired model.JSON, specs []*pb.ComponentHookSpec) (model.JSON, error) {
	return mergeNormalizedHooksIntoDesiredConfig(desired, componentHooksFromProto(specs))
}

func mergeNormalizedHooksIntoDesiredConfig(desired model.JSON, hooks []model.ComponentHook) (model.JSON, error) {
	if len(desired) == 0 && len(hooks) == 0 {
		return desired, nil
	}
	config := make(map[string]any)
	if len(desired) > 0 {
		if err := json.Unmarshal(desired, &config); err != nil {
			return nil, fmt.Errorf("failed to parse desired_config: %w", err)
		}
	}
	// desired_config 中原有 hooks 不具备请求权威性，必须先移除，再仅由顶层 hooks 重建。
	delete(config, "hooks")
	if len(hooks) > 0 {
		config["hooks"] = hooks
	}
	result, err := json.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal desired_config hooks: %w", err)
	}
	return model.JSON(result), nil
}

func rejectNestedInputConfigHooks(inputConfig *structpb.Struct) error {
	if inputConfig == nil {
		return nil
	}
	rawHooks, exists := inputConfig.AsMap()["hooks"]
	if !exists {
		return nil
	}
	if hooks, ok := rawHooks.([]any); ok {
		for index, rawHook := range hooks {
			hook, ok := rawHook.(map[string]any)
			if !ok {
				continue
			}
			for _, legacyKey := range []string{"hookId", "hook_id"} {
				if _, exists := hook[legacyKey]; exists {
					return fmt.Errorf(
						"%w: inputConfig.hooks[%d].%s is not allowed; use top-level hooks[].name",
						ErrInputConfigInvalid,
						index,
						legacyKey,
					)
				}
			}
		}
	}
	return fmt.Errorf(
		"%w: inputConfig.hooks is not allowed; use top-level hooks",
		ErrInputConfigInvalid,
	)
}
