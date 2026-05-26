// Package localcluster 提供本地 K8s 集群插件实现。
//
// 通过 kubeconfig 直连本地 K8s 集群，无需依赖 BCS API。
// Provider=local, ComponentType=cluster。
package localcluster

import (
	"context"
	"fmt"

	"go.uber.org/zap"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/cluster"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// K8sClientBuilder K8s 客户端构建器接口（便于测试注入 mock）
type K8sClientBuilder func(kubeconfig string) (kubernetes.Interface, error)

// localClusterPlugin 本地 K8s 集群插件
// 通过 kubeconfig 连接本地集群，支持导入和健康检查
type localClusterPlugin struct {
	*plugin.BasePlugin
	logger        *zap.Logger
	clientBuilder K8sClientBuilder
}

// New 创建本地集群插件实例
func New(logger *zap.Logger) plugin.Plugin {
	tmpl := localClusterTemplate()
	return &localClusterPlugin{
		BasePlugin:    plugin.NewBasePlugin(types.ProviderLocal, types.ComponentTypeCluster, tmpl),
		logger:        logger,
		clientBuilder: defaultClientBuilder,
	}
}

func defaultClientBuilder(kubeconfig string) (kubernetes.Interface, error) {
	restConfig, err := clientcmd.RESTConfigFromKubeConfig([]byte(kubeconfig))
	if err != nil {
		return nil, fmt.Errorf("failed to parse kubeconfig: %w", err)
	}
	return kubernetes.NewForConfig(restConfig)
}

// parseLocalConfig 解析并校验本地集群配置
func parseLocalConfig(rawConfig map[string]interface{}) (*types.LocalClusterConfig, error) {
	var config types.LocalClusterConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if config.KubeConfig == "" {
		return nil, types.ErrValidation("kubeconfig", "kubeconfig is required")
	}
	return &config, nil
}

// resolveClusterIdentity 从 kubeconfig 中解析 clusterID 和 clusterName
func resolveClusterIdentity(config *types.LocalClusterConfig) (clusterID, clusterName string, err error) {
	apiConfig, err := clientcmd.Load([]byte(config.KubeConfig))
	if err != nil {
		return "", "", err
	}
	clusterID = apiConfig.CurrentContext
	clusterName = config.ClusterName
	if clusterName == "" {
		clusterName = clusterID
	}
	return clusterID, clusterName, nil
}

// Create 通过 kubeconfig 导入本地 K8s 集群
func (p *localClusterPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	config, err := parseLocalConfig(rawConfig)
	if err != nil {
		return nil, err
	}

	client, err := p.clientBuilder(config.KubeConfig)
	if err != nil {
		return nil, types.ErrClusterUnreachable("local", fmt.Errorf("failed to build k8s client: %w", err))
	}

	serverVersion, err := client.Discovery().ServerVersion()
	if err != nil {
		return nil, types.ErrClusterUnreachable("local", fmt.Errorf("failed to get server version: %w", err))
	}

	clusterID, clusterName, err := resolveClusterIdentity(config)
	if err != nil {
		return nil, types.ErrValidation("kubeconfig", "failed to parse kubeconfig structure: "+err.Error())
	}

	p.logger.Info("local cluster imported",
		zap.String("cluster_id", clusterID),
		zap.String("cluster_name", clusterName),
		zap.String("server_version", serverVersion.GitVersion),
	)

	return &types.ClusterOutput{
		ClusterID:   clusterID,
		ClusterName: clusterName,
		Provider:    "local",
		Region:      "local",
		Status: types.UnifiedStatus{
			Ready:   true,
			Phase:   "RUNNING",
			Message: fmt.Sprintf("connected to local cluster (k8s %s)", serverVersion.GitVersion),
		},
	}, nil
}

// Get 获取本地集群信息
// 不可达时返回 UNREACHABLE 状态（而非 error），保证上层可以拿到 output 做状态展示
func (p *localClusterPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	config, err := parseLocalConfig(rawConfig)
	if err != nil {
		return nil, err
	}

	clusterID, clusterName, err := resolveClusterIdentity(config)
	if err != nil {
		return nil, err
	}

	client, err := p.clientBuilder(config.KubeConfig)
	if err != nil {
		return &types.ClusterOutput{
			ClusterID: clusterID, ClusterName: clusterName, Provider: "local", Region: "local",
			Status: types.UnifiedStatus{Ready: false, Phase: "UNREACHABLE", Message: err.Error()},
		}, nil
	}

	version, err := client.Discovery().ServerVersion()
	if err != nil {
		return &types.ClusterOutput{
			ClusterID: clusterID, ClusterName: clusterName, Provider: "local", Region: "local",
			Status: types.UnifiedStatus{Ready: false, Phase: "UNREACHABLE", Message: err.Error()},
		}, nil
	}

	return &types.ClusterOutput{
		ClusterID: clusterID, ClusterName: clusterName, Provider: "local", Region: "local",
		Status: types.UnifiedStatus{
			Ready: true, Phase: "RUNNING",
			Message: fmt.Sprintf("connected (k8s %s)", version.GitVersion),
		},
	}, nil
}

// Delete 解除本地集群纳管（幂等空操作）
func (p *localClusterPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	p.logger.Info("removing local cluster import")
	return nil, nil
}

// HealthCheck 检查本地集群健康状态
// 错误信息放在 HealthCheckResult 中，方法本身不返回 error
func (p *localClusterPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	config, err := parseLocalConfig(rawConfig)
	if err != nil {
		return &types.HealthCheckResult{Healthy: false, Status: "error", Message: err.Error()}, nil
	}

	client, err := p.clientBuilder(config.KubeConfig)
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false, Status: "unhealthy", Message: "cluster unreachable",
			Details: map[string]string{"error": err.Error()},
		}, nil
	}

	version, err := client.Discovery().ServerVersion()
	if err != nil {
		return &types.HealthCheckResult{
			Healthy: false, Status: "unhealthy", Message: "API server check failed",
			Details: map[string]string{"error": err.Error()},
		}, nil
	}

	return &types.HealthCheckResult{
		Healthy: true, Status: "healthy", Message: "cluster is reachable and healthy",
		Details: map[string]string{"k8s_version": version.GitVersion},
	}, nil
}

