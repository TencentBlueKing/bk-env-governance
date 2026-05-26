// Package bcs provides package functionality.
package bcs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// ==================== Constructor Tests ====================

func TestNewHelmManagerClient(t *testing.T) {
	client := NewHelmManagerClient("https://bcs-api.example.com", "test-token", nil, zap.NewNop())
	assert.NotNil(t, client)
}

// ==================== UpgradeRelease Tests ====================

func TestHelmManagerClient_UpgradeRelease_Success(t *testing.T) {
	// 测试场景：成功升级 Helm Release
	// 前置条件：BCS Helm Manager API 返回正常响应
	// 预期结果：PUT 方法、正确路径、认证头、请求体字段均正确，返回 nil error

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPut, r.Method)
		assert.Contains(
			t,
			r.URL.Path,
			"/bcsapi/v4/helmmanager/v1/projects/test-project/clusters/BCS-K8S-00001/namespaces/default/releases/my-app",
		)
		assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		var body map[string]interface{}
		json.NewDecoder(r.Body).Decode(&body)
		assert.Equal(t, "my-repo", body["repository"])
		assert.Equal(t, "nginx", body["chart"])
		assert.Equal(t, "1.0.0", body["version"])

		json.NewEncoder(w).Encode(helmManagerBaseResp{Code: 0, Message: "success", Result: true, RequestID: "req-001"})
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	err := client.UpgradeRelease(context.Background(), &UpgradeReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "my-app",
		Repository:  "my-repo",
		Chart:       "nginx",
		Version:     "1.0.0",
	})
	require.NoError(t, err)
}

func TestHelmManagerClient_UpgradeRelease_WithValues(t *testing.T) {
	// 测试场景：升级 Release 时传入自定义 values 和 args
	// 前置条件：请求体中包含 values 字段
	// 预期结果：values 和 args 正确发送到服务端

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]interface{}
		json.NewDecoder(r.Body).Decode(&body)
		values, ok := body["values"].([]interface{})
		assert.True(t, ok)
		assert.Len(t, values, 1)
		assert.Equal(t, "replicaCount: 2", values[0])

		json.NewEncoder(w).Encode(helmManagerBaseResp{Code: 0, Message: "success", Result: true})
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	err := client.UpgradeRelease(context.Background(), &UpgradeReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "my-app",
		Repository:  "my-repo",
		Chart:       "nginx",
		Values:      []string{"replicaCount: 2"},
	})
	require.NoError(t, err)
}

func TestHelmManagerClient_UpgradeRelease_APIError(t *testing.T) {
	// 测试场景：Helm Manager API 返回业务错误码（code != 0）
	// 前置条件：API 返回 code=1001, message="chart not found"
	// 预期结果：返回包含错误信息的 error

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(helmManagerBaseResp{
			Code:      1001,
			Message:   "chart not found",
			Result:    false,
			RequestID: "req-002",
		})
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	err := client.UpgradeRelease(context.Background(), &UpgradeReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "my-app",
		Repository:  "my-repo",
		Chart:       "nginx",
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "chart not found")
}

