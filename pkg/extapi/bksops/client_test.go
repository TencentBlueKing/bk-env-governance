package bksops

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const testPassword = "sandbox-password-do-not-log"

func newLoggedClient(t *testing.T, endpoint string) (*client, *observer.ObservedLogs) {
	t.Helper()
	core, logs := observer.New(zap.InfoLevel)
	c := NewClient(&Config{APIURL: endpoint, AppCode: "app", AppSecret: "app-secret"}, zap.New(core)).(*client)
	c.createTask = newTestThrottle()
	return c, logs
}

func assertSafeLogs(t *testing.T, logs *observer.ObservedLogs) {
	t.Helper()
	for _, entry := range logs.All() {
		assert.NotContains(t, entry.Message, testPassword)
		assert.NotContains(t, fmt.Sprint(entry.ContextMap()), testPassword)
		assert.NotContains(t, fmt.Sprint(entry.ContextMap()), "app-secret")
	}
}

func TestClient_Scope_ProjectAndDefaults(t *testing.T) {
	// 场景：项目与默认业务作用域贯穿任务创建、启动、状态及模板查询。
	for _, scope := range []string{"", "project"} {
		t.Run("scope="+scope, func(t *testing.T) {
			wantScope := scope
			if wantScope == "" {
				wantScope = "cmdb_biz"
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch {
				case strings.HasPrefix(r.URL.Path, "/create_task/"):
					assert.Equal(t, "/create_task/7/42/", r.URL.Path)
					var body map[string]any
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					if scope == "" {
						assert.NotContains(t, body, "scope", "创建请求空 scope 应保持省略")
					} else {
						assert.Equal(t, scope, body["scope"])
					}
					assert.Equal(t, "business", body["template_source"])
					assert.Equal(t, "common", body["flow_type"])
					_, _ = io.WriteString(w, `{"result":true,"data":{"task_id":9}}`)
				case strings.HasPrefix(r.URL.Path, "/start_task/"):
					var body StartTaskRequest
					assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
					assert.Equal(t, wantScope, body.Scope)
					_, _ = io.WriteString(w, `{"result":true}`)
				case strings.HasPrefix(r.URL.Path, "/get_task_status/"):
					assert.Equal(t, wantScope, r.URL.Query().Get("scope"))
					_, _ = io.WriteString(w, `{"result":true,"data":{"state":"CREATED"}}`)
				default:
					assert.Equal(t, wantScope, r.URL.Query().Get("scope"))
					assert.Equal(t, "business", r.URL.Query().Get("template_source"))
					if strings.HasPrefix(r.URL.Path, "/get_template_info/") {
						_, _ = io.WriteString(w, `{"result":true,"data":{"pipeline_tree":{"constants":{}}}}`)
					} else {
						_, _ = io.WriteString(w, `{"result":true,"data":[]}`)
					}
				}
			}))
			defer server.Close()
			c := newTestClient(t, server.URL)
			ctx := context.Background()
			var createReq CreateTaskRequest
			require.NoError(t, json.Unmarshal([]byte(fmt.Sprintf(`{"scope":%q}`, scope)), &createReq))
			_, err := c.CreateTask(ctx, &CreateTaskPathParas{TemplateID: "7", BkBizID: "42", Operator: "alice"}, &createReq)
			require.NoError(t, err)
			path := &TaskPathParas{TaskID: "9", BkBizID: "42", Operator: "alice"}
			_, err = c.StartTask(ctx, path, &StartTaskRequest{Scope: scope})
			require.NoError(t, err)
			_, err = c.GetTaskStatus(ctx, path, &StartTaskRequest{Scope: scope})
			require.NoError(t, err)
			_, err = c.GetBusinessTemplateInfo(ctx,
				&TemplateDetailPathPara{TemplateID: "7", BkBizID: "42", Operator: "alice"},
				&TemplateRequest{Scope: Scope(scope)})
			require.NoError(t, err)
			_, err = c.GetBusinessTemplateList(ctx, &TemplateListPathPara{BkBizID: "42", Operator: "alice"},
				&TemplateRequest{Scope: Scope(scope)})
			require.NoError(t, err)
		})
	}
}

