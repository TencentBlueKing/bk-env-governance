// Package plugin provides package functionality.
package plugin

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	pluginstore "github.com/Tencent/bk-env-governance/pkg/store/plugin"
)

// HealthChecker 定义健康检查器接口
type HealthChecker interface {
	// HandleHeartbeat 处理心跳上报
	HandleHeartbeat(ctx context.Context, instanceID string) error
	// CheckInstance 主动检查单个实例健康状态
	CheckInstance(ctx context.Context, instance *model.PluginInstance) (bool, error)
	// RunPeriodicCheck 运行定时健康检查
	RunPeriodicCheck(ctx context.Context) error
	// Stop 停止健康检查
	Stop()
}

// HealthCheckerConfig 健康检查配置
type HealthCheckerConfig struct {
	// CheckInterval 检查间隔
	CheckInterval time.Duration
	// HeartbeatTimeout 心跳超时时间
	HeartbeatTimeout time.Duration
	// FailureThreshold 失败阈值
	FailureThreshold int
	// PingTimeout Ping 超时时间
	PingTimeout time.Duration
	// ConcurrentChecks 并发检查数
	ConcurrentChecks int
}

// DefaultHealthCheckerConfig 返回默认健康检查配置
func DefaultHealthCheckerConfig() *HealthCheckerConfig {
	return &HealthCheckerConfig{
		CheckInterval:    DefaultHealthCheckIntervalDuration,
		HeartbeatTimeout: DefaultHeartbeatTimeoutDuration,
		FailureThreshold: DefaultHealthFailureThreshold,
		PingTimeout:      5 * time.Second,
		ConcurrentChecks: 10,
	}
}

// healthChecker 健康检查器实现
type healthChecker struct {
	config        *HealthCheckerConfig
	pluginStore   pluginstore.PluginStore
	instanceStore pluginstore.PluginInstanceStore
	logger        *zap.Logger

	stopCh chan struct{}
	wg     sync.WaitGroup
}

// NewHealthChecker 创建健康检查器
func NewHealthChecker(
	config *HealthCheckerConfig,
	pluginStore pluginstore.PluginStore,
	instanceStore pluginstore.PluginInstanceStore,
	logger *zap.Logger,
) HealthChecker {
	if config == nil {
		config = DefaultHealthCheckerConfig()
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &healthChecker{
		config:        config,
		pluginStore:   pluginStore,
		instanceStore: instanceStore,
		logger:        logger,
		stopCh:        make(chan struct{}),
	}
}

// HandleHeartbeat 处理心跳上报
func (h *healthChecker) HandleHeartbeat(ctx context.Context, instanceID string) error {
	// 获取实例
	instance, err := h.instanceStore.GetByInstanceID(ctx, instanceID)
	if err != nil {
		return err
	}
	if instance == nil {
		return ErrInstanceNotFound(instanceID)
	}

	// 更新心跳时间
	if err := h.instanceStore.UpdateHeartbeat(ctx, instance.ID); err != nil {
		return err
	}

	// 重置失败计数
	if err := h.instanceStore.ResetHealthFailure(ctx, instance.ID); err != nil {
		h.logger.Warn("重置健康失败计数失败", zap.Uint64("instance_id", instance.ID), zap.Error(err))
	}

	// 如果之前不健康，恢复为健康
	if instance.Health.Status != HealthStatusHealthy {
		if err := h.instanceStore.UpdateHealthStatus(ctx, instance.ID, HealthStatusHealthy); err != nil {
			h.logger.Warn("更新健康状态失败", zap.Uint64("instance_id", instance.ID), zap.Error(err))
		}
	}

	h.logger.Debug("处理心跳成功", zap.String("instance_id", instanceID))
	return nil
}

// CheckInstance 主动检查单个实例健康状态
func (h *healthChecker) CheckInstance(ctx context.Context, instance *model.PluginInstance) (bool, error) {
	// 创建带超时的上下文
	ctx, cancel := context.WithTimeout(ctx, h.config.PingTimeout)
	defer cancel()

	// 建立连接
	conn, err := grpc.DialContext( //nolint:staticcheck // grpc.NewClient migration tracked separately
		ctx,
		instance.Endpoint,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(), //nolint:staticcheck
	)
	if err != nil {
		h.logger.Debug("连接实例失败",
			zap.String("instance_id", instance.InstanceID),
			zap.String("endpoint", instance.Endpoint),
			zap.Error(err),
		)
		return false, nil // 连接失败视为不健康，但不是错误
	}
	defer conn.Close()

	// 调用 Ping
	client := pb.NewComponentPluginServiceClient(conn)
	_, err = client.Ping(ctx, &emptypb.Empty{})
	if err != nil {
		h.logger.Debug("Ping 实例失败",
			zap.String("instance_id", instance.InstanceID),
			zap.Error(err),
		)
		return false, nil
	}

	return true, nil
}

// RunPeriodicCheck 运行定时健康检查
func (h *healthChecker) RunPeriodicCheck(ctx context.Context) error {
	ticker := time.NewTicker(h.config.CheckInterval)
	defer ticker.Stop()

	h.logger.Info("健康检查定时任务已启动",
		zap.Duration("interval", h.config.CheckInterval),
	)

	for {
		select {
		case <-ctx.Done():
			h.logger.Info("健康检查定时任务停止（上下文取消）")
			return ctx.Err()
		case <-h.stopCh:
			h.logger.Info("健康检查定时任务停止")
			return nil
		case <-ticker.C:
			h.runCheck(ctx)
		}
	}
}

// Stop 停止健康检查
func (h *healthChecker) Stop() {
	close(h.stopCh)
	h.wg.Wait()
}

// runCheck 执行一次健康检查
func (h *healthChecker) runCheck(ctx context.Context) {
	// 获取所有活跃插件
	plugins, _, err := h.pluginStore.ListActive(ctx, nil)
	if err != nil {
		h.logger.Error("获取活跃插件列表失败", zap.Error(err))
		return
	}

	for _, plugin := range plugins {
		// 获取插件的所有活跃实例
		instances, err := h.instanceStore.ListActive(ctx, plugin.ID)
		if err != nil {
			h.logger.Error("获取活跃实例列表失败",
				zap.String("plugin", plugin.Name),
				zap.Error(err),
			)
			continue
		}

		// 使用信号量控制并发
		sem := make(chan struct{}, h.config.ConcurrentChecks)
		var wg sync.WaitGroup

		for _, inst := range instances {
			inst := inst // 捕获循环变量
			wg.Add(1)

			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				h.checkAndUpdateInstance(ctx, plugin, inst)
			}()
		}

		wg.Wait()
	}
}

