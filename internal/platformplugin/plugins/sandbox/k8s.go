package sandbox

import (
	"context"
	"fmt"
	"path"
	"slices"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/util/retry"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// clients 单个集群的 K8s 客户端。
type clients struct {
	core    kubernetes.Interface
	dynamic dynamic.Interface
}

func (p *sandboxPlugin) clientsFor(ctx context.Context, clusterID string) (*clients, error) {
	core, err := p.clientFactory.GetClientset(ctx, clusterID)
	if err != nil {
		return nil, err
	}
	dyn, err := p.clientFactory.GetDynamicClient(ctx, clusterID)
	if err != nil {
		return nil, err
	}
	return &clients{core: core, dynamic: dyn}, nil
}

func (c *clients) instances(namespace string) dynamic.ResourceInterface {
	return c.dynamic.Resource(sandboxGVR).Namespace(namespace)
}

func (c *clients) ipClaims(namespace string) dynamic.ResourceInterface {
	return c.dynamic.Resource(vpcIPClaimGVR).Namespace(namespace)
}

// ensureNamespace 创建空间托管命名空间，遇到并发创建时回读并校验归属。
func ensureNamespace(ctx context.Context, c *clients, t *target) error {
	namespaces := c.core.CoreV1().Namespaces()
	ns, err := namespaces.Get(ctx, t.Namespace, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		ns, err = namespaces.Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
			Name:        t.Namespace,
			Labels:      map[string]string{labelManagedBy: managedByValue, labelSpaceID: sanitizeName(t.SpaceID)},
			Annotations: map[string]string{annotationManaged: managedByValue},
		}}, metav1.CreateOptions{})
		if apierrors.IsAlreadyExists(err) {
			ns, err = namespaces.Get(ctx, t.Namespace, metav1.GetOptions{})
		}
	}
	if err != nil {
		return types.ErrInternal(fmt.Errorf("获取或创建沙箱命名空间失败: %w", err))
	}
	if !ownsNamespace(ns, t) {
		return types.ErrResourceNotOwned("Namespace", t.Namespace, "")
	}
	if namespaceTerminating(ns) {
		return types.NewPluginError(types.ErrCodePrerequisiteNotMet, "托管命名空间正在删除中，请稍后重试", true)
	}
	return nil
}

func ownsNamespace(ns *corev1.Namespace, t *target) bool {
	return ns.Annotations[annotationManaged] == managedByValue && ns.Labels[labelSpaceID] == sanitizeName(t.SpaceID)
}

func namespaceTerminating(ns *corev1.Namespace) bool {
	return ns.Status.Phase == corev1.NamespaceTerminating || ns.DeletionTimestamp != nil
}

// deleteNamespaceIfIdle 仅回收本空间托管且无实例、无保留卷的命名空间。
func deleteNamespaceIfIdle(ctx context.Context, c *clients, t *target) error {
	namespaces := c.core.CoreV1().Namespaces()
	ns, err := namespaces.Get(ctx, t.Namespace, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("查询待回收命名空间失败: %w", err)
	}
	if !ownsNamespace(ns, t) || namespaceTerminating(ns) {
		return nil
	}

	items, err := c.instances(t.Namespace).List(ctx, metav1.ListOptions{})
	if err != nil {
		return fmt.Errorf("检查命名空间内沙箱实例失败: %w", err)
	}
	if len(items.Items) != 0 {
		return nil
	}
	retained, err := c.core.CoreV1().PersistentVolumeClaims(t.Namespace).List(ctx, metav1.ListOptions{
		LabelSelector: labelRetain + "=true",
	})
	if err != nil {
		return fmt.Errorf("检查命名空间内保留卷失败: %w", err)
	}
	if len(retained.Items) != 0 {
		return nil
	}
	opts := metav1.DeleteOptions{}
	if ns.UID != "" {
		uid := ns.UID
		opts.Preconditions = &metav1.Preconditions{UID: &uid}
	}
	if err := namespaces.Delete(ctx, t.Namespace, opts); err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("回收沙箱命名空间失败: %w", err)
	}
	return nil
}

// ==================== 包存储卷 ====================

