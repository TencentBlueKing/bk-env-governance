// Package testplugin 提供验证父子资源链路的测试插件：声明 listeners / rules 两类策略，
// 纯计算展开为 listener / target_group / rs 子资源，并按 SubPlan 返回逐项执行结果。
// 仅用于单元测试与框架验证，不注册到 platform-plugin。
package testplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ComponentType 测试插件的组件类型。
const ComponentType = "policy_demo"

// PortPoolTCP 测试插件监听器端口所在的分配池。
const PortPoolTCP = "port/tcp"

const (
	subTypeListener    = "listener"
	subTypeTargetGroup = "target_group"
	fieldPort          = "port"
	fieldProtocol      = "protocol"
	schemaType         = "type"
	annotationUpdate   = "x-update"
	schemaProperties   = "properties"
	typeString         = "string"
	typeInteger        = "integer"
)

// Plugin 是测试插件，FailSlots 中的 slot_key 执行时返回 failed。
type Plugin struct {
	FailSlots map[string]bool
	// Executed 记录最近一次执行收到的 SubPlan
	Executed []plugin.SubOp
}

var _ plugin.SubResourceExpander = (*Plugin)(nil)

// ExpandSubResources 将 listeners 展开为 listener，将 rules 展开为 target_group 与逐台后端 rs。
func (p *Plugin) ExpandSubResources(_ context.Context, req *plugin.ExpandRequest) (*plugin.ExpandResult, error) {
	resources := []plugin.DesiredSub{}
	for _, pol := range req.Policies {
		switch pol.Field {
		case "listeners":
			resources = append(resources, plugin.DesiredSub{
				SubType: subTypeListener, SlotKey: pol.Key, PolicyKey: pol.Key,
				Spec:  map[string]any{fieldProtocol: pol.Item[fieldProtocol], fieldPort: pol.Item[fieldPort]},
				Claim: listenerPortClaim(pol.Item),
			})
		case "rules":
			listener, _ := pol.Item["listener"].(string)
			resources = append(resources, plugin.DesiredSub{
				SubType: subTypeTargetGroup, SlotKey: pol.Key, PolicyKey: pol.Key,
				ParentType: subTypeListener, ParentKey: listener,
				Spec: map[string]any{"listener": listener},
			})
			backends, err := ruleBackends(pol)
			if err != nil {
				return nil, err
			}
			for _, b := range backends {
				port := b[fieldPort]
				if port == nil {
					port = pol.Item["backend_port"]
				}
				resources = append(resources, plugin.DesiredSub{
					SubType:    "rs",
					SlotKey:    fmt.Sprintf("%s/%v:%v", pol.Key, b["cloud_inst_id"], numberString(port)),
					ParentType: subTypeTargetGroup, ParentKey: pol.Key, PolicyKey: pol.Key,
					Spec: map[string]any{"cloud_inst_id": b["cloud_inst_id"], fieldPort: port, "weight": b["weight"]},
				})
			}
		}
	}
	return &plugin.ExpandResult{Resources: resources}, nil
}

// listenerPortClaim 固定 port 声明固定端口，否则在 port_range 内由平台分配。
func listenerPortClaim(item map[string]any) *plugin.Claim {
	claim := &plugin.Claim{Pool: PortPoolTCP}
	if port, ok := item[fieldPort].(float64); ok {
		claim.Value = int(port)
		return claim
	}
	r, ok := item["port_range"].(map[string]any)
	if !ok {
		return nil
	}
	minPort, _ := r["min"].(float64)
	maxPort, _ := r["max"].(float64)
	claim.Min, claim.Max = int(minPort), int(maxPort)
	return claim
}

// ruleBackends 解析规则后端：静态对象列表，或逗号分隔的实例 ID（如 "ins-a,ins-b"）。
func ruleBackends(pol plugin.ResolvedPolicy) ([]map[string]any, error) {
	switch v := pol.Item["backends"].(type) {
	case nil:
		return nil, nil
	case string:
		var out []map[string]any
		for _, id := range strings.Split(v, ",") {
			if id = strings.TrimSpace(id); id != "" {
				out = append(out, map[string]any{"cloud_inst_id": id})
			}
		}
		return out, nil
	case []any:
		out := make([]map[string]any, 0, len(v))
		for _, raw := range v {
			b, ok := raw.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("rules[%s].backends 条目必须为对象", pol.Key)
			}
			out = append(out, b)
		}
		return out, nil
	}
	return nil, fmt.Errorf("rules[%s].backends 必须为对象列表或逗号分隔的实例 ID", pol.Key)
}

