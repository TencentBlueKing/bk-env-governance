package task

import (
	"testing"

	taskservice "github.com/Tencent/bk-env-governance/internal/task/service"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestHookStepKeyUsesName(t *testing.T) {
	service := &Service{}
	instance := &model.ComponentInstance{
		ComponentID:   "cmp-1",
		Name:          "mysql",
		DisplayName:   "MySQL",
		ComponentType: "mysql",
	}
	first := model.ComponentHook{Name: "notify-a", HookEvent: model.HookEventAfterCreate}
	second := model.ComponentHook{Name: "notify-b", HookEvent: model.HookEventAfterCreate}

	firstStep := service.buildHookStepSpec(instance, first, pluginActionCreate, "after", nil)
	secondStep := service.buildHookStepSpec(instance, second, pluginActionCreate, "after", nil)
	if firstStep.StepKey != "create#after#notify-a" {
		t.Fatalf("step key = %q", firstStep.StepKey)
	}
	if firstStep.StepKey == secondStep.StepKey {
		t.Fatalf("同事件不同 name 的 step key 冲突: %q", firstStep.StepKey)
	}
	if firstStep.Params["name"] != "notify-a" {
		t.Fatalf("任务 metadata name = %#v，期望 notify-a", firstStep.Params["name"])
	}
	if _, exists := firstStep.Params["hook_id"]; exists {
		t.Fatal("任务 metadata 不得保留 hook_id")
	}

	host := &taskservice.StepSpec{Params: map[string]any{}}
	service.applyHostStepMetaFlags(&model.ComponentInstance{InstanceType: model.InstanceTypeImported}, pluginActionDelete, host)
	if host.Params["noop"] != true {
		t.Fatal("普通 imported delete 的 noop 语义不得改变")
	}
}