// ensurePackageVolumes 为组件引用的包存储创建静态 NFS PV 与 PVC（已存在则校验归属与地址）。
func ensurePackageVolumes(ctx context.Context, c *clients, t *target, volumes []volumeSpec) error {
	for _, vol := range volumes {
		pv, pvc, err := renderPackageVolume(t, vol)
		if err != nil {
			return types.ErrValidation("volumes", err.Error())
		}
		if err := ensurePV(ctx, c, t, pv); err != nil {
			return err
		}
		if err := ensurePVC(ctx, c, t, pvc); err != nil {
			return err
		}
	}
	return nil
}

func ensurePV(ctx context.Context, c *clients, t *target, pv *corev1.PersistentVolume) error {
	existing, err := c.core.CoreV1().PersistentVolumes().Get(ctx, pv.Name, metav1.GetOptions{})
	if err == nil {
		if existing.Labels[labelComponentID] != sanitizeName(t.ComponentID) {
			return types.ErrResourceNotOwned("PersistentVolume", pv.Name, "")
		}
		if existing.Spec.NFS == nil || *existing.Spec.NFS != *pv.Spec.NFS {
			return types.ErrValidation("volumes.nfs",
				fmt.Sprintf("包存储卷 %s 已挂载其他 NFS 地址，修改地址请使用新的卷名", pv.Name))
		}
		return nil
	}
	if !apierrors.IsNotFound(err) {
		return types.ErrInternal(fmt.Errorf("get pv %s: %w", pv.Name, err))
	}
	if _, err := c.core.CoreV1().PersistentVolumes().Create(ctx, pv, metav1.CreateOptions{}); err != nil &&
		!apierrors.IsAlreadyExists(err) {
		return types.ErrInternal(fmt.Errorf("create pv %s: %w", pv.Name, err))
	}
	return nil
}

func ensurePVC(ctx context.Context, c *clients, t *target, pvc *corev1.PersistentVolumeClaim) error {
	existing, err := c.core.CoreV1().PersistentVolumeClaims(t.Namespace).Get(ctx, pvc.Name, metav1.GetOptions{})
	if err == nil {
		if existing.Labels[labelComponentID] != sanitizeName(t.ComponentID) {
			return types.ErrResourceNotOwned("PersistentVolumeClaim", pvc.Name, t.Namespace)
		}
		return nil
	}
	if !apierrors.IsNotFound(err) {
		return types.ErrInternal(fmt.Errorf("get pvc %s: %w", pvc.Name, err))
	}
	pvcs := c.core.CoreV1().PersistentVolumeClaims(t.Namespace)
	if _, err := pvcs.Create(ctx, pvc, metav1.CreateOptions{}); err != nil &&
		!apierrors.IsAlreadyExists(err) {
		return types.ErrInternal(fmt.Errorf("create pvc %s: %w", pvc.Name, err))
	}
	return nil
}

// cleanupPackageVolumes 删除组件不再引用的包存储 PV/PVC；keep 为空时全部删除。
// PV 回收策略为 Retain，删除对象不影响 CFS 上的数据。
func cleanupPackageVolumes(ctx context.Context, c *clients, t *target, keep []volumeSpec) error {
	keepPVC := make([]string, 0, len(keep))
	keepPV := make([]string, 0, len(keep))
	for _, vol := range keep {
		keepPVC = append(keepPVC, packagePVCName(t.ComponentID, vol.Name))
		keepPV = append(keepPV, packagePVName(t.ComponentID, vol.Name))
	}
	selector := labels.SelectorFromSet(labels.Set{
		labelComponentID: sanitizeName(t.ComponentID),
		labelVolumeKind:  volumeKindPackage,
	}).String()

	pvcClient := c.core.CoreV1().PersistentVolumeClaims(t.Namespace)
	pvcs, err := pvcClient.List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil && !apierrors.IsNotFound(err) {
		return fmt.Errorf("list package pvcs: %w", err)
	}
	if pvcs != nil {
		for i := range pvcs.Items {
			pvc := &pvcs.Items[i]
			if slices.Contains(keepPVC, pvc.Name) || pvc.DeletionTimestamp != nil {
				continue
			}
			if err := pvcClient.Delete(ctx, pvc.Name, metav1.DeleteOptions{}); err != nil && !apierrors.IsNotFound(err) {
				return fmt.Errorf("delete pvc %s: %w", pvc.Name, err)
			}
		}
	}

	pvs, err := c.core.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return fmt.Errorf("list package pvs: %w", err)
	}
	for i := range pvs.Items {
		pv := &pvs.Items[i]
		if slices.Contains(keepPV, pv.Name) || pv.DeletionTimestamp != nil || pv.Status.Phase == corev1.VolumeBound {
			continue
		}
		if err := c.core.CoreV1().PersistentVolumes().Delete(ctx, pv.Name, metav1.DeleteOptions{}); err != nil &&
			!apierrors.IsNotFound(err) {
			return fmt.Errorf("delete pv %s: %w", pv.Name, err)
		}
	}
	return nil
}

