package environment

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestValidateApplyCommittedConfigUsesInputConfigBaseline(t *testing.T) {
	t.Parallel()
	instance := &model.ComponentInstance{
		Name:              "mysql_main",
		InstanceType:      model.InstanceTypeManaged,
		InputConfig:       model.JSON(`{"ttl":600}`),
		DesiredConfig:     model.JSON(`{"ttl":900}`),
		HasPendingChanges: true,
		PendingChangeType: model.PendingChangeTypeConfigUpdate,
	}
	templateWithoutUpdateSchema := &model.ComponentTemplate{
		InputSchema: model.JSON(`{"type":"object","properties":{"ttl":{"type":"integer"}}}`),
	}

	_, err := validateApplyCommittedConfig(instance, templateWithoutUpdateSchema, model.JSON(`{"ttl":900}`))
	require.ErrorContains(t, err, "does not support")

	_, err = validateApplyCommittedConfig(instance, templateWithoutUpdateSchema, model.JSON(`{"ttl":600}`))
	require.NoError(t, err)
}

func TestValidateApplyManifestComponentsUsesMergedUpdateConfig(t *testing.T) {
	t.Parallel()
	instanceTypes, err := json.Marshal(map[string]any{
		model.InstanceTypeManaged: map[string]any{
			"lifecycle": map[string]any{
				"update": map[string]any{
					"inputSchema": map[string]any{
						"type": "object",
						"properties": map[string]any{
							"mutable":   map[string]any{"type": "string"},
							"immutable": map[string]any{"type": "string", "readOnly": true},
						},
					},
				},
			},
		},
	})
	require.NoError(t, err)
	template := &model.ComponentTemplate{
		TemplateID:    "tpl",
		ComponentType: "mysql",
		InputSchema:   model.JSON(`{"type":"object"}`),
		InstanceTypes: model.JSON(instanceTypes),
	}
	existing := &model.ComponentInstance{
		ComponentID:  "cmp",
		Name:         "mysql_main",
		TemplateID:   "tpl",
		InstanceType: model.InstanceTypeManaged,
		InputConfig:  model.JSON(`{"immutable":"keep","mutable":"old","server":"existing"}`),
	}
	manifest := &ApplyManifest{Components: []ApplyManifestComponent{{
		Name: "mysql_main", Provider: "system", InstanceType: model.InstanceTypeManaged,
		InputConfig: map[string]any{
			"immutable": "keep",
			"mutable":   "new",
			"server":    "existing",
		},
	}}}

	err = NewService().validateApplyManifestComponents(
		context.Background(), "",
		manifest,
		[]*model.ComponentInstance{existing},
		map[string]*model.ComponentTemplate{"mysql_main": template},
	)

	require.NoError(t, err)
	require.Equal(t, map[string]any{
		"immutable": "keep",
		"mutable":   "new",
		"server":    "existing",
	}, manifest.Components[0].InputConfig)
}

func TestValidateApplyManifestComponentsTreatsNonEmptyInputConfigAsCommitted(t *testing.T) {
	t.Parallel()
	instanceTypes, err := json.Marshal(map[string]any{
		model.InstanceTypeManaged: map[string]any{
			"lifecycle": map[string]any{
				"create": map[string]any{
					"inputSchema": map[string]any{
						"type": "object", "required": []any{"createOnly"},
						"properties": map[string]any{"createOnly": map[string]any{"type": "string"}},
					},
				},
				"update": map[string]any{
					"inputSchema": map[string]any{
						"type": "object", "required": []any{"mutable"},
						"properties": map[string]any{"mutable": map[string]any{"type": "string"}},
					},
				},
			},
		},
	})
	require.NoError(t, err)
	template := &model.ComponentTemplate{
		TemplateID: "tpl", ComponentType: "mysql", InstanceTypes: model.JSON(instanceTypes),
	}
	existing := &model.ComponentInstance{
		ComponentID: "cmp", Name: "mysql_main", TemplateID: "tpl",
		InstanceType: model.InstanceTypeManaged,
		InputConfig:  model.JSON(`{"createOnly":"historical","mutable":"old"}`),
	}
	manifest := &ApplyManifest{Components: []ApplyManifestComponent{{
		Name: "mysql_main", Provider: "system", InstanceType: model.InstanceTypeManaged,
		InputConfig: map[string]any{"mutable": "new"},
	}}}

	err = NewService().validateApplyManifestComponents(
		context.Background(), "",
		manifest,
		[]*model.ComponentInstance{existing},
		map[string]*model.ComponentTemplate{"mysql_main": template},
	)

	require.NoError(t, err)
}

func TestValidateApplyManifestComponentsWritesNormalizedHooksBackToPlanInput(t *testing.T) {
	registry := hooktemplate.NewRegistry()
	require.NoError(t, registry.Register(hooktemplate.BuiltinHTTPTemplate()))
	template := &model.ComponentTemplate{
		TemplateID: "tpl", Name: "mysql", Provider: "system", ComponentType: "mysql",
		InputSchema: model.JSON(`{"type":"object"}`),
	}
	manifest := &ApplyManifest{
		Metadata: ApplyManifestMetadata{Name: "demo"},
		Components: []ApplyManifestComponent{{
			Name: "mysql_main", ComponentRef: "mysql", Provider: "system",
			InstanceType: model.InstanceTypeManaged,
			Hooks: []ManifestHook{{
				Name: "notify", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook",
				InputConfig: map[string]any{"url": "https://example.invalid/hook"},
			}},
		}},
		ComponentsPresent: true,
	}
	svc := NewService(WithHookTemplateRegistry(registry))

	err := svc.validateApplyManifestComponents(
		context.Background(), "",
		manifest,
		nil,
		map[string]*model.ComponentTemplate{"mysql_main": template},
	)
	require.NoError(t, err)
	require.Equal(t, int32(300), manifest.Components[0].Hooks[0].TimeoutSeconds)
	require.Equal(t, "POST", manifest.Components[0].Hooks[0].InputConfig["method"])

	plan, err := buildApplyPlan(
		"space-1",
		manifest,
		&model.Environment{BaseModel: model.BaseModel{ID: 1}, Name: "demo"},
		nil,
		map[string]*model.ComponentTemplate{"mysql_main": template},
		map[string]model.JSON{"mysql_main": model.JSON(`[]`)},
	)
	require.NoError(t, err)
	require.JSONEq(t, `{
		"hooks":[{
			"name":"notify",
			"hookEvent":"afterCreate",
			"orderIndex":0,
			"templateRef":"http-hook",
			"inputConfig":{"url":"https://example.invalid/hook","method":"POST","headers":[]},
			"timeoutSeconds":300
		}]
	}`, string(plan.Creates[0].DesiredConfig))
}
