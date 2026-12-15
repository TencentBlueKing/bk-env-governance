package depgraph

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"text/template"
	"text/template/parse"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/templateengine"
)

// ReservedEnvNamespace 是环境内置属性在模板上下文中的保留根名称，禁止用户覆盖。
const ReservedEnvNamespace = "__env"

// allowedEnvMetadataFields 定义所有环境级组件均可以直接引用的环境基础只读元数据字段。
var allowedEnvMetadataFields = map[string]struct{}{
	"id":               {},
	"name":             {},
	"display_name":     {},
	"created_by":       {},
	"space_id":         {},
	"bcs_project_code": {},
}

// allowedEnvNumberingFields 定义仅在声明了 metadata.numbering.count 且完成绑定后可用的编号字段。
var allowedEnvNumberingFields = map[string]struct{}{
	"number":  {},
	"numbers": {},
}

const allowedEnvFieldsDescription = ".__env.id, .__env.name, .__env.display_name, .__env.created_by, " +
	".__env.space_id, .__env.bcs_project_code, .__env.number, .__env.numbers"

// EnvBuiltinRefReport 描述一次模板扫描中发现的 .__env 内置变量引用情况。
type EnvBuiltinRefReport struct {
	Used          bool
	UsedMetadata  bool
	UsedNumbering bool
	InvalidPaths  []string
}

// RejectReservedEnvKey 检查给定名称列表中是否包含保留根名称 __env。
func RejectReservedEnvKey(keys ...string) error {
	for _, k := range keys {
		if strings.TrimSpace(k) == ReservedEnvNamespace {
			return fmt.Errorf("变量或组件名称 %q 为平台保留关键字，禁止自定义或覆盖", ReservedEnvNamespace)
		}
	}
	return nil
}

// ExtractEnvBuiltinRefs 使用 Go text/template AST 递归扫描配置值中的所有 .__env 引用，
// 准确识别直接引用（{{ .__env.name }} / {{ .__env.number }}）以及函数调用参数
// （{{ join "," .__env.numbers }}、{{ index .__env.numbers 1 }}）。
func ExtractEnvBuiltinRefs(v any) (EnvBuiltinRefReport, error) {
	report := EnvBuiltinRefReport{}
	invalidSet := make(map[string]struct{})
	funcMap := templateengine.SafeFuncMap()

	var walkValue func(any) error
	walkValue = func(cur any) error {
		switch val := cur.(type) {
		case string:
			if !strings.Contains(val, "{{") || !strings.Contains(val, ReservedEnvNamespace) {
				return nil
			}
			tmpl, err := template.New("env_builtin_check").Funcs(funcMap).Parse(val)
			if err != nil {
				return fmt.Errorf("模板语法错误: %w", err)
			}
			if tmpl.Tree != nil && tmpl.Root != nil {
				inspectTemplateNode(tmpl.Root, &report, invalidSet)
			}
		case map[string]any:
			for _, item := range val {
				if err := walkValue(item); err != nil {
					return err
				}
			}
		case []any:
			for _, item := range val {
				if err := walkValue(item); err != nil {
					return err
				}
			}
		}
		return nil
	}

	if err := walkValue(v); err != nil {
		return report, err
	}
	if len(invalidSet) > 0 {
		report.InvalidPaths = make([]string, 0, len(invalidSet))
		for p := range invalidSet {
			report.InvalidPaths = append(report.InvalidPaths, p)
		}
		sort.Strings(report.InvalidPaths)
	}
	return report, nil
}

// HasEnvBuiltinRef 快速判断配置对象中是否包含任意 .__env 模板引用。
func HasEnvBuiltinRef(v any) bool {
	report, err := ExtractEnvBuiltinRefs(v)
	if err != nil {
		return containsRawEnvRef(v)
	}
	return report.Used || len(report.InvalidPaths) > 0
}

func containsRawEnvRef(v any) bool {
	switch val := v.(type) {
	case string:
		return strings.Contains(val, "{{") && strings.Contains(val, "."+ReservedEnvNamespace)
	case map[string]any:
		for _, item := range val {
			if containsRawEnvRef(item) {
				return true
			}
		}
	case []any:
		for _, item := range val {
			if containsRawEnvRef(item) {
				return true
			}
		}
	}
	return false
}

