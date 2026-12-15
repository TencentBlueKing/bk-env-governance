package rainbow

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

func TestHTTPAdminClient_CreateApp_Success(t *testing.T) {
	var gotBody CreateAppRequest
	var gotUserID string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, createAppPath, r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		gotUserID = r.Header.Get("rainbow_user_id")
		assert.NotEmpty(t, r.Header.Get("rainbow_signature"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &gotBody))

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ret_code":0,"ret_msg":"ok","app_info":{"id":502,"app_id":"app-123","app_name":"demo-app"}}`))
	}))
	defer srv.Close()

	client := NewHTTPAdminClient(srv.URL, 0)
	resp, err := client.WithCredential(&credgrpc.RainbowCredential{
		UserID:  "rb_user",
		UserKey: "secret-key",
	}).CreateApp(context.Background(), &CreateAppRequest{
		AppName:         "demo-app",
		ProjectManagers: "alice;rb_user",
		PullSwitch:      "PULLSWITCH_OPEN",
		Dept:            "Example/Dept",
		Description:     "desc",
	})
	require.NoError(t, err)
	assert.Equal(t, 0, resp.RetCode)
	assert.Equal(t, "app-123", resp.AppID())
	assert.Equal(t, "demo-app", gotBody.AppName)
	assert.Equal(t, "alice;rb_user", gotBody.ProjectManagers)
	assert.Equal(t, "PULLSWITCH_OPEN", gotBody.PullSwitch)
	assert.Equal(t, "Example/Dept", gotBody.Dept)
	assert.Equal(t, "desc", gotBody.Description)
	assert.Equal(t, "rb_user", gotUserID)
}

func TestHTTPAdminClient_CreateApp_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ret_code":1001,"ret_msg":"auth failed"}`))
	}))
	defer srv.Close()

	client := NewHTTPAdminClient(srv.URL, 0)
	resp, err := client.WithCredential(&credgrpc.RainbowCredential{
		UserID:  "rb_user",
		UserKey: "secret-key",
	}).CreateApp(context.Background(), &CreateAppRequest{
		AppName:         "demo-app",
		ProjectManagers: "alice",
		PullSwitch:      "PULLSWITCH_OPEN",
	})
	require.NoError(t, err)
	assert.Equal(t, 1001, resp.RetCode)
	assert.Equal(t, "auth failed", resp.RetMsg)
}

func TestHTTPAdminClient_CreateApp_MissingCredential(t *testing.T) {
	client := NewHTTPAdminClient("http://example.com", 0)
	_, err := client.WithCredential(nil).CreateApp(context.Background(), &CreateAppRequest{})
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeCredentialMissing, err.(*types.PluginError).Code)
}

func TestHTTPAdminClient_ChangeEnvInfo_Success(t *testing.T) {
	var gotBody ChangeEnvInfoRequest
	var gotAppID string
	var raw map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, changeEnvInfoPath, r.URL.Path)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		gotAppID = r.Header.Get("rainbow_app_id")
		assert.Equal(t, "rb_user", r.Header.Get("rainbow_user_id"))
		assert.NotEmpty(t, r.Header.Get("rainbow_signature"))

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &gotBody))
		require.NoError(t, json.Unmarshal(body, &raw))

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ret_code":0,"ret_msg":"ok"}`))
	}))
	defer srv.Close()

	client := NewHTTPAdminClient(srv.URL, 0)
	resp, err := client.WithCredential(&credgrpc.RainbowCredential{
		UserID:  "rb_user",
		UserKey: "secret-key",
	}).ChangeEnvInfo(context.Background(), &ChangeEnvInfoRequest{
		AppID:  "app-target",
		OpType: OpTypeAdd,
		EnvInfo: &EnvInfo{
			EnvName: "prod",
			EnvType: EnvTypeProduction,
			EnvDesc: "desc",
		},
		User: "alice",
	})
	require.NoError(t, err)
	assert.Equal(t, 0, resp.RetCode)
	assert.Equal(t, "app-target", gotAppID)
	assert.Equal(t, "app-target", gotBody.AppID)
	assert.Equal(t, OpTypeAdd, gotBody.OpType)
	require.NotNil(t, gotBody.EnvInfo)
	assert.Equal(t, "prod", gotBody.EnvInfo.EnvName)
	assert.Equal(t, EnvTypeProduction, gotBody.EnvInfo.EnvType)
	assert.Equal(t, "desc", gotBody.EnvInfo.EnvDesc)
	assert.Equal(t, "alice", gotBody.User)

	envInfo, ok := raw["env_info"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "desc", envInfo["env_desc"])
}

