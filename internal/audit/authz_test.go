// Package audit provides package functionality.
package audit

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/audit"
	memberpb "github.com/Tencent/bk-env-governance/api/proto/member"
	"github.com/Tencent/bk-env-governance/internal/member"
	"github.com/Tencent/bk-env-governance/pkg/store/audit"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// stubMemberPermClient implements memberPermissionsClient for tests.
type stubMemberPermClient struct {
	fn func(ctx context.Context, in *memberpb.GetUserPermissionsRequest) (*memberpb.GetUserPermissionsResponse, error)
}

func (s *stubMemberPermClient) GetUserPermissions(
	ctx context.Context,
	in *memberpb.GetUserPermissionsRequest,
	_ ...grpc.CallOption,
) (*memberpb.GetUserPermissionsResponse, error) {
	if s.fn != nil {
		return s.fn(ctx, in)
	}
	return &memberpb.GetUserPermissionsResponse{
		Role:  member.RoleSpaceAdmin,
		Scope: &memberpb.MemberScope{Type: model.ScopeTypeSpace},
	}, nil
}

func testIncomingCtxWithUser(userID string) context.Context {
	md := metadata.Pairs("x-user-id", userID)
	return metadata.NewIncomingContext(context.Background(), md)
}

func auditTestSvc(logStore *MockAuditLogStore, extra ...ServiceOption) *Service {
	o := []ServiceOption{WithAuditLogStore(logStore), WithMemberClient(&stubMemberPermClient{})}
	return NewService(append(o, extra...)...)
}

func TestAuthz_rowAuthzFromMemberPermissions(t *testing.T) {
	t.Parallel()
	uid := "alice"
	assert.Nil(t, rowAuthzFromMemberPermissions(uid, &memberpb.GetUserPermissionsResponse{
		Role: member.RoleSpaceAdmin,
	}))
	f := rowAuthzFromMemberPermissions(uid, &memberpb.GetUserPermissionsResponse{
		Role:  member.RoleViewer,
		Scope: &memberpb.MemberScope{Type: model.ScopeTypeSpace},
	})
	require.NotNil(t, f)
	assert.Equal(t, audit.RowAuthzModeSpaceNonAdmin, f.Mode)
	assert.Equal(t, uid, f.UserID)

	f2 := rowAuthzFromMemberPermissions(uid, &memberpb.GetUserPermissionsResponse{
		Role:  member.RoleDeveloper,
		Scope: &memberpb.MemberScope{Type: model.ScopeTypeEnvironment, EnvironmentIds: []string{"e1", "e2"}},
	})
	require.NotNil(t, f2)
	assert.Equal(t, audit.RowAuthzModeEnvironment, f2.Mode)
	assert.Equal(t, []string{"e1", "e2"}, f2.EnvIDs)
}

func TestAuthz_auditLogVisible(t *testing.T) {
	t.Parallel()
	uid := "u1"
	log := &model.AuditLog{
		Operator: model.AuditOperator{UserID: "other"},
		Labels:   map[string]string{},
	}
	assert.True(t, auditLogVisible(log, nil))

	log2 := &model.AuditLog{Operator: model.AuditOperator{UserID: uid}, Labels: map[string]string{}}
	assert.True(t, auditLogVisible(log2, &audit.RowAuthzFilter{Mode: audit.RowAuthzModeSpaceNonAdmin, UserID: uid}))

	log3 := &model.AuditLog{Operator: model.AuditOperator{UserID: "x"}, Labels: map[string]string{"environment_id": "e1"}}
	assert.True(t, auditLogVisible(log3, &audit.RowAuthzFilter{Mode: audit.RowAuthzModeSpaceNonAdmin, UserID: uid}))

	log4 := &model.AuditLog{Operator: model.AuditOperator{UserID: "x"}, Labels: map[string]string{}}
	assert.False(t, auditLogVisible(log4, &audit.RowAuthzFilter{Mode: audit.RowAuthzModeSpaceNonAdmin, UserID: uid}))

	log5 := &model.AuditLog{Operator: model.AuditOperator{UserID: "x"}, Labels: map[string]string{"environment_id": "e9"}}
	assert.False(t, auditLogVisible(log5, &audit.RowAuthzFilter{
		Mode:   audit.RowAuthzModeEnvironment,
		UserID: uid,
		EnvIDs: []string{"e1"},
	}))

	log6 := &model.AuditLog{Operator: model.AuditOperator{UserID: "x"}, Labels: map[string]string{"environment_id": "e1"}}
	assert.True(t, auditLogVisible(log6, &audit.RowAuthzFilter{
		Mode:   audit.RowAuthzModeEnvironment,
		UserID: uid,
		EnvIDs: []string{"e1"},
	}))
}

