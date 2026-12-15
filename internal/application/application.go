// Package application 实现应用层组件（layer=application）的平台侧通用能力：
// 应用定义解析与校验、部署载体 carrier 校验与上下文构造、运行端点结构约定与校验。
// 应用只负责自身部署载体、制品与启动配置，发布成功后导出运行端点供下游引用，不定义策略。
package application

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/jsonschema"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// LayerApplication 应用层模板层级。
const LayerApplication = "application"

// FlowBinary 二进制应用发布流程。
const FlowBinary = "binary"

// 部署载体在 inputConfig 中的字段：inputConfig.carrier.type 为载体组件类型，
// inputConfig.carrier.name 为载体组件实例名。
const (
	ConfigKeyCarrier = "carrier"
	CarrierKeyType   = "type"
	CarrierKeyName   = "name"
)

// 运行端点类型。
const (
	EndpointServices  = "services"
	EndpointInstances = "instances"
)

// 运行端点的字符串输出：由结构化端点生成的逗号分隔字符串，供策略引用（如 {{ .app_svr.instance_ids }}）。
const (
	OutputInstanceIDs      = "instance_ids"
	OutputInstanceIPs      = "instance_ips"
	OutputServiceEndpoints = "service_endpoints"
)

var (
	flatEndpointKeys = map[string][]string{
		EndpointInstances: {OutputInstanceIDs, OutputInstanceIPs},
		EndpointServices:  {OutputServiceEndpoints},
	}
	validEndpointKinds = []string{EndpointServices, EndpointInstances}
	stepNamePattern    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
)

// Definition 解析模板中的应用定义；非应用模板或未声明时返回 nil。
func Definition(tpl *model.ComponentTemplate) (*componentpb.ApplicationDefinition, error) {
	if tpl == nil || len(tpl.Application) == 0 {
		return nil, nil
	}
	var def componentpb.ApplicationDefinition
	if err := json.Unmarshal(tpl.Application, &def); err != nil {
		return nil, fmt.Errorf("解析应用定义失败: %w", err)
	}
	return &def, nil
}

// ValidateDefinition 校验模板层级与应用定义的组合：
// 仅 layer=application 可声明应用定义（允许未声明，此时不启用载体、发布步骤展开与运行端点校验）；
// 若声明应用定义，须声明至少一个载体类型；
// endpointKind 必填，取值为 services / instances；发布步骤名合法且不重复；
// dynamicReleaseSteps 仅 binary 流程可声明，且与 releaseSteps 互斥。
func ValidateDefinition(layer string, def *componentpb.ApplicationDefinition) error {
	if layer != LayerApplication {
		if def != nil {
			return fmt.Errorf("仅 layer=application 的模板可声明 application")
		}
		return nil
	}
	if def == nil {
		return nil
	}
	if len(def.GetCarrierTypes()) == 0 {
		return fmt.Errorf("application.carrierTypes 不能为空")
	}
	for i, t := range def.GetCarrierTypes() {
		if strings.TrimSpace(t) == "" {
			return fmt.Errorf("application.carrierTypes[%d] 不能为空", i)
		}
	}
	if kind := def.GetEndpointKind(); !slices.Contains(validEndpointKinds, kind) {
		return fmt.Errorf("application.endpointKind 取值 %q 非法，可选 %v", kind, validEndpointKinds)
	}
	if def.GetDynamicReleaseSteps() {
		if def.GetFlow() != FlowBinary {
			return fmt.Errorf("application.flow=%q 不支持动态发布步骤", def.GetFlow())
		}
		if len(def.GetReleaseSteps()) > 0 {
			return fmt.Errorf("application.dynamicReleaseSteps 与 releaseSteps 互斥")
		}
	}
	seen := make(map[string]struct{}, len(def.GetReleaseSteps()))
	for i, step := range def.GetReleaseSteps() {
		name := step.GetName()
		if !stepNamePattern.MatchString(name) {
			return fmt.Errorf("application.releaseSteps[%d].name %q 格式非法，须匹配 %s", i, name, stepNamePattern)
		}
		if _, dup := seen[name]; dup {
			return fmt.Errorf("application.releaseSteps 中步骤 %q 重复", name)
		}
		seen[name] = struct{}{}
		if step.GetTimeoutSeconds() < 0 {
			return fmt.Errorf("application.releaseSteps[%d].timeoutSeconds 不能为负数", i)
		}
	}
	return nil
}

