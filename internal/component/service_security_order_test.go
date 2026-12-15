package component

import (
	"context"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestUpdateSpaceScopedSecurityRollback(t *testing.T) {
	spaceScoped := &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 12},
		ComponentID:       "cid-rollback",
		SpaceID:           "space-real",
		Name:              "shared",
		ComponentType:     "mysql",
		HasPendingChanges: true,
		DesiredConfig:     model.JSON(`{"port":3306,"hooks":[]}`),
		Dependencies:      model.JSON(`[]`),
	}

	az := &recordingAuthorizer{allowed: map[string]bool{}}
	inst := new(mockInstanceStore)
	inst.On("GetByComponentID", mock.Anything, "cid-rollback").Return(spaceScoped, nil)
	svc := NewService(WithInstanceStore(inst), WithAuthorizer(az))
	ctx := withUser(context.Background(), "stranger")

	input, err := structpb.NewStruct(map[string]any{"port": float64(9999)})
	require.NoError(t, err)
	_, err = svc.UpdateSpaceScopedComponent(ctx, &pb.UpdateSpaceScopedComponentRequest{
		SpaceId:     "space-real",
		ComponentId: "cid-rollback",
		InputConfig: input,
		Hooks: []*pb.ComponentHookSpec{{
			Name: "BadName", HookEvent: "afterCreate", TemplateRef: "http-hook",
		}},
	})
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok)
	require.Equal(t, codes.PermissionDenied, st.Code())
	require.NotContains(t, err.Error(), "hooks[")
	inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
	require.JSONEq(t, `{"port":3306,"hooks":[]}`, string(spaceScoped.DesiredConfig))
}
