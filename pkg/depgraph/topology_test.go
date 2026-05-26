// Package depgraph provides package functionality.
package depgraph

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTopologySorter_Sort_LinearDependency(t *testing.T) {
	// 线性依赖：c -> b -> a（c 依赖 b，b 依赖 a）
	// 部署顺序应该是：a, b, c
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})
	g.AddNode(&SimpleNode{ID: "c", Type: "t3", Ref: "c", Deps: []SimpleDependency{
		{ID: "b", Ref: "b"},
	}})

	sorter := NewTopologySorter()
	order, levels, err := sorter.Sort(g)

	assert.NoError(t, err)
	assert.Len(t, order, 3)

	// a 应该在 b 之前，b 应该在 c 之前
	aIdx, bIdx, cIdx := -1, -1, -1
	for i, id := range order {
		switch id {
		case "a":
			aIdx = i
		case "b":
			bIdx = i
		case "c":
			cIdx = i
		}
	}
	assert.True(t, aIdx < bIdx, "a 应该在 b 之前")
	assert.True(t, bIdx < cIdx, "b 应该在 c 之前")

	// 验证层级
	assert.Len(t, levels, 3)
}

func TestTopologySorter_Sort_ParallelDependencies(t *testing.T) {
	// d 同时依赖 b 和 c，b 和 c 都依赖 a
	// 部署顺序：a -> (b, c) -> d
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})
	g.AddNode(&SimpleNode{ID: "c", Type: "t3", Ref: "c", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})
	g.AddNode(&SimpleNode{ID: "d", Type: "t4", Ref: "d", Deps: []SimpleDependency{
		{ID: "b", Ref: "b"},
		{ID: "c", Ref: "c"},
	}})

	sorter := NewTopologySorter()
	order, levels, err := sorter.Sort(g)

	assert.NoError(t, err)
	assert.Len(t, order, 4)

	// a 应该在 b 和 c 之前，b 和 c 应该在 d 之前
	aIdx, bIdx, cIdx, dIdx := -1, -1, -1, -1
	for i, id := range order {
		switch id {
		case "a":
			aIdx = i
		case "b":
			bIdx = i
		case "c":
			cIdx = i
		case "d":
			dIdx = i
		}
	}
	assert.True(t, aIdx < bIdx, "a 应该在 b 之前")
	assert.True(t, aIdx < cIdx, "a 应该在 c 之前")
	assert.True(t, bIdx < dIdx, "b 应该在 d 之前")
	assert.True(t, cIdx < dIdx, "c 应该在 d 之前")

	// 验证层级
	assert.Len(t, levels, 3)
	// 第一层是 a
	assert.Contains(t, levels[0].Nodes, "a")
	// 第二层是 b 和 c（可并行）
	assert.Len(t, levels[1].Nodes, 2)
	assert.Contains(t, levels[1].Nodes, "b")
	assert.Contains(t, levels[1].Nodes, "c")
	// 第三层是 d
	assert.Contains(t, levels[2].Nodes, "d")
}

func TestTopologySorter_Sort_CyclicDependency(t *testing.T) {
	// 循环依赖：a -> b -> a
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a", Deps: []SimpleDependency{
		{ID: "b", Ref: "b"},
	}})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})

	sorter := NewTopologySorter()
	_, _, err := sorter.Sort(g)

	assert.Error(t, err)
	assert.Equal(t, ErrCyclicDependency, err)
}

func TestTopologySorter_Sort_EmptyGraph(t *testing.T) {
	g := NewGraph()

	sorter := NewTopologySorter()
	order, levels, err := sorter.Sort(g)

	assert.NoError(t, err)
	assert.Empty(t, order)
	assert.Empty(t, levels)
}

func TestTopologySorter_Sort_SingleNode(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})

	sorter := NewTopologySorter()
	order, levels, err := sorter.Sort(g)

	assert.NoError(t, err)
	assert.Equal(t, []string{"a"}, order)
	assert.Len(t, levels, 1)
	assert.Equal(t, []string{"a"}, levels[0].Nodes)
}

func TestTopologySorter_ReverseSort(t *testing.T) {
	// 线性依赖：c -> b -> a
	// 正向部署顺序：a, b, c
	// 逆向删除顺序：c, b, a
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})
	g.AddNode(&SimpleNode{ID: "c", Type: "t3", Ref: "c", Deps: []SimpleDependency{
		{ID: "b", Ref: "b"},
	}})

	sorter := NewTopologySorter()
	order, _, err := sorter.ReverseSort(g)

	assert.NoError(t, err)
	assert.Len(t, order, 3)

	// c 应该在 b 之前，b 应该在 a 之前
	aIdx, bIdx, cIdx := -1, -1, -1
	for i, id := range order {
		switch id {
		case "a":
			aIdx = i
		case "b":
			bIdx = i
		case "c":
			cIdx = i
		}
	}
	assert.True(t, cIdx < bIdx, "c 应该在 b 之前（逆序）")
	assert.True(t, bIdx < aIdx, "b 应该在 a 之前（逆序）")
}

func TestTopologySorter_SubgraphSort(t *testing.T) {
	// 完整图：d -> c -> b -> a, e -> a
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})
	g.AddNode(&SimpleNode{ID: "c", Type: "t3", Ref: "c", Deps: []SimpleDependency{
		{ID: "b", Ref: "b"},
	}})
	g.AddNode(&SimpleNode{ID: "d", Type: "t4", Ref: "d", Deps: []SimpleDependency{
		{ID: "c", Ref: "c"},
	}})
	g.AddNode(&SimpleNode{ID: "e", Type: "t5", Ref: "e", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})

	sorter := NewTopologySorter()

	// 只排序 c 及其依赖（应该包含 a, b, c）
	order, _, err := sorter.SubgraphSort(g, []string{"c"}, true)

	assert.NoError(t, err)
	assert.Len(t, order, 3)
	assert.Contains(t, order, "a")
	assert.Contains(t, order, "b")
	assert.Contains(t, order, "c")
	assert.NotContains(t, order, "d") // d 不在子图中
	assert.NotContains(t, order, "e") // e 不在子图中
}

func TestTopologySorter_GetDeployOrder(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})

	sorter := NewTopologySorter()
	order, _, err := sorter.GetDeployOrder(g)

	assert.NoError(t, err)
	// 部署顺序：a 先于 b
	assert.Equal(t, "a", order[0])
	assert.Equal(t, "b", order[1])
}

func TestTopologySorter_GetDeleteOrder(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})

	sorter := NewTopologySorter()
	order, _, err := sorter.GetDeleteOrder(g)

	assert.NoError(t, err)
	// 删除顺序：b 先于 a（先删除依赖方）
	assert.Equal(t, "b", order[0])
	assert.Equal(t, "a", order[1])
}
