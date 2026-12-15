package template

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/require"
)

func TestNormalizeAndValidateHooks(t *testing.T) {
	registry := NewRegistry()
	require.NoError(t, registry.Register(BuiltinHTTPTemplate()))
	require.NoError(t, registry.RegisterForComponent("mysql", model.HookTemplate{
		Name:            "mysql-only-hook",
		DisplayName:     "MySQL Only",
		Implementation:  "noop",
		SupportedEvents: []string{model.HookEventAfterCreate},
		ComponentType:   "mysql",
		InputSchema: map[string]any{
			"type":     "object",
			"required": []any{"cluster"},
			"properties": map[string]any{
				"cluster": map[string]any{
					"type": "string",
				},
				"mode": map[string]any{
					"type":    "string",
					"default": "rw",
					"enum":    []any{"rw", "ro"},
				},
			},
		},
	}))

	name64 := strings.Repeat("a", 64)
	name65 := strings.Repeat("a", 65)

	validBase := func(overrides ...func(*model.ComponentHook)) model.ComponentHook {
		hook := model.ComponentHook{
			Name:        "notify-after-create",
			HookEvent:   model.HookEventAfterCreate,
			TemplateRef: "http-hook",
			InputConfig: map[string]any{"url": "https://example.invalid/callback"},
		}
		for _, override := range overrides {
			override(&hook)
		}
		return hook
	}

	tests := []struct {
		name          string
		hooks         []model.ComponentHook
		componentType string
		wantErr       string
		wantHooks     []model.ComponentHook
		assertInput   func(t *testing.T, original []model.ComponentHook)
	}{
		{
			name:          "empty hooks ok",
			hooks:         nil,
			componentType: "mysql",
			wantHooks:     []model.ComponentHook{},
		},
		{
			name: "name missing",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = ""
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].name",
		},
		{
			name: "name length 64 ok",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = name64
			})},
			componentType: "mysql",
			wantHooks: []model.ComponentHook{{
				Name:           name64,
				HookEvent:      model.HookEventAfterCreate,
				OrderIndex:     0,
				TemplateRef:    "http-hook",
				InputConfig:    map[string]any{"url": "https://example.invalid/callback", "method": "POST", "headers": []any{}},
				TimeoutSeconds: 300,
				RetryCount:     0,
			}},
		},
		{
			name: "name length 65 rejected",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = name65
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].name",
		},
		{
			name: "uppercase rejected without lowercase",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = "Notify-After"
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].name",
		},
		{
			name: "leading whitespace rejected without trim",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = " notify"
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].name",
		},
		{
			name: "middle whitespace rejected",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = "notify after"
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].name",
		},
		{
			name: "control character rejected",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = "notify\nafter"
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].name",
		},
		{
			name: "hash rejected",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = "notify#after"
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].name",
		},
		{
			name: "illegal separator slash rejected",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = "notify/after"
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].name",
		},
		{
			name: "same event duplicate name",
			hooks: []model.ComponentHook{
				validBase(),
				validBase(func(h *model.ComponentHook) {
					h.OrderIndex = 1
				}),
			},
			componentType: "mysql",
			wantErr:       "notify-after-create",
		},
		{
			name: "cross event duplicate name",
			hooks: []model.ComponentHook{
				validBase(),
				validBase(func(h *model.ComponentHook) {
					h.HookEvent = model.HookEventBeforeDelete
					h.OrderIndex = 0
				}),
			},
			componentType: "mysql",
			wantErr:       "notify-after-create",
		},
		{
			name: "illegal hookEvent",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.HookEvent = "onCreate"
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].hookEvent",
		},
		{
			name: "negative orderIndex",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.OrderIndex = -1
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].orderIndex",
		},
		{
			name: "duplicate orderIndex in same event",
			hooks: []model.ComponentHook{
				validBase(func(h *model.ComponentHook) {
					h.Name = "a"
				}),
				validBase(func(h *model.ComponentHook) {
					h.Name = "b"
				}),
			},
			componentType: "mysql",
			wantErr:       "orderIndex",
		},
		{
			name: "more than 20 hooks in one event",
			hooks: func() []model.ComponentHook {
				hooks := make([]model.ComponentHook, 21)
				for i := 0; i < 21; i++ {
					hooks[i] = validBase(func(h *model.ComponentHook) {
						h.Name = fmt.Sprintf("hook-%02d", i)
						h.OrderIndex = i
					})
				}
				return hooks
			}(),
			componentType: "mysql",
			wantErr:       "20",
		},
		{
			name: "six events accepted",
			hooks: []model.ComponentHook{
				validBase(func(h *model.ComponentHook) {
					h.Name = "before-create"
					h.HookEvent = model.HookEventBeforeCreate
				}),
				validBase(func(h *model.ComponentHook) {
					h.Name = "after-create"
					h.HookEvent = model.HookEventAfterCreate
				}),
				validBase(func(h *model.ComponentHook) {
					h.Name = "before-update"
					h.HookEvent = model.HookEventBeforeUpdate
				}),
				validBase(func(h *model.ComponentHook) {
					h.Name = "after-update"
					h.HookEvent = model.HookEventAfterUpdate
				}),
				validBase(func(h *model.ComponentHook) {
					h.Name = "before-delete"
					h.HookEvent = model.HookEventBeforeDelete
				}),
				validBase(func(h *model.ComponentHook) {
					h.Name = "after-delete"
					h.HookEvent = model.HookEventAfterDelete
				}),
			},
			componentType: "mysql",
			wantHooks: []model.ComponentHook{
				{
					Name: "before-create", HookEvent: model.HookEventBeforeCreate, TemplateRef: "http-hook",
					InputConfig:    map[string]any{"url": "https://example.invalid/callback", "method": "POST", "headers": []any{}},
					TimeoutSeconds: 300,
				},
				{
					Name: "after-create", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook",
					InputConfig:    map[string]any{"url": "https://example.invalid/callback", "method": "POST", "headers": []any{}},
					TimeoutSeconds: 300,
				},
				{
					Name: "before-update", HookEvent: model.HookEventBeforeUpdate, TemplateRef: "http-hook",
					InputConfig:    map[string]any{"url": "https://example.invalid/callback", "method": "POST", "headers": []any{}},
					TimeoutSeconds: 300,
				},
				{
					Name: "after-update", HookEvent: model.HookEventAfterUpdate, TemplateRef: "http-hook",
					InputConfig:    map[string]any{"url": "https://example.invalid/callback", "method": "POST", "headers": []any{}},
					TimeoutSeconds: 300,
				},
				{
					Name: "before-delete", HookEvent: model.HookEventBeforeDelete, TemplateRef: "http-hook",
					InputConfig:    map[string]any{"url": "https://example.invalid/callback", "method": "POST", "headers": []any{}},
					TimeoutSeconds: 300,
				},
				{
					Name: "after-delete", HookEvent: model.HookEventAfterDelete, TemplateRef: "http-hook",
					InputConfig:    map[string]any{"url": "https://example.invalid/callback", "method": "POST", "headers": []any{}},
					TimeoutSeconds: 300,
				},
			},
		},
		{
			name: "template not found",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.TemplateRef = "no-such-hook"
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].templateRef",
		},
		{
			name: "component type mismatch",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = "typed"
				h.TemplateRef = "mysql-only-hook"
				h.InputConfig = map[string]any{"cluster": "c1"}
			})},
			componentType: "redis",
			wantErr:       "hooks[0].templateRef",
		},
		{
			name: "event unsupported by template",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = "typed"
				h.HookEvent = model.HookEventBeforeDelete
				h.TemplateRef = "mysql-only-hook"
				h.InputConfig = map[string]any{"cluster": "c1"}
			})},
			componentType: "mysql",
			wantErr:       "hooks[0]",
		},
		{
			name: "schema required missing",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.InputConfig = map[string]any{}
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].inputConfig",
		},
		{
			name: "schema enum invalid",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = "typed"
				h.TemplateRef = "mysql-only-hook"
				h.InputConfig = map[string]any{"cluster": "c1", "mode": "bad"}
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].inputConfig",
		},
		{
			name: "defaults applied and deep copy",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.Name = "typed"
				h.TemplateRef = "mysql-only-hook"
				h.InputConfig = map[string]any{"cluster": "c1"}
			})},
			componentType: "mysql",
			wantHooks: []model.ComponentHook{{
				Name:           "typed",
				HookEvent:      model.HookEventAfterCreate,
				OrderIndex:     0,
				TemplateRef:    "mysql-only-hook",
				InputConfig:    map[string]any{"cluster": "c1", "mode": "rw"},
				TimeoutSeconds: 300,
				RetryCount:     0,
			}},
			assertInput: func(t *testing.T, original []model.ComponentHook) {
				t.Helper()
				require.Equal(t, map[string]any{"cluster": "c1"}, original[0].InputConfig)
				require.Equal(t, 0, original[0].TimeoutSeconds)
			},
		},
		{
			name: "negative timeout rejected",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.TimeoutSeconds = -1
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].timeoutSeconds",
		},
		{
			name: "negative retry rejected",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.RetryCount = -1
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].retryCount",
		},
		{
			name: "error must not include inputConfig secret value",
			hooks: []model.ComponentHook{validBase(func(h *model.ComponentHook) {
				h.InputConfig = map[string]any{"url": "https://example.invalid", "token": "super-secret-token"}
				h.TemplateRef = "no-such-hook"
			})},
			componentType: "mysql",
			wantErr:       "hooks[0].templateRef",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := ConfigInput{
				Hooks:         cloneHooksForTest(tt.hooks),
				ComponentType: tt.componentType,
				Registry:      registry,
			}
			out, err := Normalize(input)
			if tt.wantErr != "" {
				require.Error(t, err)
				require.Contains(t, err.Error(), tt.wantErr)
				require.NotContains(t, err.Error(), "super-secret-token")
				require.Error(t, input.Validate())
				return
			}
			require.NoError(t, err)
			require.NoError(t, input.Validate())
			require.Equal(t, len(tt.wantHooks), len(out.Hooks))
			for i := range tt.wantHooks {
				require.Equal(t, tt.wantHooks[i].Name, out.Hooks[i].Name)
				require.Equal(t, tt.wantHooks[i].HookEvent, out.Hooks[i].HookEvent)
				require.Equal(t, tt.wantHooks[i].OrderIndex, out.Hooks[i].OrderIndex)
				require.Equal(t, tt.wantHooks[i].TemplateRef, out.Hooks[i].TemplateRef)
				require.Equal(t, tt.wantHooks[i].TimeoutSeconds, out.Hooks[i].TimeoutSeconds)
				require.Equal(t, tt.wantHooks[i].RetryCount, out.Hooks[i].RetryCount)
				require.Equal(t, tt.wantHooks[i].InputConfig, out.Hooks[i].InputConfig)
			}
			if tt.assertInput != nil {
				tt.assertInput(t, tt.hooks)
			}
			// deep copy: mutate output must not change input
			if len(out.Hooks) > 0 && out.Hooks[0].InputConfig != nil {
				out.Hooks[0].InputConfig["mutated"] = true
				require.NotContains(t, tt.hooks[0].InputConfig, "mutated")
			}
		})
	}
}

