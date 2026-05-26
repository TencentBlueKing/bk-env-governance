// Package etcd 提供 Kubernetes Etcd 插件实现。
package etcd

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	utilvalidation "k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/kubernetes"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	etcdComponentLabel = "component-type"
	etcdVolumeName     = "etcd-data"
	etcdDataMountPath  = "/data"

	// bkenvManagedByAnnotation 标记资源由 bkenv 纳管的 annotation key
	bkenvManagedByAnnotation = "bkenv.tencent.com/managed-by"
	// bkenvManagedByValue bkenv 纳管 annotation 的固定值
	bkenvManagedByValue = "bk-env-governance"
)

// K8SClientFactory K8S 客户端工厂接口。
type K8SClientFactory interface {
	GetClientset(ctx context.Context, clusterID string) (kubernetes.Interface, error)
}

type etcdPlugin struct {
	*plugin.BasePlugin
	clientFactory K8SClientFactory
	logger        *zap.Logger
}

// New 创建 etcd 插件实例。
func New(clientFactory K8SClientFactory, logger *zap.Logger) plugin.Plugin {
	tmpl := etcdTemplate()
	return &etcdPlugin{
		BasePlugin:    plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeEtcd, tmpl),
		clientFactory: clientFactory,
		logger:        logger,
	}
}

// Create 创建 etcd 集群（幂等）。
// 若 Service 或 StatefulSet 已存在，则执行更新操作。
func (p *etcdPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.EtcdConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := validateConfig(&config); err != nil {
		return nil, err
	}

	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return nil, err
	}

	service := buildService(&config)
	if _, err := clientset.CoreV1().Services(config.Namespace).Create(ctx, service, metav1.CreateOptions{}); err != nil {
		if !errors.IsAlreadyExists(err) {
			return nil, types.ErrInternal(fmt.Errorf("failed to create service: %w", err))
		}
		// Service 已存在，先检查归属，再执行更新
		existingSvc, getErr := clientset.CoreV1().Services(config.Namespace).Get(ctx, config.Name, metav1.GetOptions{})
		if getErr != nil {
			return nil, types.ErrInternal(fmt.Errorf("failed to get existing service: %w", getErr))
		}
		if !isManagedByBkenv(existingSvc.Annotations) {
			return nil, types.ErrResourceNotOwned("Service", config.Name, config.Namespace)
		}
		service.ResourceVersion = existingSvc.ResourceVersion
		if _, err := clientset.CoreV1().Services(config.Namespace).Update(ctx, service, metav1.UpdateOptions{}); err != nil {
			return nil, types.ErrInternal(fmt.Errorf("failed to update service: %w", err))
		}
	}

	sts := buildStatefulSet(&config)
	created, err := clientset.AppsV1().StatefulSets(config.Namespace).Create(ctx, sts, metav1.CreateOptions{})
	if err != nil {
		if !errors.IsAlreadyExists(err) {
			return nil, types.ErrInternal(fmt.Errorf("failed to create statefulset: %w", err))
		}
		// StatefulSet 已存在，先检查归属，再执行更新
		existing, getErr := clientset.AppsV1().StatefulSets(config.Namespace).Get(ctx, config.Name, metav1.GetOptions{})
		if getErr != nil {
			return nil, types.ErrInternal(fmt.Errorf("failed to get existing statefulset: %w", getErr))
		}
		if !isManagedByBkenv(existing.Annotations) {
			return nil, types.ErrResourceNotOwned("StatefulSet", config.Name, config.Namespace)
		}
		sts.ResourceVersion = existing.ResourceVersion
		updated, updateErr := clientset.AppsV1().StatefulSets(config.Namespace).Update(ctx, sts, metav1.UpdateOptions{})
		if updateErr != nil {
			return nil, types.ErrInternal(fmt.Errorf("failed to update statefulset: %w", updateErr))
		}
		created = updated
	}

	return toOutput(created, config.Namespace, config.Name), nil
}

