package depgraph

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/templateengine"
)

func TestValidateEnvNumberingRefs(t *testing.T) {
	validConfig := map[string]any{
		"avatar_env": `export GAME_ENV_ID={{ .__env.number }}
export ENV_NUMBERS={{ join "," .__env.numbers }}
export SECOND_ENV_NUMBER={{ index .__env.numbers 1 }}`,
		"hooks": []any{
			map[string]any{
				"inputConfig": map[string]any{
					"env_id": "{{ .__env.number }}",
				},
			},
		},
	}

	// 环境已声明编号时校验通过
	require.NoError(t, ValidateEnvBuiltinRefs(validConfig, true, false))

	// 环境未声明编号时报错拦截
	err := ValidateEnvBuiltinRefs(validConfig, false, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "metadata.numbering.count")

	// 空间级公共组件禁止引用 .__env
	err = ValidateEnvBuiltinRefs(validConfig, true, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "空间级公共组件")

	// 非法子字段 .__env.num 或裸 .__env 拦截
	for _, badExpr := range []string{
		"{{ .__env.num }}",
		"{{ .__env }}",
		`{{ join "," .__env.list }}`,
		"{{ .__env.number.extra }}",
	} {
		err := ValidateEnvBuiltinRefs(map[string]any{"k": badExpr}, true, false)
		require.Error(t, err, "expression %s should be rejected", badExpr)
		assert.Contains(t, err.Error(), "不支持的环境内置字段")
	}

	// 不包含 .__env 引用时无论是否声明均放行
	require.NoError(t, ValidateEnvBuiltinRefs(map[string]any{"host": "{{ .mysql.host }}"}, false, true))

	// 保留名称校验
	require.Error(t, RejectReservedEnvKey("__env"))
	require.NoError(t, RejectReservedEnvKey("mysql", "env_var"))
}

func TestValidateEnvMetadataRefs(t *testing.T) {
	metadataConfig := map[string]any{
		"env_id":           "{{ .__env.id }}",
		"env_name":         "{{ .__env.name }}",
		"env_display_name": "{{ .__env.display_name }}",
		"creator":          "{{ .__env.created_by }}",
		"space_id":         "{{ .__env.space_id }}",
		"bcs_project":      "{{ .__env.bcs_project_code }}",
	}

	// 普通环境（未声明 numbering）引用基础元数据应直接通过
	require.NoError(t, ValidateEnvBuiltinRefs(metadataConfig, false, false))
	require.NoError(t, ValidateEnvBuiltinRefs(metadataConfig, true, false))

	// 空间级公共组件禁止引用基础元数据
	err := ValidateEnvBuiltinRefs(metadataConfig, false, true)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "空间级公共组件")

	// 混合引用基础元数据与编号字段：未声明 numbering 仍应被拦截
	mixedConfig := map[string]any{
		"env_name": "{{ .__env.name }}",
		"env_num":  "{{ .__env.number }}",
	}
	err = ValidateEnvBuiltinRefs(mixedConfig, false, false)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "metadata.numbering.count")
	require.NoError(t, ValidateEnvBuiltinRefs(mixedConfig, true, false))

	// 确认 Report 准确区分 UsedMetadata 与 UsedNumbering
	metaReport, err := ExtractEnvBuiltinRefs(metadataConfig)
	require.NoError(t, err)
	assert.True(t, metaReport.Used)
	assert.True(t, metaReport.UsedMetadata)
	assert.False(t, metaReport.UsedNumbering)

	mixedReport, err := ExtractEnvBuiltinRefs(mixedConfig)
	require.NoError(t, err)
	assert.True(t, mixedReport.Used)
	assert.True(t, mixedReport.UsedMetadata)
	assert.True(t, mixedReport.UsedNumbering)
}

