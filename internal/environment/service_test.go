// Package environment provides package functionality.
package environment

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	auditpb "github.com/Tencent/bk-env-governance/api/proto/audit"
	pb "github.com/Tencent/bk-env-governance/api/proto/environment"
	taskpb "github.com/Tencent/bk-env-governance/api/proto/task"
	"github.com/Tencent/bk-env-governance/pkg/audithelper"
	applog "github.com/Tencent/bk-env-governance/pkg/log"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type observedLogger struct {
	logger *zap.Logger
}

func (l *observedLogger) Debug(msg string, fields ...zap.Field) { l.logger.Debug(msg, fields...) }
func (l *observedLogger) Info(msg string, fields ...zap.Field)  { l.logger.Info(msg, fields...) }
func (l *observedLogger) Warn(msg string, fields ...zap.Field)  { l.logger.Warn(msg, fields...) }
func (l *observedLogger) Error(msg string, fields ...zap.Field) { l.logger.Error(msg, fields...) }
func (l *observedLogger) Fatal(msg string, fields ...zap.Field) { l.logger.Fatal(msg, fields...) }
func (l *observedLogger) With(fields ...zap.Field) applog.Logger {
	return &observedLogger{logger: l.logger.With(fields...)}
}
func (l *observedLogger) Named(name string) applog.Logger {
	return &observedLogger{logger: l.logger.Named(name)}
}
func (l *observedLogger) Sync() error             { return l.logger.Sync() }
func (l *observedLogger) Underlying() *zap.Logger { return l.logger }

type logCaptureEntry struct {
	Attempt     int64  `json:"attempt"`
	Level       string `json:"level"`
	MaxAttempts int64  `json:"max_attempts"`
	Message     string `json:"msg"`
	TaskID      string `json:"task_id"`
}

func newCapturedLogger(level zapcore.Level) (*observedLogger, *bytes.Buffer) {
	buf := &bytes.Buffer{}
	encoderCfg := zap.NewProductionEncoderConfig()
	encoderCfg.TimeKey = ""
	core := zapcore.NewCore(
		zapcore.NewJSONEncoder(encoderCfg),
		zapcore.AddSync(buf),
		level,
	)
	return &observedLogger{logger: zap.New(core)}, buf
}

func parseCapturedLogs(t *testing.T, buf *bytes.Buffer) []logCaptureEntry {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	entries := make([]logCaptureEntry, 0, len(lines))
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var entry logCaptureEntry
		require.NoError(t, json.Unmarshal([]byte(line), &entry))
		entries = append(entries, entry)
	}
	return entries
}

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

// overrideExistsEnvStore forces Exists result for create-conflict tests.
type overrideExistsEnvStore struct {
	*mockEnvStore
	exists bool
}

func (o *overrideExistsEnvStore) Exists(ctx context.Context, spaceID, name string) (bool, error) {
	return o.exists, nil
}

// errUpdateEnvStore fails Update for audit failure tests.
type errUpdateEnvStore struct {
	*mockEnvStore
}

func (e *errUpdateEnvStore) Update(ctx context.Context, env *model.Environment) error {
	return errors.New("db down")
}

// errCreateEnvStore fails Create for audit failure tests.
type errCreateEnvStore struct {
	*mockEnvStore
}

func (e *errCreateEnvStore) Create(ctx context.Context, env *model.Environment) error {
	return errors.New("db down")
}

type startErrTaskClient struct {
	*mockTaskClient
	failTaskID            string
	alwaysFail            bool
	failuresBeforeSuccess int
	failureMessage        string
}

func (c *startErrTaskClient) StartTask(
	ctx context.Context,
	in *taskpb.StartTaskRequest,
	opts ...grpc.CallOption,
) (*emptypb.Empty, error) {
	c.startCalls = append(c.startCalls, in.TaskId)
	if in.TaskId == c.failTaskID {
		failure := fmt.Errorf("start failed for %s", in.TaskId)
		if c.failureMessage != "" {
			failure = errors.New(c.failureMessage)
		}
		if c.alwaysFail {
			return nil, failure
		}
		if c.failuresBeforeSuccess > 0 {
			c.failuresBeforeSuccess--
			return nil, failure
		}
		return &emptypb.Empty{}, nil
	}
	return &emptypb.Empty{}, nil
}

