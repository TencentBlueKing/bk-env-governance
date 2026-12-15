package task

import (
	"encoding/json"

	"github.com/Tencent/bk-env-governance/internal/envdag"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// augmentDerivedDependencies 按 envdag 的组件级依赖图（显式依赖与配置引用合并）补全实例在内存中的 Dependencies，
// 使执行顺序与渲染上下文覆盖仅通过引用表达的依赖。仅修改本次解析用的内存副本，不落库；
// 待删除实例不参与，删除顺序仍按显式依赖反向编排。依赖图成环时返回错误，不生成会相互等待的步骤。
func augmentDerivedDependencies(source []*model.ComponentInstance) ([]*model.ComponentInstance, error) {
	return mergeDerivedDependencies(source, true)
}

func mergeDerivedDependencies(
	source []*model.ComponentInstance, validateGraph bool,
) ([]*model.ComponentInstance, error) {
	instances := make([]*model.ComponentInstance, len(source))
	for i, inst := range source {
		if inst != nil {
			copied := *inst
			instances[i] = &copied
		}
	}
	graph := envdag.FromInstances(instances)
	if validateGraph {
		if err := graph.Validate(); err != nil {
			return nil, err
		}
	}
	byName := make(map[string]*model.ComponentInstance, len(instances))
	for _, inst := range instances {
		if inst != nil {
			byName[componentNamespace(inst)] = inst
		}
	}
	for _, inst := range instances {
		if inst == nil || inst.IsPendingRemove() {
			continue
		}
		upstreams := graph.Upstreams(componentNamespace(inst))
		if len(upstreams) == 0 {
			continue
		}
		deps, err := inst.GetDependencies()
		if err != nil {
			continue
		}
		existing := make(map[string]struct{}, len(deps))
		for _, d := range deps {
			existing[d.ComponentID] = struct{}{}
		}
		changed := false
		for _, name := range upstreams {
			up := byName[name]
			if up == nil {
				continue
			}
			if _, ok := existing[up.ComponentID]; ok {
				continue
			}
			deps = append(deps, model.ComponentDependency{
				ComponentID: up.ComponentID, ComponentRef: name, IsRequired: true,
			})
			existing[up.ComponentID] = struct{}{}
			changed = true
		}
		if !changed {
			continue
		}
		if data, err := json.Marshal(deps); err == nil {
			inst.Dependencies = data
		}
	}
	return instances, nil
}
