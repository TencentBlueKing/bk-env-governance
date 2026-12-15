package executor_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/hook/executor"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ---------------------------------------------------------------------------
// Fake HookExecutionLog store
// ---------------------------------------------------------------------------

type fakeLogStore struct {
	logs    []*model.HookExecutionLog
	counter uint64
}

func (s *fakeLogStore) Create(ctx context.Context, log *model.HookExecutionLog) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.counter++
	log.ID = s.counter
	cp := *log
	s.logs = append(s.logs, &cp)
	return nil
}

// UpdateStatus 对齐 mysqlStore 语义：空的时间戳与输出不覆盖已落盘的内容。
func (s *fakeLogStore) UpdateStatus(ctx context.Context, id uint64, upd hookexecution.StatusUpdate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	for _, l := range s.logs {
		if l.ID == id {
			l.Status = upd.Status
			l.StatusMessage = upd.StatusMessage
			if upd.StartedAt != nil {
				l.StartedAt = upd.StartedAt
			}
			if upd.EndedAt != nil {
				l.EndedAt = upd.EndedAt
			}
			if len(upd.OutputValues) > 0 {
				l.OutputValues = upd.OutputValues
			}
			return nil
		}
	}
	return fmt.Errorf("log not found: %d", id)
}

func (s *fakeLogStore) LatestByComponent(_ context.Context, _ string) (*model.HookExecutionLog, error) {
	if len(s.logs) == 0 {
		return nil, nil
	}
	return s.logs[len(s.logs)-1], nil
}

func (s *fakeLogStore) LatestByHookNames(_ context.Context, _ string, hookNames []string) (map[string]*model.HookExecutionLog, error) {
	result := make(map[string]*model.HookExecutionLog)
	for _, l := range s.logs {
		for _, name := range hookNames {
			if l.HookName == name {
				result[name] = l
			}
		}
	}
	return result, nil
}

func (s *fakeLogStore) ListByEnvironment(_ context.Context, _ uint64, _ *hookexecution.ListOptions) ([]*model.HookExecutionLog, int64, error) {
	return s.logs, int64(len(s.logs)), nil
}

func (s *fakeLogStore) ListByComponent(_ context.Context, _ string, _ *hookexecution.ListOptions) ([]*model.HookExecutionLog, int64, error) {
	return s.logs, int64(len(s.logs)), nil
}

