// Package cluster 提供 BCS 集群插件实现。
//
// 本插件管理 BCS 集群资源的导入、托管创建和验证。
package cluster

import (
	"context"
	"fmt"
	"strings"

	"go.uber.org/zap"
	"k8s.io/client-go/kubernetes"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/bcs"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// BCSClient BCS 客户端接口
// 用于获取集群信息和 K8S 客户端
type BCSClient interface {
	// CreateCluster 创建 BCS 托管集群
	CreateCluster(ctx context.Context, req *bcs.CreateClusterRequest) (*bcs.CreateClusterResponse, error)
	// GetClusterInfo 获取集群信息
	GetClusterInfo(ctx context.Context, clusterID string) (*bcs.ClusterInfo, error)
	// K8sClient 获取 kubernetes clientset（返回 Interface 以支持 mock 测试）
	K8sClient(clusterID string) (kubernetes.Interface, error)
}

// BCSClientAdapter 适配器，将 bcs.Client 适配为 cluster.BCSClient
type BCSClientAdapter struct {
	client bcs.Client
}

// NewBCSClientAdapter 创建 BCS 客户端适配器
func NewBCSClientAdapter(client bcs.Client) BCSClient {
	return &BCSClientAdapter{client: client}
}

// CreateCluster 创建 BCS 托管集群
func (a *BCSClientAdapter) CreateCluster(
	ctx context.Context,
	req *bcs.CreateClusterRequest,
) (*bcs.CreateClusterResponse, error) {
	return a.client.CreateCluster(ctx, req)
}

// GetClusterInfo 获取集群信息
func (a *BCSClientAdapter) GetClusterInfo(ctx context.Context, clusterID string) (*bcs.ClusterInfo, error) {
	return a.client.GetClusterInfo(ctx, clusterID)
}

// K8sClient 获取 kubernetes clientset
func (a *BCSClientAdapter) K8sClient(clusterID string) (kubernetes.Interface, error) {
	return a.client.K8sClient(clusterID)
}

// clusterPlugin BCS 集群插件实现
// 嵌入 BasePlugin 提供通用元数据和默认实现
type clusterPlugin struct {
	*plugin.BasePlugin
	bcsClient BCSClient
	logger    *zap.Logger
}

// New 创建 BCS 集群插件实例
// 参数：
//   - bcsClient: BCS 客户端，用于获取集群信息和 K8S 连接
//   - logger: 日志记录器
//
// 返回实现 plugin.Plugin 接口的插件实例
func New(bcsClient BCSClient, logger *zap.Logger) plugin.Plugin {
	tmpl := clusterTemplate()
	return &clusterPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeCluster, tmpl),
		bcsClient:  bcsClient,
		logger:     logger,
	}
}

func (p *clusterPlugin) EnrichConfig(
	action types.ActionType,
	config map[string]interface{},
	actx plugin.ActionContext,
) {
	if action != types.ActionCreate {
		return
	}
	instanceType, _ := config["instance_type"].(string)
	if instanceType != string(types.InstanceTypeManaged) {
		return
	}
	plugin.EnrichManagedClusterCreateConfig(config, actx)
}

// ==================== 资源操作实现 ====================

// Create 导入或创建 BCS 集群。
// instance_type = imported: 验证集群存在且可达，返回集群信息。
// instance_type = managed: 创建 BCS 托管集群，返回 cluster_id 后通过 Get 轮询状态。
func (p *clusterPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.ClusterConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}

	if config.InstanceType == types.InstanceTypeManaged {
		return p.createManaged(ctx, rawConfig, &config)
	}

	if err := p.validateConfig(&config); err != nil {
		return nil, err
	}

	if config.InstanceType != "" && config.InstanceType != types.InstanceTypeImported {
		return nil, types.ErrOperationNotSupported(
			"cluster",
			fmt.Sprintf("create with instance_type=%s", config.InstanceType),
		)
	}

	p.logger.Info("importing BCS cluster (create with instance_type=imported)",
		zap.String("cluster_id", config.ClusterID),
		zap.String("instance_type", string(config.InstanceType)),
	)

	clusterInfo, err := p.bcsClient.GetClusterInfo(ctx, config.ClusterID)
	if err != nil {
		return nil, err
	}

	p.logger.Info("BCS cluster imported successfully",
		zap.String("cluster_id", config.ClusterID),
		zap.String("cluster_name", clusterInfo.ClusterName),
	)

	return p.toOutput(config.ClusterID, clusterInfo), nil
}

