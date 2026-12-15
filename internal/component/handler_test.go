// Package component provides package functionality.
package component

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestNewHandler(t *testing.T) {
	h := NewHandler(new(mockTemplateStore), new(mockInstanceStore), new(mockSpaceStore), new(mockEnvStore))
	assert.NotNil(t, h)
}

func TestHandler_StubDelegates(t *testing.T) {
	ctx := context.Background()
	h := NewHandler(new(mockTemplateStore), new(mockInstanceStore), new(mockSpaceStore), new(mockEnvStore))

	var syncRsp pb.SyncInstanceStatusResponse
	assert.Error(
		t,
		h.SyncInstanceStatus(ctx, &pb.SyncInstanceStatusRequest{}, &syncRsp),
		"empty component_id should be rejected",
	)

	var hc pb.HealthCheckResponse
	assert.Error(t, h.HealthCheck(ctx, &pb.HealthCheckRequest{}, &hc), "empty component_id should be rejected")

	var bhc pb.BatchHealthCheckResponse
	assert.NoError(t, h.BatchHealthCheck(ctx, &pb.BatchHealthCheckRequest{}, &bhc))

	var ea pb.ExecuteActionResponse
	assert.Equal(t, codes.InvalidArgument, status.Code(h.ExecuteAction(ctx, &pb.ExecuteActionRequest{}, &ea)))

	var la pb.ListAvailableActionsResponse
	assert.Equal(t, codes.InvalidArgument, status.Code(h.ListAvailableActions(ctx, &pb.ListAvailableActionsRequest{}, &la)))

	var csi pb.CreateSharedInstanceResponse
	assert.NoError(t, h.CreateSharedInstance(ctx, &pb.CreateSharedInstanceRequest{}, &csi))

	var em emptypb.Empty
	assert.NoError(t, h.ReferenceSharedInstance(ctx, &pb.ReferenceSharedInstanceRequest{}, &em))
	assert.NoError(t, h.UnreferenceSharedInstance(ctx, &pb.UnreferenceSharedInstanceRequest{}, &em))

	var lsi pb.ListSharedInstancesResponse
	assert.NoError(t, h.ListSharedInstances(ctx, &pb.ListSharedInstancesRequest{}, &lsi))

	var cdi pb.CreateDerivedInstanceResponse
	assert.NoError(t, h.CreateDerivedInstance(ctx, &pb.CreateDerivedInstanceRequest{}, &cdi))

	var udc pb.UpdateDerivedConfigResponse
	assert.NoError(t, h.UpdateDerivedConfig(ctx, &pb.UpdateDerivedConfigRequest{}, &udc))

	assert.NoError(t, h.DeleteDerivedInstance(ctx, &pb.DeleteDerivedInstanceRequest{}, &em))

	var ldi pb.ListDerivedInstancesResponse
	assert.NoError(t, h.ListDerivedInstances(ctx, &pb.ListDerivedInstancesRequest{}, &ldi))

	var ldc pb.ListDerivableComponentsResponse
	assert.NoError(t, h.ListDerivableComponents(ctx, &pb.ListDerivableComponentsRequest{}, &ldc))
}

