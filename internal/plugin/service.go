// Package plugin 提供插件管理服务的业务逻辑。
package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	hookexecutor "github.com/Tencent/bk-env-governance/internal/hook/executor"
	"github.com/Tencent/bk-env-governance/pkg/jsonschema"
	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	pluginstore "github.com/Tencent/bk-env-governance/pkg/store/plugin"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// Service 提供插件管理的业务逻辑。
type Service struct {
	pluginStore   pluginstore.PluginStore
	instanceStore pluginstore.PluginInstanceStore
	callLogStore  pluginstore.PluginCallLogStore
	logger        *zap.Logger
	hookExecutor  *hookexecutor.HookExecutor
	hookLogStore  hookexecution.Store

	// 负载均衡器
	loadBalancer LoadBalancer
	// 熔断器管理器
	circuitMgr *CircuitBreakerManager
	// 调用代理
	proxy PluginProxy
	// Prometheus 指标
	metrics *Metrics
}

const lifecycleHookPluginService = "lifecycle-hook"

// NewService 创建一个新的插件服务（空壳实现，向后兼容）。
func NewService() *Service {
	return &Service{
		logger: zap.NewNop(),
	}
}

// NewServiceWithStores 使用指定的 Store 创建服务（推荐方式）。
func NewServiceWithStores(
	pluginStore pluginstore.PluginStore,
	instanceStore pluginstore.PluginInstanceStore,
	callLogStore pluginstore.PluginCallLogStore,
	logger *zap.Logger,
) *Service {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Service{
		pluginStore:   pluginStore,
		instanceStore: instanceStore,
		callLogStore:  callLogStore,
		logger:        logger,
		loadBalancer:  NewLoadBalancer(LoadBalancerWeightedRoundRobin),
		circuitMgr:    NewCircuitBreakerManager(nil),
		proxy:         NewPluginProxy(nil, logger),
		metrics:       nil, // 延迟初始化，避免测试时自动注册
	}
}

// SetMetrics 设置 Prometheus 指标实例
func (s *Service) SetMetrics(m *Metrics) {
	s.metrics = m
}

// SetHookRuntime configures the built-in lifecycle hook execution runtime.
func (s *Service) SetHookRuntime(exec *hookexecutor.HookExecutor, logStore hookexecution.Store) {
	s.hookExecutor = exec
	s.hookLogStore = logStore
}

// hasStores 检查是否配置了 Store
func (s *Service) hasStores() bool {
	return s.pluginStore != nil && s.instanceStore != nil && s.callLogStore != nil
}

// RegisterPlugin registers a plugin.
func (s *Service) RegisterPlugin(
	ctx context.Context,
	req *pb.RegisterPluginRequest,
) (*pb.RegisterPluginResponse, error) {
	// 如果没有配置 Store，返回空响应（向后兼容）
	if !s.hasStores() {
		return &pb.RegisterPluginResponse{}, nil
	}

	// 参数校验
	if req.Name == "" {
		return nil, ErrPluginNotFound("").ToGRPCError()
	}
	if req.Endpoint == "" {
		return nil, ErrInvalidEndpoint("").ToGRPCError()
	}

	// 验证端点格式
	if !isValidEndpoint(req.Endpoint) {
		return nil, ErrInvalidEndpoint(req.Endpoint).ToGRPCError()
	}

	// 检查插件是否已存在
	existingPlugin, err := s.pluginStore.GetByName(ctx, req.Name)
	if err != nil {
		s.logger.Error("检查插件是否存在失败", zap.String("name", req.Name), zap.Error(err))
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "检查插件是否存在失败", err).ToGRPCError()
	}

	// 确定插件类别
	category := GetPluginCategoryByType(req.Type)

	var plugin *model.Plugin
	if existingPlugin != nil {
		// 插件已存在，更新信息
		plugin = existingPlugin
		plugin.DisplayName = req.DisplayName
		plugin.Description = req.Description
		plugin.Type = req.Type
		plugin.Category = category
		plugin.Version = req.Version
		plugin.Endpoint = req.Endpoint
		plugin.Status = PluginStatusActive

		// 更新能力
		if req.Capabilities != nil {
			plugin.Capabilities.StandardActions = model.StringSlice(req.Capabilities.StandardActions)
			plugin.Capabilities.SupportedComponents = model.StringSlice(req.Capabilities.SupportedComponents)
		}

		// 更新配置
		if req.Config != nil {
			plugin.Config.Timeout = int(req.Config.Timeout)
			plugin.Config.RetryCount = int(req.Config.RetryCount)
			if req.Config.CircuitBreaker != nil {
				plugin.Config.CircuitBreakerEnabled = req.Config.CircuitBreaker.Enabled
				plugin.Config.CircuitBreakerThreshold = int(req.Config.CircuitBreaker.FailureThreshold)
				plugin.Config.CircuitBreakerRecovery = int(req.Config.CircuitBreaker.RecoveryTimeout)
			}
		}

		// 更新标签
		if req.Labels != nil {
			plugin.Labels = model.StringMap(req.Labels)
		}

		if err := s.pluginStore.Update(ctx, plugin); err != nil {
			s.logger.Error("更新插件失败", zap.String("name", req.Name), zap.Error(err))
			return nil, NewPluginErrorWithCause(ErrCodeInternal, "更新插件失败", err).ToGRPCError()
		}

		s.logger.Info("插件重新注册成功（已更新）", zap.String("name", req.Name), zap.Uint64("id", plugin.ID))
	} else {
		// 创建插件模型
		plugin = &model.Plugin{
			Name:        req.Name,
			DisplayName: req.DisplayName,
			Description: req.Description,
			Type:        req.Type,
			Category:    category,
			Version:     req.Version,
			Endpoint:    req.Endpoint,
			Protocol:    ProtocolGRPC,
			Status:      PluginStatusActive,
			Health: model.PluginHealth{
				Status: HealthStatusUnknown,
			},
		}

		// 设置能力
		if req.Capabilities != nil {
			plugin.Capabilities.StandardActions = model.StringSlice(req.Capabilities.StandardActions)
			plugin.Capabilities.SupportedComponents = model.StringSlice(req.Capabilities.SupportedComponents)
		}

		// 设置配置
		if req.Config != nil {
			plugin.Config.Timeout = int(req.Config.Timeout)
			plugin.Config.RetryCount = int(req.Config.RetryCount)
			if req.Config.CircuitBreaker != nil {
				plugin.Config.CircuitBreakerEnabled = req.Config.CircuitBreaker.Enabled
				plugin.Config.CircuitBreakerThreshold = int(req.Config.CircuitBreaker.FailureThreshold)
				plugin.Config.CircuitBreakerRecovery = int(req.Config.CircuitBreaker.RecoveryTimeout)
			}
		} else {
			// 使用默认配置
			plugin.Config.Timeout = DefaultTimeout
			plugin.Config.RetryCount = DefaultRetryCount
			plugin.Config.CircuitBreakerEnabled = true
			plugin.Config.CircuitBreakerThreshold = DefaultCircuitBreakerThreshold
			plugin.Config.CircuitBreakerRecovery = DefaultCircuitBreakerRecoveryTimeout
		}

		// 设置标签
		if req.Labels != nil {
			plugin.Labels = model.StringMap(req.Labels)
		}

		// 保存到数据库
		if err := s.pluginStore.Create(ctx, plugin); err != nil {
			s.logger.Error("创建插件失败", zap.String("name", req.Name), zap.Error(err))
			return nil, NewPluginErrorWithCause(ErrCodeInternal, "创建插件失败", err).ToGRPCError()
		}

		s.logger.Info("插件注册成功", zap.String("name", req.Name), zap.Uint64("id", plugin.ID))
	}

	return &pb.RegisterPluginResponse{
		Plugin: pluginModelToPB(plugin),
	}, nil
}