// Get 获取集群信息
// 从 BCS API 获取集群当前状态
func (p *clusterPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	// 解析配置：merged poll config 中 status 字段可能是 object（来自 Create
	// 输出的 UnifiedStatus），导致 ParseConfig 失败。对 managed 类型回退到
	// 直接从 rawConfig 提取 cluster_id。
	var config types.ClusterConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		// ParseConfig 失败时（e.g., status 类型不匹配），从 rawConfig 手动提取必要字段
		config.InstanceType = types.InstanceType(stringValue(rawConfig, "instance_type"))
		config.ClusterID = stringValue(rawConfig, "cluster_id")
	}

	// managed 类型：cluster_id 可能来自上次 Create 输出合并（mergePollConfig）
	if config.ClusterID == "" {
		config.ClusterID = stringValue(rawConfig, "cluster_id")
	}

	// 验证配置
	if err := p.validateConfig(&config); err != nil {
		return nil, err
	}

	// 获取集群信息
	clusterInfo, err := p.bcsClient.GetClusterInfo(ctx, config.ClusterID)
	if err != nil {
		return nil, err
	}

	return p.toOutput(config.ClusterID, clusterInfo), nil
}

// Delete 删除集群组件记录（幂等操作）。
// imported 仅取消纳管记录；managed 不删除真实 BCS 集群，直接返回成功。
func (p *clusterPlugin) Delete(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	// 解析配置：merged config 中 status 字段可能是 object（来自 Create/Get
	// 输出的 UnifiedStatus），导致 ParseConfig 失败。回退到手动提取必要字段。
	var config types.ClusterConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		config.InstanceType = types.InstanceType(stringValue(rawConfig, "instance_type"))
		config.ClusterID = stringValue(rawConfig, "cluster_id")
	}

	if config.InstanceType == types.InstanceTypeManaged {
		p.logger.Info("managed cluster component removed successfully",
			zap.String("cluster_id", config.ClusterID),
		)
		return nil, nil
	}

	// 验证配置
	if err := p.validateConfig(&config); err != nil {
		return nil, err
	}

	p.logger.Info("removing cluster import",
		zap.String("cluster_id", config.ClusterID),
	)

	// 集群导入删除是幂等操作，直接返回成功
	p.logger.Info("cluster import removed successfully",
		zap.String("cluster_id", config.ClusterID),
	)

	return nil, nil
}

// HealthCheck 健康检查
// 验证集群连接并检查 API Server 可用性
func (p *clusterPlugin) HealthCheck(
	ctx context.Context,
	rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	// 解析配置
	var config types.ClusterConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
		}, nil
	}

	// 验证配置
	if err := p.validateConfig(&config); err != nil {
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
		}, nil
	}

	// 获取 K8S 客户端并验证连接
	client, err := p.bcsClient.K8sClient(config.ClusterID)
	if err != nil {
		p.logger.Warn("cluster connection failed",
			zap.String("cluster_id", config.ClusterID),
			zap.Error(err),
		)
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "unhealthy",
			Message: "cluster API server unreachable",
			Details: map[string]string{
				"cluster_id": config.ClusterID,
				"error":      err.Error(),
			},
		}, nil
	}

	// 检查 API Server 版本（验证连接性）
	version, err := client.Discovery().ServerVersion()
	if err != nil {
		p.logger.Warn("cluster API server check failed",
			zap.String("cluster_id", config.ClusterID),
			zap.Error(err),
		)
		return &types.HealthCheckResult{
			Healthy: false,
			Status:  "unhealthy",
			Message: "cluster API server check failed",
			Details: map[string]string{
				"cluster_id": config.ClusterID,
				"error":      err.Error(),
			},
		}, nil
	}

	p.logger.Debug("cluster health check passed",
		zap.String("cluster_id", config.ClusterID),
		zap.String("k8s_version", version.GitVersion),
	)

	return &types.HealthCheckResult{
		Healthy: true,
		Status:  "healthy",
		Message: "cluster is reachable and healthy",
		Details: map[string]string{
			"cluster_id":  config.ClusterID,
			"k8s_version": version.GitVersion,
		},
	}, nil
}

