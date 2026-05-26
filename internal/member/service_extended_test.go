// Package member provides package functionality.
package member

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	pb "github.com/Tencent/bk-env-governance/api/proto/member"
	authpkg "github.com/Tencent/bk-env-governance/pkg/auth"
	memberstore "github.com/Tencent/bk-env-governance/pkg/store/member"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestBuiltinRoleDefs(t *testing.T) {
	defs := BuiltinRoleDefs()
	if len(defs) != len(BuiltinRoles) {
		t.Fatalf("len mismatch: %d vs %d", len(defs), len(BuiltinRoles))
	}
	if defs[0].Code != RoleSpaceAdmin {
		t.Fatal(defs[0].Code)
	}
}

func TestConverterHelpers(t *testing.T) {
	if convertMemberModelToProto(nil) != nil {
		t.Fatal("nil member")
	}
	exp := time.Now().Add(time.Hour)
	m := &model.Member{
		BaseModel: model.BaseModel{ID: 7},
		SpaceID:   "s",
		UserID:    "u",
		JoinedAt:  time.Now(),
		ExpiresAt: &exp,
	}
	mp := convertMemberModelToProto(m)
	if mp == nil || mp.ExpiresAt == nil {
		t.Fatal("expires")
	}
	if convertRoleModelToProto(nil) != nil {
		t.Fatal("nil role")
	}
	rp := convertRoleModelToProto(&model.Role{
		BaseModel:   model.BaseModel{ID: 3},
		Code:        "c",
		Name:        "n",
		ScopeType:   model.ScopeTypeSpace,
		Permissions: []string{"p"},
	})
	if rp.Id != "3" || rp.Code != "c" {
		t.Fatal(rp)
	}
	if convertProtoScopeToModel(nil).Type != model.ScopeTypeSpace {
		t.Fatal("nil proto scope")
	}
	if convertProtoScopeToModel(&pb.MemberScope{Type: ""}).Type != model.ScopeTypeSpace {
		t.Fatal("empty scope type")
	}
}

func TestEnsureStoresErrors(t *testing.T) {
	s := NewService()
	if _, err := s.GetMember(
		context.Background(),
		&pb.GetMemberRequest{SpaceId: "a", UserId: "b"},
	); !errors.Is(err, ErrInternal) {
		t.Fatalf("ensure member: %v", err)
	}
	s2 := NewService(WithMemberStore(newFakeMemberStore()))
	if _, err := s2.GetMember(
		context.Background(),
		&pb.GetMemberRequest{SpaceId: "a", UserId: "b"},
	); !errors.Is(err, ErrInternal) {
		t.Fatalf("ensure space: %v", err)
	}
	s3 := NewService(WithMemberStore(newFakeMemberStore()), WithSpaceStore(newFakeSpaceStore()))
	if _, err := s3.ListUserEnvironments(
		context.Background(),
		&pb.ListUserEnvironmentsRequest{SpaceId: "a", UserId: "b"},
	); !errors.Is(err, ErrInternal) {
		t.Fatalf("ensure env store: %v", err)
	}
}

func TestGetMemberBranches(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	sid := "sgm"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 0)
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss))

	if _, err := svc.GetMember(context.Background(), nil); !errors.Is(err, ErrValidation) {
		t.Fatalf("nil req: %v", err)
	}
	if _, err := svc.GetMember(context.Background(), &pb.GetMemberRequest{}); !errors.Is(err, ErrValidation) {
		t.Fatalf("empty: %v", err)
	}

	sg := &spaceGetErrStore{fakeSpaceStore: ss}
	svc2 := NewService(WithMemberStore(ms), WithSpaceStore(sg))
	if _, err := svc2.GetMember(
		context.Background(),
		&pb.GetMemberRequest{SpaceId: "err-space", UserId: "u"},
	); err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("space get err: %v", err)
	}

	if _, err := svc.GetMember(
		context.Background(),
		&pb.GetMemberRequest{SpaceId: sid, UserId: "ghost"},
	); !errors.Is(err, ErrMemberNotFound) {
		t.Fatalf("not found: %v", err)
	}

	ms.seed(newTestMember(sid, "exists", RoleViewer, model.ScopeTypeSpace, nil, nil))
	resp, err := svc.GetMember(context.Background(), &pb.GetMemberRequest{SpaceId: sid, UserId: "exists"})
	if err != nil || resp.Member.UserId != "exists" {
		t.Fatalf("ok: %v %+v", err, resp)
	}
}

