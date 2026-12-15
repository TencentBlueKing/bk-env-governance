// Package component provides package functionality.
package component

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestCreateInstance_Validation(t *testing.T) {
	ctx := context.Background()
	s := NewService()

	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{})
	assert.ErrorIs(t, err, ErrInstanceNameRequired)

	_, err = s.CreateInstance(ctx, &pb.CreateInstanceRequest{Name: "bad name", TemplateId: "t", SpaceId: "s"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "CMP-VAL-010")

	_, err = s.CreateInstance(ctx, &pb.CreateInstanceRequest{Name: "_mysql", SpaceId: "s"})
	assert.ErrorIs(t, err, ErrInstanceNameInvalid)

	_, err = s.CreateInstance(ctx, &pb.CreateInstanceRequest{Name: "_mysql", TemplateId: "t"})
	assert.ErrorIs(t, err, ErrInstanceNameInvalid)
}

func TestCreateInstance_NameMustStartWithLetter(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "s").Return(&model.Space{SpaceID: "s"}, nil).Maybe()
	tplS.On("GetByTemplateID", mock.Anything, "t").Return(publishedTemplate("t"), nil).Maybe()
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Maybe()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s", 1).Return(nil).Maybe()

	tests := []string{
		"_mysql",
		"1mysql",
	}

	for _, name := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{Name: name, TemplateId: "t", SpaceId: "s"})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "CMP-VAL-010")
		})
	}
}

func TestCreateInstance_AllowsNamesStartingWithLetterThenLettersDigitsOrUnderscores(t *testing.T) {
	ctx := context.Background()
	tests := []string{"mysql_k8s", "Mysql1", "Mysql_1"}

	for _, name := range tests {
		t.Run(name, func(t *testing.T) {
			tplS := new(mockTemplateStore)
			inst := new(mockInstanceStore)
			sp := new(mockSpaceStore)
			s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))

			sp.On("GetBySpaceID", mock.Anything, "s").Return(&model.Space{SpaceID: "s"}, nil).Once()
			tplS.On("GetByTemplateID", mock.Anything, "t").Return(publishedTemplate("t"), nil).Once()
			inst.On("ExistsSpaceScopedName", mock.Anything, "s", name).Return(false, nil).Once()
			inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Once()
			sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s", 1).Return(nil).Once()

			resp, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{Name: name, TemplateId: "t", SpaceId: "s"})
			require.NoError(t, err)
			assert.Equal(t, name, resp.Instance.Name)
		})
	}
}

func TestCreateInstance_RejectsHyphenatedName(t *testing.T) {
	ctx := context.Background()
	s := NewService()
	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{Name: "mysql-k8s", TemplateId: "t", SpaceId: "s"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "CMP-VAL-010")
}

func TestImportInstance_NameMustStartWithLetter(t *testing.T) {
	ctx := context.Background()
	s := NewService()
	externalInfo, _ := structpb.NewStruct(map[string]any{"id": "ext-1"})

	_, err := s.ImportInstance(ctx, &pb.ImportInstanceRequest{
		Name:         "mysql ks",
		TemplateId:   "t",
		SpaceId:      "s",
		ExternalInfo: externalInfo,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "CMP-VAL-010")
}

func TestImportInstance_AllowsNamesStartingWithLetterThenLettersDigitsOrUnderscores(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp))
	externalInfo, _ := structpb.NewStruct(map[string]any{"id": "ext-1"})

	sp.On("GetBySpaceID", mock.Anything, "s").Return(&model.Space{SpaceID: "s"}, nil).Once()
	tplS.On("GetByTemplateID", mock.Anything, "t").Return(publishedTemplate("t"), nil).Once()
	inst.On("ExistsSpaceScopedName", mock.Anything, "s", "mysql_k8s").Return(false, nil).Once()
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Once()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s", 1).Return(nil).Once()

	resp, err := s.ImportInstance(ctx, &pb.ImportInstanceRequest{
		Name:         "mysql_k8s",
		TemplateId:   "t",
		SpaceId:      "s",
		ExternalInfo: externalInfo,
	})
	require.NoError(t, err)
	assert.Equal(t, "mysql_k8s", resp.Instance.Name)
}

