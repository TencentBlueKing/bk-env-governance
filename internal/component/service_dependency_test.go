// Package component provides package functionality.
package component

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

// ==================== 1.1 依赖图扩展：环境级组件依赖同空间空间级组件 ====================

func TestCreateInstance_DependsOnSpaceScopedComponent_Success(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
	env := &model.Environment{BaseModel: model.BaseModel{ID: 1}, EnvironmentID: "env-1", SpaceID: "s1"}
	en.On("GetByEnvironmentID", mock.Anything, "env-1").Return(env, nil)
	pt := publishedTemplate("tpl-x")
	tplS.On("GetByTemplateID", mock.Anything, "tpl-x").Return(pt, nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(1), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("ListBySpace", mock.Anything, "s1", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == uint64(1)
	})).Return([]*model.ComponentInstance{}, int64(0), nil)

	appTarget := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 50}, ComponentID: "app1", SpaceID: "s1", Name: "rainbow_app",
	}
	inst.On("ListSpaceScoped", mock.Anything, "s1", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{appTarget}, int64(1), nil)
	inst.On("ListByComponentIDs", mock.Anything, mock.MatchedBy(func(ids []string) bool {
		return len(ids) == 1 && ids[0] == "app1"
	})).Return([]*model.ComponentInstance{appTarget}, nil)
	inst.On("AddSharedRef", mock.Anything, uint64(50), uint64(1)).Return(nil)
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s1", 1).Return(nil)
	en.On("UpdateComponentCount", mock.Anything, uint64(1), 1).Return(nil)

	cfg, _ := structpb.NewStruct(map[string]any{})
	resp, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "rainbow_env", TemplateId: "tpl-x", SpaceId: "s1", EnvironmentId: "env-1", InputConfig: cfg,
		Dependencies: []*pb.ComponentDependency{
			{ComponentId: "app1", ComponentRef: "app1", IsRequired: true},
		},
	})
	require.NoError(t, err)
	require.NotNil(t, resp.Instance)
	inst.AssertCalled(t, "AddSharedRef", mock.Anything, uint64(50), uint64(1))
}

func TestCreateInstance_EmptyDependencyComponentID_Rejected(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	s := NewService()

	cfg, _ := structpb.NewStruct(map[string]any{})
	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "rainbow_env", TemplateId: "tpl-x", SpaceId: "s1", EnvironmentId: "env-1", InputConfig: cfg,
		Dependencies: []*pb.ComponentDependency{
			{ComponentId: "", ComponentRef: "app1", IsRequired: true},
		},
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrDependencyComponentIDRequired)
	assert.Contains(t, err.Error(), "CMP-VAL-011")
}

func TestUpdateInstance_EmptyDependencyComponentID_Rejected(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	s := NewService()

	_, err := s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId: "env-cmp",
		Dependencies: []*pb.ComponentDependency{
			{ComponentId: "", ComponentRef: "app1", IsRequired: true},
		},
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrDependencyComponentIDRequired)
	assert.Contains(t, err.Error(), "CMP-VAL-011")
}

func TestCreateInstance_DependsOnSpaceScopedComponent_NotFound(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
	env := &model.Environment{BaseModel: model.BaseModel{ID: 2}, EnvironmentID: "env-2", SpaceID: "s1"}
	en.On("GetByEnvironmentID", mock.Anything, "env-2").Return(env, nil)
	pt := publishedTemplate("tpl-x")
	tplS.On("GetByTemplateID", mock.Anything, "tpl-x").Return(pt, nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(2), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("ListBySpace", mock.Anything, "s1", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == uint64(2)
	})).Return([]*model.ComponentInstance{}, int64(0), nil)
	// 同空间下不存在任何空间级组件
	inst.On("ListSpaceScoped", mock.Anything, "s1", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)

	cfg, _ := structpb.NewStruct(map[string]any{})
	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "rainbow_env", TemplateId: "tpl-x", SpaceId: "s1", EnvironmentId: "env-2", InputConfig: cfg,
		Dependencies: []*pb.ComponentDependency{
			{ComponentId: "missing-app", ComponentRef: "missing-app", IsRequired: true},
		},
	})
	require.Error(t, err)
	st, _ := status.FromError(err)
	assert.Equal(t, codes.NotFound, st.Code())
	assert.Contains(t, err.Error(), "DEP-REQ-001")
}

