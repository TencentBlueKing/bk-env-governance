// Package plugin provides package functionality.
package plugin

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestNewMockClient(t *testing.T) {
	// 测试场景：创建新的 Mock Client 应返回正确初始化的实例
	client := NewMockClient()

	assert.NotNil(t, client)
	assert.NotNil(t, client.ExecuteResponses)
	assert.False(t, client.SimulateLatency)
	assert.Equal(t, int32(100), client.LatencyMS)
}

func TestMockClient_ExecuteComponent_DefaultResponse(t *testing.T) {
	// 测试场景：未配置响应时应返回默认成功响应
	client := NewMockClient()
	ctx := context.Background()

	req := &ExecuteComponentRequest{
		PluginService: "mock-plugin",
		Action:        "create",
		ComponentID:   "comp-123",
		ComponentType: "mysql",
		TaskID:        "task-456",
	}

	resp, err := client.ExecuteComponent(ctx, req)

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.NotNil(t, resp.Output)
	assert.Equal(t, "mock-instance-1", resp.InstanceID)
	assert.Equal(t, "success", resp.Output.Fields["status"].GetStringValue())
	assert.Equal(t, "mock-mysql-host", resp.Output.Fields["host"].GetStringValue())
	assert.Equal(t, float64(3306), resp.Output.Fields["port"].GetNumberValue())
}

func TestMockClient_ExecuteComponent_PredefinedResponse(t *testing.T) {
	// 测试场景：配置响应后应返回预定义的响应
	client := NewMockClient()
	ctx := context.Background()

	customOutput, _ := structpb.NewStruct(map[string]any{
		"custom_field": "custom_value",
	})

	expectedResp := &ExecuteComponentResponse{
		Success:      true,
		Output:       customOutput,
		DurationMS:   200,
		InstanceID:   "custom-instance",
		ErrorCode:    "",
		ErrorMessage: "",
	}

	client.SetExecuteResponse("test-plugin", "create", "redis", expectedResp)

	req := &ExecuteComponentRequest{
		PluginService: "test-plugin",
		Action:        "create",
		ComponentType: "redis",
	}

	resp, err := client.ExecuteComponent(ctx, req)

	require.NoError(t, err)
	assert.Equal(t, expectedResp.Success, resp.Success)
	assert.Equal(t, expectedResp.InstanceID, resp.InstanceID)
	assert.Equal(t, expectedResp.DurationMS, resp.DurationMS)
	assert.Equal(t, "custom_value", resp.Output.Fields["custom_field"].GetStringValue())
}

func TestMockClient_ExecuteComponent_ErrorResponse(t *testing.T) {
	// 测试场景：配置错误响应后应返回错误信息
	client := NewMockClient()
	ctx := context.Background()

	errorResp := &ExecuteComponentResponse{
		Success:      false,
		ErrorCode:    "COMPONENT_NOT_FOUND",
		ErrorMessage: "Component not found",
		DurationMS:   50,
	}

	client.SetExecuteResponse("test-plugin", "delete", "mysql", errorResp)

	req := &ExecuteComponentRequest{
		PluginService: "test-plugin",
		Action:        "delete",
		ComponentType: "mysql",
		ComponentID:   "nonexistent",
	}

	resp, err := client.ExecuteComponent(ctx, req)

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, "COMPONENT_NOT_FOUND", resp.ErrorCode)
	assert.Equal(t, "Component not found", resp.ErrorMessage)
}