// EndpointSchema 返回运行端点的固定字段结构（JSON Schema），不含对应的字符串输出。
//   - services[]：微服务 Service 名称、ClusterIP 与端口列表；
//   - instances[]：二进制应用部署成功的机器（含 bk_host_id / bk_cloud_id / ip / cloud_inst_id / version）。
//
// 端点条目允许携带未声明的字段。
func EndpointSchema(kind string) map[string]any {
	switch kind {
	case EndpointServices:
		port := objectSchema([]any{"port"}, map[string]any{
			"name": typedSchema("string"), "port": typedSchema("integer"), "protocol": typedSchema("string"),
		})
		return arraySchema(objectSchema([]any{serviceRequiredField}, map[string]any{
			serviceRequiredField: requiredStringSchema(),
			"cluster_ip":         typedSchema("string"),
			"ports":              arraySchema(port),
		}))
	case EndpointInstances:
		return arraySchema(objectSchema([]any{instanceRequiredField}, map[string]any{
			"bk_host_id":          typedSchema("integer"),
			"bk_cloud_id":         typedSchema("integer"),
			instanceRequiredField: requiredStringSchema(),
			"cloud_inst_id":       typedSchema("string"),
			"version":             typedSchema("string"),
		}))
	}
	return nil
}

const (
	schemaKeyType         = "type"
	serviceRequiredField  = "name"
	instanceRequiredField = "ip"
)

func typedSchema(t string) map[string]any {
	return map[string]any{schemaKeyType: t}
}

func requiredStringSchema() map[string]any {
	return map[string]any{schemaKeyType: "string", "minLength": 1}
}

func arraySchema(items map[string]any) map[string]any {
	return map[string]any{schemaKeyType: "array", "items": items}
}

func objectSchema(required []any, properties map[string]any) map[string]any {
	return map[string]any{
		schemaKeyType: "object", "required": required, "properties": properties, "additionalProperties": true,
	}
}

// InjectEndpointSchema 将运行端点固定结构及对应的字符串输出写入模板 OutputSchema 的 properties，覆盖模板自带的同名定义。
func InjectEndpointSchema(outputSchema model.JSON, kind string) (model.JSON, error) {
	schema := map[string]any{}
	if len(outputSchema) > 0 {
		if err := json.Unmarshal(outputSchema, &schema); err != nil {
			return nil, fmt.Errorf("解析 OutputSchema 失败: %w", err)
		}
	}
	if schema[schemaKeyType] == nil {
		schema[schemaKeyType] = "object"
	}
	props, _ := schema["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
	}
	props[kind] = EndpointSchema(kind)
	for _, key := range flatEndpointKeys[kind] {
		props[key] = typedSchema("string")
	}
	schema["properties"] = props
	return json.Marshal(schema)
}

// Carrier 应用部署载体引用。
type Carrier struct {
	Type string
	Name string
}

// CarrierOf 读取 inputConfig.carrier；未填写返回零值，结构非法返回错误。
func CarrierOf(config map[string]any) (Carrier, error) {
	raw, ok := config[ConfigKeyCarrier]
	if !ok || raw == nil {
		return Carrier{}, nil
	}
	carrier, ok := raw.(map[string]any)
	if !ok {
		return Carrier{}, fmt.Errorf("carrier 必须为对象")
	}
	typ, err := carrierField(carrier, CarrierKeyType)
	if err != nil {
		return Carrier{}, err
	}
	name, err := carrierField(carrier, CarrierKeyName)
	if err != nil {
		return Carrier{}, err
	}
	return Carrier{Type: typ, Name: name}, nil
}

func carrierField(carrier map[string]any, key string) (string, error) {
	v, ok := carrier[key]
	if !ok || v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("carrier.%s 必须为字符串", key)
	}
	return strings.TrimSpace(s), nil
}

// CarrierInfo 载体组件信息：Config 为载体当前配置，供应用按载体类型做额外校验（如沙箱镜像）。
type CarrierInfo struct {
	ComponentType string
	Config        map[string]any
}

// CarrierLookup 按实例名查找环境内组件；found=false 表示不存在。
type CarrierLookup func(name string) (info CarrierInfo, found bool)

// ValidateCarrier 校验应用的部署载体：
//   - carrier.type / carrier.name 必填，且不能填写 {{ }} 引用；
//   - 已有生效配置时 carrier 不可修改；
//   - carrier.type 在 application.carrierTypes 内，被引用组件须存在于同一环境且类型与 carrier.type 一致。
func ValidateCarrier(
	def *componentpb.ApplicationDefinition,
	desired, applied map[string]any,
	lookup CarrierLookup,
) error {
	if def == nil {
		return nil
	}
	carrier, err := CarrierOf(desired)
	if err != nil {
		return err
	}
	if carrier.Type == "" && carrier.Name == "" {
		return fmt.Errorf("应用必须填写部署载体 carrier")
	}
	if carrier.Type == "" {
		return fmt.Errorf("carrier.type 不能为空")
	}
	if carrier.Name == "" {
		return fmt.Errorf("carrier.name 不能为空")
	}
	if strings.Contains(carrier.Type, "{{") || strings.Contains(carrier.Name, "{{") {
		return fmt.Errorf("carrier 不能填写 {{ }} 引用表达式，请直接填写载体组件类型与名称")
	}
	if prev, _ := CarrierOf(applied); prev != (Carrier{}) && prev != carrier {
		return fmt.Errorf("carrier 创建后不可修改（当前 %s/%s，提交 %s/%s）",
			prev.Type, prev.Name, carrier.Type, carrier.Name)
	}
	if !slices.Contains(def.GetCarrierTypes(), carrier.Type) {
		return fmt.Errorf("carrier.type %q 不在允许的载体类型 %v 中", carrier.Type, def.GetCarrierTypes())
	}
	if lookup == nil {
		return nil
	}
	info, found := lookup(carrier.Name)
	if !found {
		return fmt.Errorf("carrier.name 引用的组件 %q 不存在于当前环境", carrier.Name)
	}
	if info.ComponentType != carrier.Type {
		return fmt.Errorf("carrier.name 引用的组件 %q 类型为 %q，与声明的 carrier.type %q 不一致",
			carrier.Name, info.ComponentType, carrier.Type)
	}
	return nil
}