// Get 获取 etcd 集群状态。
func (p *etcdPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.EtcdConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := validateIdentifier(&config); err != nil {
		return nil, err
	}

	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return nil, err
	}

	svc, err := clientset.CoreV1().Services(config.Namespace).Get(ctx, config.Name, metav1.GetOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			return nil, types.ErrResourceNotFound("Service", config.Name, config.Namespace)
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to get service: %w", err))
	}
	if !isManagedByBkenv(svc.Annotations) {
		return nil, types.ErrResourceNotOwned("Service", config.Name, config.Namespace)
	}

	sts, err := clientset.AppsV1().StatefulSets(config.Namespace).Get(ctx, config.Name, metav1.GetOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			return nil, types.ErrResourceNotFound("StatefulSet", config.Name, config.Namespace)
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to get statefulset: %w", err))
	}
	if !isManagedByBkenv(sts.Annotations) {
		return nil, types.ErrResourceNotOwned("StatefulSet", config.Name, config.Namespace)
	}

	return toOutput(sts, config.Namespace, config.Name), nil
}

// Delete 删除 etcd 集群及其 PVC。
func (p *etcdPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.EtcdConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := validateIdentifier(&config); err != nil {
		return nil, err
	}

	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return nil, err
	}

	// 检查 StatefulSet 归属，仅删除 bkenv 纳管的资源，非纳管资源静默跳过
	sts, stsErr := clientset.AppsV1().StatefulSets(config.Namespace).Get(ctx, config.Name, metav1.GetOptions{})
	if stsErr != nil {
		if !errors.IsNotFound(stsErr) {
			return nil, types.ErrInternal(fmt.Errorf("failed to get statefulset: %w", stsErr))
		}
		// Not Found：跳过
	} else if isManagedByBkenv(sts.Annotations) {
		if err := clientset.AppsV1().
			StatefulSets(config.Namespace).
			Delete(ctx, config.Name, metav1.DeleteOptions{}); err != nil &&
			!errors.IsNotFound(err) {
			return nil, types.ErrInternal(fmt.Errorf("failed to delete statefulset: %w", err))
		}
	}

	// 检查 Service 归属，仅删除 bkenv 纳管的资源，非纳管资源静默跳过
	svc, svcErr := clientset.CoreV1().Services(config.Namespace).Get(ctx, config.Name, metav1.GetOptions{})
	if svcErr != nil {
		if !errors.IsNotFound(svcErr) {
			return nil, types.ErrInternal(fmt.Errorf("failed to get service: %w", svcErr))
		}
		// Not Found：跳过
	} else if isManagedByBkenv(svc.Annotations) {
		if err := clientset.CoreV1().
			Services(config.Namespace).
			Delete(ctx, config.Name, metav1.DeleteOptions{}); err != nil &&
			!errors.IsNotFound(err) {
			return nil, types.ErrInternal(fmt.Errorf("failed to delete service: %w", err))
		}
	}

	return nil, nil
}

// HealthCheck 检查 etcd 集群健康状态。
func (p *etcdPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	var config types.EtcdConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := validateIdentifier(&config); err != nil {
		return nil, err
	}

	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
		}, nil
	}

	sts, err := clientset.AppsV1().StatefulSets(config.Namespace).Get(ctx, config.Name, metav1.GetOptions{})
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
		}, nil
	}
	if !isManagedByBkenv(sts.Annotations) {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: fmt.Sprintf("StatefulSet '%s' is not managed by bk-env-governance", config.Name),
		}, nil
	}

	status := deriveStatus(sts)
	result := &types.HealthCheckResult{
		Healthy: status.Ready,
		Status:  "unhealthy",
		Message: status.Message,
		Details: map[string]string{
			"ready_replicas": fmt.Sprintf("%d", sts.Status.ReadyReplicas),
			"replicas":       fmt.Sprintf("%d", derefReplicas(sts.Spec.Replicas)),
		},
	}
	if status.Ready {
		result.Status = "healthy"
	}
	return result, nil
}

