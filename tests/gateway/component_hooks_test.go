package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	componentservice "github.com/Tencent/bk-env-governance/internal/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/protobuf/encoding/protojson"
)

type componentHooksGatewayServer struct {
	pb.UnimplementedComponentServiceServer
	writes int
}

func hookGatewayModel() *model.ComponentInstance {
	return &model.ComponentInstance{
		ComponentID:       "component-1",
		SpaceID:           "space-1",
		Name:              "mysql_1",
		HasPendingChanges: true,
		DesiredConfig: model.JSON(`{"hooks":[{"name":"notify-after-create","hookEvent":"afterCreate",` +
			`"orderIndex":0,"templateRef":"http-hook","inputConfig":{"url":"https://example.invalid"}}]}`),
	}
}

func hookGatewayInstance() *pb.ComponentInstance {
	return componentservice.InstanceToProto(hookGatewayModel())
}

func (s *componentHooksGatewayServer) verifyWrite(hooks []*pb.ComponentHookSpec) {
	if len(hooks) == 1 && hooks[0].GetName() == "notify-after-create" {
		s.writes++
	}
}

func (s *componentHooksGatewayServer) CreateInstance(
	_ context.Context,
	request *pb.CreateInstanceRequest,
) (*pb.CreateInstanceResponse, error) {
	s.verifyWrite(request.Hooks)
	return &pb.CreateInstanceResponse{Instance: hookGatewayInstance()}, nil
}

func (s *componentHooksGatewayServer) UpdateInstance(
	_ context.Context,
	request *pb.UpdateInstanceRequest,
) (*pb.UpdateInstanceResponse, error) {
	s.verifyWrite(request.Hooks)
	return &pb.UpdateInstanceResponse{
		Instance: hookGatewayInstance(),
	}, nil
}

func (s *componentHooksGatewayServer) CreateSpaceScopedComponent(
	_ context.Context,
	request *pb.CreateSpaceScopedComponentRequest,
) (*pb.CreateSpaceScopedComponentResponse, error) {
	s.verifyWrite(request.Hooks)
	return &pb.CreateSpaceScopedComponentResponse{Instance: hookGatewayInstance()}, nil
}

func (s *componentHooksGatewayServer) UpdateSpaceScopedComponent(
	_ context.Context,
	request *pb.UpdateSpaceScopedComponentRequest,
) (*pb.UpdateSpaceScopedComponentResponse, error) {
	s.verifyWrite(request.Hooks)
	return &pb.UpdateSpaceScopedComponentResponse{
		Instance: hookGatewayInstance(),
	}, nil
}

func (*componentHooksGatewayServer) GetInstance(
	context.Context,
	*pb.GetInstanceRequest,
) (*pb.GetInstanceResponse, error) {
	return &pb.GetInstanceResponse{Instance: hookGatewayInstance()}, nil
}

func (*componentHooksGatewayServer) ListInstances(
	context.Context,
	*pb.ListInstancesRequest,
) (*pb.ListInstancesResponse, error) {
	return &pb.ListInstancesResponse{
		Instances: componentservice.InstancesToProto([]*model.ComponentInstance{hookGatewayModel()}),
	}, nil
}

func (*componentHooksGatewayServer) GetSpaceScopedComponent(
	context.Context,
	*pb.GetSpaceScopedComponentRequest,
) (*pb.GetSpaceScopedComponentResponse, error) {
	return &pb.GetSpaceScopedComponentResponse{Instance: hookGatewayInstance()}, nil
}

func (*componentHooksGatewayServer) ListSpaceScopedComponents(
	context.Context,
	*pb.ListSpaceScopedComponentsRequest,
) (*pb.ListSpaceScopedComponentsResponse, error) {
	return &pb.ListSpaceScopedComponentsResponse{
		Instances: componentservice.InstancesToProto([]*model.ComponentInstance{hookGatewayModel()}),
	}, nil
}