func TestAuthz_ListAuditLogs_nonMemberPermissionDenied(t *testing.T) {
	t.Parallel()
	logStore := new(MockAuditLogStore)
	stub := &stubMemberPermClient{
		fn: func(ctx context.Context, in *memberpb.GetUserPermissionsRequest) (*memberpb.GetUserPermissionsResponse, error) {
			return nil, status.Error(codes.NotFound, "MBR-NF-001")
		},
	}
	svc := NewService(WithAuditLogStore(logStore), WithMemberClient(stub))
	_, err := svc.ListAuditLogs(testIncomingCtxWithUser("ghost"), &pb.ListAuditLogsRequest{SpaceId: "s1"})
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestAuthz_ListAuditLogs_viewerPassesRowFilterToStore(t *testing.T) {
	t.Parallel()
	logStore := new(MockAuditLogStore)
	stub := &stubMemberPermClient{
		fn: func(ctx context.Context, in *memberpb.GetUserPermissionsRequest) (*memberpb.GetUserPermissionsResponse, error) {
			return &memberpb.GetUserPermissionsResponse{
				Role:  member.RoleViewer,
				Scope: &memberpb.MemberScope{Type: model.ScopeTypeSpace},
			}, nil
		},
	}
	svc := NewService(WithAuditLogStore(logStore), WithMemberClient(stub))
	logStore.On("List", mock.Anything, mock.MatchedBy(func(o *audit.AuditLogListOptions) bool {
		return o.SpaceID == "s1" && o.RowAuthz != nil &&
			o.RowAuthz.Mode == audit.RowAuthzModeSpaceNonAdmin && o.RowAuthz.UserID == "bob"
	})).Return([]*model.AuditLog{}, int64(0), nil)

	_, err := svc.ListAuditLogs(testIncomingCtxWithUser("bob"), &pb.ListAuditLogsRequest{
		SpaceId:  "s1",
		Page:     1,
		PageSize: 10,
	})
	require.NoError(t, err)
	logStore.AssertExpectations(t)
}

func TestAuthz_ListAuditLogs_envScopedUsesEnvIDs(t *testing.T) {
	t.Parallel()
	logStore := new(MockAuditLogStore)
	stub := &stubMemberPermClient{
		fn: func(ctx context.Context, in *memberpb.GetUserPermissionsRequest) (*memberpb.GetUserPermissionsResponse, error) {
			return &memberpb.GetUserPermissionsResponse{
				Role:  member.RoleDeveloper,
				Scope: &memberpb.MemberScope{Type: model.ScopeTypeEnvironment, EnvironmentIds: []string{"env-a"}},
			}, nil
		},
	}
	svc := NewService(WithAuditLogStore(logStore), WithMemberClient(stub))
	logStore.On("List", mock.Anything, mock.MatchedBy(func(o *audit.AuditLogListOptions) bool {
		return o.RowAuthz != nil && o.RowAuthz.Mode == audit.RowAuthzModeEnvironment &&
			len(o.RowAuthz.EnvIDs) == 1 && o.RowAuthz.EnvIDs[0] == "env-a"
	})).Return([]*model.AuditLog{}, int64(0), nil)

	_, err := svc.ListAuditLogs(testIncomingCtxWithUser("dev1"), &pb.ListAuditLogsRequest{SpaceId: "s1"})
	require.NoError(t, err)
}

func TestAuthz_GetAuditLog_permissionDeniedWhenNotVisible(t *testing.T) {
	t.Parallel()
	logStore := new(MockAuditLogStore)
	stub := &stubMemberPermClient{
		fn: func(ctx context.Context, in *memberpb.GetUserPermissionsRequest) (*memberpb.GetUserPermissionsResponse, error) {
			return &memberpb.GetUserPermissionsResponse{
				Role:  member.RoleViewer,
				Scope: &memberpb.MemberScope{Type: model.ScopeTypeSpace},
			}, nil
		},
	}
	svc := NewService(WithAuditLogStore(logStore), WithMemberClient(stub))
	logStore.On("Get", mock.Anything, uint64(9)).Return(&model.AuditLog{
		BaseModel:    model.BaseModel{ID: 9},
		SpaceID:      "s1",
		RequestID:    "r",
		Category:     "space",
		Action:       "update",
		ResourceType: "space",
		ResourceID:   "s1",
		ResourceName: "S",
		Operator:     model.AuditOperator{UserID: "admin", Username: "admin"},
		Result:       "success",
		Labels:       map[string]string{},
		BeforeState:  model.JSON(`{}`),
		AfterState:   model.JSON(`{}`),
	}, nil)

	_, err := svc.GetAuditLog(testIncomingCtxWithUser("viewer1"), &pb.GetAuditLogRequest{LogId: "9"})
	require.Error(t, err)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestAuthz_GetAuditLog_spaceAdminCanReadSpaceLevelLog(t *testing.T) {
	t.Parallel()
	logStore := new(MockAuditLogStore)
	svc := auditTestSvc(logStore)
	logStore.On("Get", mock.Anything, uint64(11)).Return(&model.AuditLog{
		BaseModel:    model.BaseModel{ID: 11},
		SpaceID:      "s1",
		RequestID:    "r2",
		Category:     "space",
		Action:       "update",
		ResourceType: "space",
		ResourceID:   "s1",
		ResourceName: "S",
		Operator:     model.AuditOperator{UserID: "other", Username: "o"},
		Result:       "success",
		Labels:       map[string]string{},
		BeforeState:  model.JSON(`{}`),
		AfterState:   model.JSON(`{}`),
	}, nil)

	out, err := svc.GetAuditLog(testIncomingCtxWithUser("admin1"), &pb.GetAuditLogRequest{LogId: "11"})
	require.NoError(t, err)
	require.NotNil(t, out.Log)
	assert.Equal(t, "11", out.Log.Id)
}

func TestAuthz_GetResourceHistory_emptyNoAuthzCall(t *testing.T) {
	t.Parallel()
	logStore := new(MockAuditLogStore)
	svc := auditTestSvc(logStore)
	logStore.On("List", mock.Anything, mock.MatchedBy(func(o *audit.AuditLogListOptions) bool {
		return o.ResourceType == "environment" && o.ResourceID == "e404" && o.Page == 1 && o.PageSize == 1
	})).Return([]*model.AuditLog{}, int64(0), nil)

	out, err := svc.GetResourceHistory(context.Background(), &pb.GetResourceHistoryRequest{
		ResourceType: "environment", ResourceId: "e404", Page: 1, PageSize: 20,
	})
	require.NoError(t, err)
	assert.Empty(t, out.Logs)
	assert.Zero(t, out.Total)
}

func TestAuthz_GetResourceHistory_secondListUsesRowAuthz(t *testing.T) {
	t.Parallel()
	logStore := new(MockAuditLogStore)
	stub := &stubMemberPermClient{
		fn: func(ctx context.Context, in *memberpb.GetUserPermissionsRequest) (*memberpb.GetUserPermissionsResponse, error) {
			return &memberpb.GetUserPermissionsResponse{
				Role:  member.RoleDeveloper,
				Scope: &memberpb.MemberScope{Type: model.ScopeTypeEnvironment, EnvironmentIds: []string{"env-x"}},
			}, nil
		},
	}
	svc := NewService(WithAuditLogStore(logStore), WithMemberClient(stub))

	peekLog := &model.AuditLog{
		BaseModel: model.BaseModel{ID: 1}, SpaceID: "s9", RequestID: "p",
		Category: "environment", Action: "update", ResourceType: "environment", ResourceID: "e1",
		ResourceName: "E", Operator: model.AuditOperator{UserID: "u", Username: "u"},
		Result: "success", Labels: map[string]string{"environment_id": "env-x"},
		BeforeState: model.JSON(`{}`), AfterState: model.JSON(`{}`),
	}
	logStore.On("List", mock.Anything, mock.MatchedBy(func(o *audit.AuditLogListOptions) bool {
		return o.Page == 1 && o.PageSize == 1 && o.RowAuthz == nil
	})).Return([]*model.AuditLog{peekLog}, int64(3), nil).Once()

	logStore.On("List", mock.Anything, mock.MatchedBy(func(o *audit.AuditLogListOptions) bool {
		return o.RowAuthz != nil && o.RowAuthz.Mode == audit.RowAuthzModeEnvironment
	})).Return([]*model.AuditLog{peekLog}, int64(3), nil).Once()

	_, err := svc.GetResourceHistory(testIncomingCtxWithUser("dev"), &pb.GetResourceHistoryRequest{
		ResourceType: "environment", ResourceId: "e1", Page: 1, PageSize: 20,
	})
	require.NoError(t, err)
	logStore.AssertExpectations(t)
}

func TestAuthz_resolveQueryErrors(t *testing.T) {
	t.Parallel()
	svc := NewService(WithAuditLogStore(new(MockAuditLogStore)), WithMemberClient(&stubMemberPermClient{}))
	_, err := svc.resolveQueryAuthz(context.Background(), "")
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = svc.resolveQueryAuthz(context.Background(), "s")
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	svc2 := NewService(WithAuditLogStore(new(MockAuditLogStore)))
	_, err = svc2.resolveQueryAuthz(testIncomingCtxWithUser("u"), "s")
	assert.Equal(t, codes.Internal, status.Code(err))

	stub := &stubMemberPermClient{
		fn: func(ctx context.Context, in *memberpb.GetUserPermissionsRequest) (*memberpb.GetUserPermissionsResponse, error) {
			return nil, errors.New("rpc down")
		},
	}
	svc3 := NewService(WithAuditLogStore(new(MockAuditLogStore)), WithMemberClient(stub))
	_, err = svc3.resolveQueryAuthz(testIncomingCtxWithUser("u"), "s")
	assert.ErrorContains(t, err, "rpc down")
}