// ValidateEnvBuiltinRefs 校验配置值中的 .__env 引用是否合法：
//  1. 只允许引用内置环境元数据字段（id/name/display_name/created_by/space_id/bcs_project_code）
//     和编号字段（number/numbers）；
//  2. 空间级公共组件禁止引用任意 .__env 字段；
//  3. 环境级组件引用 .__env.number / .__env.numbers 时，所属环境必须声明 metadata.numbering.count；
//     仅引用环境基础元数据时，普通环境无需声明 numbering。
func ValidateEnvBuiltinRefs(v any, envHasNumbering bool, isSpaceScoped bool) error {
	report, err := ExtractEnvBuiltinRefs(v)
	if err != nil {
		return err
	}
	if len(report.InvalidPaths) > 0 {
		return fmt.Errorf(
			"引用了不支持的环境内置字段 %s（仅支持 %s）",
			strings.Join(report.InvalidPaths, ", "),
			allowedEnvFieldsDescription,
		)
	}
	if !report.Used {
		return nil
	}
	if isSpaceScoped {
		return fmt.Errorf("空间级公共组件不支持引用 .__env 环境内置变量")
	}
	if report.UsedNumbering && !envHasNumbering {
		return fmt.Errorf("模板引用了 .__env.number(s)，但所属环境未声明 metadata.numbering.count")
	}
	return nil
}

func inspectTemplateNode(node parse.Node, report *EnvBuiltinRefReport, invalidSet map[string]struct{}) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *parse.ListNode:
		if n == nil {
			return
		}
		for _, child := range n.Nodes {
			inspectTemplateNode(child, report, invalidSet)
		}
	case *parse.ActionNode:
		inspectTemplateNode(n.Pipe, report, invalidSet)
	case *parse.PipeNode:
		if n == nil {
			return
		}
		for _, cmd := range n.Cmds {
			inspectTemplateNode(cmd, report, invalidSet)
		}
	case *parse.CommandNode:
		for _, arg := range n.Args {
			inspectTemplateNode(arg, report, invalidSet)
		}
	case *parse.FieldNode:
		recordEnvFieldIdent(n.Ident, report, invalidSet)
	case *parse.ChainNode:
		inspectTemplateNode(n.Node, report, invalidSet)
		recordEnvFieldIdent(n.Field, report, invalidSet)
	case *parse.IfNode:
		inspectTemplateNode(n.Pipe, report, invalidSet)
		inspectTemplateNode(n.List, report, invalidSet)
		inspectTemplateNode(n.ElseList, report, invalidSet)
	case *parse.RangeNode:
		inspectTemplateNode(n.Pipe, report, invalidSet)
		inspectTemplateNode(n.List, report, invalidSet)
		inspectTemplateNode(n.ElseList, report, invalidSet)
	case *parse.WithNode:
		inspectTemplateNode(n.Pipe, report, invalidSet)
		inspectTemplateNode(n.List, report, invalidSet)
		inspectTemplateNode(n.ElseList, report, invalidSet)
	case *parse.TemplateNode:
		inspectTemplateNode(n.Pipe, report, invalidSet)
	}
}

func recordEnvFieldIdent(ident []string, report *EnvBuiltinRefReport, invalidSet map[string]struct{}) {
	if len(ident) == 0 || ident[0] != ReservedEnvNamespace {
		return
	}
	report.Used = true
	if len(ident) != 2 {
		invalidSet["."+strings.Join(ident, ".")] = struct{}{}
		return
	}
	if _, ok := allowedEnvMetadataFields[ident[1]]; ok {
		report.UsedMetadata = true
		return
	}
	if _, ok := allowedEnvNumberingFields[ident[1]]; ok {
		report.UsedNumbering = true
		return
	}
	invalidSet["."+strings.Join(ident, ".")] = struct{}{}
}