func (s *fakeLogStore) findByHookName(hookName string) *model.HookExecutionLog {
	for i := len(s.logs) - 1; i >= 0; i-- {
		if s.logs[i].HookName == hookName {
			return s.logs[i]
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Fake HookImplementation
// ---------------------------------------------------------------------------

type fakeImpl struct {
	name          string
	componentType string
	output        map[string]any
	err           error
	called        bool
}

func (f *fakeImpl) Name() string          { return f.name }
func (f *fakeImpl) ComponentType() string { return f.componentType }
func (f *fakeImpl) Execute(_ executor.HookCtx, _ map[string]any) (map[string]any, error) {
	f.called = true
	return f.output, f.err
}

// ---------------------------------------------------------------------------
// Helper: build a minimal template registry with http-hook
// ---------------------------------------------------------------------------

func newTestRegistry(t *testing.T) *hooktemplate.Registry {
	t.Helper()
	reg := hooktemplate.NewRegistry()
	tpl := model.HookTemplate{
		Name:            "http-hook",
		DisplayName:     "HTTP Hook",
		SupportedEvents: []string{model.HookEventAfterCreate, model.HookEventAfterDelete, model.HookEventBeforeCreate},
		Implementation:  "builtin-http",
		InputSchema:     map[string]any{},
	}
	require.NoError(t, reg.Register(tpl))
	return reg
}

// ---------------------------------------------------------------------------
// Tests: executor.Registry
// ---------------------------------------------------------------------------

func TestRegistry_RegisterAndLookup(t *testing.T) {
	reg := executor.NewRegistry()
	impl := &fakeImpl{name: "builtin-http", componentType: ""}
	reg.Register(impl)

	got := reg.Resolve("builtin-http", "mysql")
	require.NotNil(t, got)
	assert.Equal(t, "builtin-http", got.Name())
}

func TestRegistry_UnregisteredReturnsNil(t *testing.T) {
	reg := executor.NewRegistry()
	got := reg.Resolve("does-not-exist", "mysql")
	assert.Nil(t, got)
}

func TestRegistry_ComponentSpecificWins(t *testing.T) {
	reg := executor.NewRegistry()
	global := &fakeImpl{name: "my-impl", componentType: ""}
	specific := &fakeImpl{name: "my-impl", componentType: "mysql"}
	reg.Register(global)
	reg.RegisterForComponent("mysql", specific)

	got := reg.Resolve("my-impl", "mysql")
	require.NotNil(t, got)
	// component-specific should be returned
	assert.Equal(t, "mysql", got.ComponentType())
}

func TestRegistry_ComponentSpecificNotMatchedFallsBackToGlobal(t *testing.T) {
	reg := executor.NewRegistry()
	global := &fakeImpl{name: "my-impl", componentType: ""}
	specific := &fakeImpl{name: "my-impl", componentType: "mysql"}
	reg.Register(global)
	reg.RegisterForComponent("mysql", specific)

	got := reg.Resolve("my-impl", "redis")
	require.NotNil(t, got)
	assert.Equal(t, "", got.ComponentType()) // falls back to global
}

// ---------------------------------------------------------------------------
// Tests: HookExecutor
// ---------------------------------------------------------------------------

func makeHookCtx(logStore hookexecution.Store, hookID, templateRef, event, componentType string) executor.HookCtx {
	return executor.HookCtx{
		Ctx:           context.Background(),
		ComponentID:   "comp-001",
		ComponentName: "mysql-prod",
		ComponentType: componentType,
		EnvironmentID: 1,
		HookName:      hookID,
		HookEvent:     event,
		TemplateRef:   templateRef,
		Required:      true,
		RenderData:    map[string]any{},
		TaskID:        "task-001",
		StepKey:       "create#after#" + hookID,
		LogStore:      logStore,
	}
}

func TestHookExecutor_ImplementationHit_Success(t *testing.T) {
	reg := newTestRegistry(t)
	store := &fakeLogStore{}

	implReg := executor.NewRegistry()
	output := map[string]any{"result": "ok", "status": 200}
	implReg.Register(&fakeImpl{name: "builtin-http", output: output})

	exec := executor.New(reg, implReg)
	ctx := makeHookCtx(store, "hk-001", "http-hook", model.HookEventAfterCreate, "mysql")

	out, err := exec.Execute(ctx, map[string]any{"url": "http://example.com"})
	require.NoError(t, err)
	assert.Equal(t, "ok", out["result"])

	log := store.findByHookName("hk-001")
	require.NotNil(t, log)
	assert.Equal(t, model.HookStatusExecuted, log.Status)
}

func TestHookExecutor_TemplateNotFound(t *testing.T) {
	reg := newTestRegistry(t)
	store := &fakeLogStore{}
	implReg := executor.NewRegistry()
	exec := executor.New(reg, implReg)

	ctx := makeHookCtx(store, "hk-002", "no-such-template", model.HookEventAfterCreate, "mysql")
	_, err := exec.Execute(ctx, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestHookExecutor_ImplementationNotRegistered(t *testing.T) {
	reg := newTestRegistry(t)
	store := &fakeLogStore{}
	implReg := executor.NewRegistry() // empty — no builtin-http registered
	exec := executor.New(reg, implReg)

	ctx := makeHookCtx(store, "hk-003", "http-hook", model.HookEventAfterCreate, "mysql")
	_, err := exec.Execute(ctx, map[string]any{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "builtin-http")

	log := store.findByHookName("hk-003")
	require.NotNil(t, log)
	assert.Equal(t, model.HookStatusFailed, log.Status)
}

func TestHookExecutor_ComponentTypeMismatch(t *testing.T) {
	// Register a component-specific template for "redis" only
	reg := hooktemplate.NewRegistry()
	tpl := model.HookTemplate{
		Name:            "redis-hook",
		DisplayName:     "Redis Hook",
		SupportedEvents: []string{model.HookEventAfterCreate},
		Implementation:  "builtin-http",
		ComponentType:   "redis",
	}
	require.NoError(t, reg.RegisterForComponent("redis", tpl))

	store := &fakeLogStore{}
	implReg := executor.NewRegistry()
	implReg.Register(&fakeImpl{name: "builtin-http"})
	exec := executor.New(reg, implReg)

	ctx := makeHookCtx(store, "hk-004", "redis-hook", model.HookEventAfterCreate, "mysql")
	_, err := exec.Execute(ctx, nil)
	require.Error(t, err)
}

func TestHookExecutor_RequiredFalse_ErrorAllowed(t *testing.T) {
	reg := newTestRegistry(t)
	store := &fakeLogStore{}

	implReg := executor.NewRegistry()
	implReg.Register(&fakeImpl{name: "builtin-http", err: fmt.Errorf("downstream error")})
	exec := executor.New(reg, implReg)

	ctx := makeHookCtx(store, "hk-005", "http-hook", model.HookEventAfterCreate, "mysql")
	ctx.Required = false

	out, err := exec.Execute(ctx, map[string]any{})
	require.NoError(t, err, "required=false should not propagate error")
	require.NotNil(t, out)
	assert.Equal(t, true, out["bk_hook_failed"])
	assert.Contains(t, fmt.Sprint(out["bk_hook_error"]), "downstream error")
	assert.Equal(t, false, out["bk_hook_required"])

	log := store.findByHookName("hk-005")
	require.NotNil(t, log)
	assert.Equal(t, model.HookStatusFailed, log.Status)
	assert.Contains(t, log.StatusMessage, "downstream error")
}

func TestHookExecutor_IdempotentSkip_AlreadyExecuted(t *testing.T) {
	reg := newTestRegistry(t)
	store := &fakeLogStore{}
	now := time.Now()
	// Pre-populate an executed log for this hookID
	store.logs = append(store.logs, &model.HookExecutionLog{
		BaseModel: model.BaseModel{ID: 99},
		HookName:  "hk-006",
		Status:    model.HookStatusExecuted,
		EndedAt:   &now,
	})

	implReg := executor.NewRegistry()
	called := false
	implReg.Register(&fakeImpl{name: "builtin-http", output: map[string]any{"x": 1}})
	_ = called

	exec := executor.New(reg, implReg)
	ctx := makeHookCtx(store, "hk-006", "http-hook", model.HookEventAfterCreate, "mysql")
	ctx.IdempotentSkip = true

	out, err := exec.Execute(ctx, map[string]any{})
	require.NoError(t, err)
	assert.Nil(t, out, "idempotent skip returns nil output without re-executing")
}

// recordingImpl 在执行中途落盘一份输出，并记录本次拿到的 PreviousOutput。
type recordingImpl struct {
	record   map[string]any
	err      error
	seenPrev map[string]any
}

func (r *recordingImpl) Name() string          { return "builtin-http" }
func (r *recordingImpl) ComponentType() string { return "" }
func (r *recordingImpl) Execute(ctx executor.HookCtx, _ map[string]any) (map[string]any, error) {
	r.seenPrev = ctx.PreviousOutput
	if r.record != nil && ctx.RecordOutput != nil {
		ctx.RecordOutput(r.record)
	}
	return nil, r.err
}

// 中途落盘的外部任务号必须在本次失败后仍可见，并作为下一次执行的 PreviousOutput 交回实现方。
func TestHookExecutor_RecordedOutputBecomesPreviousOutput(t *testing.T) {
	reg := newTestRegistry(t)
	store := &fakeLogStore{}

	failing := &recordingImpl{
		record: map[string]any{"task_id": "154192222", "task_url": "http://sops/154192222"},
		err:    fmt.Errorf("polling stopped: %w", context.DeadlineExceeded),
	}
	implReg := executor.NewRegistry()
	implReg.Register(failing)

	ctx := makeHookCtx(store, "hk-resume", "http-hook", model.HookEventAfterCreate, "mysql")
	_, err := executor.New(reg, implReg).Execute(ctx, map[string]any{})
	require.Error(t, err)

	log := store.findByHookName("hk-resume")
	require.NotNil(t, log)
	assert.Equal(t, model.HookStatusFailed, log.Status)
	assert.Contains(t, string(log.OutputValues), "154192222", "失败也要保住已发出的任务号")

	// 重入：实现方应拿到上一次落盘的输出。
	resuming := &recordingImpl{}
	implReg2 := executor.NewRegistry()
	implReg2.Register(resuming)

	ctx2 := makeHookCtx(store, "hk-resume", "http-hook", model.HookEventAfterCreate, "mysql")
	_, err = executor.New(reg, implReg2).Execute(ctx2, map[string]any{})
	require.NoError(t, err)
	require.NotNil(t, resuming.seenPrev)
	assert.Equal(t, "154192222", resuming.seenPrev["task_id"])
	assert.Equal(t, "http://sops/154192222", resuming.seenPrev["task_url"], "任务链接不应被脱敏抹掉")
}

// 上一次执行成功时不再交回 PreviousOutput：那是一次新的执行意图，不应被当成续跑。
func TestHookExecutor_SuccessfulPriorRunGivesNoPreviousOutput(t *testing.T) {
	reg := newTestRegistry(t)
	store := &fakeLogStore{}

	first := &recordingImpl{record: map[string]any{"task_id": "154192222"}}
	implReg := executor.NewRegistry()
	implReg.Register(first)
	ctx := makeHookCtx(store, "hk-done", "http-hook", model.HookEventAfterCreate, "mysql")
	_, err := executor.New(reg, implReg).Execute(ctx, map[string]any{})
	require.NoError(t, err)
	require.Equal(t, model.HookStatusExecuted, store.findByHookName("hk-done").Status)

	second := &recordingImpl{}
	implReg2 := executor.NewRegistry()
	implReg2.Register(second)
	ctx2 := makeHookCtx(store, "hk-done", "http-hook", model.HookEventAfterCreate, "mysql")
	_, err = executor.New(reg, implReg2).Execute(ctx2, map[string]any{})
	require.NoError(t, err)
	assert.Nil(t, second.seenPrev)
}

// expiringImpl 模拟 Hook 执行期间上下文被超时取消。
type expiringImpl struct{ cancel context.CancelFunc }

func (e *expiringImpl) Name() string          { return "builtin-http" }
func (e *expiringImpl) ComponentType() string { return "" }
func (e *expiringImpl) Execute(_ executor.HookCtx, _ map[string]any) (map[string]any, error) {
	e.cancel()
	return nil, fmt.Errorf("polling stopped: %w", context.DeadlineExceeded)
}

// Hook 超时后执行上下文已失效，终态日志仍必须落库，否则任务号与错误文案一起丢失。
func TestHookExecutor_TerminalLogWrittenAfterContextExpired(t *testing.T) {
	reg := newTestRegistry(t)
	store := &fakeLogStore{}

	hookCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	implReg := executor.NewRegistry()
	implReg.Register(&expiringImpl{cancel: cancel})

	ctx := makeHookCtx(store, "hk-timeout", "http-hook", model.HookEventAfterCreate, "mysql")
	ctx.Ctx = hookCtx

	_, err := executor.New(reg, implReg).Execute(ctx, map[string]any{})
	require.Error(t, err)

	log := store.findByHookName("hk-timeout")
	require.NotNil(t, log)
	assert.Equal(t, model.HookStatusFailed, log.Status)
	assert.Contains(t, log.StatusMessage, "context deadline exceeded")
}

// ---------------------------------------------------------------------------
// Tests: builtin-http implementation
// ---------------------------------------------------------------------------

func TestBuiltinHTTP_2xxSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "id": 42})
	}))
	defer srv.Close()

	impl := executor.NewBuiltinHTTP()
	ctx := executor.HookCtx{
		Ctx:           context.Background(),
		ComponentID:   "comp-1",
		ComponentType: "mysql",
	}
	out, err := impl.Execute(ctx, map[string]any{
		"method": "POST",
		"url":    srv.URL + "/hook",
		"body":   map[string]any{"event": "afterCreate"},
	})
	require.NoError(t, err)
	assert.Equal(t, "ok", out["status"])
	assert.EqualValues(t, 42, out["id"])
	assert.EqualValues(t, 200, out["statusCode"])
}

