// Package plugin provides package functionality.
package plugin

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"google.golang.org/grpc"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type captureComponentPluginServer struct {
	pb.UnimplementedComponentPluginServiceServer

	mu      sync.Mutex
	lastReq *pb.ActionRequest
}

func (s *captureComponentPluginServer) ExecuteAction(
	_ context.Context,
	req *pb.ActionRequest,
) (*pb.ActionResponse, error) {
	s.mu.Lock()
	s.lastReq = req
	s.mu.Unlock()

	return &pb.ActionResponse{Success: true}, nil
}

func (s *captureComponentPluginServer) LastReq() *pb.ActionRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastReq
}

func startCaptureComponentPluginServer(t *testing.T) (string, *captureComponentPluginServer, func()) {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}

	server := grpc.NewServer()
	captureServer := &captureComponentPluginServer{}
	pb.RegisterComponentPluginServiceServer(server, captureServer)

	go func() {
		_ = server.Serve(listener)
	}()

	cleanup := func() {
		server.Stop()
		_ = listener.Close()
	}

	return listener.Addr().String(), captureServer, cleanup
}

func TestNewPluginProxy(t *testing.T) {
	logger := zap.NewNop()
	proxy := NewPluginProxy(nil, logger)

	assert.NotNil(t, proxy)
}

func TestProxyRequest_Defaults(t *testing.T) {
	req := &ProxyRequest{
		Action:      "create",
		ComponentID: "comp-001",
	}

	assert.Equal(t, "create", req.Action)
	assert.Equal(t, "comp-001", req.ComponentID)
	assert.Empty(t, req.Input)
	assert.Empty(t, req.Credentials)
}

func TestProxyResponse_Success(t *testing.T) {
	resp := &ProxyResponse{
		Success:  true,
		Output:   map[string]interface{}{"key": "value"},
		Duration: 100 * time.Millisecond,
	}

	assert.True(t, resp.Success)
	assert.NotEmpty(t, resp.Output)
	assert.Equal(t, 100*time.Millisecond, resp.Duration)
}

func TestProxyResponse_Error(t *testing.T) {
	resp := &ProxyResponse{
		Success:   false,
		ErrorCode: "PLG-INT-001",
		ErrorMsg:  "Internal error",
	}

	assert.False(t, resp.Success)
	assert.Equal(t, "PLG-INT-001", resp.ErrorCode)
	assert.Equal(t, "Internal error", resp.ErrorMsg)
}

func TestPluginProxy_Call_InjectsComponentMetadataIntoInputParams(t *testing.T) {
	endpoint, captureServer, cleanup := startCaptureComponentPluginServer(t)
	defer cleanup()

	proxy := NewPluginProxy(&ProxyConfig{
		DefaultTimeout: time.Second,
		MaxRetries:     0,
		DialTimeout:    time.Second,
	}, zap.NewNop())

	instance := &model.PluginInstance{
		InstanceID: "inst-001",
		Endpoint:   endpoint,
	}

	req := &ProxyRequest{
		Action:        "get",
		ComponentID:   "comp-001",
		ComponentType: "mysql",
		Input: map[string]interface{}{
			"foo": "bar",
		},
		Timeout: time.Second,
	}

	resp, err := proxy.Call(context.Background(), instance, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Success)

	gotReq := captureServer.LastReq()
	if assert.NotNil(t, gotReq) && assert.NotNil(t, gotReq.InputParams) {
		inputMap := gotReq.InputParams.AsMap()
		assert.Equal(t, "bar", inputMap["foo"])
		assert.Equal(t, "mysql", inputMap["component_type"])
		assert.Equal(t, "comp-001", inputMap["component_id"])
	}
}

func TestPluginProxy_Call_DoesNotOverrideExplicitComponentMetadata(t *testing.T) {
	endpoint, captureServer, cleanup := startCaptureComponentPluginServer(t)
	defer cleanup()

	proxy := NewPluginProxy(&ProxyConfig{
		DefaultTimeout: time.Second,
		MaxRetries:     0,
		DialTimeout:    time.Second,
	}, zap.NewNop())

	instance := &model.PluginInstance{
		InstanceID: "inst-001",
		Endpoint:   endpoint,
	}

	req := &ProxyRequest{
		Action:        "get",
		ComponentID:   "comp-req",
		ComponentType: "mysql-req",
		Input: map[string]interface{}{
			"component_id":   "comp-input",
			"component_type": "mysql-input",
		},
		Timeout: time.Second,
	}

	resp, err := proxy.Call(context.Background(), instance, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Success)

	gotReq := captureServer.LastReq()
	if assert.NotNil(t, gotReq) && assert.NotNil(t, gotReq.InputParams) {
		inputMap := gotReq.InputParams.AsMap()
		assert.Equal(t, "comp-input", inputMap["component_id"])
		assert.Equal(t, "mysql-input", inputMap["component_type"])
	}
}

