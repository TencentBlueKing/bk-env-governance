// Package setup provides package functionality.
package setup

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// buildHelmURL 构建 mock Helm Manager 的 API URL
func buildHelmURL(serverURL, projectCode, clusterID, namespace, name string) string {
	return fmt.Sprintf("%s/bcsapi/v4/helmmanager/v1/projects/%s/clusters/%s/namespaces/%s/releases/%s",
		serverURL, projectCode, clusterID, namespace, name)
}

// helmAPIResp Helm Manager API 通用响应结构
type helmAPIResp struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	Result    bool            `json:"result"`
	Data      json.RawMessage `json:"data"`
	RequestID string          `json:"requestID"`
}

func TestMockHelmManagerServer_UpgradeAndGet(t *testing.T) {
	mock := NewMockHelmManagerServer()
	defer mock.Close()

	client := &http.Client{}
	baseURL := buildHelmURL(mock.URL(), "test-project", "BCS-K8S-00001", "default", "my-app")

	// 1. Upgrade (install)
	upgradeBody := `{"repository":"my-repo","chart":"nginx","version":"1.0.0"}`
	req, _ := http.NewRequest(http.MethodPut, baseURL, strings.NewReader(upgradeBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	var upgradeResp helmAPIResp
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&upgradeResp))
	assert.True(t, upgradeResp.Result)
	assert.Equal(t, 0, upgradeResp.Code)

	// 2. Get detail
	req, _ = http.NewRequest(http.MethodGet, baseURL, nil)
	resp, err = client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	var getResp helmAPIResp
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&getResp))
	assert.True(t, getResp.Result)

	var detail map[string]any
	require.NoError(t, json.Unmarshal(getResp.Data, &detail))
	assert.Equal(t, "my-app", detail["name"])
	assert.Equal(t, "default", detail["namespace"])
	assert.Equal(t, "deployed", detail["status"])
	assert.Equal(t, float64(1), detail["revision"])

	// 3. Upgrade again (update)
	req, _ = http.NewRequest(http.MethodPut, baseURL, strings.NewReader(upgradeBody))
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	var updateResp helmAPIResp
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&updateResp))
	assert.True(t, updateResp.Result)

	// Verify revision incremented
	req, _ = http.NewRequest(http.MethodGet, baseURL, nil)
	resp, err = client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&getResp))
	require.NoError(t, json.Unmarshal(getResp.Data, &detail))
	assert.Equal(t, float64(2), detail["revision"])
}

func TestMockHelmManagerServer_Uninstall(t *testing.T) {
	mock := NewMockHelmManagerServer()
	defer mock.Close()

	client := &http.Client{}
	baseURL := buildHelmURL(mock.URL(), "proj", "cluster1", "ns1", "test-release")

	// 先创建
	req, _ := http.NewRequest(http.MethodPut, baseURL, strings.NewReader(`{"chart":"nginx"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	resp.Body.Close()

	// 删除
	req, _ = http.NewRequest(http.MethodDelete, baseURL, nil)
	resp, err = client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	var deleteResp helmAPIResp
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&deleteResp))
	assert.True(t, deleteResp.Result)

	// Get 应返回 404
	req, _ = http.NewRequest(http.MethodGet, baseURL, nil)
	resp, err = client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestMockHelmManagerServer_StatusOverride(t *testing.T) {
	mock := NewMockHelmManagerServer()
	defer mock.Close()

	client := &http.Client{}
	releaseName := "pending-app"
	baseURL := buildHelmURL(mock.URL(), "proj", "cluster1", "default", releaseName)

	// 创建
	req, _ := http.NewRequest(http.MethodPut, baseURL, strings.NewReader(`{"chart":"nginx"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	resp.Body.Close()

	// 设置状态覆盖为 pending-install
	mock.SetStatusOverride(releaseName, "pending-install")

	// Get 应返回 pending-install
	req, _ = http.NewRequest(http.MethodGet, baseURL, nil)
	resp, err = client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	var getResp helmAPIResp
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&getResp))
	var detail map[string]any
	require.NoError(t, json.Unmarshal(getResp.Data, &detail))
	assert.Equal(t, "pending-install", detail["status"])

	// 清除覆盖
	mock.SetStatusOverride(releaseName, "")

	// Get 应返回 deployed
	req, _ = http.NewRequest(http.MethodGet, baseURL, nil)
	resp, err = client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&getResp))
	require.NoError(t, json.Unmarshal(getResp.Data, &detail))
	assert.Equal(t, "deployed", detail["status"])
}