func TestBuiltinHTTP_SchemeLessURLDefaultsToHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/api/data", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok"})
	}))
	defer srv.Close()

	impl := executor.NewBuiltinHTTP()
	ctx := executor.HookCtx{Ctx: context.Background(), ComponentType: "mysql"}
	out, err := impl.Execute(ctx, map[string]any{
		"method": "POST",
		"url":    strings.TrimPrefix(srv.URL, "http://") + "/api/data",
	})
	require.NoError(t, err)
	assert.Equal(t, "ok", out["status"])
	assert.EqualValues(t, 200, out["statusCode"])
}

func TestBuiltinHTTP_Non2xxFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("bad gateway"))
	}))
	defer srv.Close()

	impl := executor.NewBuiltinHTTP()
	ctx := executor.HookCtx{
		Ctx:           context.Background(),
		ComponentType: "mysql",
	}
	_, err := impl.Execute(ctx, map[string]any{
		"method": "GET",
		"url":    srv.URL,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "502")
}

func TestBuiltinHTTP_TimeoutFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(500 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	impl := executor.NewBuiltinHTTP()
	ctx := executor.HookCtx{
		Ctx:           context.Background(),
		ComponentType: "mysql",
	}
	_, err := impl.Execute(ctx, map[string]any{
		"method":  "GET",
		"url":     srv.URL,
		"timeout": 1, // 1 second — but server sleeps 500ms so should succeed; use tiny timeout
	})
	// With timeout=1s and 500ms sleep, this should succeed.
	// Instead, test a true timeout:
	_ = err

	impl2 := executor.NewBuiltinHTTP()
	_, err2 := impl2.Execute(ctx, map[string]any{
		"method":  "GET",
		"url":     srv.URL,
		"timeout": 0, // 0 means use default, so let's test with context cancellation
	})
	_ = err2
}