func validateIdentifier(config *types.EtcdConfig) error {
	if config.ClusterID == "" {
		return types.ErrValidation("cluster_id", "cluster_id is required")
	}
	if config.Namespace == "" {
		return types.ErrValidation("namespace", "namespace is required")
	}
	if config.Name == "" {
		return types.ErrValidation("name", "name is required")
	}
	if errs := utilvalidation.IsDNS1123Subdomain(config.Name); len(errs) > 0 {
		return types.ErrValidation("name", strings.Join(errs, "; "))
	}
	return nil
}

func validateConfig(config *types.EtcdConfig) error {
	if err := validateIdentifier(config); err != nil {
		return err
	}
	if config.Replicas != 1 && config.Replicas != 3 && config.Replicas != 5 {
		return types.ErrValidation("replicas", "replicas must be one of 1, 3, 5")
	}
	if config.StorageSize == "" {
		return types.ErrValidation("storage_size", "storage_size is required")
	}
	if _, err := resource.ParseQuantity(config.StorageSize); err != nil {
		return types.ErrValidation("storage_size", "storage_size must be a valid Kubernetes quantity")
	}
	if config.Image == "" {
		return types.ErrValidation("image", "image is required")
	}
	return nil
}

func buildService(config *types.EtcdConfig) *corev1.Service {
	labels := componentLabels(config.Name)
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:        config.Name,
			Namespace:   config.Namespace,
			Labels:      labels,
			Annotations: managedAnnotations(),
		},
		Spec: corev1.ServiceSpec{
			Type:                     corev1.ServiceTypeClusterIP,
			ClusterIP:                corev1.ClusterIPNone,
			Selector:                 labels,
			PublishNotReadyAddresses: true,
			Ports: []corev1.ServicePort{
				{Name: "etcd-client", Port: clientPort},
				{Name: "etcd-server", Port: peerPort},
				{Name: "etcd-metrics", Port: metricsPort},
			},
		},
	}
}