// ==================== 实例 ====================

// listComponentInstances 列出组件的全部实例（按序号排序）。
func listComponentInstances(ctx context.Context, c *clients, t *target) ([]unstructured.Unstructured, error) {
	list, err := c.instances(t.Namespace).List(ctx, metav1.ListOptions{LabelSelector: componentSelector(t.ComponentID)})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return nil, nil
		}
		return nil, types.ErrInternal(fmt.Errorf("list sandbox instances: %w", err))
	}
	return sortedInstances(list.Items), nil
}

// createInstance 创建实例；同名实例已存在时校验归属后接管（Create 重试幂等）。
func createInstance(ctx context.Context, c *clients, t *target, obj *unstructured.Unstructured) error {
	_, err := c.instances(t.Namespace).Create(ctx, obj, metav1.CreateOptions{})
	if err == nil {
		return nil
	}
	if !apierrors.IsAlreadyExists(err) {
		return types.ErrInternal(fmt.Errorf("create sandbox instance %s: %w", obj.GetName(), err))
	}
	existing, getErr := c.instances(t.Namespace).Get(ctx, obj.GetName(), metav1.GetOptions{})
	if getErr != nil {
		return types.ErrInternal(fmt.Errorf("get existing sandbox instance %s: %w", obj.GetName(), getErr))
	}
	if existing.GetLabels()[labelComponentID] != sanitizeName(t.ComponentID) {
		return types.ErrResourceNotOwned(sandboxKind, obj.GetName(), t.Namespace)
	}
	return nil
}

// mutateInstance 基于最新对象修改并更新 CR，控制器并发更新导致冲突时重试；成功后把结果写回 obj。
func mutateInstance(ctx context.Context, c *clients, obj *unstructured.Unstructured,
	mutate func(*unstructured.Unstructured) error) error {
	client := c.instances(obj.GetNamespace())
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		updated := obj.DeepCopy()
		if err := mutate(updated); err != nil {
			return err
		}
		result, err := client.Update(ctx, updated, metav1.UpdateOptions{})
		if apierrors.IsConflict(err) {
			latest, getErr := client.Get(ctx, obj.GetName(), metav1.GetOptions{})
			if getErr != nil {
				return getErr
			}
			*obj = *latest
			return err
		}
		if err != nil {
			return err
		}
		if result != nil {
			*obj = *result
		}
		return nil
	})
}

func deleteInstance(ctx context.Context, c *clients, t *target, name string) error {
	policy := metav1.DeletePropagationBackground
	err := c.instances(t.Namespace).Delete(ctx, name, metav1.DeleteOptions{PropagationPolicy: &policy})
	if err != nil && !apierrors.IsNotFound(err) {
		return types.ErrInternal(fmt.Errorf("delete sandbox instance %s: %w", name, err))
	}
	return nil
}

