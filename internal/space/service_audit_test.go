// Package space provides package functionality.
package space

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	auditpb "github.com/Tencent/bk-env-governance/api/proto/audit"
	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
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

func waitAudit(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for audit Record")
	}
}

func TestAudit_CreateSpace_Success(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithMemberStore(&listByUserMemberStore{}), WithAuditHelper(ah))

	mockStore.On("Exists", mock.Anything, "new-space").Return(false, nil)
	mockStore.On("Create", mock.Anything, mock.AnythingOfType("*model.Space")).Return(nil)

	ctx := testutil.MockContext("u1", "alice", "Alice")
	resp, err := svc.CreateSpace(ctx, &pb.CreateSpaceRequest{
		Name:        "new-space",
		DisplayName: "N",
		Description: "d",
		BkBizId:     1,
		Managers:    []string{"alice"},
	})
	require.NoError(t, err)
	require.NotNil(t, resp.Space)

	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "space", req.GetCategory())
	assert.Equal(t, "create", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	assert.Equal(t, resp.Space.SpaceId, req.GetSpaceId())
	assert.NotNil(t, req.GetAfterState())
}

func TestAudit_CreateSpace_FailedWhenExists(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithAuditHelper(ah))

	mockStore.On("Exists", mock.Anything, "dup").Return(true, nil)

	ctx := testutil.MockContext("u1", "alice", "Alice")
	_, err := svc.CreateSpace(ctx, &pb.CreateSpaceRequest{
		Name:        "dup",
		DisplayName: "D",
		Description: "x",
		BkBizId:     1,
		Managers:    []string{"alice"},
	})
	require.Error(t, err)
	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "failed", req.GetResult())
	assert.Contains(t, req.GetErrorMessage(), "already exists")
}

func TestAudit_UpdateSpace_Success_WithBeforeAfter(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithAuditHelper(ah), WithSpaceBcsProjectStore(&stubSpaceBcsStore{}))

	existing := &model.Space{
		SpaceID:     "sp-1",
		Name:        "n",
		DisplayName: "old",
		Description: "d",
		Status:      model.StatusActive,
		Owner:       "u1",
		Quota: model.SpaceQuota{
			MaxEnvironments: 10,
			MaxComponents:   100,
			MaxMembers:      50,
		},
		Statistics: model.SpaceStatistics{},
	}
	mockStore.On("GetBySpaceID", mock.Anything, "sp-1").Return(existing, nil)
	mockStore.On("Update", mock.Anything, mock.MatchedBy(func(m *model.Space) bool {
		return m.SpaceID == "sp-1" && m.DisplayName == "new"
	})).Return(nil)

	ctx := testutil.MockContext("u1", "alice", "Alice")
	_, err := svc.UpdateSpace(
		ctx,
		&pb.UpdateSpaceRequest{SpaceId: "sp-1", DisplayName: "new"},
	)
	require.NoError(t, err)
	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "update", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	require.NotNil(t, req.GetBeforeState())
	require.NotNil(t, req.GetAfterState())
	assert.Equal(
		t,
		"old",
		req.GetBeforeState().GetFields()["display_name"].GetStringValue(),
	)
	assert.Equal(
		t,
		"new",
		req.GetAfterState().GetFields()["display_name"].GetStringValue(),
	)
}

func TestAudit_DeleteSpace_Success(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithAuditHelper(ah))

	sp := &model.Space{
		SpaceID: "sp-del",
		Name:    "n",
		Status:  model.StatusActive,
		Owner:   "u1",
		Statistics: model.SpaceStatistics{
			EnvironmentCount: 0, ComponentCount: 0, MemberCount: 1,
		},
	}
	mockStore.On("GetBySpaceID", mock.Anything, "sp-del").Return(sp, nil)
	mockStore.On("DeleteBySpaceID", mock.Anything, "sp-del").Return(nil)

	ctx := testutil.MockContext("u1", "alice", "Alice")
	err := svc.DeleteSpace(ctx, &pb.DeleteSpaceRequest{SpaceId: "sp-del"})
	require.NoError(t, err)
	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "delete", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	require.NotNil(t, req.GetBeforeState())
}

func TestAudit_UpdateSpace_FailedOnUpdateError(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	mockStore := new(MockSpaceStore)
	svc := NewService(WithStore(mockStore), WithAuditHelper(ah))

	existing := &model.Space{
		SpaceID:     "sp-1",
		Name:        "n",
		DisplayName: "old",
		Status:      model.StatusActive,
		Owner:       "u1",
		Quota: model.SpaceQuota{
			MaxEnvironments: 10,
			MaxComponents:   100,
			MaxMembers:      50,
		},
	}
	mockStore.On("GetBySpaceID", mock.Anything, "sp-1").Return(existing, nil)
	mockStore.On("Update", mock.Anything, mock.Anything).Return(errors.New("db down"))

	ctx := testutil.MockContext("u1", "alice", "Alice")
	_, err := svc.UpdateSpace(
		ctx,
		&pb.UpdateSpaceRequest{SpaceId: "sp-1", DisplayName: "x"},
	)
	require.Error(t, err)
	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "failed", req.GetResult())
	assert.Contains(t, req.GetErrorMessage(), "db down")
}

func TestSpaceAuditOptions_UseStableDefaults(t *testing.T) {
	opts := makeSpaceAuditOptions("sp-1", audithelper.ActionDelete, "sp-1", "space-demo")

	assert.Equal(t, "sp-1", opts.SpaceID)
	assert.Equal(t, audithelper.CategorySpace, opts.Category)
	assert.Equal(t, audithelper.ActionDelete, opts.Action)
	assert.Equal(t, audithelper.ResourceTypeSpace, opts.ResourceType)
	assert.Equal(t, "sp-1", opts.ResourceID)
	assert.Equal(t, "space-demo", opts.ResourceName)
}
