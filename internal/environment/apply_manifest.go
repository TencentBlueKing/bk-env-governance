// Package environment provides environment management service.
package environment

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/component"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/naming"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"gopkg.in/yaml.v3"
)

const maxApplyManifestBytes = 4 * 1024 * 1024

// version 2 的三段，与组件模板 layer 一一对应；version 1 只有 components 一段且不区分层级。
const (
	ManifestSegmentResources    = "resources"
	ManifestSegmentComponents   = "components"
	ManifestSegmentApplications = "applications"
)

var manifestSegmentByLayer = map[string]string{
	component.TemplateLayerResource:    ManifestSegmentResources,
	component.TemplateLayerComponent:   ManifestSegmentComponents,
	component.TemplateLayerApplication: ManifestSegmentApplications,
}

// errManifestLayerUndeclared 表示环境中存在未声明 layer 的模板，无法按 version 2 分段导出。
var errManifestLayerUndeclared = errors.New("templates without layer cannot be exported as manifest version 2")

// ApplyManifest is the declarative environment input used by ApplyEnvironment.
// Components 为全部组件；version 2 下各项的 Segment 记录来源段。
type ApplyManifest struct {
	Version           string                   `yaml:"version"`
	Kind              string                   `yaml:"kind"`
	Metadata          ApplyManifestMetadata    `yaml:"metadata"`
	Components        []ApplyManifestComponent `yaml:"components"`
	ComponentsPresent bool                     `yaml:"-"`
}

// ApplyManifestNumbering 描述环境 Manifest 中的编号申请声明（metadata.numbering）。
type ApplyManifestNumbering struct {
	Count int `yaml:"count"`
}

// ApplyManifestMetadata contains fully declarative environment metadata.
type ApplyManifestMetadata struct {
	Name        string                  `yaml:"name"`
	DisplayName string                  `yaml:"displayName,omitempty"`
	Description string                  `yaml:"description,omitempty"`
	Labels      map[string]string       `yaml:"labels,omitempty"`
	Annotations map[string]string       `yaml:"annotations,omitempty"`
	BcsProject  string                  `yaml:"bcsProject,omitempty"`
	Numbering   *ApplyManifestNumbering `yaml:"numbering,omitempty"`
}

// ApplyManifestComponent describes one desired component instance.
type ApplyManifestComponent struct {
	Name         string         `yaml:"name"`
	DisplayName  string         `yaml:"displayName,omitempty"`
	Description  string         `yaml:"description,omitempty"`
	ComponentRef string         `yaml:"componentRef"`
	Provider     string         `yaml:"provider"`
	InstanceType string         `yaml:"instanceType"`
	InputConfig  map[string]any `yaml:"inputConfig,omitempty"`
	Policies     map[string]any `yaml:"policies,omitempty"`
	// Segment 为 version 2 中条目所在的顶层段，version 1 为空；不序列化
	Segment      string               `yaml:"-"`
	Hooks        []ManifestHook       `yaml:"hooks,omitempty"`
	Dependencies []ManifestDependency `yaml:"dependencies,omitempty"`
}

// ParseApplyManifest parses and validates the Apply manifest boundary.
func ParseApplyManifest(content string) (*ApplyManifest, error) {
	return parseApplyManifest(content, false)
}

