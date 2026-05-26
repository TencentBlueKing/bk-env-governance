// Package platformplugin implements the platform plugin for managing K8S resources.
//
// 本包实现 custom 类型的插件，作为 plugin-manager 的扩展插件运行。
// 插件通过 gRPC 接口（ComponentPluginService）提供服务，支持以下资源管理：
//   - Cluster:    BCS 集群资源（导入已有集群）
//   - Namespace:  K8S 原生命名空间
//   - Etcd:       基于 K8S StatefulSet 的 etcd 集群
//   - MySQL:      依托 K8S 集群的 Percona XtraDB Cluster
//
// 插件通过 BCS 集群 ID 获取目标集群的连接信息，使用管理员权限操作资源。
// 权限校验由上层调用方完成，插件不做额外权限判断。
//
// 架构设计：
// 使用统一的 PluginManager 接口实现插件注册表模式，
// 每个组件类型注册一个 PluginManager 实现，Handler 通过 component_type 路由请求。
package platformplugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/auth"
)

// Handler Custom 插件 gRPC handler
// 实现 ComponentPluginService 接口，通过全局 PluginRegistry 路由请求到对应的 Plugin
type Handler struct {
	pb.UnimplementedComponentPluginServiceServer

	config *Config
	logger *zap.Logger

	// 注册相关
	pluginID   string
	instanceID string
}

// NewHandler 创建 Custom 插件 handler
// 使用全局 plugin.Registry 获取已注册的插件，无需显式传入 plugins map
func NewHandler(config *Config, logger *zap.Logger) *Handler {
	// 生成实例 ID
	hostname := "unknown"
	if h, err := os.Hostname(); err == nil {
		hostname = h
	}
	instanceID := fmt.Sprintf("%s-%d", hostname, os.Getpid())

	return &Handler{
		config:     config,
		logger:     logger,
		instanceID: instanceID,
	}
}

// getPlugin 根据 (provider, componentType) 复合键从全局 Registry 获取对应的 Plugin
func (h *Handler) getPlugin(provider types.ProviderType, componentType types.ComponentType) (plugin.Plugin, error) {
	p, ok := plugin.Get(provider, componentType)
	if !ok {
		return nil, types.ErrValidation("component_type",
			fmt.Sprintf("unsupported plugin: provider=%s, component_type=%s", provider, componentType))
	}
	return p, nil
}

// ==================== 插件元信息接口 ====================

// Ping 健康检查
// 用于 plugin-manager 检测插件实例是否存活
func (h *Handler) Ping(ctx context.Context, req *emptypb.Empty) (*pb.PingResponse, error) {
	return &pb.PingResponse{
		Healthy:   true,
		Message:   "Custom plugin is healthy",
		Timestamp: timestamppb.Now(),
	}, nil
}

// GetPluginInfo 获取插件信息
// 返回插件的类型、版本、支持的操作和组件类型
// 从全局 PluginRegistry 动态获取已注册的组件列表
func (h *Handler) GetPluginInfo(ctx context.Context, req *emptypb.Empty) (*pb.PluginInfo, error) {
	// 构建标准操作列表
	standardActions := make([]string, len(types.StandardActions))
	for i, action := range types.StandardActions {
		standardActions[i] = string(action)
	}

	// 从 Registry 获取所有已注册插件的组件类型和实例类型
	allPlugins := plugin.All()
	supportedComponents := make([]string, 0, len(allPlugins))
	supportedInstanceTypes := make([]string, 0)
	instanceTypeSet := make(map[string]struct{})
	for _, p := range allPlugins {
		supportedComponents = append(supportedComponents, string(p.ComponentType()))
		for _, it := range p.Capabilities().SupportedInstanceTypes {
			if _, exists := instanceTypeSet[it]; !exists {
				instanceTypeSet[it] = struct{}{}
				supportedInstanceTypes = append(supportedInstanceTypes, it)
			}
		}
	}

	return &pb.PluginInfo{
		Name:    h.config.Plugin.Name,
		Type:    h.config.Plugin.Type,
		Version: h.config.Plugin.Version,
		Capabilities: &pb.PluginCapabilities{
			StandardActions:        standardActions,
			SupportedComponents:    supportedComponents,
			SupportedInstanceTypes: supportedInstanceTypes,
		},
	}, nil
}

