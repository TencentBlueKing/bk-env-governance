// Package namespace 提供 Kubernetes Namespace 插件实现。
//
// 本插件管理 K8S 原生 Namespace 资源，支持创建、删除、获取、导入和健康检查。
// 不支持更新操作（Namespace 一般不需要更新，主要通过标签/注解在创建时配置）。
package namespace

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"go.uber.org/zap"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bcs"
)

const (
	// bkenvManagedByAnnotation 标记资源由 bkenv 纳管的 annotation key。
	bkenvManagedByAnnotation = "bkenv.tencent.com/managed-by"
	// bkenvManagedByValue bkenv 纳管 annotation 的固定值。
	bkenvManagedByValue = "bk-env-governance"
	// bcsCreatorAnnotation BCS 共享集群准入校验创建人的 annotation key。
	bcsCreatorAnnotation = "io.tencent.bcs.creator"
	// bcsProjectCodeAnnotation BCS 共享集群准入校验项目归属的 annotation key。
	bcsProjectCodeAnnotation = "io.tencent.bcs.projectcode"
)

// K8SClientFactory K8S 客户端工厂接口
type K8SClientFactory interface {
	GetClientset(ctx context.Context, clusterID string) (kubernetes.Interface, error)
}

// sharedClusterLister 列出 BCS 共享集群。
type sharedClusterLister interface {
	ListSharedClusters(ctx context.Context) ([]bcs.SharedCluster, error)
}

// namespacePlugin Namespace 插件实现
// 嵌入 BasePlugin 提供通用元数据和默认实现
type namespacePlugin struct {
	*plugin.BasePlugin
	clientFactory         K8SClientFactory
	sharedClusters        sharedClusterLister
	logger                *zap.Logger
	allowSharedClusterIDs []string
}

// Option 配置 Namespace 插件。
type Option func(*namespacePlugin)

// WithAllowSharedClusterIDs 设置允许创建 Namespace 的共享集群 ID。
func WithAllowSharedClusterIDs(ids []string) Option {
	return func(p *namespacePlugin) {
		p.allowSharedClusterIDs = ids
	}
}

// New 创建 Namespace 插件实例。
func New(
	clientFactory K8SClientFactory,
	sharedClusters sharedClusterLister,
	logger *zap.Logger,
	opts ...Option,
) plugin.Plugin {
	tmpl := namespaceTemplate()
	p := &namespacePlugin{
		BasePlugin:     plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeNamespace, tmpl),
		clientFactory:  clientFactory,
		sharedClusters: sharedClusters,
		logger:         logger,
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

// EnrichConfig 补全隐藏字段：Create 时在 creator 为空时写入操作人；
// shared 模式用执行上下文覆盖 bcs_project_code。
func (p *namespacePlugin) EnrichConfig(
	action types.ActionType,
	config map[string]any,
	actx plugin.ActionContext,
) {
	if action == types.ActionCreate {
		plugin.InjectStringIfEmpty(config, "creator", actx.Operator)
	}
	if clusterMode, _ := config["cluster_mode"].(string); clusterMode == types.ClusterModeShared {
		config["bcs_project_code"] = actx.RequestContext["bcs_project_code"]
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
		if clusterMode, _ := rawConfig["cluster_mode"].(string); clusterMode != "" {
			return nil, types.ErrValidation("cluster_mode", "imported namespace does not support cluster_mode")
		}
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
	if err := p.validateManagedCreateConfig(ctx, config); err != nil {
		return nil, err
	}
	name, err := resolveNamespaceName(config)
	if err != nil {
		return nil, err
	}
	config.Name = name

	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return nil, err
	}

	existing, err := clientset.CoreV1().Namespaces().Get(ctx, config.Name, metav1.GetOptions{})
	if err == nil {
		p.logger.Info("namespace already exists, skipping create",
			zap.String("cluster_id", config.ClusterID),
			zap.String("name", config.Name),
		)
		return p.toOutputIfManaged(existing)
	}
	if errors.IsForbidden(err) {
		p.logger.Info("namespace existence precheck forbidden, continuing create",
			zap.String("cluster_id", config.ClusterID),
			zap.String("name", config.Name),
			zap.Error(err),
		)
	} else if !errors.IsNotFound(err) {
		return nil, types.ErrInternal(fmt.Errorf("failed to check namespace existence before create: %w", err))
	}

	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:        config.Name,
			Labels:      config.Labels,
			Annotations: managedAnnotations(config),
		},
	}

	p.logger.Info("creating namespace",
		zap.String("cluster_id", config.ClusterID),
		zap.String("name", config.Name),
	)

	created, err := clientset.CoreV1().Namespaces().Create(ctx, ns, metav1.CreateOptions{})
	if err != nil {
		if errors.IsAlreadyExists(err) {
			return p.resolveCreateConflict(ctx, clientset, config)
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

// resolveCreateConflict 处理 Create 撞上同名命名空间：重新读取归属，仅本平台纳管的才按幂等成功返回。
func (p *namespacePlugin) resolveCreateConflict(
	ctx context.Context,
	clientset kubernetes.Interface,
	config types.NamespaceConfig,
) (any, error) {
	existing, err := clientset.CoreV1().Namespaces().Get(ctx, config.Name, metav1.GetOptions{})
	if err != nil {
		// Create 已确认同名存在；Get 被拒无法核对应归属，拒绝接管。
		if errors.IsForbidden(err) {
			return nil, types.NewPluginError(
				types.ErrCodeResourceNotOwned,
				fmt.Sprintf(
					"Namespace '%s' already exists but is not visible (Forbidden); "+
						"cannot verify it is managed by bk-env-governance, refusing to take over",
					config.Name,
				),
				false,
			).WithDetails(err.Error())
		}
		return nil, types.ErrInternal(
			fmt.Errorf("namespace already exists but failed to get existing namespace: %w", err),
		)
	}
	p.logger.Info("namespace already exists after create attempt",
		zap.String("cluster_id", config.ClusterID),
		zap.String("name", config.Name),
	)
	return p.toOutputIfManaged(existing)
}

// Get 获取 Namespace 状态
// 从目标 K8S 集群获取 Namespace 当前状态
func (p *namespacePlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	// 解析配置
	var config types.NamespaceConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	name, err := resolveNamespaceName(config)
	if err != nil {
		return nil, err
	}
	config.Name = name

	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return nil, err
	}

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
	name, err := resolveNamespaceName(config)
	if err != nil {
		return err
	}
	config.Name = name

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
	name, err := resolveNamespaceName(config)
	if err != nil {
		return nil, err
	}
	config.Name = name

	clientset, err := p.clientFactory.GetClientset(ctx, config.ClusterID)
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
		}, nil
	}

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