func TestCreateInstance_SpaceAndTemplate(t *testing.T) {
	ctx := context.Background()
	tpl := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithTemplateStore(tpl), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(nil, nil).Once()
	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{Name: "mysql_k8s", TemplateId: "tpl-x", SpaceId: "s1"})
	assert.ErrorIs(t, err, ErrSpaceNotFound)

	sp.On("GetBySpaceID", mock.Anything, "s2").Return(&model.Space{SpaceID: "s2"}, nil).Once()
	tpl.On("GetByTemplateID", mock.Anything, "tpl-x").Return(nil, nil).Once()
	_, err = s.CreateInstance(ctx, &pb.CreateInstanceRequest{Name: "mysql_k8s", TemplateId: "tpl-x", SpaceId: "s2"})
	assert.ErrorIs(t, err, ErrTemplateNotFound)

	draft := publishedTemplate("tpl-d")
	draft.Status = model.StatusDraft
	sp.On("GetBySpaceID", mock.Anything, "s3").Return(&model.Space{SpaceID: "s3"}, nil).Once()
	tpl.On("GetByTemplateID", mock.Anything, "tpl-d").Return(draft, nil).Once()
	_, err = s.CreateInstance(ctx, &pb.CreateInstanceRequest{Name: "mysql_k8s", TemplateId: "tpl-d", SpaceId: "s3"})
	assert.ErrorIs(t, err, ErrTemplateNotPublished)
}

func TestCreateInstance_WithEnvironment_Success(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	sp.On("GetBySpaceID", mock.Anything, "s4").Return(&model.Space{SpaceID: "s4"}, nil)
	env := &model.Environment{BaseModel: model.BaseModel{ID: 42}, EnvironmentID: "env-42"}
	en.On("GetByEnvironmentID", mock.Anything, "env-42").Return(env, nil)
	pt := publishedTemplate("tpl-ok")
	tplS.On("GetByTemplateID", mock.Anything, "tpl-ok").Return(pt, nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(42), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	var created *model.ComponentInstance
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Run(func(args mock.Arguments) {
		created = args.Get(1).(*model.ComponentInstance)
	}).Return(nil).Once()
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s4", 1).Return(nil)
	en.On("UpdateComponentCount", mock.Anything, uint64(42), 1).Return(nil)

	cfg, _ := structpb.NewStruct(map[string]any{})
	resp, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "mysql_k8s", TemplateId: "tpl-ok", SpaceId: "s4", EnvironmentId: "env-42", InputConfig: cfg,
	})
	assert.NoError(t, err)
	assert.NotEmpty(t, resp.Instance.ComponentId)
	require.NotNil(t, created)
	assert.Empty(t, resp.Instance.ComponentRef)
}

func TestCreateInstance_DuplicateNameInEnvironment(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	sp.On("GetBySpaceID", mock.Anything, "s5").Return(&model.Space{SpaceID: "s5"}, nil)
	env := &model.Environment{BaseModel: model.BaseModel{ID: 7}, EnvironmentID: "env-7"}
	en.On("GetByEnvironmentID", mock.Anything, "env-7").Return(env, nil)
	pt := publishedTemplate("tpl-dup")
	tplS.On("GetByTemplateID", mock.Anything, "tpl-dup").Return(pt, nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(7), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{
			{
				BaseModel:   model.BaseModel{ID: 1},
				ComponentID: "cmp-existing-1",
				Name:        "mysql_k8s",
			},
		}, int64(1), nil)

	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "mysql_k8s", TemplateId: "tpl-dup", SpaceId: "s5", EnvironmentId: "env-7",
	})
	assert.ErrorIs(t, err, ErrInstanceNameExists)
}

