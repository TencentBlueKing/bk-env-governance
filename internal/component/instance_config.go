package component

// instance_config.go 提供组件实例输入/期望配置的构建与比较辅助：依据模板 InputSchema
// 生成 desired_config，并比较配置是否发生语义变化。

import (
	"encoding/json"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/jsonschema"
	"github.com/Tencent/bk-env-governance/pkg/jsonutil"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// hasConfigChanged compares two JSON configs to detect changes.
func hasConfigChanged(current, desired model.JSON) bool {
	if current == nil && desired == nil {
		return false
	}
	if current == nil || desired == nil {
		return true
	}
	return !jsonutil.SemanticEqual(current, desired)
}

func buildDesiredConfigWithHooks(
	template *model.ComponentTemplate,
	inputConfig *structpb.Struct,
	hooks []*pb.ComponentHookSpec,
) (model.JSON, error) {
	if err := rejectNestedInputConfigHooks(inputConfig); err != nil {
		return nil, err
	}
	desired, err := buildDesiredConfig(template, inputConfig)
	if err != nil {
		return nil, err
	}
	return mergeHooksIntoDesiredConfig(desired, hooks)
}

// buildDesiredConfig 依据模板 InputSchema 为 InputConfig 填充默认值并校验，
// 返回可直接落库的 desired_config JSON；inputConfig 为空时返回 (nil, nil)。
func buildDesiredConfig(
	template *model.ComponentTemplate,
	inputConfig *structpb.Struct,
) (model.JSON, error) {
	if inputConfig == nil {
		return nil, nil
	}

	inputData := inputConfig.AsMap()
	// 如果模板定义了 InputSchema，则用 Schema 校验 InputConfig
	if len(template.InputSchema) > 0 {
		var schemaMap map[string]any
		if err := json.Unmarshal(template.InputSchema, &schemaMap); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInputSchemaInvalid, err)
		}
		if len(schemaMap) > 0 {
			// 先填充默认值
			inputData = jsonschema.ApplyDefaults(schemaMap, inputData)
			// 再校验
			if vr := jsonschema.ValidateData(schemaMap, inputData); !vr.Valid {
				return nil, fmt.Errorf("%w: %s", ErrInputConfigInvalid, vr.String())
			}
		}
	}

	inputConfigJSON, err := json.Marshal(inputData)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal input_config: %w", err)
	}
	return inputConfigJSON, nil
}