// ==================== 资源 CRUD 接口 ====================
// 以下方法通过复用 ExecuteAction 实现，避免代码重复

// Create 创建组件
// 内部复用 ExecuteAction 实现
func (h *Handler) Create(ctx context.Context, req *pb.CreateComponentRequest) (*pb.CreateComponentResponse, error) {
	// 转换为 ActionRequest
	actionReq := &pb.ActionRequest{
		ActionName:  string(types.ActionCreate),
		ComponentId: req.ComponentId,
		InputParams: req.Config,
		Credentials: req.Credentials,
		Context:     req.Context,
	}

	// 复用 ExecuteAction
	actionResp, err := h.ExecuteAction(ctx, actionReq)
	if err != nil {
		return nil, err
	}

	return &pb.CreateComponentResponse{
		Success:      actionResp.Success,
		Output:       actionResp.Output,
		ErrorCode:    actionResp.ErrorCode,
		ErrorMessage: actionResp.ErrorMessage,
	}, nil
}

// Update 更新组件
// 内部复用 ExecuteAction 实现
func (h *Handler) Update(ctx context.Context, req *pb.UpdateComponentRequest) (*pb.UpdateComponentResponse, error) {
	// 转换为 ActionRequest
	actionReq := &pb.ActionRequest{
		ActionName:  string(types.ActionUpdate),
		ComponentId: req.ComponentId,
		InputParams: req.Config,
		Credentials: req.Credentials,
		Context:     req.Context,
	}

	// 复用 ExecuteAction
	actionResp, err := h.ExecuteAction(ctx, actionReq)
	if err != nil {
		return nil, err
	}

	return &pb.UpdateComponentResponse{
		Success:      actionResp.Success,
		Output:       actionResp.Output,
		ErrorCode:    actionResp.ErrorCode,
		ErrorMessage: actionResp.ErrorMessage,
	}, nil
}

// Delete 删除组件
// 支持幂等：资源不存在时返回成功
// 内部复用 ExecuteAction 实现
func (h *Handler) Delete(ctx context.Context, req *pb.DeleteComponentRequest) (*pb.DeleteComponentResponse, error) {
	// 转换为 ActionRequest
	actionReq := &pb.ActionRequest{
		ActionName:  string(types.ActionDelete),
		ComponentId: req.ComponentId,
		InputParams: req.Config,
		Credentials: req.Credentials,
		Context:     req.Context,
	}

	// 复用 ExecuteAction
	actionResp, err := h.ExecuteAction(ctx, actionReq)
	if err != nil {
		return nil, err
	}

	return &pb.DeleteComponentResponse{
		Success:      actionResp.Success,
		ErrorCode:    actionResp.ErrorCode,
		ErrorMessage: actionResp.ErrorMessage,
	}, nil
}

// HealthCheck 健康检查
// 检查指定资源的健康状态
// 内部复用 ExecuteAction 实现
func (h *Handler) HealthCheck(
	ctx context.Context,
	req *pb.HealthCheckComponentRequest,
) (*pb.HealthCheckComponentResponse, error) {
	// 转换为 ActionRequest
	actionReq := &pb.ActionRequest{
		ActionName:  string(types.ActionHealthCheck),
		ComponentId: req.ComponentId,
		InputParams: req.Config,
		Credentials: req.Credentials,
	}

	// 复用 ExecuteAction
	actionResp, err := h.ExecuteAction(ctx, actionReq)
	if err != nil {
		return &pb.HealthCheckComponentResponse{
			Healthy: false,
			Status:  "error",
			Message: err.Error(),
		}, nil
	}

	// 从 Output 中提取健康检查结果
	if !actionResp.Success {
		return &pb.HealthCheckComponentResponse{
			Healthy: false,
			Status:  "error",
			Message: actionResp.ErrorMessage,
		}, nil
	}

	// 解析 Output 中的健康检查详情
	healthy := actionResp.Success
	status := "healthy"
	message := ""
	var details *structpb.Struct

	if actionResp.Output != nil {
		fields := actionResp.Output.GetFields()
		if v, ok := fields["healthy"]; ok {
			healthy = v.GetBoolValue()
		}
		if v, ok := fields["status"]; ok {
			status = v.GetStringValue()
		}
		if v, ok := fields["message"]; ok {
			message = v.GetStringValue()
		}
		if v, ok := fields["details"]; ok {
			details = v.GetStructValue()
		}
	}

	return &pb.HealthCheckComponentResponse{
		Healthy: healthy,
		Status:  status,
		Message: message,
		Details: details,
	}, nil
}