// isValidEndpoint 验证端点格式
func isValidEndpoint(endpoint string) bool {
	// 支持格式: host:port 或 scheme://host:port
	if strings.Contains(endpoint, "://") {
		_, err := url.Parse(endpoint)
		return err == nil
	}
	// 简单的 host:port 格式验证
	parts := strings.Split(endpoint, ":")
	if len(parts) != 2 {
		return false
	}
	// 验证端口是否为数字
	_, err := strconv.Atoi(parts[1])
	return err == nil
}

// pluginModelToPB 将 model.Plugin 转换为 pb.Plugin
func pluginModelToPB(p *model.Plugin) *pb.Plugin {
	if p == nil {
		return nil
	}

	pbPlugin := &pb.Plugin{
		Id:          fmt.Sprintf("%d", p.ID),
		Name:        p.Name,
		DisplayName: p.DisplayName,
		Description: p.Description,
		Type:        p.Type,
		Category:    p.Category,
		Version:     p.Version,
		Endpoint:    p.Endpoint,
		Protocol:    p.Protocol,
		Status:      p.Status,
		Health: &pb.HealthStatus{
			Status:       p.Health.Status,
			Message:      p.Health.Message,
			FailureCount: int32(p.Health.FailureCount),
		},
		Capabilities: &pb.PluginCapabilities{
			StandardActions:     []string(p.Capabilities.StandardActions),
			SupportedComponents: []string(p.Capabilities.SupportedComponents),
		},
		Config: &pb.PluginConfig{
			Timeout:    int32(p.Config.Timeout),
			RetryCount: int32(p.Config.RetryCount),
			CircuitBreaker: &pb.CircuitBreakerConfig{
				Enabled:          p.Config.CircuitBreakerEnabled,
				FailureThreshold: int32(p.Config.CircuitBreakerThreshold),
				RecoveryTimeout:  int32(p.Config.CircuitBreakerRecovery),
			},
		},
		Labels:    map[string]string(p.Labels),
		CreatedAt: timestamppb.New(p.CreatedAt),
		UpdatedAt: timestamppb.New(p.UpdatedAt),
	}

	if p.Health.LastCheckAt != nil {
		pbPlugin.Health.LastCheckAt = timestamppb.New(*p.Health.LastCheckAt)
	}
	if p.Health.LastHeartbeatAt != nil {
		pbPlugin.Health.LastHeartbeatAt = timestamppb.New(*p.Health.LastHeartbeatAt)
	}

	return pbPlugin
}

// DeregisterPlugin deregisters a plugin.
func (s *Service) DeregisterPlugin(ctx context.Context, req *pb.DeregisterPluginRequest) error {
	if !s.hasStores() {
		return nil
	}

	// 获取插件
	var plugin *model.Plugin
	var err error

	if req.PluginId != "" {
		id, perr := strconv.ParseUint(req.PluginId, 10, 64)
		if perr != nil {
			return NewPluginError(ErrCodeValidation, "plugin_id 格式无效").ToGRPCError()
		}
		plugin, err = s.pluginStore.Get(ctx, id)
	} else if req.PluginService != "" {
		plugin, err = s.pluginStore.GetByName(ctx, req.PluginService)
	} else {
		return NewPluginError(ErrCodeValidation, "需要提供 plugin_id 或 plugin_service").ToGRPCError()
	}

	if err != nil {
		return NewPluginErrorWithCause(ErrCodeInternal, "获取插件失败", err).ToGRPCError()
	}
	if plugin == nil {
		return ErrPluginNotFound(req.PluginService).ToGRPCError()
	}

	// TODO: 如果不是 force，检查是否有组件引用此插件
	// 目前暂时跳过此检查

	// 删除所有实例
	if err := s.instanceStore.DeleteByPlugin(ctx, plugin.ID); err != nil {
		s.logger.Error("删除插件实例失败", zap.Uint64("plugin_id", plugin.ID), zap.Error(err))
	}

	// 删除插件
	if err := s.pluginStore.Delete(ctx, plugin.ID); err != nil {
		return NewPluginErrorWithCause(ErrCodeInternal, "删除插件失败", err).ToGRPCError()
	}

	s.logger.Info("插件注销成功", zap.String("name", plugin.Name), zap.Uint64("id", plugin.ID))
	return nil
}

// GetPlugin gets a plugin.
func (s *Service) GetPlugin(
	ctx context.Context,
	req *pb.GetPluginRequest,
) (*pb.GetPluginResponse, error) {
	if !s.hasStores() {
		return &pb.GetPluginResponse{}, nil
	}

	var plugin *model.Plugin
	var err error

	if req.PluginId != "" {
		id, perr := strconv.ParseUint(req.PluginId, 10, 64)
		if perr != nil {
			return nil, NewPluginError(ErrCodeValidation, "plugin_id 格式无效").ToGRPCError()
		}
		plugin, err = s.pluginStore.Get(ctx, id)
	} else if req.PluginService != "" {
		plugin, err = s.pluginStore.GetByName(ctx, req.PluginService)
	} else {
		return nil, NewPluginError(ErrCodeValidation, "需要提供 plugin_id 或 plugin_service").ToGRPCError()
	}

	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取插件失败", err).ToGRPCError()
	}
	if plugin == nil {
		return nil, ErrPluginNotFound(req.PluginService).ToGRPCError()
	}

	return &pb.GetPluginResponse{
		Plugin: pluginModelToPB(plugin),
	}, nil
}

// ListPlugins lists plugins.
func (s *Service) ListPlugins(
	ctx context.Context,
	req *pb.ListPluginsRequest,
) (*pb.ListPluginsResponse, error) {
	if !s.hasStores() {
		return &pb.ListPluginsResponse{}, nil
	}

	// 构建查询选项
	opts := &pluginstore.ListOptions{
		Page:     int(req.Page),
		PageSize: int(req.PageSize),
		Filters:  make(map[string]interface{}),
	}

	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	// 添加过滤条件
	if req.Type != "" {
		opts.Filters["type"] = req.Type
	}
	if req.Status != "" {
		opts.Filters["status"] = req.Status
	}
	if req.HealthStatus != "" {
		opts.Filters["health_status"] = req.HealthStatus
	}

	// 设置排序
	if req.SortBy != "" {
		order := req.SortBy
		if req.SortOrder == "desc" {
			order += " DESC"
		} else {
			order += " ASC"
		}
		opts.OrderBy = order
	}

	// 查询插件列表
	plugins, total, err := s.pluginStore.List(ctx, opts)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "查询插件列表失败", err).ToGRPCError()
	}

	// 转换为 PB
	pbPlugins := make([]*pb.Plugin, 0, len(plugins))
	for _, p := range plugins {
		pbPlugins = append(pbPlugins, pluginModelToPB(p))
	}

	return &pb.ListPluginsResponse{
		Plugins:  pbPlugins,
		Total:    int32(total),
		Page:     int32(opts.Page),
		PageSize: int32(opts.PageSize),
	}, nil
}

// UpdatePlugin updates a plugin.
func (s *Service) UpdatePlugin(
	ctx context.Context,
	req *pb.UpdatePluginRequest,
) (*pb.UpdatePluginResponse, error) {
	if !s.hasStores() {
		return &pb.UpdatePluginResponse{}, nil
	}

	// 获取插件
	id, _ := strconv.ParseUint(req.PluginId, 10, 64)
	plugin, err := s.pluginStore.Get(ctx, id)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取插件失败", err).ToGRPCError()
	}
	if plugin == nil {
		return nil, ErrPluginNotFound(req.PluginId).ToGRPCError()
	}

	// 更新字段
	if req.DisplayName != "" {
		plugin.DisplayName = req.DisplayName
	}
	if req.Description != "" {
		plugin.Description = req.Description
	}
	if req.Endpoint != "" {
		if !isValidEndpoint(req.Endpoint) {
			return nil, ErrInvalidEndpoint(req.Endpoint).ToGRPCError()
		}
		plugin.Endpoint = req.Endpoint
	}

	// 更新配置
	if req.Config != nil {
		if req.Config.Timeout > 0 {
			plugin.Config.Timeout = int(req.Config.Timeout)
		}
		if req.Config.RetryCount > 0 {
			plugin.Config.RetryCount = int(req.Config.RetryCount)
		}
		if req.Config.CircuitBreaker != nil {
			plugin.Config.CircuitBreakerEnabled = req.Config.CircuitBreaker.Enabled
			if req.Config.CircuitBreaker.FailureThreshold > 0 {
				plugin.Config.CircuitBreakerThreshold = int(req.Config.CircuitBreaker.FailureThreshold)
			}
			if req.Config.CircuitBreaker.RecoveryTimeout > 0 {
				plugin.Config.CircuitBreakerRecovery = int(req.Config.CircuitBreaker.RecoveryTimeout)
			}
		}
	}

	// 更新标签
	if req.Labels != nil {
		plugin.Labels = model.StringMap(req.Labels)
	}

	// 保存更新
	if err := s.pluginStore.Update(ctx, plugin); err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "更新插件失败", err).ToGRPCError()
	}

	s.logger.Info("插件更新成功", zap.String("name", plugin.Name), zap.Uint64("id", plugin.ID))

	return &pb.UpdatePluginResponse{
		Plugin: pluginModelToPB(plugin),
	}, nil
}

