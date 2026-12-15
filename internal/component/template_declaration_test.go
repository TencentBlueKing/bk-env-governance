package component

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	componentStore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func mustStruct(t *testing.T, m map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(m)
	require.NoError(t, err)
	return s
}

func newTemplateDeclarationService(t *testing.T) (*Service, componentStore.ComponentTemplateStore) {
	t.Helper()
	db := testutil.SetupTestDB(t, &model.ComponentTemplate{})
	store := componentStore.NewMySQLComponentTemplateStore(db)
	return NewService(WithTemplateStore(store)), store
}

// clbSubResourceTypes 构造 CLB 的子资源层级：listener → rule → target_group → rs，
// 四层规则的 target_group 直接挂在 listener 下。
func clbSubResourceTypes(t *testing.T) []*pb.SubResourceTypeDefinition {
	return []*pb.SubResourceTypeDefinition{
		{Name: "listener", Title: "监听器"},
		{Name: "rule", Title: "转发规则", ParentTypes: []string{"listener"}},
		{Name: "target_group", Title: "目标组", ParentTypes: []string{"rule", "listener"}},
		{
			Name:        "rs",
			Title:       "后端服务",
			ParentTypes: []string{"target_group"},
			SpecSchema: mustStruct(t, map[string]any{
				"type": "object",
				"properties": map[string]any{
					"cloud_inst_id": map[string]any{"type": "string", "x-update": "immutable", "x-ref": "forbid"},
					"weight":        map[string]any{"type": "integer", "x-update": "in_place"},
				},
			}),
		},
	}
}

func clbPolicyContracts(t *testing.T) []*pb.PolicyContractDefinition {
	return []*pb.PolicyContractDefinition{
		{
			Field: "listeners",
			Title: "监听器",
			ItemSchema: mustStruct(t, map[string]any{
				"type": "object",
				"properties": map[string]any{
					"protocol": map[string]any{"type": "string"},
					"port":     map[string]any{"type": "integer"},
				},
			}),
			UniqueBy:         []string{"protocol", "port"},
			KeyFormat:        "{protocol}-{port}",
			SubResourceTypes: []string{"listener"},
		},
		{
			Field:            "rules",
			Title:            "转发规则",
			UniqueBy:         []string{"listener", "domain", "path"},
			KeyFormat:        "{listener}/{domain}{path}",
			SubResourceTypes: []string{"rule", "target_group", "rs"},
		},
	}
}

func clbInstanceTypes(t *testing.T) map[string]*pb.InstanceTypeDefinition {
	return map[string]*pb.InstanceTypeDefinition{
		"managed": {
			Title: "托管",
			SpecSchema: mustStruct(t, map[string]any{
				"type": "object",
				"properties": map[string]any{
					"cloud_vpc_id": map[string]any{"type": "string", "x-update": "immutable"},
					"name":         map[string]any{"type": "string"},
					"tags": map[string]any{
						"type":  "array",
						"x-key": "key",
						"items": map[string]any{"type": "object"},
					},
					"cert_key": map[string]any{"type": "string", "x-secret": true},
				},
			}),
		},
	}
}

