// Package mysql 提供 MySQL 插件实现。
// 基于 Kubernetes 原生 StatefulSet + Service 部署 MySQL 单实例。
package mysql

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
	utilvalidation "k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/kubernetes"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	mysqlComponentLabel = "component-type"
	mysqlVolumeName     = "mysql-data"
	mysqlDataMountPath  = "/var/lib/mysql"

	// bkenvManagedByAnnotation 标记资源由 bkenv 纳管的 annotation key
	bkenvManagedByAnnotation = "bkenv.tencent.com/managed-by"
	// bkenvManagedByValue bkenv 纳管 annotation 的固定值
	bkenvManagedByValue = "bk-env-governance"
)

// K8SClientFactory K8S 客户端工厂接口。
type K8SClientFactory interface {
	GetClientset(ctx context.Context, clusterID string) (kubernetes.Interface, error)
}

type mysqlPlugin struct {
	*plugin.BasePlugin
	clientFactory K8SClientFactory
	logger        *zap.Logger
}

// New 创建 MySQL 插件实例。
func New(clientFactory K8SClientFactory, logger *zap.Logger) plugin.Plugin {
	tmpl := mysqlTemplate()
	return &mysqlPlugin{
		BasePlugin:    plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeMySQL, tmpl),
		clientFactory: clientFactory,
		logger:        logger,
	}
}

