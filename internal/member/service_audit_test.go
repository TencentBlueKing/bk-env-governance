// Package member provides package functionality.
package member

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	auditpb "github.com/Tencent/bk-env-governance/api/proto/audit"
	pb "github.com/Tencent/bk-env-governance/api/proto/member"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

type auditStubClient struct {
	mu    sync.Mutex
	calls []*auditpb.RecordAuditLogRequest
	done  chan struct{}
}

func (a *auditStubClient) RecordAuditLog(
	ctx context.Context,
	in *auditpb.RecordAuditLogRequest,
	_ ...grpc.CallOption,
) (*auditpb.RecordAuditLogResponse, error) {
	a.mu.Lock()
	a.calls = append(a.calls, in)
	a.mu.Unlock()
	if a.done != nil {
		select {
		case a.done <- struct{}{}:
		default:
		}
	}
	return &auditpb.RecordAuditLogResponse{}, nil
}

func (a *auditStubClient) last() *auditpb.RecordAuditLogRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.calls) == 0 {
		return nil
	}
	return a.calls[len(a.calls)-1]
}

func waitAuditMember(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for audit Record")
	}
}

type errUpdateMemberStore struct {
	*fakeMemberStore
}

func (e *errUpdateMemberStore) Update(ctx context.Context, member *model.Member) error {
	return errors.New("db down")
}

func TestAudit_AddMember_Success(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	spaceID := "space-audit-1"
	ss.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 0)

	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithAuditHelper(ah))
	ctx := testutil.MockContext("op1", "operator", "Operator")

	resp, err := svc.AddMember(ctx, &pb.AddMemberRequest{
		SpaceId:   spaceID,
		UserId:    "user-new",
		UserName:  "New User",
		UserEmail: "n@example.com",
		Role:      RoleViewer,
		Scope:     &pb.MemberScope{Type: model.ScopeTypeSpace},
	})
	require.NoError(t, err)
	require.NotNil(t, resp.Member)

	waitAuditMember(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "space", req.GetCategory())
	assert.Equal(t, "add", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	assert.Equal(t, spaceID, req.GetSpaceId())
	assert.Equal(t, "user-new", req.GetResourceId())
	require.NotNil(t, req.GetAfterState())
	assert.Equal(t, RoleViewer, req.GetAfterState().GetFields()["role"].GetStringValue())
}

func TestAudit_AddMember_FailedWhenExists(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	spaceID := "space-audit-1"
	ss.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 0)

	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithAuditHelper(ah))
	ctx := testutil.MockContext("op1", "operator", "Operator")

	first := &pb.AddMemberRequest{
		SpaceId: spaceID, UserId: "dup", UserName: "D", UserEmail: "d@e.com",
		Role: RoleViewer, Scope: &pb.MemberScope{Type: model.ScopeTypeSpace},
	}
	_, err := svc.AddMember(ctx, first)
	require.NoError(t, err)
	// drain first audit
	waitAuditMember(t, stub.done)
	_ = stub.last()

	_, err = svc.AddMember(ctx, first)
	require.Error(t, err)
	waitAuditMember(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "add", req.GetAction())
	assert.Equal(t, "failed", req.GetResult())
}

func TestAudit_RemoveMember_Success(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 8)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	spaceID := "space-auth-1"
	ss.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 2)
	ms.seed(newTestMember(spaceID, "admin1", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	ms.seed(newTestMember(spaceID, "admin2", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	ms.seed(newTestMember(spaceID, "viewer1", RoleViewer, model.ScopeTypeSpace, nil, nil))
	authorizer := newFakeAuthorizer(ms, ss)
	svc := NewService(
		WithMemberStore(ms),
		WithSpaceStore(ss),
		WithServiceAuthorizer(authorizer),
		WithAuditHelper(ah),
	)

	err := svc.RemoveMember(ctxWithUser("admin1"), &pb.RemoveMemberRequest{
		SpaceId: spaceID,
		UserId:  "viewer1",
	})
	require.NoError(t, err)
	waitAuditMember(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "remove", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	require.NotNil(t, req.GetBeforeState())
	assert.Equal(t, "viewer1", req.GetBeforeState().GetFields()["user_id"].GetStringValue())
}

func TestAudit_UpdateMember_Success_WithBeforeAfter(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 8)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	spaceID := "space-auth-1"
	ss.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 2)
	ms.seed(newTestMember(spaceID, "admin1", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	ms.seed(newTestMember(spaceID, "admin2", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	ms.seed(newTestMember(spaceID, "viewer1", RoleViewer, model.ScopeTypeSpace, nil, nil))
	authorizer := newFakeAuthorizer(ms, ss)
	svc := NewService(
		WithMemberStore(ms),
		WithSpaceStore(ss),
		WithServiceAuthorizer(authorizer),
		WithAuditHelper(ah),
	)

	_, err := svc.UpdateMember(ctxWithUser("admin1"), &pb.UpdateMemberRequest{
		SpaceId: spaceID,
		UserId:  "viewer1",
		Role:    RoleDeveloper,
		Scope:   &pb.MemberScope{Type: model.ScopeTypeEnvironment, EnvironmentIds: []string{"env-1"}},
	})
	require.NoError(t, err)
	waitAuditMember(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "update", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	require.NotNil(t, req.GetBeforeState())
	require.NotNil(t, req.GetAfterState())
	assert.Equal(t, RoleViewer, req.GetBeforeState().GetFields()["role"].GetStringValue())
	assert.Equal(t, RoleDeveloper, req.GetAfterState().GetFields()["role"].GetStringValue())
}

func TestAudit_UpdateMember_FailedOnUpdateError(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 8)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	base := newFakeMemberStore()
	ss := newFakeSpaceStore()
	spaceID := "space-auth-1"
	ss.spaces[1] = newTestSpace(spaceID, model.StatusActive, 10, 2)
	base.seed(newTestMember(spaceID, "admin1", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	base.seed(newTestMember(spaceID, "admin2", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	base.seed(newTestMember(spaceID, "viewer1", RoleViewer, model.ScopeTypeSpace, nil, nil))
	ms := &errUpdateMemberStore{fakeMemberStore: base}
	authorizer := newFakeAuthorizer(ms.fakeMemberStore, ss)
	svc := NewService(
		WithMemberStore(ms),
		WithSpaceStore(ss),
		WithServiceAuthorizer(authorizer),
		WithAuditHelper(ah),
	)

	_, err := svc.UpdateMember(ctxWithUser("admin1"), &pb.UpdateMemberRequest{
		SpaceId: spaceID,
		UserId:  "viewer1",
		Role:    RoleDeveloper,
		Scope:   &pb.MemberScope{Type: model.ScopeTypeEnvironment, EnvironmentIds: []string{"env-1"}},
	})
	require.Error(t, err)
	waitAuditMember(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "failed", req.GetResult())
	assert.Contains(t, req.GetErrorMessage(), "db down")
}

func TestMemberAuditOptions_FallbackToUserID(t *testing.T) {
	opts := makeMemberAuditOptions("space-auth-1", audithelper.ActionUpdate, "user-1", "")

	assert.Equal(t, "space-auth-1", opts.SpaceID)
	assert.Equal(t, audithelper.CategorySpace, opts.Category)
	assert.Equal(t, audithelper.ActionUpdate, opts.Action)
	assert.Equal(t, audithelper.ResourceTypeMember, opts.ResourceType)
	assert.Equal(t, "user-1", opts.ResourceID)
	assert.Equal(t, "user-1", opts.ResourceName)
}
