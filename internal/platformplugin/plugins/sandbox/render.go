package sandbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
)

// SandboxInstance CRD 坐标。
const (
	sandboxAPIVersion = "advanced.bkbcs.tencent.com/v1beta1"
	sandboxKind       = "SandboxInstance"
)

// sandboxGVR SandboxInstance 资源坐标。
var sandboxGVR = schema.GroupVersionResource{
	Group:    "advanced.bkbcs.tencent.com",
	Version:  "v1beta1",
	Resource: "sandboxinstances",
}

// vpcIPClaimGVR TKE VPC 弹性网卡 IP 声明资源坐标，用于控制静态 IP 保留与回收。
var vpcIPClaimGVR = schema.GroupVersionResource{
	Group:    "networking.tke.cloud.tencent.com",
	Version:  "v1",
	Resource: "vpcipclaims",
}

// 平台写入的标签与注解。
const (
	labelManagedBy   = "bkenv.tencent.com/managed-by"
	labelSpaceID     = "bkenv.tencent.com/space-id"
	labelEnvID       = "bkenv.tencent.com/env-id"
	labelComponentID = "bkenv.tencent.com/component-id"
	labelIndex       = "bkenv.tencent.com/index"
	labelVolumeKind  = "bkenv.tencent.com/volume-kind"
	labelRetain      = "bkenv.tencent.com/retain"
	// labelE2BManaged 标记实例可经 e2b-gateway 接入数据面。
	labelE2BManaged   = "advanced.bkbcs.tencent.com/e2b-managed"
	managedByValue    = "bk-env-governance"
	annotationManaged = "bkenv.tencent.com/managed-by"
	annotationSpec    = "bkenv.tencent.com/spec-hash"
	// annotationRestartedAt BCS sandbox-controller 识别的原地重启注解。
	annotationRestartedAt = "advanced.bkbcs.tencent.com/restartedAt"
	// annotationPodNetwork 由 sandbox-controller 透传到 Pod 的 TKE 弹性网卡网络注解。
	annotationPodNetwork = "tke.cloud.tencent.com/networks"
	// annotationIPClaimDeletePolicy 由 sandbox-controller 透传到 Pod 的 TKE 静态 IP 回收策略注解。
	annotationIPClaimDeletePolicy = "tke.cloud.tencent.com/vpc-ip-claim-delete-policy"
	resourceENIIP                 = "tke.cloud.tencent.com/eni-ip"
	volumeKindPackage             = "package"
	volumeState                   = "state"
	diskPodVolumePrefix           = "disk-"
	pkgPodVolumePrefix            = "pkg-"
	mainContainerName             = "main"
	resourcePrefix                = "bkenv-sbx-"
	instancePrefix                = "sbx"
	maxReadableNameLen            = 20
	maxShortIDLen                 = 16
	// nfsNominalCapacity 静态 NFS PV/PVC 的名义容量（NFS 不按容量限制，仅满足 PV 必填字段）。
	nfsNominalCapacity = "10Gi"
)

// target 一个 sandbox 组件在集群中的定位信息。
type target struct {
	Operator      string
	Cluster       *pluginconfig.SandboxClusterConfig
	Namespace     string
	SpaceID       string
	EnvironmentID string
	ComponentID   string
	ComponentName string
}

// instanceName 实例名：sbx-{component_name}-{short_component_id}-{index}。
// 无 component_name 时为 sbx-{short_component_id}-{index}。
// 兼顾可读性与全局唯一性，重试时可幂等接管。
func instanceName(componentName, componentID string, index int) string {
	shortID := sanitizeName(strings.TrimPrefix(strings.TrimSpace(componentID), "cmp-"))
	if shortID == "" {
		shortID = sanitizeName(componentID)
	}
	if len(shortID) > maxShortIDLen {
		shortID = strings.Trim(shortID[:maxShortIDLen], "-")
	}
	name := sanitizeName(componentName)
	if len(name) > maxReadableNameLen {
		name = strings.Trim(name[:maxReadableNameLen], "-")
	}
	if name != "" {
		return fmt.Sprintf("%s-%s-%s-%d", instancePrefix, name, shortID, index)
	}
	return fmt.Sprintf("%s-%s-%d", instancePrefix, shortID, index)
}

