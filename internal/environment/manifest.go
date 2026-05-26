// Package environment provides package functionality.
package environment

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/structpb"
	"gopkg.in/yaml.v3"
)

// Manifest schema constants (camelCase in YAML, aligned with proto JSON).
const (
	ManifestKindEnvironment = "Environment"
	manifestVersion1        = "1"
)

// SupportedManifestVersions lists manifest version values accepted by Import/Export.
var SupportedManifestVersions = []string{manifestVersion1}

// EnvironmentManifest is the root document for declarative environment YAML.
type EnvironmentManifest struct {
	Version     string              `yaml:"version"`
	Kind        string              `yaml:"kind"`
	Environment ManifestEnvironment `yaml:"environment"`
	Components  []ManifestComponent `yaml:"components"`
}

// ManifestEnvironment holds environment metadata and optional config.
type ManifestEnvironment struct {
	Name        string            `yaml:"name"`
	DisplayName string            `yaml:"displayName,omitempty"`
	Description string            `yaml:"description,omitempty"`
	Labels      map[string]string `yaml:"labels,omitempty"`
	Annotations map[string]string `yaml:"annotations,omitempty"`
	Config      *ManifestConfig   `yaml:"config,omitempty"`
}

// ManifestConfig mirrors optional EnvironmentConfig fields (camelCase).
type ManifestConfig struct {
	Namespace     string                 `yaml:"namespace,omitempty"`
	ClusterID     string                 `yaml:"clusterId,omitempty"`
	Region        string                 `yaml:"region,omitempty"`
	ResourceQuota *ManifestResourceQuota `yaml:"resourceQuota,omitempty"`
}

// ManifestResourceQuota optional resource limits.
type ManifestResourceQuota struct {
	MaxCPU        string `yaml:"maxCpu,omitempty"`
	MaxMemory     string `yaml:"maxMemory,omitempty"`
	MaxStorage    string `yaml:"maxStorage,omitempty"`
	MaxComponents int32  `yaml:"maxComponents,omitempty"`
}

// ManifestComponent aligns with CanvasComponentSpec (minus resolved template_id).
type ManifestComponent struct {
	Name          string                 `yaml:"name"`
	ComponentRef  string                 `yaml:"componentRef"`
	DisplayName   string                 `yaml:"displayName,omitempty"`
	Description   string                 `yaml:"description,omitempty"`
	Provider      string                 `yaml:"provider"`
	ComponentType string                 `yaml:"componentType"`
	InstanceType  string                 `yaml:"instanceType,omitempty"`
	InputConfig   map[string]interface{} `yaml:"inputConfig,omitempty"`
	Dependencies  []ManifestDependency   `yaml:"dependencies,omitempty"`
}

// ManifestDependency aligns with CanvasDependency (refs only in YAML).
type ManifestDependency struct {
	ComponentRef string `yaml:"componentRef,omitempty"`
	ComponentID  string `yaml:"componentId,omitempty"`
	IsRequired   bool   `yaml:"isRequired"`
}

// ParseManifest parses and validates YAML manifest content.
func ParseManifest(content string) (*EnvironmentManifest, error) {
	var m EnvironmentManifest
	if err := yaml.Unmarshal([]byte(content), &m); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if err := validateManifest(&m); err != nil {
		return nil, err
	}
	return &m, nil
}

func validateManifest(m *EnvironmentManifest) error {
	if strings.TrimSpace(m.Version) == "" {
		return fmt.Errorf("missing required field: version")
	}
	if !manifestVersionSupported(m.Version) {
		return fmt.Errorf(
			"unsupported manifest version %q, supported: %s",
			m.Version,
			strings.Join(SupportedManifestVersions, ", "),
		)
	}
	if strings.TrimSpace(m.Kind) == "" {
		return fmt.Errorf("missing required field: kind")
	}
	if m.Kind != ManifestKindEnvironment {
		return fmt.Errorf("invalid kind %q, expected %q", m.Kind, ManifestKindEnvironment)
	}
	if strings.TrimSpace(m.Environment.Name) == "" {
		return fmt.Errorf("missing required field: environment.name")
	}
	for i, c := range m.Components {
		if strings.TrimSpace(c.Name) == "" {
			return fmt.Errorf("components[%d]: missing name", i)
		}
		if strings.TrimSpace(c.ComponentRef) == "" {
			return fmt.Errorf("components[%d]: missing componentRef", i)
		}
		if strings.TrimSpace(c.Provider) == "" {
			return fmt.Errorf("components[%d]: missing provider", i)
		}
		if strings.TrimSpace(c.ComponentType) == "" {
			return fmt.Errorf("components[%d]: missing componentType", i)
		}
	}
	return nil
}