// Get 获取组件信息
// 内部复用 ExecuteAction 实现
func (h *Handler) Get(ctx context.Context, req *pb.GetComponentRequest) (*pb.GetComponentResponse, error) {
	// 转换为 ActionRequest
	actionReq := &pb.ActionRequest{
		ActionName:  string(types.ActionGet),
		ComponentId: req.ComponentId,
		InputParams: req.Credentials, // Get 使用 Credentials 作为输入参数
	}

	// 复用 ExecuteAction
	actionResp, err := h.ExecuteAction(ctx, actionReq)
	if err != nil {
		return &pb.GetComponentResponse{Found: false}, nil
	}

	if !actionResp.Success {
		return &pb.GetComponentResponse{Found: false}, nil
	}

	return &pb.GetComponentResponse{
		Found:     true,
		Component: actionResp.Output,
	}, nil
}

// List 列出组件
func (h *Handler) List(ctx context.Context, req *pb.ListComponentsRequest) (*pb.ListComponentsResponse, error) {
	// TODO: 实现 List 方法
	return &pb.ListComponentsResponse{
		Components: []*structpb.Struct{},
		Total:      0,
	}, nil
}

// QueryComponentStatus 查询组件状态
// 批量查询组件实例的运行状态和健康状态
//
// 注意：本方法需要调用方提供完整的组件配置信息才能准确查询状态。
// 由于插件层不存储组件元数据，仅通过 component_id 无法获取完整状态。
// 建议上层服务（component service）在调用时附加配置信息，或直接调用 HealthCheck 接口。
func (h *Handler) QueryComponentStatus(
	ctx context.Context,
	req *pb.QueryComponentStatusRequest,
) (*pb.QueryComponentStatusResponse, error) {
	h.logger.Info("querying component status",
		zap.Int("component_count", len(req.ComponentIds)),
	)

	results := make([]*pb.ComponentStatusInfo, 0, len(req.ComponentIds))

	for _, componentID := range req.ComponentIds {
		h.logger.Debug("querying component status",
			zap.String("component_id", componentID),
		)

		statusInfo := &pb.ComponentStatusInfo{
			ComponentId:  componentID,
			Status:       "unknown",
			HealthStatus: "unknown",
			HealthMessage: "plugin requires component configuration for status query; " +
				"consider using HealthCheck with full credentials",
			Details: nil,
		}

		results = append(results, statusInfo)
	}

	h.logger.Info("component status query completed",
		zap.Int("total_components", len(results)),
	)

	return &pb.QueryComponentStatusResponse{
		Components: results,
	}, nil
}

// ExecuteAction 执行操作
// 根据 action_name 路由到对应的标准操作（create/update/delete/get/health_check）
// 这是 Plugin Manager 调用 Custom Plugin 的统一入口
// instance_type 通过 req.InstanceType 或 InputParams["instance_type"] 传入
func (h *Handler) ExecuteAction(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	ctx = auth.WithUserInfo(ctx, auth.UserInfoFromExecutionContext(req.Context))
	actionName := types.ActionType(req.ActionName)

	h.logger.Info("executing action",
		zap.String("action", req.ActionName),
		zap.String("component_id", req.ComponentId),
		zap.String("component_type", req.ComponentType),
		zap.String("instance_type", req.InstanceType),
	)

	// 根据 action_name 路由到对应的操作
	switch actionName {
	case types.ActionCreate:
		return h.executeCreate(ctx, req)
	case types.ActionUpdate:
		return h.executeUpdate(ctx, req)
	case types.ActionDelete:
		return h.executeDelete(ctx, req)
	case types.ActionGet:
		return h.executeGet(ctx, req)
	case types.ActionHealthCheck:
		return h.executeHealthCheck(ctx, req)
	default:
		return &pb.ActionResponse{
			Success:   false,
			ErrorCode: types.ErrCodeValidationError,
			ErrorMessage: fmt.Sprintf(
				"unsupported action: %s, supported actions: create, update, delete, get, health_check",
				req.ActionName,
			),
		}, nil
	}
}

