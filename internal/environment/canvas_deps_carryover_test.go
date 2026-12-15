// Package environment provides package functionality.
package environment

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestMarshalCanvasDependencies_保留外部依赖(t *testing.T) {
	t.Parallel()

	existingDeps := []model.ComponentDependency{
		{ComponentID: "cmp-b", ComponentRef: "mysql", IsRequired: true},
		{ComponentID: "cmp-shared-clb", ComponentRef: "shared_clb", IsRequired: true},
		{ComponentID: "", ComponentRef: "external_ref", IsRequired: false},
	}
	raw, err := json.Marshal(existingDeps)
	require.NoError(t, err)

	// 画布只保留 A→B（cmp-b），外部依赖没有画布节点。
	refToID := map[string]string{"mysql": "cmp-b", "app": "cmp-a"}
	spec := &pb.CanvasComponentSpec{
		Dependencies: []*pb.CanvasDependency{
			{ComponentId: "cmp-b", ComponentRef: "mysql", IsRequired: true},
		},
	}

	merged, err := marshalCanvasDependencies(spec, raw, refToID)
	require.NoError(t, err)
	var deps []model.ComponentDependency
	require.NoError(t, json.Unmarshal(merged, &deps))
	require.Len(t, deps, 3, "外部依赖应被完整保留，环境内依赖只保留画布声明")
	require.Equal(t, "cmp-b", deps[0].ComponentID)
	require.Equal(t, "cmp-shared-clb", deps[1].ComponentID)
	require.Equal(t, "external_ref", deps[2].ComponentRef)
}

func TestMarshalCanvasDependencies_删除环境内连线不误保留(t *testing.T) {
	t.Parallel()

	raw, err := json.Marshal([]model.ComponentDependency{
		{ComponentID: "cmp-b", ComponentRef: "mysql", IsRequired: true},
		{ComponentID: "cmp-shared-clb", ComponentRef: "shared_clb", IsRequired: true},
	})
	require.NoError(t, err)
	refToID := map[string]string{"mysql": "cmp-b", "app": "cmp-a"}

	// 用户删掉 A→B 后 payload 不带任何依赖，外部依赖仍保留。
	merged, err := marshalCanvasDependencies(&pb.CanvasComponentSpec{}, raw, refToID)
	require.NoError(t, err)
	var deps []model.ComponentDependency
	require.NoError(t, json.Unmarshal(merged, &deps))
	require.Len(t, deps, 1)
	require.Equal(t, "cmp-shared-clb", deps[0].ComponentID)
}

func TestComputeCanvasDiff_未回传外部依赖且无其他改动判为Unchanged(t *testing.T) {
	t.Parallel()

	rawDeps, err := json.Marshal([]model.ComponentDependency{
		{ComponentID: "cmp-db", ComponentRef: "mysql", IsRequired: true},
		{ComponentID: "cmp-shared-clb", ComponentRef: "shared_clb", IsRequired: true},
	})
	require.NoError(t, err)

	existing := []*model.ComponentInstance{
		{ComponentID: "cmp-db", Name: "mysql"},
		{ComponentID: "cmp-app", Name: "app", Dependencies: rawDeps},
	}
	specs := []*pb.CanvasComponentSpec{
		{ComponentId: "cmp-db", Name: "mysql"},
		{
			ComponentId: "cmp-app",
			Name:        "app",
			// 仅提交画布内的 A→B 依赖，不包含环境外公共组件依赖
			Dependencies: []*pb.CanvasDependency{
				{ComponentId: "cmp-db", ComponentRef: "mysql", IsRequired: true},
			},
		},
	}

	diff := computeCanvasDiff(existing, specs)
	require.Empty(t, diff.Creates)
	require.Empty(t, diff.Updates, "仅省略画布外依赖时不应误判为 Update")
	require.Empty(t, diff.Deletes)
	require.Len(t, diff.Unchanged, 2)
}

func TestCanvas依赖空值与损坏数据(t *testing.T) {
	t.Parallel()

	spec := &pb.CanvasComponentSpec{}
	refToID := map[string]string{"app": "cmp-app"}
	inst := &model.ComponentInstance{Dependencies: model.JSON(`[]`)}
	require.True(t, dependenciesEqualWithCarryOver(inst, spec, refToID))
	data, err := marshalCanvasDependencies(spec, inst.Dependencies, refToID)
	require.NoError(t, err)
	require.Nil(t, data, "无依赖时落库存 NULL，不写入 JSON null 或 []")

	inst.Dependencies = model.JSON(`not-json`)
	require.False(t, dependenciesEqualWithCarryOver(inst, spec, refToID))
	_, err = marshalCanvasDependencies(spec, inst.Dependencies, refToID)
	require.Error(t, err)
}