func (c *startErrTaskClient) GetTask(
	ctx context.Context,
	in *taskpb.GetTaskRequest,
	opts ...grpc.CallOption,
) (*taskpb.GetTaskResponse, error) {
	if in.TaskId == c.failTaskID {
		return &taskpb.GetTaskResponse{Task: &taskpb.Task{TaskId: in.TaskId, Status: "init"}}, nil
	}
	return c.mockTaskClient.GetTask(ctx, in, opts...)
}

func TestAudit_CreateEnvironment_Success(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ss := newMockSpaceStore()
	ss.spaces["sp-1"] = &model.Space{SpaceID: "sp-1", Name: "s"}
	es := newMockEnvStore()
	svc := NewService(
		WithSpaceStore(ss),
		WithEnvStore(es),
		WithAuditHelper(ah),
		WithSpaceBcsProjectStore(newStubSpaceBcsProjectStore()),
	)

	ctx := testutil.MockContext("u1", "alice", "Alice")
	resp, err := svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
		SpaceId:     "sp-1",
		Name:        "new-env",
		DisplayName: "display-secret-canary",
		Description: "description-secret-canary",
		Labels:      map[string]string{"secret_id": "label-secret-canary"},
	})
	require.NoError(t, err)
	require.NotNil(t, resp.Environment)

	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "space", req.GetCategory())
	assert.Equal(t, "create", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	assert.Equal(t, "sp-1", req.GetSpaceId())
	assert.Equal(t, resp.Environment.EnvironmentId, req.GetResourceId())
	lbl := req.GetLabels()
	_, hasEnvLabel := lbl[audithelper.LabelEnvironmentID]
	assert.False(t, hasEnvLabel)
	assert.NotNil(t, req.GetAfterState())
	assert.NotContains(t, req.String(), "display-secret-canary")
	assert.NotContains(t, req.String(), "description-secret-canary")
	assert.NotContains(t, req.String(), "label-secret-canary")
	assert.NotContains(t, req.GetAfterState().GetFields(), "display_name")
	assert.NotContains(t, req.GetAfterState().GetFields(), "description")
	assert.NotContains(t, req.GetAfterState().GetFields(), "labels")
}

func TestAudit_CreateEnvironment_FailedWhenExists(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ss := newMockSpaceStore()
	ss.spaces["sp-1"] = &model.Space{SpaceID: "sp-1", Name: "s"}
	base := newMockEnvStore()
	es := &overrideExistsEnvStore{mockEnvStore: base, exists: true}
	svc := NewService(WithSpaceStore(ss), WithEnvStore(es), WithAuditHelper(ah))

	ctx := testutil.MockContext("u1", "alice", "Alice")
	_, err := svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
		SpaceId: "sp-1", Name: "dup", DisplayName: "D", Description: "x",
	})
	require.Error(t, err)
	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "failed", req.GetResult())
	assert.NotEmpty(t, req.GetErrorMessage())
	lbl := req.GetLabels()
	_, ok := lbl[audithelper.LabelEnvironmentID]
	assert.False(t, ok)
}

func TestAudit_CreateEnvironment_FailedOnCreateError(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ss := newMockSpaceStore()
	ss.spaces["sp-1"] = &model.Space{SpaceID: "sp-1", Name: "s"}
	es := &errCreateEnvStore{mockEnvStore: newMockEnvStore()}
	svc := NewService(
		WithSpaceStore(ss),
		WithEnvStore(es),
		WithAuditHelper(ah),
		WithSpaceBcsProjectStore(newStubSpaceBcsProjectStore()),
	)

	ctx := testutil.MockContext("u1", "alice", "Alice")
	_, err := svc.CreateEnvironment(ctx, &pb.CreateEnvironmentRequest{
		SpaceId: "sp-1", Name: "e1", DisplayName: "E", Description: "x",
	})
	require.Error(t, err)
	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "failed", req.GetResult())
	assert.Contains(t, req.GetErrorMessage(), "db down")
}