// executeCreate 执行创建操作
// config 中的 instance_type 字段由上层传入，插件按此分支执行不同语义：
// imported → 导入已有资源；managed → 创建新资源；derived → 派生资源
func (h *Handler) executeCreate(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	componentType, plugin, err := h.resolvePluginFromInputParams(req.InputParams)
	if err != nil {
		return h.actionErrorResponse(err)
	}

	// 将 instance_type 注入 config map
	configMap := req.InputParams.AsMap()
	if req.InstanceType != "" {
		configMap["instance_type"] = req.InstanceType
	}

	// 从 context 获取组件创建人（由 task-server 注入），回退到 gRPC 操作人
	createdBy := req.Context["created_by"]
	if createdBy == "" {
		createdBy = auth.GetOperator(ctx)
	}

	// MySQL：creator 从组件创建人自动注入，用于资源创建链路中的审计字段
	if componentType == types.ComponentTypeMySQL {
		if creator, _ := configMap["creator"].(string); creator == "" {
			configMap["creator"] = createdBy
		}
	}

	if componentType == types.ComponentTypeCluster && req.InstanceType == string(types.InstanceTypeManaged) {
		injectManagedClusterContext(configMap, req.Context, createdBy)
	}

	h.logger.Info("creating resource via ExecuteAction",
		zap.String("component_id", req.ComponentId),
		zap.String("component_type", string(componentType)),
		zap.String("instance_type", req.InstanceType),
	)

	output, err := plugin.Create(ctx, configMap)
	if err != nil {
		return h.actionErrorResponseWithOutput(err, output)
	}
	if actionResp, ok, convErr := h.toActionResponse(output); ok || convErr != nil {
		if convErr != nil {
			return h.actionErrorResponse(types.ErrInternal(convErr))
		}
		return actionResp, nil
	}

	outputStruct, err := h.toStruct(output)
	if err != nil {
		return h.actionErrorResponse(types.ErrInternal(err))
	}

	h.logger.Info("resource created successfully via ExecuteAction",
		zap.String("component_id", req.ComponentId),
		zap.String("component_type", string(componentType)),
	)

	return h.actionSuccessResponse(outputStruct), nil
}

// executeUpdate 执行更新操作
func (h *Handler) executeUpdate(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	componentType, plugin, err := h.resolvePluginFromInputParams(req.InputParams)
	if err != nil {
		return h.actionErrorResponse(err)
	}

	configMap := req.InputParams.AsMap()

	updatedBy := resolveActionOperator(req.Context, ctx)

	// MySQL：creator 从操作人自动注入，用于资源更新链路中的审计字段
	if componentType == types.ComponentTypeMySQL {
		if creator, _ := configMap["creator"].(string); creator == "" {
			configMap["creator"] = updatedBy
		}
	}

	h.logger.Info("updating resource via ExecuteAction",
		zap.String("component_id", req.ComponentId),
		zap.String("component_type", string(componentType)),
	)

	output, err := plugin.Update(ctx, configMap)
	if err != nil {
		return h.actionErrorResponse(err)
	}
	if actionResp, ok, convErr := h.toActionResponse(output); ok || convErr != nil {
		if convErr != nil {
			return h.actionErrorResponse(types.ErrInternal(convErr))
		}
		return actionResp, nil
	}

	outputStruct, err := h.toStruct(output)
	if err != nil {
		return h.actionErrorResponse(types.ErrInternal(err))
	}

	return h.actionSuccessResponse(outputStruct), nil
}

