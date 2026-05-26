// Package member provides package functionality.
package member

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	pb "github.com/Tencent/bk-env-governance/api/proto/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestNewHandler_WithAuthorizer(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	es := newFakeEnvironmentStore()
	comp := newFakeComponentStore()
	t.Cleanup(func() {
		ms.reset()
		ss.reset()
		es.reset()
	})
	authz := newFakeAuthorizer(ms, ss)
	h := NewHandler(ms, nil, ss, es, comp, WithAuthorizer(authz))
	if h == nil || h.svc == nil || h.svc.authorizer != authz {
		t.Fatal("WithAuthorizer should set service authorizer")
	}
}

func TestHandler_AddMember_RemoveMember_GetMember_UpdateMember_ListMembers(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	es := newFakeEnvironmentStore()
	comp := newFakeComponentStore()
	t.Cleanup(func() {
		ms.reset()
		ss.reset()
		es.reset()
	})
	spaceID := "space-h1"
	ss.spaces[1] = newTestSpace(spaceID, model.StatusActive, 50, 0)
	es.seed(&model.Environment{
		BaseModel:     model.BaseModel{ID: 1},
		EnvironmentID: "env-a",
		SpaceID:       spaceID,
		Name:          "env-a",
	})
	h := NewHandler(ms, nil, ss, es, comp)

	ctx := context.Background()
	addRsp := &pb.AddMemberResponse{}
	if err := h.AddMember(ctx, &pb.AddMemberRequest{
		SpaceId:   spaceID,
		UserId:    "u1",
		UserName:  "U1",
		UserEmail: "u1@x.com",
		Role:      RoleViewer,
		Scope:     &pb.MemberScope{Type: model.ScopeTypeSpace},
	}, addRsp); err != nil {
		t.Fatalf("AddMember: %v", err)
	}
	if addRsp.Member == nil || addRsp.Member.UserId != "u1" {
		t.Fatal("AddMember response")
	}

	empty := &emptypb.Empty{}
	if err := h.RemoveMember(
		ctxWithUser("u1"),
		&pb.RemoveMemberRequest{SpaceId: spaceID, UserId: "u1"},
		empty,
	); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}

	// re-add for get/update/list
	if err := h.AddMember(ctx, &pb.AddMemberRequest{
		SpaceId:   spaceID,
		UserId:    "u2",
		UserName:  "U2",
		UserEmail: "u2@x.com",
		Role:      RoleDeveloper,
		Scope:     &pb.MemberScope{Type: model.ScopeTypeEnvironment, EnvironmentIds: []string{"env-a"}},
	}, addRsp); err != nil {
		t.Fatalf("AddMember2: %v", err)
	}

	getRsp := &pb.GetMemberResponse{}
	if err := h.GetMember(ctx, &pb.GetMemberRequest{SpaceId: spaceID, UserId: "u2"}, getRsp); err != nil {
		t.Fatalf("GetMember: %v", err)
	}
	if getRsp.Member == nil || getRsp.Member.UserId != "u2" {
		t.Fatal("GetMember response")
	}

	updRsp := &pb.UpdateMemberResponse{}
	if err := h.UpdateMember(ctxWithUser("admin"), &pb.UpdateMemberRequest{
		SpaceId: spaceID,
		UserId:  "u2",
		Role:    RoleDeveloper,
		Scope:   &pb.MemberScope{Type: model.ScopeTypeEnvironment, EnvironmentIds: []string{"env-a"}},
	}, updRsp); err != nil {
		t.Fatalf("UpdateMember: %v", err)
	}
	if updRsp.Member == nil {
		t.Fatal("UpdateMember response")
	}

	listRsp := &pb.ListMembersResponse{}
	if err := h.ListMembers(ctx, &pb.ListMembersRequest{SpaceId: spaceID, Page: 1, PageSize: 10}, listRsp); err != nil {
		t.Fatalf("ListMembers: %v", err)
	}
	if listRsp.Total < 1 {
		t.Fatalf("ListMembers total")
	}
}