func TestHTTPAdminClient_ChangeEnvInfo_OmitsEmptyEnvDesc(t *testing.T) {
	var raw map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &raw))
		_, _ = w.Write([]byte(`{"ret_code":0,"ret_msg":"ok"}`))
	}))
	defer srv.Close()

	client := NewHTTPAdminClient(srv.URL, 0)
	_, err := client.WithCredential(&credgrpc.RainbowCredential{
		UserID:  "rb_user",
		UserKey: "secret-key",
	}).ChangeEnvInfo(context.Background(), &ChangeEnvInfoRequest{
		AppID:  "app-target",
		OpType: OpTypeAdd,
		EnvInfo: &EnvInfo{
			EnvName: "dev",
			EnvType: EnvTypeDevelopment,
		},
		User: "alice",
	})
	require.NoError(t, err)

	envInfo, ok := raw["env_info"].(map[string]any)
	require.True(t, ok)
	_, hasDesc := envInfo["env_desc"]
	assert.False(t, hasDesc, "empty env_desc must be omitted from request body")
}

func TestHTTPAdminClient_ChangeEnvInfo_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ret_code":1400,"ret_msg":"环境名已存在"}`))
	}))
	defer srv.Close()

	client := NewHTTPAdminClient(srv.URL, 0)
	resp, err := client.WithCredential(&credgrpc.RainbowCredential{
		UserID:  "rb_user",
		UserKey: "secret-key",
	}).ChangeEnvInfo(context.Background(), &ChangeEnvInfoRequest{
		AppID:  "app-1",
		OpType: OpTypeAdd,
		EnvInfo: &EnvInfo{
			EnvName: "prod",
			EnvType: EnvTypeProduction,
		},
		User: "alice",
	})
	require.NoError(t, err)
	assert.Equal(t, RetCodeEnvNameExists, resp.RetCode)
	assert.Equal(t, "环境名已存在", resp.RetMsg)
}

func TestHTTPAdminClient_QueryDeptList_Success(t *testing.T) {
	var gotBody QueryDeptListRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, queryDeptListPath, r.URL.Path)
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &gotBody))
		_, _ = w.Write([]byte(`{"ret_code":0,"dept_list":[{"dept_name":"xxx/xxxx/xxx","dept_id":1}]}`))
	}))
	defer srv.Close()

	client := NewHTTPAdminClient(srv.URL, 0)
	resp, err := client.WithCredential(&credgrpc.RainbowCredential{
		UserID:  "rb_user",
		UserKey: "secret-key",
	}).QueryDeptList(context.Background(), &QueryDeptListRequest{User: "alice"})
	require.NoError(t, err)
	assert.Equal(t, 0, resp.RetCode)
	assert.Equal(t, "alice", gotBody.User)
	assert.Equal(t, "xxx/xxxx/xxx", resp.FirstDeptName())
}

func TestHTTPAdminClient_QueryDeptList_NonZeroRetCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ret_code":301,"dept_list":[]}`))
	}))
	defer srv.Close()

	client := NewHTTPAdminClient(srv.URL, 0)
	resp, err := client.WithCredential(&credgrpc.RainbowCredential{
		UserID:  "rb_user",
		UserKey: "secret-key",
	}).QueryDeptList(context.Background(), &QueryDeptListRequest{User: "bad-user"})
	require.NoError(t, err)
	assert.Equal(t, 301, resp.RetCode)
	assert.Empty(t, resp.DeptList)
}

func TestHTTPAdminClient_QueryDeptList_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "upstream error", http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := NewHTTPAdminClient(srv.URL, 0)
	_, err := client.WithCredential(&credgrpc.RainbowCredential{
		UserID:  "rb_user",
		UserKey: "secret-key",
	}).QueryDeptList(context.Background(), &QueryDeptListRequest{User: "alice"})
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeInternalError, err.(*types.PluginError).Code)
}