// executeDelete 执行删除操作
// config 中的 instance_type 字段决定删除语义：
// imported → 解除纳管；managed → 删除真实资源；derived → 解除派生
func (h *Handler) executeDelete(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	componentType, plugin, err := h.resolvePluginFromInputParams(req.InputParams)
	if err != nil {
		return h.actionErrorResponse(err)
	}

	// 将 instance_type 注入 config map
	configMap := req.InputParams.AsMap()
	if req.InstanceType != "" {
		configMap["instance_type"] = req.InstanceType
	}

	deletedBy := resolveActionOperator(req.Context, ctx)

	// GSLB：proposer 从操作人自动注入（删除表单不含该字段）
	if componentType == types.ComponentTypeGSLB {
		if proposer, _ := configMap["proposer"].(string); proposer == "" {
			configMap["proposer"] = deletedBy
		}
	}

	// UDNS：operator 从操作人自动注入
	if componentType == types.ComponentTypeUDNS {
		if operator, _ := configMap["operator"].(string); operator == "" {
			configMap["operator"] = deletedBy
		}
	}

	// DBM（MySQL / Redis / Kafka）：creator 从操作人自动注入，用于 HTTP 请求头 bk_username
	if componentType == types.ComponentTypeMySQL ||
		componentType == types.ComponentTypeRedis ||
		componentType == types.ComponentTypeKafka {
		if creator, _ := configMap["creator"].(string); creator == "" {
			configMap["creator"] = deletedBy
		}
	}

	h.logger.Info("deleting resource via ExecuteAction",
		zap.String("component_id", req.ComponentId),
		zap.String("component_type", string(componentType)),
		zap.String("instance_type", req.InstanceType),
	)

	output, err := plugin.Delete(ctx, configMap)
	if err != nil {
		return h.actionErrorResponseWithOutput(err, output)
	}
	if actionResp, ok, convErr := h.toActionResponse(output); ok || convErr != nil {
		if convErr != nil {
			return h.actionErrorResponse(types.ErrInternal(convErr))
		}
		return actionResp, nil
	}

	outputStruct, err := h.toStruct(output)
	if err != nil {
		return h.actionErrorResponse(types.ErrInternal(err))
	}

	h.logger.Info("resource deleted successfully via ExecuteAction",
		zap.String("component_id", req.ComponentId),
		zap.String("component_type", string(componentType)),
	)

	return h.actionSuccessResponse(outputStruct), nil
}

func injectManagedClusterContext(configMap map[string]interface{}, ctxMap map[string]string, createdBy string) {
	if creator, _ := configMap["creator"].(string); strings.TrimSpace(creator) == "" &&
		strings.TrimSpace(createdBy) != "" {
		configMap["creator"] = strings.TrimSpace(createdBy)
	}

	if businessID, _ := configMap["business_id"].(string); strings.TrimSpace(businessID) != "" {
		return
	}
	for _, key := range []string{"business_id", "bk_biz_id", "bkBizId"} {
		if value := strings.TrimSpace(ctxMap[key]); value != "" {
			configMap["business_id"] = value
			return
		}
	}
}

func resolveActionOperator(ctxMap map[string]string, ctx context.Context) string {
	if operator := strings.TrimSpace(ctxMap[auth.ExecutionContextLastEditedBy]); operator != "" {
		return operator
	}

	if operator := auth.GetOperator(ctx); operator != "" && operator != "system" {
		return operator
	}

	if operator := strings.TrimSpace(ctxMap["created_by"]); operator != "" {
		return operator
	}

	return auth.GetOperator(ctx)
}

// executeGet 执行获取操作
func (h *Handler) executeGet(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	componentType, plugin, err := h.resolvePluginFromInputParams(req.InputParams)
	if err != nil {
		return h.actionErrorResponse(err)
	}

	configMap := req.InputParams.AsMap()
	if req.InstanceType != "" {
		configMap["instance_type"] = req.InstanceType
	}
	if req.ComponentId != "" {
		configMap["component_id"] = req.ComponentId
	}

	h.logger.Debug("getting resource via ExecuteAction",
		zap.String("component_id", req.ComponentId),
		zap.String("component_type", string(componentType)),
		zap.String("instance_type", req.InstanceType),
	)

	output, err := plugin.Get(ctx, configMap)
	if err != nil {
		return h.actionErrorResponse(err)
	}
	if actionResp, ok, convErr := h.toActionResponse(output); ok || convErr != nil {
		if convErr != nil {
			return h.actionErrorResponse(types.ErrInternal(convErr))
		}
		return actionResp, nil
	}

	outputStruct, err := h.toStruct(output)
	if err != nil {
		return h.actionErrorResponse(types.ErrInternal(err))
	}

	return h.actionSuccessResponse(outputStruct), nil
}

