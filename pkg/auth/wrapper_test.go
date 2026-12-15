// Package auth provides package functionality.
package auth

import (
	"context"
	"testing"

	"go-micro.dev/v5/codec"
	"go-micro.dev/v5/server"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
)

type fakeAuthorizer struct {
	allowed bool
}

func (f *fakeAuthorizer) CheckPermission(_ context.Context, _ *CheckRequest) (*CheckResult, error) {
	return &CheckResult{Allowed: f.allowed, Role: "test"}, nil
}

type fakeRequest struct {
	method string
	body   interface{}
}

func (r *fakeRequest) Service() string           { return "TestService" }
func (r *fakeRequest) Method() string            { return r.method }
func (r *fakeRequest) Endpoint() string          { return r.method }
func (r *fakeRequest) ContentType() string       { return "application/grpc" }
func (r *fakeRequest) Header() map[string]string { return nil }
func (r *fakeRequest) Body() interface{}         { return r.body }
func (r *fakeRequest) Read() ([]byte, error)     { return nil, nil }
func (r *fakeRequest) Codec() codec.Reader       { return nil }
func (r *fakeRequest) Stream() bool              { return false }

type spaceRequest struct {
	spaceID string
}

func (r *spaceRequest) GetSpaceId() string { return r.spaceID }

type envRequest struct {
	spaceID string
	envID   string
}

func (r *envRequest) GetSpaceId() string       { return r.spaceID }
func (r *envRequest) GetEnvironmentId() string { return r.envID }

func ctxWithUser(userID string) context.Context {
	md := metadata.Pairs("x-user-id", userID)
	return metadata.NewIncomingContext(context.Background(), md)
}

func noop(_ context.Context, _ server.Request, _ interface{}) error { return nil }

func TestAuthWrapper_NoPermissionConfig(t *testing.T) {
	wrapper := AuthWrapper(&fakeAuthorizer{allowed: false}, nil, nil)
	handler := wrapper(noop)

	err := handler(ctxWithUser("u1"), &fakeRequest{method: "Svc.Unknown", body: &spaceRequest{spaceID: "s1"}}, nil)
	if err != nil {
		t.Fatalf("unconfigured method should pass through, got %v", err)
	}
}

func TestAuthWrapper_SkipMethod(t *testing.T) {
	skip := map[string]bool{"Svc.Skip": true}
	wrapper := AuthWrapper(&fakeAuthorizer{allowed: false}, map[string]MethodPermission{
		"Svc.Skip": {Permission: PermSpaceManageMembers, ResourceType: "space"},
	}, skip)
	handler := wrapper(noop)

	err := handler(ctxWithUser("u1"), &fakeRequest{method: "Svc.Skip", body: &spaceRequest{spaceID: "s1"}}, nil)
	if err != nil {
		t.Fatalf("skip method should pass through, got %v", err)
	}
}

func TestAuthWrapper_Unauthenticated(t *testing.T) {
	perms := map[string]MethodPermission{
		"Svc.Do": {Permission: PermSpaceRead, ResourceType: "space"},
	}
	wrapper := AuthWrapper(&fakeAuthorizer{allowed: true}, perms, nil)
	handler := wrapper(noop)

	err := handler(context.Background(), &fakeRequest{method: "Svc.Do", body: &spaceRequest{spaceID: "s1"}}, nil)
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("expected Unauthenticated status code, got %v", err)
	}
}

func TestAuthWrapper_Allowed(t *testing.T) {
	perms := map[string]MethodPermission{
		"Svc.Do": {Permission: PermSpaceRead, ResourceType: "space"},
	}
	wrapper := AuthWrapper(&fakeAuthorizer{allowed: true}, perms, nil)
	handler := wrapper(noop)

	err := handler(ctxWithUser("u1"), &fakeRequest{method: "Svc.Do", body: &spaceRequest{spaceID: "s1"}}, nil)
	if err != nil {
		t.Fatalf("expected allowed, got %v", err)
	}
}

func TestAuthWrapper_Denied(t *testing.T) {
	perms := map[string]MethodPermission{
		"Svc.Do": {Permission: PermSpaceManageMembers, ResourceType: "space"},
	}
	wrapper := AuthWrapper(&fakeAuthorizer{allowed: false}, perms, nil)
	handler := wrapper(noop)

	err := handler(ctxWithUser("u1"), &fakeRequest{method: "Svc.Do", body: &spaceRequest{spaceID: "s1"}}, nil)
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied status code, got %v", err)
	}
}