// Create 创建 MySQL 实例（幂等）。
// 若 Service 或 StatefulSet 已存在，则检查归属后执行更新操作。
func (p *mysqlPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.MySQLConfig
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

	svc := buildService(&config)
	if _, err := clientset.CoreV1().Services(config.Namespace).Create(ctx, svc, metav1.CreateOptions{}); err != nil {
		if !errors.IsAlreadyExists(err) {
			return nil, types.ErrInternal(fmt.Errorf("failed to create service: %w", err))
		}
		existingSvc, getErr := clientset.CoreV1().Services(config.Namespace).Get(ctx, config.Name, metav1.GetOptions{})
		if getErr != nil {
			return nil, types.ErrInternal(fmt.Errorf("failed to get existing service: %w", getErr))
		}
		if !isManagedByBkenv(existingSvc.Annotations) {
			return nil, types.ErrResourceNotOwned("Service", config.Name, config.Namespace)
		}
		svc.ResourceVersion = existingSvc.ResourceVersion
		if _, err := clientset.CoreV1().Services(config.Namespace).Update(ctx, svc, metav1.UpdateOptions{}); err != nil {
			return nil, types.ErrInternal(fmt.Errorf("failed to update service: %w", err))
		}
	}

	sts, err := buildStatefulSet(&config)
	if err != nil {
		return nil, err
	}
	created, err := clientset.AppsV1().StatefulSets(config.Namespace).Create(ctx, sts, metav1.CreateOptions{})
	if err != nil {
		if !errors.IsAlreadyExists(err) {
			return nil, types.ErrInternal(fmt.Errorf("failed to create statefulset: %w", err))
		}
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

	return toOutput(created, config.Namespace, config.Name, effectivePort(&config)), nil
}

// Get 获取 MySQL 实例状态。
func (p *mysqlPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.MySQLConfig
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

	port := defaultMySQLPort
	for _, p := range svc.Spec.Ports {
		if p.Name == "mysql" {
			port = p.Port
			break
		}
	}
	return toOutput(sts, config.Namespace, config.Name, port), nil
}

// Delete 删除 MySQL 实例。
func (p *mysqlPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.MySQLConfig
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

// HealthCheck 检查 MySQL 实例健康状态。
func (p *mysqlPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	var config types.MySQLConfig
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

// ==================== 验证 ====================

func validateIdentifier(config *types.MySQLConfig) error {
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

func validateConfig(config *types.MySQLConfig) error {
	if err := validateIdentifier(config); err != nil {
		return err
	}
	if config.Username == "" {
		return types.ErrValidation("username", "username is required")
	}
	if config.Password == "" {
		return types.ErrValidation("password", "password is required")
	}
	if config.Database == "" {
		return types.ErrValidation("database", "database is required")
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

// ==================== 构建 K8S 资源 ====================

func buildService(config *types.MySQLConfig) *corev1.Service {
	lbls := componentLabels(config.Name)
	port := effectivePort(config)
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{
			Name:        config.Name,
			Namespace:   config.Namespace,
			Labels:      lbls,
			Annotations: managedAnnotations(),
		},
		Spec: corev1.ServiceSpec{
			Type:                     corev1.ServiceTypeClusterIP,
			ClusterIP:                corev1.ClusterIPNone,
			Selector:                 lbls,
			PublishNotReadyAddresses: true,
			Ports: []corev1.ServicePort{
				{Name: "mysql", Port: port},
			},
		},
	}
}

func buildStatefulSet(config *types.MySQLConfig) (*appsv1.StatefulSet, error) {
	lbls := componentLabels(config.Name)
	port := effectivePort(config)
	replicas := int32(1)

	container := corev1.Container{
		Name:            "mysql",
		Image:           config.Image,
		ImagePullPolicy: corev1.PullIfNotPresent,
		Ports: []corev1.ContainerPort{
			{Name: "mysql", ContainerPort: port},
		},
		Env: []corev1.EnvVar{
			{Name: "MYSQL_ROOT_PASSWORD", Value: config.Password},
			{Name: "MYSQL_USER", Value: config.Username},
			{Name: "MYSQL_PASSWORD", Value: config.Password},
			{Name: "MYSQL_DATABASE", Value: config.Database},
		},
		ReadinessProbe: &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{
				Exec: &corev1.ExecAction{
					Command: []string{"mysqladmin", "ping", "-h", "127.0.0.1"},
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
				Exec: &corev1.ExecAction{
					Command: []string{"mysqladmin", "ping", "-h", "127.0.0.1"},
				},
			},
			InitialDelaySeconds: 30,
			PeriodSeconds:       10,
			TimeoutSeconds:      5,
			FailureThreshold:    3,
		},
		VolumeMounts: []corev1.VolumeMount{
			{Name: mysqlVolumeName, MountPath: mysqlDataMountPath},
		},
	}
	if config.Resources != nil {
		res, err := buildResourceRequirements(config.Resources)
		if err != nil {
			return nil, err
		}
		container.Resources = res
	}

	storageQty, err := resource.ParseQuantity(config.StorageSize)
	if err != nil {
		return nil, types.ErrValidation(
			"storage_size",
			fmt.Sprintf("storage_size must be a valid Kubernetes quantity: %v", err),
		)
	}

	return &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:        config.Name,
			Namespace:   config.Namespace,
			Labels:      lbls,
			Annotations: managedAnnotations(),
		},
		Spec: appsv1.StatefulSetSpec{
			PersistentVolumeClaimRetentionPolicy: &appsv1.StatefulSetPersistentVolumeClaimRetentionPolicy{
				WhenDeleted: appsv1.DeletePersistentVolumeClaimRetentionPolicyType,
			},
			ServiceName: config.Name,
			Replicas:    &replicas,
			UpdateStrategy: appsv1.StatefulSetUpdateStrategy{
				Type: appsv1.RollingUpdateStatefulSetStrategyType,
			},
			Selector: &metav1.LabelSelector{
				MatchLabels: lbls,
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: lbls,
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{container},
				},
			},
			VolumeClaimTemplates: []corev1.PersistentVolumeClaim{
				{
					ObjectMeta: metav1.ObjectMeta{
						Name:   mysqlVolumeName,
						Labels: lbls,
					},
					Spec: corev1.PersistentVolumeClaimSpec{
						AccessModes:      []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
						StorageClassName: storageClassNamePtr(config.StorageClassName),
						Resources: corev1.VolumeResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceStorage: storageQty,
							},
						},
					},
				},
			},
		},
	}, nil
}

// ==================== 辅助函数 ====================

func effectivePort(config *types.MySQLConfig) int32 {
	if config.Port > 0 {
		return config.Port
	}
	return defaultMySQLPort
}

func storageClassNamePtr(name string) *string {
	if name == "" {
		return nil
	}
	return &name
}