// executeHealthCheck 执行健康检查操作
func (h *Handler) executeHealthCheck(ctx context.Context, req *pb.ActionRequest) (*pb.ActionResponse, error) {
	componentType, plugin, err := h.resolvePluginFromInputParams(req.InputParams)
	if err != nil {
		return h.actionErrorResponse(err)
	}

	configMap := req.InputParams.AsMap()
	if req.InstanceType != "" {
		configMap["instance_type"] = req.InstanceType
	}

	h.logger.Debug("health checking resource via ExecuteAction",
		zap.String("component_id", req.ComponentId),
		zap.String("component_type", string(componentType)),
		zap.String("instance_type", req.InstanceType),
	)

	result, err := plugin.HealthCheck(ctx, configMap)
	if err != nil {
		return h.actionErrorResponse(err)
	}

	outputStruct, err := h.toStruct(result)
	if err != nil {
		return h.actionErrorResponse(err)
	}

	// 健康检查特殊处理：Success 基于 result.Healthy
	// 同时填充组件状态字段
	return &pb.ActionResponse{
		Success:          result.Healthy,
		Output:           outputStruct,
		ComponentReady:   result.Healthy,
		ComponentPhase:   result.Status,
		ComponentMessage: result.Message,
	}, nil
}

// resolvePluginFromInputParams 从 InputParams 中获取 (provider, componentType) 复合键并返回对应的 Plugin
func (h *Handler) resolvePluginFromInputParams(params *structpb.Struct) (types.ComponentType, plugin.Plugin, error) {
	provider, componentType, err := h.getPluginKeyFromStruct(params)
	if err != nil {
		return "", nil, err
	}

	p, err := h.getPlugin(provider, componentType)
	if err != nil {
		return componentType, nil, err
	}

	return componentType, p, nil
}

// actionErrorResponse 构造 ActionResponse 错误响应
func (h *Handler) actionErrorResponse(err error) (*pb.ActionResponse, error) {
	code := types.GetErrorCode(err)
	return &pb.ActionResponse{
		Success:      false,
		ErrorCode:    code,
		ErrorMessage: err.Error(),
	}, nil
}

func (h *Handler) actionErrorResponseWithOutput(err error, output interface{}) (*pb.ActionResponse, error) {
	resp, _ := h.actionErrorResponse(err)
	if output == nil {
		return resp, nil
	}

	outputStruct, convErr := h.toStruct(output)
	if convErr != nil {
		return h.actionErrorResponse(types.ErrInternal(convErr))
	}

	resp.Output = outputStruct
	h.extractComponentStatus(resp, outputStruct)
	return resp, nil
}

// actionSuccessResponse 构造 ActionResponse 成功响应
// 自动从 output 中提取 status 字段填充到顶层，便于上层直接判断组件状态
func (h *Handler) actionSuccessResponse(output *structpb.Struct) *pb.ActionResponse {
	resp := &pb.ActionResponse{
		Success: true,
		Output:  output,
	}

	// 从 output.status 中提取组件状态字段
	if output != nil {
		h.extractComponentStatus(resp, output)
	}

	return resp
}

// extractComponentStatus 从 output 中提取组件状态并填充到响应顶层
// 状态来源: output.status.ready, output.status.phase, output.status.message
func (h *Handler) extractComponentStatus(resp *pb.ActionResponse, output *structpb.Struct) {
	if output == nil || output.Fields == nil {
		return
	}

	// 尝试从 output.status 中提取
	statusField, ok := output.Fields["status"]
	if !ok {
		return
	}

	statusStruct := statusField.GetStructValue()
	if statusStruct == nil || statusStruct.Fields == nil {
		return
	}

	// 提取 ready 字段
	if readyField, ok := statusStruct.Fields["ready"]; ok {
		resp.ComponentReady = readyField.GetBoolValue()
	}

	// 提取 phase 字段
	if phaseField, ok := statusStruct.Fields["phase"]; ok {
		resp.ComponentPhase = phaseField.GetStringValue()
	}

	// 提取 message 字段
	if msgField, ok := statusStruct.Fields["message"]; ok {
		resp.ComponentMessage = msgField.GetStringValue()
	}
}

