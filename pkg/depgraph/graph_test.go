// Package depgraph provides package functionality.
package depgraph

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGraph_AddNode(t *testing.T) {
	tests := []struct {
		name      string
		nodes     []*SimpleNode
		wantCount int
	}{
		{
			name:      "空图",
			nodes:     nil,
			wantCount: 0,
		},
		{
			name: "添加单个节点",
			nodes: []*SimpleNode{
				{ID: "a", Type: "mysql", Ref: "mysql"},
			},
			wantCount: 1,
		},
		{
			name: "添加多个节点",
			nodes: []*SimpleNode{
				{ID: "a", Type: "mysql", Ref: "mysql"},
				{ID: "b", Type: "redis", Ref: "redis"},
				{ID: "c", Type: "web", Ref: "web", Deps: []SimpleDependency{
					{ID: "a", Ref: "mysql", Required: true},
					{ID: "b", Ref: "redis", Required: false},
				}},
			},
			wantCount: 3,
		},
		{
			name: "重复添加同一节点会覆盖",
			nodes: []*SimpleNode{
				{ID: "a", Type: "mysql", Ref: "mysql"},
				{ID: "a", Type: "redis", Ref: "redis"}, // 覆盖
			},
			wantCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewGraph()
			for _, node := range tt.nodes {
				g.AddNode(node)
			}
			assert.Equal(t, tt.wantCount, g.NodeCount())
		})
	}
}

func TestGraph_RemoveNode(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "mysql", Ref: "mysql"})
	g.AddNode(&SimpleNode{ID: "b", Type: "redis", Ref: "redis"})
	g.AddNode(&SimpleNode{ID: "c", Type: "web", Ref: "web", Deps: []SimpleDependency{
		{ID: "a", Ref: "mysql", Required: true},
	}})

	assert.Equal(t, 3, g.NodeCount())

	// 移除节点 a
	g.RemoveNode("a")
	assert.Equal(t, 2, g.NodeCount())
	assert.Nil(t, g.GetNode("a"))

	// c 不再有依赖（因为 a 被移除了）
	deps := g.GetDependencyIDs("c")
	assert.NotContains(t, deps, "a")
}

func TestGraph_GetDependencies(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "mysql", Type: "mysql", Ref: "db"})
	g.AddNode(&SimpleNode{ID: "redis", Type: "redis", Ref: "cache"})
	g.AddNode(&SimpleNode{ID: "web", Type: "web", Ref: "app", Deps: []SimpleDependency{
		{ID: "mysql", Ref: "db", Required: true},
		{ID: "redis", Ref: "cache", Required: false},
	}})

	// web 依赖 mysql 和 redis
	deps := g.GetDependencies("web")
	assert.Len(t, deps, 2)

	depIDs := make([]string, len(deps))
	for i, d := range deps {
		depIDs[i] = d.GetID()
	}
	assert.Contains(t, depIDs, "mysql")
	assert.Contains(t, depIDs, "redis")
}

func TestGraph_GetDependents(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "mysql", Type: "mysql", Ref: "db"})
	g.AddNode(&SimpleNode{ID: "web", Type: "web", Ref: "app", Deps: []SimpleDependency{
		{ID: "mysql", Ref: "db", Required: true},
	}})
	g.AddNode(&SimpleNode{ID: "api", Type: "api", Ref: "api", Deps: []SimpleDependency{
		{ID: "mysql", Ref: "db", Required: true},
	}})

	// mysql 被 web 和 api 依赖
	dependents := g.GetDependents("mysql")
	assert.Len(t, dependents, 2)

	dependentIDs := make([]string, len(dependents))
	for i, d := range dependents {
		dependentIDs[i] = d.GetID()
	}
	assert.Contains(t, dependentIDs, "web")
	assert.Contains(t, dependentIDs, "api")
}

func TestGraph_GetNodeByRef(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "mysql-1", Type: "mysql", Ref: "db"})
	g.AddNode(&SimpleNode{ID: "redis-1", Type: "redis", Ref: "cache"})

	// 通过 ref 获取节点
	node := g.GetNodeByRef("db")
	assert.NotNil(t, node)
	assert.Equal(t, "mysql-1", node.GetID())

	// 不存在的 ref
	node = g.GetNodeByRef("nonexistent")
	assert.Nil(t, node)
}

func TestGraph_HasEdge(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a", Required: true},
	}})

	// b 依赖 a，所以 HasEdge(a, b) = true（a 被 b 依赖）
	assert.True(t, g.HasEdge("a", "b"))
	// a 不依赖 b
	assert.False(t, g.HasEdge("b", "a"))
}

func TestGraph_Clone(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a", Required: true},
	}})

	clone := g.Clone()

	// 验证克隆后的图与原图相同
	assert.Equal(t, g.NodeCount(), clone.NodeCount())
	assert.True(t, clone.HasNode("a"))
	assert.True(t, clone.HasNode("b"))
	assert.True(t, clone.HasEdge("a", "b"))

	// 修改原图不影响克隆
	g.RemoveNode("a")
	assert.False(t, g.HasNode("a"))
	assert.True(t, clone.HasNode("a"))
}