func parseApplyManifest(content string, template bool) (*ApplyManifest, error) {
	if len(content) > maxApplyManifestBytes {
		return nil, fmt.Errorf("manifest exceeds the 4 MiB limit")
	}
	if strings.TrimSpace(content) == "" {
		return nil, fmt.Errorf("manifest is empty")
	}

	var document yaml.Node
	decoder := yaml.NewDecoder(strings.NewReader(content))
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	var trailing yaml.Node
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return nil, fmt.Errorf("invalid trailing YAML: %w", err)
		}
		return nil, fmt.Errorf("multiple YAML documents are not supported")
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("manifest root must be a mapping")
	}
	root := document.Content[0]
	rootKeys := yamlMappingKeys(root)
	if rootKeys["environment"] != nil {
		return nil, fmt.Errorf("legacy environment field is no longer supported; migrate it to metadata")
	}
	if rootKeys["config"] != nil {
		return nil, fmt.Errorf("top-level config field has been removed")
	}
	metadataNode := rootKeys["metadata"]
	if metadataNode == nil {
		return nil, fmt.Errorf("missing required field: metadata")
	}
	if metadataNode.Kind == yaml.MappingNode && yamlMappingKeys(metadataNode)["config"] != nil {
		return nil, fmt.Errorf("metadata.config field has been removed")
	}

	var header applyManifestHeader
	if err := root.Decode(&header); err != nil {
		return nil, fmt.Errorf("invalid manifest: %w", err)
	}
	var components []ApplyManifestComponent
	var err error
	if template && header.Version != manifestVersion2 {
		return nil, fmt.Errorf("environment templates require manifest version 2")
	}
	switch header.Version {
	case manifestVersion1:
		components, err = decodeManifestV1(root, rootKeys)
	case manifestVersion2:
		components, err = decodeManifestV2(root, rootKeys)
	case "":
		return nil, fmt.Errorf("missing required field: version")
	default:
		return nil, fmt.Errorf("unsupported manifest version %q", header.Version)
	}
	if err != nil {
		return nil, err
	}
	if err := validateApplyManifestBcsProject(metadataNode, header.Metadata.BcsProject); err != nil {
		return nil, err
	}
	if err := validateApplyManifestNumbering(metadataNode, header.Metadata.Numbering); err != nil {
		return nil, err
	}
	manifest := &ApplyManifest{
		Version:           header.Version,
		Kind:              header.Kind,
		Metadata:          header.Metadata,
		Components:        components,
		ComponentsPresent: true,
	}
	if err := validateApplyManifestMetadata(manifest, template); err != nil {
		return nil, err
	}
	return manifest, nil
}

