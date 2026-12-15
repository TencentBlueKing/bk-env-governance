// Package plugin provides package functionality.
package plugin

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// PluginProxy 定义插件调用代理接口
type PluginProxy interface {
	// Call 调用插件执行操作
	Call(ctx context.Context, instance *model.PluginInstance, req *ProxyRequest) (*ProxyResponse, error)
	// Close 关闭代理
	Close() error
}

// ProxyRequest 代理请求
type ProxyRequest struct {
	Action        string                 // 操作类型
	ComponentID   string                 // 组件 ID
	ComponentType string                 // 组件类型
	Input         map[string]interface{} // 输入参数
	Credentials   map[string]string      // 凭证信息（透传）
	Context       map[string]string      // 执行上下文（如 created_by 等元数据）
	Timeout       time.Duration          // 超时时间
	RequestID     string                 // 请求 ID（用于追踪）
	InstanceType  string                 // 实例类型（managed/imported/derived）
}

// ProxyResponse 代理响应
type ProxyResponse struct {
	Success   bool                   // 是否成功
	Output    map[string]interface{} // 输出结果
	ErrorCode string                 // 错误码
	ErrorMsg  string                 // 错误消息
	Duration  time.Duration          // 执行耗时
	// 组件状态字段（从 Custom Plugin 透传）
	ComponentReady   bool   // 组件是否就绪
	ComponentPhase   string // 组件原生状态
	ComponentMessage string // 组件状态描述
}

// ProxyConfig 代理配置
type ProxyConfig struct {
	// DefaultTimeout 默认超时时间
	DefaultTimeout time.Duration
	// MaxRetries 最大重试次数
	MaxRetries int
	// RetryBackoff 重试间隔
	RetryBackoff time.Duration
	// DialTimeout 连接超时
	DialTimeout time.Duration
}

// DefaultProxyConfig 返回默认代理配置
func DefaultProxyConfig() *ProxyConfig {
	return &ProxyConfig{
		DefaultTimeout: DefaultTimeoutDuration,
		MaxRetries:     DefaultRetryCount,
		RetryBackoff:   DefaultRetryBackoff,
		DialTimeout:    5 * time.Second,
	}
}

// pluginProxy gRPC 插件代理实现
type pluginProxy struct {
	config *ProxyConfig
	logger *zap.Logger

	// 连接池（简单实现，实际生产可考虑使用连接池库）
	// connPool sync.Map // map[string]*grpc.ClientConn
}

// NewPluginProxy 创建插件代理
func NewPluginProxy(config *ProxyConfig, logger *zap.Logger) PluginProxy {
	if config == nil {
		config = DefaultProxyConfig()
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &pluginProxy{
		config: config,
		logger: logger,
	}
}

// Call 调用插件执行操作
func (p *pluginProxy) Call(
	ctx context.Context,
	instance *model.PluginInstance,
	req *ProxyRequest,
) (*ProxyResponse, error) {
	startTime := time.Now()

	// 参数校验
	if instance == nil {
		return nil, fmt.Errorf("instance cannot be nil")
	}
	if req == nil {
		return nil, fmt.Errorf("request cannot be nil")
	}

	// 确定超时时间
	timeout := req.Timeout
	if timeout <= 0 {
		timeout = p.config.DefaultTimeout
	}

	// 带重试的调用
	var lastErr error
	for attempt := 0; attempt <= p.config.MaxRetries; attempt++ {
		if attempt > 0 {
			// 重试前等待
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(p.config.RetryBackoff * time.Duration(attempt)):
			}
			p.logger.Info("重试插件调用",
				zap.String("endpoint", instance.Endpoint),
				zap.String("action", req.Action),
				zap.Int("attempt", attempt+1),
			)
		}

		resp, err := p.callOnce(ctx, instance, req, timeout)
		if err == nil {
			resp.Duration = time.Since(startTime)
			return resp, nil
		}

		lastErr = err

		// 判断是否可重试
		if !isRetryableError(err) {
			break
		}
	}

	return &ProxyResponse{
		Success:   false,
		ErrorMsg:  lastErr.Error(),
		Duration:  time.Since(startTime),
		ErrorCode: ErrCodeInternalError,
	}, lastErr
}

// callOnce 执行单次调用
func (p *pluginProxy) callOnce(
	ctx context.Context,
	instance *model.PluginInstance,
	req *ProxyRequest,
	timeout time.Duration,
) (*ProxyResponse, error) {
	// 创建带超时的上下文
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 建立连接
	conn, err := p.dial(ctx, instance.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("连接插件失败: %w", err)
	}
	defer conn.Close()

	// 创建客户端
	client := pb.NewComponentPluginServiceClient(conn)

	// 构建输入参数，补齐平台内部约定的组件元数据字段。
	inputMap := buildInputMap(req)
	inputParams, err := structpb.NewStruct(inputMap)
	if err != nil {
		return nil, fmt.Errorf("构建输入参数失败: %w", err)
	}

	// 构建凭证参数
	credMap := make(map[string]interface{})
	for k, v := range req.Credentials {
		credMap[k] = v
	}
	credentials, err := structpb.NewStruct(credMap)
	if err != nil {
		return nil, fmt.Errorf("构建凭证参数失败: %w", err)
	}

	// 构建请求（使用 ActionRequest）
	grpcReq := &pb.ActionRequest{
		ActionName:    req.Action,
		ComponentId:   req.ComponentID,
		ComponentType: req.ComponentType,
		InputParams:   inputParams,
		Credentials:   credentials,
		Context:       req.Context,
		InstanceType:  req.InstanceType,
	}

	// 执行调用
	grpcResp, err := client.ExecuteAction(ctx, grpcReq)
	if err != nil {
		return nil, fmt.Errorf("调用插件失败: %w", err)
	}

	// 解析响应
	output := make(map[string]interface{})
	if grpcResp.Output != nil {
		output = grpcResp.Output.AsMap()
	}

	return &ProxyResponse{
		Success:          grpcResp.Success,
		Output:           output,
		ErrorCode:        grpcResp.ErrorCode,
		ErrorMsg:         grpcResp.ErrorMessage,
		ComponentReady:   grpcResp.ComponentReady,
		ComponentPhase:   grpcResp.ComponentPhase,
		ComponentMessage: grpcResp.ComponentMessage,
	}, nil
}