func TestCreateInstance_WithDeps_BuildsGraph(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	sp.On("GetBySpaceID", mock.Anything, "s6").Return(&model.Space{SpaceID: "s6"}, nil)
	env := &model.Environment{BaseModel: model.BaseModel{ID: 99}, EnvironmentID: "env-99"}
	en.On("GetByEnvironmentID", mock.Anything, "env-99").Return(env, nil)
	pt := publishedTemplate("tpl-dep")
	tplS.On("GetByTemplateID", mock.Anything, "tpl-dep").Return(pt, nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(99), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{
			{
				ComponentID: "other", Name: "mysql-upstream", ComponentType: "mysql", SpaceID: "s6", EnvironmentID: &env.ID,
			},
		}, int64(1), nil).Maybe()
	depEnvID := uint64(99)
	otherNode := &model.ComponentInstance{
		ComponentID: "other", ComponentType: "mysql", SpaceID: "s6", EnvironmentID: &depEnvID,
	}
	inst.On("ListBySpace", mock.Anything, "s6", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == uint64(99)
	})).Return([]*model.ComponentInstance{otherNode}, int64(1), nil)
	inst.On("ListSpaceScoped", mock.Anything, "s6", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("GetByComponentID", mock.Anything, "other").Return(otherNode, nil)
	inst.On("ListByComponentIDs", mock.Anything, mock.MatchedBy(func(ids []string) bool {
		return len(ids) == 1 && ids[0] == "other"
	})).Return([]*model.ComponentInstance{otherNode}, nil)
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s6", 1).Return(nil)
	en.On("UpdateComponentCount", mock.Anything, uint64(99), 1).Return(nil)

	cfg, _ := structpb.NewStruct(map[string]any{})
	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "mysql_k8s", TemplateId: "tpl-dep", SpaceId: "s6", EnvironmentId: "env-99",
		InputConfig: cfg,
		Dependencies: []*pb.ComponentDependency{
			{ComponentId: "other", ComponentRef: "other", IsRequired: true},
		},
	})
	assert.NoError(t, err)
}

func TestGetInstance(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	_, err := s.GetInstance(ctx, &pb.GetInstanceRequest{})
	assert.ErrorIs(t, err, ErrInvalidID)

	inst.On("GetByComponentID", mock.Anything, "c1").Return(nil, nil).Once()
	_, err = s.GetInstance(ctx, &pb.GetInstanceRequest{ComponentId: "c1"})
	assert.ErrorIs(t, err, ErrInstanceNotFound)

	m := &model.ComponentInstance{BaseModel: model.BaseModel{ID: 1}, ComponentID: "c1", Name: "n"}
	inst.On("GetByComponentID", mock.Anything, "c1").Return(m, nil).Once()
	resp, err := s.GetInstance(ctx, &pb.GetInstanceRequest{ComponentId: "c1"})
	assert.NoError(t, err)
	assert.Equal(t, "c1", resp.Instance.ComponentId)
}

func TestUpdateInstance_RequiresTransactionalStore(t *testing.T) {
	ctx := context.Background()
	baseStore := new(mockInstanceStore)
	storeWithoutTransaction := struct {
		componentstore.ComponentInstanceStore
	}{ComponentInstanceStore: baseStore}
	s := NewService(WithInstanceStore(storeWithoutTransaction))
	existing := &model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 1},
		ComponentID: "component-1",
		DisplayName: "before",
	}
	baseStore.On("GetByComponentID", mock.Anything, "component-1").Return(existing, nil).Maybe()
	baseStore.On("Update", mock.Anything, mock.Anything).Return(nil).Maybe()

	_, err := s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "component-1",
		DisplayName: "after",
	})

	require.Equal(t, codes.Internal, status.Code(err))
	baseStore.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestUpdateInstance_MirrorComponentRefToName(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst))

	envID := uint64(3)
	existing := &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 5},
		ComponentID:       "cid",
		EnvironmentID:     &envID,
		TemplateID:        "tpl-1",
		ComponentType:     "mysql",
		Name:              "mysql_name",
		Provider:          "sys",
		InputConfig:       nil,
		DesiredConfig:     nil,
		HasPendingChanges: false,
	}
	inst.On("GetByComponentID", mock.Anything, "cid").Return(existing, nil)
	tplS.On("GetByTemplateID", mock.Anything, "tpl-1").Return(publishedTemplate("tpl-1"), nil)
	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Run(func(args mock.Arguments) {
		saved = args.Get(1).(*model.ComponentInstance)
	}).Return(nil).Once()

	resp, err := s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "cid",
	})
	assert.NoError(t, err)
	require.NotNil(t, saved)
	assert.Empty(t, resp.Instance.ComponentRef)
}

