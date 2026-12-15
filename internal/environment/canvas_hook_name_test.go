package environment

import (
	"context"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestCanvasHookNameRequired(t *testing.T) {
	specs := []*pb.CanvasComponentSpec{{
		Hooks: []*pb.ComponentHookSpec{{
			Name:        "notify-after-create",
			HookEvent:   "afterCreate",
			TemplateRef: "http-hook",
		}},
	}}
	normalizeCanvasHooks(specs)
	hooks := componentHooksFromSpec(specs[0].Hooks)
	if len(hooks) != 1 || hooks[0].Name != "notify-after-create" {
		t.Fatalf("Canvas Hook name round-trip 失败: %#v", hooks)
	}

	missing := []*pb.CanvasComponentSpec{{Hooks: []*pb.ComponentHookSpec{{}}}}
	normalizeCanvasHooks(missing)
	if missing[0].Hooks[0].GetName() != "" {
		t.Fatalf("后端不得为缺失 name 自动生成: %q", missing[0].Hooks[0].GetName())
	}

	var legacy pb.ComponentHookSpec
	if err := protojson.Unmarshal([]byte(`{"hookId":"legacy"}`), &legacy); err == nil {
		t.Fatal("Canvas JSON 旧 hookId 应被拒绝")
	}
}

func TestNormalizeCanvasHooksDoesNotAutogenerateName(t *testing.T) {
	specs := []*pb.CanvasComponentSpec{{
		Hooks: []*pb.ComponentHookSpec{{HookEvent: model.HookEventAfterCreate}},
	}}
	normalizeCanvasHooks(specs)
	require.Equal(t, "", specs[0].Hooks[0].GetName())
}

func TestCanvasUsesSharedHookValidator(t *testing.T) {
	registry := hooktemplate.NewRegistry()
	require.NoError(t, registry.Register(hooktemplate.BuiltinHTTPTemplate()))

	input, err := structpb.NewStruct(map[string]any{"url": "https://example.invalid/callback"})
	require.NoError(t, err)

	t.Run("shared normalize applies defaults on validate", func(t *testing.T) {
		specs := []*pb.CanvasComponentSpec{{
			TemplateId: "tpl-mysql",
			Name:       "mysql",
			Hooks: []*pb.ComponentHookSpec{{
				Name:        "notify-after-create",
				HookEvent:   model.HookEventAfterCreate,
				TemplateRef: "http-hook",
				InputConfig: input,
			}},
		}}
		result := validateCanvasHooks(specs, map[string]string{"tpl-mysql": "mysql"}, registry)
		require.True(t, result.IsValid, "%v", result.Errors)
		require.Equal(t, int32(300), specs[0].Hooks[0].GetTimeoutSeconds())
		require.Equal(t, "POST", specs[0].Hooks[0].GetInputConfig().AsMap()["method"])
	})

	t.Run("cross event duplicate name rejected like shared validator", func(t *testing.T) {
		specs := []*pb.CanvasComponentSpec{{
			TemplateId: "tpl-mysql",
			Name:       "mysql",
			Hooks: []*pb.ComponentHookSpec{
				{
					Name: "dup", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook",
					InputConfig: input,
				},
				{
					Name: "dup", HookEvent: model.HookEventBeforeDelete, TemplateRef: "http-hook",
					InputConfig: input,
				},
			},
		}}
		result := validateCanvasHooks(specs, map[string]string{"tpl-mysql": "mysql"}, registry)
		require.False(t, result.IsValid)
		require.Contains(t, result.Errors[0].Message, "dup")
		require.Contains(t, result.Errors[0].Message, "hooks[")
	})

	t.Run("invalid name rejected with hooks index", func(t *testing.T) {
		specs := []*pb.CanvasComponentSpec{{
			TemplateId: "tpl-mysql",
			Name:       "mysql",
			Hooks: []*pb.ComponentHookSpec{{
				Name: "BadName", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook",
				InputConfig: input,
			}},
		}}
		result := validateCanvasHooks(specs, map[string]string{"tpl-mysql": "mysql"}, registry)
		require.False(t, result.IsValid)
		require.Contains(t, result.Errors[0].Message, "hooks[0].name")
	})

	t.Run("shared schema required field", func(t *testing.T) {
		specs := []*pb.CanvasComponentSpec{{
			TemplateId: "tpl-mysql",
			Name:       "mysql",
			Hooks: []*pb.ComponentHookSpec{{
				Name: "missing-url", HookEvent: model.HookEventAfterCreate, TemplateRef: "http-hook",
			}},
		}}
		result := validateCanvasHooks(specs, map[string]string{"tpl-mysql": "mysql"}, registry)
		require.False(t, result.IsValid)
		require.Contains(t, result.Errors[0].Message, "hooks[0].inputConfig")
	})
}

func TestListLifecycleHookTemplatesUsesRegistry(t *testing.T) {
	registry := hooktemplate.NewRegistry()
	require.NoError(t, hooktemplate.RegisterBuiltins(registry))
	sp := newMockSpaceStore()
	sp.spaces["space-hook"] = &model.Space{SpaceID: "space-hook"}
	svc := NewService(WithSpaceStore(sp), WithHookTemplateRegistry(registry))
	rsp, err := svc.ListLifecycleHookTemplates(context.Background(), &pb.ListLifecycleHookTemplatesRequest{
		SpaceId:       "space-hook",
		ComponentType: "mysql",
	})
	require.NoError(t, err)
	require.NotEmpty(t, rsp.Templates)
	names := map[string]bool{}
	for _, tpl := range rsp.Templates {
		names[tpl.GetName()] = true
	}
	require.True(t, names["http-hook"])
	require.True(t, names["bksops-hook"])

	var handlerRsp pb.ListLifecycleHookTemplatesResponse
	h := &Handler{svc: svc}
	require.NoError(t, h.ListLifecycleHookTemplates(context.Background(), &pb.ListLifecycleHookTemplatesRequest{
		SpaceId: "space-hook", ComponentType: "mysql",
	}, &handlerRsp))
	require.NotEmpty(t, handlerRsp.Templates)
}

func TestCanvasNodeDepInterfaceMethods(t *testing.T) {
	node := &CanvasNode{ID: "n1", Type: "mysql", Ref: "db"}
	require.Equal(t, "mysql", node.GetType())
	dep := &CanvasDep{ID: "d1", Ref: "up", Required: true}
	require.True(t, dep.IsRequired())
}

func TestHandlerOptionCoverage(t *testing.T) {
	_ = WithHandlerAuditHelper(nil)
	_ = WithHandlerSpaceBcsProjectStore(nil)
	_ = WithSpaceBcsProjectStore(nil)
}
