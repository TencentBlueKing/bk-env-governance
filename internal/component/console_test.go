package component

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"

	auditpb "github.com/Tencent/bk-env-governance/api/proto/audit"
	pb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

type fakeConsoleOpener struct {
	gotReq *plugin.ConsoleSessionRequest
	res    *plugin.ConsoleSessionResult
	err    error
}

func (f *fakeConsoleOpener) OpenConsoleSession(
	_ context.Context,
	req *plugin.ConsoleSessionRequest,
) (*plugin.ConsoleSessionResult, error) {
	f.gotReq = req
	if f.err != nil {
		return nil, f.err
	}
	return f.res, nil
}

type fakeConsoleAuthorizer struct {
	fn func(req *auth.CheckRequest) *auth.CheckResult
}

func (f *fakeConsoleAuthorizer) CheckPermission(_ context.Context, req *auth.CheckRequest) (*auth.CheckResult, error) {
	return f.fn(req), nil
}

type captureConsoleAuditClient struct {
	ch chan *auditpb.RecordAuditLogRequest
}

func newCaptureConsoleAuditClient() *captureConsoleAuditClient {
	return &captureConsoleAuditClient{ch: make(chan *auditpb.RecordAuditLogRequest, 10)}
}

func (c *captureConsoleAuditClient) RecordAuditLog(
	_ context.Context,
	in *auditpb.RecordAuditLogRequest,
	_ ...grpc.CallOption,
) (*auditpb.RecordAuditLogResponse, error) {
	c.ch <- in
	return &auditpb.RecordAuditLogResponse{}, nil
}

func (c *captureConsoleAuditClient) waitOne(t *testing.T) *auditpb.RecordAuditLogRequest {
	t.Helper()
	select {
	case req := <-c.ch:
		return req
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for audit record")
		return nil
	}
}

type consoleTestFixture struct {
	svc        *Service
	instStore  *mockInstanceStore
	tplStore   *mockTemplateStore
	envStore   *mockEnvStore
	opener     *fakeConsoleOpener
	auditCli   *captureConsoleAuditClient
	instance   *model.ComponentInstance
	template   *model.ComponentTemplate
	env        *model.Environment
	authorizer *fakeConsoleAuthorizer
}

func newConsoleTestFixture(t *testing.T, opts ...ServiceOption) *consoleTestFixture {
	t.Helper()
	envPK := uint64(42)
	f := &consoleTestFixture{
		instStore: new(mockInstanceStore),
		tplStore:  new(mockTemplateStore),
		envStore:  new(mockEnvStore),
		auditCli:  newCaptureConsoleAuditClient(),
		opener: &fakeConsoleOpener{
			res: &plugin.ConsoleSessionResult{
				ConsoleURL:       "https://bcs.example.com/backend/web_console/?session_id=secret-sid&container_name=main",
				ExpiresInSeconds: 300,
				BCSRequestID:     "bcs-req-999",
				InstanceName:     "sbx-game-1-0",
			},
		},
		instance: &model.ComponentInstance{
			BaseModel:     model.BaseModel{ID: 10},
			ComponentID:   "cmp-sbx-1",
			Name:          "sandbox-main",
			SpaceID:       "space-1",
			EnvironmentID: &envPK,
			TemplateID:    "tpl-sandbox",
			InstanceType:  model.InstanceTypeManaged,
			ComponentType: "sandbox",
			Status:        model.StatusRunning,
			OutputValues:  model.JSON(`{"hosts":[{"name":"sbx-game-1-0","ip":"10.0.0.10","status":"Running","ready":true}]}`),
		},
		template: &model.ComponentTemplate{
			TemplateID:    "tpl-sandbox",
			Provider:      "system",
			ComponentType: "sandbox",
		},
		env: &model.Environment{
			BaseModel:     model.BaseModel{ID: envPK},
			SpaceID:       "space-1",
			EnvironmentID: "env-alpha",
		},
		authorizer: &fakeConsoleAuthorizer{
			fn: func(req *auth.CheckRequest) *auth.CheckResult {
				return &auth.CheckResult{Allowed: true, Role: "developer"}
			},
		},
	}
	f.instStore.On("GetByComponentID", mock.Anything, "cmp-sbx-1").Return(f.instance, nil)
	f.tplStore.On("GetByTemplateID", mock.Anything, "tpl-sandbox").Return(f.template, nil)
	f.envStore.On("Get", mock.Anything, envPK).Return(f.env, nil)

	baseOpts := []ServiceOption{
		WithInstanceStore(f.instStore),
		WithTemplateStore(f.tplStore),
		WithEnvStore(f.envStore),
		WithAuthorizer(f.authorizer),
		WithConsoleOpener(f.opener),
		WithAuditHelper(audithelper.NewHelper(f.auditCli, nil)),
	}
	f.svc = NewService(append(baseOpts, opts...)...)
	return f
}