type spaceGetErrStore struct {
	*fakeSpaceStore
}

func (s *spaceGetErrStore) GetBySpaceID(ctx context.Context, spaceID string) (*model.Space, error) {
	if spaceID == "err-space" {
		return nil, fmt.Errorf("down")
	}
	return s.fakeSpaceStore.GetBySpaceID(ctx, spaceID)
}

func TestResolveRoleBranches(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	rs := newFakeRoleStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	sid := "srr"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 0)
	es := newFakeEnvironmentStore()

	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithRoleStore(rs), WithEnvironmentStore(es))
	ms.seed(&model.Member{
		SpaceID:  sid,
		UserID:   "norole",
		UserName: "norole",
		RoleCode: "",
		Status:   model.StatusActive,
		Scope:    model.MemberScope{Type: model.ScopeTypeSpace},
	})
	if _, err := svc.UpdateMember(context.Background(), &pb.UpdateMemberRequest{
		SpaceId: sid, UserId: "norole",
	}); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("empty role via resolve: %v", err)
	}

	rs.getByCodeErr = fmt.Errorf("db")
	if _, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  sid,
		UserId:   "u2",
		UserName: "U2",
		Role:     RoleViewer,
		Scope:    &pb.MemberScope{Type: model.ScopeTypeSpace},
	}); err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("get role err: %v", err)
	}
	rs.getByCodeErr = nil

	if _, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  sid,
		UserId:   "u3",
		UserName: "U3",
		Role:     "nope",
		Scope:    &pb.MemberScope{Type: model.ScopeTypeSpace},
	}); !errors.Is(err, ErrInvalidRole) {
		t.Fatalf("unknown role: %v", err)
	}
}

func TestValidateScopeBranches(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	es := newFakeEnvironmentStore()
	t.Cleanup(func() { ms.reset(); ss.reset(); es.reset() })
	sid := "svs"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 0)
	es.seed(&model.Environment{BaseModel: model.BaseModel{ID: 1}, EnvironmentID: "e1", SpaceID: sid, Name: "e1"})
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithEnvironmentStore(es))

	// env_admin (environment scope type) with space-only scope -> ErrInvalidScope
	if _, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  sid,
		UserId:   "a",
		UserName: "A",
		Role:     RoleEnvAdmin,
		Scope:    &pb.MemberScope{Type: model.ScopeTypeSpace},
	}); !errors.Is(err, ErrEnvScopeRequired) {
		t.Fatalf("env role space scope: %v", err)
	}
	// developer (environment) with empty env ids -> allowed (all environments)
	if _, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  sid,
		UserId:   "b",
		UserName: "B",
		Role:     RoleDeveloper,
		Scope:    &pb.MemberScope{Type: model.ScopeTypeEnvironment},
	},
	); err != nil {
		t.Fatalf("env scope empty ids: %v", err)
	}
	// invalid scope type
	if _, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  sid,
		UserId:   "c",
		UserName: "C",
		Role:     RoleViewer,
		Scope:    &pb.MemberScope{Type: "weird"},
	},
	); !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("bad scope type: %v", err)
	}
	// unknown env id
	if _, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  sid,
		UserId:   "d",
		UserName: "D",
		Role:     RoleDeveloper,
		Scope: &pb.MemberScope{
			Type:           model.ScopeTypeEnvironment,
			EnvironmentIds: []string{"missing"},
		},
	},
	); !errors.Is(err, ErrInvalidScope) {
		t.Fatalf("unknown env: %v", err)
	}
}

type envGetErrStore struct {
	*fakeEnvironmentStore
}

