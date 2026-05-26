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

func (c *captureAuthorizer) CheckPermission(_ context.Context, req *CheckRequest) (*CheckResult, error) {
	*c.capture = req
	return &CheckResult{Allowed: c.allowed}, nil
}