// 首次部署失败（InputConfig 仍为 nil）后修改配置重试，应保持 PendingChangeType=add，避免走 update 插件路径。
func TestUpdateInstance_PendingChangeTypeRemainsAddWhenInputConfigNil(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst))

	existing := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 5},
		ComponentID:   "cid-fail",
		TemplateID:    "tpl-1",
		ComponentType: "mysql",
		InputConfig:   nil,
		DesiredConfig: model.JSON(`{"k":1}`),
	}
	inst.On("GetByComponentID", mock.Anything, "cid-fail").Return(existing, nil)
	tplNoSchema := publishedTemplate("tpl-1")
	tplNoSchema.InputSchema = nil
	tplS.On("GetByTemplateID", mock.Anything, "tpl-1").Return(tplNoSchema, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Run(func(args mock.Arguments) {
		saved = args.Get(1).(*model.ComponentInstance)
	}).Return(nil)

	cfg, _ := structpb.NewStruct(map[string]any{"k": float64(2)})
	_, err := s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "cid-fail", InputConfig: cfg,
	})
	require.NoError(t, err)
	require.NotNil(t, saved)
	assert.Equal(t, model.PendingChangeTypeAdd, saved.PendingChangeType)
	assert.True(t, saved.HasPendingChanges)
}

func TestUpdateInstance_PendingChangeTypeConfigUpdateWhenInputConfigPresent(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst))

	existing := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 6},
		ComponentID:   "cid-dep",
		TemplateID:    "tpl-1",
		ComponentType: "mysql",
		InputConfig:   model.JSON(`{"k":1}`),
	}
	inst.On("GetByComponentID", mock.Anything, "cid-dep").Return(existing, nil)
	tplNoSchema2 := publishedTemplate("tpl-1")
	tplNoSchema2.InputSchema = nil
	tplS.On("GetByTemplateID", mock.Anything, "tpl-1").Return(tplNoSchema2, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Run(func(args mock.Arguments) {
		saved = args.Get(1).(*model.ComponentInstance)
	}).Return(nil)

	cfg, _ := structpb.NewStruct(map[string]any{"k": float64(2)})
	_, err := s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "cid-dep", InputConfig: cfg,
	})
	require.NoError(t, err)
	require.NotNil(t, saved)
	assert.Equal(t, model.PendingChangeTypeConfigUpdate, saved.PendingChangeType)
}

func TestUpdateInstance_CommittedRejectsChangedInputConfig(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	existing := &model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 7},
		ComponentID: "cid-locked",
		Name:        "mysql",
		InputConfig: model.JSON(`{"port":3306}`),
		Metadata:    model.JSON(`{"retry_control":{"create_committed":true}}`),
	}
	inst.On("GetByComponentID", mock.Anything, "cid-locked").Return(existing, nil)

	cfg, _ := structpb.NewStruct(map[string]any{"port": float64(3307)})
	_, err := s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "cid-locked",
		InputConfig: cfg,
	})
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.FailedPrecondition, st.Code())
	assert.Contains(t, st.Message(), "不支持编辑配置")
	inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestUpdateInstance_CommittedRejectsNestedHooks(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	existing := &model.ComponentInstance{
		BaseModel:   model.BaseModel{ID: 7},
		ComponentID: "cid-hook-only",
		Name:        "mysql",
		InputConfig: model.JSON(`{"port":3306}`),
		Metadata:    model.JSON(`{"retry_control":{"create_committed":true}}`),
	}
	inst.On("GetByComponentID", mock.Anything, "cid-hook-only").Return(existing, nil)

	cfg, _ := structpb.NewStruct(map[string]any{
		"port": float64(3306),
		"hooks": []any{
			map[string]any{
				"name":           "hk-notify",
				"hookEvent":      model.HookEventAfterCreate,
				"orderIndex":     float64(0),
				"templateRef":    "http-hook",
				"inputConfig":    map[string]any{"url": "https://example.com/callback"},
				"required":       true,
				"timeoutSeconds": float64(15),
				"retryCount":     float64(1),
			},
		},
	})
	_, err := s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "cid-hook-only",
		InputConfig: cfg,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "inputConfig.hooks")
	inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
}