func TestCreateConsoleSession_SuccessAndAuditRedaction(t *testing.T) {
	f := newConsoleTestFixture(t)
	ctx := testutil.MockContext("alice", "alice", "Alice")

	resp, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
		SpaceId:       "space-1",
		ComponentId:   "cmp-sbx-1",
		EnvironmentId: "env-alpha",
	})
	require.NoError(t, err)
	assert.Equal(t, f.opener.res.ConsoleURL, resp.GetConsoleUrl())
	assert.EqualValues(t, 300, resp.GetExpiresInSeconds())
	assert.Equal(t, "sbx-game-1-0", resp.GetInstanceName())
	assert.Equal(t, "10.0.0.10", resp.GetInstanceIp())

	require.NotNil(t, f.opener.gotReq)
	assert.Equal(t, "alice", f.opener.gotReq.Operator)
	assert.Equal(t, "env-alpha", f.opener.gotReq.EnvironmentID)
	assert.Equal(t, "sbx-game-1-0", f.opener.gotReq.InstanceName)

	auditReq := f.auditCli.waitOne(t)
	assert.Equal(t, audithelper.CategoryComponent, auditReq.GetCategory())
	assert.Equal(t, audithelper.ActionConsoleLogin, auditReq.GetAction())
	assert.Equal(t, audithelper.ResultSuccess, auditReq.GetResult())
	assert.True(t, auditReq.GetIsSensitive())
	assert.Equal(t, "env-alpha", auditReq.GetLabels()[audithelper.LabelEnvironmentID])
	assert.Equal(t, "sbx-game-1-0", auditReq.GetLabels()[audithelper.LabelInstanceName])
	meta := auditReq.GetMetadata().AsMap()
	assert.Equal(t, "10.0.0.10", meta["instance_ip"])
	assert.Equal(t, "bcs-req-999", meta["bcs_request_id"])
	assert.NotContains(t, meta, "console_url")
	assert.NotContains(t, meta, "session_id")
}

func TestCreateConsoleSession_EnvironmentScopedRBACAndCrossSpaceIsolation(t *testing.T) {
	t.Run("未认证或系统调用直接拒绝", func(t *testing.T) {
		f := newConsoleTestFixture(t)
		_, err := f.svc.CreateConsoleSession(context.Background(), &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1",
		})
		assertGRPCCode(t, err, codes.Unauthenticated)

		sysCtx := testutil.MockContext(auth.SystemOperator, auth.SystemOperator, "System")
		_, err = f.svc.CreateConsoleSession(sysCtx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1",
		})
		assertGRPCCode(t, err, codes.Unauthenticated)
	})

	t.Run("跨空间探测返回 NotFound", func(t *testing.T) {
		f := newConsoleTestFixture(t)
		ctx := testutil.MockContext("alice", "alice", "Alice")
		_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-other", ComponentId: "cmp-sbx-1",
		})
		assertGRPCCode(t, err, codes.NotFound)
	})

	t.Run("同空间跨环境水平越权被 ScopeTypeEnvironment 拦截并记审计", func(t *testing.T) {
		f := newConsoleTestFixture(t)
		f.authorizer.fn = func(req *auth.CheckRequest) *auth.CheckResult {
			assert.Equal(t, auth.PermComponentOperate, req.Permission)
			assert.Equal(t, model.ScopeTypeEnvironment, req.ResourceType)
			assert.Equal(t, "env-alpha", req.ResourceID)
			// 仅授权了 env-beta，未授权 env-alpha
			return &auth.CheckResult{Allowed: req.ResourceID == "env-beta", Role: "developer"}
		}
		ctx := testutil.MockContext("bob", "bob", "Bob")
		_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1",
		})
		assertGRPCCode(t, err, codes.PermissionDenied)

		auditReq := f.auditCli.waitOne(t)
		assert.Equal(t, audithelper.ResultDenied, auditReq.GetResult())
		assert.Equal(t, "env-alpha", auditReq.GetLabels()[audithelper.LabelEnvironmentID])
	})

	t.Run("空间级组件要求 PermSpaceUpdate 权限", func(t *testing.T) {
		f := newConsoleTestFixture(t)
		f.instance.EnvironmentID = nil
		var capturedReq *auth.CheckRequest
		f.authorizer.fn = func(req *auth.CheckRequest) *auth.CheckResult {
			capturedReq = req
			return &auth.CheckResult{Allowed: true, Role: "space_admin"}
		}
		ctx := testutil.MockContext("admin", "admin", "Admin")
		_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1",
		})
		require.NoError(t, err)
		require.NotNil(t, capturedReq)
		assert.Equal(t, auth.PermSpaceUpdate, capturedReq.Permission)
		assert.Equal(t, model.ScopeTypeSpace, capturedReq.ResourceType)
	})
}