// EnablePlugin enables a plugin.
func (s *Service) EnablePlugin(
	ctx context.Context,
	req *pb.EnablePluginRequest,
) (*pb.EnablePluginResponse, error) {
	if !s.hasStores() {
		return &pb.EnablePluginResponse{}, nil
	}

	id, _ := strconv.ParseUint(req.PluginId, 10, 64)
	plugin, err := s.pluginStore.Get(ctx, id)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取插件失败", err).ToGRPCError()
	}
	if plugin == nil {
		return nil, ErrPluginNotFound(req.PluginId).ToGRPCError()
	}

	// 更新状态为 active
	if err := s.pluginStore.UpdateStatus(ctx, id, PluginStatusActive); err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "启用插件失败", err).ToGRPCError()
	}

	plugin.Status = PluginStatusActive
	s.logger.Info("插件已启用", zap.String("name", plugin.Name), zap.Uint64("id", plugin.ID))

	return &pb.EnablePluginResponse{
		Plugin: pluginModelToPB(plugin),
	}, nil
}

// DisablePlugin disables a plugin.
func (s *Service) DisablePlugin(
	ctx context.Context,
	req *pb.DisablePluginRequest,
) (*pb.DisablePluginResponse, error) {
	if !s.hasStores() {
		return &pb.DisablePluginResponse{}, nil
	}

	id, _ := strconv.ParseUint(req.PluginId, 10, 64)
	plugin, err := s.pluginStore.Get(ctx, id)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取插件失败", err).ToGRPCError()
	}
	if plugin == nil {
		return nil, ErrPluginNotFound(req.PluginId).ToGRPCError()
	}

	// TODO: 如果 graceful=true，等待进行中的请求完成
	// 目前简单实现，直接禁用

	// 更新状态为 disabled
	if err := s.pluginStore.UpdateStatus(ctx, id, PluginStatusDisabled); err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "禁用插件失败", err).ToGRPCError()
	}

	plugin.Status = PluginStatusDisabled
	s.logger.Info("插件已禁用", zap.String("name", plugin.Name), zap.Uint64("id", plugin.ID))

	return &pb.DisablePluginResponse{
		Plugin:          pluginModelToPB(plugin),
		PendingRequests: 0, // TODO: 实现请求追踪
	}, nil
}

// DeprecatePlugin deprecates a plugin.
func (s *Service) DeprecatePlugin(
	ctx context.Context,
	req *pb.DeprecatePluginRequest,
) (*pb.DeprecatePluginResponse, error) {
	if !s.hasStores() {
		return &pb.DeprecatePluginResponse{}, nil
	}

	id, _ := strconv.ParseUint(req.PluginId, 10, 64)
	plugin, err := s.pluginStore.Get(ctx, id)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取插件失败", err).ToGRPCError()
	}
	if plugin == nil {
		return nil, ErrPluginNotFound(req.PluginId).ToGRPCError()
	}

	// 更新状态为 deprecated
	if err := s.pluginStore.UpdateStatus(ctx, id, PluginStatusDeprecated); err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "废弃插件失败", err).ToGRPCError()
	}

	plugin.Status = PluginStatusDeprecated
	s.logger.Info("插件已废弃",
		zap.String("name", plugin.Name),
		zap.Uint64("id", plugin.ID),
		zap.String("successor", req.SuccessorPluginId),
		zap.String("message", req.DeprecationMessage),
	)

	return &pb.DeprecatePluginResponse{
		Plugin: pluginModelToPB(plugin),
	}, nil
}

// RegisterInstance registers a plugin instance.
func (s *Service) RegisterInstance(
	ctx context.Context,
	req *pb.RegisterInstanceRequest,
) (*pb.RegisterInstanceResponse, error) {
	if !s.hasStores() {
		return &pb.RegisterInstanceResponse{}, nil
	}

	// 验证插件是否存在
	pluginID, _ := strconv.ParseUint(req.PluginId, 10, 64)
	plugin, err := s.pluginStore.Get(ctx, pluginID)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取插件失败", err).ToGRPCError()
	}
	if plugin == nil {
		return nil, ErrPluginNotFound(req.PluginId).ToGRPCError()
	}

	// 检查实例是否已存在
	existingInstance, err := s.instanceStore.GetByInstanceID(ctx, req.InstanceId)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "检查实例是否存在失败", err).ToGRPCError()
	}

	weight := int(req.Weight)
	if weight <= 0 {
		weight = DefaultWeight
	}

	var instance *model.PluginInstance
	if existingInstance != nil {
		// 实例已存在，更新信息
		instance = existingInstance
		instance.PluginID = pluginID
		instance.Endpoint = req.Endpoint
		instance.Weight = weight
		instance.Status = InstanceStatusActive
		instance.Health = model.PluginInstanceHealth{
			Status: HealthStatusUnknown,
		}

		if req.Metadata != nil {
			instance.Metadata.Host = req.Metadata.Host
			instance.Metadata.IP = req.Metadata.Ip
			instance.Metadata.Zone = req.Metadata.Zone
		}

		if err := s.instanceStore.Update(ctx, instance); err != nil {
			return nil, NewPluginErrorWithCause(ErrCodeInternal, "更新实例失败", err).ToGRPCError()
		}

		s.logger.Info("实例重新注册成功（已更新）",
			zap.String("plugin", plugin.Name),
			zap.String("instance_id", req.InstanceId),
		)
	} else {
		// 创建实例
		instance = &model.PluginInstance{
			PluginID:   pluginID,
			InstanceID: req.InstanceId,
			Endpoint:   req.Endpoint,
			Weight:     weight,
			Status:     InstanceStatusActive,
			Health: model.PluginInstanceHealth{
				Status: HealthStatusUnknown,
			},
		}

		if req.Metadata != nil {
			instance.Metadata.Host = req.Metadata.Host
			instance.Metadata.IP = req.Metadata.Ip
			instance.Metadata.Zone = req.Metadata.Zone
		}

		if err := s.instanceStore.Create(ctx, instance); err != nil {
			return nil, NewPluginErrorWithCause(ErrCodeInternal, "创建实例失败", err).ToGRPCError()
		}

		s.logger.Info("实例注册成功",
			zap.String("plugin", plugin.Name),
			zap.String("instance_id", req.InstanceId),
		)
	}

	return &pb.RegisterInstanceResponse{
		Instance: instanceModelToPB(instance),
	}, nil
}