func (e *envGetErrStore) GetByEnvironmentID(ctx context.Context, envID string) (*model.Environment, error) {
	if envID == "boom" {
		return nil, fmt.Errorf("db")
	}
	return e.fakeEnvironmentStore.GetByEnvironmentID(ctx, envID)
}

func TestValidateScope_EnvStoreGetError(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	base := newFakeEnvironmentStore()
	es := &envGetErrStore{fakeEnvironmentStore: base}
	t.Cleanup(func() { ms.reset(); ss.reset(); base.reset() })
	sid := "sve"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 0)
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithEnvironmentStore(es))
	if _, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId:  sid,
		UserId:   "x",
		UserName: "X",
		Role:     RoleDeveloper,
		Scope: &pb.MemberScope{
			Type:           model.ScopeTypeEnvironment,
			EnvironmentIds: []string{"boom"},
		},
	},
	); err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("env get err: %v", err)
	}
}

func TestListRoles_ErrorAndScope(t *testing.T) {
	rs := newFakeRoleStore()
	rs.listErr = fmt.Errorf("db")
	svc := NewService(WithRoleStore(rs))
	if _, err := svc.ListRoles(context.Background(), &pb.ListRolesRequest{}); err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("list err: %v", err)
	}
	rs.listErr = nil
	rs.listByScopeErr = fmt.Errorf("db2")
	if _, err := svc.ListRoles(
		context.Background(),
		&pb.ListRolesRequest{ScopeType: model.ScopeTypeSpace},
	); err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("list by scope err: %v", err)
	}
	rs.listByScopeErr = nil

	// empty store -> builtin filtered by scope
	svc2 := NewService(WithRoleStore(newFakeRoleStore()))
	out, err := svc2.ListRoles(context.Background(), &pb.ListRolesRequest{ScopeType: model.ScopeTypeEnvironment})
	if err != nil {
		t.Fatal(err)
	}
	var sawDev bool
	for _, r := range out.Roles {
		if r.Code == RoleDeveloper {
			sawDev = true
		}
		if r.ScopeType != model.ScopeTypeEnvironment {
			t.Fatalf("role %s scope %s", r.Code, r.ScopeType)
		}
	}
	if !sawDev {
		t.Fatal("expected developer in filtered builtin list")
	}
}

func TestGetRole_NotFoundAndStoreError(t *testing.T) {
	rs := newFakeRoleStore()
	svc := NewService(WithRoleStore(rs))
	if _, err := svc.GetRole(
		context.Background(),
		&pb.GetRoleRequest{RoleCode: "missing_builtin"},
	); !errors.Is(err, ErrRoleNotFound) {
		t.Fatalf("not found: %v", err)
	}
	rs.getByCodeErr = fmt.Errorf("db")
	if _, err := svc.GetRole(
		context.Background(),
		&pb.GetRoleRequest{RoleCode: RoleViewer},
	); err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("get err: %v", err)
	}
}

type stubAuthorizer struct {
	fn func(ctx context.Context, req *authpkg.CheckRequest) (*authpkg.CheckResult, error)
}

func (s stubAuthorizer) CheckPermission(ctx context.Context, req *authpkg.CheckRequest) (*authpkg.CheckResult, error) {
	return s.fn(ctx, req)
}

func TestCheckPermission_AuthorizerPath(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	sid := "sca"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 0)
	ms.seed(newTestMember(sid, "u", RoleViewer, model.ScopeTypeSpace, nil, nil))

	okAuth := stubAuthorizer{fn: func(ctx context.Context, req *authpkg.CheckRequest) (*authpkg.CheckResult, error) {
		return &authpkg.CheckResult{Allowed: true, Role: RoleViewer, Reason: ""}, nil
	}}
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithServiceAuthorizer(okAuth))
	resp, err := svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "u", Permission: PermSpaceRead,
	})
	if err != nil || !resp.Allowed || resp.Role != RoleViewer {
		t.Fatalf("authz ok: %v %+v", err, resp)
	}

	errAuth := stubAuthorizer{fn: func(ctx context.Context, req *authpkg.CheckRequest) (*authpkg.CheckResult, error) {
		return nil, fmt.Errorf("auth down")
	}}
	svc2 := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithServiceAuthorizer(errAuth))
	if _, err := svc2.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "u", Permission: PermSpaceRead,
	}); err == nil {
		t.Fatal("expected authorizer error")
	}
}