func resolveNamespaceName(config types.NamespaceConfig) (string, error) {
	if config.ClusterMode != types.ClusterModeShared {
		return config.Name, nil
	}
	if config.BcsProjectCode == "" {
		return "", types.ErrValidation("bcs_project_code", "bcs_project_code is required when cluster_mode is shared")
	}
	prefix := sharedNamePrefix(config.BcsProjectCode)
	name := config.Name
	if !strings.HasPrefix(name, prefix) {
		name = prefix + name
	}
	if len(name) > 63 {
		return "", types.ErrValidation("name", "prefixed namespace name must be at most 63 characters")
	}
	return name, nil
}

func (p *namespacePlugin) validateManagedCreateConfig(ctx context.Context, config types.NamespaceConfig) error {
	// 未配置 extapi.bk_apigw 时无法判断目标集群是否为共享集群：失败关闭，不放行托管创建。
	if p.sharedClusters == nil {
		return types.ErrValidation("cluster_id", "未配置 extapi.bk_apigw，无法校验共享集群，暂不支持创建命名空间")
	}
	shared, err := p.sharedClusters.ListSharedClusters(ctx)
	if err != nil {
		return types.ErrInternal(fmt.Errorf("list shared clusters: %w", err))
	}
	isShared := slices.ContainsFunc(shared, func(c bcs.SharedCluster) bool {
		return c.ID == config.ClusterID
	})
	allowed := slices.Contains(p.allowSharedClusterIDs, config.ClusterID)

	switch config.ClusterMode {
	case "", types.ClusterModeIndependent:
		if isShared && !allowed {
			return types.ErrValidation("cluster_id", "不支持在该集群上创建命名空间")
		}
		if isShared {
			return types.ErrValidation("cluster_mode", "该集群是共享集群，请选择共享集群模式创建命名空间")
		}
		return nil
	case types.ClusterModeShared:
		if !isShared {
			return types.ErrValidation("cluster_id", "该集群不是共享集群")
		}
		if !allowed {
			return types.ErrValidation("cluster_id", "不支持在该共享集群上创建命名空间")
		}
		if config.BcsProjectCode == "" {
			return types.ErrValidation("bcs_project_code", "bcs_project_code is required when cluster_mode is shared")
		}
		if config.Creator == "" || config.Creator == auth.SystemOperator {
			return types.ErrValidation("creator", "creator must be a real user when cluster_mode is shared")
		}
		return nil
	default:
		return types.ErrValidation("cluster_mode",
			fmt.Sprintf("must be %s or %s", types.ClusterModeIndependent, types.ClusterModeShared))
	}
}

func managedAnnotations(config types.NamespaceConfig) map[string]string {
	annotations := make(map[string]string, len(config.Annotations)+3)
	for key, value := range config.Annotations {
		annotations[key] = value
	}
	annotations[bkenvManagedByAnnotation] = bkenvManagedByValue
	if config.ClusterMode == types.ClusterModeShared {
		annotations[bcsCreatorAnnotation] = config.Creator
		annotations[bcsProjectCodeAnnotation] = config.BcsProjectCode
	}
	return annotations
}

func isManagedByBkenv(annotations map[string]string) bool {
	return annotations[bkenvManagedByAnnotation] == bkenvManagedByValue
}

// toOutputIfManaged 已存在的命名空间必须带 bkenv 纳管注解才允许接管，否则拒绝返回输出。
func (p *namespacePlugin) toOutputIfManaged(ns *corev1.Namespace) (any, error) {
	if !isManagedByBkenv(ns.Annotations) {
		return nil, types.ErrResourceNotOwned("Namespace", ns.Name, "")
	}
	return p.toOutput(ns), nil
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
