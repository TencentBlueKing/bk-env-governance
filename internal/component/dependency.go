package component

// dependency.go 提供组件依赖边的集合运算辅助：提取目标组件 ID、对比新旧依赖的增删。

import (
	"github.com/samber/lo"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// componentIDs 提取依赖边指向的目标组件 ID 列表。
func componentIDs(deps []model.ComponentDependency) []string {
	return lo.Map(deps, func(d model.ComponentDependency, _ int) string { return d.ComponentID })
}

// diffComponentDependencies 按 ComponentID 对比新旧依赖，返回新增 / 移除的目标组件 ID。
// lo.Difference(old, new) 返回 (仅存在于 old = removedIDs, 仅存在于 new = addedIDs)。
func diffComponentDependencies(
	oldDeps, newDeps []model.ComponentDependency,
) (addedIDs, removedIDs []string) {
	removedIDs, addedIDs = lo.Difference(componentIDs(oldDeps), componentIDs(newDeps))
	return addedIDs, removedIDs
}
