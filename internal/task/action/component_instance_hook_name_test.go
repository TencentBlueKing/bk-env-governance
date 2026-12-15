package action

import (
	"context"
	"testing"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"google.golang.org/protobuf/types/known/structpb"
)

type hookNameCaptureClient struct {
	request *plugin.ExecuteComponentRequest
}

func (c *hookNameCaptureClient) ExecuteComponent(
	_ context.Context,
	request *plugin.ExecuteComponentRequest,
) (*plugin.ExecuteComponentResponse, error) {
	c.request = request
	output, _ := structpb.NewStruct(map[string]any{"ok": true})
	return &plugin.ExecuteComponentResponse{Success: true, Output: output}, nil
}

func TestHookTaskParamsUseName(t *testing.T) {
	client := &hookNameCaptureClient{}
	action := &ComponentInstanceAction{pluginClient: client}
	executeContext := createMockExecuteContext(t, "workflow-hook-name", "component-step")
	params := &ComponentInstanceParams{
		InstanceID:    "instance-1",
		ComponentID:   "component-1",
		ComponentRef:  "component-step",
		ComponentType: "mysql",
		PluginService: "lifecycle-hook",
		HookName:      "notify-after-create",
		HookEvent:     "afterCreate",
		TemplateRef:   "http-hook",
		Config:        map[string]any{"url": "https://example.invalid"},
	}

	if err := action.runHook(executeContext, params); err != nil {
		t.Fatalf("执行 Hook: %v", err)
	}
	contextValue := client.request.Config.AsMap()["context"].(map[string]any)
	if contextValue["name"] != "notify-after-create" {
		t.Fatalf("plugin context.name = %#v", contextValue["name"])
	}
	if _, exists := contextValue["hookId"]; exists {
		t.Fatal("plugin context 不得保留 hookId")
	}
	if value, ok := executeContext.ShareData().GetString("notify-after-create"); !ok || value == "" {
		t.Fatalf("ShareData 未按 name 写入: value=%q ok=%v", value, ok)
	}
}