// DeregisterInstance deregisters a plugin instance.
func (s *Service) DeregisterInstance(ctx context.Context, req *pb.DeregisterInstanceRequest) error {
	if !s.hasStores() {
		return nil
	}

	// 检查实例是否存在
	instance, err := s.instanceStore.GetByInstanceID(ctx, req.InstanceId)
	if err != nil {
		return NewPluginErrorWithCause(ErrCodeInternal, "获取实例失败", err).ToGRPCError()
	}
	if instance == nil {
		return ErrInstanceNotFound(req.InstanceId).ToGRPCError()
	}

	// 删除实例
	if err := s.instanceStore.DeleteByInstanceID(ctx, req.InstanceId); err != nil {
		return NewPluginErrorWithCause(ErrCodeInternal, "删除实例失败", err).ToGRPCError()
	}

	s.logger.Info("实例注销成功", zap.String("instance_id", req.InstanceId))
	return nil
}

// ListInstances lists plugin instances.
func (s *Service) ListInstances(
	ctx context.Context,
	req *pb.ListInstancesRequest,
) (*pb.ListInstancesResponse, error) {
	if !s.hasStores() {
		return &pb.ListInstancesResponse{}, nil
	}

	pluginID, _ := strconv.ParseUint(req.PluginId, 10, 64)

	opts := &pluginstore.ListOptions{
		Page:     1,
		PageSize: 100,
		Filters:  make(map[string]interface{}),
	}

	if req.Status != "" {
		opts.Filters["status"] = req.Status
	}
	if req.HealthStatus != "" {
		opts.Filters["health_status"] = req.HealthStatus
	}

	instances, total, err := s.instanceStore.ListByPlugin(ctx, pluginID, opts)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "查询实例列表失败", err).ToGRPCError()
	}

	pbInstances := make([]*pb.PluginInstance, 0, len(instances))
	for _, inst := range instances {
		pbInstances = append(pbInstances, instanceModelToPB(inst))
	}

	return &pb.ListInstancesResponse{
		Instances: pbInstances,
		Total:     int32(total),
	}, nil
}

// UpdateInstanceWeight updates instance weight.
func (s *Service) UpdateInstanceWeight(
	ctx context.Context,
	req *pb.UpdateInstanceWeightRequest,
) (*pb.UpdateInstanceWeightResponse, error) {
	if !s.hasStores() {
		return &pb.UpdateInstanceWeightResponse{}, nil
	}

	instance, err := s.instanceStore.GetByInstanceID(ctx, req.InstanceId)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取实例失败", err).ToGRPCError()
	}
	if instance == nil {
		return nil, ErrInstanceNotFound(req.InstanceId).ToGRPCError()
	}

	if err := s.instanceStore.UpdateWeight(ctx, instance.ID, int(req.Weight)); err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "更新实例权重失败", err).ToGRPCError()
	}

	instance.Weight = int(req.Weight)
	s.logger.Info("实例权重已更新",
		zap.String("instance_id", req.InstanceId),
		zap.Int32("weight", req.Weight),
	)

	return &pb.UpdateInstanceWeightResponse{
		Instance: instanceModelToPB(instance),
	}, nil
}

// DrainInstance drains a plugin instance.
func (s *Service) DrainInstance(
	ctx context.Context,
	req *pb.DrainInstanceRequest,
) (*pb.DrainInstanceResponse, error) {
	if !s.hasStores() {
		return &pb.DrainInstanceResponse{}, nil
	}

	instance, err := s.instanceStore.GetByInstanceID(ctx, req.InstanceId)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取实例失败", err).ToGRPCError()
	}
	if instance == nil {
		return nil, ErrInstanceNotFound(req.InstanceId).ToGRPCError()
	}

	// 更新状态为 draining
	if err := s.instanceStore.UpdateStatus(ctx, instance.ID, InstanceStatusDraining); err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "排空实例失败", err).ToGRPCError()
	}

	instance.Status = InstanceStatusDraining
	s.logger.Info("实例开始排空", zap.String("instance_id", req.InstanceId))

	return &pb.DrainInstanceResponse{
		Instance:        instanceModelToPB(instance),
		PendingRequests: 0, // TODO: 实现请求追踪
	}, nil
}

// instanceModelToPB 将 model.PluginInstance 转换为 pb.PluginInstance
func instanceModelToPB(inst *model.PluginInstance) *pb.PluginInstance {
	if inst == nil {
		return nil
	}

	pbInst := &pb.PluginInstance{
		Id:         fmt.Sprintf("%d", inst.ID),
		PluginId:   fmt.Sprintf("%d", inst.PluginID),
		InstanceId: inst.InstanceID,
		Endpoint:   inst.Endpoint,
		Weight:     int32(inst.Weight),
		Status:     inst.Status,
		Health: &pb.InstanceHealth{
			Status:       inst.Health.Status,
			FailureCount: int32(inst.Health.FailureCount),
		},
		Metadata: &pb.InstanceMetadata{
			Host: inst.Metadata.Host,
			Ip:   inst.Metadata.IP,
			Zone: inst.Metadata.Zone,
		},
		RegisteredAt: timestamppb.New(inst.RegisteredAt),
		UpdatedAt:    timestamppb.New(inst.UpdatedAt),
	}

	if inst.Health.LastHeartbeatAt != nil {
		pbInst.Health.LastHeartbeatAt = timestamppb.New(*inst.Health.LastHeartbeatAt)
	}

	return pbInst
}

// Heartbeat records instance heartbeat information.
func (s *Service) Heartbeat(
	ctx context.Context,
	req *pb.HeartbeatRequest,
) (*pb.HeartbeatResponse, error) {
	if !s.hasStores() {
		return &pb.HeartbeatResponse{Accepted: true, HeartbeatInterval: DefaultHeartbeatInterval}, nil
	}

	// 获取实例
	instance, err := s.instanceStore.GetByInstanceID(ctx, req.InstanceId)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取实例失败", err).ToGRPCError()
	}
	if instance == nil {
		return nil, ErrInstanceNotFound(req.InstanceId).ToGRPCError()
	}

	// 更新心跳时间
	if err := s.instanceStore.UpdateHeartbeat(ctx, instance.ID); err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "更新心跳失败", err).ToGRPCError()
	}

	// 记录心跳指标
	if s.metrics != nil {
		// 获取插件名称用于指标
		plugin, _ := s.pluginStore.Get(ctx, instance.PluginID)
		if plugin != nil {
			s.metrics.RecordHeartbeat(plugin.Name, req.InstanceId)
		}
	}

	return &pb.HeartbeatResponse{
		Accepted:          true,
		HeartbeatInterval: DefaultHeartbeatInterval,
	}, nil
}

// CheckHealth checks plugin health.
func (s *Service) CheckHealth(
	ctx context.Context,
	req *pb.CheckHealthRequest,
) (*pb.CheckHealthResponse, error) {
	if !s.hasStores() {
		return &pb.CheckHealthResponse{}, nil
	}

	var pluginID uint64
	if req.PluginId != "" {
		pluginID, _ = strconv.ParseUint(req.PluginId, 10, 64)
	} else if req.PluginService != "" {
		plugin, err := s.pluginStore.GetByName(ctx, req.PluginService)
		if err != nil || plugin == nil {
			return nil, ErrPluginNotFound(req.PluginService).ToGRPCError()
		}
		pluginID = plugin.ID
	}

	// 获取所有实例
	instances, err := s.instanceStore.ListActive(ctx, pluginID)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取实例列表失败", err).ToGRPCError()
	}

	// 检查每个实例的健康状态
	results := make([]*pb.InstanceHealthResult, 0, len(instances))
	now := time.Now()

	for _, inst := range instances {
		result := &pb.InstanceHealthResult{
			InstanceId: inst.InstanceID,
			Healthy:    inst.Health.Status == HealthStatusHealthy,
			Message:    "",
			LatencyMs:  0, // TODO: 实现实际的健康检查调用
			CheckedAt:  timestamppb.New(now),
		}
		results = append(results, result)
	}

	return &pb.CheckHealthResponse{
		PluginId:  fmt.Sprintf("%d", pluginID),
		Instances: results,
	}, nil
}

