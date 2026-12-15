// Package envdag 构建环境组件级执行 DAG：每个组件实例一个节点，边统一为「上游组件 → 下游组件」，
// 来源为显式依赖（Dependencies）、基础配置与策略中的 {{ .<组件名>.<字段> }} 引用以及应用的 carrier.name。
// 保存校验、发布预览、发布与任务编排均以本包的图为准。子资源不作为节点；Hook 配置中的引用不参与推导。
package envdag

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/application"
	"github.com/Tencent/bk-env-governance/internal/subresource"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// Node 是一个组件节点：Dependencies 为显式依赖的上游组件名，Config 为用于推导引用的有效配置（含 policies）。
type Node struct {
	Name         string
	Dependencies []string
	Config       map[string]any
}

// Graph 是组件级依赖图。
type Graph struct {
	names     []string
	upstreams map[string][]string
}

// CycleError 表示组件间依赖成环。
type CycleError struct {
	Path []string
}

func (e *CycleError) Error() string {
	return "组件之间存在循环依赖，无法确定发布顺序：" + strings.Join(e.Path, " → ") + "，请删除其中一条依赖或引用"
}

// Build 合并显式依赖与配置引用构建依赖边。不在节点集合中的组件被忽略；配置引用自身不产生边，
// 显式依赖自身视为成环。
func Build(nodes []Node) *Graph {
	g := &Graph{upstreams: make(map[string][]string, len(nodes))}
	exists := make(map[string]struct{}, len(nodes))
	for _, n := range nodes {
		if _, dup := exists[n.Name]; dup || n.Name == "" {
			continue
		}
		exists[n.Name] = struct{}{}
		g.names = append(g.names, n.Name)
	}
	for _, n := range nodes {
		if _, ok := exists[n.Name]; !ok {
			continue
		}
		seen := map[string]struct{}{}
		add := func(up string) {
			if _, ok := exists[up]; !ok {
				return
			}
			if _, dup := seen[up]; dup {
				return
			}
			seen[up] = struct{}{}
			g.upstreams[n.Name] = append(g.upstreams[n.Name], up)
		}
		for _, dep := range n.Dependencies {
			add(dep)
		}
		for _, ref := range referencedComponents(n.Config) {
			if ref != n.Name {
				add(ref)
			}
		}
	}
	return g
}

// FromInstances 以组件实例的显式依赖与有效配置（草稿优先）构建依赖图；待删除实例不参与。
// 校验待保存的草稿时，调用方以内存中的实例替换列表中的同一实例后再调用。
func FromInstances(instances []*model.ComponentInstance) *Graph {
	nameByID := make(map[string]string, len(instances))
	for _, inst := range instances {
		if inst != nil {
			nameByID[inst.ComponentID] = inst.Name
		}
	}
	nodes := make([]Node, 0, len(instances))
	for _, inst := range instances {
		if inst == nil || inst.IsPendingRemove() {
			continue
		}
		config, _ := subresource.DecodeConfig(inst.GetEffectiveConfig())
		nodes = append(nodes, Node{Name: inst.Name, Dependencies: dependencyNames(inst, nameByID), Config: config})
	}
	return Build(nodes)
}

// dependencyNames 把显式依赖解析为组件名：按组件 ID 匹配，匹配不到时使用 ComponentRef。
func dependencyNames(inst *model.ComponentInstance, nameByID map[string]string) []string {
	deps, err := inst.GetDependencies()
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(deps))
	for _, dep := range deps {
		if name := nameByID[dep.ComponentID]; name != "" {
			names = append(names, name)
		} else if dep.ComponentRef != "" {
			names = append(names, dep.ComponentRef)
		}
	}
	return names
}

func referencedComponents(config map[string]any) []string {
	refs := subresource.ReferencedComponents(withoutHooks(config))
	if carrier, err := application.CarrierOf(config); err == nil && carrier.Name != "" {
		refs = append([]string{carrier.Name}, refs...)
	}
	return refs
}

func withoutHooks(config map[string]any) map[string]any {
	if _, ok := config["hooks"]; !ok {
		return config
	}
	out := make(map[string]any, len(config))
	for k, v := range config {
		if k != "hooks" {
			out[k] = v
		}
	}
	return out
}

// Upstreams 返回节点直接依赖的上游组件名（按引用出现顺序）。
func (g *Graph) Upstreams(name string) []string {
	return g.upstreams[name]
}

// Names 返回全部节点名（按输入顺序）。
func (g *Graph) Names() []string {
	return g.names
}

// FindCycle 检测环路，返回环上的组件序列（首尾相同）；无环返回 nil。
func (g *Graph) FindCycle() []string {
	const (
		unvisited = iota
		visiting
		done
	)
	state := make(map[string]int, len(g.names))
	var stack []string
	var cycle []string
	var visit func(string) bool
	visit = func(name string) bool {
		state[name] = visiting
		stack = append(stack, name)
		for _, up := range g.upstreams[name] {
			switch state[up] {
			case visiting:
				start := 0
				for i, s := range stack {
					if s == up {
						start = i
						break
					}
				}
				// 栈中是「引用方 → 被引用方」方向，反转为执行方向「被引用组件 → 引用方」
				path := append([]string(nil), stack[start:]...)
				for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
					path[i], path[j] = path[j], path[i]
				}
				cycle = append(path, path[0])
				return true
			case unvisited:
				if visit(up) {
					return true
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[name] = done
		return false
	}
	for _, name := range g.names {
		if state[name] == unvisited && visit(name) {
			return cycle
		}
	}
	return nil
}

// Validate 检测环路，成环时返回 *CycleError。
func (g *Graph) Validate() error {
	if cycle := g.FindCycle(); cycle != nil {
		return &CycleError{Path: cycle}
	}
	return nil
}

// Levels 按拓扑顺序分层：同层组件互不依赖，可并行执行；成环时返回 *CycleError。
func (g *Graph) Levels() ([][]string, error) {
	if err := g.Validate(); err != nil {
		return nil, err
	}
	indegree := make(map[string]int, len(g.names))
	downstream := make(map[string][]string, len(g.names))
	for _, name := range g.names {
		indegree[name] += 0
		for _, up := range g.upstreams[name] {
			indegree[name]++
			downstream[up] = append(downstream[up], name)
		}
	}
	var levels [][]string
	var current []string
	for _, name := range g.names {
		if indegree[name] == 0 {
			current = append(current, name)
		}
	}
	for len(current) > 0 {
		sort.Strings(current)
		levels = append(levels, current)
		var next []string
		for _, name := range current {
			for _, d := range downstream[name] {
				indegree[d]--
				if indegree[d] == 0 {
					next = append(next, d)
				}
			}
		}
		current = next
	}
	return levels, nil
}

// String 便于日志输出。
func (g *Graph) String() string {
	var b strings.Builder
	for _, name := range g.names {
		fmt.Fprintf(&b, "%s <- %v\n", name, g.upstreams[name])
	}
	return b.String()
}

// HasUpstreams 判断实例是否声明了显式依赖或在有效配置中引用了其他组件（含 carrier.name）；
// 没有上游的节点不可能处于环中。
func HasUpstreams(inst *model.ComponentInstance) bool {
	if deps, err := inst.GetDependencies(); err == nil && len(deps) > 0 {
		return true
	}
	config, _ := subresource.DecodeConfig(inst.GetEffectiveConfig())
	return len(referencedComponents(config)) > 0
}