func buildApplyExportManifest(
	environment *model.Environment,
	instances []*model.ComponentInstance,
	templates map[string]*model.ComponentTemplate,
	version string,
) (*ApplyManifest, error) {
	if environment == nil {
		return nil, fmt.Errorf("environment is nil")
	}
	manifest := &ApplyManifest{
		Version: version,
		Kind:    ManifestKindEnvironment,
		Metadata: ApplyManifestMetadata{
			Name:        environment.Name,
			DisplayName: environment.DisplayName,
			Description: environment.Description,
			Labels:      copyStringMap(environment.Labels),
			Annotations: copyStringMap(environment.Annotations),
			BcsProject:  environment.BcsProjectCode,
			Numbering:   exportManifestNumbering(environment.RequestedNumberCount),
		},
		Components:        make([]ApplyManifestComponent, 0, len(instances)),
		ComponentsPresent: true,
	}
	idToName := make(map[string]string, len(instances))
	for _, instance := range instances {
		if instance != nil && !instance.IsPendingRemove() {
			idToName[instance.ComponentID] = instance.Name
		}
	}
	undeclared := map[string]struct{}{}
	for _, instance := range instances {
		if instance == nil || instance.IsPendingRemove() {
			continue
		}
		template := templates[instance.TemplateID]
		if template == nil {
			return nil, fmt.Errorf("component %q template %q not found", instance.Name, instance.TemplateID)
		}
		segment := ""
		if version == manifestVersion2 {
			segment = manifestSegmentByLayer[template.Layer]
			if segment == "" {
				undeclared[template.Name] = struct{}{}
				continue
			}
		}
		component := ApplyManifestComponent{
			Name:         instance.Name,
			DisplayName:  instance.DisplayName,
			Description:  instance.Description,
			ComponentRef: template.Name,
			Provider:     template.Provider,
			InstanceType: instance.InstanceType,
			Segment:      segment,
		}
		var config map[string]any
		if len(instance.GetEffectiveConfig()) > 0 {
			if err := json.Unmarshal(instance.GetEffectiveConfig(), &config); err != nil {
				return nil, fmt.Errorf("component %q config: %w", instance.Name, err)
			}
		}
		if hooks, ok := config["hooks"]; ok {
			component.Hooks = manifestHooksFromRaw(hooks)
			delete(config, "hooks")
		}
		if policies, ok := config[subresource.ConfigKeyPolicies].(map[string]any); ok && len(policies) > 0 {
			component.Policies = policies
		}
		delete(config, subresource.ConfigKeyPolicies)
		if err := maskManifestSecrets(&component, config, template, instance.InstanceType); err != nil {
			return nil, fmt.Errorf("component %q mask secrets: %w", instance.Name, err)
		}
		if len(config) > 0 {
			component.InputConfig = config
		}
		dependencies, err := instance.GetDependencies()
		if err != nil {
			return nil, fmt.Errorf("component %q dependencies: %w", instance.Name, err)
		}
		for _, dependency := range dependencies {
			name := dependency.ComponentRef
			if resolved := idToName[dependency.ComponentID]; resolved != "" {
				name = resolved
			}
			if name == "" {
				continue
			}
			component.Dependencies = append(component.Dependencies, ManifestDependency{
				ComponentRef: name,
				IsRequired:   dependency.IsRequired,
			})
		}
		manifest.Components = append(manifest.Components, component)
	}
	if len(undeclared) > 0 {
		names := make([]string, 0, len(undeclared))
		for name := range undeclared {
			names = append(names, name)
		}
		sort.Strings(names)
		return nil, fmt.Errorf("%w: %s", errManifestLayerUndeclared, strings.Join(names, ", "))
	}
	sort.SliceStable(manifest.Components, func(i, j int) bool {
		return strings.ToLower(manifest.Components[i].Name) < strings.ToLower(manifest.Components[j].Name)
	})
	return manifest, nil
}

