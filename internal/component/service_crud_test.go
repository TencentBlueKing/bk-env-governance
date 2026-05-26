// Package component provides package functionality.
package component

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	componentstore "github.com/Tencent/bk-env-governance/pkg/store/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestNewService_WithAllOptions(t *testing.T) {
	tpl := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	en := new(mockEnvStore)
	v := depgraph.NewValidator()
	s := NewService(
		WithTemplateStore(tpl),
		WithInstanceStore(inst),
		WithSpaceStore(sp),
		WithEnvStore(en),
		WithDepValidator(v),
	)
	assert.NotNil(t, s)
}

func TestRegisterTemplate_ValidationAndSpacePath(t *testing.T) {
	ctx := context.Background()
	obj, _ := structpb.NewStruct(map[string]any{"type": "object"})

	t.Run("invalid name pattern", func(t *testing.T) {
		s := NewService()
		_, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
			Name: "Invalid", Version: "1.0.0", Provider: "p", SpaceId: "s",
		})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "CMP-VAL-009")
	})

	t.Run("missing version", func(t *testing.T) {
		s := NewService()
		_, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
			Name: "mysql-k8s", Provider: "p", SpaceId: "s",
		})
		st, _ := status.FromError(err)
		assert.Equal(t, codes.InvalidArgument, st.Code())
	})

	t.Run("missing provider", func(t *testing.T) {
		s := NewService()
		_, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
			Name: "mysql-k8s", Version: "1.0.0", SpaceId: "s",
		})
		st, _ := status.FromError(err)
		assert.Equal(t, codes.InvalidArgument, st.Code())
	})

	t.Run("space store error", func(t *testing.T) {
		sp := new(mockSpaceStore)
		tpl := new(mockTemplateStore)
		s := NewService(WithTemplateStore(tpl), WithSpaceStore(sp))
		sp.On("GetBySpaceID", mock.Anything, "s1").Return(nil, errors.New("db"))
		_, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
			Name: "mysql-k8s", Version: "1.0.0", Provider: "p", SpaceId: "s1",
			Category: "middleware", InputSchema: obj, OutputSchema: obj,
		})
		st, _ := status.FromError(err)
		assert.Equal(t, codes.Internal, st.Code())
	})

	t.Run("space not found", func(t *testing.T) {
		sp := new(mockSpaceStore)
		tpl := new(mockTemplateStore)
		s := NewService(WithTemplateStore(tpl), WithSpaceStore(sp))
		sp.On("GetBySpaceID", mock.Anything, "s1").Return(nil, nil)
		_, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
			Name: "mysql-k8s", Version: "1.0.0", Provider: "p", SpaceId: "s1",
			Category: "middleware", InputSchema: obj, OutputSchema: obj,
		})
		st, _ := status.FromError(err)
		assert.Equal(t, codes.NotFound, st.Code())
	})

	t.Run("global space dash", func(t *testing.T) {
		tpl := new(mockTemplateStore)
		s := NewService(WithTemplateStore(tpl))
		tpl.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil)
		resp, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
			Name: "mysql-k8s", Version: "1.0.0", Provider: "p", SpaceId: "-",
			Category: "middleware", InputSchema: obj, OutputSchema: obj,
		})
		assert.NoError(t, err)
		assert.NotNil(t, resp.Template)
		assert.Equal(t, "", resp.Template.SpaceId)
	})

	t.Run("invalid input schema", func(t *testing.T) {
		sp := new(mockSpaceStore)
		tpl := new(mockTemplateStore)
		s := NewService(WithTemplateStore(tpl), WithSpaceStore(sp))
		sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
		bad, _ := structpb.NewStruct(map[string]any{"type": "not-a-real-type"})
		_, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
			Name: "mysql-k8s", Version: "1.0.0", Provider: "p", SpaceId: "s1",
			InputSchema: bad,
		})
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "CMP-VAL-002")
	})

	t.Run("create error", func(t *testing.T) {
		sp := new(mockSpaceStore)
		tpl := new(mockTemplateStore)
		s := NewService(WithTemplateStore(tpl), WithSpaceStore(sp))
		sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
		tpl.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(errors.New("db"))
		_, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
			Name: "mysql-k8s", Version: "1.0.0", Provider: "p", SpaceId: "s1",
			Category: "middleware", InputSchema: obj, OutputSchema: obj,
		})
		st, _ := status.FromError(err)
		assert.Equal(t, codes.Internal, st.Code())
	})

	t.Run("success scoped space", func(t *testing.T) {
		sp := new(mockSpaceStore)
		tpl := new(mockTemplateStore)
		s := NewService(WithTemplateStore(tpl), WithSpaceStore(sp))
		sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
		tpl.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil)
		resp, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
			Name: "mysql-k8s", Version: "1.0.0", Provider: "p", SpaceId: "s1",
			Category: "middleware", InputSchema: obj, OutputSchema: obj,
		})
		assert.NoError(t, err)
		assert.Equal(t, "s1", resp.Template.SpaceId)
	})

	t.Run("deprecated component type dependencies are not persisted", func(t *testing.T) {
		sp := new(mockSpaceStore)
		tpl := new(mockTemplateStore)
		s := NewService(WithTemplateStore(tpl), WithSpaceStore(sp))
		sp.On("GetBySpaceID", mock.Anything, "s1").Return(&model.Space{SpaceID: "s1"}, nil)
		tpl.On("Create", mock.Anything, mock.MatchedBy(func(template *model.ComponentTemplate) bool {
			return len(template.ComponentTypeDependencies) == 0
		})).Return(nil)

		_, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
			Name:                      "mysql-k8s",
			Version:                   "1.0.0",
			Provider:                  "p",
			SpaceId:                   "s1",
			Category:                  "middleware",
			InputSchema:               obj,
			OutputSchema:              obj,
			ComponentTypeDependencies: []string{"cluster"},
		})
		assert.NoError(t, err)
	})
}

