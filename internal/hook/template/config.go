package template

import (
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/Tencent/bk-env-governance/pkg/jsonschema"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

var hookNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

const (
	defaultTimeoutSeconds = 300
	maxHooksPerEvent      = 20
)

// ConfigInput is the shared, service-independent input for Hook configuration handling.
type ConfigInput struct {
	Hooks         []model.ComponentHook
	ComponentType string
	Registry      *Registry
}

// ConfigOutput holds normalized deep-copied Hook configurations.
type ConfigOutput struct {
	Hooks []model.ComponentHook
}

// Normalize deep-copies, applies defaults, and validates Hook configurations.
func Normalize(input ConfigInput) (ConfigOutput, error) {
	registry := input.Registry
	if registry == nil {
		registry = DefaultRegistry()
	}

	hooks := deepCopyHooks(input.Hooks)
	if hooks == nil {
		hooks = []model.ComponentHook{}
	}

	seenNames := make(map[string]int, len(hooks))
	orderByEvent := make(map[string]map[int]int)
	countByEvent := make(map[string]int)

	for i := range hooks {
		hook := &hooks[i]
		prefix := fmt.Sprintf("hooks[%d]", i)

		if hook.Name == "" {
			return ConfigOutput{}, fmt.Errorf("%s.name is required", prefix)
		}
		if !hookNamePattern.MatchString(hook.Name) {
			return ConfigOutput{}, fmt.Errorf("%s.name %q is invalid", prefix, hook.Name)
		}
		if prev, ok := seenNames[hook.Name]; ok {
			return ConfigOutput{}, fmt.Errorf(
				"hooks[%d].name %q duplicates hooks[%d].name",
				i, hook.Name, prev,
			)
		}
		seenNames[hook.Name] = i

		if !isKnownEvent(hook.HookEvent) {
			return ConfigOutput{}, fmt.Errorf("%s.hookEvent %q is invalid", prefix, hook.HookEvent)
		}
		if hook.OrderIndex < 0 {
			return ConfigOutput{}, fmt.Errorf("%s.orderIndex must be non-negative", prefix)
		}
		if hook.TimeoutSeconds < 0 {
			return ConfigOutput{}, fmt.Errorf("%s.timeoutSeconds must be non-negative", prefix)
		}
		if hook.RetryCount < 0 {
			return ConfigOutput{}, fmt.Errorf("%s.retryCount must be non-negative", prefix)
		}

		countByEvent[hook.HookEvent]++
		if countByEvent[hook.HookEvent] > maxHooksPerEvent {
			return ConfigOutput{}, fmt.Errorf(
				"%s: event %s exceeds max %d hooks",
				prefix, hook.HookEvent, maxHooksPerEvent,
			)
		}
		if orderByEvent[hook.HookEvent] == nil {
			orderByEvent[hook.HookEvent] = make(map[int]int)
		}
		if prev, ok := orderByEvent[hook.HookEvent][hook.OrderIndex]; ok {
			return ConfigOutput{}, fmt.Errorf(
				"%s.orderIndex %d duplicates hooks[%d].orderIndex in event %s",
				prefix, hook.OrderIndex, prev, hook.HookEvent,
			)
		}
		orderByEvent[hook.HookEvent][hook.OrderIndex] = i

		if hook.TemplateRef == "" {
			return ConfigOutput{}, fmt.Errorf("%s.templateRef is required", prefix)
		}
		tpl, err := registry.Resolve(hook.TemplateRef, input.ComponentType, hook.HookEvent)
		if err != nil {
			return ConfigOutput{}, fmt.Errorf("%s.templateRef: %w", prefix, err)
		}

		if hook.TimeoutSeconds == 0 {
			hook.TimeoutSeconds = defaultTimeoutSeconds
		}
		if hook.InputConfig == nil {
			hook.InputConfig = map[string]any{}
		}
		hook.InputConfig = jsonschema.ApplyDefaults(tpl.InputSchema, hook.InputConfig)

		result := jsonschema.ValidateData(tpl.InputSchema, hook.InputConfig)
		if !result.Valid {
			msg := "invalid"
			if len(result.Errors) > 0 {
				msg = result.Errors[0].Message
			}
			return ConfigOutput{}, fmt.Errorf("%s.inputConfig: %s", prefix, msg)
		}

	}

	return ConfigOutput{Hooks: hooks}, nil
}

// Validate validates Hook configurations without returning normalized output.
func (input ConfigInput) Validate() error {
	_, err := Normalize(input)
	return err
}

func deepCopyHooks(hooks []model.ComponentHook) []model.ComponentHook {
	if hooks == nil {
		return nil
	}
	out := make([]model.ComponentHook, len(hooks))
	for i, hook := range hooks {
		out[i] = hook
		if hook.InputConfig != nil {
			out[i].InputConfig = deepCopyMap(hook.InputConfig)
		}
	}
	return out
}

func deepCopyMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	raw, err := json.Marshal(in)
	if err != nil {
		copied := make(map[string]any, len(in))
		for k, v := range in {
			copied[k] = v
		}
		return copied
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		copied := make(map[string]any, len(in))
		for k, v := range in {
			copied[k] = v
		}
		return copied
	}
	return out
}