// ==================== 心跳与注册 ====================

// RegisterPlugin 向 plugin-manager 注册插件
func (h *Handler) RegisterPlugin(ctx context.Context) error {
	if h.config.PluginManager.Address == "" {
		h.logger.Warn("plugin manager address not configured, skipping registration")
		return nil
	}

	h.logger.Info("registering plugin with plugin-manager",
		zap.String("plugin_service", h.config.Plugin.Name),
		zap.String("plugin_manager", h.config.PluginManager.Address),
	)

	// 连接到 plugin-manager
	conn, err := grpc.NewClient(
		h.config.PluginManager.Address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return fmt.Errorf("failed to connect to plugin-manager: %w", err)
	}
	defer conn.Close()

	client := pb.NewPluginManagerServiceClient(conn)

	// 获取注册用的 endpoint：
	// 优先使用配置的 endpoint_override（Docker/K8s 下用服务名），否则用本机地址。
	endpoint := h.getRegisterEndpoint()

	// 构建 capabilities
	standardActions := make([]string, len(types.StandardActions))
	for i, action := range types.StandardActions {
		standardActions[i] = string(action)
	}

	// 从 Registry 获取所有已注册插件的组件类型
	allPlugins := plugin.All()
	supportedComponents := make([]string, 0, len(allPlugins))
	supportedInstanceTypes := make([]string, 0)
	instanceTypeSet := make(map[string]struct{})
	for _, p := range allPlugins {
		supportedComponents = append(supportedComponents, string(p.ComponentType()))
		for _, it := range p.Capabilities().SupportedInstanceTypes {
			if _, exists := instanceTypeSet[it]; !exists {
				instanceTypeSet[it] = struct{}{}
				supportedInstanceTypes = append(supportedInstanceTypes, it)
			}
		}
	}

	// 注册插件
	resp, err := client.RegisterPlugin(ctx, &pb.RegisterPluginRequest{
		Name:        h.config.Plugin.Name,
		DisplayName: h.config.Plugin.DisplayName,
		Description: h.config.Plugin.Description,
		Type:        h.config.Plugin.Type,
		Version:     h.config.Plugin.Version,
		Endpoint:    endpoint,
		Capabilities: &pb.PluginCapabilities{
			StandardActions:        standardActions,
			SupportedComponents:    supportedComponents,
			SupportedInstanceTypes: supportedInstanceTypes,
		},
		Labels: map[string]string{
			"managed-by": "bk-env-governance",
		},
	})
	if err != nil {
		return fmt.Errorf("failed to register plugin: %w", err)
	}

	h.pluginID = resp.Plugin.Id
	h.logger.Info("plugin registered successfully",
		zap.String("plugin_id", h.pluginID),
		zap.String("endpoint", endpoint),
	)

	// 注册实例
	_, err = client.RegisterInstance(ctx, &pb.RegisterInstanceRequest{
		PluginId:   h.pluginID,
		InstanceId: h.instanceID,
		Endpoint:   endpoint,
		Weight:     100,
		Metadata: &pb.InstanceMetadata{
			Host: h.getHostname(),
			Ip:   h.getLocalIP(),
		},
	})
	if err != nil {
		return fmt.Errorf("failed to register instance: %w", err)
	}

	return nil
}

// StartHeartbeat 启动心跳上报
// 定期向 plugin-manager 上报健康状态
func (h *Handler) StartHeartbeat(ctx context.Context) {
	if !h.config.PluginManager.RegisterOnStart {
		h.logger.Info("heartbeat disabled by configuration")
		return
	}

	// 先进行注册
	if err := h.RegisterPlugin(ctx); err != nil {
		h.logger.Error("failed to register plugin",
			zap.Error(err),
		)
		return
	}

	if h.config.PluginManager.Address == "" {
		return
	}

	ticker := time.NewTicker(h.config.PluginManager.HeartbeatInterval)
	defer ticker.Stop()

	h.logger.Info("heartbeat started",
		zap.Duration("interval", h.config.PluginManager.HeartbeatInterval),
	)

	for {
		select {
		case <-ctx.Done():
			h.logger.Info("heartbeat stopped")
			return
		case <-ticker.C:
			if err := h.sendHeartbeat(ctx); err != nil {
				h.logger.Warn("heartbeat failed",
					zap.Error(err),
				)
			}
		}
	}
}