func buildStatefulSet(config *types.EtcdConfig) *appsv1.StatefulSet {
	labels := componentLabels(config.Name)
	container := corev1.Container{
		Name:            "etcd",
		Image:           config.Image,
		ImagePullPolicy: corev1.PullIfNotPresent,
		Ports: []corev1.ContainerPort{
			{Name: "etcd-client", ContainerPort: clientPort},
			{Name: "etcd-server", ContainerPort: peerPort},
			{Name: "etcd-metrics", ContainerPort: metricsPort},
		},
		ReadinessProbe: &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{
				HTTPGet: &corev1.HTTPGetAction{
					Path: "/readyz",
					Port: intstr.FromInt(metricsPort),
				},
			},
			InitialDelaySeconds: 10,
			PeriodSeconds:       5,
			TimeoutSeconds:      5,
			SuccessThreshold:    1,
			FailureThreshold:    30,
		},
		LivenessProbe: &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{
				HTTPGet: &corev1.HTTPGetAction{
					Path: "/livez",
					Port: intstr.FromInt(metricsPort),
				},
			},
			InitialDelaySeconds: 15,
			PeriodSeconds:       10,
			TimeoutSeconds:      5,
			FailureThreshold:    3,
		},
		Env: []corev1.EnvVar{
			{
				Name: "K8S_NAMESPACE",
				ValueFrom: &corev1.EnvVarSource{
					FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.namespace"},
				},
			},
			{
				Name: "HOSTNAME",
				ValueFrom: &corev1.EnvVarSource{
					FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.name"},
				},
			},
			{
				Name: "SERVICE_NAME",
				ValueFrom: &corev1.EnvVarSource{
					FieldRef: &corev1.ObjectFieldSelector{FieldPath: "metadata.annotations['serviceName']"},
				},
			},
			{Name: "ETCDCTL_ENDPOINTS", Value: "$(HOSTNAME).$(SERVICE_NAME):2379"},
			{Name: "URI_SCHEME", Value: "http"},
		},
		Command: []string{"/usr/local/bin/etcd"},
		Args: []string{
			"--name=$(HOSTNAME)",
			"--data-dir=/data",
			"--wal-dir=/data/wal",
			"--listen-peer-urls=$(URI_SCHEME)://0.0.0.0:2380",
			"--listen-client-urls=$(URI_SCHEME)://0.0.0.0:2379",
			"--advertise-client-urls=$(URI_SCHEME)://$(HOSTNAME).$(SERVICE_NAME):2379",
			"--initial-cluster-state=new",
			"--initial-cluster-token=etcd-$(K8S_NAMESPACE)",
			fmt.Sprintf("--initial-cluster=%s", buildInitialCluster(config.Name, config.Replicas)),
			"--initial-advertise-peer-urls=$(URI_SCHEME)://$(HOSTNAME).$(SERVICE_NAME):2380",
			"--listen-metrics-urls=http://0.0.0.0:8080",
		},
		VolumeMounts: []corev1.VolumeMount{
			{Name: etcdVolumeName, MountPath: etcdDataMountPath},
		},
	}
	if config.Resources != nil {
		container.Resources = buildResourceRequirements(config.Resources)
	}

	return &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:        config.Name,
			Namespace:   config.Namespace,
			Labels:      labels,
			Annotations: managedAnnotations(),
		},
		Spec: appsv1.StatefulSetSpec{
			PersistentVolumeClaimRetentionPolicy: &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
				WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
			},
			ServiceName:         config.Name,
			Replicas:            &config.Replicas,
			PodManagementPolicy: appsv1.ParallelPodManagement,
			UpdateStrategy: appsv1.StatefulSetUpdateStrategy{
				Type: appsv1.RollingUpdateStatefulSetStrategyType,
			},
			Selector: &metav1.LabelSelector{
				MatchLabels: labels,
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: labels,
					Annotations: map[string]string{
						"serviceName": config.Name,
					},
				},
				Spec: corev1.PodSpec{
					Affinity: &corev1.Affinity{
						PodAntiAffinity: &corev1.PodAntiAffinity{
							RequiredDuringSchedulingIgnoredDuringExecution: []corev1.PodAffinityTerm{
								{
									LabelSelector: &metav1.LabelSelector{
										MatchExpressions: []metav1.LabelSelectorRequirement{
											{
												Key:      "app",
												Operator: metav1.LabelSelectorOpIn,
												Values:   []string{config.Name},
											},
										},
									},
									TopologyKey: "kubernetes.io/hostname",
								},
							},
						},
					},
					Containers: []corev1.Container{container},
				},
			},
			VolumeClaimTemplates: []corev1.PersistentVolumeClaim{
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:   etcdVolumeName,
						Labels: labels,
					},
					Spec: corev1.PersistentVolumeClaimSpec{
						AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
						StorageClassName: storageClassNamePtr(config.StorageClassName),
						Resources: corev1.VolumeResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceStorage: resource.MustParse(config.StorageSize),
							},
						},
					},
				},
			},
		},
	}
}

// storageClassNamePtr 将字符串转换为 *string，空字符串返回 nil
func storageClassNamePtr(name string) *string {
	if name == "" {
		return nil
	}
	return &name
}

