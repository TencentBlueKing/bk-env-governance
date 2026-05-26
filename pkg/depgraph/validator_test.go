// Package depgraph provides package functionality.
package depgraph

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidator_Validate_AllPass(t *testing.T) {
	// 构建依赖图
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "mysql-1", Type: "mysql", Ref: "mysql"})
	g.AddNode(&SimpleNode{ID: "redis-1", Type: "redis", Ref: "redis"})

	// 新节点
	newNode := &SimpleNode{
		ID:   "web-1",
		Type: "web",
		Ref:  "web",
		Deps: []SimpleDependency{
			{ID: "mysql-1", Ref: "mysql", Required: true},
			{ID: "redis-1", Ref: "redis", Required: false},
		},
	}

	input := &ValidateInput{
		Node: newNode,
		InputConfig: map[string]any{
			"db_host":    "{{ .mysql.host }}",
			"cache_host": "{{ .redis.host }}",
		},
	}

	validator := NewValidator()
	result := validator.Validate(g, input)

	assert.True(t, result.IsValid)
	assert.Empty(t, result.Errors)
}

func TestValidator_Validate_CyclicDependency(t *testing.T) {
	// 构建依赖图：b -> a（b 依赖 a）
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a", Required: true},
	}})

	// 新节点 a 依赖 b，会形成循环
	newNode := &SimpleNode{
		ID:   "a",
		Type: "t1",
		Ref:  "a",
		Deps: []SimpleDependency{
			{ID: "b", Ref: "b", Required: true},
		},
	}

	input := &ValidateInput{
		Node: newNode,
	}

	validator := NewValidator()
	result := validator.Validate(g, input)

	assert.False(t, result.IsValid)
	hasError := false
	for _, err := range result.Errors {
		if err.Code == ErrCodeCyclicDependency {
			hasError = true
			break
		}
	}
	assert.True(t, hasError, "应该检测到循环依赖")
}

func TestValidator_Validate_MissingReference(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "mysql-1", Type: "mysql", Ref: "mysql"})

	// 新节点只声明依赖 mysql，但配置中引用了 redis
	newNode := &SimpleNode{
		ID:   "web-1",
		Type: "web",
		Ref:  "web",
		Deps: []SimpleDependency{
			{ID: "mysql-1", Ref: "mysql", Required: true},
		},
	}

	input := &ValidateInput{
		Node: newNode,
		InputConfig: map[string]any{
			"db_host":    "{{ .mysql.host }}",
			"cache_host": "{{ .redis.host }}", // redis 未声明为依赖
		},
	}

	validator := NewValidator()
	result := validator.Validate(g, input)

	assert.False(t, result.IsValid)
	hasError := false
	for _, err := range result.Errors {
		if err.Code == ErrCodeRefNodeNotFound {
			hasError = true
			assert.Contains(t, err.MissingRefs, "redis")
			break
		}
	}
	assert.True(t, hasError, "应该检测到引用未声明错误")
}

func TestValidator_Validate_RequiredDepNotFound(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "mysql-1", Type: "mysql", Ref: "mysql"})

	// 新节点声明依赖一个不存在的节点
	newNode := &SimpleNode{
		ID:   "web-1",
		Type: "web",
		Ref:  "web",
		Deps: []SimpleDependency{
			{ID: "mysql-1", Ref: "mysql", Required: true},
			{ID: "nonexistent", Ref: "xxx", Required: true}, // 不存在
		},
	}

	input := &ValidateInput{
		Node: newNode,
	}

	validator := NewValidator()
	result := validator.Validate(g, input)

	assert.False(t, result.IsValid)
	hasError := false
	for _, err := range result.Errors {
		if err.Code == ErrCodeRequiredDepNotFound {
			hasError = true
			break
		}
	}
	assert.True(t, hasError, "应该检测到必需依赖不存在错误")
}

func TestValidator_Validate_NoTypeConstraints(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "mongo-1", Type: "mongodb", Ref: "mongo"})

	// 没有类型约束时，任何类型都允许
	newNode := &SimpleNode{
		ID:   "web-1",
		Type: "web",
		Ref:  "web",
		Deps: []SimpleDependency{
			{ID: "mongo-1", Ref: "mongo", Required: true},
		},
	}

	input := &ValidateInput{
		Node: newNode,
	}

	validator := NewValidator()
	result := validator.Validate(g, input)

	assert.True(t, result.IsValid)
}

func TestValidator_ValidateComponentDeletion(t *testing.T) {
	g := NewGraph()
	g.AddNode(&SimpleNode{ID: "mysql-1", Type: "mysql", Ref: "mysql"})
	g.AddNode(&SimpleNode{ID: "web-1", Type: "web", Ref: "web", Deps: []SimpleDependency{
		{ID: "mysql-1", Ref: "mysql", Required: true},
	}})

	validator := NewValidator()

	// 尝试删除被依赖的节点
	result := validator.ValidateComponentDeletion(g, "mysql-1", false)
	assert.False(t, result.IsValid)
	assert.Len(t, result.Errors, 1)
	assert.Equal(t, ErrCodeHasDependents, result.Errors[0].Code)

	// 强制删除
	result = validator.ValidateComponentDeletion(g, "mysql-1", true)
	assert.True(t, result.IsValid)

	// 删除无依赖的节点
	result = validator.ValidateComponentDeletion(g, "web-1", false)
	assert.True(t, result.IsValid)
}

func TestValidator_ValidateGraphDAG(t *testing.T) {
	validator := NewValidator()

	// 无循环的图
	g1 := NewGraph()
	g1.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a"})
	g1.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})
	result := validator.ValidateGraphDAG(g1)
	assert.True(t, result.IsValid)

	// 有循环的图
	g2 := NewGraph()
	g2.AddNode(&SimpleNode{ID: "a", Type: "t1", Ref: "a", Deps: []SimpleDependency{
		{ID: "b", Ref: "b"},
	}})
	g2.AddNode(&SimpleNode{ID: "b", Type: "t2", Ref: "b", Deps: []SimpleDependency{
		{ID: "a", Ref: "a"},
	}})
	result = validator.ValidateGraphDAG(g2)
	assert.False(t, result.IsValid)
}