// checkDiskChanges 校验存量实例的磁盘变更边界：
//   - 系统盘与已有数据盘仅允许调大，不支持缩小；
//   - 已有数据盘不支持移除（避免控制器遗留孤儿 CBS PVC）或修改挂载路径；
//   - 允许追加全新的数据盘。
func checkDiskChanges(obj *unstructured.Unstructured, cfg *managedConfig) error {
	wantSize := map[string]string{"rootdisk": cfg.RootDisk.Size}
	wantMount := map[string]string{}
	for _, disk := range cfg.DataDisks {
		wantSize[disk.Name] = disk.Size
		wantMount[disk.Name] = path.Clean(disk.MountPath)
	}
	disks, _, _ := unstructured.NestedSlice(obj.Object, "spec", "domain", "devices", "disks")
	for _, raw := range disks {
		disk, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := disk["name"].(string)
		role, _ := disk["role"].(string)
		currentSize, _ := disk["size"].(string)
		currentMount, _ := disk["mountPath"].(string)
		desiredSize, declared := wantSize[name]
		if !declared {
			if name != "" && name != "rootdisk" && role == "mount" {
				return types.ErrValidation("data_disks",
					fmt.Sprintf("暂不支持移除已有数据盘 %s（避免残留计费 PVC），如需变更磁盘结构请重建实例", name))
			}
			continue
		}
		if name != "rootdisk" && role == "mount" && currentMount != "" {
			if cleaned := path.Clean(currentMount); cleaned != wantMount[name] {
				return types.ErrValidation("data_disks.mount_path",
					fmt.Sprintf("数据盘 %s 的挂载路径不支持修改（当前 %s）", name, cleaned))
			}
		}
		if currentSize == "" {
			continue
		}
		current, err1 := resource.ParseQuantity(currentSize)
		desired, err2 := resource.ParseQuantity(desiredSize)
		if err1 != nil || err2 != nil {
			continue
		}
		if desired.Cmp(current) < 0 {
			field := "data_disks.size"
			if name == "rootdisk" {
				field = "root_disk.size"
			}
			return types.ErrValidation(field, fmt.Sprintf("磁盘 %s 不支持缩小（当前 %s）", name, currentSize))
		}
	}
	return nil
}

// mergeClaimTemplates 保留实例已有的 volumeClaimTemplates，仅追加期望中新增的条目。
func mergeClaimTemplates(current, desired *unstructured.Unstructured) []any {
	existing, _, _ := unstructured.NestedSlice(current.Object, "spec", "volumeClaimTemplates")
	wanted, _, _ := unstructured.NestedSlice(desired.Object, "spec", "volumeClaimTemplates")
	names := make(map[string]struct{}, len(existing))
	for _, raw := range existing {
		if name := claimTemplateName(raw); name != "" {
			names[name] = struct{}{}
		}
	}
	merged := append([]any(nil), existing...)
	for _, raw := range wanted {
		if _, ok := names[claimTemplateName(raw)]; !ok {
			merged = append(merged, raw)
		}
	}
	return merged
}

func claimTemplateName(raw any) string {
	m, ok := raw.(map[string]any)
	if !ok {
		return ""
	}
	name, _, _ := unstructured.NestedString(m, "metadata", "name")
	return name
}

// expandPVCIfNeeded 将已有 PVC 申请量调大到 storage，并判断底层容量与文件系统扩容是否已完成。
// PVC 尚不存在（如新增数据盘，将由控制器随 CR 更新自动创建）时直接返回就绪。
func expandPVCIfNeeded(ctx context.Context, c *clients, namespace, name, storage string) (bool, error) {
	want, err := resource.ParseQuantity(storage)
	if err != nil {
		return false, err
	}
	pvc, err := c.core.CoreV1().PersistentVolumeClaims(namespace).Get(ctx, name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("get pvc %s: %w", name, err)
	}
	current := pvc.Spec.Resources.Requests[corev1.ResourceStorage]
	if want.Cmp(current) > 0 {
		if pvc.Spec.Resources.Requests == nil {
			pvc.Spec.Resources.Requests = corev1.ResourceList{}
		}
		pvc.Spec.Resources.Requests[corev1.ResourceStorage] = want
		pvc, err = c.core.CoreV1().PersistentVolumeClaims(namespace).Update(ctx, pvc, metav1.UpdateOptions{})
		if err != nil {
			return false, fmt.Errorf("expand pvc %s: %w", name, err)
		}
	}
	return pvcExpansionReady(pvc, want), nil
}

// pvcExpansionReady 判断 PVC 底层云盘与文件系统扩容是否已全部完成。
// 真实集群中 Bound PVC 均带 status.capacity.storage；若处于 Resizing / FileSystemResizePending
// 或实际容量仍小于目标申请量，则须等待 kubelet 完成 NodeExpandVolume 后再重启实例。
func pvcExpansionReady(pvc *corev1.PersistentVolumeClaim, want resource.Quantity) bool {
	if pvc == nil {
		return true
	}
	for _, cond := range pvc.Status.Conditions {
		if cond.Status != corev1.ConditionTrue {
			continue
		}
		if cond.Type == corev1.PersistentVolumeClaimResizing ||
			cond.Type == corev1.PersistentVolumeClaimFileSystemResizePending {
			return false
		}
	}
	if capQty, ok := pvc.Status.Capacity[corev1.ResourceStorage]; ok && capQty.Cmp(want) < 0 {
		return false
	}
	return true
}

