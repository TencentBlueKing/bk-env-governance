package job

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

type recorded struct {
	method string
	path   string
	query  map[string]string
	body   map[string]any
	auth   map[string]string
	bodies []map[string]any
}

// newTestServer v4 接口按 v4 信封 {"data": ...} 响应，v3 接口按 {"code": 0, "result": true, "data": ...} 响应。
func newTestServer(t *testing.T, data any) (*httptest.Server, *recorded) {
	t.Helper()
	return newTestServerFunc(t, func(map[string]any) any { return data })
}

func newTestServerFunc(t *testing.T, data func(body map[string]any) any) (*httptest.Server, *recorded) {
	t.Helper()
	rec := &recorded{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.method, rec.path = r.Method, r.URL.Path
		rec.query = map[string]string{}
		for k := range r.URL.Query() {
			rec.query[k] = r.URL.Query().Get(k)
		}
		raw, _ := io.ReadAll(r.Body)
		rec.body = nil
		if len(raw) > 0 {
			require.NoError(t, json.Unmarshal(raw, &rec.body))
			rec.bodies = append(rec.bodies, rec.body)
		}
		_ = json.Unmarshal([]byte(r.Header.Get("X-Bkapi-Authorization")), &rec.auth)
		w.Header().Set("Content-Type", "application/json")
		envelope := map[string]any{"code": 0, "result": true, "data": data(rec.body)}
		if strings.HasPrefix(r.URL.Path, "/api/v4/") {
			envelope = map[string]any{"data": data(rec.body)}
		}
		_ = json.NewEncoder(w).Encode(envelope)
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

func newTestClient(t *testing.T, url string, logger *zap.Logger) Client {
	t.Helper()
	c, err := NewFromConfig(config.BkAPIGWConfig{URLTmpl: url, AppCode: "app", AppSecret: "secret"}, logger)
	require.NoError(t, err)
	return c
}

var bg = context.Background()

func decode64(t *testing.T, v any) string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(v.(string))
	require.NoError(t, err)
	return string(raw)
}

var mixedHosts = []Host{{HostID: 11, IP: "10.0.0.1"}, {CloudID: 2, IP: "10.0.0.2"}}

func TestFastExecuteScript(t *testing.T) {
	srv, rec := newTestServer(t, map[string]any{
		"job_instance_id": 101, "job_instance_name": "bkenv-wf-push_config", "step_instance_id": 202,
	})
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	inst, err := c.FastExecuteScript(bg, &ScriptRequest{
		BizID: 100148, TaskName: "bkenv-wf-push_config", Script: "echo 'hi'\n", Timeout: 660,
		Account: "root", Hosts: mixedHosts,
	})
	require.NoError(t, err)
	assert.Equal(t, &JobInstance{JobInstanceID: 101, Name: "bkenv-wf-push_config", StepInstanceID: 202}, inst)

	assert.Equal(t, http.MethodPost, rec.method)
	assert.Equal(t, "/api/v4/fast_execute_script", rec.path)
	assert.Equal(t, "alice", rec.auth["bk_username"])
	assert.Equal(t, "biz", rec.body["bk_scope_type"])
	assert.Equal(t, "100148", rec.body["bk_scope_id"])
	assert.Equal(t, "bkenv-wf-push_config", rec.body["task_name"])
	assert.Equal(t, "echo 'hi'\n", decode64(t, rec.body["script_content"]))
	assert.EqualValues(t, 1, rec.body["script_language"])
	assert.EqualValues(t, 660, rec.body["timeout"])
	assert.Equal(t, "root", rec.body["account_alias"])
	assert.Nil(t, rec.body["target_server"])
	assert.Equal(t, map[string]any{"host_list": []any{
		map[string]any{"bk_host_id": float64(11)},
		map[string]any{"bk_cloud_id": float64(2), "ip": "10.0.0.2"},
	}}, rec.body["execute_target"])
}

func TestFastTransferFile(t *testing.T) {
	srv, rec := newTestServer(t, map[string]any{"job_instance_id": 1, "step_instance_id": 2})
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	_, err := c.FastTransferFile(bg, &TransferRequest{
		BizID: 1, TaskName: "t-transfer", Timeout: 1500, Account: "root", TargetPath: "/data/.bkenv-tmp/wf/",
		Source: FileSource{FileSourceCode: "game-bkrepo", Path: "/game/1.0.0/svr.tgz"},
		Hosts:  []Host{{HostID: 11}},
	})
	require.NoError(t, err)
	assert.Equal(t, "/api/v3/fast_transfer_file/", rec.path)
	assert.Equal(t, "/data/.bkenv-tmp/wf/", rec.body["file_target_path"])
	assert.EqualValues(t, 1500, rec.body["timeout"])
	assert.Equal(t, []any{map[string]any{
		"file_list": []any{"/game/1.0.0/svr.tgz"}, "file_type": float64(3), "file_source_code": "game-bkrepo",
	}}, rec.body["file_source_list"])

	_, err = c.FastTransferFile(bg, &TransferRequest{
		BizID: 1, TaskName: "t", Timeout: 1500, Account: "root", TargetPath: "/data/",
		Source: FileSource{Server: &Host{CloudID: 0, IP: "10.1.1.1"}, Account: "root", Path: "/pkg/svr.tgz"},
		Hosts:  []Host{{HostID: 11}},
	})
	require.NoError(t, err)
	assert.Equal(t, []any{map[string]any{
		"file_list": []any{"/pkg/svr.tgz"}, "file_type": float64(1),
		"account": map[string]any{"alias": "root"},
		"server":  map[string]any{"ip_list": []any{map[string]any{"bk_cloud_id": float64(0), "ip": "10.1.1.1"}}},
	}}, rec.body["file_source_list"])
}

func TestPushConfigFile(t *testing.T) {
	srv, rec := newTestServer(t, map[string]any{"job_instance_id": 1, "step_instance_id": 2})
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	_, err := c.PushConfigFile(bg, &PushConfigRequest{
		BizID: 1, TaskName: "t-push", Account: "root", TargetPath: "/etc/game/",
		Files: []ConfigFile{{Name: "a.conf.bkenv.tmp", Content: []byte("password=x")}},
		Hosts: []Host{{HostID: 11}},
	})
	require.NoError(t, err)
	assert.Equal(t, "/api/v3/push_config_file/", rec.path)
	assert.Equal(t, "/etc/game/", rec.body["file_target_path"])
	files := rec.body["file_list"].([]any)
	require.Len(t, files, 1)
	file := files[0].(map[string]any)
	assert.Equal(t, "a.conf.bkenv.tmp", file["file_name"])
	assert.Equal(t, "password=x", decode64(t, file["content"]))
}

func executeObject(hostID, cloudID int64, ip string) map[string]any {
	return map[string]any{
		"type": 1, "resource_id": strconv.FormatInt(hostID, 10),
		"host": map[string]any{"bk_host_id": hostID, "bk_cloud_id": cloudID, "ip": ip},
	}
}

func TestGetJobInstanceStatus(t *testing.T) {
	srv, rec := newTestServer(t, map[string]any{
		"finished":     true,
		"job_instance": map[string]any{"status": 4},
		"step_instance_list": []any{map[string]any{
			"step_instance_id": 2, "status": 4,
			"step_execute_object_result_list": []any{
				map[string]any{"execute_object": executeObject(11, 0, "10.0.0.1"), "status": 9, "exit_code": 0},
				map[string]any{"execute_object": executeObject(12, 0, "10.0.0.2"), "status": 11, "exit_code": 3},
			},
		}},
	})
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	status, err := c.GetJobInstanceStatus(bg, 100148, 101)
	require.NoError(t, err)
	assert.Equal(t, http.MethodGet, rec.method)
	assert.Equal(t, "/api/v4/get_job_instance_status", rec.path)
	assert.Equal(t, map[string]string{
		"bk_scope_type": "biz", "bk_scope_id": "100148", "job_instance_id": "101",
		"return_execute_object_result": "true",
	}, rec.query)
	assert.True(t, status.Finished)
	assert.False(t, status.Succeeded())
	require.Len(t, status.Steps, 1)
	assert.Equal(t, []HostResult{
		{HostID: 11, IP: "10.0.0.1", Status: 9},
		{HostID: 12, IP: "10.0.0.2", Status: 11, ExitCode: 3},
	}, status.Steps[0].Hosts)
	assert.True(t, status.Steps[0].Hosts[0].Succeeded())
}

// scriptLogsByTarget 按请求体中的 host_id_list / ip_list 回放脚本日志（host_id_list 优先，与 JOB v4 一致）。
func scriptLogsByTarget(body map[string]any) any {
	var logs []any
	if ids, ok := body["host_id_list"].([]any); ok {
		for _, id := range ids {
			hostID := int64(id.(float64))
			logs = append(logs, map[string]any{
				"execute_object": executeObject(hostID, 0, ""), "log_content": "id-" + strconv.FormatInt(hostID, 10),
			})
		}
	} else if ips, ok := body["ip_list"].([]any); ok {
		for _, raw := range ips {
			ip := raw.(map[string]any)["ip"].(string)
			logs = append(logs, map[string]any{
				"execute_object": map[string]any{"type": 1, "host": map[string]any{"bk_cloud_id": 0, "ip": ip}},
				"log_content":    "ip-" + ip,
			})
		}
	}
	return map[string]any{"log_type": 1, "script_step_execute_object_logs": logs}
}

func TestBatchGetExecuteObjectLog(t *testing.T) {
	srv, rec := newTestServerFunc(t, scriptLogsByTarget)
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	logs, err := c.BatchGetExecuteObjectLog(bg, 1, 101, 202, []Host{{HostID: 12, IP: "10.0.0.2"}})
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, rec.method)
	assert.Equal(t, "/api/v4/batch_get_job_instance_execute_object_log", rec.path)
	assert.Equal(t, "biz", rec.body["bk_scope_type"])
	assert.Equal(t, "1", rec.body["bk_scope_id"])
	assert.EqualValues(t, 101, rec.body["job_instance_id"])
	assert.EqualValues(t, 202, rec.body["step_instance_id"])
	assert.Equal(t, []any{float64(12)}, rec.body["host_id_list"])
	assert.Equal(t, []HostLog{{HostID: 12, Content: "id-12"}}, logs)
}