func TestHelmManagerClient_UpgradeRelease_HTTPError(t *testing.T) {
	// 测试场景：HTTP 请求返回 500 状态码
	// 前置条件：服务端返回 Internal Server Error
	// 预期结果：返回包含状态码信息的 error

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal server error"))
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	err := client.UpgradeRelease(context.Background(), &UpgradeReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "my-app",
		Repository:  "my-repo",
		Chart:       "nginx",
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

func TestHelmManagerClient_UpgradeRelease_InvalidJSON(t *testing.T) {
	// 测试场景：服务端返回无效的 JSON 响应
	// 前置条件：HTTP 状态码 200 但响应体不是合法 JSON
	// 预期结果：返回 unmarshal 相关错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json"))
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	err := client.UpgradeRelease(context.Background(), &UpgradeReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "my-app",
		Repository:  "my-repo",
		Chart:       "nginx",
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal")
}

func TestHelmManagerClient_UpgradeRelease_ContextCanceled(t *testing.T) {
	// 测试场景：请求发送前 context 已被取消
	// 前置条件：context 在调用前已 cancel
	// 预期结果：返回 context canceled 错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(helmManagerBaseResp{Code: 0, Message: "success", Result: true})
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := client.UpgradeRelease(ctx, &UpgradeReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "my-app",
		Repository:  "my-repo",
		Chart:       "nginx",
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "context canceled")
}

// ==================== UninstallRelease Tests ====================

func TestHelmManagerClient_UninstallRelease_Success(t *testing.T) {
	// 测试场景：成功卸载 Helm Release
	// 前置条件：API 返回成功响应
	// 预期结果：DELETE 方法、正确路径，返回 nil error

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodDelete, r.Method)
		assert.Contains(t, r.URL.Path, "/namespaces/default/releases/my-app")

		json.NewEncoder(w).Encode(helmManagerBaseResp{Code: 0, Message: "success", Result: true})
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	err := client.UninstallRelease(context.Background(), &UninstallReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "my-app",
	})
	require.NoError(t, err)
}

func TestHelmManagerClient_UninstallRelease_APIError(t *testing.T) {
	// 测试场景：卸载时 API 返回业务错误
	// 前置条件：API 返回 code=1002, message="release not found"
	// 预期结果：返回包含错误信息的 error

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(helmManagerBaseResp{Code: 1002, Message: "release not found", Result: false})
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	err := client.UninstallRelease(context.Background(), &UninstallReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "my-app",
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "release not found")
}

// ==================== GetReleaseDetail Tests ====================

func TestHelmManagerClient_GetReleaseDetail_Success(t *testing.T) {
	// 测试场景：成功获取 Helm Release 详情
	// 前置条件：API 返回完整的 Release 详情
	// 预期结果：GET 方法、正确路径（不含 /status 后缀）、所有字段正确解析

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Contains(t, r.URL.Path, "/namespaces/default/releases/my-app")
		// 确保路径不以 /status 结尾
		assert.NotContains(t, r.URL.Path, "/status")

		resp := helmManagerDataResp[ReleaseDetail]{
			Code:    0,
			Message: "success",
			Result:  true,
			Data: ReleaseDetail{
				Name:         "my-app",
				Namespace:    "default",
				Revision:     3,
				Status:       "deployed",
				Chart:        "nginx",
				ChartVersion: "1.0.0",
				AppVersion:   "1.20.0",
				UpdateTime:   "2026-01-01T00:00:00Z",
				Repo:         "my-repo",
				Description:  "test release",
			},
			RequestID: "req-003",
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	detail, err := client.GetReleaseDetail(context.Background(), &GetReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "my-app",
	})

	require.NoError(t, err)
	require.NotNil(t, detail)
	assert.Equal(t, "my-app", detail.Name)
	assert.Equal(t, "default", detail.Namespace)
	assert.Equal(t, int64(3), detail.Revision)
	assert.Equal(t, "deployed", detail.Status)
	assert.Equal(t, "nginx", detail.Chart)
	assert.Equal(t, "1.0.0", detail.ChartVersion)
	assert.Equal(t, "1.20.0", detail.AppVersion)
	assert.Equal(t, "my-repo", detail.Repo)
}

func TestHelmManagerClient_GetReleaseDetail_NotFound(t *testing.T) {
	// 测试场景：获取不存在的 Release 详情
	// 前置条件：API 返回 code=1002, message="release not found"
	// 预期结果：返回 error，detail 为 nil

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := helmManagerDataResp[ReleaseDetail]{
			Code:    1002,
			Message: "release not found",
			Result:  false,
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	detail, err := client.GetReleaseDetail(context.Background(), &GetReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "non-existent",
	})

	assert.Error(t, err)
	assert.Nil(t, detail)
	assert.Contains(t, err.Error(), "release not found")
}

// ==================== GetReleaseStatus Tests ====================

func TestHelmManagerClient_GetReleaseStatus_Success(t *testing.T) {
	// 测试场景：成功获取 Helm Release 状态
	// 前置条件：API 返回正常的状态响应
	// 预期结果：GET 方法、路径以 /status 结尾、返回非 nil 的 status 数据

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.True(t, len(r.URL.Path) > 7 && r.URL.Path[len(r.URL.Path)-7:] == "/status")

		resp := helmManagerDataResp[interface{}]{
			Code:    0,
			Message: "success",
			Result:  true,
			Data:    map[string]interface{}{"deployStatus": "RUNNING"},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	client := NewHelmManagerClient(server.URL, "test-token", nil, zap.NewNop())
	status, err := client.GetReleaseStatus(context.Background(), &GetReleaseReq{
		ProjectCode: "test-project",
		ClusterID:   "BCS-K8S-00001",
		Namespace:   "default",
		Name:        "my-app",
	})

	require.NoError(t, err)
	assert.NotNil(t, status)
}