func TestHandler_BatchAddMembers_BatchRemoveMembers(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	es := newFakeEnvironmentStore()
	comp := newFakeComponentStore()
	t.Cleanup(func() {
		ms.reset()
		ss.reset()
		es.reset()
	})
	spaceID := "space-h2"
	ss.spaces[1] = newTestSpace(spaceID, model.StatusActive, 50, 0)
	h := NewHandler(ms, nil, ss, es, comp)
	ctx := context.Background()

	batchAdd := &pb.BatchAddMembersResponse{}
	if err := h.BatchAddMembers(ctx, &pb.BatchAddMembersRequest{
		SpaceId: spaceID,
		Members: []*pb.AddMemberItem{
			{
				UserId:    "b1",
				UserName:  "B1",
				UserEmail: "b1@x.com",
				Role:      RoleViewer,
				Scope:     &pb.MemberScope{Type: model.ScopeTypeSpace},
			},
			{
				UserId:   "",
				UserName: "X",
				Role:     RoleViewer,
				Scope:    &pb.MemberScope{Type: model.ScopeTypeSpace},
			},
		},
	}, batchAdd); err != nil {
		t.Fatalf("BatchAddMembers: %v", err)
	}
	if batchAdd.SuccessCount != 1 || batchAdd.FailedCount != 1 {
		t.Fatalf("batch add counts: %+v", batchAdd)
	}

	batchRm := &pb.BatchRemoveMembersResponse{}
	if err := h.BatchRemoveMembers(ctxWithUser("b1"), &pb.BatchRemoveMembersRequest{
		SpaceId: spaceID,
		UserIds: []string{"b1", "nobody"},
	}, batchRm); err != nil {
		t.Fatalf("BatchRemoveMembers: %v", err)
	}
	if batchRm.SuccessCount != 1 || batchRm.FailedCount != 1 {
		t.Fatalf("batch rm counts: %+v", batchRm)
	}
}

func TestHandler_ListRoles_GetRole(t *testing.T) {
	rs := newFakeRoleStore()
	rs.seed(&model.Role{
		BaseModel:   model.BaseModel{ID: 42},
		Code:        "custom_r",
		Name:        "Custom",
		Description: "d",
		ScopeType:   model.ScopeTypeSpace,
		Permissions: model.StringSlice{PermSpaceRead},
		IsSystem:    false,
	})
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	h := NewHandler(ms, rs, ss, newFakeEnvironmentStore(), newFakeComponentStore())
	t.Cleanup(func() { ms.reset(); ss.reset() })

	lr := &pb.ListRolesResponse{}
	if err := h.ListRoles(context.Background(), &pb.ListRolesRequest{}, lr); err != nil {
		t.Fatalf("ListRoles: %v", err)
	}
	var found bool
	for _, r := range lr.Roles {
		if r.Code == "custom_r" {
			found = true
			if r.Id != "42" {
				t.Fatal("role id from convert")
			}
		}
	}
	if !found {
		t.Fatal("expected DB role in ListRoles")
	}

	gr := &pb.GetRoleResponse{}
	if err := h.GetRole(context.Background(), &pb.GetRoleRequest{RoleCode: "custom_r"}, gr); err != nil {
		t.Fatalf("GetRole: %v", err)
	}
	if gr.Role == nil || gr.Role.Code != "custom_r" {
		t.Fatal("GetRole response")
	}

	gr2 := &pb.GetRoleResponse{}
	if err := h.GetRole(context.Background(), &pb.GetRoleRequest{RoleCode: RoleViewer}, gr2); err != nil {
		t.Fatalf("GetRole builtin: %v", err)
	}
	if gr2.Role == nil || gr2.Role.Code != RoleViewer {
		t.Fatal("GetRole builtin response")
	}
}

