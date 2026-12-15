package component

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// 模板层级取值。空字符串表示存量模板未声明层级。
const (
	TemplateLayerResource    = "resource"
	TemplateLayerComponent   = "component"
	TemplateLayerApplication = "application"
)

// 配置结构字段注解。
const (
	schemaAnnotationUpdate = "x-update"
	schemaAnnotationKey    = "x-key"
	schemaAnnotationSecret = "x-secret"
	schemaAnnotationRef    = "x-ref"
)

var (
	validTemplateLayers = []string{TemplateLayerResource, TemplateLayerComponent, TemplateLayerApplication}
	validUpdateModes    = []string{"in_place", "recreate", "immutable", "observed"}
	validRefModes       = []string{"forbid"}

	// declarationNamePattern 约束子资源类型名与策略列表字段名：小写字母开头，允许小写字母/数字/下划线。
	declarationNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

// templateDeclarations 是模板中与父子资源模型相关的声明集合。
type templateDeclarations struct {
	layer            string
	subResourceTypes []*pb.SubResourceTypeDefinition
	policyContracts  []*pb.PolicyContractDefinition
	instanceTypes    map[string]*pb.InstanceTypeDefinition
	application      *pb.ApplicationDefinition
}

func declarationError(format string, args ...any) error {
	return status.Errorf(codes.InvalidArgument, "模板声明校验失败: "+format, args...)
}

// validateTemplateDeclarations 校验模板层级、子资源类型、策略契约与配置结构注解。
// 全部声明为空时直接通过，保证存量模板注册行为不变。
func validateTemplateDeclarations(d templateDeclarations) error {
	if d.layer != "" && !slices.Contains(validTemplateLayers, d.layer) {
		return declarationError("layer 取值 %q 非法，可选 %v", d.layer, validTemplateLayers)
	}
	if err := application.ValidateDefinition(d.layer, d.application); err != nil {
		return declarationError("%v", err)
	}
	if d.layer == TemplateLayerApplication && len(d.policyContracts) > 0 {
		return declarationError("应用层模板不能声明 policyContracts，策略应声明在被引用的父组件上")
	}

	subTypes, err := validateSubResourceTypes(d.subResourceTypes)
	if err != nil {
		return err
	}
	if err := validatePolicyContracts(d.policyContracts, subTypes); err != nil {
		return err
	}

	for _, name := range sortedKeys(d.instanceTypes) {
		def := d.instanceTypes[name]
		if def == nil {
			continue
		}
		if err := validateSchemaAnnotations("instanceTypes."+name+".specSchema", def.GetSpecSchema()); err != nil {
			return err
		}
	}
	return nil
}

// validateSubResourceTypes 校验子资源类型声明，返回已声明的类型集合。
func validateSubResourceTypes(defs []*pb.SubResourceTypeDefinition) (map[string]*pb.SubResourceTypeDefinition, error) {
	declared := make(map[string]*pb.SubResourceTypeDefinition, len(defs))
	for i, def := range defs {
		if def == nil || def.GetName() == "" {
			return nil, declarationError("子资源类型 subResourceTypes[%d] 的 name 不能为空", i)
		}
		if !declarationNamePattern.MatchString(def.GetName()) {
			return nil, declarationError("子资源类型名 %q 格式非法，须匹配 %s", def.GetName(), declarationNamePattern)
		}
		if _, exists := declared[def.GetName()]; exists {
			return nil, declarationError("子资源类型 %q 重复声明", def.GetName())
		}
		declared[def.GetName()] = def
	}

	for _, def := range defs {
		for _, parent := range def.GetParentTypes() {
			if _, ok := declared[parent]; !ok {
				return nil, declarationError("子资源类型 %q 的上级类型 %q 未声明", def.GetName(), parent)
			}
		}
		if err := validateSchemaAnnotations(
			"subResourceTypes."+def.GetName()+".specSchema", def.GetSpecSchema(),
		); err != nil {
			return nil, err
		}
	}

	if cycle := findParentTypeCycle(defs); cycle != "" {
		return nil, declarationError("子资源类型上级关系存在环：%s", cycle)
	}
	return declared, nil
}

// findParentTypeCycle 在上级类型关系中查找环，返回环上的起点类型名；无环返回空串。
func findParentTypeCycle(defs []*pb.SubResourceTypeDefinition) string {
	parents := make(map[string][]string, len(defs))
	for _, def := range defs {
		parents[def.GetName()] = def.GetParentTypes()
	}

	const (
		unvisited = iota
		visiting
		visited
	)
	state := make(map[string]int, len(defs))
	var visit func(name string) bool
	visit = func(name string) bool {
		switch state[name] {
		case visiting:
			return true
		case visited:
			return false
		}
		state[name] = visiting
		for _, p := range parents[name] {
			if visit(p) {
				return true
			}
		}
		state[name] = visited
		return false
	}

	for _, def := range defs {
		if state[def.GetName()] == unvisited && visit(def.GetName()) {
			return def.GetName()
		}
	}
	return ""
}

func validatePolicyContracts(
	contracts []*pb.PolicyContractDefinition,
	subTypes map[string]*pb.SubResourceTypeDefinition,
) error {
	fields := make(map[string]struct{}, len(contracts))
	for i, c := range contracts {
		if c == nil || c.GetField() == "" {
			return declarationError("策略契约 policyContracts[%d] 的 field 不能为空", i)
		}
		if !declarationNamePattern.MatchString(c.GetField()) {
			return declarationError("策略字段名 %q 格式非法，须匹配 %s", c.GetField(), declarationNamePattern)
		}
		if _, exists := fields[c.GetField()]; exists {
			return declarationError("策略字段 %q 重复声明", c.GetField())
		}
		fields[c.GetField()] = struct{}{}

		if len(c.GetUniqueBy()) == 0 {
			return declarationError("策略 %q 必须声明唯一键 uniqueBy", c.GetField())
		}
		if props := schemaPropertyNames(c.GetItemSchema()); props != nil {
			for _, key := range c.GetUniqueBy() {
				if _, ok := props[key]; !ok {
					return declarationError("策略 %q 的唯一键字段 %q 未在 itemSchema.properties 中声明", c.GetField(), key)
				}
			}
		}

		if len(c.GetSubResourceTypes()) == 0 {
			return declarationError("策略 %q 必须声明展开的子资源类型 subResourceTypes", c.GetField())
		}
		for _, st := range c.GetSubResourceTypes() {
			if _, ok := subTypes[st]; !ok {
				return declarationError("策略 %q 展开的子资源类型 %q 未在 subResourceTypes 中声明", c.GetField(), st)
			}
		}

		if err := validateSchemaAnnotations("policyContracts."+c.GetField()+".itemSchema", c.GetItemSchema()); err != nil {
			return err
		}
		if err := validateSchemaAnnotations(
			"policyContracts."+c.GetField()+".outputSchema", c.GetOutputSchema(),
		); err != nil {
			return err
		}
	}
	return nil
}

// schemaPropertyNames 返回 schema.properties 的字段名集合；未声明 properties 时返回 nil（不做字段存在性校验）。
func schemaPropertyNames(schema *structpb.Struct) map[string]struct{} {
	props := schema.GetFields()["properties"].GetStructValue()
	if props == nil {
		return nil
	}
	names := make(map[string]struct{}, len(props.GetFields()))
	for name := range props.GetFields() {
		names[name] = struct{}{}
	}
	return names
}

// validateSchemaAnnotations 递归校验配置结构中的 x-update / x-key / x-secret / x-ref 注解取值。
func validateSchemaAnnotations(path string, schema *structpb.Struct) error {
	if schema == nil {
		return nil
	}
	return walkSchemaAnnotations(path, schema.AsMap())
}

func walkSchemaAnnotations(path string, node any) error {
	switch v := node.(type) {
	case map[string]any:
		if err := checkAnnotations(path, v); err != nil {
			return err
		}
		for _, key := range sortedKeys(v) {
			if err := walkSchemaAnnotations(path+"."+key, v[key]); err != nil {
				return err
			}
		}
	case []any:
		for i, item := range v {
			if err := walkSchemaAnnotations(fmt.Sprintf("%s[%d]", path, i), item); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkAnnotations(path string, node map[string]any) error {
	if raw, ok := node[schemaAnnotationUpdate]; ok {
		mode, isString := raw.(string)
		if !isString || !slices.Contains(validUpdateModes, mode) {
			return declarationError("%s 的 %s 取值 %v 非法，可选 %v", path, schemaAnnotationUpdate, raw, validUpdateModes)
		}
	}
	if raw, ok := node[schemaAnnotationRef]; ok {
		mode, isString := raw.(string)
		if !isString || !slices.Contains(validRefModes, mode) {
			return declarationError("%s 的 %s 取值 %v 非法，可选 %v", path, schemaAnnotationRef, raw, validRefModes)
		}
	}
	if raw, ok := node[schemaAnnotationSecret]; ok {
		if _, isBool := raw.(bool); !isBool {
			return declarationError("%s 的 %s 必须为布尔值", path, schemaAnnotationSecret)
		}
	}
	if raw, ok := node[schemaAnnotationKey]; ok {
		if key, isString := raw.(string); !isString || key == "" {
			return declarationError("%s 的 %s 必须为非空字段名", path, schemaAnnotationKey)
		}
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// declarationListToJSON 将声明列表序列化为模型 JSON 列；空列表返回 nil，存量模板列保持为空。
func declarationListToJSON[T any](list []*T) (model.JSON, error) {
	if len(list) == 0 {
		return nil, nil
	}
	data, err := json.Marshal(list)
	if err != nil {
		return nil, err
	}
	return model.JSON(data), nil
}

// jsonToDeclarationList 将模型 JSON 列反序列化为声明列表；空列或 null 返回 nil。
func jsonToDeclarationList[T any](j model.JSON) ([]*T, error) {
	if len(j) == 0 {
		return nil, nil
	}
	var list []*T
	if err := json.Unmarshal(j, &list); err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, nil
	}
	return list, nil
}

// applyTemplateDeclarations 将声明写入模板模型（整体替换）。
func applyTemplateDeclarations(t *model.ComponentTemplate, d templateDeclarations) error {
	subTypes, err := declarationListToJSON(d.subResourceTypes)
	if err != nil {
		return fmt.Errorf("failed to marshal sub_resource_types: %w", err)
	}
	contracts, err := declarationListToJSON(d.policyContracts)
	if err != nil {
		return fmt.Errorf("failed to marshal policy_contracts: %w", err)
	}
	t.Layer = d.layer
	t.SubResourceTypes = subTypes
	t.PolicyContracts = contracts
	t.Application = nil
	if d.application != nil {
		if t.Application, err = json.Marshal(d.application); err != nil {
			return fmt.Errorf("failed to marshal application: %w", err)
		}
		kind := d.application.GetEndpointKind()
		if t.OutputSchema, err = application.InjectEndpointSchema(t.OutputSchema, kind); err != nil {
			return err
		}
	}
	return nil
}

// registerRequestDeclarations 提取注册请求中的声明。
func registerRequestDeclarations(req *pb.RegisterTemplateRequest) templateDeclarations {
	return templateDeclarations{
		layer:            req.GetLayer(),
		subResourceTypes: req.GetSubResourceTypes(),
		policyContracts:  req.GetPolicyContracts(),
		instanceTypes:    req.GetInstanceTypes(),
		application:      req.GetApplication(),
	}
}

// mergeUpdateDeclarations 以已存模板为基线叠加更新请求中的声明：请求未提供的字段保持不变。
func mergeUpdateDeclarations(t *model.ComponentTemplate, req *pb.UpdateTemplateRequest) (templateDeclarations, error) {
	d := templateDeclarations{
		layer:            t.Layer,
		subResourceTypes: req.GetSubResourceTypes(),
		policyContracts:  req.GetPolicyContracts(),
		instanceTypes:    req.GetInstanceTypes(),
		application:      req.GetApplication(),
	}
	if req.GetLayer() != "" {
		d.layer = req.GetLayer()
	}
	var err error
	if len(d.subResourceTypes) == 0 {
		if d.subResourceTypes, err = jsonToDeclarationList[pb.SubResourceTypeDefinition](t.SubResourceTypes); err != nil {
			return d, fmt.Errorf("failed to unmarshal sub_resource_types: %w", err)
		}
	}
	if len(d.policyContracts) == 0 {
		if d.policyContracts, err = jsonToDeclarationList[pb.PolicyContractDefinition](t.PolicyContracts); err != nil {
			return d, fmt.Errorf("failed to unmarshal policy_contracts: %w", err)
		}
	}
	if d.application == nil {
		if d.application, err = application.Definition(t); err != nil {
			return d, err
		}
	}
	if len(d.instanceTypes) == 0 {
		if d.instanceTypes, err = JSONToInstanceTypesProto(t.InstanceTypes); err != nil {
			return d, err
		}
	}
	return d, nil
}