func TestBuildAndNormalizeEnvContextRenderData_PreservesMetadataAndIntegers(t *testing.T) {
	env := &model.Environment{
		EnvironmentID:  "env-meta-001",
		SpaceID:        "space-qz",
		Name:           "qz-demo-single-001",
		DisplayName:    "轻舟 demo 通用单服 001",
		BcsProjectCode: "bcs-proj-01",
		AuditFields: model.AuditFields{
			CreatedBy: "sheenwang",
		},
	}
	binding := &model.EnvironmentNumberBinding{
		EnvironmentID: env.EnvironmentID,
		SpaceID:       env.SpaceID,
		RangeID:       "nrange-1",
		FirstNumber:   1000000,
		Count:         2,
	}

	raw := map[string]any{
		ReservedEnvNamespace: BuildEnvContextRenderData(env, binding),
	}
	encoded, err := json.Marshal(raw)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(encoded, &decoded))

	NormalizeEnvRenderData(decoded)
	require.True(t, HasValidEnvMetadataRenderData(decoded))
	require.True(t, HasValidEnvRenderData(decoded))

	engine := templateengine.New()
	rendered, err := engine.RenderWithMissingKeyError(
		`id={{ .__env.id }}|name={{ .__env.name }}|display={{ .__env.display_name }}|creator={{ .__env.created_by }}|space={{ .__env.space_id }}|bcs={{ .__env.bcs_project_code }}|num={{ .__env.number }}|nums={{ join "," .__env.numbers }}`,
		decoded,
	)
	require.NoError(t, err)
	assert.Equal(
		t,
		"id=env-meta-001|name=qz-demo-single-001|display=轻舟 demo 通用单服 001|creator=sheenwang|space=space-qz|bcs=bcs-proj-01|num=1000000|nums=1000000,1000001",
		rendered,
	)

	// 仅包含基础元数据（普通环境）时，ValidateEnvRenderDataForConfig 放行元数据、拦截编号
	plainData := map[string]any{
		ReservedEnvNamespace: BuildEnvContextRenderData(env, nil),
	}
	NormalizeEnvRenderData(plainData)
	require.True(t, HasValidEnvMetadataRenderData(plainData))
	require.False(t, HasValidEnvRenderData(plainData))
	require.NoError(t, ValidateEnvRenderDataForConfig(map[string]any{"k": "{{ .__env.name }}-{{ .__env.created_by }}"}, plainData))
	err = ValidateEnvRenderDataForConfig(map[string]any{"k": "{{ .__env.number }}"}, plainData)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "缺少有效的环境编号绑定")
}

func TestNormalizeEnvRenderData_PreventsScientificNotation(t *testing.T) {
	binding := &model.EnvironmentNumberBinding{
		EnvironmentID: "env-big",
		SpaceID:       "space-1",
		RangeID:       "nrange-1",
		FirstNumber:   1000000,
		Count:         3,
	}
	raw := map[string]any{
		ReservedEnvNamespace: BuildEnvContextRenderData(nil, binding),
	}

	// 模拟 FastFlow JSON 序列化与反序列化（数字会变成 float64）
	encoded, err := json.Marshal(raw)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(encoded, &decoded))

	NormalizeEnvRenderData(decoded)
	require.True(t, HasValidEnvRenderData(decoded))

	engine := templateengine.New()
	rendered, err := engine.RenderWithMissingKeyError(
		`GAME_ENV_ID={{ .__env.number }}|NUMS={{ join "," .__env.numbers }}|SECOND={{ index .__env.numbers 1 }}`,
		decoded,
	)
	require.NoError(t, err)
	assert.Equal(t, "GAME_ENV_ID=1000000|NUMS=1000000,1000001,1000002|SECOND=1000001", rendered)

	// 测试 32 位最大整数边界 2147483647
	maxBinding := &model.EnvironmentNumberBinding{
		FirstNumber: model.MaxEnvironmentNumber - 1,
		Count:       2,
	}
	rawMax := map[string]any{ReservedEnvNamespace: BuildEnvContextRenderData(nil, maxBinding)}
	encodedMax, err := json.Marshal(rawMax)
	require.NoError(t, err)
	var decodedMax map[string]any
	require.NoError(t, json.Unmarshal(encodedMax, &decodedMax))
	NormalizeEnvRenderData(decodedMax)
	renderedMax, err := engine.RenderWithMissingKeyError(`{{ join "," .__env.numbers }}`, decodedMax)
	require.NoError(t, err)
	assert.Equal(t, "2147483646,2147483647", renderedMax)
}
