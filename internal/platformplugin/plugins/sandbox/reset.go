package sandbox

import (
	"context"
	"fmt"
	"slices"
	"time"

	"go.uber.org/zap"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/auth"
)

// 重置根盘（image_update_policy: reset）
//
// 控制器只在根盘 PVC 为空时把容器镜像复制进根盘，因此镜像变化后须删除实例与根盘 PVC 再同名重建。
// 每台实例按以下阶段推进，进度保存在 CR 的交付注解中：
//
//  1. RemovingAsset / WaitingBKCCRemoval：沿用回收流程注销旧 IP 的 CMDB 资产（重建后 IP 通常会变化）；
//  2. DeletingInstance：加平台 finalizer 并把 spec.retention.pvc 改为 Retain 后删除 CR，
//     控制器停止实例并摘除 PVC 的 ownerReference，CR 因平台 finalizer 以 Terminating 状态保留；
//  3. DeletingRootDisk：确认数据盘 PVC 完好后删除根盘 PVC，删除完成后移除 finalizer 并以新镜像同名重建，
//     新实例复用数据盘 PVC、以全新交付流程登记资产并安装 Agent。
//
// 同一组件内按序号串行：前序实例交付就绪后才开始重置下一台；任一实例失败即停止，后续实例保持旧镜像。

// resetMessage 重置中的组件状态消息。
func resetMessage(name string) string {
	return "正在用新镜像重置根盘（数据盘保留）：" + name
}

// rootImage 返回实例根盘初始化所用镜像；缺少注解的存量实例以当前容器镜像为准。
func rootImage(obj *unstructured.Unstructured) string {
	if image := obj.GetAnnotations()[annotationRootImage]; image != "" {
		return image
	}
	containers, _, _ := unstructured.NestedSlice(obj.Object, "spec", "podTemplate", "containers")
	for _, raw := range containers {
		if container, ok := raw.(map[string]any); ok && container["name"] == mainContainerName {
			image, _ := container["image"].(string)
			return image
		}
	}
	return ""
}

// needsRootReset 策略为 reset 且期望镜像与根盘镜像不一致。
func needsRootReset(obj *unstructured.Unstructured, cfg *managedConfig) bool {
	return cfg.ImageUpdatePolicy == imagePolicyReset && rootImage(obj) != cfg.Image
}

func hasFinalizer(obj *unstructured.Unstructured, name string) bool {
	return slices.Contains(obj.GetFinalizers(), name)
}