func TestAudit_UpdateEnvironment_Success_WithBeforeAfter(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ss := newMockSpaceStore()
	ss.spaces["sp-1"] = &model.Space{SpaceID: "sp-1", Name: "s"}
	es := newMockEnvStore()
	existing := &model.Environment{
		BaseModel:     model.BaseModel{ID: 10},
		EnvironmentID: "env-1",
		SpaceID:       "sp-1",
		Name:          "n",
		DisplayName:   "old",
		Description:   "d",
		Status:        model.StatusRunning,
	}
	es.envs["env-1"] = existing
	svc := NewService(WithSpaceStore(ss), WithEnvStore(es), WithAuditHelper(ah))

	ctx := testutil.MockContext("u1", "alice", "Alice")
	_, err := svc.UpdateEnvironment(ctx, &pb.UpdateEnvironmentRequest{
		SpaceId: "sp-1", EnvironmentId: "env-1", DisplayName: "new",
	})
	require.NoError(t, err)
	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "update", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	require.NotNil(t, req.GetBeforeState())
	require.NotNil(t, req.GetAfterState())
	assert.Equal(t, "old", req.GetBeforeState().GetFields()["display_name"].GetStringValue())
	assert.Equal(t, "new", req.GetAfterState().GetFields()["display_name"].GetStringValue())
	lbl := req.GetLabels()
	assert.Equal(t, "env-1", lbl["environment_id"])
}

func TestAudit_UpdateEnvironment_FailedOnUpdateError(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ss := newMockSpaceStore()
	ss.spaces["sp-1"] = &model.Space{SpaceID: "sp-1", Name: "s"}
	base := newMockEnvStore()
	existing := &model.Environment{
		BaseModel:     model.BaseModel{ID: 10},
		EnvironmentID: "env-1",
		SpaceID:       "sp-1",
		Name:          "n",
		DisplayName:   "old",
		Status:        model.StatusRunning,
	}
	base.envs["env-1"] = existing
	es := &errUpdateEnvStore{mockEnvStore: base}
	svc := NewService(WithSpaceStore(ss), WithEnvStore(es), WithAuditHelper(ah))

	ctx := testutil.MockContext("u1", "alice", "Alice")
	_, err := svc.UpdateEnvironment(ctx, &pb.UpdateEnvironmentRequest{
		SpaceId: "sp-1", EnvironmentId: "env-1", DisplayName: "x",
	})
	require.Error(t, err)
	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "failed", req.GetResult())
	assert.Contains(t, req.GetErrorMessage(), "db down")
}

func TestAudit_DeleteEnvironment_Success(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ss := newMockSpaceStore()
	ss.spaces["sp-1"] = &model.Space{SpaceID: "sp-1", Name: "s"}
	es := newMockEnvStore()
	env := &model.Environment{
		BaseModel:     model.BaseModel{ID: 20},
		EnvironmentID: "env-del",
		SpaceID:       "sp-1",
		Name:          "n",
		Status:        model.StatusFailed,
	}
	es.envs["env-del"] = env
	comp := newMockComponentInstanceStore()
	svc := NewService(
		WithSpaceStore(ss),
		WithEnvStore(es),
		WithComponentInstanceStore(comp),
		WithAuditHelper(ah),
	)

	ctx := testutil.MockContext("u1", "alice", "Alice")
	err := svc.DeleteEnvironment(ctx, &pb.DeleteEnvironmentRequest{SpaceId: "sp-1", EnvironmentId: "env-del"})
	require.NoError(t, err)
	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "space", req.GetCategory())
	assert.Equal(t, "delete", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	require.NotNil(t, req.GetBeforeState())
	_, hasEnvLabel := req.GetLabels()[audithelper.LabelEnvironmentID]
	assert.False(t, hasEnvLabel)
}