func TestUpdateInstance_HooksOnlyPreservesEffectiveResourceConfig(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	registry := hooktemplate.NewRegistry()
	require.NoError(t, registry.Register(hooktemplate.BuiltinHTTPTemplate()))
	s := NewService(WithInstanceStore(inst), WithHookTemplateRegistry(registry))

	existing := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 9},
		ComponentID:   "cid-hooks-only",
		Name:          "cluster",
		ComponentType: "cluster",
		InputConfig: model.JSON(`{
			"cluster_id":"BCS-K8S-15967",
			"provider":"system",
			"hooks":[{
				"name":"old-hook",
				"hookEvent":"afterUpdate",
				"templateRef":"http-hook",
				"inputConfig":{"url":"https://example.invalid/old"}
			}]
		}`),
		Metadata: model.JSON(`{"retry_control":{"create_committed":true}}`),
	}
	inst.On("GetByComponentID", mock.Anything, "cid-hooks-only").Return(existing, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).
		Run(func(args mock.Arguments) {
			saved = args.Get(1).(*model.ComponentInstance)
		}).
		Return(nil)

	hookInput, err := structpb.NewStruct(map[string]any{"url": "https://example.invalid/new"})
	require.NoError(t, err)
	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "cid-hooks-only",
		Hooks: []*pb.ComponentHookSpec{{
			Name:           "new-hook",
			HookEvent:      model.HookEventAfterUpdate,
			TemplateRef:    "http-hook",
			InputConfig:    hookInput,
			TimeoutSeconds: 30,
		}},
	})
	require.NoError(t, err)
	require.NotNil(t, saved)
	var desired map[string]any
	require.NoError(t, json.Unmarshal(saved.DesiredConfig, &desired))
	assert.Equal(t, "BCS-K8S-15967", desired["cluster_id"])
	assert.Equal(t, "system", desired["provider"])
	hooks, ok := desired["hooks"].([]any)
	require.True(t, ok)
	require.Len(t, hooks, 1)
	hook, ok := hooks[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "new-hook", hook["name"])
	assert.Equal(t, model.HookEventAfterUpdate, hook["hookEvent"])
	assert.Equal(t, model.PendingChangeTypeConfigUpdate, saved.PendingChangeType)
	assert.True(t, saved.HasPendingChanges)
}

func TestUpdateInstance_CommittedAllowsUpdateSchemaFields(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	registry := hooktemplate.NewRegistry()
	require.NoError(t, registry.Register(hooktemplate.BuiltinHTTPTemplate()))
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithHookTemplateRegistry(registry))

	existing := &model.ComponentInstance{
		BaseModel:    model.BaseModel{ID: 8},
		ComponentID:  "cid-updatable",
		Name:         "udns",
		TemplateID:   "tpl-udns",
		InstanceType: "managed",
		InputConfig: model.JSON(`{"base_domain":"example.com","sub_domain":"api","operator":"old",` +
			`"hooks":[{"name":"hk-notify","hookEvent":"afterUpdate","orderIndex":0,"templateRef":"http-hook",` +
			`"inputConfig":{"url":"https://example.com/callback"},"required":true,"timeoutSeconds":15,"retryCount":1}]}`),
		DesiredConfig: model.JSON(`{"base_domain":"example.com","sub_domain":"api","operator":"old",` +
			`"hooks":[{"name":"hk-notify","hookEvent":"afterUpdate","orderIndex":0,"templateRef":"http-hook",` +
			`"inputConfig":{"url":"https://example.com/callback"},"required":true,"timeoutSeconds":15,"retryCount":1}]}`),
		Metadata: model.JSON(`{"retry_control":{"create_committed":true}}`),
	}
	inst.On("GetByComponentID", mock.Anything, "cid-updatable").Return(existing, nil)

	instanceTypes, err := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"update": map[string]any{
					"inputSchema": map[string]any{
						"type":     "object",
						"required": []string{"operator"},
						"properties": map[string]any{
							"base_domain": map[string]any{"type": "string", "readOnly": true},
							"sub_domain":  map[string]any{"type": "string", "readOnly": true},
							"operator":    map[string]any{"type": "string"},
						},
					},
				},
			},
		},
	})
	require.NoError(t, err)
	tpl := publishedTemplate("tpl-udns")
	tpl.InstanceTypes = model.JSON(instanceTypes)
	tplS.On("GetByTemplateID", mock.Anything, "tpl-udns").Return(tpl, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Run(func(args mock.Arguments) {
		saved = args.Get(1).(*model.ComponentInstance)
	}).Return(nil)

	cfg, err := structpb.NewStruct(map[string]any{
		"base_domain": "example.com",
		"sub_domain":  "api",
		"operator":    "new",
	})
	require.NoError(t, err)

	hookInput, err := structpb.NewStruct(map[string]any{"url": "https://example.com/callback"})
	require.NoError(t, err)
	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "cid-updatable",
		InputConfig: cfg,
		// 顶层 hooks 为最终集合；需显式重提，omitted 会清空。
		Hooks: []*pb.ComponentHookSpec{{
			Name: "hk-notify", HookEvent: model.HookEventAfterUpdate, TemplateRef: "http-hook",
			InputConfig: hookInput, Required: true, TimeoutSeconds: 15, RetryCount: 1,
		}},
	})
	require.NoError(t, err)
	require.NotNil(t, saved)
	assert.Contains(t, string(saved.DesiredConfig), `"name":"hk-notify"`)
	assert.Contains(t, string(saved.DesiredConfig), `"operator":"new"`)
	assert.True(t, saved.HasPendingChanges)
	assert.Equal(t, model.PendingChangeTypeConfigUpdate, saved.PendingChangeType)
}

