// Package depgraph provides package functionality.
package depgraph

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCycleDetector_DetectAll_NoCycle(t *testing.T) {
	g := NewGraph()
	// 线性依赖：c -> b -> a（c 依赖 b，b 依赖 a）
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a", Required: true},
	}})
	g.AddNode(&SimpleNode{ID: "c", Type: "t3", Ref: "c", Deps: []SimpleDependency{
		{ID: "b", Ref: "b", Required: true},
	}})

	detector := NewCycleDetector()
	cycles := detector.DetectAll(g)

	assert.Empty(t, cycles)
}

func TestCycleDetector_DetectAll_SimpleCycle(t *testing.T) {
	g := NewGraph()
	// 循环依赖：a -> b -> c -> a
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a", Deps: []SimpleDependency{
		{ID: "c", Ref: "c", Required: true},
	}})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a", Required: true},
	}})
	g.AddNode(&SimpleNode{ID: "c", Type: "t3", Ref: "c", Deps: []SimpleDependency{
		{ID: "b", Ref: "b", Required: true},
	}})

	detector := NewCycleDetector()
	cycles := detector.DetectAll(g)

	assert.NotEmpty(t, cycles)
}

func TestCycleDetector_DetectAll_SelfLoop(t *testing.T) {
	g := NewGraph()
	// 自循环：a -> a
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a", Deps: []SimpleDependency{
		{ID: "a", Ref: "a", Required: true},
	}})

	detector := NewCycleDetector()
	cycles := detector.DetectAll(g)

	assert.NotEmpty(t, cycles)
}

func TestCycleDetector_WouldCreateCycle_NoCycle(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a", Required: true},
	}})

	detector := NewCycleDetector()

	// 添加 c -> b 不会产生循环
	hasCycle, cycle := detector.WouldCreateCycle(g, "b", "c")
	assert.False(t, hasCycle)
	assert.Nil(t, cycle)
}

func TestCycleDetector_WouldCreateCycle_CreatesCycle(t *testing.T) {
	g := NewGraph()
	// 现有关系：b -> a（b 依赖 a）
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a", Required: true},
	}})

	detector := NewCycleDetector()

	// 如果添加 a -> b（a 依赖 b），会形成循环
	// 因为 a 依赖 b，而 b 已经依赖 a
	hasCycle, cycle := detector.WouldCreateCycle(g, "b", "a")
	assert.True(t, hasCycle)
	assert.NotNil(t, cycle)
}

func TestCycleDetector_WouldCreateCycle_SelfLoop(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})

	detector := NewCycleDetector()

	// 自循环：a -> a
	hasCycle, cycle := detector.WouldCreateCycle(g, "a", "a")
	assert.True(t, hasCycle)
	assert.NotNil(t, cycle)
}

func TestCycleDetector_ValidateDAG(t *testing.T) {
	tests := []struct {
		name     string
		setupFn  func() *Graph
		wantPass bool
	}{
		{
			name: "空图是 DAG",
			setupFn: func() *Graph {
				return NewGraph()
			},
			wantPass: true,
		},
		{
			name: "线性依赖是 DAG",
			setupFn: func() *Graph {
				g := NewGraph()
				g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
				g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
					{ID: "a", Ref: "a"},
				}})
				g.AddNode(&SimpleNode{ID: "c", Type: "t3", Ref: "c", Deps: []SimpleDependency{
					{ID: "b", Ref: "b"},
				}})
				return g
			},
			wantPass: true,
		},
		{
			name: "有循环不是 DAG",
			setupFn: func() *Graph {
				g := NewGraph()
				g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a", Deps: []SimpleDependency{
					{ID: "b", Ref: "b"},
				}})
				g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
					{ID: "a", Ref: "a"},
				}})
				return g
			},
			wantPass: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			detector := NewCycleDetector()
			result := detector.ValidateDAG(tt.setupFn())
			assert.Equal(t, tt.wantPass, result.IsValid)
		})
	}
}

func TestCycleDetector_ValidateNodeAddition(t *testing.T) {
	g := NewGraph()
	// 现有关系：b -> a（b 依赖 a）
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a", Required: true},
	}})

	detector := NewCycleDetector()

	// 添加 c，c 依赖 b，不会产生循环
	newNode := &SimpleNode{
		ID:   "c",
		Type: "t3",
		Ref:  "c",
		Deps: []SimpleDependency{
			{ID: "b", Ref: "b", Required: true},
		},
	}
	result := detector.ValidateNodeAddition(g, newNode)
	assert.True(t, result.IsValid)

	// 添加 d，d 依赖 a，同时 a 依赖 d，会产生循环
	// 需要先将 a 改为依赖 d
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a", Deps: []SimpleDependency{
		{ID: "d", Ref: "d", Required: true},
	}})
	newNode2 := &SimpleNode{
		ID:   "d",
		Type: "t4",
		Ref:  "d",
		Deps: []SimpleDependency{
			{ID: "a", Ref: "a", Required: true},
		},
	}
	result = detector.ValidateNodeAddition(g, newNode2)
	assert.False(t, result.IsValid)
}
