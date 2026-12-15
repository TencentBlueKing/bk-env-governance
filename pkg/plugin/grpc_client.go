// Package plugin provides plugin service client interfaces and implementations.
package plugin

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/pkg/resolver"
)

// GRPCClient 是 Plugin Client 的 gRPC 实现。
// 通过 gRPC 调用 plugin-server 的 PluginManagerService 服务，从 etcd 注册中心解析服务地址。
type GRPCClient struct {
	conn    *grpc.ClientConn
	client  pb.PluginManagerServiceClient
	logger  *zap.Logger
	timeout time.Duration

	mu     sync.RWMutex
	closed bool
}

// GRPCClientConfig gRPC 客户端配置
type GRPCClientConfig struct {
	// Target 使用 etcd 注册中心时的目标地址，
	// 由 resolver.BuildTarget(serviceName) 得到，例如 "registry:///bk-env-governance.plugin"。
	// 调用方需先调用 resolver.RegisterBuilder(reg, logger) 注册 resolver。
	Target string
	// Timeout 默认请求超时时间
	Timeout time.Duration
}

// DefaultGRPCClientConfig 返回默认配置（使用默认服务名）
func DefaultGRPCClientConfig() *GRPCClientConfig {
	return &GRPCClientConfig{
		Target:  resolver.BuildTarget("bk-env-governance.plugin"),
		Timeout: 30 * time.Second,
	}
}

// NewGRPCClient 创建新的 gRPC 客户端，从 etcd 注册中心发现 plugin-server。
func NewGRPCClient(config *GRPCClientConfig, logger *zap.Logger) (*GRPCClient, error) {
	if config == nil {
		config = DefaultGRPCClientConfig()
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	if config.Target == "" {
		config.Target = resolver.BuildTarget("bk-env-governance.plugin")
	}

	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultServiceConfig(`{"loadBalancingPolicy":"round_robin"}`),
	}
	conn, err := grpc.NewClient(config.Target, opts...)
	if err != nil {
		return nil, fmt.Errorf("创建 plugin-server 连接失败: %w", err)
	}

	return &GRPCClient{
		conn:    conn,
		client:  pb.NewPluginManagerServiceClient(conn),
		logger:  logger,
		timeout: config.Timeout,
	}, nil
}

// NewGRPCClientFromConn 复用已建立的 plugin-server 连接创建客户端；连接生命周期由调用方管理。
func NewGRPCClientFromConn(conn *grpc.ClientConn, timeout time.Duration, logger *zap.Logger) *GRPCClient {
	if logger == nil {
		logger = zap.NewNop()
	}
	if timeout <= 0 {
		timeout = DefaultGRPCClientConfig().Timeout
	}
	return &GRPCClient{
		client:  pb.NewPluginManagerServiceClient(conn),
		logger:  logger,
		timeout: timeout,
	}
}

// ExecuteComponent 执行组件操作（创建、更新、删除等）
func (c *GRPCClient) ExecuteComponent(
	ctx context.Context,
	req *ExecuteComponentRequest,
) (*ExecuteComponentResponse, error) {
	c.mu.RLock()
	if c.closed {
		c.mu.RUnlock()
		return nil, fmt.Errorf("client 已关闭")
	}
	c.mu.RUnlock()

	// 设置超时
	timeout := c.timeout
	if req.Timeout > 0 {
		timeout = time.Duration(req.Timeout) * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 转换为 proto 请求
	pbReq := req.ToProtoExecuteActionRequest()

	c.logger.Debug("调用 plugin-server ExecuteAction",
		zap.String("plugin_service", req.PluginService),
		zap.String("action", req.Action),
		zap.String("component_id", req.ComponentID),
	)

	// 执行 gRPC 调用
	pbResp, err := c.client.ExecuteAction(ctx, pbReq)
	if err != nil {
		c.logger.Error("ExecuteAction 调用失败",
			zap.String("plugin_service", req.PluginService),
			zap.String("action", req.Action),
			zap.Error(err),
		)
		return nil, fmt.Errorf("ExecuteAction 调用失败: %w", err)
	}

	// 转换响应
	return FromProtoExecuteActionResponse(pbResp), nil
}

// Close 关闭客户端连接
func (c *GRPCClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil
	}
	c.closed = true

	if c.conn != nil {
		return c.conn.Close()
	}
	return nil
}