// sendHeartbeat 发送心跳
func (h *Handler) sendHeartbeat(ctx context.Context) error {
	conn, err := grpc.NewClient(
		h.config.PluginManager.Address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return fmt.Errorf("failed to connect to plugin-manager: %w", err)
	}
	defer conn.Close()

	client := pb.NewPluginManagerServiceClient(conn)

	_, err = client.Heartbeat(ctx, &pb.HeartbeatRequest{
		PluginId:   h.pluginID,
		InstanceId: h.instanceID,
		Metadata: map[string]string{
			"status": "healthy",
		},
	})
	if err != nil {
		return fmt.Errorf("heartbeat request failed: %w", err)
	}

	h.logger.Debug("heartbeat sent successfully")
	return nil
}

// getRegisterEndpoint 获取向 plugin-manager 注册时上报的 endpoint。
// 若配置了 plugin_manager.endpoint_override
// （如 Docker 下设为 platform-plugin:8081），则使用该值，否则用本机地址。
func (h *Handler) getRegisterEndpoint() string {
	if h.config.PluginManager.EndpointOverride != "" {
		return h.config.PluginManager.EndpointOverride
	}
	return h.getLocalEndpoint()
}

// getLocalEndpoint 获取本地服务地址（用于未配置 endpoint_override 时）
func (h *Handler) getLocalEndpoint() string {
	host := h.config.Server.GRPC.Address
	if host == "0.0.0.0" || host == "" {
		host = h.getLocalIP()
	}
	return fmt.Sprintf("%s:%d", host, h.config.Server.GRPC.Port)
}

// getLocalIP 获取本机 IP
func (h *Handler) getLocalIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "127.0.0.1"
	}

	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}
	return "127.0.0.1"
}

// getHostname 获取主机名
func (h *Handler) getHostname() string {
	hostname, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return hostname
}

// ==================== 辅助方法 ====================

// getPluginKeyFromStruct 从 Struct 中提取 (provider, componentType) 复合键
func (h *Handler) getPluginKeyFromStruct(s *structpb.Struct) (types.ProviderType, types.ComponentType, error) {
	if s == nil {
		return "", "", types.ErrValidation("config", "config is required")
	}

	fields := s.GetFields()
	if fields == nil {
		return "", "", types.ErrValidation("config", "config fields are required")
	}

	// 提取 component_type（兼容 resource_type）
	componentTypeValue, ok := fields["component_type"]
	if !ok {
		componentTypeValue, ok = fields["resource_type"]
	}
	if !ok {
		return "", "", types.ErrValidation("component_type", "component_type is required")
	}

	// 提取 provider，默认 system
	provider := types.ProviderSystem
	if providerValue, ok := fields["provider"]; ok {
		if pv := providerValue.GetStringValue(); pv != "" {
			provider = types.ProviderType(pv)
		}
	}

	return provider, types.ComponentType(componentTypeValue.GetStringValue()), nil
}

func (h *Handler) toActionResponse(v interface{}) (*pb.ActionResponse, bool, error) {
	resp, ok := v.(*plugin.ExecuteComponentResponse)
	if !ok {
		return nil, false, nil
	}

	outputStruct, err := h.toStruct(resp.Output)
	if err != nil {
		return nil, true, err
	}
	return &pb.ActionResponse{
		Success:          resp.Success,
		Output:           outputStruct,
		ErrorCode:        types.GetErrorCode(resp.Error),
		ErrorMessage:     errorMessage(resp.Error),
		ComponentReady:   resp.ComponentReady,
		ComponentPhase:   resp.ComponentPhase,
		ComponentMessage: "",
	}, true, nil
}

func errorMessage(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (h *Handler) toStruct(v interface{}) (*structpb.Struct, error) {
	if v == nil {
		return nil, nil
	}

	if outputStruct, ok := v.(*structpb.Struct); ok {
		return outputStruct, nil
	}

	jsonBytes, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}

	var m map[string]interface{}
	if err := json.Unmarshal(jsonBytes, &m); err != nil {
		return nil, err
	}

	return structpb.NewStruct(m)
}