// BatchCheckHealth checks health for multiple plugins.
func (s *Service) BatchCheckHealth(
	ctx context.Context,
	req *pb.BatchCheckHealthRequest,
) (*pb.BatchCheckHealthResponse, error) {
	if !s.hasStores() {
		return &pb.BatchCheckHealthResponse{}, nil
	}

	results := make([]*pb.PluginHealthResult, 0)
	now := time.Now()

	// 如果指定了插件 ID 列表
	if len(req.PluginIds) > 0 {
		for _, idStr := range req.PluginIds {
			id, _ := strconv.ParseUint(idStr, 10, 64)
			plugin, err := s.pluginStore.Get(ctx, id)
			if err != nil || plugin == nil {
				continue
			}

			// 获取实例统计
			totalInstances, _ := s.instanceStore.CountByPlugin(ctx, id)
			activeInstances, _ := s.instanceStore.CountActiveByPlugin(ctx, id)

			results = append(results, &pb.PluginHealthResult{
				PluginId:         idStr,
				PluginService:    plugin.Name,
				HealthStatus:     plugin.Health.Status,
				HealthyInstances: int32(activeInstances),
				TotalInstances:   int32(totalInstances),
				CheckedAt:        timestamppb.New(now),
			})
		}
	} else if req.Type != "" {
		// 按类型批量检查
		plugins, _, err := s.pluginStore.ListByType(ctx, req.Type, nil)
		if err != nil {
			return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取插件列表失败", err).ToGRPCError()
		}

		for _, plugin := range plugins {
			totalInstances, _ := s.instanceStore.CountByPlugin(ctx, plugin.ID)
			activeInstances, _ := s.instanceStore.CountActiveByPlugin(ctx, plugin.ID)

			results = append(results, &pb.PluginHealthResult{
				PluginId:         fmt.Sprintf("%d", plugin.ID),
				PluginService:    plugin.Name,
				HealthStatus:     plugin.Health.Status,
				HealthyInstances: int32(activeInstances),
				TotalInstances:   int32(totalInstances),
				CheckedAt:        timestamppb.New(now),
			})
		}
	}

	return &pb.BatchCheckHealthResponse{
		Results: results,
	}, nil
}

// ExecuteAction executes a standard plugin action.
func (s *Service) ExecuteAction(
	ctx context.Context,
	req *pb.ExecuteActionRequest,
) (*pb.ExecuteActionResponse, error) {
	if req.PluginService == lifecycleHookPluginService {
		return s.executeLifecycleHook(ctx, req)
	}

	if !s.hasStores() {
		return &pb.ExecuteActionResponse{Success: true}, nil
	}

	// 获取插件
	var plugin *model.Plugin
	var err error

	if req.PluginId != "" {
		id, _ := strconv.ParseUint(req.PluginId, 10, 64)
		plugin, err = s.pluginStore.Get(ctx, id)
	} else if req.PluginService != "" {
		plugin, err = s.pluginStore.GetByName(ctx, req.PluginService)
	} else {
		return nil, NewPluginError(ErrCodeValidation, "需要提供 plugin_id 或 plugin_service").ToGRPCError()
	}

	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取插件失败", err).ToGRPCError()
	}
	if plugin == nil {
		return nil, ErrPluginNotFound(req.PluginService).ToGRPCError()
	}

	// 检查插件状态
	if plugin.Status == PluginStatusDisabled {
		return nil, ErrPluginDisabled(plugin.Name).ToGRPCError()
	}

	// 检查 Action 是否支持
	if !s.supportsAction(plugin, req.Action) {
		return nil, ErrActionNotSupported(plugin.Name, req.Action).ToGRPCError()
	}

	// 检查熔断状态
	if s.circuitMgr != nil && !s.circuitMgr.Allow(plugin.Name) {
		// 记录熔断拒绝指标
		if s.metrics != nil {
			s.metrics.RecordCircuitBreakerReject(plugin.Name)
		}
		return nil, NewCircuitOpenError(plugin.Name).ToGRPCError()
	}

	// 获取可用实例
	instances, err := s.instanceStore.ListAvailable(ctx, plugin.ID)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取可用实例失败", err).ToGRPCError()
	}
	if len(instances) == 0 {
		return nil, ErrNoHealthyInstance(plugin.Name).ToGRPCError()
	}

	// 使用负载均衡选择实例
	var selectedInstance *model.PluginInstance
	if s.loadBalancer != nil {
		selectedInstance = s.loadBalancer.Select(instances, req.ComponentId)
	} else {
		selectedInstance = instances[0]
	}

	if selectedInstance == nil {
		return nil, ErrNoHealthyInstance(plugin.Name).ToGRPCError()
	}

	// 记录负载均衡选择指标
	if s.metrics != nil {
		s.metrics.RecordLoadBalancerSelection(plugin.Name, "weighted_round_robin", selectedInstance.InstanceID)
		s.metrics.IncrCallInFlight(plugin.Name)
	}

	// 准备调用请求
	requestID := generateRequestID()
	startTime := time.Now()

	// 构建代理请求
	proxyReq := &ProxyRequest{
		Action:        req.Action,
		ComponentID:   req.ComponentId,
		ComponentType: req.ComponentType,
		Input:         make(map[string]interface{}),
		Credentials:   make(map[string]string),
		Context:       req.Context,
		Timeout:       time.Duration(req.Timeout) * time.Second,
		RequestID:     requestID,
		InstanceType:  req.InstanceType,
	}

	// 解析配置参数
	if req.Config != nil {
		proxyReq.Input = req.Config.AsMap()
	}

	// 解析凭证参数
	if req.Credentials != nil {
		for k, v := range req.Credentials.AsMap() {
			if str, ok := v.(string); ok {
				proxyReq.Credentials[k] = str
			}
		}
	}

	// 执行调用
	var proxyResp *ProxyResponse
	var callErr error

	if s.proxy != nil {
		proxyResp, callErr = s.proxy.Call(ctx, selectedInstance, proxyReq)
	} else {
		// 没有代理时返回模拟成功响应
		proxyResp = &ProxyResponse{
			Success:  true,
			Output:   make(map[string]interface{}),
			Duration: time.Since(startTime),
		}
	}

	// 计算调用耗时
	durationSeconds := time.Since(startTime).Seconds()

	// 减少进行中调用计数
	if s.metrics != nil {
		s.metrics.DecrCallInFlight(plugin.Name)
	}

	// 更新熔断器状态
	// 熔断器仅对传输层错误（连接失败、超时等）计数，
	// 业务级失败（success=false）不计入，因为插件服务本身是可用的。
	if s.circuitMgr != nil {
		if callErr != nil {
			s.circuitMgr.RecordFailure(plugin.Name)
		} else {
			s.circuitMgr.RecordSuccess(plugin.Name)
		}
	}

	// 记录调用日志
	callLog := &model.PluginCallLog{
		PluginID:      plugin.ID,
		PluginService: plugin.Name,
		InstanceID:    selectedInstance.InstanceID,
		Action:        req.Action,
		ComponentID:   req.ComponentId,
		ComponentType: req.ComponentType,
		TaskID:        req.TaskId,
		RequestID:     requestID,
		DurationMS:    time.Since(startTime).Milliseconds(),
	}

	if callErr != nil {
		callLog.Status = CallStatusFailed
		callLog.ErrorMessage = callErr.Error()
		// 记录调用失败指标
		if s.metrics != nil {
			s.metrics.RecordCall(plugin.Name, req.Action, "failed", durationSeconds)
			s.metrics.RecordCallError(plugin.Name, req.Action, ErrCodeInternal)
		}
		if err := s.callLogStore.Create(ctx, callLog); err != nil {
			s.logger.Error("记录调用日志失败", zap.Error(err))
		}
		return nil, ErrPluginCallFailed(plugin.Name, callErr).ToGRPCError()
	}

	if proxyResp != nil && !proxyResp.Success {
		callLog.Status = CallStatusFailed
		callLog.ErrorCode = proxyResp.ErrorCode
		callLog.ErrorMessage = proxyResp.ErrorMsg
		// 记录调用失败指标
		if s.metrics != nil {
			s.metrics.RecordCall(plugin.Name, req.Action, "failed", durationSeconds)
			s.metrics.RecordCallError(plugin.Name, req.Action, proxyResp.ErrorCode)
		}
	} else {
		callLog.Status = CallStatusSuccess
		// 记录调用成功指标
		if s.metrics != nil {
			s.metrics.RecordCall(plugin.Name, req.Action, "success", durationSeconds)
		}
	}

	if err := s.callLogStore.Create(ctx, callLog); err != nil {
		s.logger.Error("记录调用日志失败", zap.Error(err))
	}

	var success bool
	var errCode, errMsg string
	if proxyResp != nil {
		success = proxyResp.Success
		errCode = proxyResp.ErrorCode
		errMsg = proxyResp.ErrorMsg
	}

	s.logger.Info("执行 Action 完成",
		zap.String("plugin", plugin.Name),
		zap.String("action", req.Action),
		zap.String("instance", selectedInstance.InstanceID),
		zap.String("request_id", requestID),
		zap.Bool("success", success),
		zap.Int64("duration_ms", callLog.DurationMS),
	)

	// 构建响应，确保 Output 和组件状态正确传递给上层
	resp := &pb.ExecuteActionResponse{
		Success:      success,
		ErrorCode:    errCode,
		ErrorMessage: errMsg,
		DurationMs:   int32(callLog.DurationMS),
		InstanceId:   selectedInstance.InstanceID,
	}

	// 传递组件状态字段（从 Custom Plugin 透传，上层可直接判断）
	if proxyResp != nil {
		resp.ComponentReady = proxyResp.ComponentReady
		resp.ComponentPhase = proxyResp.ComponentPhase
		resp.ComponentMessage = proxyResp.ComponentMessage
	}

	// 传递 Output（包含组件完整信息）
	if proxyResp != nil && len(proxyResp.Output) > 0 {
		outputStruct, err := structpb.NewStruct(proxyResp.Output)
		if err != nil {
			s.logger.Warn("转换 Output 失败，跳过 Output 传递",
				zap.String("plugin", plugin.Name),
				zap.Error(err),
			)
		} else {
			resp.Output = outputStruct
		}
	}

	return resp, nil
}