func manifestVersionSupported(v string) bool {
	for _, s := range SupportedManifestVersions {
		if s == v {
			return true
		}
	}
	return false
}

// MarshalManifest serializes a manifest to YAML text.
func MarshalManifest(manifest *EnvironmentManifest) (string, error) {
	if manifest == nil {
		return "", fmt.Errorf("manifest is nil")
	}
	out, err := yaml.Marshal(manifest)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// buildManifestFromEnvironment builds a manifest from DB models (no runtime fields).
func buildManifestFromEnvironment(env *model.Environment, instances []*model.ComponentInstance) *EnvironmentManifest {
	if env == nil {
		return nil
	}
	m := &EnvironmentManifest{
		Version: manifestVersion1,
		Kind:    ManifestKindEnvironment,
		Environment: ManifestEnvironment{
			Name:        env.Name,
			DisplayName: env.DisplayName,
			Description: env.Description,
			Labels:      copyStringMap(env.Labels),
			Annotations: copyStringMap(env.Annotations),
		},
		Components: make([]ManifestComponent, 0),
	}
	if env.Config.Namespace != "" ||
		env.Config.ClusterID != "" ||
		env.Config.Region != "" ||
		len(env.Config.ResourceQuota) > 0 {
		m.Environment.Config = manifestConfigFromModel(&env.Config)
	}

	idToRef := make(map[string]string)
	for _, inst := range instances {
		if inst == nil || inst.IsPendingRemove() {
			continue
		}
		idToRef[inst.ComponentID] = inst.Name
	}

	for _, inst := range instances {
		if inst == nil || inst.IsPendingRemove() {
			continue
		}
		mc := ManifestComponent{
			Name:          inst.Name,
			ComponentRef:  inst.Name,
			DisplayName:   inst.DisplayName,
			Description:   inst.Description,
			Provider:      inst.Provider,
			ComponentType: inst.ComponentType,
			InstanceType:  inst.InstanceType,
		}
		cfg := inst.GetEffectiveConfig()
		if len(cfg) > 0 {
			var cfgMap map[string]interface{}
			if err := json.Unmarshal(cfg, &cfgMap); err == nil && len(cfgMap) > 0 {
				mc.InputConfig = cfgMap
			}
		}
		var deps []model.ComponentDependency
		if len(inst.Dependencies) > 0 {
			_ = json.Unmarshal(inst.Dependencies, &deps)
		}
		for _, d := range deps {
			md := ManifestDependency{IsRequired: d.IsRequired}
			if d.ComponentRef != "" {
				md.ComponentRef = d.ComponentRef
			} else if d.ComponentID != "" {
				md.ComponentRef = idToRef[d.ComponentID]
			}
			if md.ComponentRef == "" {
				continue
			}
			mc.Dependencies = append(mc.Dependencies, md)
		}
		m.Components = append(m.Components, mc)
	}
	sort.Slice(m.Components, func(i, j int) bool {
		return m.Components[i].ComponentRef < m.Components[j].ComponentRef
	})
	return m
}

func manifestConfigFromModel(c *model.EnvironmentConfig) *ManifestConfig {
	if c == nil {
		return nil
	}
	cfg := &ManifestConfig{
		Namespace: c.Namespace,
		ClusterID: c.ClusterID,
		Region:    c.Region,
	}
	if len(c.ResourceQuota) > 0 {
		var quota map[string]interface{}
		if err := json.Unmarshal(c.ResourceQuota, &quota); err == nil {
			rq := &ManifestResourceQuota{}
			if v, ok := quota["max_cpu"].(string); ok {
				rq.MaxCPU = v
			}
			if v, ok := quota["max_memory"].(string); ok {
				rq.MaxMemory = v
			}
			if v, ok := quota["max_storage"].(string); ok {
				rq.MaxStorage = v
			}
			if v, ok := quota["max_components"].(float64); ok {
				rq.MaxComponents = int32(v)
			}
			if rq.MaxCPU != "" || rq.MaxMemory != "" || rq.MaxStorage != "" || rq.MaxComponents != 0 {
				cfg.ResourceQuota = rq
			}
		}
	}
	if cfg.Namespace == "" && cfg.ClusterID == "" && cfg.Region == "" && cfg.ResourceQuota == nil {
		return nil
	}
	return cfg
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

// resolveTemplates maps each manifest componentRef to a published component template_id.
func resolveTemplates(
	ctx context.Context,
	store componentStore.ComponentTemplateStore,
	components []ManifestComponent,
) (map[string]string, error) {
	if store == nil {
		return nil, fmt.Errorf("component template store is not configured")
	}
	refToTpl := make(map[string]string, len(components))
	var errs []string
	for _, c := range components {
		tpl, err := store.GetByProviderAndComponentType(ctx, c.Provider, c.ComponentType)
		if err != nil {
			errs = append(errs, fmt.Sprintf("component %q (ref %q): %v", c.Name, c.ComponentRef, err))
			continue
		}
		if tpl == nil || !tpl.IsPublished() {
			errs = append(errs, fmt.Sprintf("component %q (ref %q): no published template for provider %q and componentType %q",
				c.Name, c.ComponentRef, c.Provider, c.ComponentType))
			continue
		}
		refToTpl[c.ComponentRef] = tpl.TemplateID
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return refToTpl, nil
}

// buildSaveCanvasRequest builds CanvasComponentSpec list from manifest + template mapping.
func buildSaveCanvasRequest(
	manifest *EnvironmentManifest,
	templateByRef map[string]string,
) ([]*pb.CanvasComponentSpec, error) {
	if manifest == nil {
		return nil, fmt.Errorf("manifest is nil")
	}
	specs := make([]*pb.CanvasComponentSpec, 0, len(manifest.Components))
	for _, c := range manifest.Components {
		tplID := templateByRef[c.ComponentRef]
		if tplID == "" {
			return nil, fmt.Errorf("missing template mapping for componentRef %q", c.ComponentRef)
		}
		st, err := mapToProtoStruct(c.InputConfig)
		if err != nil {
			return nil, fmt.Errorf("component %q: inputConfig: %w", c.ComponentRef, err)
		}
		spec := &pb.CanvasComponentSpec{
			TemplateId:   tplID,
			Name:         c.Name,
			ComponentRef: c.ComponentRef,
			DisplayName:  c.DisplayName,
			Description:  c.Description,
			InputConfig:  st,
			Provider:     c.Provider,
			InstanceType: c.InstanceType,
			Dependencies: make([]*pb.CanvasDependency, 0, len(c.Dependencies)),
		}
		for _, d := range c.Dependencies {
			spec.Dependencies = append(spec.Dependencies, &pb.CanvasDependency{
				ComponentRef: d.ComponentRef,
				IsRequired:   d.IsRequired,
			})
		}
		specs = append(specs, spec)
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
		out[k] = normalizeYAMLValue(val)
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
			m[ks] = normalizeYAMLValue(val)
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

func manifestToCreateRequest(spaceID string, me *ManifestEnvironment) *pb.CreateEnvironmentRequest {
	if me == nil {
		return &pb.CreateEnvironmentRequest{SpaceId: spaceID}
	}
	req := &pb.CreateEnvironmentRequest{
		SpaceId:     spaceID,
		Name:        me.Name,
		DisplayName: me.DisplayName,
		Description: me.Description,
		Labels:      copyStringMapFromGeneric(me.Labels),
	}
	if me.Config != nil {
		req.Config = manifestConfigToProto(me.Config)
	}
	return req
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

func manifestConfigToProto(c *ManifestConfig) *pb.EnvironmentConfig {
	if c == nil {
		return nil
	}
	cfg := &pb.EnvironmentConfig{
		Namespace: c.Namespace,
		ClusterId: c.ClusterID,
		Region:    c.Region,
	}
	if c.ResourceQuota != nil {
		cfg.ResourceQuota = &pb.ResourceQuota{
			MaxCpu:        c.ResourceQuota.MaxCPU,
			MaxMemory:     c.ResourceQuota.MaxMemory,
			MaxStorage:    c.ResourceQuota.MaxStorage,
			MaxComponents: c.ResourceQuota.MaxComponents,
		}
	}
	return cfg
}
