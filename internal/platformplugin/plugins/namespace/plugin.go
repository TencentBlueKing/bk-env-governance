// Package namespace 提供 Kubernetes Namespace 插件实现。
//
// 本插件管理 K8S 原生 Namespace 资源，支持创建、删除、获取、导入和健康检查。
// 不支持更新操作（Namespace 一般不需要更新，主要通过标签/注解在创建时配置）。
package namespace

import (
	"context"
	"fmt"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	// bkenvManagedByAnnotation 标记资源由 bkenv 纳管的 annotation key。
	bkenvManagedByAnnotation = "bkenv.tencent.com/managed-by"
	// bkenvManagedByValue bkenv 纳管 annotation 的固定值。
	bkenvManagedByValue = "bk-env-governance"
)

// K8SClientFactory K8S 客户端工厂接口
type K8SClientFactory interface {
	GetClientset(ctx context.Context, clusterID string) (kubernetes.Interface, error)
}

// namespacePlugin Namespace 插件实现
// 嵌入 BasePlugin 提供通用元数据和默认实现
type namespacePlugin struct {
	*plugin.BasePlugin
	clientFactory K8SClientFactory
	logger        *zap.Logger
}

// New 创建 Namespace 插件实例
// 参数：
//   - clientFactory: K8S 客户端工厂，用于获取集群连接
//   - logger: 日志记录器
//
// 返回实现 plugin.Plugin 接口的插件实例
func New(clientFactory K8SClientFactory, logger *zap.Logger) plugin.Plugin {
	tmpl := namespaceTemplate()
	return &namespacePlugin{
		BasePlugin:    plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeNamespace, tmpl),
		clientFactory: clientFactory,
		logger:        logger,
	}
}

// ==================== 资源操作实现 ====================

// Create 创建或导入 Namespace（按 instance_type 分支）
// imported + create → 验证已有命名空间存在（等同于 Get）
// managed  + create → 创建新命名空间（幂等，已存在则返回现有）
func (p *namespacePlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	instanceType := ""
	if v, ok := rawConfig["instance_type"]; ok {
		if s, ok := v.(string); ok {
			instanceType = s
		}
	}

	if instanceType == string(types.InstanceTypeImported) {
		// imported: 验证存在，等同于 Get
		return p.Get(ctx, rawConfig)
	}

	// managed（或默认）: 真实创建
	return p.createManaged(ctx, rawConfig)
}

// createManaged 创建托管命名空间
func (p *namespacePlugin) createManaged(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.NamespaceConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return nil, err
	}

	existing, err := clientset.CoreV1().Namespaces().Get(ctx, config.Name, metav1.GetOptions{})
	if err == nil {
		if !isManagedByBkenv(existing.Annotations) {
			return nil, types.ErrResourceNotOwned("Namespace", config.Name, "")
		}
		p.logger.Info("namespace already exists, skipping create",
			zap.String("cluster_id", config.ClusterID),
			zap.String("name", config.Name),
		)
		return p.toOutput(existing), nil
	}
	if !errors.IsNotFound(err) {
		return nil, types.ErrInternal(fmt.Errorf("failed to check namespace existence before create: %w", err))
	}

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:        config.Name,
			Labels:      config.Labels,
			Annotations: managedAnnotations(config.Annotations),
		},
	}

	p.logger.Info("creating namespace",
		zap.String("cluster_id", config.ClusterID),
		zap.String("name", config.Name),
	)

	created, err := clientset.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
	if err != nil {
		if errors.IsAlreadyExists(err) {
			existing, getErr := clientset.CoreV1().Namespaces().Get(ctx, config.Name, metav1.GetOptions{})
			if getErr == nil {
				p.logger.Info("namespace already exists after create attempt, treating as success",
					zap.String("cluster_id", config.ClusterID),
					zap.String("name", config.Name),
				)
				return p.toOutput(existing), nil
			}
			return nil, types.ErrInternal(
				fmt.Errorf("namespace already exists but failed to get existing namespace: %w", getErr),
			)
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to create namespace: %w", err))
	}

	p.logger.Info("namespace created",
		zap.String("cluster_id", config.ClusterID),
		zap.String("name", config.Name),
		zap.String("phase", string(created.Status.Phase)),
	)

	return p.toOutput(created), nil
}

// Get 获取 Namespace 状态
// 从目标 K8S 集群获取 Namespace 当前状态
func (p *namespacePlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	// 解析配置
	var config types.NamespaceConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	// 获取 K8S 客户端
	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return nil, err
	}

	// 获取 Namespace
	ns, err := clientset.CoreV1().Namespaces().Get(ctx, config.Name, metav1.GetOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			return nil, types.ErrResourceNotFound("Namespace", config.Name, "")
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to get namespace: %w", err))
	}

	return p.toOutput(ns), nil
}

