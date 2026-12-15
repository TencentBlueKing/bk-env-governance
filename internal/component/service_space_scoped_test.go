package component

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func TestSpaceScopedComponent_Create_Success(t *testing.T) {
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	svc := NewService(
		WithTemplateStore(tplS),
		WithInstanceStore(inst),
		WithSpaceStore(sp),
	)

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
	tplS.On("GetByTemplateID", mock.Anything, "t1").Return(publishedTemplate("t1"), nil)
	inst.On("ExistsSpaceScopedName", mock.Anything, "s1", "RainbowApp").Return(false, nil)
	inst.On("Create", mock.Anything, mock.MatchedBy(func(i *model.ComponentInstance) bool {
		return i.SpaceID == "s1" && i.EnvironmentID == nil && i.Name == "RainbowApp"
	})).Return(nil)
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "s1", 1).Return(nil)

	input, _ := structpb.NewStruct(map[string]any{})
	ctx := testutil.MockContext("admin", "a", "Admin")
	resp, err := svc.CreateSpaceScopedComponent(ctx, &pb.CreateSpaceScopedComponentRequest{
		SpaceId: "s1", TemplateId: "t1", Name: "RainbowApp", InputConfig: input,
	})
	require.NoError(t, err)
	require.NotNil(t, resp.Instance)
	assert.Equal(t, "s1", resp.Instance.SpaceId)
	assert.Empty(t, resp.Instance.EnvironmentId)
}

func TestSpaceScopedComponent_Get_Success(t *testing.T) {
	inst := new(mockInstanceStore)
	svc := NewService(WithInstanceStore(inst))
	inst.On("GetByComponentID", mock.Anything, "c1").Return(&model.ComponentInstance{
		ComponentID: "c1", SpaceID: "s1", Name: "RainbowApp",
	}, nil)

	resp, err := svc.GetSpaceScopedComponent(context.Background(), &pb.GetSpaceScopedComponentRequest{
		SpaceId: "s1", ComponentId: "c1",
	})
	require.NoError(t, err)
	assert.Equal(t, "c1", resp.Instance.ComponentId)
	assert.Empty(t, resp.Instance.EnvironmentId)
}

func TestSpaceScopedComponent_List_ScopedToSpace(t *testing.T) {
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	svc := NewService(WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
	inst.On("ListBySpace", mock.Anything, "s1", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		v, ok := o.Filters["environment_id"]
		return ok && v == nil
	})).Return([]*model.ComponentInstance{
		{ComponentID: "c1", SpaceID: "s1", Name: "RainbowApp"},
	}, int64(1), nil)

	resp, err := svc.ListSpaceScopedComponents(context.Background(), &pb.ListSpaceScopedComponentsRequest{
		SpaceId: "s1", Page: 1, PageSize: 10,
	})
	require.NoError(t, err)
	require.Len(t, resp.Instances, 1)
	assert.Equal(t, "c1", resp.Instances[0].ComponentId)
}

func TestSpaceScopedComponent_List_FiltersByStatus(t *testing.T) {
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	svc := NewService(WithInstanceStore(inst), WithSpaceStore(sp))

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
	inst.On("ListBySpace", mock.Anything, "s1", mock.MatchedBy(func(o *componentstore.ListOptions) bool {
		return o.Filters["environment_id"] == nil && o.Filters["status"] == "running"
	})).Return([]*model.ComponentInstance{
		{ComponentID: "c1", SpaceID: "s1", Name: "RainbowApp", Status: model.StatusRunning},
	}, int64(1), nil)

	resp, err := svc.ListSpaceScopedComponents(context.Background(), &pb.ListSpaceScopedComponentsRequest{
		SpaceId: "s1", Status: "running", Page: 1, PageSize: 10,
	})
	require.NoError(t, err)
	require.Len(t, resp.Instances, 1)
	assert.Equal(t, "running", resp.Instances[0].Status)
}

func TestSpaceScopedComponent_Update_Success(t *testing.T) {
	inst := new(mockInstanceStore)
	svc := NewService(WithInstanceStore(inst))

	existing := &model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 9}, ComponentID: "c1", SpaceID: "s1", Name: "RainbowApp",
	}
	inst.On("GetByComponentID", mock.Anything, "c1").Return(existing, nil).Twice()
	inst.On("Update", mock.Anything, mock.MatchedBy(func(i *model.ComponentInstance) bool {
		return i.DisplayName == "new-name"
	})).Return(nil)

	ctx := testutil.MockContext("admin", "a", "Admin")
	resp, err := svc.UpdateSpaceScopedComponent(ctx, &pb.UpdateSpaceScopedComponentRequest{
		SpaceId: "s1", ComponentId: "c1", DisplayName: "new-name",
	})
	require.NoError(t, err)
	assert.Equal(t, "new-name", resp.Instance.DisplayName)
}