func TestHandler_RegisterAndTemplateFlow(t *testing.T) {
	ctx := context.Background()
	tpl := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	h := NewHandler(tpl, inst, sp, new(mockEnvStore))

	obj, _ := structpb.NewStruct(map[string]any{"type": "object"})
	sp.On("GetBySpaceID", mock.Anything, "hs1").Return(&model.Space{SpaceID: "hs1"}, nil)
	tpl.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil)

	var reg pb.RegisterTemplateResponse
	err := h.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		Name: "mysql-k8s", Version: "1.0.0", Provider: "p", SpaceId: "hs1",
		Category: "middleware", InputSchema: obj, OutputSchema: obj,
	}, &reg)
	assert.NoError(t, err)
	assert.NotNil(t, reg.Template)

	tpl.On("GetByTemplateID", mock.Anything, mock.Anything).Return(nil, errors.New("db")).Once()
	var getRsp pb.GetTemplateResponse
	err = h.GetTemplate(ctx, &pb.GetTemplateRequest{TemplateId: "any"}, &getRsp)
	assert.Error(t, err)

	m := publishedTemplate("htpl")
	tpl.On("GetByTemplateID", mock.Anything, "htpl").Return(m, nil).Once()
	tpl.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil).Once()
	var upd pb.UpdateTemplateResponse
	err = h.UpdateTemplate(ctx, &pb.UpdateTemplateRequest{TemplateId: "htpl", DisplayName: "d"}, &upd)
	assert.NoError(t, err)

	m2 := publishedTemplate("htpl2")
	tpl.On("GetByTemplateID", mock.Anything, "htpl2").Return(m2, nil).Once()
	inst.On("CountByTemplate", mock.Anything, "htpl2").Return(int64(0), nil).Once()
	tpl.On("Delete", mock.Anything, uint64(10)).Return(nil).Once()
	var delEmptypb emptypb.Empty
	err = h.DeleteTemplate(ctx, &pb.DeleteTemplateRequest{TemplateId: "htpl2"}, &delEmptypb)
	assert.NoError(t, err)

	sp.On("GetBySpaceID", mock.Anything, "hs2").Return(&model.Space{SpaceID: "hs2"}, nil).Once()
	tpl.On("ListBySpace", mock.Anything, "hs2", mock.MatchedBy(func(o *componentstore.ListOptions) bool { return true })).
		Return([]*model.ComponentTemplate{}, int64(0), nil).Once()
	var listRsp pb.ListTemplatesResponse
	err = h.ListTemplates(ctx, &pb.ListTemplatesRequest{SpaceId: "hs2"}, &listRsp)
	assert.NoError(t, err)

	tpl.On("GetByTemplateID", mock.Anything, "hen").Return(m, nil).Once()
	tpl.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil).Once()
	var se emptypb.Empty
	err = h.SetTemplateEnabled(ctx, &pb.SetTemplateEnabledRequest{TemplateId: "hen", Enabled: true}, &se)
	assert.NoError(t, err)

	tpl.On("GetByTemplateID", mock.Anything, "hst").Return(m, nil).Once()
	tpl.On("UpdateStatus", mock.Anything, uint64(10), "published").Return(nil).Once()
	err = h.SetTemplateStatus(ctx, &pb.SetTemplateStatusRequest{TemplateId: "hst", Status: "published"}, &se)
	assert.NoError(t, err)
}