// Execute 按 config["_platform"].sub_plan 逐项返回结果，模拟插件生命周期操作的输出。
func (p *Plugin) Execute(config map[string]any) (*structpb.Struct, error) {
	pc, err := plugin.PlatformContextFromConfig(config)
	if err != nil {
		return nil, err
	}
	output := map[string]any{"resource_id": "demo-1"}
	results := []any{}
	if pc != nil {
		p.Executed = pc.SubPlan
		for _, op := range pc.SubPlan {
			r := plugin.SubResult{SubType: op.SubType, SlotKey: op.SlotKey, Op: op.Op, State: plugin.SubStateDone,
				Observed: map[string]any{"cloud_id": "cloud-" + op.SlotKey}}
			if op.AllocValue > 0 && op.Op != plugin.SubOpDelete {
				r.Outputs = map[string]any{fieldPort: op.AllocValue}
			}
			if p.FailSlots[op.SlotKey] {
				r = plugin.SubResult{SubType: op.SubType, SlotKey: op.SlotKey, Op: op.Op,
					State: plugin.SubStateFailed, Error: "模拟外部接口失败"}
			}
			var encoded map[string]any
			data, _ := json.Marshal(r)
			_ = json.Unmarshal(data, &encoded)
			results = append(results, encoded)
		}
	}
	output[plugin.OutputKeySubResults] = results
	return structpb.NewStruct(output)
}

// Template 返回测试插件的组件模板声明。
func Template() *model.ComponentTemplate {
	mustStruct := func(m map[string]any) *structpb.Struct {
		s, err := structpb.NewStruct(m)
		if err != nil {
			panic(err)
		}
		return s
	}
	subTypes := []*componentpb.SubResourceTypeDefinition{
		{Name: subTypeListener, SpecSchema: mustStruct(map[string]any{schemaProperties: map[string]any{
			fieldProtocol: map[string]any{schemaType: typeString, annotationUpdate: "recreate"},
			fieldPort:     map[string]any{schemaType: typeInteger, annotationUpdate: "recreate"},
		}})},
		{Name: subTypeTargetGroup, ParentTypes: []string{subTypeListener}},
		{Name: "rs", ParentTypes: []string{subTypeTargetGroup}},
	}
	contracts := []*componentpb.PolicyContractDefinition{
		{Field: "listeners", UniqueBy: []string{"name", "protocol", "port"}, KeyFormat: "{name}|{protocol}-{port}",
			SubResourceTypes: []string{subTypeListener},
			ItemSchema: mustStruct(map[string]any{schemaProperties: map[string]any{
				"name":        map[string]any{schemaType: typeString},
				fieldProtocol: map[string]any{schemaType: typeString}, fieldPort: map[string]any{schemaType: typeInteger},
				"port_range": map[string]any{schemaType: "object"},
			}})},
		{Field: "rules", UniqueBy: []string{"listener"}, KeyFormat: "{listener}/default",
			SubResourceTypes: []string{subTypeTargetGroup, "rs"},
			ItemSchema: mustStruct(map[string]any{schemaProperties: map[string]any{
				subTypeListener: map[string]any{schemaType: typeString}, "backends": map[string]any{},
				"backend_port": map[string]any{schemaType: typeInteger},
			}})},
	}
	instanceTypes := map[string]*componentpb.InstanceTypeDefinition{
		model.InstanceTypeManaged: {Title: "托管", SpecSchema: mustStruct(map[string]any{schemaProperties: map[string]any{
			"region":    map[string]any{schemaType: typeString, annotationUpdate: "immutable"},
			"bandwidth": map[string]any{schemaType: typeInteger},
			"vip":       map[string]any{schemaType: typeString, annotationUpdate: "observed"},
		}})},
	}
	subJSON, _ := json.Marshal(subTypes)
	contractJSON, _ := json.Marshal(contracts)
	itJSON, _ := json.Marshal(instanceTypes)
	return &model.ComponentTemplate{
		TemplateID: "tpl-policy-demo", Name: ComponentType, Version: "1.0.0",
		ComponentType: ComponentType, Provider: "system", Layer: "resource",
		SubResourceTypes: subJSON, PolicyContracts: contractJSON, InstanceTypes: itJSON,
	}
}

func numberString(v any) string {
	if f, ok := v.(float64); ok && f == float64(int64(f)) {
		return fmt.Sprintf("%d", int64(f))
	}
	return fmt.Sprintf("%v", v)
}