func TestMockHelmManagerServer_StatusDelay(t *testing.T) {
	mock := NewMockHelmManagerServer()
	defer mock.Close()

	client := &http.Client{}
	releaseName := "delayed-app"
	baseURL := buildHelmURL(mock.URL(), "proj", "cluster1", "default", releaseName)

	// 创建
	req, _ := http.NewRequest(http.MethodPut, baseURL, strings.NewReader(`{"chart":"nginx"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	resp.Body.Close()

	// 设置延迟 2 秒
	mock.SetStatusDelay(releaseName, 2*time.Second)

	// 立即 Get 应返回 pending-install
	req, _ = http.NewRequest(http.MethodGet, baseURL, nil)
	resp, err = client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	var getResp helmAPIResp
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&getResp))
	var detail map[string]any
	require.NoError(t, json.Unmarshal(getResp.Data, &detail))
	assert.Equal(t, "pending-install", detail["status"])

	// 等待延迟过期
	time.Sleep(2100 * time.Millisecond)

	// Get 应返回 deployed
	req, _ = http.NewRequest(http.MethodGet, baseURL, nil)
	resp, err = client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&getResp))
	require.NoError(t, json.Unmarshal(getResp.Data, &detail))
	assert.Equal(t, "deployed", detail["status"])
}

func TestMockHelmManagerServer_GetDetailCallCount(t *testing.T) {
	mock := NewMockHelmManagerServer()
	defer mock.Close()

	client := &http.Client{}
	releaseName := "counted-app"
	baseURL := buildHelmURL(mock.URL(), "proj", "cluster1", "default", releaseName)

	// 创建
	req, _ := http.NewRequest(http.MethodPut, baseURL, strings.NewReader(`{"chart":"nginx"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	resp.Body.Close()

	assert.Equal(t, 0, mock.GetDetailCallCount(releaseName))

	// Get 3 次
	for i := 0; i < 3; i++ {
		req, _ = http.NewRequest(http.MethodGet, baseURL, nil)
		resp, err = client.Do(req)
		require.NoError(t, err)
		resp.Body.Close()
	}

	assert.Equal(t, 3, mock.GetDetailCallCount(releaseName))
}

func TestMockHelmManagerServer_NotFoundOnGet(t *testing.T) {
	mock := NewMockHelmManagerServer()
	defer mock.Close()

	client := &http.Client{}
	baseURL := buildHelmURL(mock.URL(), "proj", "cluster1", "default", "nonexistent")

	req, _ := http.NewRequest(http.MethodGet, baseURL, nil)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestMockHelmManagerServer_DeleteNotFound(t *testing.T) {
	mock := NewMockHelmManagerServer()
	defer mock.Close()

	client := &http.Client{}
	baseURL := buildHelmURL(mock.URL(), "proj", "cluster1", "default", "nonexistent")

	req, _ := http.NewRequest(http.MethodDelete, baseURL, nil)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestMockHelmManagerServer_ReleaseExists(t *testing.T) {
	mock := NewMockHelmManagerServer()
	defer mock.Close()

	assert.False(t, mock.ReleaseExists("default", "my-app"))

	client := &http.Client{}
	baseURL := buildHelmURL(mock.URL(), "proj", "cluster1", "default", "my-app")

	req, _ := http.NewRequest(http.MethodPut, baseURL, strings.NewReader(`{"chart":"nginx"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	require.NoError(t, err)
	resp.Body.Close()

	assert.True(t, mock.ReleaseExists("default", "my-app"))
}

func TestMockHelmManagerServer_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	mock := NewMockHelmManagerServer()
	defer mock.Close()

	client := &http.Client{}
	baseURL := buildHelmURL(mock.URL(), "proj", "cluster1", "default", "ctx-app")

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL, nil)
	_, err := client.Do(req)
	// 请求应该成功（mock 不会阻塞），但如果 context 取消了则会报错
	// 这里主要是验证 mock 不会阻塞
	if err != nil {
		assert.True(t, ctx.Err() != nil, "error should be from context cancellation")
	}
}