func TestSpaceScopedComponent_Delete_BlockedByReference(t *testing.T) {
	inst := new(mockInstanceStore)
	svc := NewService(WithInstanceStore(inst))

	inst.On("GetByComponentID", mock.Anything, "c1").Return(&model.ComponentInstance{
		ComponentID: "c1", SpaceID: "s1", SharedRefs: model.StringSlice{"env-1"},
	}, nil)

	ctx := testutil.MockContext("admin", "a", "Admin")
	err := svc.DeleteSpaceScopedComponent(ctx, &pb.DeleteSpaceScopedComponentRequest{
		SpaceId: "s1", ComponentId: "c1",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrHasActiveReferences)
	assert.Contains(t, err.Error(), "CMP-CONF-004")
}

func TestSpaceScopedComponent_Delete_BlockedByDerivedInstance(t *testing.T) {
	inst := new(mockInstanceStore)
	svc := NewService(WithInstanceStore(inst))

	inst.On("GetByComponentID", mock.Anything, "c1").Return(&model.ComponentInstance{
		ComponentID:      "c1",
		SpaceID:          "s1",
		DerivedInstances: model.JSON(`[{"component_id":"derived-1"}]`),
	}, nil)
	inst.On("CountDerivedInstances", mock.Anything, "c1").Return(int64(1), nil)

	ctx := testutil.MockContext("admin", "a", "Admin")
	err := svc.DeleteSpaceScopedComponent(ctx, &pb.DeleteSpaceScopedComponentRequest{
		SpaceId: "s1", ComponentId: "c1",
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrHasDerivedInstances)
	assert.Contains(t, err.Error(), "CMP-CONF-005")
}

func TestSpaceScopedComponent_Delete_Success_NoBlockers(t *testing.T) {
	inst := new(mockInstanceStore)
	svc := NewService(WithInstanceStore(inst))

	inst.On("GetByComponentID", mock.Anything, "c1").Return(&model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 11}, ComponentID: "c1", SpaceID: "s1", Status: model.StatusUndeployed,
	}, nil).Once()
	inst.On("CountDerivedInstances", mock.Anything, "c1").Return(int64(0), nil)
	inst.On("List", mock.Anything, referenceFilter("c1")).Return(nil, int64(0), nil)
	inst.On("Delete", mock.Anything, uint64(11)).Return(nil).Once()

	ctx := testutil.MockContext("admin", "a", "Admin")
	err := svc.DeleteSpaceScopedComponent(ctx, &pb.DeleteSpaceScopedComponentRequest{
		SpaceId: "s1", ComponentId: "c1",
	})
	require.NoError(t, err)
	inst.AssertExpectations(t)
}

func TestSpaceScopedComponent_Create_DuplicateNameRejected(t *testing.T) {
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	svc := NewService(
		WithTemplateStore(tplS),
		WithInstanceStore(inst),
		WithSpaceStore(sp),
	)

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
	tplS.On("GetByTemplateID", mock.Anything, "t1").Return(publishedTemplate("t1"), nil)
	inst.On("ExistsSpaceScopedName", mock.Anything, "s1", "RainbowApp").Return(true, nil)

	input, _ := structpb.NewStruct(map[string]any{})
	ctx := testutil.MockContext("admin", "a", "Admin")
	_, err := svc.CreateSpaceScopedComponent(ctx, &pb.CreateSpaceScopedComponentRequest{
		SpaceId: "s1", TemplateId: "t1", Name: "RainbowApp", InputConfig: input,
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrSpaceScopedNameExists)
	assert.Contains(t, err.Error(), "CMP-CONF-008")
	inst.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}

// TestImportInstance_SpaceScoped_DuplicateNameRejected 锁定导入入口同样受空间级名称唯一约束：
// 未指定环境的 ImportInstance 会落成空间级实例，必须与 CreateInstance 走同一校验。
func TestImportInstance_SpaceScoped_DuplicateNameRejected(t *testing.T) {
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	svc := NewService(
		WithTemplateStore(tplS),
		WithInstanceStore(inst),
		WithSpaceStore(sp),
	)

	sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
	tplS.On("GetByTemplateID", mock.Anything, "t1").Return(publishedTemplate("t1"), nil)
	inst.On("ExistsSpaceScopedName", mock.Anything, "s1", "RainbowApp").Return(true, nil)

	externalInfo, _ := structpb.NewStruct(map[string]any{"id": "ext-1"})
	ctx := testutil.MockContext("admin", "a", "Admin")
	_, err := svc.ImportInstance(ctx, &pb.ImportInstanceRequest{
		SpaceId: "s1", TemplateId: "t1", Name: "RainbowApp", ExternalInfo: externalInfo,
	})
	require.ErrorIs(t, err, ErrSpaceScopedNameExists)
	inst.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
}