func TestHandler_CheckPermission_BatchGetUserPermissions_ListUserSpaces_Envs(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	es := newFakeEnvironmentStore()
	comp := newFakeComponentStore()
	t.Cleanup(func() {
		ms.reset()
		ss.reset()
		es.reset()
	})
	spaceID := "space-h3"
	ss.spaces[1] = newTestSpace(spaceID, model.StatusActive, 50, 0)
	ss.spaces[1].Name = "S3"
	ms.seed(newTestMember(spaceID, "pu1", RoleDeveloper, model.ScopeTypeEnvironment, []string{"env-x"}, nil))
	es.seed(&model.Environment{
		BaseModel:     model.BaseModel{ID: 9},
		EnvironmentID: "env-x",
		SpaceID:       spaceID,
		Name:          "E1",
		DisplayName:   "Disp",
	})

	h := NewHandler(ms, nil, ss, es, comp)
	ctx := context.Background()

	cp := &pb.CheckPermissionResponse{}
	if err := h.CheckPermission(ctx, &pb.CheckPermissionRequest{
		SpaceId:      spaceID,
		UserId:       "pu1",
		Permission:   PermEnvDeploy,
		ResourceType: model.ScopeTypeEnvironment,
		ResourceId:   "env-x",
	}, cp); err != nil {
		t.Fatalf("CheckPermission: %v", err)
	}
	if !cp.Allowed {
		t.Fatal("expected allowed")
	}

	bcp := &pb.BatchCheckPermissionsResponse{}
	if err := h.BatchCheckPermissions(ctx, &pb.BatchCheckPermissionsRequest{
		SpaceId: spaceID,
		UserId:  "pu1",
		Checks: []*pb.PermissionCheckItem{
			{Permission: PermEnvRead, ResourceType: model.ScopeTypeEnvironment, ResourceId: "env-x"},
		},
	}, bcp); err != nil {
		t.Fatalf("BatchCheckPermissions: %v", err)
	}
	if len(bcp.Results) != 1 || !bcp.Results[0].Allowed {
		t.Fatalf("batch check: %+v", bcp)
	}

	gup := &pb.GetUserPermissionsResponse{}
	if err := h.GetUserPermissions(ctx, &pb.GetUserPermissionsRequest{SpaceId: spaceID, UserId: "pu1"}, gup); err != nil {
		t.Fatalf("GetUserPermissions: %v", err)
	}
	if len(gup.Permissions) == 0 {
		t.Fatal("permissions empty")
	}

	lus := &pb.ListUserSpacesResponse{}
	if err := h.ListUserSpaces(ctx, &pb.ListUserSpacesRequest{UserId: "pu1", Page: 1, PageSize: 10}, lus); err != nil {
		t.Fatalf("ListUserSpaces: %v", err)
	}
	if len(lus.Spaces) != 1 || lus.Spaces[0].SpaceName != "S3" {
		t.Fatalf("ListUserSpaces: %+v", lus)
	}

	lue := &pb.ListUserEnvironmentsResponse{}
	if err := h.ListUserEnvironments(
		ctx,
		&pb.ListUserEnvironmentsRequest{SpaceId: spaceID, UserId: "pu1"},
		lue,
	); err != nil {
		t.Fatalf("ListUserEnvironments: %v", err)
	}
	if len(lue.Environments) != 1 || lue.Environments[0].EnvironmentName != "Disp" {
		t.Fatalf("ListUserEnvironments: %+v", lue)
	}
}

func TestHandler_AddMember_ErrorPropagates(t *testing.T) {
	h := NewHandler(newFakeMemberStore(), nil, newFakeSpaceStore(), newFakeEnvironmentStore(), newFakeComponentStore())
	err := h.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId: "x",
	}, &pb.AddMemberResponse{})
	if err == nil {
		t.Fatal("expected error for invalid request, got nil")
	}
	// Handler wraps service errors via toGRPCError, so errors.Is won't match.
	// Verify the error message contains the validation error code instead.
	assert.Contains(t, err.Error(), "MBR-VAL-001")
}
