package setup

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockExtAPI_AuthorizedProjects_RequiresAuthAndReturnsSeeded(t *testing.T) {
	// 测试场景：授权列表 mock 校验网关鉴权头并返回已播种项目
	// 前置条件：启动 mock，播种一个业务 1001 下的项目
	// 输入数据：带应用凭证、bk_username 与 bk_ticket 的 GET authorized_projects
	// 预期结果：缺少应用凭证返回 401；合法请求返回播种项目，且记录到凭证键

	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	srv.AddAuthorizedProject(MockExtAPIProject{
		ProjectID:   "proj-1",
		ProjectCode: "alpha",
		ProjectName: "Alpha",
		BusinessID:  "1001",
	})

	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	url := srv.URL() + "/api/bcs-api-gateway/prod/bcsproject/v1/authorized_projects"

	unauth, err := client.Get(url)
	require.NoError(t, err)
	t.Cleanup(func() { _ = unauth.Body.Close() })
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	require.NoError(t, err)
	req.Header.Set("X-Bkapi-Authorization", mockExtAPIAuth("alice", "ticket-value"))
	resp, err := client.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body := decodeExtAPIJSON(t, resp.Body)
	assert.Equal(t, float64(0), body["code"])
	results := body["data"].(map[string]any)["results"].([]any)
	require.Len(t, results, 1)
	item := results[0].(map[string]any)
	assert.Equal(t, "proj-1", item["projectID"])
	assert.Equal(t, "alpha", item["projectCode"])
	assert.Equal(t, "1001", item["businessID"])

	last := srv.LastAuthorization()
	assert.Equal(t, "bk-env-governance", last["bk_app_code"])
	assert.Equal(t, "secret", last["bk_app_secret"])
	assert.Equal(t, "alice", last["bk_username"])
	assert.Equal(t, "ticket-value", last["bk_ticket"])
}

func TestMockExtAPI_SharedClusters_AllowsAppAuthAndReturnsSeeded(t *testing.T) {
	// 测试场景：共享集群 mock 只要应用凭证，并回放已播种的集群
	// 前置条件：启动 mock，播种一个共享集群
	// 输入数据：不带凭证 / 带应用凭证的 GET sharedclusters
	// 预期结果：缺应用凭证返回 401；合法请求按 BCS 字段名返回播种集群

	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	srv.AddSharedCluster(MockSharedCluster{
		ClusterID:   "BCS-K8S-40713",
		ClusterName: "共享集群-1",
		Region:      "ap-shanghai",
		Provider:    "tencentCloud",
	})

	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	url := srv.URL() + "/api/bcs-api-gateway/prod/clustermanager/v1/sharedclusters"

	unauth, err := client.Get(url)
	require.NoError(t, err)
	t.Cleanup(func() { _ = unauth.Body.Close() })
	assert.Equal(t, http.StatusUnauthorized, unauth.StatusCode)

	req, err := http.NewRequest(http.MethodGet, url, nil)
	require.NoError(t, err)
	req.Header.Set("X-Bkapi-Authorization", `{"bk_app_code":"bk-env-governance","bk_app_secret":"secret"}`)
	resp, err := client.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	require.Equal(t, http.StatusOK, resp.StatusCode)

	body := decodeExtAPIJSON(t, resp.Body)
	assert.Equal(t, float64(0), body["code"])
	data, ok := body["data"].([]any)
	require.True(t, ok)
	require.Len(t, data, 1)
	item := data[0].(map[string]any)
	assert.Equal(t, "BCS-K8S-40713", item["clusterID"])
	assert.Equal(t, "共享集群-1", item["clusterName"])
	assert.Equal(t, "ap-shanghai", item["region"])
	assert.Equal(t, "tencentCloud", item["provider"])
}

func TestMockExtAPI_BkCI_CreateProject_AlreadyExistsAndSuccess(t *testing.T) {
	// 测试场景：蓝盾 mock 支持标识占用与创建成功两种响应
	// 前置条件：占用 englishName=taken；其余创建成功
	// 输入数据：POST project_create
	// 预期结果：占用返回非 0 code；成功返回 code=0，且鉴权头含应用凭证与用户名

	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	srv.OccupyProjectCode("taken")

	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	url := srv.URL() + "/api/devops/prod/v4/apigw-user/projects/project_create"

	occupied := postJSON(t, client, url, mockExtAPIAuth("alice", "ticket-value"), map[string]any{
		"projectName": "taken",
		"englishName": "taken",
		"projectType": 5,
	})
	assert.NotEqual(t, float64(0), occupied["code"])

	ok := postJSON(t, client, url, mockExtAPIAuth("alice", "ticket-value"), map[string]any{
		"projectName": "bkenv-demo",
		"englishName": "bkenv-demo",
		"projectType": 5,
	})
	assert.Equal(t, float64(0), ok["code"])
	assert.Equal(t, 1, srv.CreateProjectCount())
	assert.Equal(t, "alice", srv.LastAuthorization()["bk_username"])
}