func TestCreateInstance_DependsOnSpaceScopedComponent_CrossSpaceRejected(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
	env := &model.Environment{BaseModel: model.BaseModel{ID: 3}, EnvironmentID: "env-3", SpaceID: "s1"}
	en.On("GetByEnvironmentID", mock.Anything, "env-3").Return(env, nil)
	pt := publishedTemplate("tpl-x")
	tplS.On("GetByTemplateID", mock.Anything, "tpl-x").Return(pt, nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(3), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("ListBySpace", mock.Anything, "s1", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == uint64(3)
	})).Return([]*model.ComponentInstance{}, int64(0), nil)
	// ListSpaceScoped 按 spaceID="s1" 查询，目标组件属于另一空间 "s2"，天然不会出现在结果中，
	// 等同"不存在"，走与 NotFound 相同的错误路径（DEP-REQ-001），不额外暴露跨空间存在性
	inst.On("ListSpaceScoped", mock.Anything, "s1", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)

	cfg, _ := structpb.NewStruct(map[string]any{})
	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "rainbow_env", TemplateId: "tpl-x", SpaceId: "s1", EnvironmentId: "env-3", InputConfig: cfg,
		Dependencies: []*pb.ComponentDependency{
			{ComponentId: "app-in-s2", ComponentRef: "app-in-s2", IsRequired: true},
		},
	})
	require.Error(t, err)
	st, _ := status.FromError(err)
	assert.Equal(t, codes.NotFound, st.Code())
	assert.Contains(t, err.Error(), "DEP-REQ-001")
}

// ==================== 2.1/2.2 SharedRefs 生产端维护 ====================

func TestCreateInstance_DependsOnSpaceScopedComponent_UpdatesSharedRefs(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	sp.On("GetBySpaceID", mock.Anything, "s2").Return(&model.Space{SpaceID: "s2"}, nil)
	env := &model.Environment{BaseModel: model.BaseModel{ID: 5}, EnvironmentID: "env-5", SpaceID: "s2"}
	en.On("GetByEnvironmentID", mock.Anything, "env-5").Return(env, nil)
	pt := publishedTemplate("tpl-y")
	tplS.On("GetByTemplateID", mock.Anything, "tpl-y").Return(pt, nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(5), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("ListBySpace", mock.Anything, "s2", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == uint64(5)
	})).Return([]*model.ComponentInstance{}, int64(0), nil)

	appTarget := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 60}, ComponentID: "app2", SpaceID: "s2", Name: "rainbow_app",
	}
	inst.On("ListSpaceScoped", mock.Anything, "s2", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{appTarget}, int64(1), nil)
	inst.On("ListByComponentIDs", mock.Anything, mock.MatchedBy(func(ids []string) bool {
		return len(ids) == 1 && ids[0] == "app2"
	})).Return([]*model.ComponentInstance{appTarget}, nil)
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
	inst.On("AddSharedRef", mock.Anything, uint64(60), uint64(5)).Return(nil)
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s2", 1).Return(nil)
	en.On("UpdateComponentCount", mock.Anything, uint64(5), 1).Return(nil)

	cfg, _ := structpb.NewStruct(map[string]any{})
	deps := []*pb.ComponentDependency{{ComponentId: "app2", ComponentRef: "app2", IsRequired: true}}

	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "rainbow_env_a", TemplateId: "tpl-y", SpaceId: "s2", EnvironmentId: "env-5",
		InputConfig: cfg, Dependencies: deps,
	})
	require.NoError(t, err)

	// 第二个实例依赖同一目标：AddSharedRef 会被再次调用（同一 id+envID），
	// 去重由 store 层的读-改-写实现负责（pkg/store/component/mysql.go AddSharedRef），
	// 此处验证 Service 层对每个新增依赖都会发出维护调用
	_, err = s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "rainbow_env_b", TemplateId: "tpl-y", SpaceId: "s2", EnvironmentId: "env-5",
		InputConfig: cfg, Dependencies: deps,
	})
	require.NoError(t, err)

	inst.AssertNumberOfCalls(t, "AddSharedRef", 2)
}