// AC-001：模板声明 subResourceTypes 与 policyContracts 后，注册与读取均返回这些声明。
func TestRegisterTemplate_WithSubResourceDeclarations_ReturnsDeclarationsOnGet(t *testing.T) {
	svc, _ := newTemplateDeclarationService(t)
	ctx := context.Background()

	resp, err := svc.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		SpaceId:          "-",
		Name:             "clb",
		Version:          "1.0.0",
		Provider:         "system",
		ComponentType:    "clb",
		Layer:            "resource",
		InstanceTypes:    clbInstanceTypes(t),
		SubResourceTypes: clbSubResourceTypes(t),
		PolicyContracts:  clbPolicyContracts(t),
	})
	require.NoError(t, err)
	assert.Equal(t, "resource", resp.Template.Layer)
	assert.Len(t, resp.Template.SubResourceTypes, 4)
	assert.Len(t, resp.Template.PolicyContracts, 2)

	got, err := svc.GetTemplate(ctx, &pb.GetTemplateRequest{TemplateId: resp.Template.TemplateId})
	require.NoError(t, err)
	tpl := got.Template

	assert.Equal(t, "resource", tpl.Layer)
	require.Len(t, tpl.SubResourceTypes, 4)
	assert.Equal(t, "target_group", tpl.SubResourceTypes[2].Name)
	assert.Equal(t, []string{"rule", "listener"}, tpl.SubResourceTypes[2].ParentTypes)
	rsProps := tpl.SubResourceTypes[3].SpecSchema.AsMap()["properties"].(map[string]any)
	assert.Equal(t, "immutable", rsProps["cloud_inst_id"].(map[string]any)["x-update"])

	require.Len(t, tpl.PolicyContracts, 2)
	assert.Equal(t, "listeners", tpl.PolicyContracts[0].Field)
	assert.Equal(t, []string{"protocol", "port"}, tpl.PolicyContracts[0].UniqueBy)
	assert.Equal(t, "{protocol}-{port}", tpl.PolicyContracts[0].KeyFormat)
	assert.Equal(t, []string{"rule", "target_group", "rs"}, tpl.PolicyContracts[1].SubResourceTypes)

	specProps := tpl.InstanceTypes["managed"].SpecSchema.AsMap()["properties"].(map[string]any)
	assert.Equal(t, true, specProps["cert_key"].(map[string]any)["x-secret"])
	assert.Equal(t, "key", specProps["tags"].(map[string]any)["x-key"])
}

// AC-001 兼容性：未声明子资源与策略的存量模板注册与读取行为不变。
func TestRegisterTemplate_WithoutDeclarations_KeepsLegacyBehavior(t *testing.T) {
	svc, store := newTemplateDeclarationService(t)
	ctx := context.Background()

	resp, err := svc.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		SpaceId:       "-",
		Name:          "redis",
		Version:       "1.0.0",
		Provider:      "system",
		ComponentType: "redis",
		InputSchema:   mustStruct(t, map[string]any{"type": "object"}),
	})
	require.NoError(t, err)

	stored, err := store.GetByTemplateID(ctx, resp.Template.TemplateId)
	require.NoError(t, err)
	assert.Empty(t, stored.Layer)
	assert.Empty(t, stored.SubResourceTypes)
	assert.Empty(t, stored.PolicyContracts)

	got, err := svc.GetTemplate(ctx, &pb.GetTemplateRequest{TemplateId: resp.Template.TemplateId})
	require.NoError(t, err)
	assert.Empty(t, got.Template.Layer)
	assert.Nil(t, got.Template.SubResourceTypes)
	assert.Nil(t, got.Template.PolicyContracts)
	assert.Equal(t, "object", got.Template.InputSchema.AsMap()["type"])
}

func TestRegisterTemplate_PluginRegistration_PersistsDeclarations(t *testing.T) {
	svc, _ := newTemplateDeclarationService(t)
	ctx := context.Background()

	resp, err := svc.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		Name:          "mysql",
		Version:       "1.0.0",
		Provider:      "dbm",
		ComponentType: "mysql",
		Layer:         "component",
		SubResourceTypes: []*pb.SubResourceTypeDefinition{
			{Name: "account", Title: "账号"},
		},
		PolicyContracts: []*pb.PolicyContractDefinition{
			{
				Field:            "accounts",
				UniqueBy:         []string{"name"},
				KeyFormat:        "account/{name}",
				SubResourceTypes: []string{"account"},
				OutputSchema: mustStruct(t, map[string]any{
					"type": "object",
					"properties": map[string]any{
						"user":     map[string]any{"type": "string"},
						"password": map[string]any{"type": "string", "x-secret": true},
					},
				}),
			},
		},
	})
	require.NoError(t, err)

	got, err := svc.GetTemplate(ctx, &pb.GetTemplateRequest{TemplateId: resp.Template.TemplateId})
	require.NoError(t, err)
	assert.Equal(t, "component", got.Template.Layer)
	require.Len(t, got.Template.PolicyContracts, 1)
	outProps := got.Template.PolicyContracts[0].OutputSchema.AsMap()["properties"].(map[string]any)
	assert.Equal(t, true, outProps["password"].(map[string]any)["x-secret"])
}