func TestAudit_DeployEnvironment_Success_NoInstances(t *testing.T) {
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ss := newMockSpaceStore()
	ss.spaces["sp-1"] = &model.Space{SpaceID: "sp-1", Name: "s"}
	es := newMockEnvStore()
	env := &model.Environment{
		BaseModel:     model.BaseModel{ID: 30},
		EnvironmentID: "env-d",
		SpaceID:       "sp-1",
		Name:          "n",
		Status:        model.StatusUndeployed,
	}
	es.envs["env-d"] = env
	comp := newMockComponentInstanceStore()
	svc := NewService(
		WithSpaceStore(ss),
		WithEnvStore(es),
		WithComponentInstanceStore(comp),
		WithTaskClient(newMockTaskClient()),
		WithAuditHelper(ah),
	)

	ctx := testutil.MockContext("u1", "alice", "Alice")
	_, err := svc.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{SpaceId: "sp-1", EnvironmentId: "env-d"})
	require.NoError(t, err)
	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, "deploy", req.GetAction())
	assert.Equal(t, "success", req.GetResult())
	assert.NotNil(t, req.GetAfterState())
	lbl := req.GetLabels()
	assert.Equal(t, "env-d", lbl[audithelper.LabelEnvironmentID])
	_, hasTaskID := lbl[audithelper.LabelTaskID]
	assert.False(t, hasTaskID)
	_, hasDeleteTaskID := lbl[audithelper.LabelDeleteTaskID]
	assert.False(t, hasDeleteTaskID)
}

func TestEnvironmentAuditLabels_OmitEmptyValues(t *testing.T) {
	labels := environmentAuditLabels("env-1", "", "task-del")

	require.Len(t, labels, 2)
	assert.Equal(t, "env-1", labels[audithelper.LabelEnvironmentID])
	assert.Equal(t, "task-del", labels[audithelper.LabelDeleteTaskID])
	_, ok := labels[audithelper.LabelTaskID]
	assert.False(t, ok)
}

func TestAudit_DeployEnvironment_FailedOnStartTask_RecordsAuditWithoutEmptyLabels(t *testing.T) {
	// 测试场景：部署任务启动失败时应记录失败审计且标签不包含空值
	// 前置条件：环境存在且任务服务在启动 task-1 时返回错误
	// 预期结果：DeployEnvironment 返回错误，审计日志标记为失败并携带 environment/task 标签
	stub := &auditStubClient{done: make(chan struct{}, 4)}
	ah := audithelper.NewHelper(stub, applog.NewNop())
	ss := newMockSpaceStore()
	ss.spaces["sp-1"] = &model.Space{SpaceID: "sp-1", Name: "s"}
	es := newMockEnvStore()
	env := &model.Environment{
		BaseModel:     model.BaseModel{ID: 31},
		EnvironmentID: "env-start-fail",
		SpaceID:       "sp-1",
		Name:          "n",
		Status:        model.StatusUndeployed,
	}
	es.envs["env-start-fail"] = env
	comp := newMockComponentInstanceStore()
	envID := env.ID
	comp.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-1",
		EnvironmentID:     &envID,
		Name:              "component-1",
		DisplayName:       "Component 1",
		Category:          "database",
		Provider:          "test",
		ComponentType:     "mysql",
		Status:            model.StatusUndeployed,
		PendingChangeType: model.PendingChangeTypeAdd,
	}
	taskClient := &startErrTaskClient{
		mockTaskClient: newMockTaskClient(),
		failTaskID:     "task-1",
		alwaysFail:     true,
	}
	svc := NewService(
		WithSpaceStore(ss),
		WithEnvStore(es),
		WithComponentInstanceStore(comp),
		WithTaskClient(taskClient),
		WithAuditHelper(ah),
	)

	ctx := testutil.MockContext("u1", "alice", "Alice")
	_, err := svc.DeployEnvironment(ctx, &pb.DeployEnvironmentRequest{SpaceId: "sp-1", EnvironmentId: "env-start-fail"})
	require.Error(t, err)

	waitAudit(t, stub.done)
	req := stub.last()
	require.NotNil(t, req)
	assert.Equal(t, audithelper.ActionDeploy, req.GetAction())
	assert.Equal(t, audithelper.ResultFailed, req.GetResult())
	assert.Contains(t, req.GetErrorMessage(), "环境任务未启动并已取消")
	assert.Equal(t, "env-start-fail", req.GetLabels()[audithelper.LabelEnvironmentID])
	assert.Equal(t, "task-1", req.GetLabels()[audithelper.LabelTaskID])
	_, hasDeleteTask := req.GetLabels()[audithelper.LabelDeleteTaskID]
	assert.False(t, hasDeleteTask)
}