func TestSyncSharedRefs_BatchesListByComponentIDs(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	appA := &model.ComponentInstance{BaseModel: model.BaseModel{ID: 101}, ComponentID: "app-a", SpaceID: "s1"}
	appB := &model.ComponentInstance{BaseModel: model.BaseModel{ID: 102}, ComponentID: "app-b", SpaceID: "s1"}
	inst.On("ListByComponentIDs", mock.Anything, mock.MatchedBy(func(ids []string) bool {
		if len(ids) != 2 {
			return false
		}
		seen := map[string]bool{}
		for _, id := range ids {
			seen[id] = true
		}
		return seen["app-a"] && seen["app-b"]
	})).Return([]*model.ComponentInstance{appA, appB}, nil).Once()
	inst.On("AddSharedRef", mock.Anything, uint64(101), uint64(1)).Return(nil).Once()
	inst.On("AddSharedRef", mock.Anything, uint64(102), uint64(1)).Return(nil).Once()

	err := s.syncSharedRefs(ctx, 1, "env-cmp",
		nil,
		[]model.ComponentDependency{{ComponentID: "app-a"}, {ComponentID: "app-b"}},
	)
	require.NoError(t, err)
	inst.AssertExpectations(t)
	inst.AssertNotCalled(t, "GetByComponentID", mock.Anything, mock.Anything)
}

func TestMapInstancesByIDs(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	t.Run("empty ids", func(t *testing.T) {
		got, err := s.mapInstancesByIDs(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, got)
		inst.AssertNotCalled(t, "ListByComponentIDs", mock.Anything, mock.Anything)
	})

	t.Run("maps by component id", func(t *testing.T) {
		a := &model.ComponentInstance{ComponentID: "a"}
		b := &model.ComponentInstance{ComponentID: "b"}
		inst.On("ListByComponentIDs", mock.Anything, []string{"a", "b"}).
			Return([]*model.ComponentInstance{a, b}, nil).Once()

		got, err := s.mapInstancesByIDs(ctx, []string{"a", "b"})
		require.NoError(t, err)
		require.Len(t, got, 2)
		assert.Equal(t, a, got["a"])
		assert.Equal(t, b, got["b"])
		inst.AssertExpectations(t)
	})
}

func TestUpdateInstance_RemoveSpaceScopedDependency_CleansSharedRefs(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	envID := uint64(7)
	oldDeps := model.JSON(`[{"component_id":"app1","component_ref":"app1","is_required":true}]`)
	existing := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 3},
		ComponentID:   "env-cmp",
		SpaceID:       "s3",
		EnvironmentID: &envID,
		Name:          "rainbow_env",
		ComponentType: "rainbow_env",
		Dependencies:  oldDeps,
	}
	inst.On("GetByComponentID", mock.Anything, "env-cmp").Return(existing, nil)
	inst.On("ListBySpace", mock.Anything, "s3", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == uint64(7)
	})).Return([]*model.ComponentInstance{existing}, int64(1), nil)
	inst.On("ListSpaceScoped", mock.Anything, "s3", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
	// 本环境内已无其他实例依赖 app1（existing 自身被排除）
	inst.On("ListByEnvironment", mock.Anything, uint64(7), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{existing}, int64(1), nil)

	target := &model.ComponentInstance{BaseModel: model.BaseModel{ID: 40}, ComponentID: "app1", SpaceID: "s3"}
	inst.On("ListByComponentIDs", mock.Anything, mock.MatchedBy(func(ids []string) bool {
		return len(ids) == 1 && ids[0] == "app1"
	})).Return([]*model.ComponentInstance{target}, nil)
	inst.On("RemoveSharedRef", mock.Anything, uint64(40), uint64(7)).Return(nil)

	_, err := s.UpdateInstance(ctx, &pb.UpdateInstanceRequest{
		ComponentId:  "env-cmp",
		Dependencies: []*pb.ComponentDependency{}, // 解除全部依赖
	})
	require.NoError(t, err)
	inst.AssertCalled(t, "RemoveSharedRef", mock.Anything, uint64(40), uint64(7))
}