func TestUpdateTemplate_UpdatesDeclarationsAndKeepsThemWhenOmitted(t *testing.T) {
	svc, _ := newTemplateDeclarationService(t)
	ctx := context.Background()

	resp, err := svc.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		SpaceId: "-", Name: "clb", Version: "1.0.0", Provider: "system", ComponentType: "clb",
	})
	require.NoError(t, err)
	templateID := resp.Template.TemplateId

	_, err = svc.UpdateTemplate(ctx, &pb.UpdateTemplateRequest{
		TemplateId:       templateID,
		Layer:            "resource",
		SubResourceTypes: clbSubResourceTypes(t),
		PolicyContracts:  clbPolicyContracts(t),
	})
	require.NoError(t, err)

	_, err = svc.UpdateTemplate(ctx, &pb.UpdateTemplateRequest{TemplateId: templateID, DisplayName: "CLB"})
	require.NoError(t, err)

	got, err := svc.GetTemplate(ctx, &pb.GetTemplateRequest{TemplateId: templateID})
	require.NoError(t, err)
	assert.Equal(t, "CLB", got.Template.DisplayName)
	assert.Equal(t, "resource", got.Template.Layer)
	assert.Len(t, got.Template.SubResourceTypes, 4)
	assert.Len(t, got.Template.PolicyContracts, 2)
}

func TestUpdateTemplate_InvalidDeclarations_Rejected(t *testing.T) {
	svc, _ := newTemplateDeclarationService(t)
	ctx := context.Background()

	resp, err := svc.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		SpaceId: "-", Name: "clb", Version: "1.0.0", Provider: "system", ComponentType: "clb",
		SubResourceTypes: clbSubResourceTypes(t),
	})
	require.NoError(t, err)

	_, err = svc.UpdateTemplate(ctx, &pb.UpdateTemplateRequest{
		TemplateId: resp.Template.TemplateId,
		PolicyContracts: []*pb.PolicyContractDefinition{
			{Field: "accounts", UniqueBy: []string{"name"}, SubResourceTypes: []string{"account"}},
		},
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "模板声明校验失败")
}

