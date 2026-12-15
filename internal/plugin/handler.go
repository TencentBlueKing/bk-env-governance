// Package plugin provides plugin management handlers.
package plugin

import (
	"context"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	hookexecutor "github.com/Tencent/bk-env-governance/internal/hook/executor"
	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
	pluginstore "github.com/Tencent/bk-env-governance/pkg/store/plugin"
	"go.uber.org/zap"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Handler handles plugin gRPC requests.
type Handler struct {
	svc     *Service
	logger  *zap.Logger
	metrics *Metrics
}

// HandlerOption 是 Handler 的配置选项
type HandlerOption func(*Handler)

// WithLogger 设置日志记录器
func WithLogger(logger *zap.Logger) HandlerOption {
	return func(h *Handler) {
		h.logger = logger
	}
}

// NewHandler creates a new plugin handler.
// 如果没有提供 Store，将创建空壳 Service（向后兼容）
func NewHandler(opts ...HandlerOption) *Handler {
	h := &Handler{
		svc:    NewService(),
		logger: zap.NewNop(),
	}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// NewHandlerWithStores 使用指定的 Store 创建 Handler（推荐方式）
func NewHandlerWithStores(
	pluginStore pluginstore.PluginStore,
	instanceStore pluginstore.PluginInstanceStore,
	callLogStore pluginstore.PluginCallLogStore,
	logger *zap.Logger,
) *Handler {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Handler{
		svc:     NewServiceWithStores(pluginStore, instanceStore, callLogStore, logger),
		logger:  logger,
		metrics: nil, // 延迟初始化，避免测试时自动注册
	}
}

// SetMetrics sets the Prometheus metrics collector.
func (h *Handler) SetMetrics(m *Metrics) {
	h.metrics = m
	h.svc.SetMetrics(m)
}

// SetHookRuntime configures lifecycle hook execution dependencies.
func (h *Handler) SetHookRuntime(exec *hookexecutor.HookExecutor, logStore hookexecution.Store) {
	h.svc.SetHookRuntime(exec, logStore)
}

// UpdatePluginMetrics updates plugin-related Prometheus metrics.
func (h *Handler) UpdatePluginMetrics(ctx context.Context) error {
	if h.metrics == nil || h.svc.pluginStore == nil {
		return nil
	}

	// 统计各状态的插件数量
	activeCount, err := h.svc.pluginStore.CountByStatus(ctx, PluginStatusActive)
	if err != nil {
		h.logger.Warn("CountByStatus(active) failed", zap.Error(err))
	}
	disabledCount, err := h.svc.pluginStore.CountByStatus(ctx, PluginStatusDisabled)
	if err != nil {
		h.logger.Warn("CountByStatus(disabled) failed", zap.Error(err))
	}
	deprecatedCount, err := h.svc.pluginStore.CountByStatus(ctx, PluginStatusDeprecated)
	if err != nil {
		h.logger.Warn("CountByStatus(deprecated) failed", zap.Error(err))
	}

	h.metrics.SetPluginsTotal(PluginStatusActive, float64(activeCount))
	h.metrics.SetPluginsTotal(PluginStatusDisabled, float64(disabledCount))
	h.metrics.SetPluginsTotal(PluginStatusDeprecated, float64(deprecatedCount))

	// 统计各健康状态的插件数量
	healthyCount, err := h.svc.pluginStore.CountByHealthStatus(ctx, HealthStatusHealthy)
	if err != nil {
		h.logger.Warn("CountByHealthStatus(healthy) failed", zap.Error(err))
	}
	unhealthyCount, err := h.svc.pluginStore.CountByHealthStatus(ctx, HealthStatusUnhealthy)
	if err != nil {
		h.logger.Warn("CountByHealthStatus(unhealthy) failed", zap.Error(err))
	}

	h.metrics.SetPluginsHealthy("all", float64(healthyCount))
	h.metrics.SetPluginsHealthy("unhealthy", float64(unhealthyCount))

	return nil
}

// RegisterPlugin registers a plugin.
func (h *Handler) RegisterPlugin(
	ctx context.Context,
	req *pb.RegisterPluginRequest,
	rsp *pb.RegisterPluginResponse,
) error {
	result, err := h.svc.RegisterPlugin(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeregisterPlugin deregisters a plugin.
func (h *Handler) DeregisterPlugin(
	ctx context.Context,
	req *pb.DeregisterPluginRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeregisterPlugin(ctx, req)
}

// GetPlugin gets a plugin.
func (h *Handler) GetPlugin(
	ctx context.Context,
	req *pb.GetPluginRequest,
	rsp *pb.GetPluginResponse,
) error {
	result, err := h.svc.GetPlugin(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListPlugins lists plugins.
func (h *Handler) ListPlugins(
	ctx context.Context,
	req *pb.ListPluginsRequest,
	rsp *pb.ListPluginsResponse,
) error {
	result, err := h.svc.ListPlugins(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdatePlugin updates a plugin.
func (h *Handler) UpdatePlugin(
	ctx context.Context,
	req *pb.UpdatePluginRequest,
	rsp *pb.UpdatePluginResponse,
) error {
	result, err := h.svc.UpdatePlugin(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// EnablePlugin enables a plugin.
func (h *Handler) EnablePlugin(
	ctx context.Context,
	req *pb.EnablePluginRequest,
	rsp *pb.EnablePluginResponse,
) error {
	result, err := h.svc.EnablePlugin(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DisablePlugin disables a plugin.
func (h *Handler) DisablePlugin(
	ctx context.Context,
	req *pb.DisablePluginRequest,
	rsp *pb.DisablePluginResponse,
) error {
	result, err := h.svc.DisablePlugin(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeprecatePlugin deprecates a plugin.
func (h *Handler) DeprecatePlugin(
	ctx context.Context,
	req *pb.DeprecatePluginRequest,
	rsp *pb.DeprecatePluginResponse,
) error {
	result, err := h.svc.DeprecatePlugin(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// RegisterInstance registers a plugin instance.
func (h *Handler) RegisterInstance(
	ctx context.Context,
	req *pb.RegisterInstanceRequest,
	rsp *pb.RegisterInstanceResponse,
) error {
	result, err := h.svc.RegisterInstance(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DeregisterInstance deregisters a plugin instance.
func (h *Handler) DeregisterInstance(
	ctx context.Context,
	req *pb.DeregisterInstanceRequest,
	rsp *emptypb.Empty,
) error {
	return h.svc.DeregisterInstance(ctx, req)
}

// ListInstances lists plugin instances.
func (h *Handler) ListInstances(
	ctx context.Context,
	req *pb.ListInstancesRequest,
	rsp *pb.ListInstancesResponse,
) error {
	result, err := h.svc.ListInstances(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// UpdateInstanceWeight updates instance weight.
func (h *Handler) UpdateInstanceWeight(
	ctx context.Context,
	req *pb.UpdateInstanceWeightRequest,
	rsp *pb.UpdateInstanceWeightResponse,
) error {
	result, err := h.svc.UpdateInstanceWeight(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// DrainInstance drains a plugin instance.
func (h *Handler) DrainInstance(
	ctx context.Context,
	req *pb.DrainInstanceRequest,
	rsp *pb.DrainInstanceResponse,
) error {
	result, err := h.svc.DrainInstance(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// Heartbeat records instance heartbeat information.
func (h *Handler) Heartbeat(
	ctx context.Context,
	req *pb.HeartbeatRequest,
	rsp *pb.HeartbeatResponse,
) error {
	result, err := h.svc.Heartbeat(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// CheckHealth checks plugin health.
func (h *Handler) CheckHealth(
	ctx context.Context,
	req *pb.CheckHealthRequest,
	rsp *pb.CheckHealthResponse,
) error {
	result, err := h.svc.CheckHealth(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// BatchCheckHealth checks health for multiple plugins.
func (h *Handler) BatchCheckHealth(
	ctx context.Context,
	req *pb.BatchCheckHealthRequest,
	rsp *pb.BatchCheckHealthResponse,
) error {
	result, err := h.svc.BatchCheckHealth(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ExecuteAction executes a standard plugin action.
func (h *Handler) ExecuteAction(
	ctx context.Context,
	req *pb.ExecuteActionRequest,
	rsp *pb.ExecuteActionResponse,
) error {
	result, err := h.svc.ExecuteAction(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ExecuteCustomAction executes a custom plugin action.
func (h *Handler) ExecuteCustomAction(
	ctx context.Context,
	req *pb.ExecuteCustomActionRequest,
	rsp *pb.ExecuteCustomActionResponse,
) error {
	result, err := h.svc.ExecuteCustomAction(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// BatchExecuteAction executes actions in batch.
func (h *Handler) BatchExecuteAction(
	ctx context.Context,
	req *pb.BatchExecuteActionRequest,
	rsp *pb.BatchExecuteActionResponse,
) error {
	result, err := h.svc.BatchExecuteAction(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetPluginCapabilities gets plugin capabilities.
func (h *Handler) GetPluginCapabilities(
	ctx context.Context,
	req *pb.GetPluginCapabilitiesRequest,
	rsp *pb.GetPluginCapabilitiesResponse,
) error {
	result, err := h.svc.GetPluginCapabilities(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// FindPluginsForComponent finds plugins for a component.
func (h *Handler) FindPluginsForComponent(
	ctx context.Context,
	req *pb.FindPluginsForComponentRequest,
	rsp *pb.FindPluginsForComponentResponse,
) error {
	result, err := h.svc.FindPluginsForComponent(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// ListCallLogs lists plugin call logs.
func (h *Handler) ListCallLogs(
	ctx context.Context,
	req *pb.ListCallLogsRequest,
	rsp *pb.ListCallLogsResponse,
) error {
	result, err := h.svc.ListCallLogs(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}

// GetCallStatistics gets plugin call statistics.
func (h *Handler) GetCallStatistics(
	ctx context.Context,
	req *pb.GetCallStatisticsRequest,
	rsp *pb.GetCallStatisticsResponse,
) error {
	result, err := h.svc.GetCallStatistics(ctx, req)
	if err != nil {
		return err
	}
	*rsp = *result //nolint:govet // safe: no concurrent access in handler
	return nil
}