// hookOutputMapToProtoStruct 将 Hook 执行器返回的 map 转为 protobuf Struct，供 gRPC 回传与任务步骤 outputResult。
// 若 structpb 无法编码（如非有限数值），则回退为单字段 JSON 字符串，避免静默丢失输出。
func hookOutputMapToProtoStruct(output map[string]any, logger *zap.Logger) *structpb.Struct {
	if len(output) == 0 {
		return nil
	}
	converted, convErr := structpb.NewStruct(output)
	if convErr == nil {
		return converted
	}
	if logger != nil {
		logger.Warn("hook output structpb conversion failed, using JSON string fallback", zap.Error(convErr))
	}
	b, err := json.Marshal(output)
	if err != nil {
		if logger != nil {
			logger.Warn("hook output json.Marshal failed", zap.Error(err))
		}
		return nil
	}
	fallback := map[string]any{"hook_output_json": string(b)}
	fbStruct, fbErr := structpb.NewStruct(fallback)
	if fbErr != nil && logger != nil {
		logger.Warn("hook output JSON fallback structpb failed", zap.Error(fbErr))
	}
	return fbStruct
}

func (s *Service) executeLifecycleHook(
	ctx context.Context,
	req *pb.ExecuteActionRequest,
) (*pb.ExecuteActionResponse, error) {
	if s.hookExecutor == nil {
		return nil, NewPluginError(ErrCodeValidation, "lifecycle hook executor not configured").ToGRPCError()
	}

	config := map[string]any{}
	if req.Config != nil {
		config = req.Config.AsMap()
	}
	input, _ := config["input"].(map[string]any)
	if input == nil {
		input = config
	}
	hookCtxMap, _ := config["context"].(map[string]any)

	hookName := stringFromMap(hookCtxMap, "name")
	hookEvent := stringFromMap(hookCtxMap, "hookEvent")
	templateRef := stringFromMap(hookCtxMap, "templateRef")
	stepKey := stringFromMap(hookCtxMap, "stepKey")
	componentName := stringFromMap(hookCtxMap, "componentName")
	required := boolFromMap(hookCtxMap, "required")
	operator := stringFromMap(hookCtxMap, "operator")
	environmentID := uint64FromMap(hookCtxMap, "environmentId")

	hctx := hookexecutor.HookCtx{
		Ctx:            ctx,
		ComponentID:    req.ComponentId,
		ComponentName:  componentName,
		ComponentType:  req.ComponentType,
		EnvironmentID:  environmentID,
		HookName:       hookName,
		HookEvent:      hookEvent,
		TemplateRef:    templateRef,
		Required:       required,
		Operator:       operator,
		TaskID:         req.TaskId,
		StepKey:        stepKey,
		LogStore:       s.hookLogStore,
		IdempotentSkip: boolFromMap(hookCtxMap, "idempotentSkip"),
	}

	start := time.Now()
	output, err := s.hookExecutor.Execute(hctx, input)
	duration := int32(time.Since(start).Milliseconds())
	if err != nil {
		return &pb.ExecuteActionResponse{
			Success:      false,
			ErrorCode:    ErrCodePluginCallFailed,
			ErrorMessage: err.Error(),
			DurationMs:   duration,
		}, nil
	}

	outputStruct := hookOutputMapToProtoStruct(output, s.logger)
	return &pb.ExecuteActionResponse{
		Success:    true,
		Output:     outputStruct,
		DurationMs: duration,
		InstanceId: lifecycleHookPluginService,
	}, nil
}

func stringFromMap(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func boolFromMap(m map[string]any, key string) bool {
	if m == nil {
		return false
	}
	if v, ok := m[key].(bool); ok {
		return v
	}
	return false
}

func uint64FromMap(m map[string]any, key string) uint64 {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return uint64(v)
	case int:
		return uint64(v)
	case int64:
		return uint64(v)
	case uint64:
		return v
	case string:
		parsed, _ := strconv.ParseUint(v, 10, 64)
		return parsed
	default:
		return 0
	}
}

// ExecuteCustomAction executes a custom plugin action.
func (s *Service) ExecuteCustomAction(
	ctx context.Context,
	req *pb.ExecuteCustomActionRequest,
) (*pb.ExecuteCustomActionResponse, error) {
	if !s.hasStores() {
		return &pb.ExecuteCustomActionResponse{Success: true}, nil
	}

	// 获取插件
	var plugin *model.Plugin
	var err error

	if req.PluginId != "" {
		id, _ := strconv.ParseUint(req.PluginId, 10, 64)
		plugin, err = s.pluginStore.Get(ctx, id)
	} else if req.PluginService != "" {
		plugin, err = s.pluginStore.GetByName(ctx, req.PluginService)
	} else {
		return nil, NewPluginError(ErrCodeValidation, "需要提供 plugin_id 或 plugin_service").ToGRPCError()
	}

	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取插件失败", err).ToGRPCError()
	}
	if plugin == nil {
		return nil, ErrPluginNotFound(req.PluginService).ToGRPCError()
	}

	// 检查插件状态
	if plugin.Status == PluginStatusDisabled {
		return nil, ErrPluginDisabled(plugin.Name).ToGRPCError()
	}

	// TODO: 检查自定义 Action 是否存在，验证输入参数 Schema

	// 获取可用实例
	instances, err := s.instanceStore.ListAvailable(ctx, plugin.ID)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取可用实例失败", err).ToGRPCError()
	}
	if len(instances) == 0 {
		return nil, ErrNoHealthyInstance(plugin.Name).ToGRPCError()
	}

	selectedInstance := instances[0]

	// 记录调用日志
	startTime := time.Now()
	callLog := &model.PluginCallLog{
		PluginID:      plugin.ID,
		PluginService: plugin.Name,
		InstanceID:    selectedInstance.InstanceID,
		Action:        req.ActionName,
		ComponentID:   req.ComponentId,
		ComponentType: req.ComponentType,
		TaskID:        req.TaskId,
		RequestID:     generateRequestID(),
		Status:        CallStatusSuccess,
		DurationMS:    0,
	}

	// TODO: 实际调用插件的 gRPC 接口

	callLog.DurationMS = time.Since(startTime).Milliseconds()
	if err := s.callLogStore.Create(ctx, callLog); err != nil {
		s.logger.Error("记录调用日志失败", zap.Error(err))
	}

	return &pb.ExecuteCustomActionResponse{
		Success:    true,
		DurationMs: int32(callLog.DurationMS),
		InstanceId: selectedInstance.InstanceID,
	}, nil
}