func TestCheckPermission_StoreBranches(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	es := newFakeEnvironmentStore()
	comp := newFakeComponentStore()
	t.Cleanup(func() { ms.reset(); ss.reset(); es.reset() })
	sid := "scp"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 0)

	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithEnvironmentStore(es), WithComponentStore(comp))

	// space missing
	resp, err := svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: "nope", UserId: "u", Permission: PermSpaceRead,
	})
	if err != nil || resp.Allowed {
		t.Fatalf("missing space: err=%v allowed=%v", err, resp.Allowed)
	}

	ms.seed(newTestMember(sid, "v", RoleViewer, model.ScopeTypeSpace, nil, nil))
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "nobody", Permission: PermSpaceRead,
	})
	if err != nil || resp.Allowed {
		t.Fatalf("not member: %+v err=%v", resp, err)
	}

	ms.seed(&model.Member{
		SpaceID: sid, UserID: "off", UserName: "off", RoleCode: RoleViewer, Status: model.StatusDisabled,
		Scope: model.MemberScope{Type: model.ScopeTypeSpace},
	})
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "off", Permission: PermSpaceRead,
	})
	if err != nil || resp.Allowed {
		t.Fatalf("inactive: %+v", resp)
	}

	ms.seed(newTestMember(sid, "dev", RoleDeveloper, model.ScopeTypeEnvironment, []string{"e1"}, nil))
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "dev", Permission: PermSpaceRead, ResourceType: model.ScopeTypeSpace, ResourceId: "",
	})
	if err != nil || resp.Allowed {
		t.Fatalf("scope insufficient: %+v", resp)
	}

	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "dev", Permission: PermSpaceUpdate, ResourceType: model.ScopeTypeEnvironment, ResourceId: "e1",
	})
	if err != nil || resp.Allowed {
		t.Fatalf("no perm in role: %+v", resp)
	}

	ms.seed(newTestMember(sid, "badrole", "not_a_role", model.ScopeTypeSpace, nil, nil))
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "badrole", Permission: PermSpaceRead,
	})
	if err != nil || resp.Allowed {
		t.Fatalf("bad role: %+v", resp)
	}

	// unsupported resource type
	ms.seed(newTestMember(sid, "v2", RoleViewer, model.ScopeTypeSpace, nil, nil))
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "v2", Permission: PermSpaceRead, ResourceType: "custom", ResourceId: "x",
	})
	if err != nil || resp.Allowed {
		t.Fatalf("unsupported res: %+v", resp)
	}

	// component: empty id
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "v2", Permission: PermComponentRead, ResourceType: model.ScopeTypeComponent, ResourceId: "",
	})
	if err != nil || resp.Allowed {
		t.Fatalf("empty component id: %+v", resp)
	}

	// component get error
	svcErrComp := NewService(
		WithMemberStore(ms),
		WithSpaceStore(ss),
		WithEnvironmentStore(es),
		WithComponentStore(&errOnGetComponentStore{fakeComponentStore: comp}),
	)
	_, err = svcErrComp.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "v2", Permission: PermComponentRead, ResourceType: model.ScopeTypeComponent, ResourceId: "c1",
	})
	if err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("expected internal err on component get failure: %v", err)
	}

	// component nil instance
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:      sid,
		UserId:       "v2",
		Permission:   PermComponentRead,
		ResourceType: model.ScopeTypeComponent,
		ResourceId:   "ghost",
	})
	if err != nil || resp.Allowed {
		t.Fatalf("ghost component: %+v", resp)
	}

	envID := uint64(100)
	comp.seed(&model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 1},
		ComponentID:   "c-space",
		SpaceID:       sid,
		EnvironmentID: nil,
		Name:          "x",
	})
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:      sid,
		UserId:       "v2",
		Permission:   PermComponentRead,
		ResourceType: model.ScopeTypeComponent,
		ResourceId:   "c-space",
	})
	if err != nil || !resp.Allowed {
		t.Fatalf("component shared + space member: %+v err=%v", resp, err)
	}

	comp.seed(&model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 2},
		ComponentID:   "c-envonly",
		SpaceID:       sid,
		EnvironmentID: nil,
		Name:          "y",
	})
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:      sid,
		UserId:       "dev",
		Permission:   PermComponentRead,
		ResourceType: model.ScopeTypeComponent,
		ResourceId:   "c-envonly",
	})
	if err != nil || resp.Allowed {
		t.Fatalf("env member + shared component: %+v", resp)
	}

	es.seed(&model.Environment{BaseModel: model.BaseModel{ID: envID}, EnvironmentID: "e1", SpaceID: sid, Name: "e1"})
	comp.seed(&model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 3},
		ComponentID:   "c-attached",
		SpaceID:       sid,
		EnvironmentID: &envID,
		Name:          "z",
	})
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:      sid,
		UserId:       "dev",
		Permission:   PermComponentRead,
		ResourceType: model.ScopeTypeComponent,
		ResourceId:   "c-attached",
	})
	if err != nil || !resp.Allowed {
		t.Fatalf("component in env: %+v err=%v", resp, err)
	}

	// dev only has e1, attach component to e2
	es.seed(&model.Environment{BaseModel: model.BaseModel{ID: 101}, EnvironmentID: "e2", SpaceID: sid, Name: "e2"})
	comp.seed(&model.ComponentInstance{
		BaseModel:     model.BaseModel{ID: 4},
		ComponentID:   "c-wrong-env",
		SpaceID:       sid,
		EnvironmentID: func() *uint64 { x := uint64(101); return &x }(),
		Name:          "w",
	})
	resp, err = svc.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId:      sid,
		UserId:       "dev",
		Permission:   PermComponentRead,
		ResourceType: model.ScopeTypeComponent,
		ResourceId:   "c-wrong-env",
	})
	if err != nil || resp.Allowed {
		t.Fatalf("component wrong env: %+v", resp)
	}

	svcNoComp := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithEnvironmentStore(es))
	resp, err = svcNoComp.CheckPermission(context.Background(), &pb.CheckPermissionRequest{
		SpaceId: sid, UserId: "v2", Permission: PermComponentRead, ResourceType: model.ScopeTypeComponent, ResourceId: "c1",
	})
	if err != nil || resp.Allowed {
		t.Fatalf("no component store: %+v", resp)
	}
}