func TestMockExtAPI_BCS_GetProject_DelayedThenUpdateProject(t *testing.T) {
	// 测试场景：BCS mock 支持同步延迟，以及 PUT 绑定业务并启用容器
	// 前置条件：创建成功后延迟 1 次 GetProject 才返回 projectID
	// 输入数据：GET projects/{code}，再 PUT projects/{projectID}
	// 预期结果：首次 GET 业务码 40404；第二次返回项目；PUT 记录 businessID/kind/useBKRes

	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	srv.SetGetProjectDelay("bkenv-demo", 1)
	srv.AddCreatedProject(MockExtAPIProject{
		ProjectID:   "pid-1",
		ProjectCode: "bkenv-demo",
		ProjectName: "Demo",
		BusinessID:  "1001",
	})

	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	getURL := srv.URL() + "/api/bcs-api-gateway/prod/bcsproject/v1/projects/bkenv-demo"

	first, err := doJSON(t, client, http.MethodGet, getURL, mockExtAPIAuth("alice", ""), nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, first.status)
	assert.Equal(t, float64(40404), first.body["code"])

	second, err := doJSON(t, client, http.MethodGet, getURL, mockExtAPIAuth("alice", ""), nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, second.status)
	assert.Equal(t, "pid-1", second.body["data"].(map[string]any)["projectID"])

	putURL := srv.URL() + "/api/bcs-api-gateway/prod/bcsproject/v1/projects/pid-1"
	put, err := doJSON(t, client, http.MethodPut, putURL, mockExtAPIAuth("alice", "ticket-value"), map[string]any{
		"projectID":  "pid-1",
		"businessID": "1001",
		"kind":       "k8s",
		"useBKRes":   true,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, put.status)
	calls := srv.UpdateProjectCalls()
	require.Len(t, calls, 1)
	assert.Equal(t, "pid-1", calls[0].ProjectID)
	assert.Equal(t, "1001", calls[0].BusinessID)
	assert.Equal(t, "k8s", calls[0].Kind)
	assert.True(t, calls[0].UseBKRes)
}

func TestMockExtAPI_IAM_RecordsGradeManagerGroupScopeAndMembers(t *testing.T) {
	// 测试场景：IAM mock 记录分级管理员、用户组、scope 与成员调用
	// 前置条件：空 IAM 状态
	// 输入数据：创建分级管理员、用户组、授权、加人
	// 预期结果：可按记录读回名称、scope 与成员；鉴权头含应用凭证（应用态可无用户名）

	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	auth := mockExtAPIAuth("", "")

	gm := postJSON(t, client, srv.URL()+"/api/bk-iam/prod/api/v1/open/management/grade_managers/", auth, map[string]any{
		"name":        "space-demo-admin",
		"description": "demo",
		"members":     []string{"alice"},
	})
	assert.Equal(t, float64(0), gm["code"])
	gmID := int(gm["data"].(map[string]any)["id"].(float64))
	assert.Equal(t, 1, gmID)

	groups := postJSON(
		t,
		client,
		srv.URL()+"/api/bk-iam/prod/api/v2/open/management/systems/bk-env/grade_managers/1/groups/",
		auth,
		map[string]any{"groups": []map[string]any{{"name": "admins", "readonly": true}}},
	)
	assert.Equal(t, float64(0), groups["code"])

	scope := postJSON(
		t,
		client,
		srv.URL()+"/api/bk-iam/prod/api/v1/open/management/groups/1/policies/",
		auth,
		map[string]any{"system": "bcs", "actions": []map[string]any{{"id": "project_view"}}},
	)
	assert.Equal(t, float64(0), scope["code"])

	members := postJSON(
		t,
		client,
		srv.URL()+"/api/bk-iam/prod/api/v2/open/management/systems/bk-env/groups/1/members/",
		auth,
		map[string]any{"members": []map[string]any{{"type": "user", "id": "alice"}}},
	)
	assert.Equal(t, float64(0), members["code"])

	assert.Equal(t, "space-demo-admin", srv.LastGradeManagerName())
	assert.Equal(t, []string{"admins"}, srv.UserGroupNames())
	assert.Equal(t, []string{"project_view"}, srv.GrantedActionIDs())
	assert.Equal(t, []string{"alice"}, srv.UserGroupMembers(1))
	assert.Equal(t, "bk-env-governance", srv.LastAuthorization()["bk_app_code"])
	assert.Equal(t, "secret", srv.LastAuthorization()["bk_app_secret"])
}

func TestMockExtAPI_IAM_ListUserGroups_FiltersByGradeManager(t *testing.T) {
	// 测试场景：列用户组按路径中的分级管理员 ID 隔离
	// 前置条件：两个分级管理员各创建一个用户组
	// 输入数据：GET grade_managers/{id}/groups/
	// 预期结果：只返回该分级管理员下的组，且 id 与创建时一致

	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	auth := mockExtAPIAuth("", "")
	base := srv.URL() + "/api/bk-iam/prod/api/v2/open/management/systems/bk-env/grade_managers/"

	gm1 := postJSON(t, client, srv.URL()+"/api/bk-iam/prod/api/v1/open/management/grade_managers/", auth, map[string]any{
		"name": "gm-one",
	})
	gm2 := postJSON(t, client, srv.URL()+"/api/bk-iam/prod/api/v1/open/management/grade_managers/", auth, map[string]any{
		"name": "gm-two",
	})
	id1 := int(gm1["data"].(map[string]any)["id"].(float64))
	id2 := int(gm2["data"].(map[string]any)["id"].(float64))

	created1 := postJSON(t, client, base+strconv.Itoa(id1)+"/groups/", auth, map[string]any{
		"groups": []map[string]any{{"name": "space-a-admin"}},
	})
	created2 := postJSON(t, client, base+strconv.Itoa(id2)+"/groups/", auth, map[string]any{
		"groups": []map[string]any{{"name": "space-b-admin"}},
	})
	groupID1 := int(created1["data"].([]any)[0].(float64))
	groupID2 := int(created2["data"].([]any)[0].(float64))

	list1, err := doJSON(t, client, http.MethodGet, base+strconv.Itoa(id1)+"/groups/", auth, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, list1.status)
	results1 := list1.body["data"].(map[string]any)["results"].([]any)
	require.Len(t, results1, 1)
	assert.Equal(t, "space-a-admin", results1[0].(map[string]any)["name"])
	assert.Equal(t, float64(groupID1), results1[0].(map[string]any)["id"])

	list2, err := doJSON(t, client, http.MethodGet, base+strconv.Itoa(id2)+"/groups/", auth, nil)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, list2.status)
	results2 := list2.body["data"].(map[string]any)["results"].([]any)
	require.Len(t, results2, 1)
	assert.Equal(t, "space-b-admin", results2[0].(map[string]any)["name"])
	assert.Equal(t, float64(groupID2), results2[0].(map[string]any)["id"])
}