func TestCreateConsoleSession_ValidationHostSelectionAndRateLimit(t *testing.T) {
	ctx := testutil.MockContext("alice", "alice", "Alice")

	t.Run("environmentId 不匹配拒绝", func(t *testing.T) {
		f := newConsoleTestFixture(t)
		_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1", EnvironmentId: "env-other",
		})
		assertGRPCCode(t, err, codes.InvalidArgument)
	})

	t.Run("非 sandbox 组件拒绝", func(t *testing.T) {
		f := newConsoleTestFixture(t)
		f.template.ComponentType = "mysql"
		_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1",
		})
		assertGRPCCode(t, err, codes.FailedPrecondition)
	})

	t.Run("非 running 状态拒绝", func(t *testing.T) {
		f := newConsoleTestFixture(t)
		f.instance.Status = "creating"
		_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1",
		})
		assertGRPCCode(t, err, codes.FailedPrecondition)
	})

	t.Run("多实例未指定 instanceName 拒绝，指定后放行", func(t *testing.T) {
		f := newConsoleTestFixture(t)
		f.instance.OutputValues = model.JSON(`{"hosts":[
			{"name":"sbx-game-1-0","ip":"10.0.0.10","status":"Running","ready":true},
			{"name":"sbx-game-1-1","ip":"10.0.0.11","status":"Running","ready":true}
		]}`)
		_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1",
		})
		assertGRPCCode(t, err, codes.InvalidArgument)

		_, err = f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1", InstanceName: "sbx-unknown-9",
		})
		assertGRPCCode(t, err, codes.NotFound)

		resp, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1", InstanceName: "sbx-game-1-1",
		})
		require.NoError(t, err)
		assert.Equal(t, "sbx-game-1-1", resp.GetInstanceName())
		assert.Equal(t, "10.0.0.11", resp.GetInstanceIp())
	})

	t.Run("实例未 Ready 拒绝", func(t *testing.T) {
		f := newConsoleTestFixture(t)
		f.instance.OutputValues = model.JSON(`{"hosts":[{"name":"sbx-game-1-0","ip":"10.0.0.10","status":"Starting","ready":false}]}`)
		_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1", InstanceName: "sbx-game-1-0",
		})
		assertGRPCCode(t, err, codes.FailedPrecondition)
	})

	t.Run("频控超限返回 ResourceExhausted", func(t *testing.T) {
		f := newConsoleTestFixture(t, WithConsoleRateLimit(2, time.Minute))
		for i := 0; i < 2; i++ {
			_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
				SpaceId: "space-1", ComponentId: "cmp-sbx-1",
			})
			require.NoError(t, err)
		}
		_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1",
		})
		assertGRPCCode(t, err, codes.ResourceExhausted)
	})

	t.Run("插件错误码准确映射", func(t *testing.T) {
		f := newConsoleTestFixture(t)
		f.opener.err = &plugin.ConsolePluginError{Code: "RESOURCE_NOT_OWNED", Message: "not owned"}
		_, err := f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1",
		})
		assertGRPCCode(t, err, codes.PermissionDenied)

		f.opener.err = &plugin.ConsolePluginError{Code: "PREREQUISITE_NOT_MET", Message: "disabled"}
		_, err = f.svc.CreateConsoleSession(ctx, &pb.CreateConsoleSessionRequest{
			SpaceId: "space-1", ComponentId: "cmp-sbx-1",
		})
		assertGRPCCode(t, err, codes.FailedPrecondition)
	})
}

func TestConsoleRateLimiterSlidingWindow(t *testing.T) {
	limiter := newConsoleRateLimiter(2, time.Minute)
	now := time.Now()
	limiter.now = func() time.Time { return now }
	require.True(t, limiter.allow("active"))
	require.True(t, limiter.allow("idle"))
	now = now.Add(30 * time.Second)
	require.True(t, limiter.allow("active"))
	require.False(t, limiter.allow("active"))

	// 窗口起点的记录刚好过期；拒绝的请求不占配额，也不延长窗口。
	now = now.Add(30 * time.Second)
	require.True(t, limiter.allow("active"))
	require.False(t, limiter.allow("active"))
	require.NotContains(t, limiter.counts, "idle")
}