// ==================== 辅助方法 ====================

func (p *clusterPlugin) createManaged(
	ctx context.Context,
	rawConfig map[string]interface{},
	config *types.ClusterConfig,
) (interface{}, error) {
	clusterID := firstNonEmpty(config.ClusterID, outputStringValue(rawConfig, "cluster_id"))
	if clusterID != "" {
		clusterInfo, err := p.bcsClient.GetClusterInfo(ctx, clusterID)
		if err != nil {
			return nil, err
		}
		return mergeManagedOutput(rawConfig, p.toOutput(clusterID, clusterInfo)), nil
	}

	createReq, err := buildCreateClusterRequest(rawConfig)
	if err != nil {
		return nil, err
	}

	resp, err := p.bcsClient.CreateCluster(ctx, createReq)
	if err != nil {
		return nil, err
	}

	return createClusterOutput(resp), nil
}

func buildCreateClusterRequest(rawConfig map[string]interface{}) (*bcs.CreateClusterRequest, error) {
	projectID := stringValue(rawConfig, "project_id")
	businessID := stringValue(rawConfig, "business_id")
	creator := stringValue(rawConfig, "creator")
	clusterName := stringValue(rawConfig, "cluster_name")
	region := stringValue(rawConfig, "region")
	vpcID := stringValue(rawConfig, "vpc_id")
	if projectID == "" {
		return nil, types.ErrValidation("project_id", "project_id is required")
	}
	if businessID == "" {
		return nil, types.ErrValidation("business_id", "business_id is required")
	}
	if creator == "" {
		return nil, types.ErrValidation("creator", "creator is required")
	}
	if clusterName == "" {
		return nil, types.ErrValidation("cluster_name", "cluster_name is required")
	}
	if region == "" {
		return nil, types.ErrValidation("region", "region is required")
	}
	if vpcID == "" {
		return nil, types.ErrValidation("vpc_id", "vpc_id is required")
	}

	nodes := stringSliceValue(rawConfig, "nodes")
	if len(nodes) == 0 {
		return nil, types.ErrValidation("nodes", "nodes is required")
	}

	return &bcs.CreateClusterRequest{
		ProjectID:      projectID,
		BusinessID:     businessID,
		EngineType:     "k8s",
		IsExclusive:    true,
		ClusterType:    "single",
		Creator:        creator,
		ManageType:     "MANAGED_CLUSTER",
		ClusterName:    clusterName,
		Environment:    defaultString(stringValue(rawConfig, "environment"), "stag"),
		Provider:       "tencentCloud",
		Description:    "created by bk-env",
		Region:         region,
		NetworkType:    "overlay",
		VpcID:          vpcID,
		Master:         []string{},
		Nodes:          nodes,
		NodeTemplateID: "",
		ClusterBasicSettings: bcs.CreateClusterBasicSettings{
			OS:                        "",
			Version:                   defaultString(stringValue(rawConfig, "version"), "1.30.0"),
			IsAutoUpgradeClusterLevel: true,
		},
		ClusterAdvancedSettings: bcs.CreateClusterAdvancedSettings{},
		NetworkSettings: bcs.CreateClusterNetworkSettings{
			CidrStep:            2048,
			MaxNodePodNum:       64,
			MaxServiceNum:       128,
			EnableVPCCni:        false,
			IsStaticIPMode:      true,
			ClaimExpiredSeconds: 300,
			NetworkMode:         "tke-route-eni",
			SubnetSource:        bcs.CreateClusterSubnetSource{New: []string{}},
		},
	}, nil
}

func createClusterOutput(resp *bcs.CreateClusterResponse) *types.ClusterOutput {
	if resp == nil {
		return &types.ClusterOutput{
			Status: types.UnifiedStatus{Ready: false, Phase: "UNKNOWN", Message: "Cluster create response is empty"},
		}
	}

	phase := resp.Data.Status
	return &types.ClusterOutput{
		ClusterID:   resp.Data.ClusterID,
		ClusterName: resp.Data.ClusterName,
		Provider:    resp.Data.Provider,
		Region:      resp.Data.Region,
		VpcID:       resp.Data.VpcID,
		ProjectID:   resp.Data.ProjectID,
		BusinessID:  resp.Data.BusinessID,
		ManageType:  resp.Data.ManageType,
		TaskID:      resp.Task.TaskID,
		TaskStatus:  resp.Task.Status,
		Status: types.UnifiedStatus{
			Ready:   strings.EqualFold(phase, "RUNNING"),
			Phase:   phase,
			Message: "Cluster is in " + phase + " state",
		},
	}
}