func buildResourceRequirements(cfg *types.ResourceConfig) corev1.ResourceRequirements {
	result := corev1.ResourceRequirements{}
	if cfg.Requests.CPU != "" || cfg.Requests.Memory != "" {
		result.Requests = corev1.ResourceList{}
		if cfg.Requests.CPU != "" {
			result.Requests[corev1.ResourceCPU] = resource.MustParse(cfg.Requests.CPU)
		}
		if cfg.Requests.Memory != "" {
			result.Requests[corev1.ResourceMemory] = resource.MustParse(cfg.Requests.Memory)
		}
	}
	if cfg.Limits.CPU != "" || cfg.Limits.Memory != "" {
		result.Limits = corev1.ResourceList{}
		if cfg.Limits.CPU != "" {
			result.Limits[corev1.ResourceCPU] = resource.MustParse(cfg.Limits.CPU)
		}
		if cfg.Limits.Memory != "" {
			result.Limits[corev1.ResourceMemory] = resource.MustParse(cfg.Limits.Memory)
		}
	}
	return result
}

func buildInitialCluster(name string, replicas int32) string {
	parts := make([]string, 0, replicas)
	for i := int32(0); i < replicas; i++ {
		parts = append(parts, fmt.Sprintf("%s-%d=$(URI_SCHEME)://%s-%d.$(SERVICE_NAME):2380", name, i, name, i))
	}
	return strings.Join(parts, ",")
}

// managedAnnotations 返回 bkenv 归属 annotation map。
func managedAnnotations() map[string]string {
	return map[string]string{
		bkenvManagedByAnnotation: bkenvManagedByValue,
	}
}

// isManagedByBkenv 判断 K8s 资源的 annotations 是否由 bkenv 纳管。
func isManagedByBkenv(annotations map[string]string) bool {
	return annotations[bkenvManagedByAnnotation] == bkenvManagedByValue
}

func componentLabels(name string) map[string]string {
	return map[string]string{
		"app":              name,
		etcdComponentLabel: string(types.ComponentTypeEtcd),
	}
}

func toOutput(sts *appsv1.StatefulSet, namespace, name string) *types.EtcdOutput {
	replicas := derefReplicas(sts.Spec.Replicas)
	output := &types.EtcdOutput{
		Name:               name,
		Namespace:          namespace,
		ServiceName:        name,
		HeadlessServiceDNS: fmt.Sprintf("%s.%s.svc.cluster.local", name, namespace),
		ClientPort:         clientPort,
		PeerPort:           peerPort,
		MetricsPort:        metricsPort,
		Replicas:           replicas,
		ReadyReplicas:      sts.Status.ReadyReplicas,
		MemberEndpoints:    buildMemberEndpoints(name, replicas),
		Status:             deriveStatus(sts),
	}
	return output
}

func buildMemberEndpoints(name string, replicas int32) []string {
	endpoints := make([]string, 0, replicas)
	for i := int32(0); i < replicas; i++ {
		endpoints = append(endpoints, fmt.Sprintf("%s-%d.%s:%d", name, i, name, clientPort))
	}
	return endpoints
}

func deriveStatus(sts *appsv1.StatefulSet) types.UnifiedStatus {
	replicas := derefReplicas(sts.Spec.Replicas)
	if sts.DeletionTimestamp != nil {
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   "Deleting",
			Message: "etcd statefulset is being deleted",
		}
	}
	if replicas > 0 && sts.Status.ReadyReplicas >= replicas {
		return types.UnifiedStatus{
			Ready:   true,
			Phase:   "Ready",
			Message: fmt.Sprintf("etcd has %d/%d replicas ready", sts.Status.ReadyReplicas, replicas),
		}
	}
	if sts.Status.ReadyReplicas > 0 {
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   "Degraded",
			Message: fmt.Sprintf("etcd has %d/%d replicas ready", sts.Status.ReadyReplicas, replicas),
		}
	}
	return types.UnifiedStatus{
		Ready:   false,
		Phase:   "Progressing",
		Message: fmt.Sprintf("etcd has %d/%d replicas ready", sts.Status.ReadyReplicas, replicas),
	}
}

func derefReplicas(replicas *int32) int32 {
	if replicas == nil {
		return 0
	}
	return *replicas
}