func TestMockClient_ExecuteComponent_ContextCancellation(t *testing.T) {
	// 测试场景：context 取消时应立即返回错误
	client := NewMockClient()
	client.SimulateLatency = true
	client.LatencyMS = 1000 // 1 second

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	req := &ExecuteComponentRequest{
		PluginService: "test-plugin",
		Action:        "create",
		ComponentType: "mysql",
	}

	resp, err := client.ExecuteComponent(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Equal(t, context.Canceled, err)
}

func TestMockClient_ExecuteComponent_SimulateLatency(t *testing.T) {
	// 测试场景：启用延迟模拟时应产生预期的延迟
	client := NewMockClient()
	client.SimulateLatency = true
	client.LatencyMS = 100

	ctx := context.Background()
	req := &ExecuteComponentRequest{
		PluginService: "test-plugin",
		Action:        "create",
		ComponentType: "redis",
	}

	start := time.Now()
	resp, err := client.ExecuteComponent(ctx, req)
	elapsed := time.Since(start)

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.GreaterOrEqual(t, elapsed.Milliseconds(), int64(100))
}

func TestMockClientBuilder_BasicUsage(t *testing.T) {
	// 测试场景：使用 Builder 构建带延迟的 Mock Client
	client := NewMockClientBuilder().
		WithLatency(200).
		Build()

	assert.NotNil(t, client)
	assert.True(t, client.SimulateLatency)
	assert.Equal(t, int32(200), client.LatencyMS)
}

func TestMockClientBuilder_WithExecuteResponse(t *testing.T) {
	// 测试场景：使用 Builder 配置执行响应
	customOutput, _ := structpb.NewStruct(map[string]any{
		"result": "success",
	})

	client := NewMockClientBuilder().
		WithExecuteResponse("plugin-a", "create", "kafka", &ExecuteComponentResponse{
			Success:    true,
			Output:     customOutput,
			DurationMS: 300,
		}).
		Build()

	ctx := context.Background()
	req := &ExecuteComponentRequest{
		PluginService: "plugin-a",
		Action:        "create",
		ComponentType: "kafka",
	}

	resp, err := client.ExecuteComponent(ctx, req)

	require.NoError(t, err)
	assert.True(t, resp.Success)
	assert.Equal(t, int32(300), resp.DurationMS)
	assert.Equal(t, "success", resp.Output.Fields["result"].GetStringValue())
}

func TestMockClientBuilder_WithExecuteError(t *testing.T) {
	// 测试场景：使用 Builder 配置执行错误
	client := NewMockClientBuilder().
		WithExecuteError("plugin-b", "update", "redis", "TIMEOUT", "Operation timed out").
		Build()

	ctx := context.Background()
	req := &ExecuteComponentRequest{
		PluginService: "plugin-b",
		Action:        "update",
		ComponentType: "redis",
	}

	resp, err := client.ExecuteComponent(ctx, req)

	require.NoError(t, err)
	assert.False(t, resp.Success)
	assert.Equal(t, "TIMEOUT", resp.ErrorCode)
	assert.Equal(t, "Operation timed out", resp.ErrorMessage)
}

func TestMockClient_ExecuteComponent_DifferentComponentTypes(t *testing.T) {
	// 测试场景：不同组件类型应返回不同的默认输出
	testCases := []struct {
		name          string
		componentType string
		expectedField string
		expectedValue string
	}{
		{
			name:          "MySQL component",
			componentType: "mysql",
			expectedField: "host",
			expectedValue: "mock-mysql-host",
		},
		{
			name:          "Redis component",
			componentType: "redis",
			expectedField: "host",
			expectedValue: "mock-redis-host",
		},
		{
			name:          "Kafka component",
			componentType: "kafka",
			expectedField: "bootstrap_servers",
			expectedValue: "mock-kafka:9092",
		},
		{
			name:          "Unknown component type",
			componentType: "unknown",
			expectedField: "endpoint",
			expectedValue: "mock-unknown-endpoint",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			client := NewMockClient()
			ctx := context.Background()

			req := &ExecuteComponentRequest{
				PluginService: "test-plugin",
				Action:        "create",
				ComponentType: tc.componentType,
				ComponentID:   "comp-123",
			}

			resp, err := client.ExecuteComponent(ctx, req)

			require.NoError(t, err)
			assert.True(t, resp.Success)
			assert.Contains(t, resp.Output.Fields, tc.expectedField)
			assert.Equal(t, tc.expectedValue, resp.Output.Fields[tc.expectedField].GetStringValue())
		})
	}
}

func TestMockClient_ExecuteComponent_Timeout(t *testing.T) {
	// 测试场景：超时的 context 应导致执行失败
	client := NewMockClient()
	client.SimulateLatency = true
	client.LatencyMS = 500

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	req := &ExecuteComponentRequest{
		PluginService: "test-plugin",
		Action:        "create",
		ComponentType: "mysql",
	}

	resp, err := client.ExecuteComponent(ctx, req)

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Equal(t, context.DeadlineExceeded, err)
}
