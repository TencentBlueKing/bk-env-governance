// Package setup provides package functionality.
package setup

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockBCS_CreateClusterAndGetClusterInfo_ShouldSucceed(t *testing.T) {
	// 测试场景：Mock BCS server 支持 create_cluster 与 GetClusterInfo
	// 前置条件：启动 mock server 并提交完整 create_cluster payload
	// 输入数据：BCS 托管集群创建请求
	// 预期结果：返回 clusterID/taskID，随后查询集群信息可获得同一集群并最终进入 RUNNING

	server := NewMockBCSServer()
	defer server.Close()

	payload := map[string]interface{}{
		"projectID":      "1a193c8b5de5440a887a1c5126ceea77",
		"businessID":     "100148",
		"engineType":     "k8s",
		"isExclusive":    true,
		"clusterType":    "single",
		"creator":        "joeecai",
		"manageType":     "MANAGED_CLUSTER",
		"clusterName":    "joeecai-test",
		"environment":    "stag",
		"provider":       "tencentCloud",
		"description":    "created by bk-env",
		"region":         "ap-nanjing",
		"networkType":    "overlay",
		"vpcID":          "vpc-faovacc5",
		"nodes":          []string{"198.51.100.23"},
		"nodeTemplateID": "",
		"clusterBasicSettings": map[string]interface{}{
			"OS":                        "img-jebhne9p",
			"version":                   "1.30.0",
			"isAutoUpgradeClusterLevel": true,
		},
		"networkSettings": map[string]interface{}{
			"cidrStep":            2048,
			"maxNodePodNum":       64,
			"maxServiceNum":       128,
			"enableVPCCni":        false,
			"isStaticIpMode":      true,
			"claimExpiredSeconds": 300,
			"subnetSource":        map[string]interface{}{"new": []string{}},
			"networkMode":         "tke-route-eni",
		},
	}
	body, err := json.Marshal(payload)
	require.NoError(t, err)

	createResp, err := http.Post(
		server.URL()+"/bcsapi/v4/clustermanager/v1/cluster",
		"application/json",
		bytes.NewReader(body),
	)
	require.NoError(t, err)
	defer createResp.Body.Close()
	require.Equal(t, http.StatusOK, createResp.StatusCode)

	var created map[string]interface{}
	require.NoError(t, json.NewDecoder(createResp.Body).Decode(&created))
	data := created["data"].(map[string]interface{})
	task := created["task"].(map[string]interface{})
	clusterID := data["clusterID"].(string)
	require.NotEmpty(t, clusterID)
	assert.Equal(t, "joeecai-test", data["clusterName"])
	assert.Equal(t, "INITIALIZATION", data["status"])
	assert.NotEmpty(t, task["taskID"])
	assert.Equal(t, "INITIALIZING", task["status"])

	first := getMockBCSClusterStatus(t, server.URL(), clusterID)
	second := getMockBCSClusterStatus(t, server.URL(), clusterID)

	assert.Equal(t, "INITIALIZATION", first)
	assert.Equal(t, "RUNNING", second)
}

func TestMockBCS_SetClusterStatusSequence_ShouldReachRunning(t *testing.T) {
	// 测试场景：Mock BCS server 支持模拟集群状态流转
	// 前置条件：创建集群后设置状态序列 INITIALIZATION -> RUNNING
	// 输入数据：连续两次查询集群信息
	// 预期结果：第一次返回 INITIALIZATION，第二次返回 RUNNING

	server := NewMockBCSServer()
	defer server.Close()

	clusterID := server.AddCluster(MockBCSCluster{
		ClusterName: "joeecai-test",
		Provider:    "tencentCloud",
		Region:      "ap-nanjing",
		VpcID:       "vpc-faovacc5",
		Status:      "INITIALIZATION",
	})
	server.SetClusterStatusSequence(clusterID, []string{"INITIALIZATION", "RUNNING"})

	first := getMockBCSClusterStatus(t, server.URL(), clusterID)
	second := getMockBCSClusterStatus(t, server.URL(), clusterID)

	assert.Equal(t, "INITIALIZATION", first)
	assert.Equal(t, "RUNNING", second)
}

func TestMockBCS_GetMissingCluster_ShouldReturnNotFound(t *testing.T) {
	// 测试场景：查询不存在的集群
	// 前置条件：mock server 中不存在目标 clusterID
	// 输入数据：不存在的 clusterID
	// 预期结果：HTTP 404

	server := NewMockBCSServer()
	defer server.Close()

	resp, err := http.Get(server.URL() + "/bcsapi/v4/clustermanager/v1/cluster/BCS-K8S-MISSING")
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func getMockBCSClusterStatus(t *testing.T, baseURL string, clusterID string) string {
	t.Helper()

	resp, err := http.Get(baseURL + "/bcsapi/v4/clustermanager/v1/cluster/" + clusterID)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	var body map[string]interface{}
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	data := body["data"].(map[string]interface{})
	return data["status"].(string)
}