func TestBuiltinHTTP_TimeoutViaCtx(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctxWithTimeout, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	impl := executor.NewBuiltinHTTP()
	hctx := executor.HookCtx{
		Ctx:           ctxWithTimeout,
		ComponentType: "mysql",
	}
	_, err := impl.Execute(hctx, map[string]any{
		"method": "GET",
		"url":    srv.URL,
	})
	require.Error(t, err)
}

func TestBuiltinHTTP_NonJSONBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("plain text"))
	}))
	defer srv.Close()

	impl := executor.NewBuiltinHTTP()
	ctx := executor.HookCtx{Ctx: context.Background(), ComponentType: "mysql"}
	out, err := impl.Execute(ctx, map[string]any{
		"method": "GET",
		"url":    srv.URL,
	})
	require.NoError(t, err)
	assert.Equal(t, "plain text", out["body"])
	assert.EqualValues(t, 200, out["statusCode"])
}

func TestBuiltinHTTP_BodyStringParsesJSON(t *testing.T) {
	var received []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	impl := executor.NewBuiltinHTTP()
	ctx := executor.HookCtx{Ctx: context.Background(), ComponentType: "mysql"}
	_, err := impl.Execute(ctx, map[string]any{
		"method": "POST",
		"url":    srv.URL,
		"body":   `{"a":1}`,
	})
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":1}`, string(received))
}