func stringValue(data map[string]interface{}, key string) string {
	value, _ := data[key].(string)
	return strings.TrimSpace(value)
}

func outputStringValue(data map[string]interface{}, key string) string {
	for _, outputKey := range []string{"output_values", "outputValues"} {
		outputValues, ok := data[outputKey].(map[string]interface{})
		if !ok {
			continue
		}
		if value := stringValue(outputValues, key); value != "" {
			return value
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func stringSliceValue(data map[string]interface{}, key string) []string {
	value, ok := data[key]
	if !ok {
		return nil
	}
	if items, ok := value.([]string); ok {
		return items
	}
	if items, ok := value.([]interface{}); ok {
		result := make([]string, 0, len(items))
		for _, item := range items {
			if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
				result = append(result, strings.TrimSpace(text))
			}
		}
		return result
	}
	return nil
}

func defaultString(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func mergeManagedOutput(rawConfig map[string]interface{}, output *types.ClusterOutput) *types.ClusterOutput {
	if output == nil {
		output = &types.ClusterOutput{}
	}
	output.ClusterName = firstNonEmpty(
		output.ClusterName,
		stringValue(rawConfig, "cluster_name"),
		outputStringValue(rawConfig, "cluster_name"),
	)
	output.Region = firstNonEmpty(output.Region, stringValue(rawConfig, "region"), outputStringValue(rawConfig, "region"))
	output.VpcID = firstNonEmpty(output.VpcID, stringValue(rawConfig, "vpc_id"), outputStringValue(rawConfig, "vpc_id"))
	output.ProjectID = firstNonEmpty(
		output.ProjectID,
		stringValue(rawConfig, "project_id"),
		outputStringValue(rawConfig, "project_id"),
	)
	output.BusinessID = firstNonEmpty(
		output.BusinessID,
		stringValue(rawConfig, "business_id"),
		outputStringValue(rawConfig, "business_id"),
	)
	output.ManageType = firstNonEmpty(
		output.ManageType,
		stringValue(rawConfig, "manage_type"),
		outputStringValue(rawConfig, "manage_type"),
		"MANAGED_CLUSTER",
	)
	output.TaskID = firstNonEmpty(
		output.TaskID,
		stringValue(rawConfig, "task_id"),
		outputStringValue(rawConfig, "task_id"),
	)
	return output
}

// validateConfig 验证集群配置
func (p *clusterPlugin) validateConfig(config *types.ClusterConfig) error {
	if config == nil {
		return types.ErrValidation("config", "config is required")
	}

	if config.ClusterID == "" {
		return types.ErrValidation("cluster_id", "cluster_id is required")
	}

	return nil
}

// toOutput 转换为输出格式
func (p *clusterPlugin) toOutput(clusterID string, info *bcs.ClusterInfo) *types.ClusterOutput {
	if info == nil {
		return &types.ClusterOutput{
			ClusterID: clusterID,
			Status: types.UnifiedStatus{
				Ready:   false,
				Phase:   "UNKNOWN",
				Message: "Cluster info is empty",
			},
		}
	}

	// 构建统一状态
	// BCS 集群状态: RUNNING/STOPPED/FAILED/UNKNOWN 等
	phase := info.Status
	ready := phase == "RUNNING" || phase == "running"
	message := ""
	if ready {
		message = "Cluster is running and healthy"
	} else {
		message = "Cluster is in " + phase + " state"
	}

	return &types.ClusterOutput{
		ClusterID:   clusterID,
		ClusterName: info.ClusterName,
		Provider:    info.Provider,
		Region:      info.Region,
		VpcID:       info.VpcId,
		Status: types.UnifiedStatus{
			Ready:   ready,
			Phase:   phase,
			Message: message,
		},
	}
}

// ==================== 不支持的操作（使用 BasePlugin 默认实现） ====================
// Update: 不支持更新集群，使用 BasePlugin 默认实现返回 ErrOperationNotSupported