func TestBatchCheckPermissions_AuthorizerError(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	sid := "sbc"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 0)
	ms.seed(newTestMember(sid, "u", RoleViewer, model.ScopeTypeSpace, nil, nil))
	auth := stubAuthorizer{fn: func(ctx context.Context, req *authpkg.CheckRequest) (*authpkg.CheckResult, error) {
		return nil, fmt.Errorf("fail")
	}}
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithServiceAuthorizer(auth))
	if _, err := svc.BatchCheckPermissions(context.Background(), &pb.BatchCheckPermissionsRequest{
		SpaceId: sid, UserId: "u", Checks: []*pb.PermissionCheckItem{{Permission: PermSpaceRead}},
	}); err == nil {
		t.Fatal("expected error from batch check")
	}
}

func TestListUserEnvironments_DeniedAndBranches(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	es := newFakeEnvironmentStore()
	t.Cleanup(func() { ms.reset(); ss.reset(); es.reset() })
	sid := "slu"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 0)
	es.seed(&model.Environment{
		BaseModel:     model.BaseModel{ID: 1},
		EnvironmentID: "xe",
		SpaceID:       sid,
		Name:          "n",
		DisplayName:   "",
	})
	ms.seed(&model.Member{
		SpaceID: sid, UserID: "inact", UserName: "inact", RoleCode: RoleViewer, Status: model.StatusDisabled,
		Scope: model.MemberScope{Type: model.ScopeTypeSpace},
	})
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithEnvironmentStore(es))
	if _, err := svc.ListUserEnvironments(
		context.Background(),
		&pb.ListUserEnvironmentsRequest{SpaceId: sid, UserId: "inact"},
	); !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("inactive: %v", err)
	}

	ms.seed(newTestMember(sid, "envuser", RoleDeveloper, model.ScopeTypeEnvironment, []string{"xe"}, nil))
	out, err := svc.ListUserEnvironments(
		context.Background(),
		&pb.ListUserEnvironmentsRequest{SpaceId: sid, UserId: "envuser"},
	)
	if err != nil || len(out.Environments) != 1 || out.Environments[0].EnvironmentName != "n" {
		t.Fatalf("choose name from Name: %+v err=%v", out, err)
	}
}