func TestUpdateInstance_CommittedIgnoresSubmittedFieldsOutsideUpdateSchema(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst))

	existing := &model.ComponentInstance{
		BaseModel:    model.BaseModel{ID: 9},
		ComponentID:  "cid-deployment",
		Name:         "deployment",
		TemplateID:   "tpl-deployment",
		InstanceType: "managed",
		InputConfig: model.JSON(
			`{"cluster_id":"BCS-K8S-00001","namespace":"default","name":"web","image":"nginx:1.20","replicas":1}`,
		),
		Metadata: model.JSON(`{"retry_control":{"create_committed":true}}`),
	}
	inst.On("GetByComponentID", mock.Anything, "cid-deployment").Return(existing, nil)

	instanceTypes, err := json.Marshal(map[string]any{
		"managed": map[string]any{
			"lifecycle": map[string]any{
				"update": map[string]any{
					"inputSchema": map[string]any{
						"type":     "object",
						"required": []string{"image"},
						"properties": map[string]any{
							"image":    map[string]any{"type": "string"},
							"replicas": map[string]any{"type": "integer"},
						},
					},
				},
			},
		},
	})
	require.NoError(t, err)
	tpl := publishedTemplate("tpl-deployment")
	tpl.InstanceTypes = model.JSON(instanceTypes)
	tplS.On("GetByTemplateID", mock.Anything, "tpl-deployment").Return(tpl, nil)

	var saved *model.ComponentInstance
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Run(func(args mock.Arguments) {
		saved = args.Get(1).(*model.ComponentInstance)
	}).Return(nil)

	cfg, err := structpb.NewStruct(map[string]any{
		"cluster_id": "",
		"namespace":  "",
		"name":       "",
		"image":      "nginx:1.21",
		"replicas":   float64(2),
	})
	require.NoError(t, err)

	_, err = s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "cid-deployment",
		InputConfig: cfg,
	})
	require.NoError(t, err)
	require.NotNil(t, saved)
	assert.JSONEq(
		t,
		`{"cluster_id":"BCS-K8S-00001","namespace":"default","name":"web","image":"nginx:1.21","replicas":2}`,
		string(saved.DesiredConfig),
	)
	assert.True(t, saved.HasPendingChanges)
	assert.Equal(t, model.PendingChangeTypeConfigUpdate, saved.PendingChangeType)
}