func TestBatchGetExecuteObjectLog_MixedAddressing(t *testing.T) {
	// host_id_list 存在时 JOB v4 忽略 ip_list：按主机 ID 与按 IP 寻址的主机须分开查询
	srv, rec := newTestServerFunc(t, scriptLogsByTarget)
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	logs, err := c.BatchGetExecuteObjectLog(bg, 1, 101, 202, mixedHosts)
	require.NoError(t, err)
	require.Len(t, rec.bodies, 2)
	assert.Equal(t, []any{float64(11)}, rec.bodies[0]["host_id_list"])
	assert.Nil(t, rec.bodies[0]["ip_list"])
	assert.Nil(t, rec.bodies[1]["host_id_list"])
	assert.Equal(t, []any{map[string]any{"bk_cloud_id": float64(2), "ip": "10.0.0.2"}}, rec.bodies[1]["ip_list"])
	assert.Equal(t, []HostLog{{HostID: 11, Content: "id-11"}, {IP: "10.0.0.2", Content: "ip-10.0.0.2"}}, logs)
}

func TestBatchGetExecuteObjectLog_Chunked(t *testing.T) {
	// 单次最多 50 个执行对象
	srv, rec := newTestServerFunc(t, scriptLogsByTarget)
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")
	hosts := make([]Host, 0, 120)
	for i := int64(1); i <= 120; i++ {
		hosts = append(hosts, Host{HostID: i})
	}

	logs, err := c.BatchGetExecuteObjectLog(bg, 1, 101, 202, hosts)
	require.NoError(t, err)
	require.Len(t, rec.bodies, 3)
	assert.Len(t, rec.bodies[0]["host_id_list"], 50)
	assert.Len(t, rec.bodies[1]["host_id_list"], 50)
	assert.Len(t, rec.bodies[2]["host_id_list"], 20)
	assert.Len(t, logs, 120)
}

