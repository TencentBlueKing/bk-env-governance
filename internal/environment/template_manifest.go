package environment

import (
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

const templateVariableIdent = `[a-zA-Z_][a-zA-Z0-9_-]*`

var (
	templateVariableName   = regexp.MustCompile(`^` + templateVariableIdent + `$`)
	templateVariableAction = regexp.MustCompile(`\{\{-?[[:space:]]*templateVar\b`)
	templateVariableRef    = regexp.MustCompile(`^\{\{[[:space:]]*templateVar[[:space:]]+"(` +
		templateVariableIdent + `)"[[:space:]]*\}\}$`)
)

func templateYAML(content string) (*yaml.Node, error) {
	if len(content) > maxApplyManifestBytes {
		return nil, fmt.Errorf("manifest exceeds the 4 MiB limit")
	}
	decoder := yaml.NewDecoder(strings.NewReader(content))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	var trailing yaml.Node
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("expected one YAML document")
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("manifest root must be a mapping")
	}
	return document.Content[0], nil
}

func templateValue(kind, raw string) (any, error) {
	switch kind {
	case "string":
		return raw, nil
	case "number":
		value, err := strconv.ParseFloat(raw, 64)
		if err == nil && !math.IsNaN(value) && !math.IsInf(value, 0) {
			return value, nil
		}
	case "boolean":
		if raw == "true" || raw == "false" {
			return raw == "true", nil
		}
	}
	return nil, fmt.Errorf("expected %s", kind)
}

func validateTemplateVariableName(name string) error {
	if !templateVariableName.MatchString(name) {
		return fmt.Errorf("无效的模板参数名 %q", name)
	}
	// 前端 HTTP 客户端会过滤这些原型属性键，不能作为 JSON 参数名使用。
	switch name {
	case "__proto__", "constructor", "prototype":
		return fmt.Errorf("模板参数名 %q 为保留名称", name)
	}
	return nil
}

func templateValues(
	definitions []*pb.TemplateVariable, input map[string]string, validation bool,
) (map[string]any, error) {
	values := make(map[string]any, len(definitions))
	for _, definition := range definitions {
		name, kind := definition.GetName(), definition.GetType()
		if err := validateTemplateVariableName(name); err != nil {
			return nil, err
		}
		if _, exists := values[name]; exists {
			return nil, fmt.Errorf("duplicate variable %q", name)
		}
		if definition.GetSensitive() && definition.GetDefaultValue() != "" {
			return nil, fmt.Errorf("敏感变量 %q 不支持默认值", name)
		}
		raw, provided := input[name]
		if !provided {
			raw = definition.GetDefaultValue()
		}
		if raw == "" {
			if !validation && definition.GetRequired() {
				return nil, fmt.Errorf("variable %q is required", name)
			}
			switch kind {
			case "number":
				raw = "0"
			case "boolean":
				raw = "false"
			}
		}
		value, err := templateValue(kind, raw)
		if err != nil {
			return nil, fmt.Errorf("variable %q: %w", name, err)
		}
		values[name] = value
	}
	for name := range input {
		if _, exists := values[name]; !exists {
			return nil, fmt.Errorf("unknown variable %q", name)
		}
	}
	return values, nil
}

func parseTemplateManifest(content string, definitions []*pb.TemplateVariable) (*ApplyManifest, error) {
	values, err := templateValues(definitions, nil, true)
	if err != nil {
		return nil, err
	}
	root, err := templateYAML(content)
	if err != nil {
		return nil, err
	}
	return decodeTemplateManifestNode(root, values, nil)
}

// walkTemplateVariableRefs 只识别创建阶段的参数引用，不解析组件依赖、环境内置字段或配置集引用。
func walkTemplateVariableRefs(root *yaml.Node, onRef func(*yaml.Node, string) error) error {
	configNodes := make(map[*yaml.Node]bool)
	segments := yamlMappingKeys(root)
	for _, segment := range []string{ManifestSegmentResources, ManifestSegmentComponents, ManifestSegmentApplications} {
		items := segments[segment]
		if items == nil || items.Kind != yaml.SequenceNode {
			continue
		}
		for _, item := range items.Content {
			if config := yamlMappingKeys(item)["inputConfig"]; config != nil && config.Kind == yaml.MappingNode {
				configNodes[config] = true
			}
		}
	}
	visitor := templateRefVisitor{configs: configNodes, onRef: onRef}
	return visitor.walk(root, nil, false)
}