// checkAndUpdateInstance 检查并更新单个实例状态
func (h *healthChecker) checkAndUpdateInstance(
	ctx context.Context,
	plugin *model.Plugin,
	instance *model.PluginInstance,
) {
	// 检查心跳超时
	if instance.Health.LastHeartbeatAt != nil {
		if time.Since(*instance.Health.LastHeartbeatAt) > h.config.HeartbeatTimeout {
			h.markUnhealthy(ctx, instance, "心跳超时")
			return
		}
	}

	// 主动 Ping 检查
	healthy, err := h.CheckInstance(ctx, instance)
	if err != nil {
		h.logger.Error("检查实例健康状态出错",
			zap.String("instance_id", instance.InstanceID),
			zap.Error(err),
		)
		return
	}

	if healthy {
		// 健康，重置失败计数
		if err := h.instanceStore.ResetHealthFailure(ctx, instance.ID); err != nil {
			h.logger.Warn("重置健康失败计数失败", zap.Error(err))
		}
		if instance.Health.Status != HealthStatusHealthy {
			if err := h.instanceStore.UpdateHealthStatus(ctx, instance.ID, HealthStatusHealthy); err != nil {
				h.logger.Warn("更新健康状态失败", zap.Error(err))
			} else {
				h.logger.Info("实例恢复健康",
					zap.String("plugin", plugin.Name),
					zap.String("instance_id", instance.InstanceID),
				)
			}
		}
	} else {
		// 不健康，增加失败计数
		if err := h.instanceStore.IncrementHealthFailure(ctx, instance.ID); err != nil {
			h.logger.Warn("增加健康失败计数失败", zap.Error(err))
		}

		// 检查是否超过阈值
		updatedInstance, err := h.instanceStore.Get(ctx, instance.ID)
		if err != nil {
			h.logger.Warn("获取实例失败", zap.Error(err))
			return
		}
		if updatedInstance != nil && updatedInstance.Health.FailureCount >= h.config.FailureThreshold {
			h.markUnhealthy(ctx, instance, "连续 Ping 失败")
		}
	}
}

// markUnhealthy 标记实例为不健康
func (h *healthChecker) markUnhealthy(ctx context.Context, instance *model.PluginInstance, reason string) {
	if instance.Health.Status == HealthStatusUnhealthy {
		return // 已经是不健康状态
	}

	if err := h.instanceStore.UpdateHealthStatus(ctx, instance.ID, HealthStatusUnhealthy); err != nil {
		h.logger.Error("标记实例为不健康失败",
			zap.String("instance_id", instance.InstanceID),
			zap.Error(err),
		)
		return
	}

	h.logger.Warn("实例标记为不健康",
		zap.String("instance_id", instance.InstanceID),
		zap.String("endpoint", instance.Endpoint),
		zap.String("reason", reason),
	)
}
