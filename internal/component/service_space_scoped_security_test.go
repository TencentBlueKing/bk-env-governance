package component

import (
	"context"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestUpdateSpaceScopedAuthorizationBeforeHookValidation(t *testing.T) {
	spaceScoped := &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 11},
		ComponentID:       "cid-space",
		SpaceID:           "space-real",
		EnvironmentID:     nil,
		Name:              "shared-mysql",
		ComponentType:     "mysql",
		HasPendingChanges: true,
		DesiredConfig:     model.JSON(`{"port":3306}`),
	}

	t.Run("unauthorized invalid hook returns permission error without hook details", func(t *testing.T) {
		az := &recordingAuthorizer{allowed: map[string]bool{}}
		inst := new(mockInstanceStore)
		inst.On("GetByComponentID", mock.Anything, "cid-space").Return(spaceScoped, nil)
		svc := NewService(WithInstanceStore(inst), WithAuthorizer(az))
		ctx := withUser(context.Background(), "stranger")
		_, err := svc.UpdateSpaceScopedComponent(ctx, &pb.UpdateSpaceScopedComponentRequest{
			SpaceId:     "space-real",
			ComponentId: "cid-space",
			Hooks: []*pb.ComponentHookSpec{{
				Name: "BadName", HookEvent: "afterCreate", TemplateRef: "http-hook",
			}},
		})
		require.Error(t, err)
		st, ok := status.FromError(err)
		require.True(t, ok)
		require.Equal(t, codes.PermissionDenied, st.Code())
		require.NotContains(t, err.Error(), "hooks[")
		require.NotContains(t, err.Error(), "BadName")
		inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
		require.NotEmpty(t, az.calls)
		require.Equal(t, auth.PermSpaceUpdate, az.calls[0].Permission)
		require.Equal(t, "space-real", az.calls[0].SpaceID)
	})

	t.Run("cross space denied", func(t *testing.T) {
		az := &recordingAuthorizer{allowed: map[string]bool{
			"admin|space-other|space:update": true,
		}}
		inst := new(mockInstanceStore)
		inst.On("GetByComponentID", mock.Anything, "cid-space").Return(spaceScoped, nil)
		svc := NewService(WithInstanceStore(inst), WithAuthorizer(az))
		ctx := withUser(context.Background(), "admin")
		_, err := svc.UpdateSpaceScopedComponent(ctx, &pb.UpdateSpaceScopedComponentRequest{
			SpaceId:     "space-other",
			ComponentId: "cid-space",
			Hooks: []*pb.ComponentHookSpec{{
				Name: "BadName", HookEvent: "afterCreate", TemplateRef: "no-such",
			}},
		})
		require.Error(t, err)
		require.NotContains(t, err.Error(), "hooks[")
		inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
	})

	t.Run("disguised env-scoped rejected before hook validate", func(t *testing.T) {
		envID := uint64(7)
		envScoped := *spaceScoped
		envScoped.EnvironmentID = &envID
		az := &recordingAuthorizer{allowed: map[string]bool{
			"admin|space-real|space:update": true,
		}}
		inst := new(mockInstanceStore)
		inst.On("GetByComponentID", mock.Anything, "cid-space").Return(&envScoped, nil)
		svc := NewService(WithInstanceStore(inst), WithAuthorizer(az))
		ctx := withUser(context.Background(), "admin")
		_, err := svc.UpdateSpaceScopedComponent(ctx, &pb.UpdateSpaceScopedComponentRequest{
			SpaceId:     "space-real",
			ComponentId: "cid-space",
			Hooks: []*pb.ComponentHookSpec{{
				Name: "BadName", HookEvent: "afterCreate", TemplateRef: "no-such",
			}},
		})
		require.Error(t, err)
		require.NotContains(t, err.Error(), "hooks[")
		inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
	})
}