func TestRegisterBuiltinsAndBKSopsTemplate(t *testing.T) {
	registry := NewRegistry()
	require.NoError(t, RegisterBuiltins(registry))
	tpl := BuiltinBKSopsTemplate()
	require.Equal(t, "bksops-hook", tpl.Name)
	_, err := registry.Resolve("http-hook", "mysql", model.HookEventAfterCreate)
	require.NoError(t, err)
	_, err = registry.Resolve("bksops-hook", "mysql", model.HookEventAfterCreate)
	require.NoError(t, err)
}

func TestNormalizeBKSopsHookAcceptsContextInjectedBizID(t *testing.T) {
	registry := NewRegistry()
	require.NoError(t, RegisterBuiltins(registry))
	out, err := Normalize(ConfigInput{
		Hooks: []model.ComponentHook{{
			Name: "sops", HookEvent: model.HookEventAfterCreate, TemplateRef: "bksops-hook",
			InputConfig: map[string]any{
				"bk_biz_id":   "100",
				"template_id": "200",
				"constants": []any{
					map[string]any{"key": "cluster_id", "value": "e2e-cluster"},
				},
			},
		}},
		ComponentType: "mysql",
		Registry:      registry,
	})
	require.NoError(t, err, "x:contextInjections 注入的 bk_biz_id 与执行器字段必须可通过 schema 校验")
	require.Equal(t, "100", out.Hooks[0].InputConfig["bk_biz_id"])
	require.Equal(t, "200", out.Hooks[0].InputConfig["template_id"])
}

