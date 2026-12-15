package action

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestComponentInstanceAction_RunBefore_RenderEnvNumbering_ExactIntegersAndGuards(t *testing.T) {
	act := NewComponentInstanceAction(nil, nil)

	// 模拟 FastFlow JSON 反序列化后的 float64 render_data（含 >= 1000000 的大整数）
	rawRenderData := map[string]any{
		depgraph.ReservedEnvNamespace: depgraph.BuildEnvContextRenderData(nil, &model.EnvironmentNumberBinding{
			FirstNumber: 1000000,
			Count:       4,
		}),
	}
	encoded, err := json.Marshal(rawRenderData)
	require.NoError(t, err)
	var decodedRenderData map[string]any
	require.NoError(t, json.Unmarshal(encoded, &decodedRenderData))

	// 1. 无依赖根组件正常渲染 .__env.number / join .__env.numbers / index .__env.numbers，
	// 且 ShareData 中即使出现恶意 __env 键也不能覆盖真实编号。
	execCtx := createMockExecuteContext(t, "wf-1", "step-1")
	require.NoError(t, execCtx.ShareData().Set(context.Background(), depgraph.ReservedEnvNamespace, `{"number":999,"numbers":[999]}`))

	params := &ComponentInstanceParams{
		ComponentID:        "cmp-1",
		ComponentRef:       "game_app",
		Action:             ActionCreate,
		RenderDependencies: []string{depgraph.ReservedEnvNamespace},
		Config: map[string]any{
			"avatar_env": `export GAME_ENV_ID={{ .__env.number }}
export ENV_NUMBERS={{ join "," .__env.numbers }}
export SECOND={{ index .__env.numbers 1 }}`,
		},
		RenderData: decodedRenderData,
	}

	require.NoError(t, act.RunBefore(execCtx, params))
	assert.Equal(
		t,
		"export GAME_ENV_ID=1000000\nexport ENV_NUMBERS=1000000,1000001,1000002,1000003\nexport SECOND=1000001",
		params.Config["avatar_env"],
	)

	// 2. 缺少 __env 绑定时，Create 与 Delete 路径均必须 fail-fast 报错，不允许下发未渲染模板
	for _, actionName := range []string{ActionCreate, ActionDelete} {
		missingParams := &ComponentInstanceParams{
			ComponentID:  "cmp-missing",
			ComponentRef: "game_app",
			Action:       actionName,
			Config: map[string]any{
				"env_id": "{{ .__env.number }}",
			},
		}
		err := act.RunBefore(createMockExecuteContext(t, "wf-2", "step-2"), missingParams)
		require.Error(t, err, "action=%s should fail fast when __env binding is missing", actionName)
		assert.Contains(t, err.Error(), "缺少有效的环境编号绑定")
	}

	// 3. Delete 路径下若引用了非法子字段（如 .__env.num），同样不允许吞错回退原值
	badDeleteParams := &ComponentInstanceParams{
		ComponentID:  "cmp-bad-del",
		ComponentRef: "game_app",
		Action:       ActionDelete,
		Config: map[string]any{
			"env_id": "{{ .__env.num }}",
		},
		RenderData: decodedRenderData,
	}
	err = act.RunBefore(createMockExecuteContext(t, "wf-3", "step-3"), badDeleteParams)
	require.Error(t, err)
}

func TestComponentInstanceAction_RunBefore_RenderEnvMetadataAndGuards(t *testing.T) {
	act := NewComponentInstanceAction(nil, nil)

	plainEnv := &model.Environment{
		EnvironmentID:  "env-plain-01",
		SpaceID:        "space-qz",
		Name:           "qz-demo-single-001",
		DisplayName:    "轻舟 demo 通用单服 001",
		BcsProjectCode: "bcs-qz",
		AuditFields: model.AuditFields{
			CreatedBy: "sheenwang",
		},
	}
	rawRenderData := map[string]any{
		depgraph.ReservedEnvNamespace: depgraph.BuildEnvContextRenderData(plainEnv, nil),
	}
	encoded, err := json.Marshal(rawRenderData)
	require.NoError(t, err)
	var decodedRenderData map[string]any
	require.NoError(t, json.Unmarshal(encoded, &decodedRenderData))

	// 1. 普通环境（无 numbering）仅带环境基础元数据即可正常渲染全部 .__env 元数据字段
	params := &ComponentInstanceParams{
		ComponentID:  "cmp-meta",
		ComponentRef: "demo_app",
		Action:       ActionCreate,
		Config: map[string]any{
			"summary": "{{ .__env.id }}|{{ .__env.name }}|{{ .__env.display_name }}|{{ .__env.created_by }}|{{ .__env.space_id }}|{{ .__env.bcs_project_code }}",
		},
		RenderData: decodedRenderData,
	}
	require.NoError(t, act.RunBefore(createMockExecuteContext(t, "wf-meta-1", "step-1"), params))
	assert.Equal(
		t,
		"env-plain-01|qz-demo-single-001|轻舟 demo 通用单服 001|sheenwang|space-qz|bcs-qz",
		params.Config["summary"],
	)

	// 2. 缺少环境元数据时，Create 与 Delete 路径均必须 fail-fast 报错
	for _, actionName := range []string{ActionCreate, ActionDelete} {
		missingMetaParams := &ComponentInstanceParams{
			ComponentID:  "cmp-meta-missing",
			ComponentRef: "demo_app",
			Action:       actionName,
			Config: map[string]any{
				"env_name": "{{ .__env.name }}",
			},
		}
		err := act.RunBefore(createMockExecuteContext(t, "wf-meta-2", "step-2"), missingMetaParams)
		require.Error(t, err, "action=%s should fail fast when __env metadata is missing", actionName)
		assert.Contains(t, err.Error(), "缺少有效的环境元数据")
	}
}