// BatchExecuteAction executes actions in batch.
func (s *Service) BatchExecuteAction(
	ctx context.Context,
	req *pb.BatchExecuteActionRequest,
) (*pb.BatchExecuteActionResponse, error) {
	if !s.hasStores() {
		return &pb.BatchExecuteActionResponse{}, nil
	}

	results := make([]*pb.ComponentActionResult, 0, len(req.Items))
	var succeeded, failed int32

	for _, item := range req.Items {
		// 为每个组件执行 Action
		execReq := &pb.ExecuteActionRequest{
			Action:        req.Action,
			PluginService: item.PluginService,
			ComponentId:   item.ComponentId,
			ComponentType: item.ComponentType,
			Config:        item.Config,
			Credentials:   item.Credentials,
			Context:       item.Context,
			TaskId:        req.TaskId,
		}

		execResp, err := s.ExecuteAction(ctx, execReq)

		result := &pb.ComponentActionResult{
			ComponentId: item.ComponentId,
		}

		if err != nil {
			result.Success = false
			result.ErrorMessage = err.Error()
			failed++

			// 如果配置了遇错停止
			if req.StopOnError {
				results = append(results, result)
				break
			}
		} else {
			result.Success = execResp.Success
			result.Output = execResp.Output
			result.DurationMs = execResp.DurationMs
			succeeded++
		}

		results = append(results, result)
	}

	return &pb.BatchExecuteActionResponse{
		Total:     int32(len(req.Items)),
		Succeeded: succeeded,
		Failed:    failed,
		Results:   results,
	}, nil
}

// supportsAction 检查插件是否支持指定的 Action
func (s *Service) supportsAction(plugin *model.Plugin, action string) bool {
	for _, a := range plugin.Capabilities.StandardActions {
		if a == action {
			return true
		}
	}
	return false
}

// generateRequestID 生成请求 ID
func generateRequestID() string {
	return fmt.Sprintf("req-%d", time.Now().UnixNano())
}

// GetPluginCapabilities gets plugin capabilities.
func (s *Service) GetPluginCapabilities(
	ctx context.Context,
	req *pb.GetPluginCapabilitiesRequest,
) (*pb.GetPluginCapabilitiesResponse, error) {
	if !s.hasStores() {
		return &pb.GetPluginCapabilitiesResponse{}, nil
	}

	var plugin *model.Plugin
	var err error

	if req.PluginId != "" {
		id, _ := strconv.ParseUint(req.PluginId, 10, 64)
		plugin, err = s.pluginStore.Get(ctx, id)
	} else if req.PluginService != "" {
		plugin, err = s.pluginStore.GetByName(ctx, req.PluginService)
	} else {
		return nil, NewPluginError(ErrCodeValidation, "需要提供 plugin_id 或 plugin_service").ToGRPCError()
	}

	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取插件失败", err).ToGRPCError()
	}
	if plugin == nil {
		return nil, ErrPluginNotFound(req.PluginService).ToGRPCError()
	}

	return &pb.GetPluginCapabilitiesResponse{
		PluginId:      fmt.Sprintf("%d", plugin.ID),
		PluginService: plugin.Name,
		Capabilities: &pb.PluginCapabilities{
			StandardActions:     []string(plugin.Capabilities.StandardActions),
			SupportedComponents: []string(plugin.Capabilities.SupportedComponents),
		},
	}, nil
}

// FindPluginsForComponent finds plugins for a component.
func (s *Service) FindPluginsForComponent(
	ctx context.Context,
	req *pb.FindPluginsForComponentRequest,
) (*pb.FindPluginsForComponentResponse, error) {
	if !s.hasStores() {
		return &pb.FindPluginsForComponentResponse{}, nil
	}

	plugins, err := s.pluginStore.ListByComponentType(ctx, req.ComponentType)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "查询插件失败", err).ToGRPCError()
	}

	// 过滤：只返回支持指定 Action 的插件
	var filteredPlugins []*model.Plugin
	for _, p := range plugins {
		// 如果只要求健康的插件
		if req.HealthyOnly && p.Health.Status != HealthStatusHealthy {
			continue
		}
		// 如果指定了 Action，检查是否支持
		if req.Action != "" && !s.supportsAction(p, req.Action) {
			continue
		}
		filteredPlugins = append(filteredPlugins, p)
	}

	pbPlugins := make([]*pb.Plugin, 0, len(filteredPlugins))
	for _, p := range filteredPlugins {
		pbPlugins = append(pbPlugins, pluginModelToPB(p))
	}

	return &pb.FindPluginsForComponentResponse{
		Plugins: pbPlugins,
	}, nil
}

// ListCallLogs lists plugin call logs.
func (s *Service) ListCallLogs(
	ctx context.Context,
	req *pb.ListCallLogsRequest,
) (*pb.ListCallLogsResponse, error) {
	if !s.hasStores() {
		return &pb.ListCallLogsResponse{}, nil
	}

	opts := &pluginstore.ListOptions{
		Page:     int(req.Page),
		PageSize: int(req.PageSize),
		Filters:  make(map[string]interface{}),
	}

	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	// 添加过滤条件
	if req.PluginId != "" {
		pluginID, _ := strconv.ParseUint(req.PluginId, 10, 64)
		opts.Filters["plugin_id"] = pluginID
	}
	if req.ComponentId != "" {
		opts.Filters["component_id"] = req.ComponentId
	}
	if req.TaskId != "" {
		opts.Filters["task_id"] = req.TaskId
	}
	if req.Action != "" {
		opts.Filters["action"] = req.Action
	}
	if req.Status != "" {
		opts.Filters["status"] = req.Status
	}

	logs, total, err := s.callLogStore.List(ctx, opts)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "查询调用日志失败", err).ToGRPCError()
	}

	pbLogs := make([]*pb.CallLog, 0, len(logs))
	for _, log := range logs {
		pbLogs = append(pbLogs, callLogModelToPB(log))
	}

	return &pb.ListCallLogsResponse{
		Logs:     pbLogs,
		Total:    int32(total),
		Page:     int32(opts.Page),
		PageSize: int32(opts.PageSize),
	}, nil
}

// GetCallStatistics gets plugin call statistics.
func (s *Service) GetCallStatistics(
	ctx context.Context,
	req *pb.GetCallStatisticsRequest,
) (*pb.GetCallStatisticsResponse, error) {
	if !s.hasStores() {
		return &pb.GetCallStatisticsResponse{}, nil
	}

	pluginID, _ := strconv.ParseUint(req.PluginId, 10, 64)

	startTime := time.Now().Add(-24 * time.Hour) // 默认最近 24 小时
	endTime := time.Now()

	if req.StartTime != nil {
		startTime = req.StartTime.AsTime()
	}
	if req.EndTime != nil {
		endTime = req.EndTime.AsTime()
	}

	stats, err := s.callLogStore.GetStatistics(ctx, pluginID, startTime, endTime)
	if err != nil {
		return nil, NewPluginErrorWithCause(ErrCodeInternal, "获取调用统计失败", err).ToGRPCError()
	}

	var successRate float64
	if stats.TotalCalls > 0 {
		successRate = float64(stats.SuccessCalls) / float64(stats.TotalCalls) * 100
	}

	return &pb.GetCallStatisticsResponse{
		TotalCalls:    stats.TotalCalls,
		SuccessCalls:  stats.SuccessCalls,
		FailedCalls:   stats.FailedCalls,
		SuccessRate:   successRate,
		AvgDurationMs: stats.AvgDuration,
		// TODO: 实现 P99 和时间序列数据
	}, nil
}