func TestGetJobInstanceList(t *testing.T) {
	srv, rec := newTestServer(t, map[string]any{
		"job_instance_list": []any{
			// 真实 v4 响应以 job_instance_id 标识作业实例（2026-11 实测 jobv3-cloud prod）
			map[string]any{"job_instance_id": 102, "name": "bkenv-wf-push_config-mv", "status": 3, "create_time": 1700000000001},
			map[string]any{"job_instance_id": 101, "name": "bkenv-wf-push_config", "task_status": 2, "create_time": 1700000000000},
		},
	})
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	list, err := c.GetJobInstanceList(bg, &ListRequest{
		BizID: 1, Name: "bkenv-wf-push_config", StartTime: 1000, EndTime: 2000,
	})
	require.NoError(t, err)
	assert.Equal(t, http.MethodGet, rec.method)
	assert.Equal(t, "/api/v4/get_job_instance_list", rec.path)
	assert.Equal(t, map[string]string{
		"bk_scope_type": "biz", "bk_scope_id": "1", "name": "bkenv-wf-push_config",
		"create_time_start": "1000", "create_time_end": "2000", "offset": "0", "length": "100",
	}, rec.query)
	assert.Equal(t, []JobInstance{
		{JobInstanceID: 102, Name: "bkenv-wf-push_config-mv", Status: 3, CreateTime: 1700000000001},
		{JobInstanceID: 101, Name: "bkenv-wf-push_config", Status: 2, CreateTime: 1700000000000},
	}, list, "name 为模糊匹配，原样返回由调用方按全名过滤；status 缺失时取 task_status")
}