func TestDeleteInstance_RemovesSharedRefsOfSpaceScopedDependencies(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	envID := uint64(9)
	deps := model.JSON(`[{"component_id":"app3","component_ref":"app3","is_required":true}]`)
	existing := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 4},
		ComponentID:   "env-cmp2",
		SpaceID:       "s4",
		EnvironmentID: &envID,
		ComponentType: "rainbow_env",
		Dependencies:  deps,
	}
	inst.On("GetByComponentID", mock.Anything, "env-cmp2").Return(existing, nil)
	inst.On("ListBySpace", mock.Anything, "s4", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == uint64(9)
	})).Return([]*model.ComponentInstance{existing}, int64(1), nil)
	inst.On("ListSpaceScoped", mock.Anything, "s4", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("MarkForRemoval", mock.Anything, uint64(4), mock.Anything).Return(nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(9), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{existing}, int64(1), nil)

	target := &model.ComponentInstance{BaseModel: model.BaseModel{ID: 70}, ComponentID: "app3", SpaceID: "s4"}
	inst.On("ListByComponentIDs", mock.Anything, mock.MatchedBy(func(ids []string) bool {
		return len(ids) == 1 && ids[0] == "app3"
	})).Return([]*model.ComponentInstance{target}, nil)
	inst.On("RemoveSharedRef", mock.Anything, uint64(70), uint64(9)).Return(nil)

	err := s.DeleteInstance(ctx, &pb.DeleteInstanceRequest{ComponentId: "env-cmp2"})
	require.NoError(t, err)
	inst.AssertCalled(t, "RemoveSharedRef", mock.Anything, uint64(70), uint64(9))
}

// ==================== 2.3 空间级组件删除保护在真实数据下生效 ====================

func TestDeleteSpaceScopedComponent_BlockedByRealDependencyRef(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	s := NewService(WithTemplateStore(tplS), WithInstanceStore(inst), WithSpaceStore(sp), WithEnvStore(en))

	sp.On("GetBySpaceID", mock.Anything, "s5").Return(&model.Space{SpaceID: "s5"}, nil)
	env := &model.Environment{BaseModel: model.BaseModel{ID: 11}, EnvironmentID: "env-11", SpaceID: "s5"}
	en.On("GetByEnvironmentID", mock.Anything, "env-11").Return(env, nil)
	pt := publishedTemplate("tpl-z")
	tplS.On("GetByTemplateID", mock.Anything, "tpl-z").Return(pt, nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(11), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("ListBySpace", mock.Anything, "s5", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == uint64(11)
	})).Return([]*model.ComponentInstance{}, int64(0), nil)

	// 目标空间级组件：初始 SharedRefs 为空
	target := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 80}, ComponentID: "app-real", SpaceID: "s5",
	}
	inst.On("ListSpaceScoped", mock.Anything, "s5", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{target}, int64(1), nil)
	inst.On("ListByComponentIDs", mock.Anything, mock.MatchedBy(func(ids []string) bool {
		return len(ids) == 1 && ids[0] == "app-real"
	})).Return([]*model.ComponentInstance{target}, nil)
	inst.On("GetByComponentID", mock.Anything, "app-real").Return(target, nil)
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
	// 模拟 store 层 AddSharedRef 的真实写入效果（读-改-写覆盖回写到同一份数据）
	inst.On("AddSharedRef", mock.Anything, uint64(80), uint64(11)).Run(func(args mock.Arguments) {
		target.SharedRefs = append(target.SharedRefs, "11")
	}).Return(nil)
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s5", 1).Return(nil)
	en.On("UpdateComponentCount", mock.Anything, uint64(11), 1).Return(nil)

	cfg, _ := structpb.NewStruct(map[string]any{})
	_, err := s.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "rainbow_env_real", TemplateId: "tpl-z", SpaceId: "s5", EnvironmentId: "env-11",
		InputConfig: cfg,
		Dependencies: []*pb.ComponentDependency{
			{ComponentId: "app-real", ComponentRef: "app-real", IsRequired: true},
		},
	})
	require.NoError(t, err)
	require.NotEmpty(t, target.SharedRefs, "AddSharedRef 应已通过真实依赖建立流程写入 SharedRefs")

	// 依赖已通过真实流程建立，此时删除该空间级组件应被拒绝
	err = s.DeleteSpaceScopedComponent(ctx, &pb.DeleteSpaceScopedComponentRequest{
		SpaceId: "s5", ComponentId: "app-real",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrHasActiveReferences)
	assert.Contains(t, err.Error(), "CMP-CONF-004")
}

// ==================== 5.1 空间级组件部署入口 ====================