// MarshalApplyManifest serializes a validated Apply manifest to YAML；version 2 按条目 Segment 输出三段。
func MarshalApplyManifest(manifest *ApplyManifest) (string, error) {
	if manifest == nil {
		return "", fmt.Errorf("manifest is nil")
	}
	header := applyManifestHeader{Version: manifest.Version, Kind: manifest.Kind, Metadata: manifest.Metadata}
	var doc any
	switch manifest.Version {
	case manifestVersion1:
		doc = manifestV1Document{
			applyManifestHeader: header,
			Components:          append([]ApplyManifestComponent{}, manifest.Components...),
		}
	case manifestVersion2:
		v2 := manifestV2Document{
			applyManifestHeader: header,
			Resources:           []ApplyManifestComponent{},
			Components:          []ApplyManifestComponent{},
			Applications:        []ApplyManifestComponent{},
		}
		for _, component := range manifest.Components {
			segment := v2.segment(component.Segment)
			if segment == nil {
				return "", fmt.Errorf("component %q has unknown segment %q", component.Name, component.Segment)
			}
			*segment = append(*segment, component)
		}
		doc = v2
	default:
		return "", fmt.Errorf("unsupported manifest version %q", manifest.Version)
	}
	encoded, err := yaml.Marshal(doc)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func yamlMappingKeys(node *yaml.Node) map[string]*yaml.Node {
	keys := make(map[string]*yaml.Node)
	if node == nil || node.Kind != yaml.MappingNode {
		return keys
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		keys[node.Content[i].Value] = node.Content[i+1]
	}
	return keys
}

func exportManifestNumbering(requested *int) *ApplyManifestNumbering {
	if requested == nil || *requested <= 0 {
		return nil
	}
	return &ApplyManifestNumbering{Count: *requested}
}

func validateApplyManifestNumbering(metadataNode *yaml.Node, numbering *ApplyManifestNumbering) error {
	numNode := yamlMappingKeys(metadataNode)["numbering"]
	if numNode == nil {
		return nil
	}
	if numNode.Kind != yaml.MappingNode {
		return fmt.Errorf("invalid manifest: metadata.numbering must be a mapping")
	}
	if numbering == nil || numbering.Count <= 0 {
		return fmt.Errorf("invalid manifest: metadata.numbering.count must be a positive integer")
	}
	if numbering.Count > model.PlatformMaxNumberCount {
		return fmt.Errorf(
			"invalid manifest: metadata.numbering.count=%d exceeds platform limit %d",
			numbering.Count,
			model.PlatformMaxNumberCount,
		)
	}
	return nil
}

func validateApplyManifestBcsProject(metadataNode *yaml.Node, projectCode string) error {
	bcsNode := yamlMappingKeys(metadataNode)["bcsProject"]
	if bcsNode == nil {
		return nil
	}
	if bcsNode.Kind != yaml.ScalarNode || (bcsNode.ShortTag() != "!!str" && bcsNode.ShortTag() != "!!null") {
		return fmt.Errorf("invalid manifest: metadata.bcsProject must be a string")
	}
	if projectCode == "" {
		return fmt.Errorf(
			"invalid manifest: metadata.bcsProject must not be empty, omit the field to leave it unspecified",
		)
	}
	return nil
}

func validateApplyManifest(manifest *ApplyManifest) error {
	return validateApplyManifestMetadata(manifest, false)
}

func validateApplyManifestMetadata(manifest *ApplyManifest, template bool) error {
	if manifest.Kind != ManifestKindEnvironment {
		return fmt.Errorf("invalid kind %q, expected %q", manifest.Kind, ManifestKindEnvironment)
	}
	if !template && strings.TrimSpace(manifest.Metadata.Name) == "" {
		return fmt.Errorf("missing required field: metadata.name")
	}
	if !template && !namePattern.MatchString(manifest.Metadata.Name) {
		return fmt.Errorf("invalid metadata.name %q", manifest.Metadata.Name)
	}
	seen := make(map[string]struct{}, len(manifest.Components))
	for i := range manifest.Components {
		component := &manifest.Components[i]
		if component.Name == "" {
			return fmt.Errorf("components[%d]: missing name", i)
		}
		if err := naming.ValidateComponentInstanceName(component.Name); err != nil {
			return fmt.Errorf("components[%d]: invalid component name %q: %w", i, component.Name, err)
		}
		key := strings.ToLower(component.Name)
		if _, exists := seen[key]; exists {
			return fmt.Errorf("components[%d]: duplicate component name %q", i, component.Name)
		}
		seen[key] = struct{}{}
		if strings.TrimSpace(component.ComponentRef) == "" {
			return fmt.Errorf("components[%d]: missing componentRef", i)
		}
		// componentRef 指向模板 name（kebab-case），与实例名规则不同。
		if err := naming.ValidateTemplateName(component.ComponentRef); err != nil {
			return fmt.Errorf("components[%d]: invalid componentRef %q: %w", i, component.ComponentRef, err)
		}
		if strings.TrimSpace(component.Provider) == "" {
			return fmt.Errorf("components[%d]: missing provider", i)
		}
		if err := naming.ValidateProvider(component.Provider); err != nil {
			return fmt.Errorf("components[%d]: invalid provider %q: %w", i, component.Provider, err)
		}
		if strings.TrimSpace(component.InstanceType) == "" {
			return fmt.Errorf("components[%d]: missing instanceType", i)
		}
		if err := subresource.RejectReservedKeys(component.InputConfig); err != nil {
			return fmt.Errorf("components[%d]: %w", i, err)
		}
		if component.Segment == ManifestSegmentApplications && len(component.Policies) > 0 {
			return fmt.Errorf(
				"applications: %q must not declare policies; declare them on the referenced component", component.Name,
			)
		}
	}
	return nil
}

// applyManifestHeader 是各版本共有的文档头。
type applyManifestHeader struct {
	Version  string                `yaml:"version"`
	Kind     string                `yaml:"kind"`
	Metadata ApplyManifestMetadata `yaml:"metadata"`
}

// manifestV1Document 是 version 1 的文档结构：单一 components 列表，不区分层级。
type manifestV1Document struct {
	applyManifestHeader `yaml:",inline"`
	Components          []ApplyManifestComponent `yaml:"components"`
}

// manifestV2Document 是 version 2 的文档结构：resources / components / applications 三段与模板层级一一对应。
type manifestV2Document struct {
	applyManifestHeader `yaml:",inline"`
	Resources           []ApplyManifestComponent `yaml:"resources"`
	Components          []ApplyManifestComponent `yaml:"components"`
	Applications        []ApplyManifestComponent `yaml:"applications"`
}

var manifestV2RootKeys = map[string]struct{}{
	"version": {}, "kind": {}, "metadata": {},
	ManifestSegmentResources: {}, ManifestSegmentComponents: {}, ManifestSegmentApplications: {},
}

func (d *manifestV2Document) segment(name string) *[]ApplyManifestComponent {
	switch name {
	case ManifestSegmentResources:
		return &d.Resources
	case ManifestSegmentComponents:
		return &d.Components
	case ManifestSegmentApplications:
		return &d.Applications
	default:
		return nil
	}
}

func decodeManifestV1(root *yaml.Node, rootKeys map[string]*yaml.Node) ([]ApplyManifestComponent, error) {
	for _, key := range []string{ManifestSegmentResources, ManifestSegmentApplications} {
		if rootKeys[key] != nil {
			return nil, fmt.Errorf("top-level %s requires manifest version %q", key, manifestVersion2)
		}
	}
	if rootKeys[ManifestSegmentComponents] == nil {
		return nil, fmt.Errorf("missing required field: components")
	}
	var doc manifestV1Document
	if err := root.Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid manifest: %w", err)
	}
	return doc.Components, nil
}