func TestPluginProxy_Call_OverridesEmptyComponentMetadata(t *testing.T) {
	endpoint, captureServer, cleanup := startCaptureComponentPluginServer(t)
	defer cleanup()

	proxy := NewPluginProxy(&ProxyConfig{
		DefaultTimeout: time.Second,
		MaxRetries:     0,
		DialTimeout:    time.Second,
	}, zap.NewNop())

	instance := &model.PluginInstance{
		InstanceID: "inst-001",
		Endpoint:   endpoint,
	}

	// 模拟表单提交了空字符串（schema 中声明了字段但无初始值），proxy 应仍注入正确值
	req := &ProxyRequest{
		Action:        "create",
		ComponentID:   "comp-req",
		ComponentType: "mysql-req",
		Input: map[string]interface{}{
			"component_id":   "",
			"component_type": "",
		},
		Timeout: time.Second,
	}

	resp, err := proxy.Call(context.Background(), instance, req)
	assert.NoError(t, err)
	assert.NotNil(t, resp)
	assert.True(t, resp.Success)

	gotReq := captureServer.LastReq()
	if assert.NotNil(t, gotReq) && assert.NotNil(t, gotReq.InputParams) {
		inputMap := gotReq.InputParams.AsMap()
		assert.Equal(t, "comp-req", inputMap["component_id"])
		assert.Equal(t, "mysql-req", inputMap["component_type"])
	}
}

func TestPluginProxy_Call_InvalidEndpoint(t *testing.T) {
	logger := zap.NewNop()
	config := &ProxyConfig{
		DefaultTimeout: 100 * time.Millisecond,
		MaxRetries:     0,
		DialTimeout:    100 * time.Millisecond,
	}
	proxy := NewPluginProxy(config, logger)

	instance := &model.PluginInstance{
		InstanceID: "inst-001",
		Endpoint:   "invalid-endpoint", // 无效端点
	}

	req := &ProxyRequest{
		Action:    "create",
		Timeout:   100 * time.Millisecond,
		RequestID: "req-001",
	}

	ctx := context.Background()
	resp, err := proxy.Call(ctx, instance, req)

	// 连接失败应该返回错误
	assert.Error(t, err)
	assert.NotNil(t, resp) // 带错误的响应
	assert.False(t, resp.Success)
}

func TestPluginProxy_Call_ConnectionFailed(t *testing.T) {
	logger := zap.NewNop()
	config := &ProxyConfig{
		DefaultTimeout: 100 * time.Millisecond,
		MaxRetries:     0,
		DialTimeout:    100 * time.Millisecond,
	}
	proxy := NewPluginProxy(config, logger)

	instance := &model.PluginInstance{
		InstanceID: "inst-001",
		Endpoint:   "localhost:59997", // 不存在的端口
	}

	req := &ProxyRequest{
		Action:    "create",
		Timeout:   100 * time.Millisecond,
		RequestID: "req-002",
	}

	ctx := context.Background()
	resp, err := proxy.Call(ctx, instance, req)

	// 连接失败
	assert.Error(t, err)
	assert.NotNil(t, resp)
	assert.False(t, resp.Success)
}

func TestNewAdvancedProxy(t *testing.T) {
	logger := zap.NewNop()
	lb := NewLoadBalancer(LoadBalancerRandom)
	cb := NewCircuitBreakerManager(nil)
	proxy := NewPluginProxy(nil, logger)

	advProxy := NewAdvancedProxy(proxy, lb, cb, logger)

	assert.NotNil(t, advProxy)
}

