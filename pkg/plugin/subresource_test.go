package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestPlatformContextFromConfig_Absent_ReturnsNil(t *testing.T) {
	pc, err := PlatformContextFromConfig(map[string]any{"name": "clb"})
	require.NoError(t, err)
	assert.Nil(t, pc)

	pc, err = PlatformContextFromConfig(nil)
	require.NoError(t, err)
	assert.Nil(t, pc)
}

func TestPlatformContextFromConfig_ParsesSubPlan(t *testing.T) {
	config := map[string]any{
		ConfigKeyPlatform: map[string]any{
			"base_op": "none",
			"sub_plan": []any{
				map[string]any{
					"op": "create", "sub_type": "rs", "slot_key": "tg1/ins-a:8080",
					"parent_type": "target_group", "parent_key": "tg1", "policy_key": "HTTP-80/default",
					"spec": map[string]any{"weight": float64(10)},
				},
			},
		},
	}

	pc, err := PlatformContextFromConfig(config)
	require.NoError(t, err)
	require.NotNil(t, pc)
	assert.Equal(t, BaseOpNone, pc.BaseOp)
	require.Len(t, pc.SubPlan, 1)
	op := pc.SubPlan[0]
	assert.Equal(t, SubOpCreate, op.Op)
	assert.Equal(t, "target_group", op.ParentType)
	assert.Equal(t, "tg1", op.ParentKey)
	assert.Equal(t, float64(10), op.Spec["weight"])
}

func TestPlatformContextFromConfig_InvalidShape_ReturnsError(t *testing.T) {
	_, err := PlatformContextFromConfig(map[string]any{ConfigKeyPlatform: "oops"})
	require.Error(t, err)
}

func TestTakeSubResults_RemovesKeyAndParses(t *testing.T) {
	output, err := structpb.NewStruct(map[string]any{
		"lb_id": "lb-1",
		OutputKeySubResults: []any{
			map[string]any{
				"sub_type": "rs", "slot_key": "tg1/ins-a:8080", "op": "create", "state": "done",
				"observed": map[string]any{"rs_id": "rs-1"},
			},
			map[string]any{"sub_type": "rs", "slot_key": "tg1/ins-b:8080", "op": "create", "state": "failed", "error": "quota"},
		},
	})
	require.NoError(t, err)

	results, reported, err := TakeSubResults(output)
	require.NoError(t, err)
	assert.True(t, reported)
	require.Len(t, results, 2)
	assert.Equal(t, SubStateDone, results[0].State)
	assert.Equal(t, "rs-1", results[0].Observed["rs_id"])
	assert.Equal(t, "quota", results[1].Error)

	_, stillThere := output.GetFields()[OutputKeySubResults]
	assert.False(t, stillThere, "_sub_results 不应保留在输出中")
	assert.Equal(t, "lb-1", output.GetFields()["lb_id"].GetStringValue())
}

func TestTakeSubResults_AbsentOrNilOutput(t *testing.T) {
	results, reported, err := TakeSubResults(nil)
	require.NoError(t, err)
	assert.False(t, reported)
	assert.Nil(t, results)

	output, _ := structpb.NewStruct(map[string]any{"lb_id": "lb-1"})
	results, reported, err = TakeSubResults(output)
	require.NoError(t, err)
	assert.False(t, reported)
	assert.Nil(t, results)
}

func TestTakeSubResults_InvalidShape_ReturnsError(t *testing.T) {
	output, _ := structpb.NewStruct(map[string]any{OutputKeySubResults: "oops"})
	_, reported, err := TakeSubResults(output)
	require.Error(t, err)
	assert.True(t, reported)
}