func TestHandler_InstanceFlow(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	h := NewHandler(tplS, inst, sp, en)

	sp.On("GetBySpaceID", mock.Anything, "hi1").Return(&model.Space{SpaceID: "hi1"}, nil)
	env := &model.Environment{BaseModel: model.BaseModel{ID: 55}, EnvironmentID: "e55"}
	en.On("GetByEnvironmentID", mock.Anything, "e55").Return(env, nil)
	pt := publishedTemplate("htpl-i")
	tplS.On("GetByTemplateID", mock.Anything, "htpl-i").Return(pt, nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(55), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
	sp.On("IncrementComponentCountBySpaceID", mock.Anything, "hi1", 1).Return(nil)
	en.On("UpdateComponentCount", mock.Anything, uint64(55), 1).Return(nil)

	cfg, _ := structpb.NewStruct(map[string]any{})
	var cr pb.CreateInstanceResponse
	err := h.CreateInstance(ctx, &pb.CreateInstanceRequest{
		Name: "mysql_k8s", TemplateId: "htpl-i", SpaceId: "hi1", EnvironmentId: "e55", InputConfig: cfg,
	}, &cr)
	assert.NoError(t, err)

	cid := cr.Instance.ComponentId
	inst.On("GetByComponentID", mock.Anything, cid).Return(&model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 3}, ComponentID: cid, Name: "mysql_k8s",
	}, nil).Once()
	var gi pb.GetInstanceResponse
	err = h.GetInstance(ctx, &pb.GetInstanceRequest{ComponentId: cid}, &gi)
	assert.NoError(t, err)

	inst.On("ListBySpace", mock.Anything, "hi1", mock.MatchedBy(func(o *componentstore.ListOptions) bool { return true })).
		Return([]*model.ComponentInstance{{ComponentID: cid}}, int64(1), nil).Once()
	var li pb.ListInstancesResponse
	err = h.ListInstances(ctx, &pb.ListInstancesRequest{SpaceId: "hi1"}, &li)
	assert.NoError(t, err)

	inst.On("GetByComponentID", mock.Anything, cid).Return(&model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 3}, ComponentID: cid, TemplateID: "htpl-i", SpaceID: "hi1",
		EnvironmentID: func() *uint64 { v := uint64(55); return &v }(),
	}, nil)
	tplS.On("GetByTemplateID", mock.Anything, "htpl-i").Return(pt, nil)
	inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
	var ur pb.UpdateInstanceResponse
	err = h.UpdateInstance(ctx, &pb.UpdateInstanceRequest{ComponentId: cid, DisplayName: "x"}, &ur)
	assert.NoError(t, err)

	inst.On("GetByComponentID", mock.Anything, cid).Return(&model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 3}, ComponentID: cid, SpaceID: "hi1",
		EnvironmentID: func() *uint64 { v := uint64(55); return &v }(), ComponentType: "mysql",
	}, nil)
	inst.On("ListBySpace", mock.Anything, "hi1", mock.MatchedBy(func(o *componentstore.ListOptions) bool { return true })).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("ListSpaceScoped", mock.Anything, "hi1", mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("MarkForRemoval", mock.Anything, uint64(3), mock.Anything).Return(nil)
	var de emptypb.Empty
	err = h.DeleteInstance(ctx, &pb.DeleteInstanceRequest{ComponentId: cid}, &de)
	assert.NoError(t, err)

	ext, _ := structpb.NewStruct(map[string]any{"ext": true})
	tplS.On("GetByTemplateID", mock.Anything, "htpl-i").Return(pt, nil)
	inst.On("ListByEnvironment", mock.Anything, uint64(55), mock.AnythingOfType("*component.ListOptions")).
		Return([]*model.ComponentInstance{}, int64(0), nil)
	inst.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil)
	var imp pb.ImportInstanceResponse
	err = h.ImportInstance(ctx, &pb.ImportInstanceRequest{
		Name: "mysql_k8s", TemplateId: "htpl-i", SpaceId: "hi1", EnvironmentId: "e55", ExternalInfo: ext,
	}, &imp)
	assert.NoError(t, err)

	inst.On("GetByComponentID", mock.Anything, "ov").Return(&model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 11}, ComponentID: "ov",
	}, nil).Once()
	inst.On("UpdateOutputValues", mock.Anything, uint64(11), mock.Anything).Return(nil).Once()
	vals, _ := structpb.NewStruct(map[string]any{"z": float64(1)})
	var uo emptypb.Empty
	err = h.UpdateOutputValues(ctx, &pb.UpdateOutputValuesRequest{ComponentId: "ov", OutputValues: vals}, &uo)
	assert.NoError(t, err)

	inst.On("GetByComponentID", mock.Anything, "ov").Return(&model.ComponentInstance{
		BaseModel: model.BaseModel{ID: 11}, ComponentID: "ov", OutputValues: model.JSON([]byte(`{"z":1}`)),
	}, nil).Once()
	var gov pb.GetOutputValuesResponse
	err = h.GetOutputValues(ctx, &pb.GetOutputValuesRequest{ComponentId: "ov"}, &gov)
	assert.NoError(t, err)
}

func TestHandler_SpaceScopedHooksSurface(t *testing.T) {
	ctx := context.Background()
	tplS := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	env := new(mockEnvStore)
	h := NewHandler(tplS, inst, sp, env)

	var createRsp pb.CreateSpaceScopedComponentResponse
	err := h.CreateSpaceScopedComponent(ctx, &pb.CreateSpaceScopedComponentRequest{}, &createRsp)
	assert.Error(t, err)

	var getRsp pb.GetSpaceScopedComponentResponse
	err = h.GetSpaceScopedComponent(ctx, &pb.GetSpaceScopedComponentRequest{}, &getRsp)
	assert.Error(t, err)

	var updateRsp pb.UpdateSpaceScopedComponentResponse
	err = h.UpdateSpaceScopedComponent(ctx, &pb.UpdateSpaceScopedComponentRequest{}, &updateRsp)
	assert.Error(t, err)

	var empty emptypb.Empty
	err = h.DeleteSpaceScopedComponent(ctx, &pb.DeleteSpaceScopedComponentRequest{}, &empty)
	assert.Error(t, err)

	var listRsp pb.ListSpaceScopedComponentsResponse
	err = h.ListSpaceScopedComponents(ctx, &pb.ListSpaceScopedComponentsRequest{}, &listRsp)
	assert.Error(t, err)

	var deployRsp pb.DeploySpaceScopedComponentResponse
	err = h.DeploySpaceScopedComponent(ctx, &pb.DeploySpaceScopedComponentRequest{}, &deployRsp)
	assert.Error(t, err)
}
