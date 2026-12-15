package configset

import (
	"context"
	"encoding/json"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	"github.com/Tencent/bk-env-governance/pkg/configsetref"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

const scanPageSize = 500

// referenceScanner 扫描同空间内引用配置集的组件实例。
type referenceScanner struct {
	instances componentstore.ComponentInstanceStore
	envs      environmentstore.EnvironmentStore
}

// scan 分页遍历空间内的组件，每个组件对同名配置集最多计数一次。
func (r *referenceScanner) scan(
	ctx context.Context, spaceID string, visit func(string, *model.ComponentInstance) error,
) error {
	if r.instances == nil {
		return nil
	}
	for page := 1; ; page++ {
		items, total, err := r.instances.ListBySpace(ctx, spaceID, &componentstore.ListOptions{
			Page: page, PageSize: scanPageSize, OrderBy: "id ASC",
		})
		if err != nil {
			return err
		}
		for _, inst := range items {
			if inst == nil {
				continue
			}
			for name := range referencedConfigSets(inst) {
				if err := visit(name, inst); err != nil {
					return err
				}
			}
		}
		if len(items) == 0 || int64(page*scanPageSize) >= total {
			return nil
		}
	}
}

// list 仅对目标配置集读取引用组件的环境名称。
func (r *referenceScanner) list(ctx context.Context, spaceID, name string) ([]*pb.ConfigSetReference, error) {
	envs := map[uint64]*model.Environment{}
	var refs []*pb.ConfigSetReference
	err := r.scan(ctx, spaceID, func(found string, inst *model.ComponentInstance) error {
		if found != name {
			return nil
		}
		ref, err := r.reference(ctx, inst, envs)
		if err != nil {
			return err
		}
		refs = append(refs, ref)
		return nil
	})
	return refs, err
}

// reference 生成组件引用方，环境名称按环境 ID 缓存查询。
func (r *referenceScanner) reference(
	ctx context.Context, inst *model.ComponentInstance, cache map[uint64]*model.Environment,
) (*pb.ConfigSetReference, error) {
	ref := &pb.ConfigSetReference{ComponentId: inst.ComponentID, ComponentName: inst.Name}
	if inst.EnvironmentID == nil || r.envs == nil {
		return ref, nil
	}
	env, ok := cache[*inst.EnvironmentID]
	if !ok {
		var err error
		env, err = r.envs.Get(ctx, *inst.EnvironmentID)
		if err != nil {
			return nil, err
		}
		cache[*inst.EnvironmentID] = env
	}
	if env != nil {
		ref.EnvironmentId, ref.EnvironmentName = env.EnvironmentID, env.Name
	}
	return ref, nil
}

// referencedConfigSets 返回组件实例引用的配置集名集合。
func referencedConfigSets(inst *model.ComponentInstance) map[string]struct{} {
	out := map[string]struct{}{}
	for _, ref := range inst.ConfigSetRefs {
		out[ref.ConfigSet] = struct{}{}
	}
	for _, raw := range []model.JSON{inst.InputConfig, inst.DesiredConfig} {
		for _, ref := range collectJSON(raw) {
			out[ref.ConfigSet] = struct{}{}
		}
	}
	return out
}

func collectJSON(raw model.JSON) []configsetref.Ref {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return configsetref.Collect(v)
}