func TestDeployEnvironment_StartTaskFailed_MarksEnvironmentFailedAndClearsActiveTasks(t *testing.T) {
	// 测试场景：部署任务连续启动失败时应将环境置为失败并清空活动任务
	// 前置条件：环境可部署，任务创建成功，但 StartTask 三次都失败
	// 预期结果：DeployEnvironment 返回错误，环境状态为 failed，active_tasks 为空
	ss := newMockSpaceStore()
	ss.spaces["sp-1"] = &model.Space{SpaceID: "sp-1", Name: "s"}
	es := newMockEnvStore()
	env := &model.Environment{
		BaseModel:     model.BaseModel{ID: 32},
		EnvironmentID: "env-start-fail-state",
		SpaceID:       "sp-1",
		Name:          "n",
		Status:        model.StatusUndeployed,
	}
	es.envs["env-start-fail-state"] = env

	comp := newMockComponentInstanceStore()
	envID := env.ID
	comp.instances["cmp-1"] = &model.ComponentInstance{
		BaseModel:         model.BaseModel{ID: 1},
		ComponentID:       "cmp-1",
		EnvironmentID:     &envID,
		Name:              "component-1",
		Status:            model.StatusUndeployed,
		PendingChangeType: model.PendingChangeTypeAdd,
	}

	taskClient := &startErrTaskClient{
		mockTaskClient:        newMockTaskClient(),
		failTaskID:            "task-1",
		alwaysFail:            true,
		failuresBeforeSuccess: 3,
	}
	svc := NewService(
		WithSpaceStore(ss),
		WithEnvStore(es),
		WithComponentInstanceStore(comp),
		WithTaskClient(taskClient),
	)

	_, err := svc.DeployEnvironment(context.Background(), &pb.DeployEnvironmentRequest{
		SpaceId: "sp-1", EnvironmentId: "env-start-fail-state",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "环境任务未启动并已取消")
	assert.Len(t, taskClient.startCalls, 3)
	assert.Equal(t, model.StatusFailed, env.Status)
	assert.Nil(t, env.ActiveTasks)
}

func TestStartTaskViaClient_RetriesAndEventuallySucceeds(t *testing.T) {
	// 测试场景：启动任务前两次失败第三次成功时应重试到成功
	// 前置条件：任务客户端对同一 taskId 前两次返回错误，第三次返回成功
	// 预期结果：startTaskViaClient 返回 nil，且 StartTask 被调用三次
	taskClient := &startErrTaskClient{
		mockTaskClient:        newMockTaskClient(),
		failTaskID:            "task-1",
		failuresBeforeSuccess: 2,
	}

	err := startTaskViaClient(context.Background(), taskClient, "task-1")
	require.NoError(t, err)
	assert.Len(t, taskClient.startCalls, 3)
}

func TestStartTaskViaClient_RetryFailures_EmitWarningLogs(t *testing.T) {
	// 测试场景：启动任务重试过程中前置失败应记录告警日志
	// 前置条件：同一任务前两次启动失败，第三次成功，context 中注入可观测 logger
	// 预期结果：记录两条 warn 日志，包含 task_id、attempt、max_attempts 字段
	taskClient := &startErrTaskClient{
		mockTaskClient:        newMockTaskClient(),
		failTaskID:            "task-1",
		failuresBeforeSuccess: 2,
	}
	logger, logs := newCapturedLogger(zap.WarnLevel)
	ctx := applog.WithContext(context.Background(), logger)

	err := startTaskViaClient(ctx, taskClient, "task-1")
	require.NoError(t, err)

	entries := parseCapturedLogs(t, logs)
	require.Len(t, entries, 2)
	assert.Equal(t, "warn", entries[0].Level)
	assert.Equal(t, "failed to start task, will retry", entries[0].Message)
	assert.Equal(t, "task-1", entries[0].TaskID)
	assert.Equal(t, int64(1), entries[0].Attempt)
	assert.Equal(t, int64(startTaskMaxAttempts), entries[0].MaxAttempts)
	assert.Equal(t, int64(2), entries[1].Attempt)
}