// ===============================
// 高级 API：组件生命周期管理
// ===============================

// ComponentLifecycleManager 组件生命周期管理器
// 封装常用的组件生命周期操作
type ComponentLifecycleManager struct {
	client Client
	logger *zap.Logger
}

// NewComponentLifecycleManager 创建组件生命周期管理器
func NewComponentLifecycleManager(client Client, logger *zap.Logger) *ComponentLifecycleManager {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &ComponentLifecycleManager{
		client: client,
		logger: logger,
	}
}

// CreateComponent 创建组件
func (m *ComponentLifecycleManager) CreateComponent(
	ctx context.Context,
	req *CreateComponentInput,
) (*ComponentOutput, error) {
	execReq := &ExecuteComponentRequest{
		Action:        "create",
		PluginService: req.PluginService,
		ComponentID:   req.ComponentID,
		ComponentType: req.ComponentType,
		Config:        req.Config,
		Credentials:   req.Credentials,
		Context:       req.Context,
		TaskID:        req.TaskID,
		Timeout:       req.Timeout,
	}

	resp, err := m.client.ExecuteComponent(ctx, execReq)
	if err != nil {
		return nil, err
	}

	return &ComponentOutput{
		Success:      resp.Success,
		Output:       resp.Output,
		ErrorCode:    resp.ErrorCode,
		ErrorMessage: resp.ErrorMessage,
		DurationMS:   resp.DurationMS,
	}, nil
}

// UpdateComponent 更新组件
func (m *ComponentLifecycleManager) UpdateComponent(
	ctx context.Context,
	req *UpdateComponentInput,
) (*ComponentOutput, error) {
	execReq := &ExecuteComponentRequest{
		Action:        "update",
		PluginService: req.PluginService,
		ComponentID:   req.ComponentID,
		ComponentType: req.ComponentType,
		Config:        req.Config,
		Credentials:   req.Credentials,
		Context:       req.Context,
		TaskID:        req.TaskID,
		Timeout:       req.Timeout,
	}

	resp, err := m.client.ExecuteComponent(ctx, execReq)
	if err != nil {
		return nil, err
	}

	return &ComponentOutput{
		Success:      resp.Success,
		Output:       resp.Output,
		ErrorCode:    resp.ErrorCode,
		ErrorMessage: resp.ErrorMessage,
		DurationMS:   resp.DurationMS,
	}, nil
}

// DeleteComponent 删除组件
func (m *ComponentLifecycleManager) DeleteComponent(
	ctx context.Context,
	req *DeleteComponentInput,
) (*ComponentOutput, error) {
	execReq := &ExecuteComponentRequest{
		Action:        "delete",
		PluginService: req.PluginService,
		ComponentID:   req.ComponentID,
		ComponentType: req.ComponentType,
		Config:        req.Config,
		Credentials:   req.Credentials,
		Context:       req.Context,
		TaskID:        req.TaskID,
		Timeout:       req.Timeout,
	}

	resp, err := m.client.ExecuteComponent(ctx, execReq)
	if err != nil {
		return nil, err
	}

	return &ComponentOutput{
		Success:      resp.Success,
		Output:       resp.Output,
		ErrorCode:    resp.ErrorCode,
		ErrorMessage: resp.ErrorMessage,
		DurationMS:   resp.DurationMS,
	}, nil
}

// HealthCheckComponent 健康检查组件
func (m *ComponentLifecycleManager) HealthCheckComponent(
	ctx context.Context,
	req *HealthCheckComponentInput,
) (*ComponentOutput, error) {
	execReq := &ExecuteComponentRequest{
		Action:        "health_check",
		PluginService: req.PluginService,
		ComponentID:   req.ComponentID,
		ComponentType: req.ComponentType,
		Config:        req.Config,
		Credentials:   req.Credentials,
		TaskID:        req.TaskID,
		Timeout:       req.Timeout,
	}

	resp, err := m.client.ExecuteComponent(ctx, execReq)
	if err != nil {
		return nil, err
	}

	return &ComponentOutput{
		Success:      resp.Success,
		Output:       resp.Output,
		ErrorCode:    resp.ErrorCode,
		ErrorMessage: resp.ErrorMessage,
		DurationMS:   resp.DurationMS,
	}, nil
}