func TestListMembers_ListErrorAndKeywordEmail(t *testing.T) {
	ms := &flakyMemberStore{fakeMemberStore: newFakeMemberStore(), listErr: fmt.Errorf("db")}
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	sid := "slm"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 0)
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss))
	if _, err := svc.ListMembers(
		context.Background(),
		&pb.ListMembersRequest{SpaceId: sid},
	); err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("list err: %v", err)
	}
	ms.listErr = nil

	ms.seed(&model.Member{
		SpaceID:   sid,
		UserID:    "u1",
		UserName:  "Nick",
		UserEmail: "findme@x.com",
		RoleCode:  RoleViewer,
		Status:    model.StatusActive,
		Scope:     model.MemberScope{Type: model.ScopeTypeEnvironment, EnvironmentIDs: []string{"e99"}},
	})
	resp, err := svc.ListMembers(context.Background(), &pb.ListMembersRequest{
		SpaceId: sid, EnvironmentId: "e99", Keyword: "findme", Page: 1, PageSize: 10,
	})
	if err != nil || resp.Total != 1 {
		t.Fatalf("keyword email: %+v %v", resp, err)
	}
}

type flakyMemberStore struct {
	*fakeMemberStore
	listErr error
}

func (f *flakyMemberStore) ListBySpace(
	ctx context.Context,
	spaceID string,
	opts *memberstore.ListOptions,
) ([]*model.Member, int64, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	return f.fakeMemberStore.ListBySpace(ctx, spaceID, opts)
}