func mockExtAPIAuth(username, ticket string) string {
	payload := map[string]string{
		"bk_app_code":   "bk-env-governance",
		"bk_app_secret": "secret",
	}
	if username != "" {
		payload["bk_username"] = username
	}
	if ticket != "" {
		payload["bk_ticket"] = ticket
	}
	raw, _ := json.Marshal(payload)
	return string(raw)
}

func postJSON(t *testing.T, client *http.Client, url, auth string, body map[string]any) map[string]any {
	t.Helper()
	resp, err := doJSON(t, client, http.MethodPost, url, auth, body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.status)
	return resp.body
}

type extAPIHTTPResult struct {
	status int
	body   map[string]any
}

func doJSON(t *testing.T, client *http.Client, method, url, auth string, body map[string]any) (extAPIHTTPResult, error) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, url, reader)
	require.NoError(t, err)
	req.Header.Set("X-Bkapi-Authorization", auth)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return extAPIHTTPResult{}, err
	}
	defer resp.Body.Close()
	decoded := decodeExtAPIJSON(t, resp.Body)
	return extAPIHTTPResult{status: resp.StatusCode, body: decoded}, nil
}

func decodeExtAPIJSON(t *testing.T, r io.Reader) map[string]any {
	t.Helper()
	raw, err := io.ReadAll(r)
	require.NoError(t, err)
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}