func buildResourceRequirements(cfg *types.ResourceConfig) (corev1.ResourceRequirements, error) {
	result := corev1.ResourceRequirements{}
	if cfg.Requests.CPU != "" || cfg.Requests.Memory != "" {
		result.Requests = corev1.ResourceList{}
		if cfg.Requests.CPU != "" {
			qty, err := resource.ParseQuantity(cfg.Requests.CPU)
			if err != nil {
				return result, types.ErrValidation("resources.requests.cpu", fmt.Sprintf("invalid cpu quantity: %v", err))
			}
			result.Requests[corev1.ResourceCPU] = qty
		}
		if cfg.Requests.Memory != "" {
			qty, err := resource.ParseQuantity(cfg.Requests.Memory)
			if err != nil {
				return result, types.ErrValidation("resources.requests.memory", fmt.Sprintf("invalid memory quantity: %v", err))
			}
			result.Requests[corev1.ResourceMemory] = qty
		}
	}
	if cfg.Limits.CPU != "" || cfg.Limits.Memory != "" {
		result.Limits = corev1.ResourceList{}
		if cfg.Limits.CPU != "" {
			qty, err := resource.ParseQuantity(cfg.Limits.CPU)
			if err != nil {
				return result, types.ErrValidation("resources.limits.cpu", fmt.Sprintf("invalid cpu quantity: %v", err))
			}
			result.Limits[corev1.ResourceCPU] = qty
		}
		if cfg.Limits.Memory != "" {
			qty, err := resource.ParseQuantity(cfg.Limits.Memory)
			if err != nil {
				return result, types.ErrValidation("resources.limits.memory", fmt.Sprintf("invalid memory quantity: %v", err))
			}
			result.Limits[corev1.ResourceMemory] = qty
		}
	}
	return result, nil
}

func managedAnnotations() map[string]string {
	return map[string]string{
		bkenvManagedByAnnotation: bkenvManagedByValue,
	}
}

func isManagedByBkenv(annotations map[string]string) bool {
	return annotations[bkenvManagedByAnnotation] == bkenvManagedByValue
}

func componentLabels(name string) map[string]string {
	return map[string]string{
		"app":               name,
		mysqlComponentLabel: string(types.ComponentTypeMySQL),
	}
}

func toOutput(sts *appsv1.StatefulSet, namespace, name string, port int32) *types.MySQLOutput {
	replicas := derefReplicas(sts.Spec.Replicas)
	return &types.MySQLOutput{
		Name:          name,
		Namespace:     namespace,
		Host:          fmt.Sprintf("%s.%s.svc.cluster.local", name, namespace),
		ServiceName:   name,
		ServiceDNS:    fmt.Sprintf("%s.%s.svc.cluster.local", name, namespace),
		Port:          port,
		Replicas:      replicas,
		ReadyReplicas: sts.Status.ReadyReplicas,
		Status:        deriveStatus(sts),
	}
}

func deriveStatus(sts *appsv1.StatefulSet) types.UnifiedStatus {
	replicas := derefReplicas(sts.Spec.Replicas)
	if sts.DeletionTimestamp != nil {
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   "Deleting",
			Message: "mysql statefulset is being deleted",
		}
	}
	if replicas > 0 && sts.Status.ReadyReplicas >= replicas {
		return types.UnifiedStatus{
			Ready:   true,
			Phase:   "Ready",
			Message: fmt.Sprintf("mysql has %d/%d replicas ready", sts.Status.ReadyReplicas, replicas),
		}
	}
	if sts.Status.ReadyReplicas > 0 {
		return types.UnifiedStatus{
			Ready:   false,
			Phase:   "Degraded",
			Message: fmt.Sprintf("mysql has %d/%d replicas ready", sts.Status.ReadyReplicas, replicas),
		}
	}
	return types.UnifiedStatus{
		Ready:   false,
		Phase:   "Progressing",
		Message: fmt.Sprintf("mysql has %d/%d replicas ready", sts.Status.ReadyReplicas, replicas),
	}
}

func derefReplicas(replicas *int32) int32 {
	if replicas == nil {
		return 0
	}
	return *replicas
}