// BuildEnvContextRenderData 根据环境基础元数据与可选的编号绑定构造只读 __env 模板渲染上下文。
// 普通环境会包含基础元数据字段（id/name/display_name/created_by/space_id/bcs_project_code），
// 已绑定编号的环境会同时包含 number 与 numbers。
func BuildEnvContextRenderData(env *model.Environment, binding *model.EnvironmentNumberBinding) map[string]any {
	out := make(map[string]any, 8)
	if env != nil {
		out["id"] = env.EnvironmentID
		out["name"] = env.Name
		out["display_name"] = env.DisplayName
		out["created_by"] = env.CreatedBy
		out["space_id"] = env.SpaceID
		out["bcs_project_code"] = env.BcsProjectCode
	}
	if binding != nil && binding.Count > 0 && binding.FirstNumber > 0 {
		out["number"] = binding.FirstNumber
		out["numbers"] = binding.NumbersInt64()
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// NormalizeEnvRenderData 将经过 JSON 编解码（如 FastFlow 参数持久化）的 __env 渲染上下文规范还原：
// 保留全部基础元数据字段，并将 number / numbers 还原为整型（int64 / []int64），
// 避免 float64 在数值 >= 1000000 时被渲染成科学计数法（如 1e+06）。
func NormalizeEnvRenderData(data map[string]any) {
	if len(data) == 0 {
		return
	}
	rawEnv, ok := data[ReservedEnvNamespace]
	if !ok || rawEnv == nil {
		return
	}
	envMap, ok := rawEnv.(map[string]any)
	if !ok {
		return
	}
	normalized := make(map[string]any, len(envMap))
	for k, v := range envMap {
		normalized[k] = v
	}
	if rawNum, exists := envMap["number"]; exists {
		if num, ok := toExactInt64(rawNum); ok {
			normalized["number"] = num
		}
	}
	if rawList, exists := envMap["numbers"]; exists {
		if nums, ok := toInt64Slice(rawList); ok {
			normalized["numbers"] = nums
		}
	}
	data[ReservedEnvNamespace] = normalized
}

// HasValidEnvRenderData 判断模板数据中是否携带有效的 __env.number 与 __env.numbers。
func HasValidEnvRenderData(data map[string]any) bool {
	if len(data) == 0 {
		return false
	}
	envMap, ok := data[ReservedEnvNamespace].(map[string]any)
	if !ok {
		return false
	}
	num, ok := toExactInt64(envMap["number"])
	if !ok || num <= 0 {
		return false
	}
	nums, ok := toInt64Slice(envMap["numbers"])
	return ok && len(nums) > 0 && nums[0] == num
}

// HasValidEnvMetadataRenderData 判断模板数据中是否携带有效的环境基础元数据（至少包含非空 id 或 name）。
func HasValidEnvMetadataRenderData(data map[string]any) bool {
	if len(data) == 0 {
		return false
	}
	envMap, ok := data[ReservedEnvNamespace].(map[string]any)
	if !ok || len(envMap) == 0 {
		return false
	}
	if id, ok := envMap["id"].(string); ok && strings.TrimSpace(id) != "" {
		return true
	}
	if name, ok := envMap["name"].(string); ok && strings.TrimSpace(name) != "" {
		return true
	}
	return false
}

// ValidateEnvRenderDataForConfig 在真正渲染组件配置/Hook 前按字段类别校验 __env 上下文是否齐备。
func ValidateEnvRenderDataForConfig(v any, data map[string]any) error {
	report, err := ExtractEnvBuiltinRefs(v)
	if err != nil {
		return err
	}
	if len(report.InvalidPaths) > 0 {
		return fmt.Errorf(
			"引用了不支持的环境内置字段 %s（仅支持 %s）",
			strings.Join(report.InvalidPaths, ", "),
			allowedEnvFieldsDescription,
		)
	}
	if report.UsedNumbering && !HasValidEnvRenderData(data) {
		return fmt.Errorf("引用了 .__env.number(s)，但任务上下文中缺少有效的环境编号绑定")
	}
	if report.UsedMetadata && !HasValidEnvMetadataRenderData(data) {
		return fmt.Errorf("引用了 .__env 环境元数据，但任务上下文中缺少有效的环境元数据")
	}
	return nil
}

func toExactInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case uint32:
		return int64(n), true
	case uint64:
		if n > math.MaxInt64 {
			return 0, false
		}
		return int64(n), true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}

func toInt64Slice(v any) ([]int64, bool) {
	switch s := v.(type) {
	case []int64:
		out := make([]int64, len(s))
		copy(out, s)
		return out, true
	case []int32:
		out := make([]int64, len(s))
		for i, item := range s {
			out[i] = int64(item)
		}
		return out, true
	case []int:
		out := make([]int64, len(s))
		for i, item := range s {
			out[i] = int64(item)
		}
		return out, true
	case []any:
		out := make([]int64, len(s))
		for i, item := range s {
			n, ok := toExactInt64(item)
			if !ok {
				return nil, false
			}
			out[i] = n
		}
		return out, true
	default:
		return nil, false
	}
}