func TestClient_CreateTask_ConstantsReachServerWithoutLogging(t *testing.T) {
	// 场景：敏感参数真实传输，请求体不进日志。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body CreateTaskRequest
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, testPassword, body.Constants["${password}"])
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"result":true,"data":{"task_id":9}}`)
	}))
	defer server.Close()
	c, logs := newLoggedClient(t, server.URL)
	resp, err := c.CreateTask(context.Background(),
		&CreateTaskPathParas{BkBizID: "42", TemplateID: "7", Operator: "alice"},
		&CreateTaskRequest{Constants: map[string]string{"${password}": testPassword}})
	require.NoError(t, err)
	assert.Equal(t, 9, resp.Data.TaskID)
	assertSafeLogs(t, logs)
	assert.Equal(t, "[REDACTED]", logs.FilterMessage("http request").All()[0].ContextMap()["request_body"])
}

func TestClient_TemplateInfo_CommonProjectPreservesVariables(t *testing.T) {
	// 场景：公共模板来源与项目作用域应保留，并且详情仍只返回自定义常量。
	assert.Equal(t, "bk-sops", APIName)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "common", r.URL.Query().Get("template_source"))
		assert.Equal(t, "project", r.URL.Query().Get("scope"))
		_, _ = io.WriteString(w, `{"result":true,"data":{"pipeline_tree":{"constants":{
			"custom":{"key":"custom","source_type":"custom"},
			"component":{"key":"component","source_type":"component_inputs"}}}}}`)
	}))
	defer server.Close()
	constants, err := newTestClient(t, server.URL).GetBusinessTemplateInfo(context.Background(),
		&TemplateDetailPathPara{TemplateID: "7", BkBizID: "42", Operator: "alice"},
		&TemplateRequest{TemplateSource: "common", Scope: ProjectBizScope})
	require.NoError(t, err)
	require.Len(t, constants, 1)
	assert.Equal(t, "custom", constants[0].Key)
}

func TestClient_OperateNode_RetriesFailedNodeWithScopeAndPathOrder(t *testing.T) {
	// 场景：operate_node 路径顺序为 /{bk_biz_id}/{task_id}/（与 start_task 相反），空 inputs 不下发以免清空节点原参数。
	for _, scope := range []string{"", "project"} {
		t.Run("scope="+scope, func(t *testing.T) {
			wantScope := scope
			if wantScope == "" {
				wantScope = "cmdb_biz"
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, "/operate_node/5001454/165055634/", r.URL.Path)
				assert.Equal(t, wantScope, r.URL.Query().Get("scope"))
				var body map[string]any
				assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
				assert.Equal(t, wantScope, body["scope"])
				assert.Equal(t, "n140ca4ce09e364eac58db30a10d59e5", body["node_id"])
				assert.Equal(t, "retry", body["action"])
				assert.NotContains(t, body, "inputs", "不修改参数重试时不能传空对象覆盖原输入")
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"result":true,"data":"success","code":0}`)
			}))
			defer server.Close()

			c := newTestClient(t, server.URL)
			resp, err := c.OperateNode(context.Background(),
				&TaskPathParas{BkBizID: "5001454", TaskID: "165055634", Operator: "alice"},
				&OperateNodeRequest{
					Scope:  scope,
					NodeID: "n140ca4ce09e364eac58db30a10d59e5",
					Action: NodeActionRetry,
				})
			require.NoError(t, err)
			assert.True(t, resp.Result)
		})
	}
}

func TestClient_OperateNode_ResultFalseReturnsError(t *testing.T) {
	// 场景：标准运维返回 result=false 时透出服务端错误信息。
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"result":false,"message":"node is not failed"}`)
	}))
	defer server.Close()

	_, err := newTestClient(t, server.URL).OperateNode(context.Background(),
		&TaskPathParas{BkBizID: "5001454", TaskID: "165055634", Operator: "alice"},
		&OperateNodeRequest{Scope: "project", NodeID: "n1", Action: NodeActionRetry})
	require.ErrorContains(t, err, "node is not failed")
}

func TestStatusData_FailedNodes_ExtractsLeafFailedNodes(t *testing.T) {
	// 场景：从 get_task_status 响应树中提取叶子失败节点（含子流程下钻、CREATED 整型 skip 兼容、稳定排序）。
	var created TaskStatusResponse
	require.NoError(t, json.Unmarshal([]byte(`{"result":true,"data":{"state":"CREATED","retry":0,"skip":0,"children":{}}}`), &created))
	assert.Empty(t, created.Data.FailedNodes())

	raw := `{
		"result": true,
		"data": {
			"id": "root",
			"state": "FAILED",
			"skip": false,
			"children": {
				"n_ok": {"id": "n_ok", "name": "修改密码", "state": "FINISHED", "retry": 0, "skip": false, "children": {}},
				"n_sub": {
					"id": "n_sub",
					"name": "子流程",
					"state": "FAILED",
					"retry": 0,
					"children": {
						"n_leaf_b": {"name": "装Agent-B", "state": "FAILED", "retry": 2, "children": {}},
						"n_leaf_ok": {"id": "n_leaf_ok", "name": "前置检查", "state": "FINISHED", "retry": 0, "children": {}}
					}
				},
				"n_leaf_a": {"id": "n_leaf_a", "name": "装Agent-A", "state": "FAILED", "retry": 1, "children": {}},
				"n_sub_self_fail": {
					"id": "n_sub_self_fail",
					"name": "独立子流程",
					"state": "FAILED",
					"retry": 0,
					"children": {
						"n_inner_ok": {"id": "n_inner_ok", "state": "FINISHED", "children": {}}
					}
				}
			}
		}
	}`
	var status TaskStatusResponse
	require.NoError(t, json.Unmarshal([]byte(raw), &status))
	assert.Equal(t, []FailedNode{
		{ID: "n_leaf_a", Name: "装Agent-A", Retry: 1},
		{ID: "n_leaf_b", Name: "装Agent-B", Retry: 2},
		{ID: "n_sub_self_fail", Name: "独立子流程", Retry: 0},
	}, status.Data.FailedNodes())
}