func statePVCName(instance string) string {
	return instance + "-" + volumeState
}

func dataPVCName(instance, disk string) string {
	return instance + "-" + disk
}

// packagePVCName 包存储 PVC 名：{component_id}-{volume}（组件内全部实例共用）。
func packagePVCName(componentID, volume string) string {
	return sanitizeName(componentID) + "-" + volume
}

// packagePVName 包存储 PV 名（集群级资源，带平台前缀避免与他人冲突）。
func packagePVName(componentID, volume string) string {
	return resourcePrefix + sanitizeName(componentID) + "-" + volume
}

// componentSelector 组件实例的标签选择器。
func componentSelector(componentID string) string {
	return labelComponentID + "=" + sanitizeName(componentID)
}

// baseLabels 平台托管资源的公共标签。空间级组件没有环境，此时不打环境标签。
func (t *target) baseLabels() map[string]string {
	labels := map[string]string{
		labelManagedBy:   managedByValue,
		labelComponentID: sanitizeName(t.ComponentID),
	}
	if space := sanitizeName(t.SpaceID); space != "" {
		labels[labelSpaceID] = space
	}
	if env := sanitizeName(t.EnvironmentID); env != "" {
		labels[labelEnvID] = env
	}
	return labels
}

// reservedDiskSize 计算磁盘 PVC 申请量：声明 size 加预留比例后向上取整到 Gi。
func reservedDiskSize(size string, ratio float64) (string, error) {
	q, err := resource.ParseQuantity(strings.TrimSpace(size))
	if err != nil {
		return "", fmt.Errorf("磁盘大小 %q 非法: %w", size, err)
	}
	const gi = float64(1 << 30)
	// 扣除极小值抵消浮点误差（如 200*1.1=220.00000000000003），避免多申请 1Gi
	return fmt.Sprintf("%dGi", int64(math.Ceil(float64(q.Value())*(1+ratio)/gi-1e-9))), nil
}