func TestComponentHooksGatewayContract(t *testing.T) {
	serverImplementation := &componentHooksGatewayServer{}
	mux := runtime.NewServeMux(runtime.WithMarshalerOption(runtime.MIMEWildcard, &runtime.JSONPb{
		MarshalOptions: protojson.MarshalOptions{UseProtoNames: true},
	}))
	if err := pb.RegisterComponentServiceGwServer(context.Background(), mux, serverImplementation); err != nil {
		t.Fatalf("注册 Gateway: %v", err)
	}
	server := httptest.NewServer(mux)
	defer server.Close()

	hookBody := `{"templateId":"template-1","name":"mysql_1","hooks":[{` +
		`"name":"notify-after-create","hookEvent":"afterCreate","orderIndex":0,` +
		`"templateRef":"http-hook","inputConfig":{"url":"https://example.invalid"},` +
		`"required":false,"timeoutSeconds":300,"retryCount":0}]}`
	writes := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/spaces/space-1/environments/env-1/components"},
		{http.MethodPut, "/api/v1/components/component-1"},
		{http.MethodPost, "/api/v1/spaces/space-1/space-scoped-components"},
		{http.MethodPut, "/api/v1/spaces/space-1/space-scoped-components/component-1"},
	}
	for _, item := range writes {
		body := hookBody
		if item.method == http.MethodPut {
			body = `{"hooks":[{"name":"notify-after-create","hookEvent":"afterCreate",` +
				`"templateRef":"http-hook","inputConfig":{"url":"https://example.invalid"}}]}`
		}
		response := gatewayRequest(t, server.URL, item.method, item.path, body)
		requireHookPayload(t, response, true)
	}
	if serverImplementation.writes != 4 {
		t.Fatalf("四写映射成功数 = %d", serverImplementation.writes)
	}

	reads := []struct {
		path        string
		expectHooks bool
	}{
		{"/api/v1/components/component-1", true},
		{"/api/v1/spaces/space-1/environments/env-1/components", false},
		{"/api/v1/spaces/space-1/space-scoped-components/component-1", true},
		{"/api/v1/spaces/space-1/space-scoped-components", false},
	}
	for _, item := range reads {
		response := gatewayRequest(t, server.URL, http.MethodGet, item.path, "")
		requireHookPayload(t, response, item.expectHooks)
	}

	for _, legacyKey := range []string{"hookId", "hook_id"} {
		body := `{"templateId":"template-1","name":"mysql_1","hooks":[{"` + legacyKey + `":"legacy"}]}`
		request, err := http.NewRequest(
			http.MethodPost,
			server.URL+"/api/v1/spaces/space-1/environments/env-1/components",
			bytes.NewBufferString(body),
		)
		if err != nil {
			t.Fatalf("构造旧键请求: %v", err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("发送旧键请求: %v", err)
		}
		_ = response.Body.Close()
		if response.StatusCode < 400 {
			t.Fatalf("旧键 %s 应被拒绝，状态码 %d", legacyKey, response.StatusCode)
		}
	}
}

func gatewayRequest(t *testing.T, baseURL, method, path, body string) map[string]any {
	t.Helper()
	request, err := http.NewRequest(method, baseURL+path, bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("构造请求: %v", err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("发送请求: %v", err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("读取响应: %v", err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s %s 状态码 %d: %s", method, path, response.StatusCode, raw)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("解析响应: %v", err)
	}
	return payload
}

func requireHookPayload(t *testing.T, payload map[string]any, expectHooks bool) {
	t.Helper()
	instance, _ := payload["instance"].(map[string]any)
	if instance == nil {
		instances, _ := payload["instances"].([]any)
		if len(instances) > 0 {
			instance, _ = instances[0].(map[string]any)
		}
	}
	if instance == nil {
		t.Fatalf("响应缺少 instance: %#v", payload)
	}
	if instance["hookCount"] != float64(1) {
		t.Fatalf("hookCount = %#v", instance["hookCount"])
	}
	hooks, _ := instance["hooks"].([]any)
	if expectHooks {
		if len(hooks) != 1 || hooks[0].(map[string]any)["name"] != "notify-after-create" {
			t.Fatalf("hooks = %#v", hooks)
		}
	} else if len(hooks) != 0 {
		t.Fatalf("列表响应不应展开 hooks: %#v", hooks)
	}
	if _, exists := payload["hookChanges"]; exists {
		t.Fatalf("响应不应再包含 hookChanges: %#v", payload)
	}
}
