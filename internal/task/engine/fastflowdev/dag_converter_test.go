// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"testing"

	"github.com/shiningrush/fastflow/pkg/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/task/engine"
)

func TestToFastflowDAG_Nil(t *testing.T) {
	_, err := toFastflowDAG(nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nil")
}

func TestToFastflowDAG_MissingID(t *testing.T) {
	_, err := toFastflowDAG(&engine.WorkflowDAG{Name: "n", Tasks: []engine.WorkflowTaskDef{{Name: "a"}}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "id")
}

func TestToFastflowDAG_MissingTaskName(t *testing.T) {
	_, err := toFastflowDAG(&engine.WorkflowDAG{
		ID: "wf1",
		Tasks: []engine.WorkflowTaskDef{
			{Name: "", DependOn: []string{}},
		},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "task name")
}

func TestToFastflowDAG_DefaultActionName(t *testing.T) {
	d, err := toFastflowDAG(&engine.WorkflowDAG{
		ID:   "wf1",
		Name: "wf",
		Tasks: []engine.WorkflowTaskDef{
			{Name: "step1", DependOn: []string{"root"}, Params: map[string]any{"k": 1}},
		},
	})
	require.NoError(t, err)
	require.Len(t, d.Tasks, 1)
	assert.Equal(t, "step1", d.Tasks[0].ID)
	assert.Equal(t, "ComponentInstance", d.Tasks[0].ActionName)
	assert.Equal(t, []string{"root"}, d.Tasks[0].DependOn)
}

func TestToFastflowDAG_CustomActionName(t *testing.T) {
	d, err := toFastflowDAG(&engine.WorkflowDAG{
		ID: "wf1",
		Tasks: []engine.WorkflowTaskDef{
			{Name: "s1", ActionName: "CustomAction"},
		},
	})
	require.NoError(t, err)
	assert.Equal(t, "CustomAction", d.Tasks[0].ActionName)
}

func TestToFastflowDAG_WithTimeout_ShouldSetFastflowTaskTimeout(t *testing.T) {
	// 测试场景：WorkflowTaskDef 中的超时时间必须映射到 FastFlow entity.Task.TimeoutSecs
	// 前置条件：WorkflowTaskDef.TimeoutSecs 设置为 600 秒
	// 输入数据：单个 DAG 任务
	// 预期结果：转换后的 FastFlow 任务 TimeoutSecs 等于 600
	d, err := toFastflowDAG(&engine.WorkflowDAG{
		ID: "wf-timeout",
		Tasks: []engine.WorkflowTaskDef{
			{Name: "cluster", TimeoutSecs: 600},
		},
	})
	require.NoError(t, err)
	require.Len(t, d.Tasks, 1)
	assert.Equal(t, 600, d.Tasks[0].TimeoutSecs)
}

func TestDecodeSpecVars_EmptyAndNull(t *testing.T) {
	out, err := decodeSpecVars(nil)
	require.NoError(t, err)
	assert.Nil(t, out)

	out, err = decodeSpecVars([]byte("null"))
	require.NoError(t, err)
	assert.Nil(t, out)
}

func TestDecodeSpecVars_JSON(t *testing.T) {
	out, err := decodeSpecVars([]byte(`{"workflow_id":"w1","n":42}`))
	require.NoError(t, err)
	assert.Equal(t, "w1", out["workflow_id"])
	assert.Equal(t, "42", out["n"])
}

func TestDecodeSpecVars_InvalidJSON(t *testing.T) {
	_, err := decodeSpecVars([]byte(`{`))
	require.Error(t, err)
}

func TestMapDagVars_Empty(t *testing.T) {
	m := mapDagVars(nil)
	assert.Empty(t, m)
}

func TestMapDagVars_RoundTrip(t *testing.T) {
	vars := entity.DagInstanceVars{
		"a": {Value: "x"},
		"b": {Value: "3"},
	}
	m := mapDagVars(vars)
	assert.Equal(t, "x", m["a"])
	assert.Equal(t, "3", m["b"])
}