// decodeManifestV2 按 resources → components → applications 合并三段，并记录各条目来源段。
func decodeManifestV2(root *yaml.Node, rootKeys map[string]*yaml.Node) ([]ApplyManifestComponent, error) {
	for key := range rootKeys {
		if _, ok := manifestV2RootKeys[key]; !ok {
			return nil, fmt.Errorf("unknown top-level field %q in manifest version %q", key, manifestVersion2)
		}
	}
	if rootKeys[ManifestSegmentResources] == nil && rootKeys[ManifestSegmentComponents] == nil &&
		rootKeys[ManifestSegmentApplications] == nil {
		return nil, fmt.Errorf("missing required field: resources, components or applications")
	}
	var doc manifestV2Document
	if err := root.Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid manifest: %w", err)
	}
	all := make([]ApplyManifestComponent, 0, len(doc.Resources)+len(doc.Components)+len(doc.Applications))
	for _, name := range []string{ManifestSegmentResources, ManifestSegmentComponents, ManifestSegmentApplications} {
		for _, item := range *doc.segment(name) {
			item.Segment = name
			all = append(all, item)
		}
	}
	return all, nil
}

// validateManifestLayer 校验 version 2 条目所在段与模板层级一致；未声明层级的模板只能使用 version 1。
func validateManifestLayer(version string, component *ApplyManifestComponent, template *model.ComponentTemplate) error {
	if version != manifestVersion2 {
		return nil
	}
	want := manifestSegmentByLayer[template.Layer]
	if want == "" {
		return fmt.Errorf("component %q: template %q does not declare a layer; use manifest version %q",
			component.Name, template.Name, manifestVersion1)
	}
	if want != component.Segment {
		return fmt.Errorf("component %q is declared in %s but its template layer %q belongs to %s",
			component.Name, component.Segment, template.Layer, want)
	}
	return nil
}
