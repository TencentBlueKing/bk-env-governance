// Package component provides package functionality.
package component

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func deprecatedRegisterRequest(version, status string) *pb.RegisterTemplateRequest {
	input, _ := structpb.NewStruct(map[string]any{"type": "object"})
	output, _ := structpb.NewStruct(map[string]any{"type": "object"})
	return &pb.RegisterTemplateRequest{
		Name:          "listener",
		Provider:      "system",
		ComponentType: "listener",
		Version:       version,
		Category:      "network",
		InputSchema:   input,
		OutputSchema:  output,
		Status:        status,
	}
}

func TestRegisterTemplate_声明deprecated状态(t *testing.T) {
	t.Parallel()

	t.Run("新建时按声明写入 deprecated", func(t *testing.T) {
		store := new(mockTemplateStore)
		svc := NewService(WithTemplateStore(store))
		store.On("GetByProviderAndComponentType", mock.Anything, "system", "listener").Return(nil, nil)
		store.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil)

		_, err := svc.RegisterTemplate(context.Background(), deprecatedRegisterRequest("1.0.0", "deprecated"))
		require.NoError(t, err)
		store.AssertCalled(t, "Create", mock.Anything, mock.MatchedBy(func(tpl *model.ComponentTemplate) bool {
			return tpl.Status == model.StatusDeprecated
		}))
	})

	t.Run("升级版本时状态写回 deprecated", func(t *testing.T) {
		store := new(mockTemplateStore)
		svc := NewService(WithTemplateStore(store))
		existing := &model.ComponentTemplate{
			TemplateID: "tpl-listener", Provider: "system", ComponentType: "listener",
			Version: "1.0.0", Status: model.StatusPublished, Enabled: true,
		}
		store.On("GetByProviderAndComponentType", mock.Anything, "system", "listener").Return(existing, nil)
		store.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil)

		_, err := svc.RegisterTemplate(context.Background(), deprecatedRegisterRequest("1.0.1", "deprecated"))
		require.NoError(t, err)
		assert.Equal(t, model.StatusDeprecated, existing.Status)
	})

	t.Run("同版本幂等跳过时状态不变", func(t *testing.T) {
		store := new(mockTemplateStore)
		svc := NewService(WithTemplateStore(store))
		existing := &model.ComponentTemplate{
			TemplateID: "tpl-listener", Provider: "system", ComponentType: "listener",
			Version: "1.0.0", Status: model.StatusPublished, Enabled: true,
		}
		store.On("GetByProviderAndComponentType", mock.Anything, "system", "listener").Return(existing, nil)

		_, err := svc.RegisterTemplate(context.Background(), deprecatedRegisterRequest("1.0.0", "deprecated"))
		require.NoError(t, err)
		assert.Equal(t, model.StatusPublished, existing.Status)
		store.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
	})

	t.Run("非法状态拒绝", func(t *testing.T) {
		store := new(mockTemplateStore)
		svc := NewService(WithTemplateStore(store))
		_, err := svc.RegisterTemplate(context.Background(), deprecatedRegisterRequest("1.0.0", "unknown"))
		require.ErrorContains(t, err, "模板状态非法")
	})

	t.Run("空状态默认 published", func(t *testing.T) {
		store := new(mockTemplateStore)
		svc := NewService(WithTemplateStore(store))
		store.On("GetByProviderAndComponentType", mock.Anything, "system", "listener").Return(nil, nil)
		store.On("Create", mock.Anything, mock.AnythingOfType("*model.ComponentTemplate")).Return(nil)

		_, err := svc.RegisterTemplate(context.Background(), deprecatedRegisterRequest("1.0.0", ""))
		require.NoError(t, err)
		store.AssertCalled(t, "Create", mock.Anything, mock.MatchedBy(func(tpl *model.ComponentTemplate) bool {
			return tpl.Status == model.StatusPublished
		}))
	})
}
