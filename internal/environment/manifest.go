// Package environment provides package functionality.
package environment

import (
	"encoding/json"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"
	"gopkg.in/yaml.v3"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// Manifest schema constants (camelCase in YAML, aligned with proto JSON).
const (
	ManifestKindEnvironment = "Environment"
	manifestVersion1        = "1"
	manifestVersion2        = "2"
)

// resolveManifestVersion 校验导出请求的 manifest 版本，未指定时默认 version 2。
func resolveManifestVersion(version string) (string, error) {
	switch version {
	case "":
		return manifestVersion2, nil
	case manifestVersion1, manifestVersion2:
		return version, nil
	default:
		return "", fmt.Errorf("unsupported manifest version %q", version)
	}
}

// ManifestHook is the YAML representation of a component lifecycle hook.
type ManifestHook struct {
	Name            string                 `json:"name" yaml:"name"`
	HookEvent       string                 `json:"hookEvent" yaml:"hookEvent"`
	OrderIndex      int32                  `json:"orderIndex" yaml:"orderIndex"`
	TemplateRef     string                 `json:"templateRef" yaml:"templateRef"`
	TemplateVersion string                 `json:"templateVersion,omitempty" yaml:"templateVersion,omitempty"`
	DisplayName     string                 `json:"displayName,omitempty" yaml:"displayName,omitempty"`
	InputConfig     map[string]interface{} `json:"inputConfig,omitempty" yaml:"inputConfig,omitempty"`
	Required        bool                   `json:"required,omitempty" yaml:"required,omitempty"`
	TimeoutSeconds  int32                  `json:"timeoutSeconds,omitempty" yaml:"timeoutSeconds,omitempty"`
	RetryCount      int32                  `json:"retryCount,omitempty" yaml:"retryCount,omitempty"`
}

// UnmarshalYAML rejects only retired Hook identifier keys while preserving the
// manifest's forward-compatible policy for other unknown extension fields.
func (h *ManifestHook) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.MappingNode {
		for index := 0; index+1 < len(value.Content); index += 2 {
			key := value.Content[index].Value
			if key == "hookId" || key == "hook_id" {
				return fmt.Errorf("legacy hook key %q is not allowed; use name", key)
			}
		}
	}
	type manifestHook ManifestHook
	var decoded manifestHook
	if err := value.Decode(&decoded); err != nil {
		return err
	}
	*h = ManifestHook(decoded)
	return nil
}

// ManifestDependency aligns with CanvasDependency (refs only in YAML).
type ManifestDependency struct {
	ComponentRef string `yaml:"componentRef,omitempty"`
	IsRequired   bool   `yaml:"isRequired"`
}

func copyStringMap(m model.StringMap) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func manifestHooksFromRaw(raw interface{}) []ManifestHook {
	if raw == nil {
		return nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	var hooks []ManifestHook
	if err := json.Unmarshal(data, &hooks); err != nil {
		return nil
	}
	for i := range hooks {
		hooks[i].InputConfig = normalizeYAMLMap(hooks[i].InputConfig)
	}
	return hooks
}

func manifestHooksToProto(componentRef string, hooks []ManifestHook) ([]*pb.ComponentHookSpec, error) {
	if len(hooks) == 0 {
		return nil, nil
	}
	specs := make([]*pb.ComponentHookSpec, 0, len(hooks))
	for i, hook := range hooks {
		input, err := mapToProtoStruct(hook.InputConfig)
		if err != nil {
			return nil, fmt.Errorf("component %q hooks[%d]: inputConfig: %w", componentRef, i, err)
		}
		specs = append(specs, &pb.ComponentHookSpec{
			Name:            hook.Name,
			HookEvent:       hook.HookEvent,
			OrderIndex:      hook.OrderIndex,
			TemplateRef:     hook.TemplateRef,
			TemplateVersion: hook.TemplateVersion,
			DisplayName:     hook.DisplayName,
			InputConfig:     input,
			Required:        hook.Required,
			TimeoutSeconds:  hook.TimeoutSeconds,
			RetryCount:      hook.RetryCount,
		})
	}
	return specs, nil
}

func mapToProtoStruct(m map[string]interface{}) (*structpb.Struct, error) {
	if len(m) == 0 {
		return nil, nil
	}
	clean := normalizeYAMLMap(m)
	return structpb.NewStruct(clean)
}

// normalizeYAMLMap converts nested map[interface{}]interface{} from some decoders to JSON-friendly maps.
func normalizeYAMLMap(v interface{}) map[string]interface{} {
	m, ok := v.(map[string]interface{})
	if !ok {
		return nil
	}
	out := make(map[string]interface{}, len(m))
	for k, val := range m {
		normalized := normalizeYAMLValue(val)
		if child, ok := normalized.(map[string]interface{}); ok && len(child) == 0 {
			continue
		}
		out[k] = normalized
	}
	return out
}

func normalizeYAMLValue(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		return normalizeYAMLMap(t)
	case map[interface{}]interface{}:
		m := make(map[string]interface{}, len(t))
		for k, val := range t {
			ks, _ := k.(string)
			if ks == "" {
				continue
			}
			normalized := normalizeYAMLValue(val)
			if child, ok := normalized.(map[string]interface{}); ok && len(child) == 0 {
				continue
			}
			m[ks] = normalized
		}
		return m
	case []interface{}:
		for i := range t {
			t[i] = normalizeYAMLValue(t[i])
		}
		return t
	default:
		return t
	}
}

func copyStringMapFromGeneric(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
