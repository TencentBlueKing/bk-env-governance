package executor_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/hook/executor"
	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bksops"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// newBKSopsMock 启动一个模拟标准运维 APIGW 的 httptest server。
// state 决定 get_task_status 返回的状态；createCalls 统计 create 次数。
func newBKSopsMock(t *testing.T, state string, createCalls *int32) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(path, "/create_task/"):
			if createCalls != nil {
				atomic.AddInt32(createCalls, 1)
			}
			_, _ = w.Write([]byte(`{"result":true,"data":{"task_id":10086,"task_url":"http://sops/task/10086"}}`))
		case strings.HasPrefix(path, "/start_task/"):
			_, _ = w.Write([]byte(`{"result":true}`))
		case strings.HasPrefix(path, "/get_task_status/"):
			_, _ = w.Write([]byte(`{"result":true,"data":{"state":"` + state + `"}}`))
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestBuiltinBKSops_NameAndComponentType(t *testing.T) {
	impl := executor.NewBuiltinBKSops(nil)
	assert.Equal(t, "builtin-bksops", impl.Name())
	assert.Equal(t, "", impl.ComponentType())
}

func TestBuiltinBKSops_Execute_Success(t *testing.T) {
	var createCalls int32
	srv := newBKSopsMock(t, "FINISHED", &createCalls)

	client := bksops.NewClient(&bksops.Config{APIURL: srv.URL, AppCode: "app", AppSecret: "secret"}, nil)
	impl := executor.NewBuiltinBKSops(client)

	// operator 取宿主任务的部署发起人（HookCtx.Operator），不再依赖任何配置默认用户
	out, err := impl.Execute(
		executor.HookCtx{Ctx: context.Background(), ComponentName: "cluster", HookEvent: "afterCreate", Operator: "alice"},
		map[string]any{
			"bk_biz_id":   "100",
			"template_id": "200",
			"constants":   map[string]any{"key1": "v1"},
		},
	)
	require.NoError(t, err)
	assert.Equal(t, "10086", out["task_id"])
	assert.Equal(t, "http://sops/task/10086", out["task_url"])
	assert.Equal(t, "FINISHED", out["state"])
	assert.Equal(t, int32(1), atomic.LoadInt32(&createCalls))
}

func TestBuiltinBKSops_Execute_ConstantsFromRows(t *testing.T) {
	srv := newBKSopsMock(t, "FINISHED", nil)
	client := bksops.NewClient(&bksops.Config{APIURL: srv.URL, AppCode: "app", AppSecret: "secret"}, nil)
	impl := executor.NewBuiltinBKSops(client)

	// constants 以 bfArray 行对象形态传入
	out, err := impl.Execute(
		executor.HookCtx{Ctx: context.Background(), Operator: "alice"},
		map[string]any{
			"bk_biz_id":   "100",
			"template_id": "200",
			"constants": []any{
				map[string]any{"key": "k1", "value": "v1"},
				map[string]any{"key": "k2", "value": "v2"},
			},
		},
	)
	require.NoError(t, err)
	assert.Equal(t, "FINISHED", out["state"])
}

func TestBuiltinBKSops_Execute_TaskFailed(t *testing.T) {
	srv := newBKSopsMock(t, "FAILED", nil)
	client := bksops.NewClient(&bksops.Config{APIURL: srv.URL, AppCode: "app", AppSecret: "secret"}, nil)
	impl := executor.NewBuiltinBKSops(client)

	out, err := impl.Execute(
		executor.HookCtx{Ctx: context.Background(), Operator: "alice"},
		map[string]any{"bk_biz_id": "100", "template_id": "200"},
	)
	require.Error(t, err)
	assert.Nil(t, out)
	assert.Contains(t, err.Error(), "FAILED")
}

