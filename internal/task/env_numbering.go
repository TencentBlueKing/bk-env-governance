package task

import (
	"context"
	"encoding/json"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type resolvedEnvNumbering struct {
	env     *model.Environment
	binding *model.EnvironmentNumberBinding
}

// resolveEnvNumberingForInstance 查询组件所属的环境信息与活跃编号绑定，并在单次任务构建内按环境主键缓存。
func (s *Service) resolveEnvNumberingForInstance(
	ctx context.Context,
	inst *model.ComponentInstance,
	cache map[uint64]*resolvedEnvNumbering,
) (*resolvedEnvNumbering, error) {
	if inst == nil || inst.EnvironmentID == nil {
		return nil, nil
	}
	envDBID := *inst.EnvironmentID
	if cached, ok := cache[envDBID]; ok {
		return cached, nil
	}

	resolved := &resolvedEnvNumbering{}
	if s.envStore != nil {
		env, err := s.envStore.Get(ctx, envDBID)
		if err != nil {
			return nil, fmt.Errorf("查询组件 %s 所属环境失败: %w", inst.ComponentID, err)
		}
		resolved.env = env
		if env != nil && s.numberingStore != nil {
			binding, err := s.numberingStore.GetBindingByEnvironmentID(ctx, env.EnvironmentID)
			if err != nil {
				return nil, fmt.Errorf("查询环境 %s 编号绑定失败: %w", env.EnvironmentID, err)
			}
			resolved.binding = binding
		}
	}
	cache[envDBID] = resolved
	return resolved, nil
}

// attachAndValidateEnvNumbering 校验组件配置（含已展开 ConfigSet）与生命周期 Hook 中的 .__env 引用，
// 并向 renderData 注入只读的 __env 上下文（包含环境基础元数据，以及已完成绑定的编号）。
func (s *Service) attachAndValidateEnvNumbering(
	ctx context.Context,
	inst *model.ComponentInstance,
	config map[string]any,
	renderData map[string]any,
	cache map[uint64]*resolvedEnvNumbering,
) (map[string]any, error) {
	resolved, err := s.resolveEnvNumberingForInstance(ctx, inst, cache)
	if err != nil {
		return nil, err
	}

	// 检查组件主配置和生命周期 Hook 配置中的 .__env 引用
	cfgReport, err := depgraph.ExtractEnvBuiltinRefs(config)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] 模板语法错误: %v", inst.Name, err)
	}
	hookPayload := collectInstanceHookConfigs(inst)
	hookReport, err := depgraph.ExtractEnvBuiltinRefs(hookPayload)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "组件 [%s] Hook 模板语法错误: %v", inst.Name, err)
	}

	invalidPaths := append(append([]string(nil), cfgReport.InvalidPaths...), hookReport.InvalidPaths...)
	if len(invalidPaths) > 0 {
		return nil, status.Errorf(
			codes.InvalidArgument,
			"组件 [%s] 引用了不支持的环境内置字段 %v",
			inst.Name,
			invalidPaths,
		)
	}

	usesEnv := cfgReport.Used || hookReport.Used
	usesEnvMetadata := cfgReport.UsedMetadata || hookReport.UsedMetadata
	usesEnvNumbering := cfgReport.UsedNumbering || hookReport.UsedNumbering
	if usesEnv {
		if inst.IsSpaceScoped() {
			return nil, status.Errorf(
				codes.FailedPrecondition,
				"空间级公共组件 [%s] 不支持引用 .__env 环境内置变量",
				inst.Name,
			)
		}
		if usesEnvNumbering && (resolved == nil || resolved.binding == nil) {
			return nil, status.Errorf(
				codes.FailedPrecondition,
				"组件 [%s] 引用了 .__env.number(s)，但所属环境尚未完成首次发布编号绑定，请先执行环境发布",
				inst.Name,
			)
		}
		if usesEnvMetadata && (resolved == nil || resolved.env == nil) {
			return nil, status.Errorf(
				codes.FailedPrecondition,
				"组件 [%s] 引用了 .__env 环境元数据，但未能加载所属环境信息",
				inst.Name,
			)
		}
	}

	// 即使未显式引用，只要存在所属环境信息或编号绑定也一并注入只读 __env 上下文，
	// 供动态发布步骤或后续 Hook 稳定读取。
	if resolved != nil && (resolved.env != nil || resolved.binding != nil) {
		if envData := depgraph.BuildEnvContextRenderData(resolved.env, resolved.binding); len(envData) > 0 {
			if renderData == nil {
				renderData = make(map[string]any, 1)
			}
			renderData[depgraph.ReservedEnvNamespace] = envData
		}
	}
	return renderData, nil
}

func collectInstanceHookConfigs(inst *model.ComponentInstance) []any {
	if inst == nil {
		return nil
	}
	var payloads []any
	for _, raw := range []model.JSON{inst.DesiredConfig, inst.InputConfig} {
		if len(raw) == 0 {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			continue
		}
		if hooks, ok := m["hooks"]; ok && hooks != nil {
			payloads = append(payloads, hooks)
		}
	}
	return payloads
}

// preserveEnvNumberingInFrozenRenderData 将宿主步骤 render_data 中的只读 __env 上下文保留到
// afterDelete Hook 的冻结快照中，确保环境销毁后的清理 Hook 仍能读取原编号。
func preserveEnvNumberingInFrozenRenderData(frozen map[string]any, hostSpecParams map[string]any) map[string]any {
	if hostSpecParams == nil {
		return frozen
	}
	hostRD, ok := hostSpecParams["render_data"].(map[string]any)
	if !ok {
		return frozen
	}
	envVal, exists := hostRD[depgraph.ReservedEnvNamespace]
	if !exists || envVal == nil {
		return frozen
	}
	if frozen == nil {
		frozen = make(map[string]any, 1)
	}
	frozen[depgraph.ReservedEnvNamespace] = envVal
	return frozen
}