// claimNames 返回实例 volumeClaimTemplates 中的 PVC 名称（含根盘）。
func claimNames(obj *unstructured.Unstructured) []string {
	claims, _, _ := unstructured.NestedSlice(obj.Object, "spec", "volumeClaimTemplates")
	names := make([]string, 0, len(claims))
	for _, raw := range claims {
		if name := claimTemplateName(raw); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// dataClaimNames 返回实例数据盘 PVC 名称（不含根盘）。
func dataClaimNames(obj *unstructured.Unstructured) []string {
	root := statePVCName(obj.GetName())
	names := []string{}
	for _, name := range claimNames(obj) {
		if name != root {
			names = append(names, name)
		}
	}
	return names
}

// advanceResets 推进组件内的根盘重置，返回非空消息表示重置仍在进行（组件未就绪）。
// 仅推进 Update 已登记（deliveryState.ResetTo）且目标与当前期望镜像一致的重置，普通查询不会发起新的重置。
// 进度均就地写回 items，调用方无需为本步骤重新列出实例。
func (p *sandboxPlugin) advanceResets(
	ctx context.Context, c *clients, t *target, cfg *managedConfig, items []unstructured.Unstructured,
) (string, error) {
	blocked := ""
	for i := range items {
		obj := &items[i]
		if index := instanceIndex(obj); index < 0 || index >= cfg.Replicas {
			continue
		}
		state, err := loadDelivery(obj)
		if err != nil {
			return "", err
		}
		switch state.Mode {
		case modeRecycle:
			continue
		case modeReset:
			// 串行：同一时刻只推进一台。
			return resetMessage(obj.GetName()), p.advanceReset(ctx, c, t, cfg, obj, &state)
		}
		if state.ResetTo != "" && state.ResetTo == cfg.Image && needsRootReset(obj, cfg) &&
			obj.GetDeletionTimestamp() == nil {
			if blocked != "" {
				return fmt.Sprintf("等待实例 %s 交付就绪后重置根盘：%s", blocked, obj.GetName()), nil
			}
			return resetMessage(obj.GetName()), p.startReset(ctx, c, t, obj, state)
		}
		delivered := viewFromInstance(obj).Ready && state.Stage == stageReady
		if blocked == "" && !delivered {
			blocked = obj.GetName()
		}
	}
	return "", nil
}

// startReset 将实例切换到重置模式；已登记 IP 的实例先注销旧资产。
func (p *sandboxPlugin) startReset(
	ctx context.Context, c *clients, t *target, obj *unstructured.Unstructured, state deliveryState,
) error {
	retention, _, _ := unstructured.NestedString(obj.Object, "spec", "retention", "pvc")
	if retention == "" {
		retention = retentionDelete
	}
	state.Mode, state.Stage = modeReset, stageRemovingAsset
	if state.IP == "" {
		state.Stage = stageDeletingInstance
	}
	if t.Operator != "" {
		state.Operator = t.Operator
	}
	state.ResetRetention = retention
	state.ExpandingDisks = false
	state.RestartFromPodUID = ""
	state.TaskID, state.TaskURL, state.Retries = "", "", 0
	state.SopsTerminal, state.RetriedSnapshot, state.RetriedAt = false, "", time.Time{}
	state.StartedAt = p.now()
	p.logger.Info("sandbox root disk reset started",
		zap.String("name", obj.GetName()), zap.String("from", rootImage(obj)), zap.String("to", state.ResetTo))
	return saveDelivery(ctx, c, obj, state)
}

func (p *sandboxPlugin) advanceReset(
	ctx context.Context, c *clients, t *target, cfg *managedConfig, obj *unstructured.Unstructured, state *deliveryState,
) error {
	if p.now().Sub(state.StartedAt) > pluginconfig.SandboxDeliveryTimeout {
		return types.ErrValidation("image_update_policy", fmt.Sprintf(
			"实例 %s 重置根盘超时（阶段 %s），数据盘已保留、后续实例未处理，请核查后重新部署续跑", obj.GetName(), state.Stage))
	}
	ctx = auth.WithUserInfo(ctx, auth.UserInfo{Username: state.Operator})
	switch state.Stage {
	case stageRemovingAsset, stageWaitingBKCCRemoval:
		changed, err := p.advanceAssetRemoval(ctx, state, stageDeletingInstance)
		if err != nil || !changed {
			return err
		}
		return saveDelivery(ctx, c, obj, *state)
	case stageDeletingInstance:
		return p.deleteForReset(ctx, c, t, obj, state)
	case stageDeletingRootDisk:
		return p.recreateWithNewRoot(ctx, c, t, cfg, obj, state)
	default:
		return types.ErrValidation("image_update_policy", "未知重置阶段 "+state.Stage)
	}
}

// deleteForReset 加 finalizer 并改为 Retain 后删除实例；控制器清理完毕后校验磁盘并进入删除根盘阶段。
func (p *sandboxPlugin) deleteForReset(
	ctx context.Context, c *clients, t *target, obj *unstructured.Unstructured, state *deliveryState,
) error {
	if obj.GetDeletionTimestamp() == nil {
		retention, _, _ := unstructured.NestedString(obj.Object, "spec", "retention", "pvc")
		ipPolicy := obj.GetAnnotations()[annotationIPClaimDeletePolicy]
		if !hasFinalizer(obj, finalizerRootReset) || retention != retentionRetain ||
			(ipPolicy != "" && ipPolicy != ipClaimPolicyImmediate) {
			err := mutateInstance(ctx, c, obj, func(u *unstructured.Unstructured) error {
				if !hasFinalizer(u, finalizerRootReset) {
					u.SetFinalizers(append(u.GetFinalizers(), finalizerRootReset))
				}
				ann := u.GetAnnotations()
				if ann != nil && ann[annotationIPClaimDeletePolicy] != "" {
					ann[annotationIPClaimDeletePolicy] = ipClaimPolicyImmediate
					u.SetAnnotations(ann)
				}
				return unstructured.SetNestedField(u.Object, retentionRetain, "spec", "retention", "pvc")
			})
			if err != nil {
				return types.ErrInternal(fmt.Errorf("保留实例 %s 磁盘失败: %w", obj.GetName(), err))
			}
			return nil
		}
		// 控制器须先观测到 Retain，删除时才会保留 PVC。
		if !specObserved(obj) {
			return nil
		}
		// 根盘重置前旧 IP 资产已注销，将 VpcIPClaim 切回 Immediate 避免重建复用已注销的旧 IP。
		if err := p.setIPClaimDeletePolicy(ctx, c, t.Namespace, obj.GetName(), ipClaimPolicyImmediate); err != nil {
			return types.ErrInternal(err)
		}
		return deleteInstance(ctx, c, t, obj.GetName())
	}
	// 等待控制器完成清理（移除自身 finalizer 即表示 Pod 已退出）。
	for _, f := range obj.GetFinalizers() {
		if f != finalizerRootReset {
			return nil
		}
	}
	if err := p.checkDisksRetained(ctx, c, t, obj); err != nil {
		return err
	}
	state.Stage = stageDeletingRootDisk
	return saveDelivery(ctx, c, obj, *state)
}

// checkDisksRetained 确认数据盘 PVC 未被删除，并摘除残留的 ownerReference（防止旧 CR 消失后被级联回收）。
// 根盘 PVC 下一阶段即删除，无需处理。
func (p *sandboxPlugin) checkDisksRetained(
	ctx context.Context, c *clients, t *target, obj *unstructured.Unstructured,
) error {
	pvcs := c.core.CoreV1().PersistentVolumeClaims(t.Namespace)
	for _, name := range dataClaimNames(obj) {
		pvc, err := pvcs.Get(ctx, name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return types.ErrValidation("image_update_policy", fmt.Sprintf(
				"实例 %s 的数据盘 PVC %s 已丢失，已停止重置，请联系管理员核查", obj.GetName(), name))
		}
		if err != nil {
			return types.ErrInternal(fmt.Errorf("get pvc %s: %w", name, err))
		}
		if pvc.DeletionTimestamp != nil {
			return types.ErrValidation("image_update_policy", fmt.Sprintf(
				"实例 %s 的数据盘 PVC %s 正在被删除，已停止重置，请联系管理员核查", obj.GetName(), name))
		}
		kept := make([]metav1.OwnerReference, 0, len(pvc.OwnerReferences))
		for _, ref := range pvc.OwnerReferences {
			if ref.UID != obj.GetUID() {
				kept = append(kept, ref)
			}
		}
		if len(kept) == len(pvc.OwnerReferences) {
			continue
		}
		pvc.OwnerReferences = kept
		if _, err := pvcs.Update(ctx, pvc, metav1.UpdateOptions{}); err != nil {
			return types.ErrInternal(fmt.Errorf("摘除 PVC %s 的 ownerReference 失败: %w", name, err))
		}
	}
	return nil
}

// recreateWithNewRoot 删除根盘 PVC；删除完成后移除 finalizer，并以新镜像同名重建实例。
func (p *sandboxPlugin) recreateWithNewRoot(
	ctx context.Context, c *clients, t *target, cfg *managedConfig, obj *unstructured.Unstructured, state *deliveryState,
) error {
	pvcs := c.core.CoreV1().PersistentVolumeClaims(t.Namespace)
	root := statePVCName(obj.GetName())
	pvc, err := pvcs.Get(ctx, root, metav1.GetOptions{})
	switch {
	case err == nil:
		if pvc.DeletionTimestamp == nil {
			if err := pvcs.Delete(ctx, root, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
				return types.ErrInternal(fmt.Errorf("删除根盘 PVC %s 失败: %w", root, err))
			}
		}
		return nil
	case !apierrors.IsNotFound(err):
		return types.ErrInternal(fmt.Errorf("get pvc %s: %w", root, err))
	}

	// 兜底清理旧实例的 VpcIPClaim，避免同名重建复用已注销资产的旧 IP。
	if err := p.deleteIPClaim(ctx, c, t.Namespace, obj.GetName()); err != nil {
		return types.ErrInternal(err)
	}
	// 若重置镜像同时调大了已保留的数据盘，同步发起底层 PVC 扩容。
	for _, disk := range cfg.DataDisks {
		storage, err := reservedDiskSize(disk.Size, pluginconfig.SandboxDiskReserveRatio)
		if err != nil {
			return types.ErrValidation("data_disks.size", err.Error())
		}
		if _, err := expandPVCIfNeeded(ctx, c, t.Namespace, dataPVCName(obj.GetName(), disk.Name), storage); err != nil {
			return types.ErrInternal(err)
		}
	}

	desired, err := renderInstance(t, cfg, instanceIndex(obj))
	if err != nil {
		return types.ErrValidation("config", err.Error())
	}
	// 实例名含组件名称，组件改名后按新名称渲染会换名重建、找不到原数据盘 PVC，须拦截。
	if desired.GetName() != obj.GetName() {
		return types.ErrValidation("image_update_policy",
			fmt.Sprintf("组件名称已变更（实例 %s，期望 %s），无法同名重建以复用数据盘", obj.GetName(), desired.GetName()))
	}
	next := deliveryState{Mode: modeDeliver, Stage: stageWaitingPod, Operator: state.Operator, BizID: state.BizID,
		StartedAt: p.now()}
	if err := setDeliveryAnnotation(desired, next); err != nil {
		return types.ErrInternal(err)
	}

	// 移除最后一个 finalizer 时 apiserver 在同一请求内删除对象，随后即可同名创建。
	oldUID := obj.GetUID()
	err = mutateInstance(ctx, c, obj, func(u *unstructured.Unstructured) error {
		u.SetFinalizers(slices.DeleteFunc(u.GetFinalizers(), func(f string) bool { return f == finalizerRootReset }))
		return nil
	})
	if err != nil && !apierrors.IsNotFound(err) {
		return types.ErrInternal(fmt.Errorf("释放实例 %s 失败: %w", obj.GetName(), err))
	}
	if _, err := c.instances(t.Namespace).Create(ctx, desired, metav1.CreateOptions{}); err != nil {
		if !apierrors.IsAlreadyExists(err) {
			return types.ErrInternal(fmt.Errorf("重建实例 %s 失败（重新部署可按新镜像补建）: %w", obj.GetName(), err))
		}
		existing, getErr := c.instances(t.Namespace).Get(ctx, obj.GetName(), metav1.GetOptions{})
		if getErr != nil {
			return types.ErrInternal(fmt.Errorf("get sandbox instance %s: %w", obj.GetName(), getErr))
		}
		if existing.GetUID() == oldUID {
			// 旧实例尚未删除完毕，保持当前阶段，下一轮轮询重试。
			return types.ErrInternal(fmt.Errorf("实例 %s 尚未删除完毕，稍后重建", obj.GetName()))
		}
		return nil
	}
	p.logger.Info("sandbox instance recreated with new root disk",
		zap.String("name", obj.GetName()), zap.String("to", cfg.Image))
	return nil
}

// releaseResetHold 重置中途回收实例：恢复原 PVC 回收策略并移除平台 finalizer。
// 控制器已按 Retain 完成清理时，原策略为 Delete 则由插件删除保留下来的磁盘。
func releaseResetHold(ctx context.Context, c *clients, obj *unstructured.Unstructured, state *deliveryState) error {
	original := state.ResetRetention
	if original == "" {
		original = retentionDelete
	}
	if obj.GetDeletionTimestamp() != nil {
		for _, f := range obj.GetFinalizers() {
			if f != finalizerRootReset {
				return nil
			}
		}
		if original != retentionRetain {
			pvcs := c.core.CoreV1().PersistentVolumeClaims(obj.GetNamespace())
			for _, name := range claimNames(obj) {
				if err := pvcs.Delete(ctx, name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
					return types.ErrInternal(fmt.Errorf("删除 PVC %s 失败: %w", name, err))
				}
			}
		}
	}
	err := mutateInstance(ctx, c, obj, func(u *unstructured.Unstructured) error {
		u.SetFinalizers(slices.DeleteFunc(u.GetFinalizers(), func(f string) bool { return f == finalizerRootReset }))
		if u.GetDeletionTimestamp() != nil {
			return nil
		}
		return unstructured.SetNestedField(u.Object, original, "spec", "retention", "pvc")
	})
	if err != nil && !apierrors.IsNotFound(err) {
		return types.ErrInternal(fmt.Errorf("释放实例 %s 失败: %w", obj.GetName(), err))
	}
	return nil
}