func TestListMembers_PagedPath(t *testing.T) {
	ms := &pagedListMemberStore{fakeMemberStore: newFakeMemberStore()}
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	sid := "slp"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 100, 0)
	for i := 0; i < 250; i++ {
		ms.seed(newTestMember(sid, fmt.Sprintf("u%d", i), RoleViewer, model.ScopeTypeSpace, nil, nil))
	}
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss))
	resp, err := svc.ListMembers(context.Background(), &pb.ListMembersRequest{
		SpaceId: sid, Keyword: "u2", Page: 1, PageSize: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total < 1 {
		t.Fatalf("expected matches for keyword u2")
	}
}

func TestListEnvironmentsBySpaceAll_Paged(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	base := newFakeEnvironmentStore()
	es := &pagedEnvStore{fakeEnvironmentStore: base}
	t.Cleanup(func() { ms.reset(); ss.reset(); base.reset() })
	sid := "sle"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 50, 0)
	for i := 0; i < 250; i++ {
		base.seed(&model.Environment{
			BaseModel:     model.BaseModel{ID: uint64(i + 1)},
			EnvironmentID: fmt.Sprintf("env-%d", i),
			SpaceID:       sid,
			Name:          fmt.Sprintf("n%d", i),
		})
	}
	ms.seed(newTestMember(sid, "admin", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithEnvironmentStore(es))
	out, err := svc.ListUserEnvironments(
		context.Background(),
		&pb.ListUserEnvironmentsRequest{SpaceId: sid, UserId: "admin"},
	)
	if err != nil || len(out.Environments) != 250 {
		t.Fatalf("want 250 envs, got %d err=%v", len(out.Environments), err)
	}
}

func TestPaginateMembersAndFilterEdge(t *testing.T) {
	var ms []*model.Member
	for i := 0; i < 3; i++ {
		ms = append(ms, newTestMember("s", fmt.Sprintf("i%d", i), RoleViewer, model.ScopeTypeSpace, nil, nil))
	}
	if len(paginateMembers(ms, 99, 10)) != 0 {
		t.Fatal("empty page")
	}
	if len(filterMembers(ms, "", "")) != 3 {
		t.Fatal("filter noop")
	}
}

func TestAddMember_SpaceAndStoreErrors(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	sid := "sae"
	ss.spaces[1] = newTestSpace(sid, model.StatusDisabled, 10, 0)
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss))
	if _, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId: sid, UserId: "a", UserName: "A", Role: RoleViewer, Scope: &pb.MemberScope{Type: model.ScopeTypeSpace},
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("disabled space: %v", err)
	}
	ss.spaces[1].Status = model.StatusActive
	ss.spaces[1].SpaceID = sid

	if _, err := svc.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId: "missing", UserId: "a", UserName: "A", Role: RoleViewer, Scope: &pb.MemberScope{Type: model.ScopeTypeSpace},
	}); !errors.Is(err, ErrValidation) {
		t.Fatalf("missing space: %v", err)
	}

	mex := &memberExistsErrStore{fakeMemberStore: newFakeMemberStore()}
	svc2 := NewService(WithMemberStore(mex), WithSpaceStore(ss))
	if _, err := svc2.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId: sid, UserId: "ne", UserName: "NE", Role: RoleViewer, Scope: &pb.MemberScope{Type: model.ScopeTypeSpace},
	}); err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("exists err: %v", err)
	}

	mcr := &memberCreateErrStore{fakeMemberStore: newFakeMemberStore()}
	svc3 := NewService(WithMemberStore(mcr), WithSpaceStore(ss))
	if _, err := svc3.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId: sid, UserId: "nc", UserName: "NC", Role: RoleViewer, Scope: &pb.MemberScope{Type: model.ScopeTypeSpace},
	}); err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("create err: %v", err)
	}

	sinc := &spaceIncrementErrStore{fakeSpaceStore: ss}
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 50, 0)
	svc4 := NewService(WithMemberStore(newFakeMemberStore()), WithSpaceStore(sinc))
	if _, err := svc4.AddMember(context.Background(), &pb.AddMemberRequest{
		SpaceId: sid, UserId: "ni", UserName: "NI", Role: RoleViewer, Scope: &pb.MemberScope{Type: model.ScopeTypeSpace},
	}); err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("increment err: %v", err)
	}
}

type memberExistsErrStore struct {
	*fakeMemberStore
}

func (m *memberExistsErrStore) Exists(ctx context.Context, spaceID, userID string) (bool, error) {
	return false, fmt.Errorf("db")
}

type memberCreateErrStore struct {
	*fakeMemberStore
}

func (m *memberCreateErrStore) Create(ctx context.Context, member *model.Member) error {
	return fmt.Errorf("db")
}

type spaceIncrementErrStore struct {
	*fakeSpaceStore
}

func (s *spaceIncrementErrStore) IncrementMemberCountBySpaceID(ctx context.Context, spaceID string, delta int) error {
	if delta > 0 {
		return fmt.Errorf("fail inc")
	}
	return s.fakeSpaceStore.IncrementMemberCountBySpaceID(ctx, spaceID, delta)
}

// spaceIncrementErrOnDecStore fails when adjusting member count downward (after RemoveMember).
type spaceIncrementErrOnDecStore struct {
	*fakeSpaceStore
}

func (s *spaceIncrementErrOnDecStore) IncrementMemberCountBySpaceID(
	ctx context.Context,
	spaceID string,
	delta int,
) error {
	if delta < 0 {
		return fmt.Errorf("fail dec")
	}
	return s.fakeSpaceStore.IncrementMemberCountBySpaceID(ctx, spaceID, delta)
}

