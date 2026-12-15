package plugin

import (
	"context"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/plugin"
	hookexecutor "github.com/Tencent/bk-env-governance/internal/hook/executor"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/structpb"
)

type hookContextCaptureImplementation struct {
	context hookexecutor.HookCtx
}

func (i *hookContextCaptureImplementation) Name() string          { return "builtin-http" }
func (i *hookContextCaptureImplementation) ComponentType() string { return "" }
func (i *hookContextCaptureImplementation) Execute(
	ctx hookexecutor.HookCtx,
	_ map[string]any,
) (map[string]any, error) {
	i.context = ctx
	return map[string]any{"ok": true}, nil
}

func TestPluginHookContextUsesName(t *testing.T) {
	templateRegistry := hooktemplate.NewRegistry()
	if err := hooktemplate.RegisterBuiltins(templateRegistry); err != nil {
		t.Fatalf("注册模板: %v", err)
	}
	implementationRegistry := hookexecutor.NewRegistry()
	implementation := &hookContextCaptureImplementation{}
	implementationRegistry.Register(implementation)
	logStore := &fakeHookExecutionStore{}
	service := NewService()
	service.SetHookRuntime(hookexecutor.New(templateRegistry, implementationRegistry), logStore)

	config, err := structpb.NewStruct(map[string]any{
		"input": map[string]any{"url": "https://example.invalid"},
		"context": map[string]any{
			"name":          "notify-after-create",
			"hookEvent":     model.HookEventAfterCreate,
			"templateRef":   "http-hook",
			"componentName": "mysql",
		},
	})
	if err != nil {
		t.Fatalf("构造配置: %v", err)
	}
	response, err := service.ExecuteAction(context.Background(), &pb.ExecuteActionRequest{
		Action:        "execute",
		PluginService: "lifecycle-hook",
		ComponentId:   "component-1",
		ComponentType: "mysql",
		Config:        config,
		TaskId:        "task-1",
	})
	if err != nil {
		t.Fatalf("执行插件: %v", err)
	}
	if !response.Success {
		t.Fatalf("插件响应失败: %#v", response)
	}
	if implementation.context.HookName != "notify-after-create" {
		t.Fatalf("executor context name = %q", implementation.context.HookName)
	}
}
