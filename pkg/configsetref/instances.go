package configsetref

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// InstanceExpander 为一批同空间组件实例展开引用：草稿配置取最新版本（创建 / 更新），
// 生效配置按实例记录的 configset_refs 取版本（删除），未记录时取最新版本。
// 同一批次内各实例的最新版本一致（首次读取后缓存）。非并发安全。
type InstanceExpander struct {
	src   Source
	cache map[string]map[string]*model.ConfigSetVersion // spaceID -> key -> version
}

// NewInstanceExpander 创建实例展开器；src 为 nil 时遇到引用返回错误，无引用的实例原样返回。
func NewInstanceExpander(src Source) *InstanceExpander {
	return &InstanceExpander{src: src, cache: map[string]map[string]*model.ConfigSetVersion{}}
}

// Expander 返回指定空间、指定固定版本的展开器，与本批次共享缓存。
func (x *InstanceExpander) Expander(spaceID string, pins model.ConfigSetRefs) *Expander {
	cache := x.cache[spaceID]
	if cache == nil {
		cache = map[string]*model.ConfigSetVersion{}
		x.cache[spaceID] = cache
	}
	return newExpander(x.src, spaceID, pins, cache)
}

// Expanded 实例展开结果。
type Expanded struct {
	// Instance 浅拷贝，DesiredConfig / InputConfig 已展开；没有引用时为原实例的拷贝
	Instance *model.ComponentInstance
	// DesiredRefs 草稿配置本次使用的文件版本（发布成功后写入 configset_refs）
	DesiredRefs model.ConfigSetRefs
	// InputRefs 生效配置本次使用的文件版本
	InputRefs model.ConfigSetRefs
}

// ExpandInstance 展开单个实例的草稿与生效配置，不修改入参。
func (x *InstanceExpander) ExpandInstance(ctx context.Context, inst *model.ComponentInstance) (*Expanded, error) {
	if inst == nil {
		return &Expanded{}, nil
	}
	copied := *inst
	out := &Expanded{Instance: &copied}
	// 删除只依赖生效快照，草稿可能已引用失效的文件。
	draft := inst.DesiredConfig
	if inst.IsPendingRemove() {
		draft = nil
	}
	desired, refs, err := x.Expander(inst.SpaceID, nil).ExpandJSON(ctx, draft)
	if err != nil {
		return nil, wrapInstanceError(inst, "草稿配置", err)
	}
	copied.DesiredConfig, out.DesiredRefs = desired, refs
	input, refs, err := x.Expander(inst.SpaceID, inst.ConfigSetRefs).ExpandJSON(ctx, inst.InputConfig)
	if err != nil {
		return nil, wrapInstanceError(inst, "生效配置", err)
	}
	copied.InputConfig, out.InputRefs = input, refs
	return out, nil
}

// ExpandInstances 展开一批实例，返回顺序与入参一致的展开副本（nil 元素保留为 nil）与
// 按组件 ID 索引的草稿配置文件版本。
func (x *InstanceExpander) ExpandInstances(
	ctx context.Context, instances []*model.ComponentInstance,
) ([]*model.ComponentInstance, map[string]model.ConfigSetRefs, error) {
	out := make([]*model.ComponentInstance, len(instances))
	refs := make(map[string]model.ConfigSetRefs)
	for i, inst := range instances {
		if inst == nil {
			continue
		}
		if !instanceHasRefs(inst) {
			out[i] = inst
			continue
		}
		expanded, err := x.ExpandInstance(ctx, inst)
		if err != nil {
			return nil, nil, err
		}
		out[i] = expanded.Instance
		if len(expanded.DesiredRefs) > 0 {
			refs[inst.ComponentID] = expanded.DesiredRefs
		}
	}
	return out, refs, nil
}

// ExpandInstances 便捷函数：以独立批次展开一组实例。
func ExpandInstances(
	ctx context.Context, src Source, instances []*model.ComponentInstance,
) ([]*model.ComponentInstance, map[string]model.ConfigSetRefs, error) {
	return NewInstanceExpander(src).ExpandInstances(ctx, instances)
}

// InstanceHasRefs 判断实例的草稿或生效配置是否含有需展开的引用。
func InstanceHasRefs(inst *model.ComponentInstance) bool {
	return inst != nil && instanceHasRefs(inst)
}

func instanceHasRefs(inst *model.ComponentInstance) bool {
	return jsonHasRefs(inst.DesiredConfig) || jsonHasRefs(inst.InputConfig)
}

func jsonHasRefs(raw model.JSON) bool {
	if len(raw) == 0 || !mentionPattern.Match(raw) {
		return false
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		return false
	}
	return HasRefs(config)
}

func wrapInstanceError(inst *model.ComponentInstance, which string, err error) error {
	if IsError(err) {
		return newError("组件 [%s] %s展开配置集引用失败：%v", inst.Name, which, err)
	}
	return fmt.Errorf("组件 [%s] %s展开配置集引用失败：%w", inst.Name, which, err)
}

// PreserveRefs 合并插件配置回写时保留原始引用：原始值为引用表达式的字段不被正文覆盖，
// 对象与等长数组逐项递归，其余取回写值。
func PreserveRefs(original, written any) any {
	switch o := original.(type) {
	case string:
		if _, ok, err := Parse(o); err == nil && ok {
			return o
		}
	case map[string]any:
		w, ok := written.(map[string]any)
		if !ok {
			break
		}
		out := make(map[string]any, len(w))
		for k, v := range w {
			if prev, exists := o[k]; exists {
				out[k] = PreserveRefs(prev, v)
			} else {
				out[k] = v
			}
		}
		return out
	case []any:
		w, ok := written.([]any)
		if !ok || len(w) != len(o) {
			break
		}
		out := make([]any, len(w))
		for i := range w {
			out[i] = PreserveRefs(o[i], w[i])
		}
		return out
	}
	return written
}
