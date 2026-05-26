// Package plugin provides plugin service client interfaces and implementations.
package plugin

import (
	"context"
	"fmt"
	"sync"
	"time"

	"google.golang.org/protobuf/types/known/structpb"
)

// MockClient is a mock implementation of the Plugin Client interface.
// It returns predefined responses for testing purposes without making actual gRPC calls.
type MockClient struct {
	// ExecuteResponses stores predefined responses for ExecuteComponent calls
	ExecuteResponses map[string]*ExecuteComponentResponse

	// ExecuteResponseSeqs stores sequences of responses that are returned one by one per call
	ExecuteResponseSeqs map[string][]*ExecuteComponentResponse

	// SimulateLatency enables artificial delay to simulate network latency
	SimulateLatency bool

	// LatencyMS specifies the simulated latency in milliseconds
	LatencyMS int32

	mu       sync.Mutex
	seqIndex map[string]int // tracks current position in response sequences
}

// NewMockClient creates a new mock plugin client with default responses.
func NewMockClient() *MockClient {
	return &MockClient{
		ExecuteResponses:    make(map[string]*ExecuteComponentResponse),
		ExecuteResponseSeqs: make(map[string][]*ExecuteComponentResponse),
		SimulateLatency:     false,
		LatencyMS:           100,
		seqIndex:            make(map[string]int),
	}
}

// ExecuteComponent implements the Client interface with mock behavior.
func (m *MockClient) ExecuteComponent(
	ctx context.Context,
	req *ExecuteComponentRequest,
) (*ExecuteComponentResponse, error) {
	if m.SimulateLatency {
		time.Sleep(time.Duration(m.LatencyMS) * time.Millisecond)
	}

	// Check for context cancellation
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	// Generate lookup key
	key := m.makeExecuteKey(req.PluginService, req.Action, req.ComponentType)

	// Check for sequence-based responses first
	m.mu.Lock()
	if seq, ok := m.ExecuteResponseSeqs[key]; ok && len(seq) > 0 {
		idx := m.seqIndex[key]
		if idx >= len(seq) {
			idx = len(seq) - 1 // repeat last response
		}
		resp := seq[idx]
		m.seqIndex[key] = idx + 1
		m.mu.Unlock()
		return resp, nil
	}
	m.mu.Unlock()

	// Return predefined static response if exists
	if resp, ok := m.ExecuteResponses[key]; ok {
		return resp, nil
	}

	// Return default successful response
	return m.defaultExecuteResponse(req), nil
}

// SetExecuteResponse configures a predefined response for ExecuteComponent calls.
func (m *MockClient) SetExecuteResponse(pluginName, action, componentType string, resp *ExecuteComponentResponse) {
	key := m.makeExecuteKey(pluginName, action, componentType)
	m.ExecuteResponses[key] = resp
}

// SetExecuteResponseSeq configures a sequence of responses returned one per call.
// After the last element, the final response is repeated indefinitely.
func (m *MockClient) SetExecuteResponseSeq(
	pluginName, action, componentType string,
	resps []*ExecuteComponentResponse,
) {
	key := m.makeExecuteKey(pluginName, action, componentType)
	m.mu.Lock()
	m.ExecuteResponseSeqs[key] = resps
	m.seqIndex[key] = 0
	m.mu.Unlock()
}

// makeExecuteKey generates a lookup key for execute responses.
func (m *MockClient) makeExecuteKey(pluginName, action, componentType string) string {
	return fmt.Sprintf("%s:%s:%s", pluginName, action, componentType)
}

// defaultExecuteResponse generates a default successful response.
func (m *MockClient) defaultExecuteResponse(req *ExecuteComponentRequest) *ExecuteComponentResponse {
	// Create default output based on component type
	output, err := structpb.NewStruct(map[string]any{
		"component_id":   req.ComponentID,
		"component_type": req.ComponentType,
		"action":         req.Action,
		"status":         "success",
		"mock":           true,
	})
	if err != nil {
		output = &structpb.Struct{Fields: make(map[string]*structpb.Value)}
	}

	// Add component-type-specific outputs
	switch req.ComponentType {
	case "mysql":
		output.Fields["host"] = structpb.NewStringValue("mock-mysql-host")
		output.Fields["port"] = structpb.NewNumberValue(3306)
		output.Fields["database"] = structpb.NewStringValue("mock_database")
	case "redis":
		output.Fields["host"] = structpb.NewStringValue("mock-redis-host")
		output.Fields["port"] = structpb.NewNumberValue(6379)
	case "kafka":
		output.Fields["bootstrap_servers"] = structpb.NewStringValue("mock-kafka:9092")
		output.Fields["topic"] = structpb.NewStringValue("mock-topic")
	default:
		output.Fields["endpoint"] = structpb.NewStringValue(fmt.Sprintf("mock-%s-endpoint", req.ComponentType))
	}

	return &ExecuteComponentResponse{
		Success:        true,
		Output:         output,
		DurationMS:     m.LatencyMS,
		InstanceID:     "mock-instance-1",
		ComponentReady: true,
		ComponentPhase: "ready",
	}
}

// MockClientBuilder helps construct a mock client with specific behaviors.
type MockClientBuilder struct {
	client *MockClient
}

// NewMockClientBuilder creates a new builder for MockClient.
func NewMockClientBuilder() *MockClientBuilder {
	return &MockClientBuilder{
		client: NewMockClient(),
	}
}

// WithLatency enables latency simulation.
func (b *MockClientBuilder) WithLatency(latencyMS int32) *MockClientBuilder {
	b.client.SimulateLatency = true
	b.client.LatencyMS = latencyMS
	return b
}

// WithExecuteResponse adds a predefined execute response.
func (b *MockClientBuilder) WithExecuteResponse(
	pluginName, action, componentType string,
	resp *ExecuteComponentResponse,
) *MockClientBuilder {
	b.client.SetExecuteResponse(pluginName, action, componentType, resp)
	return b
}

// WithExecuteError adds a predefined execute error response.
func (b *MockClientBuilder) WithExecuteError(
	pluginName, action, componentType, errorCode, errorMessage string,
) *MockClientBuilder {
	resp := &ExecuteComponentResponse{
		Success:      false,
		ErrorCode:    errorCode,
		ErrorMessage: errorMessage,
		DurationMS:   b.client.LatencyMS,
	}
	b.client.SetExecuteResponse(pluginName, action, componentType, resp)
	return b
}

// WithExecuteResponseSeq adds a sequence of responses for successive calls.
func (b *MockClientBuilder) WithExecuteResponseSeq(
	pluginName, action, componentType string,
	resps []*ExecuteComponentResponse,
) *MockClientBuilder {
	b.client.SetExecuteResponseSeq(pluginName, action, componentType, resps)
	return b
}

// Build returns the configured mock client.
func (b *MockClientBuilder) Build() *MockClient {
	return b.client
}