// callLogModelToPB 将 model.PluginCallLog 转换为 pb.CallLog
func callLogModelToPB(log *model.PluginCallLog) *pb.CallLog {
	if log == nil {
		return nil
	}

	return &pb.CallLog{
		Id:            fmt.Sprintf("%d", log.ID),
		PluginId:      fmt.Sprintf("%d", log.PluginID),
		PluginService: log.PluginService,
		InstanceId:    log.InstanceID,
		Action:        log.Action,
		ComponentId:   log.ComponentID,
		ComponentType: log.ComponentType,
		TaskId:        log.TaskID,
		RequestId:     log.RequestID,
		Status:        log.Status,
		ErrorCode:     log.ErrorCode,
		ErrorMessage:  log.ErrorMessage,
		DurationMs:    int32(log.DurationMS),
		RetryCount:    int32(log.RetryCount),
		CreatedAt:     timestamppb.New(log.CreatedAt),
	}
}

// ===============================
// JSON Schema 校验
// ===============================

// validateInputSchema 验证输入参数是否符合 JSON Schema。
// 委托给公共包 pkg/jsonschema 实现，保持接口向后兼容。
func validateInputSchema(schema map[string]interface{}, input map[string]interface{}) *jsonschema.ValidationResult {
	return jsonschema.ValidateData(schema, input)
}

// validateFieldType 验证字段值是否符合期望类型。
// 委托给公共包 pkg/jsonschema 实现，保持向后兼容。
func validateFieldType(value interface{}, expectedType string) bool {
	result := jsonschema.ValidateData(
		map[string]any{"type": "object", "properties": map[string]any{"v": map[string]any{"type": expectedType}}},
		map[string]any{"v": value},
	)
	return result.Valid
}

// ===============================
// 调用日志清理
// ===============================

// CallLogCleanerConfig 调用日志清理配置
type CallLogCleanerConfig struct {
	// RetentionDays 日志保留天数
	RetentionDays int
	// CleanInterval 清理间隔
	CleanInterval time.Duration
}

// DefaultCallLogCleanerConfig 返回默认清理配置
func DefaultCallLogCleanerConfig() *CallLogCleanerConfig {
	return &CallLogCleanerConfig{
		RetentionDays: DefaultCallLogRetentionDays,
		CleanInterval: 24 * time.Hour, // 每天清理一次
	}
}

// CallLogCleaner 调用日志清理器
type CallLogCleaner struct {
	config       *CallLogCleanerConfig
	callLogStore pluginstore.PluginCallLogStore
	logger       *zap.Logger
	stopCh       chan struct{}
}

// NewCallLogCleaner 创建调用日志清理器
func NewCallLogCleaner(
	config *CallLogCleanerConfig,
	callLogStore pluginstore.PluginCallLogStore,
	logger *zap.Logger,
) *CallLogCleaner {
	if config == nil {
		config = DefaultCallLogCleanerConfig()
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &CallLogCleaner{
		config:       config,
		callLogStore: callLogStore,
		logger:       logger,
		stopCh:       make(chan struct{}),
	}
}

// Run 运行定时清理任务
func (c *CallLogCleaner) Run(ctx context.Context) error {
	ticker := time.NewTicker(c.config.CleanInterval)
	defer ticker.Stop()

	c.logger.Info("调用日志清理任务已启动",
		zap.Int("retention_days", c.config.RetentionDays),
		zap.Duration("interval", c.config.CleanInterval),
	)

	// 启动时先执行一次清理
	c.cleanup(ctx)

	for {
		select {
		case <-ctx.Done():
			c.logger.Info("调用日志清理任务停止（上下文取消）")
			return ctx.Err()
		case <-c.stopCh:
			c.logger.Info("调用日志清理任务停止")
			return nil
		case <-ticker.C:
			c.cleanup(ctx)
		}
	}
}

// Stop 停止清理任务
func (c *CallLogCleaner) Stop() {
	close(c.stopCh)
}

// cleanup 执行清理操作
func (c *CallLogCleaner) cleanup(ctx context.Context) {
	// 计算截止时间
	cutoff := time.Now().AddDate(0, 0, -c.config.RetentionDays)

	deleted, err := c.callLogStore.DeleteOlderThan(ctx, cutoff)
	if err != nil {
		c.logger.Error("清理调用日志失败", zap.Error(err))
		return
	}

	if deleted > 0 {
		c.logger.Info("调用日志清理完成",
			zap.Int64("deleted", deleted),
			zap.Time("cutoff", cutoff),
		)
	}
}

// ===============================
// 时间序列数据聚合
// ===============================

// TimeSeriesGranularity 时间序列粒度
type TimeSeriesGranularity string

// TimeSeriesGranularity constants define call-statistic aggregation buckets.
const (
	GranularityMinute TimeSeriesGranularity = "minute"
	GranularityHour   TimeSeriesGranularity = "hour"
	GranularityDay    TimeSeriesGranularity = "day"
)

// TimeSeriesPoint 时间序列数据点
type TimeSeriesPoint struct {
	Timestamp    time.Time // 时间戳
	TotalCalls   int64     // 调用总数
	SuccessCalls int64     // 成功调用数
	FailedCalls  int64     // 失败调用数
	AvgDuration  float64   // 平均耗时
}

// AggregateTimeSeries 聚合时间序列数据
// 注意：此函数需要数据库支持，当前为简化实现
func (s *Service) AggregateTimeSeries(
	ctx context.Context,
	pluginID uint64,
	startTime, endTime time.Time,
	granularity TimeSeriesGranularity,
) ([]TimeSeriesPoint, error) {
	if !s.hasStores() {
		return nil, nil
	}

	// 获取时间范围内的所有日志
	opts := &pluginstore.ListOptions{
		Page:     1,
		PageSize: 10000, // 获取大量数据用于聚合
		Filters: map[string]interface{}{
			"plugin_id": pluginID,
		},
	}

	logs, _, err := s.callLogStore.List(ctx, opts)
	if err != nil {
		return nil, err
	}

	// 按时间粒度分组
	buckets := make(map[time.Time]*TimeSeriesPoint)

	for _, log := range logs {
		// 检查时间范围
		if log.CreatedAt.Before(startTime) || log.CreatedAt.After(endTime) {
			continue
		}

		// 计算桶的时间戳
		bucketTime := truncateTime(log.CreatedAt, granularity)

		point, exists := buckets[bucketTime]
		if !exists {
			point = &TimeSeriesPoint{Timestamp: bucketTime}
			buckets[bucketTime] = point
		}

		point.TotalCalls++
		if log.Status == CallStatusSuccess {
			point.SuccessCalls++
		} else {
			point.FailedCalls++
		}
		// 累加耗时用于后续计算平均值
		point.AvgDuration += float64(log.DurationMS)
	}

	// 计算平均值并转换为切片
	result := make([]TimeSeriesPoint, 0, len(buckets))
	for _, point := range buckets {
		if point.TotalCalls > 0 {
			point.AvgDuration = point.AvgDuration / float64(point.TotalCalls)
		}
		result = append(result, *point)
	}

	// 按时间排序
	sortTimeSeriesPoints(result)

	return result, nil
}

// truncateTime 按粒度截断时间
func truncateTime(t time.Time, granularity TimeSeriesGranularity) time.Time {
	switch granularity {
	case GranularityMinute:
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, t.Location())
	case GranularityHour:
		return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location())
	case GranularityDay:
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	default:
		return t
	}
}

// sortTimeSeriesPoints 按时间排序
func sortTimeSeriesPoints(points []TimeSeriesPoint) {
	for i := 1; i < len(points); i++ {
		j := i
		for j > 0 && points[j].Timestamp.Before(points[j-1].Timestamp) {
			points[j], points[j-1] = points[j-1], points[j]
			j--
		}
	}
}