func TestNormalizeHTTPHookAllowsOperatorAndTokenExtensions(t *testing.T) {
	registry := NewRegistry()
	require.NoError(t, registry.Register(BuiltinHTTPTemplate()))
	out, err := Normalize(ConfigInput{
		Hooks: []model.ComponentHook{{
			Name: "notify", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook",
			InputConfig: map[string]any{
				"url":      "https://example.invalid/callback",
				"token":    "hook-token-canary",
				"operator": "hook-operator-canary",
				"headers": []any{
					map[string]any{"key": "Authorization", "value": "Bearer hook-header-canary"},
				},
			},
		}},
		ComponentType: "mysql",
		Registry:      registry,
	})
	require.NoError(t, err)
	require.Equal(t, "hook-token-canary", out.Hooks[0].InputConfig["token"])
	require.Equal(t, "hook-operator-canary", out.Hooks[0].InputConfig["operator"])
}

func TestDeepCopyMapFallbackAndValidateWrapper(t *testing.T) {
	registry := NewRegistry()
	require.NoError(t, registry.Register(BuiltinHTTPTemplate()))
	input := ConfigInput{
		Hooks: []model.ComponentHook{{
			Name: "x", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook",
			InputConfig: map[string]any{"url": "https://example.invalid", "headers": []any{
				map[string]any{"key": "X-A", "value": "1"},
			}},
		}},
		ComponentType: "mysql",
		Registry:      registry,
	}
	require.NoError(t, input.Validate())
	out, err := Normalize(input)
	require.NoError(t, err)
	headers := out.Hooks[0].InputConfig["headers"].([]any)
	require.Equal(t, "X-A", headers[0].(map[string]any)["key"])
	headers[0].(map[string]any)["key"] = "mutated"
	require.Equal(t, "X-A", input.Hooks[0].InputConfig["headers"].([]any)[0].(map[string]any)["key"])

	// empty hooks + nil registry still succeeds
	_, err = Normalize(ConfigInput{Hooks: nil, ComponentType: "mysql", Registry: nil})
	require.NoError(t, err)
}

func cloneHooksForTest(hooks []model.ComponentHook) []model.ComponentHook {
	if hooks == nil {
		return nil
	}
	out := make([]model.ComponentHook, len(hooks))
	for i, hook := range hooks {
		out[i] = hook
		if hook.InputConfig != nil {
			copied := make(map[string]any, len(hook.InputConfig))
			for k, v := range hook.InputConfig {
				copied[k] = v
			}
			out[i].InputConfig = copied
		}
	}
	return out
}