func TestDeleteInstance(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	err := s.DeleteInstance(ctx, &pb.DeleteInstanceRequest{})
	assert.ErrorIs(t, err, ErrInvalidID)

	inst.On("GetByComponentID", mock.Anything, "x").Return(nil, nil).Once()
	err = s.DeleteInstance(ctx, &pb.DeleteInstanceRequest{ComponentId: "x"})
	assert.ErrorIs(t, err, ErrInstanceNotFound)

	pendingEnvID := uint64(1)
	pending := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 1}, ComponentID: "p1", EnvironmentID: &pendingEnvID,
		HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove,
	}
	inst.On("GetByComponentID", mock.Anything, "p1").Return(pending, nil).Once()
	assert.NoError(t, s.DeleteInstance(ctx, &pb.DeleteInstanceRequest{ComponentId: "p1"}))

	envID := uint64(2)
	normal := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 2}, ComponentID: "p2",
		SpaceID: "s", EnvironmentID: &envID, ComponentType: "mysql",
	}
	inst.On("GetByComponentID", mock.Anything, "p2").Return(normal, nil)
	inst.On("ListBySpace", mock.Anything, "s", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == envID
	})).Return([]*model.ComponentInstance{normal}, int64(1), nil)
	inst.On("ListSpaceScoped", mock.Anything, "s", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("MarkForRemoval", mock.Anything, uint64(2), mock.Anything).Return(nil)
	assert.NoError(t, s.DeleteInstance(ctx, &pb.DeleteInstanceRequest{ComponentId: "p2"}))
}

func TestListInstances(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	_, err := s.ListInstances(ctx, &pb.ListInstancesRequest{})
	assert.ErrorIs(t, err, ErrSpaceRequired)

	sp.On("GetBySpaceID", mock.Anything, "sx").Return(nil, nil).Once()
	_, err = s.ListInstances(ctx, &pb.ListInstancesRequest{SpaceId: "sx"})
	assert.ErrorIs(t, err, ErrSpaceNotFound)

	sp.On("GetBySpaceID", mock.Anything, "sy").Return(&model.Space{SpaceID: "sy"}, nil)
	env := &model.Environment{BaseModel: model.BaseModel{ID: 8}, EnvironmentID: "e8"}
	en.On("GetByEnvironmentID", mock.Anything, "e8").Return(env, nil)
	inst.On("ListBySpace", mock.Anything, "sy", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == uint64(8)
	})).Return([]*model.ComponentInstance{{BaseModel: model.BaseModel{ID: 1}, ComponentID: "c"}}, int64(1), nil)

	resp, err := s.ListInstances(ctx, &pb.ListInstancesRequest{
		SpaceId:       "sy",
		EnvironmentId: "e8",
		Page:          1,
		PageSize:      5,
		Category:      "c",
		Status:        "running",
		Keyword:       "k",
		TemplateId:    "t",
	})
	assert.NoError(t, err)
	assert.Equal(t, int32(1), resp.Total)
}

// TestListInstances_KeywordFiltersNameByEquality 锁定 keyword 的等值语义：
// Store 对 Filters 做等值匹配，因此 keyword 是组件名精确匹配而非模糊搜索。
// bkenv CLI 的 `get components --name` 依赖这一语义（其 help 与文档写明「精确匹配」），
// 若改为模糊搜索，CLI 语义会静默变化。
func TestListInstances_KeywordFiltersNameByEquality(t *testing.T) {
	ctx := context.Background()
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
	inst.On("ListBySpace", mock.Anything, "s1", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["name"] == "rainbow-app-demo" &&
			o.Filters["component_type"] == "rainbow_app" &&
			o.Filters["environment_id"] == nil
	})).Return([]*model.ComponentInstance{{BaseModel: model.BaseModel{ID: 1}, ComponentID: "c1"}}, int64(1), nil)

	resp, err := s.ListInstances(ctx, &pb.ListInstancesRequest{
		SpaceId:         "s1",
		Keyword:         "rainbow-app-demo",
		ComponentType:   "rainbow_app",
		SpaceScopedOnly: true,
	})
	require.NoError(t, err)
	assert.Equal(t, int32(1), resp.Total)
	inst.AssertExpectations(t)
}