var (
	carrierContextDefaults = map[string]any{"bk_biz_id": float64(0), "bk_cloud_id": float64(0), "image": ""}
	carrierHostKeys        = []string{"bk_host_id", "bk_cloud_id", "ip", "cloud_inst_id", "name", "ready"}
)

// CarrierContext 由载体输出构造注入应用发布步骤的载体上下文：
// type / name / bk_biz_id / bk_cloud_id / image（输出缺失时为零值），hosts[] 只保留标准主机字段，缺省为空列表。
func CarrierContext(carrier Carrier, output map[string]any) map[string]any {
	ctx := map[string]any{CarrierKeyType: carrier.Type, CarrierKeyName: carrier.Name}
	for key, zero := range carrierContextDefaults {
		if v, ok := output[key]; ok && v != nil {
			ctx[key] = v
		} else {
			ctx[key] = zero
		}
	}
	raw, _ := output["hosts"].([]any)
	hosts := make([]any, 0, len(raw))
	for _, item := range raw {
		src, ok := item.(map[string]any)
		if !ok {
			continue
		}
		host := make(map[string]any, len(carrierHostKeys))
		for _, key := range carrierHostKeys {
			if v, ok := src[key]; ok {
				host[key] = v
			}
		}
		hosts = append(hosts, host)
	}
	ctx["hosts"] = hosts
	return ctx
}

// ValidateEndpoints 按 EndpointSchema 校验应用发布成功后的输出含运行端点；非应用模板（def 为 nil）不校验。
func ValidateEndpoints(def *componentpb.ApplicationDefinition, output map[string]any) error {
	if def == nil {
		return nil
	}
	kind := def.GetEndpointKind()
	schema := map[string]any{
		schemaKeyType:          "object",
		"required":             []any{kind},
		"properties":           map[string]any{kind: EndpointSchema(kind)},
		"additionalProperties": true,
	}
	if result := jsonschema.ValidateData(schema, output); !result.Valid {
		return fmt.Errorf("应用输出不符合运行端点约定: %s", strings.Join(result.ErrorMessages(), "; "))
	}
	return nil
}

// FlattenEndpoints 将已通过 ValidateEndpoints 的运行端点转换为逗号分隔字符串写入 output，覆盖同名字段：
//   - instances → instance_ids：各机器的 cloud_inst_id，未填写的机器跳过；
//   - instances → instance_ips：各机器的 ip；
//   - services → service_endpoints：每个端口一项 {name}:{port}，未声明端口时为 {name}。
//
// 没有端点时写入空串；非应用模板（def 为 nil）不处理。
func FlattenEndpoints(def *componentpb.ApplicationDefinition, output map[string]any) {
	if def == nil {
		return
	}
	kind := def.GetEndpointKind()
	list, _ := output[kind].([]any)
	if kind == EndpointInstances {
		ids := make([]string, 0, len(list))
		ips := make([]string, 0, len(list))
		for _, item := range list {
			entry, _ := item.(map[string]any)
			if id, _ := entry["cloud_inst_id"].(string); strings.TrimSpace(id) != "" {
				ids = append(ids, strings.TrimSpace(id))
			}
			if ip, _ := entry[instanceRequiredField].(string); strings.TrimSpace(ip) != "" {
				ips = append(ips, strings.TrimSpace(ip))
			}
		}
		output[OutputInstanceIDs] = strings.Join(ids, ",")
		output[OutputInstanceIPs] = strings.Join(ips, ",")
		return
	}
	parts := make([]string, 0, len(list))
	for _, item := range list {
		entry, _ := item.(map[string]any)
		name, _ := entry[serviceRequiredField].(string)
		ports, _ := entry["ports"].([]any)
		if len(ports) == 0 {
			parts = append(parts, name)
			continue
		}
		for _, p := range ports {
			port, _ := p.(map[string]any)
			parts = append(parts, fmt.Sprintf("%s:%v", name, port["port"]))
		}
	}
	output[OutputServiceEndpoints] = strings.Join(parts, ",")
}
