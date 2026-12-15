// Package customaction 提供组件自定义动作的通用纯校验逻辑（零 internal/ 依赖），
// 供 component-service 与 task-service 共同复用。
package customaction

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/jsonschema"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// DefaultStepTimeoutSlackSeconds 为自定义动作步骤超时的默认余量（秒），用于覆盖插件通信与轮询开销。
const DefaultStepTimeoutSlackSeconds int32 = 60

// outputPhaseFailed 是组件输出 status.phase 的失败取值：上次操作失败后允许再次触发以便恢复。
const outputPhaseFailed = "failed"

// 无服务前缀的领域哨兵错误；调用方可根据自身错误码规范做映射或包装。
var (
	ErrActionNotDeclared        = errors.New("组件模板未声明该自定义动作")
	ErrActionParamsNotSupported = errors.New("该自定义动作不接受输入参数")
	ErrActionParamsInvalid      = errors.New("自定义动作输入参数校验失败")
	ErrActionNotApplicable      = errors.New("组件当前状态不允许执行该自定义动作")
)

// ListInTemplate 读取组件模板指定实例类型声明的全部自定义动作。
func ListInTemplate(tmpl *model.ComponentTemplate, instanceType string) ([]*componentpb.CustomAction, error) {
	if tmpl == nil || len(tmpl.InstanceTypes) == 0 {
		return nil, nil
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(tmpl.InstanceTypes, &rawMap); err != nil {
		return nil, fmt.Errorf("failed to parse template instance_types: %w", err)
	}
	if instanceType == "" {
		instanceType = model.InstanceTypeManaged
	}
	rawDef, ok := rawMap[instanceType]
	if !ok {
		return nil, nil
	}
	var def componentpb.InstanceTypeDefinition
	if err := json.Unmarshal(rawDef, &def); err != nil {
		return nil, fmt.Errorf("failed to parse template instance_type %s: %w", instanceType, err)
	}
	return def.GetLifecycle().GetCustomActions(), nil
}

// FindInTemplate 在组件模板指定实例类型的生命周期中查找自定义动作声明。
func FindInTemplate(
	tmpl *model.ComponentTemplate,
	instanceType string,
	actionName string,
) (*componentpb.CustomAction, error) {
	actions, err := ListInTemplate(tmpl, instanceType)
	if err != nil {
		return nil, err
	}
	for _, action := range actions {
		if action.GetName() == actionName {
			return action, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", ErrActionNotDeclared, actionName)
}

// ValidateInputParams 按动作声明的 InputSchema 校验自定义动作输入参数，返回解析后的参数 map。
func ValidateInputParams(action *componentpb.CustomAction, inputParams *structpb.Struct) (map[string]any, error) {
	schema := action.GetInputSchema()
	if schema == nil || len(schema.GetFields()) == 0 {
		if len(inputParams.GetFields()) > 0 {
			return nil, ErrActionParamsNotSupported
		}
		return nil, nil
	}
	paramsMap := map[string]any{}
	if inputParams != nil {
		paramsMap = inputParams.AsMap()
	}
	res := jsonschema.ValidateData(schema.AsMap(), paramsMap)
	if !res.Valid {
		return nil, fmt.Errorf("%w: %s", ErrActionParamsInvalid, strings.Join(res.ErrorMessages(), "; "))
	}
	return paramsMap, nil
}

// ValidateApplicable 校验组件状态在动作允许范围内、已有生效输出且 status.ready 为就绪（或 phase=failed 可恢复）。
// 仅当输出显式含 status 对象时才校验 status.ready/phase（兼容无 status 字段的动态应用）。
func ValidateApplicable(inst *model.ComponentInstance, action *componentpb.CustomAction) error {
	if inst == nil {
		return fmt.Errorf("%w: 组件实例为空", ErrActionNotApplicable)
	}
	if allowed := action.GetApplicableStatus(); len(allowed) > 0 && !slices.Contains(allowed, inst.Status) {
		return fmt.Errorf("%w: 组件状态为 %s，动作 %s 仅允许 %v",
			ErrActionNotApplicable, inst.Status, action.GetName(), allowed)
	}
	if len(inst.OutputValues) == 0 {
		return fmt.Errorf("%w: 组件尚无生效输出，无法执行动作 %s", ErrActionNotApplicable, action.GetName())
	}
	var rawOutput map[string]any
	if err := json.Unmarshal(inst.OutputValues, &rawOutput); err != nil {
		return fmt.Errorf("failed to parse output_values: %w", err)
	}
	if rawStatus, hasStatus := rawOutput["status"]; hasStatus && rawStatus != nil {
		if statusMap, ok := rawStatus.(map[string]any); ok {
			ready, _ := statusMap["ready"].(bool)
			phase, _ := statusMap["phase"].(string)
			if !ready && phase != outputPhaseFailed {
				return fmt.Errorf("%w: 组件存在进行中的操作（phase=%q）", ErrActionNotApplicable, phase)
			}
		}
	}
	return nil
}

// ResolveTaskTimeout 按动作模板超时与参数中的 timeout_seconds 计算任务步骤超时上限。
func ResolveTaskTimeout(action *componentpb.CustomAction, paramsMap map[string]any, slackSeconds int32) int32 {
	base := action.GetTimeoutSeconds()
	if paramsMap == nil {
		return base
	}
	raw, ok := paramsMap["timeout_seconds"]
	if !ok {
		return base
	}
	var sec int32
	switch v := raw.(type) {
	case float64:
		sec = int32(v)
	case int:
		sec = int32(v)
	case int32:
		sec = v
	case int64:
		sec = int32(v)
	}
	if sec <= 0 {
		return base
	}
	withSlack := sec + slackSeconds
	if base > 0 && withSlack > base {
		return base
	}
	return withSlack
}