func TestRegisterTemplate_InvalidDeclarations_Rejected(t *testing.T) {
	validContract := func() *pb.PolicyContractDefinition {
		return &pb.PolicyContractDefinition{
			Field: "accounts", UniqueBy: []string{"name"}, SubResourceTypes: []string{"account"},
		}
	}
	account := &pb.SubResourceTypeDefinition{Name: "account"}

	cases := []struct {
		name      string
		layer     string
		subTypes  []*pb.SubResourceTypeDefinition
		contracts []*pb.PolicyContractDefinition
		instTypes map[string]*pb.InstanceTypeDefinition
		wantMsg   string
	}{
		{name: "非法 layer", layer: "infra", wantMsg: "layer"},
		{name: "子资源类型名为空", subTypes: []*pb.SubResourceTypeDefinition{{Name: ""}}, wantMsg: "子资源类型"},
		{name: "子资源类型名格式非法", subTypes: []*pb.SubResourceTypeDefinition{{Name: "Target-Group"}}, wantMsg: "Target-Group"},
		{
			name:     "子资源类型重复",
			subTypes: []*pb.SubResourceTypeDefinition{{Name: "rs"}, {Name: "rs"}},
			wantMsg:  "重复",
		},
		{
			name:     "上级类型未声明",
			subTypes: []*pb.SubResourceTypeDefinition{{Name: "rs", ParentTypes: []string{"target_group"}}},
			wantMsg:  "target_group",
		},
		{
			name: "上级类型成环",
			subTypes: []*pb.SubResourceTypeDefinition{
				{Name: "a", ParentTypes: []string{"b"}},
				{Name: "b", ParentTypes: []string{"a"}},
			},
			wantMsg: "环",
		},
		{
			name:      "策略字段名为空",
			subTypes:  []*pb.SubResourceTypeDefinition{account},
			contracts: []*pb.PolicyContractDefinition{{UniqueBy: []string{"name"}, SubResourceTypes: []string{"account"}}},
			wantMsg:   "field",
		},
		{
			name:      "策略字段重复",
			subTypes:  []*pb.SubResourceTypeDefinition{account},
			contracts: []*pb.PolicyContractDefinition{validContract(), validContract()},
			wantMsg:   "重复",
		},
		{
			name:      "策略未声明唯一键",
			subTypes:  []*pb.SubResourceTypeDefinition{account},
			contracts: []*pb.PolicyContractDefinition{{Field: "accounts", SubResourceTypes: []string{"account"}}},
			wantMsg:   "uniqueBy",
		},
		{
			name:      "策略未声明展开的子资源类型",
			subTypes:  []*pb.SubResourceTypeDefinition{account},
			contracts: []*pb.PolicyContractDefinition{{Field: "accounts", UniqueBy: []string{"name"}}},
			wantMsg:   "subResourceTypes",
		},
		{
			name:      "策略展开未声明的子资源类型",
			contracts: []*pb.PolicyContractDefinition{validContract()},
			wantMsg:   "account",
		},
		{
			name:     "唯一键字段不在条目结构中",
			subTypes: []*pb.SubResourceTypeDefinition{account},
			contracts: []*pb.PolicyContractDefinition{{
				Field:            "accounts",
				UniqueBy:         []string{"user"},
				SubResourceTypes: []string{"account"},
				ItemSchema: &structpb.Struct{Fields: map[string]*structpb.Value{
					"properties": structpb.NewStructValue(&structpb.Struct{Fields: map[string]*structpb.Value{
						"name": structpb.NewStructValue(&structpb.Struct{}),
					}}),
				}},
			}},
			wantMsg: "user",
		},
		{
			name: "x-update 取值非法",
			instTypes: map[string]*pb.InstanceTypeDefinition{"managed": {SpecSchema: &structpb.Struct{Fields: map[string]*structpb.Value{
				"properties": structpb.NewStructValue(&structpb.Struct{Fields: map[string]*structpb.Value{
					"vpc": structpb.NewStructValue(&structpb.Struct{Fields: map[string]*structpb.Value{
						"x-update": structpb.NewStringValue("replace"),
					}}),
				}}),
			}}}},
			wantMsg: "x-update",
		},
		{
			name: "x-secret 非布尔",
			subTypes: []*pb.SubResourceTypeDefinition{{Name: "account", SpecSchema: &structpb.Struct{Fields: map[string]*structpb.Value{
				"x-secret": structpb.NewStringValue("yes"),
			}}}},
			wantMsg: "x-secret",
		},
		{
			name:     "x-ref 取值非法",
			subTypes: []*pb.SubResourceTypeDefinition{account},
			contracts: []*pb.PolicyContractDefinition{{
				Field: "accounts", UniqueBy: []string{"name"}, SubResourceTypes: []string{"account"},
				ItemSchema: &structpb.Struct{Fields: map[string]*structpb.Value{
					"items": structpb.NewListValue(&structpb.ListValue{Values: []*structpb.Value{
						structpb.NewStructValue(&structpb.Struct{Fields: map[string]*structpb.Value{
							"x-ref": structpb.NewStringValue("allow"),
						}}),
					}}),
				}},
			}},
			wantMsg: "x-ref",
		},
		{
			name: "x-key 为空",
			instTypes: map[string]*pb.InstanceTypeDefinition{"managed": {SpecSchema: &structpb.Struct{Fields: map[string]*structpb.Value{
				"x-key": structpb.NewStringValue(""),
			}}}},
			wantMsg: "x-key",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _ := newTemplateDeclarationService(t)
			_, err := svc.RegisterTemplate(context.Background(), &pb.RegisterTemplateRequest{
				SpaceId:          "-",
				Name:             "clb",
				Version:          "1.0.0",
				Provider:         "system",
				ComponentType:    "clb",
				Layer:            tc.layer,
				SubResourceTypes: tc.subTypes,
				PolicyContracts:  tc.contracts,
				InstanceTypes:    tc.instTypes,
			})
			require.Error(t, err)
			assert.Equal(t, codes.InvalidArgument, status.Code(err))
			assert.Contains(t, err.Error(), "模板声明校验失败")
			assert.Contains(t, err.Error(), tc.wantMsg)
		})
	}
}

func TestRegisterTemplate_PluginRegistration_InvalidDeclarationsRejected(t *testing.T) {
	svc, _ := newTemplateDeclarationService(t)
	_, err := svc.RegisterTemplate(context.Background(), &pb.RegisterTemplateRequest{
		Name: "mysql", Version: "1.0.0", Provider: "dbm", ComponentType: "mysql",
		Layer: "platform",
	})
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "模板声明校验失败")
}