func TestAuthWrapper_EnvironmentResource(t *testing.T) {
	var captured *CheckRequest
	authorizer := &captureAuthorizer{capture: &captured, allowed: true}

	perms := map[string]MethodPermission{
		"Svc.EnvOp": {Permission: PermEnvDeploy, ResourceType: "environment"},
	}
	wrapper := AuthWrapper(authorizer, perms, nil)
	handler := wrapper(noop)

	err := handler(ctxWithUser("u1"), &fakeRequest{
		method: "Svc.EnvOp",
		body:   &envRequest{spaceID: "s1", envID: "env-42"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if captured == nil {
		t.Fatal("CheckPermission was not called")
	}
	if captured.ResourceType != "environment" || captured.ResourceID != "env-42" {
		t.Fatalf("expected environment/env-42, got %s/%s", captured.ResourceType, captured.ResourceID)
	}
}

type captureAuthorizer struct {
	capture **CheckRequest
	allowed bool
}

type permissionRecordingAuthorizer struct {
	permissions []string
}

func (authorizer *permissionRecordingAuthorizer) CheckPermission(
	_ context.Context,
	request *CheckRequest,
) (*CheckResult, error) {
	authorizer.permissions = append(authorizer.permissions, request.Permission)
	return &CheckResult{Allowed: request.Permission == PermEnvCreate}, nil
}

func TestAuthWrapperApplyDeployRequiresOnlyEnvCreateAtExternalBoundary(t *testing.T) {
	authorizer := &permissionRecordingAuthorizer{}
	internalDeployCalled := false
	wrapper := AuthWrapper(authorizer, DefaultPermissions(), nil)
	handler := wrapper(func(_ context.Context, _ server.Request, _ interface{}) error {
		internalDeployCalled = true
		return nil
	})

	err := handler(ctxWithUser("create-only-user"), &fakeRequest{
		method: "EnvironmentService.ApplyEnvironment",
		body:   &spaceRequest{spaceID: "space-1"},
	}, nil)

	if err != nil {
		t.Fatalf("env:create-only identity should enter apply --deploy handler: %v", err)
	}
	if !internalDeployCalled {
		t.Fatal("apply handler was not called")
	}
	if len(authorizer.permissions) != 1 || authorizer.permissions[0] != PermEnvCreate {
		t.Fatalf("expected only %q check, got %#v", PermEnvCreate, authorizer.permissions)
	}
}

func TestAuthWrapperExecuteActionDeniedWithoutComponentOperate(t *testing.T) {
	authorizer := &permissionRecordingAuthorizer{}
	called := false
	wrapper := AuthWrapper(authorizer, DefaultPermissions(), nil)
	handler := wrapper(func(_ context.Context, _ server.Request, _ interface{}) error {
		called = true
		return nil
	})

	err := handler(ctxWithUser("reader"), &fakeRequest{
		method: "ComponentService.ExecuteAction",
		body:   &componentpb.ExecuteActionRequest{SpaceId: "space-1", ComponentId: "cmp-1", ActionName: "truncate"},
	}, nil)

	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("expected PermissionDenied, got %v", err)
	}
	if called {
		t.Fatal("handler must not be called without component:operate")
	}
	if len(authorizer.permissions) != 1 || authorizer.permissions[0] != PermComponentOperate {
		t.Fatalf("expected only %q check, got %#v", PermComponentOperate, authorizer.permissions)
	}
}

func TestAuthWrapper_AllowServiceCall(t *testing.T) {
	perms := map[string]MethodPermission{
		"Svc.List": {Permission: PermSpaceRead, ResourceType: "space", AllowServiceCall: true},
	}
	handler := AuthWrapper(&fakeAuthorizer{allowed: false}, perms, nil)(noop)
	req := &fakeRequest{method: "Svc.List", body: &spaceRequest{spaceID: "s1"}}

	// 测试场景：无用户身份的内部服务调用。预期：放行，不做空间鉴权。
	if err := handler(context.Background(), req, nil); err != nil {
		t.Fatalf("service call without user should pass through, got %v", err)
	}
	// 测试场景：带用户身份的请求。预期：仍按空间权限校验并拒绝。
	if err := handler(ctxWithUser("u1"), req, nil); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("user call should still be checked, got %v", err)
	}
}

func TestDefaultPermissions_CredentialService(t *testing.T) {
	perms := DefaultPermissions()
	reads := []string{
		"GetCredential", "ListCredentials", "ListCredentialReferences",
		"CheckCredentialDeletable", "ListUsageLogs", "ListPendingRotations",
	}
	writes := []string{
		"CreateCredential", "UpdateCredential", "DeleteCredential", "EnableCredential",
		"DisableCredential", "VerifyCredential", "UpdateRotationConfig", "RecordRotation", "RecordUsage",
	}
	for _, m := range reads {
		if got := perms["CredentialService."+m]; got.Permission != PermSpaceRead || got.ResourceType != "space" {
			t.Errorf("%s: expected space:read, got %+v", m, got)
		}
	}
	for _, m := range writes {
		got := perms["CredentialService."+m]
		if got.Permission != PermSpaceUpdate || got.ResourceType != "space" || got.AllowServiceCall {
			t.Errorf("%s: expected space:update without service-call bypass, got %+v", m, got)
		}
	}
	// 测试场景：七彩石凭证解析在部署链路以内部身份调用 ListCredentials。预期：允许无用户身份调用。
	if !perms["CredentialService.ListCredentials"].AllowServiceCall {
		t.Error("ListCredentials must allow internal service calls")
	}
	// 测试场景：GetCredentialData 只对内部服务开放（无 HTTP 路由）。预期：不进入用户权限表。
	if _, ok := perms["CredentialService.GetCredentialData"]; ok {
		t.Error("GetCredentialData must not be mapped")
	}
}

func (c *captureAuthorizer) CheckPermission(_ context.Context, req *CheckRequest) (*CheckResult, error) {
	*c.capture = req
	return &CheckResult{Allowed: c.allowed}, nil
}
