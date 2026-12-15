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

type recordingAuthorizer struct {
	allowed map[string]bool
	calls   []*auth.CheckRequest
}

func (a *recordingAuthorizer) CheckPermission(_ context.Context, req *auth.CheckRequest) (*auth.CheckResult, error) {
	a.calls = append(a.calls, req)
	key := req.UserID + "|" + req.SpaceID + "|" + req.Permission
	allowed := a.allowed[key]
	if !allowed {
		allowed = a.allowed[req.UserID+"|*|"+req.Permission]
	}
	return &auth.CheckResult{Allowed: allowed, Reason: "denied"}, nil
}

func withUser(ctx context.Context, userID string) context.Context {
	return auth.WithUserInfo(ctx, auth.UserInfo{UserID: userID, Username: userID})
}

func TestResourceScopedAuthorization(t *testing.T) {
	envID := uint64(42)
	instance := &model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 9},
		ComponentID:   "cid-auth",
		SpaceID:       "space-real",
		EnvironmentID: &envID,
		Name:          "mysql",
		DesiredConfig: model.JSON(`{"port":3306}`),
	}

	newSvc := func(authorizer auth.Authorizer) (*Service, *mockInstanceStore) {
		inst := new(mockInstanceStore)
		inst.On("GetByComponentID", mock.Anything, "cid-auth").Return(instance, nil)
		inst.On("Update", mock.Anything, mock.AnythingOfType("*model.ComponentInstance")).Return(nil).Maybe()
		return NewService(WithInstanceStore(inst), WithAuthorizer(authorizer)), inst
	}

	t.Run("admin get and update with real space id", func(t *testing.T) {
		az := &recordingAuthorizer{allowed: map[string]bool{
			"admin|space-real|component:read":   true,
			"admin|space-real|component:update": true,
		}}
		svc, _ := newSvc(az)
		ctx := withUser(context.Background(), "admin")
		_, err := svc.GetInstance(ctx, &pb.GetInstanceRequest{ComponentId: "cid-auth"})
		require.NoError(t, err)
		_, err = svc.UpdateInstance(ctx, &pb.UpdateInstanceRequest{ComponentId: "cid-auth", DisplayName: "x"})
		require.NoError(t, err)
		require.NotEmpty(t, az.calls)
		for _, call := range az.calls {
			require.Equal(t, "space-real", call.SpaceID)
		}
	})

	t.Run("viewer can read but not update", func(t *testing.T) {
		az := &recordingAuthorizer{allowed: map[string]bool{
			"viewer|space-real|component:read": true,
		}}
		svc, inst := newSvc(az)
		ctx := withUser(context.Background(), "viewer")
		_, err := svc.GetInstance(ctx, &pb.GetInstanceRequest{ComponentId: "cid-auth"})
		require.NoError(t, err)
		_, err = svc.UpdateInstance(ctx, &pb.UpdateInstanceRequest{ComponentId: "cid-auth", DisplayName: "x"})
		require.Error(t, err)
		st, ok := status.FromError(err)
		require.True(t, ok)
		require.Equal(t, codes.PermissionDenied, st.Code())
		inst.AssertNotCalled(t, "Update", mock.Anything, mock.Anything)
	})

	t.Run("non-member denied get", func(t *testing.T) {
		az := &recordingAuthorizer{allowed: map[string]bool{}}
		svc, _ := newSvc(az)
		ctx := withUser(context.Background(), "stranger")
		_, err := svc.GetInstance(ctx, &pb.GetInstanceRequest{ComponentId: "cid-auth"})
		require.Error(t, err)
		st, ok := status.FromError(err)
		require.True(t, ok)
		require.Equal(t, codes.PermissionDenied, st.Code())
	})

	t.Run("cross space denied without revealing existence detail", func(t *testing.T) {
		az := &recordingAuthorizer{allowed: map[string]bool{
			"admin|space-other|component:read": true,
		}}
		svc, _ := newSvc(az)
		ctx := withUser(context.Background(), "admin")
		_, err := svc.GetInstance(ctx, &pb.GetInstanceRequest{ComponentId: "cid-auth"})
		require.Error(t, err)
		require.NotContains(t, err.Error(), "hooks[")
	})
}
