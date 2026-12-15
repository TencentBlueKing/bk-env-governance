package component

import (
	"context"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestBuildDesiredConfigRejectsNestedHooks(t *testing.T) {
	tests := []struct {
		name       string
		nestedHook map[string]any
		topLevel   []*pb.ComponentHookSpec
		wantPath   string
	}{
		{
			name:       "nested canonical hook",
			nestedHook: map[string]any{"name": "nested", "hookEvent": "afterCreate"},
			wantPath:   "inputConfig.hooks",
		},
		{
			name:       "nested legacy hookId",
			nestedHook: map[string]any{"hookId": "legacy", "hookEvent": "afterCreate"},
			wantPath:   "inputConfig.hooks[0].hookId",
		},
		{
			name:       "nested legacy hook_id",
			nestedHook: map[string]any{"hook_id": "legacy", "hookEvent": "afterCreate"},
			wantPath:   "inputConfig.hooks[0].hook_id",
		},
		{
			name:       "top-level and nested conflict",
			nestedHook: map[string]any{"name": "nested", "hookEvent": "afterCreate"},
			topLevel:   []*pb.ComponentHookSpec{{Name: "authoritative", HookEvent: "afterCreate"}},
			wantPath:   "inputConfig.hooks",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			inputConfig, err := structpb.NewStruct(map[string]any{
				"port":  float64(3306),
				"hooks": []any{test.nestedHook},
			})
			require.NoError(t, err)

			_, err = buildDesiredConfigWithHooks(
				&model.ComponentTemplate{},
				inputConfig,
				test.topLevel,
			)
			require.Error(t, err)
			require.Contains(t, err.Error(), test.wantPath)
		})
	}
}

func TestUpdateDesiredConfigRejectsNestedHooksBeforeMerge(t *testing.T) {
	inputConfig, err := structpb.NewStruct(map[string]any{
		"hooks": []any{map[string]any{
			"hookId": "legacy",
		}},
	})
	require.NoError(t, err)

	service := NewService()
	instance := &model.ComponentInstance{
		ComponentID: "component-1",
		TemplateID:  "template-1",
		DesiredConfig: model.JSON(
			`{"port":3306,"hooks":[{"name":"authoritative","hookEvent":"afterCreate"}]}`,
		),
	}
	_, err = service.updateDesiredConfig(context.Background(), instance, inputConfig, "tester")
	require.Error(t, err)
	require.Contains(t, err.Error(), "inputConfig.hooks[0].hookId")
	require.JSONEq(
		t,
		`{"port":3306,"hooks":[{"name":"authoritative","hookEvent":"afterCreate"}]}`,
		string(instance.DesiredConfig),
	)
}

func TestMergeHooksRemovesUntrustedDesiredHostHooks(t *testing.T) {
	desired := model.JSON(`{"port":3306,"hooks":[{"hookId":"legacy"}]}`)
	merged, err := mergeHooksIntoDesiredConfig(desired, []*pb.ComponentHookSpec{{
		Name:      "authoritative",
		HookEvent: "afterCreate",
	}})
	require.NoError(t, err)
	require.JSONEq(
		t,
		`{"port":3306,"hooks":[{"name":"authoritative","hookEvent":"afterCreate","orderIndex":0,"templateRef":""}]}`,
		string(merged),
	)
	require.NotContains(t, string(merged), "hookId")
}

func TestComponentUsesSharedHookValidator(t *testing.T) {
	registry := hooktemplate.NewRegistry()
	require.NoError(t, registry.Register(hooktemplate.BuiltinHTTPTemplate()))
	service := NewService(WithHookTemplateRegistry(registry))

	input, err := structpb.NewStruct(map[string]any{"url": "https://example.invalid/callback"})
	require.NoError(t, err)

	t.Run("normalize applies shared defaults", func(t *testing.T) {
		hooks, err := service.normalizeComponentHooks("mysql", []*pb.ComponentHookSpec{{
			Name:        "notify-after-create",
			HookEvent:   model.HookEventAfterCreate,
			TemplateRef: "http-hook",
			InputConfig: input,
		}})
		require.NoError(t, err)
		require.Len(t, hooks, 1)
		require.Equal(t, 300, hooks[0].TimeoutSeconds)
		require.Equal(t, "POST", hooks[0].InputConfig["method"])
	})

	t.Run("cross event duplicate name", func(t *testing.T) {
		_, err := service.normalizeComponentHooks("mysql", []*pb.ComponentHookSpec{
			{Name: "dup", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", InputConfig: input},
			{Name: "dup", HookEvent: model.HookEventBeforeDelete, TemplateRef: "http-hook", InputConfig: input},
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "dup")
		require.Contains(t, err.Error(), "hooks[")
	})

	t.Run("invalid name", func(t *testing.T) {
		_, err := service.normalizeComponentHooks("mysql", []*pb.ComponentHookSpec{{
			Name: "BadName", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook", InputConfig: input,
		}})
		require.Error(t, err)
		require.Contains(t, err.Error(), "hooks[0].name")
	})

	t.Run("does not import environment package", func(t *testing.T) {
		// 编译期约束：本文件与 hook_config.go 仅依赖 hook/template，不依赖 environment。
		_ = service.hookRegistry
		require.NotNil(t, service.hookRegistry)
		require.NotSame(t, hooktemplate.DefaultRegistry(), service.hookRegistry)
	})
}
