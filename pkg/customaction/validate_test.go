package customaction

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func buildTestTemplate(t *testing.T, actions ...*componentpb.CustomAction) *model.ComponentTemplate {
	t.Helper()
	raw, err := json.Marshal(map[string]*componentpb.InstanceTypeDefinition{
		model.InstanceTypeManaged: {
			Lifecycle: &componentpb.InstanceLifecycle{
				CustomActions: actions,
			},
		},
	})
	require.NoError(t, err)
	return &model.ComponentTemplate{
		TemplateID:    "tpl-1",
		InstanceTypes: model.JSON(raw),
	}
}

func TestFindInTemplate(t *testing.T) {
	tmpl := buildTestTemplate(t,
		&componentpb.CustomAction{Name: "stop", ApplicableStatus: []string{model.StatusRunning}, TimeoutSeconds: 7260},
		&componentpb.CustomAction{Name: "start", ApplicableStatus: []string{model.StatusRunning}, TimeoutSeconds: 7260},
	)

	// 默认空 instanceType 回退 managed
	act, err := FindInTemplate(tmpl, "", "stop")
	require.NoError(t, err)
	assert.Equal(t, "stop", act.GetName())
	assert.Equal(t, int32(7260), act.GetTimeoutSeconds())

	// 未声明动作返回 ErrActionNotDeclared
	_, err = FindInTemplate(tmpl, model.InstanceTypeManaged, "unknown")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrActionNotDeclared)

	// 模板为空返回 ErrActionNotDeclared
	_, err = FindInTemplate(nil, model.InstanceTypeManaged, "stop")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrActionNotDeclared)

	// JSON 非法返回解析错误
	badTmpl := &model.ComponentTemplate{InstanceTypes: model.JSON("{invalid")}
	_, err = FindInTemplate(badTmpl, model.InstanceTypeManaged, "stop")
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrActionNotDeclared)
}

func TestValidateInputParams(t *testing.T) {
	t.Run("无 Schema 时拒绝非空参数", func(t *testing.T) {
		action := &componentpb.CustomAction{Name: "truncate"}
		params, err := ValidateInputParams(action, nil)
		require.NoError(t, err)
		assert.Nil(t, params)

		input, err := structpb.NewStruct(map[string]any{"foo": "bar"})
		require.NoError(t, err)
		_, err = ValidateInputParams(action, input)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrActionParamsNotSupported)
	})

	t.Run("有 Schema 时按 JSON Schema 校验", func(t *testing.T) {
		schema, err := structpb.NewStruct(map[string]any{
			"type":     "object",
			"required": []any{"configset"},
			"properties": map[string]any{
				"configset": map[string]any{"type": "string", "minLength": 1},
				"timeout_seconds": map[string]any{
					"type":    "integer",
					"minimum": 30,
					"maximum": 3600,
				},
			},
		})
		require.NoError(t, err)
		action := &componentpb.CustomAction{Name: "run_script", InputSchema: schema}

		// 合法参数
		validInput, err := structpb.NewStruct(map[string]any{"configset": "ops", "timeout_seconds": 120})
		require.NoError(t, err)
		got, err := ValidateInputParams(action, validInput)
		require.NoError(t, err)
		assert.Equal(t, "ops", got["configset"])

		// 缺必填字段
		_, err = ValidateInputParams(action, nil)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrActionParamsInvalid)

		// 超出范围
		badInput, err := structpb.NewStruct(map[string]any{"configset": "ops", "timeout_seconds": 10})
		require.NoError(t, err)
		_, err = ValidateInputParams(action, badInput)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrActionParamsInvalid)
	})
}

func TestValidateApplicable(t *testing.T) {
	action := &componentpb.CustomAction{
		Name:             "stop",
		ApplicableStatus: []string{model.StatusRunning},
	}

	t.Run("状态不在白名单", func(t *testing.T) {
		inst := &model.ComponentInstance{
			Status:       model.StatusUndeployed,
			OutputValues: model.JSON(`{"status":{"ready":true}}`),
		}
		err := ValidateApplicable(inst, action)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrActionNotApplicable)
	})

	t.Run("无生效输出", func(t *testing.T) {
		inst := &model.ComponentInstance{Status: model.StatusRunning}
		err := ValidateApplicable(inst, action)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrActionNotApplicable)
	})

	t.Run("status.ready 为 true 放行", func(t *testing.T) {
		inst := &model.ComponentInstance{
			Status:       model.StatusRunning,
			OutputValues: model.JSON(`{"status":{"ready":true,"phase":"ready"}}`),
		}
		require.NoError(t, ValidateApplicable(inst, action))
	})

	t.Run("status.phase 为 failed 允许重试恢复", func(t *testing.T) {
		inst := &model.ComponentInstance{
			Status:       model.StatusRunning,
			OutputValues: model.JSON(`{"status":{"ready":false,"phase":"failed"}}`),
		}
		require.NoError(t, ValidateApplicable(inst, action))
	})

	t.Run("status.ready 为 false 且非 failed 拒绝", func(t *testing.T) {
		inst := &model.ComponentInstance{
			Status:       model.StatusRunning,
			OutputValues: model.JSON(`{"status":{"ready":false,"phase":"truncating"}}`),
		}
		err := ValidateApplicable(inst, action)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrActionNotApplicable)
	})

	t.Run("无 status 对象时放行（兼容动态应用）", func(t *testing.T) {
		inst := &model.ComponentInstance{
			Status:       model.StatusRunning,
			OutputValues: model.JSON(`{"package_version":"1.0.0"}`),
		}
		require.NoError(t, ValidateApplicable(inst, action))
	})
}

func TestResolveTaskTimeout(t *testing.T) {
	action := &componentpb.CustomAction{Name: "stop", TimeoutSeconds: 1800}

	assert.Equal(t, int32(1800), ResolveTaskTimeout(action, nil, DefaultStepTimeoutSlackSeconds))
	assert.Equal(t, int32(1800), ResolveTaskTimeout(action, map[string]any{}, DefaultStepTimeoutSlackSeconds))
	assert.Equal(t, int32(360), ResolveTaskTimeout(action, map[string]any{"timeout_seconds": float64(300)}, 60))
	assert.Equal(t, int32(1800), ResolveTaskTimeout(action, map[string]any{"timeout_seconds": 3000}, 60))

	noBase := &componentpb.CustomAction{Name: "stop", TimeoutSeconds: 0}
	assert.Equal(t, int32(180), ResolveTaskTimeout(noBase, map[string]any{"timeout_seconds": int64(120)}, 60))
	assert.Equal(t, int32(0), ResolveTaskTimeout(noBase, map[string]any{"timeout_seconds": 0}, 60))
}