// renderInstance 渲染第 index 号实例的 SandboxInstance。
func renderInstance(t *target, cfg *managedConfig, index int) (*unstructured.Unstructured, error) {
	name := instanceName(t.ComponentName, t.ComponentID, index)

	disks := []any{map[string]any{
		"name": "rootdisk", "volumeName": volumeState, "role": "rootfsDisk",
		"image": "rootdisk.img", "sourcePath": "rootfs", "size": cfg.RootDisk.Size, "fsType": "ext4",
	}}
	volumes := []any{pvcVolume(volumeState, statePVCName(name), false)}
	claimTemplates := make([]any, 0, 1+len(cfg.DataDisks))
	stateClaim, err := claimTemplate(t, statePVCName(name), cfg.RootDisk.Size, cfg.RootDisk.RetainOnDelete)
	if err != nil {
		return nil, err
	}
	claimTemplates = append(claimTemplates, stateClaim)

	for _, disk := range cfg.DataDisks {
		volumeName := diskPodVolumePrefix + disk.Name
		disks = append(disks, map[string]any{
			"name": disk.Name, "volumeName": volumeName, "role": "mount", "image": disk.Name + ".img",
			"mountPath": path.Clean(disk.MountPath), "size": disk.Size, "fsType": "ext4",
		})
		volumes = append(volumes, pvcVolume(volumeName, dataPVCName(name, disk.Name), false))
		claim, err := claimTemplate(t, dataPVCName(name, disk.Name), disk.Size, cfg.RootDisk.RetainOnDelete)
		if err != nil {
			return nil, err
		}
		claimTemplates = append(claimTemplates, claim)
	}

	mounts := make([]any, 0, len(cfg.Volumes))
	for _, vol := range cfg.Volumes {
		volumeName := pkgPodVolumePrefix + vol.Name
		mounts = append(mounts, map[string]any{
			"name": volumeName, "mountPath": path.Clean(vol.MountPath), "readOnly": vol.ReadOnly,
		})
		volumes = append(volumes, pvcVolume(volumeName, packagePVCName(t.ComponentID, vol.Name), vol.ReadOnly))
	}

	retentionPVC := retentionDelete
	if cfg.RootDisk.RetainOnDelete {
		retentionPVC = retentionRetain
	}

	spec := map[string]any{
		"desiredState":     "Running",
		"runtimeClassName": cfg.Runtime,
		"domain": map[string]any{
			"cpu":     map[string]any{"cores": cfg.Spec.CPU},
			"memory":  cfg.Spec.Memory,
			"devices": map[string]any{"disks": disks},
		},
		"network":              map[string]any{"mode": pluginconfig.SandboxNetworkMode},
		"podTemplate":          renderPodTemplate(t, cfg, mounts, volumes),
		"volumeClaimTemplates": claimTemplates,
		"retention":            map[string]any{"pod": retentionDelete, "pvc": retentionPVC},
	}

	labels := t.baseLabels()
	labels[labelIndex] = strconv.Itoa(index)
	labels[labelE2BManaged] = "true"
	annotations := map[string]string{
		annotationManaged:             managedByValue,
		annotationSpec:                specHash(spec),
		annotationRootImage:           cfg.Image,
		annotationPodNetwork:          pluginconfig.SandboxPodNetwork,
		annotationIPClaimDeletePolicy: pluginconfig.SandboxIPClaimDeletePolicy,
	}

	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": sandboxAPIVersion,
		"kind":       sandboxKind,
		"metadata": map[string]any{
			"name":        name,
			"namespace":   t.Namespace,
			"labels":      toAnyMap(labels),
			"annotations": toAnyMap(annotations),
		},
		"spec": spec,
	}}
	return obj, nil
}

func renderPodTemplate(t *target, cfg *managedConfig, mounts, volumes []any) map[string]any {
	cpu := strconv.FormatInt(cfg.Spec.CPU, 10)
	requests := map[string]any{"cpu": cpu, "memory": cfg.Spec.Memory, resourceENIIP: "1"}
	limits := map[string]any{"cpu": cpu, "memory": cfg.Spec.Memory, resourceENIIP: "1"}

	container := map[string]any{
		"name":            mainContainerName,
		"image":           cfg.Image,
		"imagePullPolicy": string(corev1.PullIfNotPresent),
		"command":         stringsToAny(pluginconfig.SandboxCommand),
		// guest 使用独立内核，privileged 不影响宿主；/sbin/init 需要特权才能作为 1 号进程留驻。
		"securityContext": map[string]any{"privileged": true},
		"resources":       map[string]any{"requests": requests, "limits": limits},
	}
	if len(mounts) > 0 {
		container["volumeMounts"] = mounts
	}
	nodeSelector := map[string]any{pluginconfig.SandboxNodeSelectorKey: pluginconfig.SandboxNodeSelectorValue}

	pod := map[string]any{
		"automountServiceAccountToken": false,
		"nodeSelector":                 nodeSelector,
		"containers":                   []any{container},
		"volumes":                      volumes,
	}
	if cfg.ImagePullCredentialID != "" {
		pod["imagePullSecrets"] = []any{map[string]any{"name": pullSecretName(t.SpaceID, cfg.ImagePullCredentialID)}}
	}
	return pod
}

func pvcVolume(name, claim string, readOnly bool) map[string]any {
	source := map[string]any{"claimName": claim}
	if readOnly {
		source["readOnly"] = true
	}
	return map[string]any{"name": name, "persistentVolumeClaim": source}
}