// instancePodName 返回实例关联的 Pod 名称（优先取 status.podName，缺省与实例同名）。
func instancePodName(obj *unstructured.Unstructured) string {
	podName, _, _ := unstructured.NestedString(obj.Object, "status", "podName")
	if podName == "" {
		return obj.GetName()
	}
	return podName
}

// getInstancePod 查询实例当前关联的 Pod；不存在时返回 nil。
func getInstancePod(
	ctx context.Context, c *clients, namespace string, obj *unstructured.Unstructured,
) (*corev1.Pod, error) {
	pod, err := c.core.CoreV1().Pods(namespace).Get(ctx, instancePodName(obj), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get pod %s: %w", instancePodName(obj), err)
	}
	return pod, nil
}

// isPodReady 判断 Pod 是否未处于删除中、处于 Running 且（存在 Ready 条件时）已 Ready。
func isPodReady(pod *corev1.Pod) bool {
	if pod == nil || pod.DeletionTimestamp != nil || pod.Status.Phase != corev1.PodRunning {
		return false
	}
	hasReadyCond := false
	for _, cond := range pod.Status.Conditions {
		if cond.Type == corev1.PodReady {
			hasReadyCond = true
			if cond.Status != corev1.ConditionTrue {
				return false
			}
		}
	}
	return hasReadyCond || len(pod.Status.Conditions) == 0
}

// setIPClaimDeletePolicy 同步 TKE VpcIPClaim 的回收策略（Never 保留静态 IP，Immediate 随 Pod 退出释放）。
// 集群未安装 CRD、对象不存在或无权限时降级跳过，不阻断主流程。
func (p *sandboxPlugin) setIPClaimDeletePolicy(ctx context.Context, c *clients, namespace, name, policy string) error {
	client := c.ipClaims(namespace)
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		claim, err := client.Get(ctx, name, metav1.GetOptions{})
		if apierrors.IsNotFound(err) {
			return nil
		}
		if apierrors.IsForbidden(err) {
			p.logger.Warn("skip updating VpcIPClaim delete policy due to permission denied",
				zap.String("namespace", namespace), zap.String("name", name), zap.String("policy", policy))
			return nil
		}
		if err != nil {
			return fmt.Errorf("get vpcipclaim %s: %w", name, err)
		}
		current, _, _ := unstructured.NestedString(claim.Object, "spec", "vpcIPClaimDeletePolicy")
		if current == policy {
			return nil
		}
		updated := claim.DeepCopy()
		if err := unstructured.SetNestedField(updated.Object, policy, "spec", "vpcIPClaimDeletePolicy"); err != nil {
			return err
		}
		if _, err := client.Update(ctx, updated, metav1.UpdateOptions{}); err != nil {
			if apierrors.IsNotFound(err) {
				return nil
			}
			if apierrors.IsForbidden(err) {
				p.logger.Warn("skip updating VpcIPClaim delete policy due to permission denied",
					zap.String("namespace", namespace), zap.String("name", name), zap.String("policy", policy))
				return nil
			}
			return fmt.Errorf("update vpcipclaim %s: %w", name, err)
		}
		return nil
	})
}

// deleteIPClaim 兜底删除残留的 TKE VpcIPClaim，防止子网 ENI IP 泄漏。
func (p *sandboxPlugin) deleteIPClaim(ctx context.Context, c *clients, namespace, name string) error {
	err := c.ipClaims(namespace).Delete(ctx, name, metav1.DeleteOptions{})
	if apierrors.IsNotFound(err) {
		return nil
	}
	if apierrors.IsForbidden(err) {
		p.logger.Warn("skip deleting VpcIPClaim due to permission denied",
			zap.String("namespace", namespace), zap.String("name", name))
		return nil
	}
	if err != nil {
		return fmt.Errorf("delete vpcipclaim %s: %w", name, err)
	}
	return nil
}