func TestAdvancedProxy_Execute_CircuitOpen(t *testing.T) {
	logger := zap.NewNop()
	cb := NewCircuitBreakerManager(&CircuitBreakerConfig{
		FailureThreshold: 1,
		SuccessThreshold: 1,
		OpenTimeout:      1 * time.Hour, // 长时间保持 Open 状态
	})

	// 触发熔断
	cb.RecordFailure("test-plugin")

	proxy := NewPluginProxy(nil, logger)
	advProxy := NewAdvancedProxy(proxy, nil, cb, logger)

	instance := createTestInstanceModel(1, 1, "inst-001")
	instance.Status = InstanceStatusActive
	instance.Health.Status = HealthStatusHealthy
	instances := []*model.PluginInstance{instance}

	req := &ProxyRequest{
		Action: "create",
	}

	ctx := context.Background()
	resp, inst, err := advProxy.Execute(ctx, "test-plugin", instances, req)

	// 熔断应该返回错误
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Nil(t, inst)
}

func TestAdvancedProxy_Execute_NoInstances(t *testing.T) {
	logger := zap.NewNop()
	lb := NewLoadBalancer(LoadBalancerRandom)
	proxy := NewPluginProxy(nil, logger)
	advProxy := NewAdvancedProxy(proxy, lb, nil, logger)

	req := &ProxyRequest{
		Action: "create",
	}

	ctx := context.Background()
	resp, inst, err := advProxy.Execute(ctx, "test-plugin", []*model.PluginInstance{}, req)

	// 无实例应该返回错误
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Nil(t, inst)
}

func TestAdvancedProxy_Execute_NoHealthyInstances(t *testing.T) {
	logger := zap.NewNop()
	lb := NewLoadBalancer(LoadBalancerRandom)
	proxy := NewPluginProxy(nil, logger)
	advProxy := NewAdvancedProxy(proxy, lb, nil, logger)

	// 创建不健康的实例
	instance := createTestInstanceModel(1, 1, "inst-001")
	instance.Status = InstanceStatusActive
	instance.Health.Status = HealthStatusUnhealthy // 不健康
	instances := []*model.PluginInstance{instance}

	req := &ProxyRequest{
		Action: "create",
	}

	ctx := context.Background()
	resp, inst, err := advProxy.Execute(ctx, "test-plugin", instances, req)

	// 无健康实例应该返回错误
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Nil(t, inst)
}

func TestProxyConfig_Defaults(t *testing.T) {
	config := DefaultProxyConfig()

	assert.NotEqual(t, time.Duration(0), config.DefaultTimeout)
	assert.NotEqual(t, 0, config.MaxRetries)
}

func TestProxyConfig_WithValues(t *testing.T) {
	config := &ProxyConfig{
		DefaultTimeout: 30 * time.Second,
		MaxRetries:     3,
		RetryBackoff:   100 * time.Millisecond,
	}

	assert.Equal(t, 30*time.Second, config.DefaultTimeout)
	assert.Equal(t, 3, config.MaxRetries)
	assert.Equal(t, 100*time.Millisecond, config.RetryBackoff)
}

func TestPluginProxy_Close(t *testing.T) {
	logger := zap.NewNop()
	proxy := NewPluginProxy(nil, logger)

	err := proxy.Close()
	assert.NoError(t, err)
}

func TestIsRetryableError(t *testing.T) {
	// nil 错误不可重试
	assert.False(t, isRetryableError(nil))

	// context 取消不可重试
	assert.False(t, isRetryableError(context.Canceled))
	assert.False(t, isRetryableError(context.DeadlineExceeded))
}

func TestFilterHealthyInstances(t *testing.T) {
	instances := []*model.PluginInstance{
		{
			InstanceID: "inst-001",
			Status:     InstanceStatusActive,
			Health:     model.PluginInstanceHealth{Status: HealthStatusHealthy},
		},
		{
			InstanceID: "inst-002",
			Status:     InstanceStatusActive,
			Health:     model.PluginInstanceHealth{Status: HealthStatusUnhealthy},
		},
		{
			InstanceID: "inst-003",
			Status:     InstanceStatusDraining,
			Health:     model.PluginInstanceHealth{Status: HealthStatusHealthy},
		},
		{
			InstanceID: "inst-004",
			Status:     InstanceStatusActive,
			Health:     model.PluginInstanceHealth{Status: HealthStatusHealthy},
		},
	}

	healthy := filterHealthyInstances(instances)

	assert.Len(t, healthy, 2)
	assert.Equal(t, "inst-001", healthy[0].InstanceID)
	assert.Equal(t, "inst-004", healthy[1].InstanceID)
}