func TestRegisterTemplate_PluginPathErrors(t *testing.T) {
	ctx := context.Background()
	obj, _ := structpb.NewStruct(map[string]any{"type": "object"})
	tpl := new(mockTemplateStore)
	s := NewService(WithTemplateStore(tpl))
	tpl.On("GetByProviderAndComponentType", mock.Anything, "p", "mysql").Return(nil, errors.New("db"))
	_, err := s.RegisterTemplate(ctx, &pb.RegisterTemplateRequest{
		Name: "mysql-k8s", Version: "1.0.0", Provider: "p", ComponentType: "mysql",
		InputSchema: obj, OutputSchema: obj,
	})
	st, _ := status.FromError(err)
	assert.Equal(t, codes.Internal, st.Code())
}

func publishedTemplate(tid string) *model.ComponentTemplate {
	sch, _ := json.Marshal(map[string]any{"type": "object", "properties": map[string]any{}})
	return &model.ComponentTemplate{
		BaseModel:     model.BaseModel{ID: 10},
		TemplateID:    tid,
		Version:       "1.0.0",
		Status:        model.StatusPublished,
		Enabled:       true,
		ComponentType: "mysql",
		Provider:      "sys",
		InputSchema:   model.JSON(sch),
	}
}

func TestGetUpdateDeleteListTemplate(t *testing.T) {
	ctx := context.Background()
	tpl := new(mockTemplateStore)
	inst := new(mockInstanceStore)
	sp := new(mockSpaceStore)
	s := NewService(WithTemplateStore(tpl), WithInstanceStore(inst), WithSpaceStore(sp))

	t.Run("GetTemplate invalid id", func(t *testing.T) {
		_, err := s.GetTemplate(ctx, &pb.GetTemplateRequest{})
		st, _ := status.FromError(err)
		assert.Equal(t, codes.InvalidArgument, st.Code())
	})

	t.Run("GetTemplate not found", func(t *testing.T) {
		tpl.On("GetByTemplateID", mock.Anything, "x").Return(nil, nil).Once()
		_, err := s.GetTemplate(ctx, &pb.GetTemplateRequest{TemplateId: "x"})
		st, _ := status.FromError(err)
		assert.Equal(t, codes.NotFound, st.Code())
	})

	t.Run("GetTemplate ok", func(t *testing.T) {
		m := publishedTemplate("tpl-a")
		tpl.On("GetByTemplateID", mock.Anything, "tpl-a").Return(m, nil).Once()
		resp, err := s.GetTemplate(ctx, &pb.GetTemplateRequest{TemplateId: "tpl-a"})
		assert.NoError(t, err)
		assert.Equal(t, "tpl-a", resp.Template.TemplateId)
	})

	t.Run("UpdateTemplate schema ok", func(t *testing.T) {
		m := publishedTemplate("tpl-u")
		obj, _ := structpb.NewStruct(map[string]any{"type": "object"})
		tpl.On("GetByTemplateID", mock.Anything, "tpl-u").Return(m, nil).Once()
		tpl.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil).Once()
		resp, err := s.UpdateTemplate(ctx, &pb.UpdateTemplateRequest{
			TemplateId: "tpl-u", DisplayName: "d", InputSchema: obj,
		})
		assert.NoError(t, err)
		assert.Equal(t, "d", resp.Template.DisplayName)
	})

	t.Run("DeleteTemplate blocked by instances", func(t *testing.T) {
		m := publishedTemplate("tpl-d")
		tpl.On("GetByTemplateID", mock.Anything, "tpl-d").Return(m, nil).Once()
		inst.On("CountByTemplate", mock.Anything, "tpl-d").Return(int64(1), nil).Once()
		err := s.DeleteTemplate(ctx, &pb.DeleteTemplateRequest{TemplateId: "tpl-d"})
		st, _ := status.FromError(err)
		assert.Equal(t, codes.FailedPrecondition, st.Code())
	})

	t.Run("DeleteTemplate force skips count", func(t *testing.T) {
		m := publishedTemplate("tpl-f")
		tpl.On("GetByTemplateID", mock.Anything, "tpl-f").Return(m, nil).Once()
		tpl.On("Delete", mock.Anything, uint64(10)).Return(nil).Once()
		err := s.DeleteTemplate(ctx, &pb.DeleteTemplateRequest{TemplateId: "tpl-f", Force: true})
		assert.NoError(t, err)
	})

	t.Run("ListTemplates space required", func(t *testing.T) {
		_, err := s.ListTemplates(ctx, &pb.ListTemplatesRequest{})
		st, _ := status.FromError(err)
		assert.Equal(t, codes.InvalidArgument, st.Code())
	})

	t.Run("ListTemplates global dash", func(t *testing.T) {
		tpl.On("ListBySpace", mock.Anything, "", mock.MatchedBy(func(*componentstore.ListOptions) bool { return true })).
			Return([]*model.ComponentTemplate{}, int64(0), nil).Once()
		_, err := s.ListTemplates(ctx, &pb.ListTemplatesRequest{SpaceId: "-"})
		assert.NoError(t, err)
	})

	t.Run("ListTemplates with space", func(t *testing.T) {
		sp.On("GetBySpaceID", mock.Anything, "s2").Return(&model.Space{SpaceID: "s2"}, nil).Once()
		tpl.On("ListBySpace", mock.Anything, "s2", mock.MatchedBy(func(*componentstore.ListOptions) bool { return true })).
			Return([]*model.ComponentTemplate{publishedTemplate("t1")}, int64(1), nil).Once()
		resp, err := s.ListTemplates(ctx, &pb.ListTemplatesRequest{
			SpaceId:       "s2",
			Page:          1,
			PageSize:      10,
			Category:      "c",
			Provider:      "p",
			ComponentType: "mysql",
			Status:        "published",
			Keyword:       "k",
		})
		assert.NoError(t, err)
		assert.Equal(t, int32(1), resp.Total)
	})

	t.Run("SetTemplateEnabled", func(t *testing.T) {
		m := publishedTemplate("tpl-e")
		tpl.On("GetByTemplateID", mock.Anything, "tpl-e").Return(m, nil).Once()
		tpl.On(
			"Update",
			mock.Anything,
			mock.MatchedBy(func(x *model.ComponentTemplate) bool { return !x.Enabled }),
		).Return(nil).Once()
		err := s.SetTemplateEnabled(ctx, &pb.SetTemplateEnabledRequest{TemplateId: "tpl-e", Enabled: false})
		assert.NoError(t, err)
	})

	t.Run("SetTemplateStatus", func(t *testing.T) {
		m := publishedTemplate("tpl-st")
		tpl.On("GetByTemplateID", mock.Anything, "tpl-st").Return(m, nil).Once()
		tpl.On("UpdateStatus", mock.Anything, uint64(10), "deprecated").Return(nil).Once()
		err := s.SetTemplateStatus(ctx, &pb.SetTemplateStatusRequest{TemplateId: "tpl-st", Status: "deprecated"})
		assert.NoError(t, err)
	})
}