func TestBuiltinBKSops_Execute_InputOperatorOverridesContext(t *testing.T) {
	var gotOperator string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		gotOperator = extractBKSopsOperator(r)
		switch {
		case strings.HasPrefix(r.URL.Path, "/create_task/"):
			_, _ = w.Write([]byte(`{"result":true,"data":{"task_id":1,"task_url":"u"}}`))
		case strings.HasPrefix(r.URL.Path, "/start_task/"):
			_, _ = w.Write([]byte(`{"result":true}`))
		case strings.HasPrefix(r.URL.Path, "/get_task_status/"):
			_, _ = w.Write([]byte(`{"result":true,"data":{"state":"FINISHED"}}`))
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client := bksops.NewClient(&bksops.Config{APIURL: srv.URL, AppCode: "app", AppSecret: "secret"}, nil)
	impl := executor.NewBuiltinBKSops(client)

	_, err := impl.Execute(
		executor.HookCtx{Ctx: context.Background(), Operator: "alice"},
		map[string]any{"bk_biz_id": "100", "template_id": "200", "operator": "bob"},
	)
	require.NoError(t, err)
	assert.Equal(t, "bob", gotOperator)
}

func TestBuiltinBKSops_Execute_MissingOperator(t *testing.T) {
	client := bksops.NewClient(&bksops.Config{APIURL: "http://example.com", AppCode: "app", AppSecret: "secret"}, nil)
	impl := executor.NewBuiltinBKSops(client)

	// 上下文与 input 均无 operator：不再回退默认用户，直接报错
	_, err := impl.Execute(
		executor.HookCtx{Ctx: context.Background()},
		map[string]any{"bk_biz_id": "100", "template_id": "200"},
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "operator is required")
}

// extractBKSopsOperator 从 X-Bkapi-Authorization 头解析 bk_username。
func extractBKSopsOperator(r *http.Request) string {
	var auth struct {
		BkUsername string `json:"bk_username"`
	}
	_ = json.Unmarshal([]byte(r.Header.Get("X-Bkapi-Authorization")), &auth)
	return auth.BkUsername
}

func TestBuiltinBKSops_Execute_MissingRequired(t *testing.T) {
	impl := executor.NewBuiltinBKSops(bksops.NewClient(&bksops.Config{APIURL: "http://example.com"}, nil))

	_, err := impl.Execute(executor.HookCtx{Ctx: context.Background()}, map[string]any{"template_id": "200"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bk_biz_id")

	_, err = impl.Execute(executor.HookCtx{Ctx: context.Background()}, map[string]any{"bk_biz_id": "100"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "template_id")
}

func TestBuiltinBKSops_Execute_NoClient(t *testing.T) {
	impl := executor.NewBuiltinBKSops(nil)
	_, err := impl.Execute(executor.HookCtx{Ctx: context.Background()}, map[string]any{"bk_biz_id": "1", "template_id": "2"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "client not configured")
}

// ---------------------------------------------------------------------------
// 续跑：重入时接回上一次已创建的 SOPS 任务，而不是再开一单
// ---------------------------------------------------------------------------

// bksopsCallLog 记录桩服务收到的各类调用，用于断言是否重复建单。
type bksopsCallLog struct {
	create int32
	start  int32
	status int32
}

// newBKSopsResumeMock 启动一个按调用次序返回状态的桩服务：states 依次消费，
// 用尽后固定返回最后一个状态。这样续跑查询与首次轮询可以看到不同状态，
// 无需等待真实轮询间隔。
func newBKSopsResumeMock(t *testing.T, states []string, calls *bksopsCallLog) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/create_task/"):
			atomic.AddInt32(&calls.create, 1)
			_, _ = w.Write([]byte(`{"result":true,"data":{"task_id":20001,"task_url":"http://sops/task/20001"}}`))
		case strings.HasPrefix(r.URL.Path, "/start_task/"):
			atomic.AddInt32(&calls.start, 1)
			_, _ = w.Write([]byte(`{"result":true}`))
		case strings.HasPrefix(r.URL.Path, "/get_task_status/"):
			idx := int(atomic.AddInt32(&calls.status, 1)) - 1
			if idx >= len(states) {
				idx = len(states) - 1
			}
			_, _ = w.Write([]byte(`{"result":true,"data":{"state":"` + states[idx] + `"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runResumeHook(t *testing.T, srvURL string, previous map[string]any) (map[string]any, error) {
	t.Helper()
	client := bksops.NewClient(&bksops.Config{APIURL: srvURL, AppCode: "app", AppSecret: "secret"}, nil)
	return executor.NewBuiltinBKSops(client).Execute(
		executor.HookCtx{Ctx: context.Background(), Operator: "alice", PreviousOutput: previous},
		map[string]any{"bk_biz_id": "132", "template_id": "77131"},
	)
}

func TestBuiltinBKSops_Resume_RunningTaskIsNotRecreated(t *testing.T) {
	calls := &bksopsCallLog{}
	// 续跑查询看到 RUNNING，首次轮询时任务已完成。
	srv := newBKSopsResumeMock(t, []string{"RUNNING", "FINISHED"}, calls)

	out, err := runResumeHook(t, srv.URL, map[string]any{
		"task_id": "154192222", "task_url": "http://sops/task/154192222",
	})

	require.NoError(t, err)
	assert.Equal(t, "154192222", out["task_id"], "应接回原单")
	assert.Equal(t, "http://sops/task/154192222", out["task_url"])
	assert.Equal(t, "FINISHED", out["state"])
	assert.Equal(t, int32(0), atomic.LoadInt32(&calls.create), "运行中的任务不得重复建单")
	assert.Equal(t, int32(0), atomic.LoadInt32(&calls.start), "运行中的任务不得重复启动")
}

func TestBuiltinBKSops_Resume_FinishedTaskSucceedsWithoutCreating(t *testing.T) {
	calls := &bksopsCallLog{}
	srv := newBKSopsResumeMock(t, []string{"FINISHED"}, calls)

	out, err := runResumeHook(t, srv.URL, map[string]any{"task_id": "154192222"})

	require.NoError(t, err)
	assert.Equal(t, "154192222", out["task_id"])
	assert.Equal(t, "FINISHED", out["state"])
	assert.Equal(t, int32(0), atomic.LoadInt32(&calls.create), "已完成的任务应直接判成功")
	assert.Equal(t, int32(0), atomic.LoadInt32(&calls.start))
}

func TestBuiltinBKSops_Resume_CreatedTaskIsStarted(t *testing.T) {
	calls := &bksopsCallLog{}
	// 上次 CreateTask 成功但 StartTask 没打出去，任务停在 CREATED。
	srv := newBKSopsResumeMock(t, []string{"CREATED", "FINISHED"}, calls)

	out, err := runResumeHook(t, srv.URL, map[string]any{"task_id": "154192222"})

	require.NoError(t, err)
	assert.Equal(t, "154192222", out["task_id"])
	assert.Equal(t, int32(0), atomic.LoadInt32(&calls.create))
	assert.Equal(t, int32(1), atomic.LoadInt32(&calls.start), "CREATED 状态需补一次 StartTask")
}

func TestBuiltinBKSops_Resume_TerminalFailureOpensNewTask(t *testing.T) {
	for _, state := range []string{"FAILED", "REVOKED"} {
		t.Run(state, func(t *testing.T) {
			calls := &bksopsCallLog{}
			srv := newBKSopsResumeMock(t, []string{state, "FINISHED"}, calls)

			out, err := runResumeHook(t, srv.URL, map[string]any{"task_id": "154192222"})

			require.NoError(t, err)
			assert.Equal(t, "20001", out["task_id"], "终态失败后应新开一单")
			assert.Equal(t, int32(1), atomic.LoadInt32(&calls.create))
			assert.Equal(t, int32(1), atomic.LoadInt32(&calls.start))
		})
	}
}

func TestBuiltinBKSops_Resume_StatusQueryErrorDoesNotDoubleCreate(t *testing.T) {
	var createCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/create_task/") {
			atomic.AddInt32(&createCalls, 1)
		}
		// 查询上一单时网关故障：不能退化成重新建单。
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"result":false,"message":"gateway error"}`))
	}))
	t.Cleanup(srv.Close)

	_, err := runResumeHook(t, srv.URL, map[string]any{"task_id": "154192222"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "query previous task 154192222")
	assert.Equal(t, int32(0), atomic.LoadInt32(&createCalls), "查询失败必须直接失败，不得重开一单")
}

func TestBuiltinBKSops_Execute_RecordsTaskIDBeforePolling(t *testing.T) {
	var recorded []map[string]any
	srv := newBKSopsMock(t, "FINISHED", nil)
	client := bksops.NewClient(&bksops.Config{APIURL: srv.URL, AppCode: "app", AppSecret: "secret"}, nil)

	_, err := executor.NewBuiltinBKSops(client).Execute(
		executor.HookCtx{
			Ctx:      context.Background(),
			Operator: "alice",
			RecordOutput: func(out map[string]any) {
				recorded = append(recorded, out)
			},
		},
		map[string]any{"bk_biz_id": "132", "template_id": "77131"},
	)

	require.NoError(t, err)
	require.Len(t, recorded, 1, "建单成功后应立刻落盘任务号")
	assert.Equal(t, "10086", recorded[0]["task_id"])
	assert.Equal(t, "http://sops/task/10086", recorded[0]["task_url"])
}

func TestBuiltinBKSops_Resume_RepeatedTimeoutPreservesTaskID(t *testing.T) {
	var createCalls int32
	srv := newBKSopsMock(t, "RUNNING", &createCalls)
	client := bksops.NewClient(&bksops.Config{APIURL: srv.URL, AppCode: "app", AppSecret: "secret"}, nil)
	impls := executor.NewRegistry()
	impls.Register(executor.NewBuiltinBKSops(client))
	templates := hooktemplate.NewRegistry()
	require.NoError(t, templates.Register(hooktemplate.BuiltinBKSopsTemplate()))
	hookExecutor := executor.New(templates, impls)
	store := &fakeLogStore{}
	input := map[string]any{"bk_biz_id": "132", "template_id": "77131", "timeout": 1}

	for attempt := 1; attempt <= 3; attempt++ {
		ctx := makeHookCtx(store, "hk-repeat-timeout", "bksops-hook", model.HookEventAfterCreate, "mysql")
		ctx.Operator = "alice"
		startedAt := time.Now()
		_, err := hookExecutor.Execute(ctx, input)
		require.Error(t, err)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Less(t, time.Since(startedAt), 3*time.Second)
	}

	assert.Equal(t, int32(1), atomic.LoadInt32(&createCalls), "连续续跑超时不得丢失 task_id 后重新建单")
}