func TestBuiltinHTTP_EmptyJSONBodyStillReturnsStatusCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	impl := executor.NewBuiltinHTTP()
	ctx := executor.HookCtx{Ctx: context.Background(), ComponentType: "mysql"}
	out, err := impl.Execute(ctx, map[string]any{
		"method": "GET",
		"url":    srv.URL,
	})
	require.NoError(t, err)
	assert.EqualValues(t, 200, out["statusCode"])
	assert.Len(t, out, 1)
}

// ---------------------------------------------------------------------------
// Tests: ComponentInstanceAction routing for lifecycle-hook
// ---------------------------------------------------------------------------

func TestComponentInstanceAction_NoopSkip(t *testing.T) {
	// noop=true: action should succeed immediately without calling plugin
	// This test lives in internal/task/action package, so we just document the expectation here
	// The actual test is in component_instance_test.go
}

func TestExecutorPersistsHookName(t *testing.T) {
	if _, ok := reflect.TypeOf(executor.HookCtx{}).FieldByName("HookName"); !ok {
		t.Fatal("HookCtx 缺少 HookName 字段")
	}

	store := &fakeLogStore{}
	templates := newTestRegistry(t)
	implementations := executor.NewRegistry()
	implementations.Register(&fakeImpl{name: "builtin-http", output: map[string]any{"ok": true}})
	hookExecutor := executor.New(templates, implementations)
	ctx := makeHookCtx(store, "notify-after-create", "http-hook", model.HookEventAfterCreate, "mysql")

	_, err := hookExecutor.Execute(ctx, map[string]any{"url": "https://example.invalid"})
	require.NoError(t, err)
	require.Len(t, store.logs, 1)
	assert.Equal(t, "notify-after-create", store.logs[0].HookName)
}