func TestDeploySpaceScopedComponent_Success(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	inst := new(mockInstanceStore)
	taskClient := &fakeTaskClient{}
	s := NewService(WithInstanceStore(inst), WithTaskClient(taskClient))

	target := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 90}, ComponentID: "app-deploy", SpaceID: "s6", Name: "rainbow_app",
	}
	inst.On("GetByComponentID", mock.Anything, "app-deploy").Return(target, nil)

	resp, err := s.DeploySpaceScopedComponent(ctx, &pb.DeploySpaceScopedComponentRequest{
		SpaceId: "s6", ComponentId: "app-deploy",
	})
	require.NoError(t, err)
	require.NotNil(t, resp.Instance)
	assert.NotEmpty(t, resp.TaskId)

	require.Len(t, taskClient.createCalls, 1)
	require.Len(t, taskClient.createCalls[0].Steps, 1)
	assert.Equal(t, "component_instance", taskClient.createCalls[0].Steps[0].ActionType)
	assert.Equal(t, "app-deploy", taskClient.createCalls[0].Steps[0].ResourceId)
	assert.Equal(t, []string{resp.TaskId}, taskClient.startCalls)
}

func TestDeploySpaceScopedComponent_NotFound(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	inst := new(mockInstanceStore)
	taskClient := &fakeTaskClient{}
	s := NewService(WithInstanceStore(inst), WithTaskClient(taskClient))

	inst.On("GetByComponentID", mock.Anything, "missing").Return(nil, nil)

	_, err := s.DeploySpaceScopedComponent(ctx, &pb.DeploySpaceScopedComponentRequest{
		SpaceId: "s6", ComponentId: "missing",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInstanceNotFound)
	assert.Empty(t, taskClient.createCalls)
}

func TestDeploySpaceScopedComponent_CrossSpaceRejected(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	inst := new(mockInstanceStore)
	taskClient := &fakeTaskClient{}
	s := NewService(WithInstanceStore(inst), WithTaskClient(taskClient))

	target := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 91}, ComponentID: "app-other-space", SpaceID: "s-other",
	}
	inst.On("GetByComponentID", mock.Anything, "app-other-space").Return(target, nil)

	_, err := s.DeploySpaceScopedComponent(ctx, &pb.DeploySpaceScopedComponentRequest{
		SpaceId: "s6", ComponentId: "app-other-space",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrInstanceNotFound)
	assert.Empty(t, taskClient.createCalls)
}

func TestDeploySpaceScopedComponent_NotSpaceScopedRejected(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	inst := new(mockInstanceStore)
	taskClient := &fakeTaskClient{}
	s := NewService(WithInstanceStore(inst), WithTaskClient(taskClient))

	envID := uint64(12)
	target := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 92}, ComponentID: "env-cmp-x", SpaceID: "s6", EnvironmentID: &envID,
	}
	inst.On("GetByComponentID", mock.Anything, "env-cmp-x").Return(target, nil)

	_, err := s.DeploySpaceScopedComponent(ctx, &pb.DeploySpaceScopedComponentRequest{
		SpaceId: "s6", ComponentId: "env-cmp-x",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrNotSpaceScoped)
	assert.Contains(t, err.Error(), "CMP-CONF-006")
	assert.Empty(t, taskClient.createCalls)
}

func TestDeploySpaceScopedComponent_TaskClientNotConfigured(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	inst := new(mockInstanceStore)
	s := NewService(WithInstanceStore(inst))

	target := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 90}, ComponentID: "app-deploy", SpaceID: "s6",
	}
	inst.On("GetByComponentID", mock.Anything, "app-deploy").Return(target, nil)

	_, err := s.DeploySpaceScopedComponent(ctx, &pb.DeploySpaceScopedComponentRequest{
		SpaceId: "s6", ComponentId: "app-deploy",
	})
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	assert.Equal(t, codes.Internal, st.Code())
	assert.Contains(t, err.Error(), "task client is not configured")
}

func TestDeploySpaceScopedComponent_StartTaskFailurePropagates(t *testing.T) {
	ctx := testutil.MockContext("u1", "alice", "Alice")
	inst := new(mockInstanceStore)
	taskClient := &fakeTaskClient{startTaskErr: assert.AnError}
	s := NewService(WithInstanceStore(inst), WithTaskClient(taskClient))

	target := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 93}, ComponentID: "app-start-fail", SpaceID: "s6",
	}
	inst.On("GetByComponentID", mock.Anything, "app-start-fail").Return(target, nil)

	_, err := s.DeploySpaceScopedComponent(ctx, &pb.DeploySpaceScopedComponentRequest{
		SpaceId: "s6", ComponentId: "app-start-fail",
	})
	require.Error(t, err)
	assert.ErrorContains(t, err, "failed to deploy space-scoped component")
}