// clusterOutputSchema 集群输出 schema（与 system cluster 插件保持一致）
var clusterOutputSchema = map[string]interface{}{
	"type": "object",
	"properties": map[string]interface{}{
		"cluster_id": map[string]interface{}{
			"type":        "string",
			"description": "集群 ID",
		},
		"cluster_name": map[string]interface{}{
			"type":        "string",
			"description": "集群名称",
		},
		"provider": map[string]interface{}{
			"type":        "string",
			"description": "集群提供商",
		},
		"region": map[string]interface{}{
			"type":        "string",
			"description": "集群区域",
		},
		"status": map[string]interface{}{
			"type":        "object",
			"description": "统一状态结构",
			"properties": map[string]interface{}{
				"ready": map[string]interface{}{
					"type":        "boolean",
					"description": "资源是否就绪，上层只需判断此字段",
				},
				"phase": map[string]interface{}{
					"type":        "string",
					"description": "原生状态值",
				},
				"message": map[string]interface{}{
					"type":        "string",
					"description": "状态描述信息",
				},
				"reason": map[string]interface{}{
					"type":        "string",
					"description": "状态原因（可选，用于调试）",
				},
			},
		},
	},
}

// localClusterTemplate 返回本地集群组件模版定义
func localClusterTemplate() *plugin.TemplateDefinition {
	return plugin.BuildTemplateDefinition(
		cluster.ClusterTemplateMeta,
		plugin.ProviderTemplateExt{
			Provider:  types.ProviderLocal,
			ExtraTags: []string{"local", "kubeconfig"},
		},
		map[types.InstanceType]*plugin.InstanceTypeDefinition{
			types.InstanceTypeImported: {
				Title:       "导入本地集群",
				Description: "通过 kubeconfig 导入本地 K8s 集群",
				Lifecycle: &plugin.UnifiedLifecycle{
					Create: &plugin.ActionDefinitionV2{
						Action:         "create",
						Description:    "通过 kubeconfig 导入本地 K8s 集群",
						TimeoutSeconds: 60,
						RetryCount:     3,
						InputSchema: map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"kubeconfig": map[string]interface{}{
									"type":        "string",
									"description": "K8s kubeconfig 文件内容（YAML 字符串）",
								},
								"cluster_name": map[string]interface{}{
									"type":        "string",
									"description": "集群名称（可选，为空时从 kubeconfig current-context 推导）",
								},
							},
							"required": []string{"kubeconfig"},
						},
						OutputSchema: clusterOutputSchema,
					},
					Delete: &plugin.ActionDefinitionV2{
						Action:         "delete",
						Description:    "解除本地集群纳管",
						TimeoutSeconds: 60,
						RetryCount:     2,
						InputSchema: map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"kubeconfig": map[string]interface{}{
									"type":        "string",
									"description": "K8s kubeconfig 文件内容",
								},
							},
							"required": []string{"kubeconfig"},
						},
					},
					Get: &plugin.ActionDefinitionV2{
						Action:         "get",
						Description:    "获取本地集群信息",
						TimeoutSeconds: 30,
						RetryCount:     1,
						InputSchema: map[string]interface{}{
							"type": "object",
							"properties": map[string]interface{}{
								"kubeconfig": map[string]interface{}{
									"type":        "string",
									"description": "K8s kubeconfig 文件内容",
								},
							},
							"required": []string{"kubeconfig"},
						},
						OutputSchema: clusterOutputSchema,
					},
					HealthCheck: &plugin.ActionDefinitionV2{
						Action:         "health_check",
						Description:    "检查本地集群健康状态",
						TimeoutSeconds: 30,
						RetryCount:     1,
					},
				},
			},
		},
	)
}