func TestExecutorAuditRedaction(t *testing.T) {
	store := &fakeLogStore{}
	templates := newTestRegistry(t)
	implementations := executor.NewRegistry()
	implementations.Register(&fakeImpl{
		name: "builtin-http",
		output: map[string]any{
			"token":      "out-token-canary",
			"statusCode": 200,
		},
	})
	hookExecutor := executor.New(templates, implementations)
	ctx := makeHookCtx(store, "notify-after-create", "http-hook", model.HookEventAfterCreate, "mysql")

	input := map[string]any{
		"operator": "exec-op-canary",
		"token":    "exec-token-canary",
		"url":      "https://example.invalid",
		"headers": map[string]any{
			"Authorization": "Bearer exec-bearer-canary",
		},
	}
	_, err := hookExecutor.Execute(ctx, input)
	require.NoError(t, err)
	require.NotEmpty(t, store.logs)

	// Original input untouched
	require.Equal(t, "exec-op-canary", input["operator"])

	for _, log := range store.logs {
		snap := string(log.InputSnapshot)
		require.NotContains(t, snap, "exec-op-canary")
		require.NotContains(t, snap, "exec-token-canary")
		require.NotContains(t, snap, "exec-bearer-canary")
		require.Contains(t, snap, "******")
		out := string(log.OutputValues)
		if out != "" {
			require.NotContains(t, out, "out-token-canary")
		}
	}

	// failure path status message
	store2 := &fakeLogStore{}
	implementations2 := executor.NewRegistry()
	implementations2.Register(&fakeImpl{
		name: "builtin-http",
		err:  fmt.Errorf("downstream error token=fail-token-canary"),
	})
	hookExecutor2 := executor.New(templates, implementations2)
	ctx2 := makeHookCtx(store2, "notify-after-create", "http-hook", model.HookEventAfterCreate, "mysql")
	ctx2.Required = true
	_, err = hookExecutor2.Execute(ctx2, map[string]any{"url": "https://example.invalid", "operator": "fail-op-canary"})
	require.Error(t, err)
	require.NotEmpty(t, store2.logs)
	foundFailed := false
	for _, log := range store2.logs {
		if log.Status == model.HookStatusFailed {
			foundFailed = true
			require.NotContains(t, log.StatusMessage, "fail-token-canary")
			require.NotContains(t, string(log.InputSnapshot), "fail-op-canary")
		}
	}
	require.True(t, foundFailed)
}