func buildInputMap(req *ProxyRequest) map[string]interface{} {
	inputMap := make(map[string]interface{}, len(req.Input)+2)
	for k, v := range req.Input {
		inputMap[k] = v
	}
	if req.ComponentType != "" {
		if v, has := inputMap["component_type"]; !has || v == "" {
			inputMap["component_type"] = req.ComponentType
		}
	}
	if req.ComponentID != "" {
		if v, has := inputMap["component_id"]; !has || v == "" {
			inputMap["component_id"] = req.ComponentID
		}
	}
	return inputMap
}

// dial 建立 gRPC 连接
func (p *pluginProxy) dial(ctx context.Context, endpoint string) (*grpc.ClientConn, error) {
	dialCtx, cancel := context.WithTimeout(ctx, p.config.DialTimeout)
	defer cancel()

	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(), //nolint:staticcheck
	}

	conn, err := grpc.DialContext( //nolint:staticcheck // grpc.NewClient migration tracked separately
		dialCtx,
		endpoint,
		opts...,
	)
	if err != nil {
		return nil, err
	}

	return conn, nil
}

// Close 关闭代理
func (p *pluginProxy) Close() error {
	// 清理连接池等资源
	return nil
}

// isRetryableError 判断错误是否可重试
func isRetryableError(err error) bool {
	if err == nil {
		return false
	}

	// 检查上下文取消
	if err == context.Canceled || err == context.DeadlineExceeded {
		return false
	}

	// 检查 gRPC 状态码
	st, ok := status.FromError(err)
	if !ok {
		return true // 非 gRPC 错误默认可重试
	}

	switch st.Code() {
	case codes.Unavailable, // 服务不可用
		codes.DeadlineExceeded,  // 超时
		codes.Aborted,           // 事务中止
		codes.Internal,          // 内部错误
		codes.ResourceExhausted: // 资源耗尽
		return true
	default:
		return false
	}
}

// ===============================
// 带熔断和负载均衡的高级代理
// ===============================

// AdvancedProxy 高级代理，集成负载均衡和熔断
type AdvancedProxy struct {
	proxy        PluginProxy
	loadBalancer LoadBalancer
	circuitMgr   *CircuitBreakerManager
	logger       *zap.Logger
}

// NewAdvancedProxy 创建高级代理
func NewAdvancedProxy(
	proxy PluginProxy,
	loadBalancer LoadBalancer,
	circuitMgr *CircuitBreakerManager,
	logger *zap.Logger,
) *AdvancedProxy {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &AdvancedProxy{
		proxy:        proxy,
		loadBalancer: loadBalancer,
		circuitMgr:   circuitMgr,
		logger:       logger,
	}
}

// Execute 执行插件调用（带负载均衡和熔断）
func (ap *AdvancedProxy) Execute(
	ctx context.Context,
	pluginName string,
	instances []*model.PluginInstance,
	req *ProxyRequest,
) (*ProxyResponse, *model.PluginInstance, error) {
	// 检查熔断状态
	if ap.circuitMgr != nil && !ap.circuitMgr.Allow(pluginName) {
		return nil, nil, NewCircuitOpenError(pluginName)
	}

	// 过滤健康实例
	healthyInstances := filterHealthyInstances(instances)
	if len(healthyInstances) == 0 {
		return nil, nil, NewNoHealthyInstanceError(pluginName)
	}

	// 负载均衡选择实例
	var selected *model.PluginInstance
	if ap.loadBalancer != nil {
		selected = ap.loadBalancer.Select(healthyInstances, req.ComponentID)
	} else {
		selected = healthyInstances[0]
	}

	if selected == nil {
		return nil, nil, NewNoHealthyInstanceError(pluginName)
	}

	ap.logger.Debug("选择实例",
		zap.String("plugin", pluginName),
		zap.String("endpoint", selected.Endpoint),
		zap.String("action", req.Action),
	)

	// 执行调用
	resp, err := ap.proxy.Call(ctx, selected, req)

	// 记录熔断状态
	// 仅传输层错误计入熔断，业务级失败（success=false）不计入
	if ap.circuitMgr != nil {
		if err != nil {
			ap.circuitMgr.RecordFailure(pluginName)
		} else {
			ap.circuitMgr.RecordSuccess(pluginName)
		}
	}

	return resp, selected, err
}

// filterHealthyInstances 过滤健康实例
func filterHealthyInstances(instances []*model.PluginInstance) []*model.PluginInstance {
	var healthy []*model.PluginInstance
	for _, inst := range instances {
		if inst.Status == InstanceStatusActive && inst.Health.Status == HealthStatusHealthy {
			healthy = append(healthy, inst)
		}
	}
	return healthy
}