type templateRefVisitor struct {
	configs map[*yaml.Node]bool
	onRef   func(*yaml.Node, string) error
}

func (v templateRefVisitor) walk(node *yaml.Node, path []string, inConfig bool) error {
	isConfigRoot := v.configs[node]
	inConfig = inConfig || isConfigRoot
	switch node.Kind {
	case yaml.AliasNode:
		return templateFieldError(path, fmt.Errorf("环境模板不支持 YAML 别名"))
	case yaml.MappingNode:
		for i := 0; i < len(node.Content); i += 2 {
			key := node.Content[i]
			if key.Kind != yaml.ScalarNode || templateVariableAction.MatchString(key.Value) {
				return templateFieldError(path, fmt.Errorf("YAML 键不支持模板参数引用或非标量键"))
			}
			next := append(path, "."+key.Value)
			// Apply 会把 inputConfig 顶层的这两个键作为生命周期钩子和策略读取。
			isSpecialBlock := isConfigRoot && (key.Value == applyHooksKey || key.Value == subresource.ConfigKeyPolicies)
			if err := v.walk(node.Content[i+1], next, inConfig && !isSpecialBlock && key.ShortTag() != "!!merge"); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for i, child := range node.Content {
			next := append(path, "["+strconv.Itoa(i)+"]")
			if err := v.walk(child, next, inConfig); err != nil {
				return err
			}
		}
	case yaml.ScalarNode:
		if !templateVariableAction.MatchString(node.Value) {
			return nil
		}
		if !inConfig {
			return templateFieldError(path, fmt.Errorf("模板参数只能用于组件 inputConfig 的字段值"))
		}
		match := templateVariableRef.FindStringSubmatch(strings.TrimSpace(node.Value))
		if match == nil || node.ShortTag() != "!!str" {
			return templateFieldError(path, fmt.Errorf(`模板参数引用须独占整个值，格式为 {{ templateVar "name" }}`))
		}
		if err := validateTemplateVariableName(match[1]); err != nil {
			return templateFieldError(path, err)
		}
		if err := v.onRef(node, match[1]); err != nil {
			return templateFieldError(path, err)
		}
	}
	return nil
}

func templateFieldError(path []string, err error) error {
	if len(path) == 0 {
		return fmt.Errorf("声明根层: %w", err)
	}
	return fmt.Errorf("%s: %w", strings.TrimPrefix(strings.Join(path, ""), "."), err)
}

func renderTemplateManifest(
	content string,
	definitions []*pb.TemplateVariable,
	input map[string]string,
	target ApplyManifestMetadata,
) (*ApplyManifest, error) {
	values, err := templateValues(definitions, input, false)
	if err != nil {
		return nil, err
	}
	return decodeTemplateManifest(content, values, &target)
}

func decodeTemplateManifest(
	content string, values map[string]any, target *ApplyManifestMetadata,
) (*ApplyManifest, error) {
	root, err := templateYAML(content)
	if err != nil {
		return nil, err
	}
	return decodeTemplateManifestNode(root, values, target)
}

func decodeTemplateManifestNode(
	root *yaml.Node, values map[string]any, target *ApplyManifestMetadata,
) (*ApplyManifest, error) {
	if err := walkTemplateVariableRefs(root, func(node *yaml.Node, name string) error {
		value, exists := values[name]
		if !exists {
			return fmt.Errorf("未声明模板参数 %q", name)
		}
		return node.Encode(value)
	}); err != nil {
		return nil, err
	}
	existing := yamlMappingKeys(root)["metadata"]
	if target != nil {
		var metadata yaml.Node
		if err := metadata.Encode(target); err != nil {
			return nil, err
		}
		if existing != nil {
			*existing = metadata
		} else {
			appendTemplateMetadata(root, &metadata)
		}
	} else if existing == nil {
		appendTemplateMetadata(root, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"})
	}
	body, err := yaml.Marshal(root)
	if err != nil {
		return nil, err
	}
	return parseApplyManifest(string(body), target == nil)
}

func appendTemplateMetadata(root, metadata *yaml.Node) {
	root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "metadata"}, metadata)
}

func redactTemplateYAML(root *yaml.Node) (*yaml.Node, error) {
	var data map[string]any
	if err := root.Decode(&data); err != nil {
		return nil, err
	}
	safe, err := redact.CopyAndRedact(data, redact.Options{})
	if err != nil {
		return nil, err
	}
	var result yaml.Node
	if err := result.Encode(safe); err != nil {
		return nil, err
	}
	return &result, nil
}