// Delete 删除 Namespace（按 instance_type 分支）
// imported + delete → 仅解除纳管，不删除真实资源
// managed  + delete → 真正删除 K8S 命名空间
func (p *namespacePlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	instanceType := ""
	if v, ok := rawConfig["instance_type"]; ok {
		if s, ok := v.(string); ok {
			instanceType = s
		}
	}

	if instanceType == string(types.InstanceTypeImported) {
		// imported: 仅解除纳管，不删除真实资源
		p.logger.Info("unmanaging imported namespace (not deleting K8S resource)",
			zap.String("instance_type", instanceType),
		)
		return nil, nil
	}

	// managed（或默认）: 真正删除
	return nil, p.deleteManaged(ctx, rawConfig)
}

// deleteManaged 删除托管命名空间
func (p *namespacePlugin) deleteManaged(ctx context.Context, rawConfig map[string]interface{}) error {
	var config types.NamespaceConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return err
	}

	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return err
	}

	p.logger.Info("deleting namespace",
		zap.String("cluster_id", config.ClusterID),
		zap.String("name", config.Name),
	)

	existing, err := clientset.CoreV1().Namespaces().Get(ctx, config.Name, metav1.GetOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			p.logger.Info("namespace not found, treating as deleted",
				zap.String("cluster_id", config.ClusterID),
				zap.String("name", config.Name),
			)
			return nil
		}
		return types.ErrInternal(fmt.Errorf("failed to get namespace before delete: %w", err))
	}
	if !isManagedByBkenv(existing.Annotations) {
		p.logger.Info("namespace is not managed by bk-env-governance, skipping delete",
			zap.String("cluster_id", config.ClusterID),
			zap.String("name", config.Name),
		)
		return nil
	}

	err = clientset.CoreV1().Namespaces().Delete(ctx, config.Name, metav1.DeleteOptions{})
	if err != nil {
		if errors.IsNotFound(err) {
			p.logger.Info("namespace not found, treating as deleted",
				zap.String("cluster_id", config.ClusterID),
				zap.String("name", config.Name),
			)
			return nil
		}
		return types.ErrInternal(fmt.Errorf("failed to delete namespace: %w", err))
	}

	p.logger.Info("namespace deleted",
		zap.String("cluster_id", config.ClusterID),
		zap.String("name", config.Name),
	)

	return nil
}

// HealthCheck 健康检查
// 检查 Namespace 的状态（Active 为健康）
func (p *namespacePlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	// 解析配置
	var config types.NamespaceConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	// 获取 K8S 客户端
	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
		}, nil
	}

	// 获取 Namespace
	ns, err := clientset.CoreV1().Namespaces().Get(ctx, config.Name, metav1.GetOptions{})
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
		}, nil
	}

	// 检查 Namespace 状态
	if ns.Status.Phase == corev1.NamespaceActive {
		return &types.HealthCheckResult{
			Healthy: true,
			Status:  "healthy",
			Message: "Namespace is active",
			Details: map[string]string{
				"phase": string(ns.Status.Phase),
			},
		}, nil
	}

	return &types.HealthCheckResult{
		Healthy: false,
		Status:  "unhealthy",
		Message: fmt.Sprintf("Namespace is in %s phase", ns.Status.Phase),
		Details: map[string]string{
			"phase": string(ns.Status.Phase),
		},
	}, nil
}

// ==================== 辅助方法 ====================

func managedAnnotations(existing map[string]string) map[string]string {
	annotations := make(map[string]string, len(existing)+1)
	for key, value := range existing {
		annotations[key] = value
	}
	annotations[bkenvManagedByAnnotation] = bkenvManagedByValue
	return annotations
}

func isManagedByBkenv(annotations map[string]string) bool {
	return annotations[bkenvManagedByAnnotation] == bkenvManagedByValue
}

// toOutput 转换 K8S Namespace 对象为输出格式
func (p *namespacePlugin) toOutput(ns *corev1.Namespace) *types.NamespaceOutput {
	// 构建统一状态
	phase := string(ns.Status.Phase)
	ready := ns.Status.Phase == corev1.NamespaceActive
	message := ""
	if ready {
		message = "Namespace is active"
	} else {
		message = fmt.Sprintf("Namespace is in %s phase", phase)
	}

	return &types.NamespaceOutput{
		Name:              ns.Name,
		CreationTimestamp: ns.CreationTimestamp.Format("2006-01-02T15:04:05Z"),
		Status: types.UnifiedStatus{
			Ready:   ready,
			Phase:   phase,
			Message: message,
		},
	}
}

// ==================== Update 覆盖（不支持） ====================

// Update 不支持，使用 BasePlugin 默认实现（返回 ErrOperationNotSupported）