// DeriveComponent 派生组件（创建隔离资源）
func (m *ComponentLifecycleManager) DeriveComponent(
	ctx context.Context,
	req *DeriveComponentInput,
) (*ComponentOutput, error) {
	execReq := &ExecuteComponentRequest{
		Action:        "derive",
		PluginService: req.PluginService,
		ComponentID:   req.ComponentID,
		ComponentType: req.ComponentType,
		Config:        req.Config,
		Credentials:   req.Credentials,
		Context:       req.Context,
		TaskID:        req.TaskID,
		Timeout:       req.Timeout,
	}

	resp, err := m.client.ExecuteComponent(ctx, execReq)
	if err != nil {
		return nil, err
	}

	return &ComponentOutput{
		Success:      resp.Success,
		Output:       resp.Output,
		ErrorCode:    resp.ErrorCode,
		ErrorMessage: resp.ErrorMessage,
		DurationMS:   resp.DurationMS,
	}, nil
}

// UnderiveComponent 取消派生（删除隔离资源）
func (m *ComponentLifecycleManager) UnderiveComponent(
	ctx context.Context,
	req *UnderiveComponentInput,
) (*ComponentOutput, error) {
	execReq := &ExecuteComponentRequest{
		Action:        "underive",
		PluginService: req.PluginService,
		ComponentID:   req.ComponentID,
		ComponentType: req.ComponentType,
		Config:        req.Config,
		Credentials:   req.Credentials,
		Context:       req.Context,
		TaskID:        req.TaskID,
		Timeout:       req.Timeout,
	}

	resp, err := m.client.ExecuteComponent(ctx, execReq)
	if err != nil {
		return nil, err
	}

	return &ComponentOutput{
		Success:      resp.Success,
		Output:       resp.Output,
		ErrorCode:    resp.ErrorCode,
		ErrorMessage: resp.ErrorMessage,
		DurationMS:   resp.DurationMS,
	}, nil
}

// ===============================
// 输入/输出类型定义
// ===============================

// CreateComponentInput 创建组件输入
type CreateComponentInput struct {
	PluginService string
	ComponentID   string
	ComponentType string
	Config        *structpb.Struct
	Credentials   *structpb.Struct
	Context       map[string]string
	TaskID        string
	Timeout       int32
}

// UpdateComponentInput 更新组件输入
type UpdateComponentInput struct {
	PluginService string
	ComponentID   string
	ComponentType string
	Config        *structpb.Struct
	Credentials   *structpb.Struct
	Context       map[string]string
	TaskID        string
	Timeout       int32
}

// DeleteComponentInput 删除组件输入
type DeleteComponentInput struct {
	PluginService string
	ComponentID   string
	ComponentType string
	Config        *structpb.Struct
	Credentials   *structpb.Struct
	Context       map[string]string
	TaskID        string
	Timeout       int32
	Force         bool
}

// HealthCheckComponentInput 健康检查组件输入
type HealthCheckComponentInput struct {
	PluginService string
	ComponentID   string
	ComponentType string
	Config        *structpb.Struct
	Credentials   *structpb.Struct
	TaskID        string
	Timeout       int32
}

// DeriveComponentInput 派生组件输入
type DeriveComponentInput struct {
	PluginService    string
	ComponentID      string
	ComponentType    string
	Config           *structpb.Struct
	DerivationConfig *structpb.Struct
	Credentials      *structpb.Struct
	Context          map[string]string
	TaskID           string
	Timeout          int32
}

// UnderiveComponentInput 取消派生输入
type UnderiveComponentInput struct {
	PluginService    string
	ComponentID      string
	ComponentType    string
	Config           *structpb.Struct
	DerivationConfig *structpb.Struct
	Credentials      *structpb.Struct
	Context          map[string]string
	TaskID           string
	Timeout          int32
}

// ComponentOutput 组件操作输出
type ComponentOutput struct {
	Success      bool
	Output       *structpb.Struct
	ErrorCode    string
	ErrorMessage string
	DurationMS   int32
}