func TestPluginProxy_Call_NilInstance(t *testing.T) {
	logger := zap.NewNop()
	proxy := NewPluginProxy(nil, logger)

	req := &ProxyRequest{
		Action: "create",
	}

	ctx := context.Background()
	_, err := proxy.Call(ctx, nil, req)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "instance cannot be nil")
}

func TestPluginProxy_Call_NilRequest(t *testing.T) {
	logger := zap.NewNop()
	proxy := NewPluginProxy(nil, logger)

	instance := &model.PluginInstance{
		InstanceID: "inst-001",
		Endpoint:   "localhost:9999",
	}

	ctx := context.Background()
	_, err := proxy.Call(ctx, instance, nil)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "request cannot be nil")
}

func TestPluginProxy_Call_WithRetry(t *testing.T) {
	logger := zap.NewNop()
	config := &ProxyConfig{
		DefaultTimeout: 100 * time.Millisecond,
		MaxRetries:     2, // 启用重试
		RetryBackoff:   50 * time.Millisecond,
		DialTimeout:    50 * time.Millisecond,
	}
	proxy := NewPluginProxy(config, logger)

	instance := &model.PluginInstance{
		InstanceID: "inst-001",
		Endpoint:   "localhost:59998", // 不存在的端口
	}

	req := &ProxyRequest{
		Action:  "create",
		Timeout: 100 * time.Millisecond,
	}

	ctx := context.Background()
	resp, err := proxy.Call(ctx, instance, req)

	// 重试后仍然失败
	assert.Error(t, err)
	assert.NotNil(t, resp)
	assert.False(t, resp.Success)
}

func TestPluginProxy_Call_ContextCanceled(t *testing.T) {
	logger := zap.NewNop()
	config := &ProxyConfig{
		DefaultTimeout: 5 * time.Second,
		MaxRetries:     2,
		RetryBackoff:   100 * time.Millisecond,
		DialTimeout:    50 * time.Millisecond,
	}
	proxy := NewPluginProxy(config, logger)

	instance := &model.PluginInstance{
		InstanceID: "inst-001",
		Endpoint:   "localhost:59999",
	}

	req := &ProxyRequest{
		Action:  "create",
		Timeout: 5 * time.Second,
	}

	// 创建一个已取消的 context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	resp, err := proxy.Call(ctx, instance, req)

	// context 取消后应该返回错误
	assert.Error(t, err)
	// resp 可能为 nil 也可能不为 nil，取决于代码执行路径
	_ = resp
}

func TestAdvancedProxy_Execute_WithNilLoadBalancer(t *testing.T) {
	logger := zap.NewNop()
	proxy := NewPluginProxy(&ProxyConfig{
		DefaultTimeout: 100 * time.Millisecond,
		DialTimeout:    100 * time.Millisecond,
	}, logger)
	advProxy := NewAdvancedProxy(proxy, nil, nil, logger) // 无负载均衡器

	instance := createTestInstanceModel(1, 1, "inst-001")
	instance.Status = InstanceStatusActive
	instance.Health.Status = HealthStatusHealthy
	instances := []*model.PluginInstance{instance}

	req := &ProxyRequest{
		Action:  "create",
		Timeout: 100 * time.Millisecond,
	}

	ctx := context.Background()
	resp, inst, err := advProxy.Execute(ctx, "test-plugin", instances, req)

	// 应该选择第一个实例，调用会失败（无真实服务器）
	assert.Error(t, err)
	// 返回选择的实例
	assert.NotNil(t, inst)
	assert.Equal(t, "inst-001", inst.InstanceID)
	// resp 可能不为 nil（包含错误信息）
	_ = resp
}

func TestNewPluginProxy_WithNilLogger(t *testing.T) {
	proxy := NewPluginProxy(nil, nil) // nil logger
	assert.NotNil(t, proxy)
}

func TestNewAdvancedProxy_WithNilLogger(t *testing.T) {
	logger := zap.NewNop()
	proxy := NewPluginProxy(nil, logger)
	advProxy := NewAdvancedProxy(proxy, nil, nil, nil) // nil logger
	assert.NotNil(t, advProxy)
}
