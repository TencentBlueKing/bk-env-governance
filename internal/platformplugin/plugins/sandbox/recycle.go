package sandbox

import (
	"context"

	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/auth"
)

func deliveryMode(config map[string]any) string {
	if value, _ := config["sandbox_operation"].(string); value != "" {
		return value
	}
	if output, ok := config["output_values"].(map[string]any); ok {
		value, _ := output["sandbox_operation"].(string)
		return value
	}
	return ""
}

// startRecycle 切换实例到回收模式；只清理交付流程记录过 IP 的资产。
func (p *sandboxPlugin) startRecycle(
	ctx context.Context, c *clients, obj *unstructured.Unstructured, operator string,
) error {
	state, err := loadDelivery(obj)
	if err != nil {
		return err
	}
	if state.Mode != modeRecycle {
		state.Mode, state.Stage = modeRecycle, stageRemovingAsset
		if state.IP == "" {
			state.Stage = stageDeletingCR
		}
	}
	state.ExpandingDisks = false
	state.RestartFromPodUID = ""
	if operator != "" {
		state.Operator = operator
	}
	state.StartedAt = p.now()
	return saveDelivery(ctx, c, obj, state)
}

func (p *sandboxPlugin) advanceRecycle(
	ctx context.Context, c *clients, t *target, obj *unstructured.Unstructured, state *deliveryState,
) error {
	if p.now().Sub(state.StartedAt) > pluginconfig.SandboxDeliveryTimeout {
		return types.ErrValidation(modeRecycle, "回收超时，保留现场，请重新部署续跑")
	}
	ctx = auth.WithUserInfo(ctx, auth.UserInfo{Username: state.Operator})
	switch state.Stage {
	case stageRemovingAsset, stageWaitingBKCCRemoval:
		changed, err := p.advanceAssetRemoval(ctx, state, stageDeletingCR)
		if err != nil || !changed {
			return err
		}
	case stageDeletingCR:
		if hasFinalizer(obj, finalizerRootReset) {
			// 重置中途删除组件：恢复原磁盘回收策略后释放平台 finalizer。
			// 不在同一轮直接删除：控制器须先观测到恢复后的策略，否则会按 Retain 处理而遗留磁盘。
			return releaseResetHold(ctx, c, obj, state)
		}
		if state.ResetRetention != "" && !specObserved(obj) {
			return nil
		}
		// 先将静态 IP 回收策略改回 Immediate，确保 Pod 退出时 ipamd 同步释放 IP；
		// 删除 CR 后再兜底清理可能残留的 VpcIPClaim（如 Pod 已不存在的场景），防止子网 IP 泄漏。
		if err := p.setIPClaimDeletePolicy(ctx, c, t.Namespace, obj.GetName(), ipClaimPolicyImmediate); err != nil {
			return types.ErrInternal(err)
		}
		if err := deleteInstance(ctx, c, t, obj.GetName()); err != nil {
			return err
		}
		if err := p.deleteIPClaim(ctx, c, t.Namespace, obj.GetName()); err != nil {
			return types.ErrInternal(err)
		}
		return nil
	default:
		return types.ErrValidation(modeRecycle, "未知回收阶段")
	}
	return saveDelivery(ctx, c, obj, *state)
}

// advanceAssetRemoval 推进「注销内部 CMDB 资产 → 等待 BKCC 清空」，完成后切换到 next 阶段。
// 返回 true 表示阶段已变化需要保存；外部写入均先回查，重复执行不会重复操作。
func (p *sandboxPlugin) advanceAssetRemoval(ctx context.Context, state *deliveryState, next string) (bool, error) {
	switch state.Stage {
	case stageRemovingAsset:
		container, err := p.cmdb.QueryContainer(ctx, state.AssetID)
		if err != nil {
			return false, err
		}
		if container != nil {
			if len(container.IPs) > 0 {
				// 解绑后由下一次轮询回查，确认无绑定再删除资产。
				for _, ip := range container.IPs {
					if err := p.cmdb.UnbindIPv4(ctx, ip, state.AssetID, state.Operator); err != nil {
						return false, err
					}
				}
				return false, nil
			}
			if err := p.cmdb.DeleteContainer(ctx, container.ServerID, state.AssetID, state.Operator); err != nil {
				return false, err
			}
		}
		state.Stage = stageWaitingBKCCRemoval
	case stageWaitingBKCCRemoval:
		hosts, err := p.cc.ListHostsByIP(ctx, state.IP)
		if err != nil {
			return false, err
		}
		if len(hosts) > 0 {
			return false, nil
		}
		state.Stage = next
	}
	return true, nil
}

func (p *sandboxPlugin) runDelete(ctx context.Context, c *clients, t *target) (any, error) {
	items, err := listComponentInstances(ctx, c, t)
	if err != nil {
		return nil, err
	}
	for i := range items {
		state, err := loadDelivery(&items[i])
		if err != nil {
			return nil, err
		}
		// 输出中残留的 delete 标记不能让普通查询误删正在使用的实例。
		if state.Mode != modeRecycle {
			return nil, types.ErrValidation(modeRecycle, "未启动回收的实例不能通过查询删除")
		}
		if err := p.advanceRecycle(ctx, c, t, &items[i], &state); err != nil {
			return failedOperation(modeDelete, err, items), nil
		}
	}
	remaining, err := listComponentInstances(ctx, c, t)
	if err != nil {
		return nil, err
	}
	if len(remaining) > 0 {
		return deletingResponse(remaining), nil
	}
	if err := cleanupPackageVolumes(ctx, c, t, nil); err != nil {
		return nil, err
	}
	clean, err := packageVolumesClean(ctx, c, t, nil)
	if err != nil {
		return nil, err
	}
	if !clean {
		return deletingResponse(nil), nil
	}
	if err := deleteNamespaceIfIdle(ctx, c, t); err != nil {
		p.logger.Warn("沙箱组件已回收，命名空间回收失败", zap.String("namespace", t.Namespace), zap.Error(err))
	}
	return deletedResponse(), nil
}
