package configsetref

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const startRef = `{"content":"{{ configSetFile \"game/start.sh\" }}"}`

func TestInstanceExpander(t *testing.T) {
	src := newSource()
	ctx := context.Background()
	insts := []*model.ComponentInstance{
		nil,
		{ComponentID: "plain", SpaceID: "sp", DesiredConfig: model.JSON(`{"a":"b"}`)},
		{
			ComponentID: "app", SpaceID: "sp", Name: "app",
			DesiredConfig: model.JSON(startRef), InputConfig: model.JSON(startRef),
			ConfigSetRefs: model.ConfigSetRefs{{ConfigSet: "game", Version: 1, File: "start.sh"}},
		},
		{ComponentID: "app2", SpaceID: "sp", DesiredConfig: model.JSON(startRef)},
	}
	out, refs, err := ExpandInstances(ctx, src, insts)
	require.NoError(t, err)
	assert.Nil(t, out[0])
	assert.Same(t, insts[1], out[1], "无引用实例原样返回")
	assert.JSONEq(t, `{"content":"echo v2"}`, string(out[2].DesiredConfig))
	assert.JSONEq(t, `{"content":"echo v1"}`, string(out[2].InputConfig), "生效配置按 configset_refs 展开")
	assert.JSONEq(t, startRef, string(insts[2].DesiredConfig), "不修改入参")
	assert.Equal(t, 2, refs["app"][0].Version)
	assert.Equal(t, 2, refs["app2"][0].Version)
	assert.Equal(t, 2, src.calls, "最新版本与 v1 各读取一次，批次内复用")
	assert.True(t, InstanceHasRefs(insts[2]))
	assert.False(t, InstanceHasRefs(insts[1]))
	assert.False(t, InstanceHasRefs(nil))

	bad := []*model.ComponentInstance{{ComponentID: "x", SpaceID: "sp", Name: "bad",
		DesiredConfig: model.JSON(`{"c":"{{ configSetFile \"nope/a\" }}"}`)}}
	_, _, err = ExpandInstances(ctx, src, bad)
	require.Error(t, err)
	assert.True(t, IsError(err))
	assert.Contains(t, err.Error(), "组件 [bad] 草稿配置")

	badInput := []*model.ComponentInstance{{ComponentID: "x", SpaceID: "sp", Name: "bad",
		InputConfig: model.JSON(startRef), ConfigSetRefs: model.ConfigSetRefs{{ConfigSet: "game", Version: 7}}}}
	_, _, err = ExpandInstances(ctx, src, badInput)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "生效配置")

	e, err := NewInstanceExpander(src).ExpandInstance(ctx, nil)
	require.NoError(t, err)
	assert.Nil(t, e.Instance)
}

func TestPreserveRefs(t *testing.T) {
	original := map[string]any{
		"content": `{{ configSetFile "game/a" }}`,
		"list":    []any{`{{ configSetFile "game/b" }}`, "x"},
		"nested":  map[string]any{"k": "v"},
		"short":   []any{"a"},
	}
	written := map[string]any{
		"content": "expanded",
		"list":    []any{"expanded-b", "y"},
		"nested":  map[string]any{"k": "v2", "n": 1},
		"short":   []any{"a", "b"},
		"new":     "z",
	}
	got := PreserveRefs(original, written).(map[string]any)
	assert.Equal(t, `{{ configSetFile "game/a" }}`, got["content"])
	assert.Equal(t, []any{`{{ configSetFile "game/b" }}`, "y"}, got["list"])
	assert.Equal(t, map[string]any{"k": "v2", "n": 1}, got["nested"])
	assert.Equal(t, []any{"a", "b"}, got["short"])
	assert.Equal(t, "z", got["new"])
	assert.Equal(t, "w", PreserveRefs(map[string]any{}, "w"))
}