func claimTemplate(t *target, name, size string, retain bool) (map[string]any, error) {
	storage, err := reservedDiskSize(size, pluginconfig.SandboxDiskReserveRatio)
	if err != nil {
		return nil, err
	}
	labels := t.baseLabels()
	if retain {
		labels[labelRetain] = "true"
	}
	return map[string]any{
		"metadata": map[string]any{"name": name, "labels": toAnyMap(labels)},
		"spec": map[string]any{
			"accessModes":      []any{string(corev1.ReadWriteOnce)},
			"storageClassName": pluginconfig.SandboxStorageClass,
			"resources":        map[string]any{"requests": map[string]any{"storage": storage}},
		},
	}, nil
}

// specHash 计算期望 spec 的摘要（不含 retention：保留策略变化无需重启实例）。
func specHash(spec map[string]any) string {
	clone := make(map[string]any, len(spec))
	for k, v := range spec {
		if k == "retention" {
			continue
		}
		clone[k] = v
	}
	raw, err := json.Marshal(clone)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// renderPackageVolume 渲染包存储卷对应的静态 NFS PV 与 RWX PVC。
func renderPackageVolume(
	t *target,
	vol volumeSpec,
) (*corev1.PersistentVolume, *corev1.PersistentVolumeClaim, error) {
	nfs, err := parseNFS(vol.NFS)
	if err != nil {
		return nil, nil, err
	}
	capacity := resource.MustParse(nfsNominalCapacity)
	emptyClass := ""
	labels := t.baseLabels()
	labels[labelVolumeKind] = volumeKindPackage
	pvcName := packagePVCName(t.ComponentID, vol.Name)
	pvName := packagePVName(t.ComponentID, vol.Name)
	annotations := map[string]string{annotationManaged: managedByValue}

	pv := &corev1.PersistentVolume{
		ObjectMeta: metav1.ObjectMeta{Name: pvName, Labels: labels, Annotations: annotations},
		Spec: corev1.PersistentVolumeSpec{
			Capacity:                      corev1.ResourceList{corev1.ResourceStorage: capacity},
			AccessModes:                   []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
			PersistentVolumeReclaimPolicy: corev1.PersistentVolumeReclaimRetain,
			// 显式置空 StorageClass，避免被集群默认的 cbs 接管
			StorageClassName: emptyClass,
			MountOptions:     append([]string(nil), pluginconfig.SandboxNFSMountOptions...),
			PersistentVolumeSource: corev1.PersistentVolumeSource{
				NFS: &corev1.NFSVolumeSource{Server: nfs.Server, Path: nfs.Path},
			},
			ClaimRef: &corev1.ObjectReference{Namespace: t.Namespace, Name: pvcName},
		},
	}
	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: pvcName, Namespace: t.Namespace, Labels: labels, Annotations: annotations},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteMany},
			StorageClassName: &emptyClass,
			VolumeName:       pvName,
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{corev1.ResourceStorage: capacity},
			},
		},
	}
	return pv, pvc, nil
}

func toAnyMap(m map[string]string) map[string]any {
	result := make(map[string]any, len(m))
	for k, v := range m {
		result[k] = v
	}
	return result
}

func stringsToAny(values []string) []any {
	result := make([]any, 0, len(values))
	for _, v := range values {
		result = append(result, v)
	}
	return result
}

// sortedInstances 按序号标签升序排列实例。
func sortedInstances(items []unstructured.Unstructured) []unstructured.Unstructured {
	sort.SliceStable(items, func(i, j int) bool {
		return instanceIndex(&items[i]) < instanceIndex(&items[j])
	})
	return items
}

// instanceIndex 读取实例序号标签，缺失或非法返回 -1。
func instanceIndex(obj *unstructured.Unstructured) int {
	index, err := strconv.Atoi(obj.GetLabels()[labelIndex])
	if err != nil {
		return -1
	}
	return index
}