func TestImportInstance_AndOutputValues(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	_, err := s.ImportInstance(ctx, &pb.ImportInstanceRequest{Name: "n", TemplateId: "t", SpaceId: "s"})
	assert.Error(t, err)

	ext, _ := structpb.NewStruct(map[string]any{"k": "v"})
	sp.On("GetBySpaceID", mock.Anything, "s8").Return(&model.Space{SpaceID: "s8"}, nil)
	tplS.On("GetByTemplateID", mock.Anything, "tpl-i").Return(publishedTemplate("tpl-i"), nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(3), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
	en.On("GetByEnvironmentID", mock.Anything, "env-3").Return(&model.Environment{BaseModel: model.BaseModel{ID: 3}}, nil)
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s8", 1).Return(nil)
	en.On("UpdateComponentCount", mock.Anything, uint64(3), 1).Return(nil)

	resp, err := s.ImportInstance(ctx, &pb.ImportInstanceRequest{
		Name: "mysql_k8s", TemplateId: "tpl-i", SpaceId: "s8", EnvironmentId: "env-3", ExternalInfo: ext,
	})
	assert.NoError(t, err)
	assert.Equal(t, model.InstanceTypeImported, resp.Instance.InstanceType)

	inst.On("GetByComponentID", mock.Anything, "out1").Return(&model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 9}, ComponentID: "out1",
	}, nil).Once()
	inst.On("UpdateOutputValues", mock.Anything, uint64(9), mock.Anything).Return(nil).Once()
	vals, _ := structpb.NewStruct(map[string]any{"p": float64(1)})
	assert.NoError(t, s.UpdateOutputValues(ctx, &pb.UpdateOutputValuesRequest{ComponentId: "out1", OutputValues: vals}))

	inst.On("GetByComponentID", mock.Anything, "out1").Return(&model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 9}, ComponentID: "out1", OutputValues: model.JSON([]byte(`{"p":1}`)),
	}, nil).Once()
	got, err := s.GetOutputValues(ctx, &pb.GetOutputValuesRequest{ComponentId: "out1"})
	assert.NoError(t, err)
	assert.NotNil(t, got.OutputValues)
}

func TestStubRPCMethods(t *testing.T) {
	ctx := context.Background()
	s := NewService()

	_, err := s.SyncInstanceStatus(ctx, &pb.SyncInstanceStatusRequest{})
	assert.Error(t, err, "empty component_id should be rejected")
	_, err = s.HealthCheck(ctx, &pb.HealthCheckRequest{})
	assert.Error(t, err, "empty component_id should be rejected")
	_, err = s.BatchHealthCheck(ctx, &pb.BatchHealthCheckRequest{})
	assert.NoError(t, err)
	_, err = s.ExecuteAction(ctx, &pb.ExecuteActionRequest{})
	assert.ErrorIs(t, err, ErrSpaceRequired)
	_, err = s.ListAvailableActions(ctx, &pb.ListAvailableActionsRequest{})
	assert.ErrorIs(t, err, ErrInvalidID)
	_, err = s.CreateSharedInstance(ctx, &pb.CreateSharedInstanceRequest{})
	assert.NoError(t, err)
	assert.NoError(t, s.ReferenceSharedInstance(ctx, &pb.ReferenceSharedInstanceRequest{}))
	assert.NoError(t, s.UnreferenceSharedInstance(ctx, &pb.UnreferenceSharedInstanceRequest{}))
	_, err = s.ListSharedInstances(ctx, &pb.ListSharedInstancesRequest{})
	assert.NoError(t, err)
	_, err = s.CreateDerivedInstance(ctx, &pb.CreateDerivedInstanceRequest{})
	assert.NoError(t, err)
	_, err = s.UpdateDerivedConfig(ctx, &pb.UpdateDerivedConfigRequest{})
	assert.NoError(t, err)
	assert.NoError(t, s.DeleteDerivedInstance(ctx, &pb.DeleteDerivedInstanceRequest{}))
	_, err = s.ListDerivedInstances(ctx, &pb.ListDerivedInstancesRequest{})
	assert.NoError(t, err)
	_, err = s.ListDerivableComponents(ctx, &pb.ListDerivableComponentsRequest{})
	assert.NoError(t, err)
}