func TestClient_V4ErrorResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"NO_PERMISSION","message":"用户(alice)权限不足"}}`))
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	_, err := c.FastExecuteScript(bg, &ScriptRequest{BizID: 1, Hosts: []Host{{HostID: 1}}})
	require.ErrorIs(t, err, gateway.ErrPermissionDenied)
	assert.Contains(t, err.Error(), "权限不足")
	_, err = c.GetJobInstanceStatus(bg, 1, 101)
	require.ErrorIs(t, err, gateway.ErrPermissionDenied)
}

func TestClient_Errors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"code":1240002,"result":false,"message":"no permission"}`))
	}))
	defer srv.Close()
	c := newTestClient(t, srv.URL, nil).WithOperator("alice")

	_, err := c.PushConfigFile(bg, &PushConfigRequest{BizID: 1, Hosts: []Host{{HostID: 1}}})
	var apiErr *gateway.APIError
	require.True(t, errors.As(err, &apiErr), "v3 业务 code 非 0：%v", err)
	assert.Equal(t, 1240002, apiErr.Code)

	_, err = newTestClient(t, srv.URL, nil).FastExecuteScript(bg, &ScriptRequest{BizID: 1, Hosts: []Host{{HostID: 1}}})
	require.Error(t, err, "缺操作人")

	_, err = c.FastExecuteScript(bg, &ScriptRequest{BizID: 1})
	require.Error(t, err, "无目标主机")
}

func TestClient_RequestBodyNotLogged(t *testing.T) {
	srv, _ := newTestServer(t, map[string]any{"job_instance_id": 1, "step_instance_id": 2})
	core, logs := observer.New(zap.DebugLevel)
	c := newTestClient(t, srv.URL, zap.New(core)).WithOperator("alice")

	_, err := c.PushConfigFile(bg, &PushConfigRequest{
		BizID: 1, TaskName: "t-push", Account: "root", TargetPath: "/etc/",
		Files: []ConfigFile{{Name: "a.conf", Content: []byte("password=s3cret")}},
		Hosts: []Host{{HostID: 11}},
	})
	require.NoError(t, err)
	secret := base64.StdEncoding.EncodeToString([]byte("password=s3cret"))
	require.NotEmpty(t, logs.All(), "保留调用摘要日志")
	for _, entry := range logs.All() {
		for _, v := range entry.ContextMap() {
			s, _ := v.(string)
			assert.NotContains(t, s, secret)
			assert.NotContains(t, s, "s3cret")
		}
	}
}

func TestHostStatusText(t *testing.T) {
	assert.Equal(t, "Agent 异常", HostStatusText(1))
	assert.Equal(t, "脚本执行超时", HostStatusText(HostStatusScriptTimeout))
	assert.Equal(t, "未知状态", HostStatusText(9999))
}

func TestHostResult_TimedOut(t *testing.T) {
	for _, s := range []int{HostStatusTaskTimeout, HostStatusScriptTimeout, HostStatusFileTimeout} {
		assert.True(t, HostResult{Status: s}.TimedOut(), s)
	}
	assert.False(t, HostResult{Status: 11}.TimedOut())
}
