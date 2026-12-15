package plugin

import (
	"encoding/json"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"
)

// ConfigKeyPlatform 是插件输入配置中的保留字段名，平台经此传入组件内部执行上下文（PlatformContext）。
const ConfigKeyPlatform = "_platform"

// OutputKeySubResults 是插件输出中的保留字段名，值为 SubResult 数组，携带子资源逐项执行结果。
// 任务层据此写回子资源表并判定父组件成功门槛，随后从输出中移除，不落 output_values。
const OutputKeySubResults = "_sub_results"

// 组件本体操作。
const (
	BaseOpNone     = "none"
	BaseOpCreate   = "create"
	BaseOpUpdate   = "update"
	BaseOpRecreate = "recreate"
	BaseOpDelete   = "delete"
)

// 子资源操作。
const (
	SubOpCreate   = "create"
	SubOpUpdate   = "update"
	SubOpRecreate = "recreate"
	SubOpDelete   = "delete"
)

// 子资源执行状态。
const (
	SubStateDone    = "done"
	SubStatePending = "pending"
	SubStateFailed  = "failed"
)

// PlatformContext 是平台经 config["_platform"] 传给插件的组件内部执行上下文。
type PlatformContext struct {
	BaseOp       string         `json:"base_op"`
	AppliedSpec  map[string]any `json:"applied_spec,omitempty"`
	ChangedPaths []string       `json:"changed_paths,omitempty"`
	Observed     map[string]any `json:"observed,omitempty"`
	SubPlan      []SubOp        `json:"sub_plan,omitempty"`
	// References 计划项的上级子资源中本次不变更的部分（只读，含本实例已生效记录与物理宿主公共资源），
	// 插件据此定位云上资源，如只调整后端时所属的监听器
	References []InheritedSub `json:"references,omitempty"`
}

// SubOp 是父组件内部的单个子资源操作，SubPlan 中新建按父子层级自上而下、删除自下而上排序。
type SubOp struct {
	Op         string         `json:"op"`
	SubType    string         `json:"sub_type"`
	SlotKey    string         `json:"slot_key"`
	ParentType string         `json:"parent_type,omitempty"`
	ParentKey  string         `json:"parent_key,omitempty"`
	PolicyKey  string         `json:"policy_key"`
	Ticket     string         `json:"ticket,omitempty"`
	Spec       map[string]any `json:"spec,omitempty"`
	Applied    map[string]any `json:"applied,omitempty"`
	Observed   map[string]any `json:"observed,omitempty"`
	// Claim 展开时声明的独占值需求，仅新建时由平台据此预占
	Claim *Claim `json:"claim,omitempty"`
	// AllocValue 平台已为该子资源预占的值；创建成功后不再变化，删除前一直沿用
	AllocValue int `json:"alloc_value,omitempty"`
}

// SubResult 是插件经 output["_sub_results"] 返回的单个子资源执行结果。
type SubResult struct {
	SubType  string         `json:"sub_type"`
	SlotKey  string         `json:"slot_key"`
	Op       string         `json:"op"`
	State    string         `json:"state"`
	Ticket   string         `json:"ticket,omitempty"`
	Observed map[string]any `json:"observed,omitempty"`
	Outputs  map[string]any `json:"outputs,omitempty"`
	Error    string         `json:"error,omitempty"`
}

// PlatformContextFromConfig 从插件输入配置中解析 PlatformContext；未携带时返回 nil。
func PlatformContextFromConfig(config map[string]any) (*PlatformContext, error) {
	raw, ok := config[ConfigKeyPlatform]
	if !ok || raw == nil {
		return nil, nil
	}
	var pc PlatformContext
	if err := remarshal(raw, &pc); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", ConfigKeyPlatform, err)
	}
	return &pc, nil
}

// ParseSubResults 解析插件输出中的 _sub_results，不修改输出；reported 表示插件是否返回了该字段。
func ParseSubResults(output *structpb.Struct) (results []SubResult, reported bool, err error) {
	if output == nil {
		return nil, false, nil
	}
	raw, ok := output.GetFields()[OutputKeySubResults]
	if !ok {
		return nil, false, nil
	}
	if err := remarshal(raw.AsInterface(), &results); err != nil {
		return nil, true, fmt.Errorf("invalid %s: %w", OutputKeySubResults, err)
	}
	return results, true, nil
}

// TakeSubResults 解析并移除插件输出中的 _sub_results；reported 表示插件是否返回了该字段。
func TakeSubResults(output *structpb.Struct) (results []SubResult, reported bool, err error) {
	results, reported, err = ParseSubResults(output)
	if reported {
		delete(output.Fields, OutputKeySubResults)
	}
	return results, reported, err
}

// SetSubResults 将 results 写入插件输出的 _sub_results，覆盖已有值。
func SetSubResults(output *structpb.Struct, results []SubResult) error {
	var raw []any
	if err := remarshal(results, &raw); err != nil {
		return fmt.Errorf("encode %s: %w", OutputKeySubResults, err)
	}
	value, err := structpb.NewValue(raw)
	if err != nil {
		return fmt.Errorf("encode %s: %w", OutputKeySubResults, err)
	}
	if output.Fields == nil {
		output.Fields = make(map[string]*structpb.Value)
	}
	output.Fields[OutputKeySubResults] = value
	return nil
}

func remarshal(src, dst any) error {
	data, err := json.Marshal(src)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}