func TestRemoveMember_IncrementError(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	sid := "sri"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 2)
	ms.seed(newTestMember(sid, "a1", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	ms.seed(newTestMember(sid, "a2", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	sinc := &spaceIncrementErrOnDecStore{fakeSpaceStore: ss}
	svc := NewService(WithMemberStore(ms), WithSpaceStore(sinc))
	err := svc.RemoveMember(ctxWithUser("a1"), &pb.RemoveMemberRequest{SpaceId: sid, UserId: "a2"})
	if err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("remove increment err: %v", err)
	}
}

func TestRemoveMember_OpMemberGetError(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	t.Cleanup(func() { ms.reset(); ss.reset() })
	sid := "sro"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 2)
	ms.seed(newTestMember(sid, "adm", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	ms.seed(newTestMember(sid, "adm2", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	ms.seed(newTestMember(sid, "caller", RoleSpaceAdmin, model.ScopeTypeSpace, nil, nil))
	gerr := &getMemberErrAtUserStore{fakeMemberStore: ms, failUserID: "caller"}
	svc := NewService(WithMemberStore(gerr), WithSpaceStore(ss), WithServiceAuthorizer(newFakeAuthorizer(ms, ss)))
	err := svc.RemoveMember(ctxWithUser("caller"), &pb.RemoveMemberRequest{SpaceId: sid, UserId: "adm"})
	if err == nil || !errors.Is(err, ErrInternal) {
		t.Fatalf("op get err: %v", err)
	}
}

type getMemberErrAtUserStore struct {
	*fakeMemberStore
	failUserID string
}

func (g *getMemberErrAtUserStore) GetBySpaceAndUser(
	ctx context.Context,
	spaceID, userID string,
) (*model.Member, error) {
	if userID == g.failUserID {
		return nil, fmt.Errorf("db")
	}
	return g.fakeMemberStore.GetBySpaceAndUser(ctx, spaceID, userID)
}

func TestUpdateMember_WithExpiresAt(t *testing.T) {
	ms := newFakeMemberStore()
	ss := newFakeSpaceStore()
	es := newFakeEnvironmentStore()
	t.Cleanup(func() { ms.reset(); ss.reset(); es.reset() })
	sid := "sue"
	ss.spaces[1] = newTestSpace(sid, model.StatusActive, 10, 1)
	es.seed(&model.Environment{BaseModel: model.BaseModel{ID: 1}, EnvironmentID: "e1", SpaceID: sid, Name: "e1"})
	m := newTestMember(sid, "subj", RoleDeveloper, model.ScopeTypeEnvironment, []string{"e1"}, nil)
	ms.seed(m)
	svc := NewService(WithMemberStore(ms), WithSpaceStore(ss), WithEnvironmentStore(es))
	exp := time.Now().Add(24 * time.Hour)
	_, err := svc.UpdateMember(context.Background(), &pb.UpdateMemberRequest{
		SpaceId: sid, UserId: "subj", ExpiresAt: timestamppb.New(exp),
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestErrorCodeFromErrorMatrix(t *testing.T) {
	cases := []error{
		ErrValidation, ErrInvalidRole, ErrLastAdmin, ErrInvalidScope, ErrLastAdminDowngrade,
		ErrEnvScopeRequired, ErrMemberNotFound, ErrRoleNotFound, ErrMemberExists,
		ErrPermissionDenied, ErrPermissionRemoveAdmin, ErrPermissionModifyAdmin,
		ErrPermissionCheckFailed, ErrMemberQuotaExceeded, ErrInternal,
	}
	for _, e := range cases {
		code := errorCodeFromError(fmt.Errorf("wrap: %w", e))
		if code != e.Error() {
			t.Fatalf("%v -> %q want %q", e, code, e.Error())
		}
	}
	if errorCodeFromError(nil) != "" {
		t.Fatal("nil")
	}
	if errorCodeFromError(fmt.Errorf("other")) != ErrInternal.Error() {
		t.Fatal("fallback internal")
	}
}
