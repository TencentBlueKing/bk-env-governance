// Package bcs provides package functionality.
package bcs

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func newTestLogger() *zap.Logger {
	logger, _ := zap.NewDevelopment()
	return logger
}

func TestNewClient(t *testing.T) {
	// 测试场景：创建 BCS 客户端
	// 预期结果：客户端正确创建

	cfg := &Config{
		GatewayHost: "https://bcs-gateway.example.com",
		APIURL:      "https://bcs-api.example.com",
		Token:       "test-token",
	}

	client := NewClient(cfg, newTestLogger())

	assert.NotNil(t, client)
}

func TestNewClient_DefaultValues(t *testing.T) {
	// 测试场景：创建客户端时使用默认值
	// 预期结果：QPS、Burst、Timeout 使用默认值

	cfg := &Config{
		GatewayHost: "https://bcs-gateway.example.com",
		APIURL:      "https://bcs-api.example.com",
		Token:       "test-token",
		// 未设置 QPS, Burst, Timeout
	}

	client := newClient(cfg, newTestLogger())

	assert.Equal(t, float32(100), client.config.QPS)
	assert.Equal(t, 100, client.config.Burst)
	assert.Equal(t, 30*time.Second, client.config.Timeout)
}

func TestNewClient_CustomValues(t *testing.T) {
	// 测试场景：创建客户端时使用自定义值
	// 预期结果：使用指定的自定义值

	cfg := &Config{
		GatewayHost: "https://bcs-gateway.example.com",
		APIURL:      "https://bcs-api.example.com",
		Token:       "test-token",
		QPS:         200,
		Burst:       300,
		Timeout:     60 * time.Second,
	}

	client := newClient(cfg, newTestLogger())

	assert.Equal(t, float32(200), client.config.QPS)
	assert.Equal(t, 300, client.config.Burst)
	assert.Equal(t, 60*time.Second, client.config.Timeout)
}

func TestSetAndGetGlobalClient(t *testing.T) {
	// 测试场景：设置和获取全局客户端
	// 预期结果：全局客户端正确设置和获取

	cfg := &Config{
		GatewayHost: "https://bcs-gateway.example.com",
		APIURL:      "https://bcs-api.example.com",
		Token:       "test-token",
	}

	SetGlobalClient(cfg, newTestLogger())

	client := GetGlobalClient()
	assert.NotNil(t, client)
}

func TestGetClusterKubeconfig_Success(t *testing.T) {
	// 测试场景：成功获取集群 kubeconfig
	// 预期结果：返回 kubeconfig 内容

	expectedKubeconfig := "apiVersion: v1\nkind: Config"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 验证请求
		assert.Equal(t, "GET", r.Method)
		assert.Contains(t, r.URL.Path, "/rest/clusters/BCS-K8S-00001/kubeconfig")
		assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))

		// 返回响应
		resp := apiResponse[struct {
			Kubeconfig string `json:"kubeconfig"`
		}]{
			Code:    0,
			Message: "success",
			Data: struct {
				Kubeconfig string `json:"kubeconfig"`
			}{
				Kubeconfig: expectedKubeconfig,
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := &Config{
		GatewayHost: server.URL,
		APIURL:      server.URL,
		Token:       "test-token",
	}

	client := NewClient(cfg, newTestLogger())

	kubeconfig, err := client.GetClusterKubeconfig(context.Background(), "BCS-K8S-00001")

	require.NoError(t, err)
	assert.Equal(t, expectedKubeconfig, string(kubeconfig))
}

func TestGetClusterKubeconfig_APIError(t *testing.T) {
	// 测试场景：BCS API 返回错误码
	// 预期结果：返回错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := apiResponse[struct {
			Kubeconfig string `json:"kubeconfig"`
		}]{
			Code:    1001,
			Message: "cluster not found",
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := &Config{
		GatewayHost: server.URL,
		APIURL:      server.URL,
		Token:       "test-token",
	}

	client := NewClient(cfg, newTestLogger())

	_, err := client.GetClusterKubeconfig(context.Background(), "BCS-K8S-00001")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cluster not found")
}

func TestGetClusterKubeconfig_HTTPError(t *testing.T) {
	// 测试场景：HTTP 请求返回非 200 状态码
	// 预期结果：返回错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal server error"))
	}))
	defer server.Close()

	cfg := &Config{
		GatewayHost: server.URL,
		APIURL:      server.URL,
		Token:       "test-token",
	}

	client := NewClient(cfg, newTestLogger())

	_, err := client.GetClusterKubeconfig(context.Background(), "BCS-K8S-00001")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

func TestGetClusterInfo_Success(t *testing.T) {
	// 测试场景：成功获取集群信息
	// 预期结果：返回完整的集群信息，所有字段正确

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 验证请求方法
		assert.Equal(t, "GET", r.Method)
		// 验证正确的 URL 路径（修正为实际使用的路径）
		assert.Equal(t, "/bcsapi/v4/clustermanager/v1/cluster/BCS-K8S-00001", r.URL.Path)
		// 验证 Authorization header
		assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))

		// 返回完整的集群信息响应
		resp := apiResponse[ClusterInfo]{
			Code:    0,
			Message: "success",
			Data: ClusterInfo{
				ClusterID:   "BCS-K8S-00001",
				ClusterName: "test-cluster",
				Status:      "RUNNING",
				Provider:    "TKE",
				Region:      "ap-guangzhou",
			},
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := &Config{
		GatewayHost: server.URL,
		APIURL:      server.URL,
		Token:       "test-token",
	}

	client := NewClient(cfg, newTestLogger())

	info, err := client.GetClusterInfo(context.Background(), "BCS-K8S-00001")

	// 验证无错误
	require.NoError(t, err)
	require.NotNil(t, info)

	// 验证所有字段
	assert.Equal(t, "BCS-K8S-00001", info.ClusterID)
	assert.Equal(t, "test-cluster", info.ClusterName)
	assert.Equal(t, "RUNNING", info.Status)
	assert.Equal(t, "TKE", info.Provider)
	assert.Equal(t, "ap-guangzhou", info.Region)
}

func TestGetClusterInfo_DifferentStatuses(t *testing.T) {
	// 测试场景：验证不同集群状态的处理
	// 预期结果：正确返回各种状态的集群信息

	testCases := []struct {
		name           string
		clusterID      string
		expectedStatus string
		expectedRegion string
	}{
		{
			name:           "Running cluster",
			clusterID:      "BCS-K8S-00001",
			expectedStatus: "RUNNING",
			expectedRegion: "ap-guangzhou",
		},
		{
			name:           "Initializing cluster",
			clusterID:      "BCS-K8S-00002",
			expectedStatus: "INITIALIZING",
			expectedRegion: "ap-shanghai",
		},
		{
			name:           "Stopped cluster",
			clusterID:      "BCS-K8S-00003",
			expectedStatus: "STOPPED",
			expectedRegion: "ap-beijing",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				// 验证 URL 包含正确的 clusterID
				expectedPath := "/bcsapi/v4/clustermanager/v1/cluster/" + tc.clusterID
				assert.Equal(t, expectedPath, r.URL.Path)

				resp := apiResponse[ClusterInfo]{
					Code:    0,
					Message: "success",
					Data: ClusterInfo{
						ClusterID:   tc.clusterID,
						ClusterName: "test-cluster-" + tc.clusterID,
						Status:      tc.expectedStatus,
						Provider:    "TKE",
						Region:      tc.expectedRegion,
					},
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(resp)
			}))
			defer server.Close()

			cfg := &Config{
				GatewayHost: server.URL,
				APIURL:      server.URL,
				Token:       "test-token",
			}

			client := NewClient(cfg, newTestLogger())

			info, err := client.GetClusterInfo(context.Background(), tc.clusterID)

			require.NoError(t, err)
			assert.Equal(t, tc.clusterID, info.ClusterID)
			assert.Equal(t, tc.expectedStatus, info.Status)
			assert.Equal(t, tc.expectedRegion, info.Region)
		})
	}
}

func TestGetClusterInfo_NotFound(t *testing.T) {
	// 测试场景：集群不存在
	// 预期结果：返回明确的错误信息

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 验证请求路径
		assert.Equal(t, "/bcsapi/v4/clustermanager/v1/cluster/non-existent-cluster", r.URL.Path)

		resp := apiResponse[ClusterInfo]{
			Code:    1001,
			Message: "cluster not found",
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := &Config{
		GatewayHost: server.URL,
		APIURL:      server.URL,
		Token:       "test-token",
	}

	client := NewClient(cfg, newTestLogger())

	info, err := client.GetClusterInfo(context.Background(), "non-existent-cluster")

	// 验证返回错误
	assert.Error(t, err)
	assert.Nil(t, info)
	assert.Contains(t, err.Error(), "cluster not found")
}

func TestGetClusterInfo_EmptyClusterID(t *testing.T) {
	// 测试场景：空 clusterID
	// 预期结果：请求发送，由服务端返回错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 验证路径（空 clusterID 会导致路径以 / 结尾）
		assert.Equal(t, "/bcsapi/v4/clustermanager/v1/cluster/", r.URL.Path)

		resp := apiResponse[ClusterInfo]{
			Code:    400,
			Message: "invalid cluster id",
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := &Config{
		GatewayHost: server.URL,
		APIURL:      server.URL,
		Token:       "test-token",
	}

	client := NewClient(cfg, newTestLogger())

	info, err := client.GetClusterInfo(context.Background(), "")

	assert.Error(t, err)
	assert.Nil(t, info)
	assert.Contains(t, err.Error(), "invalid cluster id")
}

func TestGetClusterInfo_HTTPError(t *testing.T) {
	// 测试场景：HTTP 请求返回非 200 状态码
	// 预期结果：返回 HTTP 错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal server error"))
	}))
	defer server.Close()

	cfg := &Config{
		GatewayHost: server.URL,
		APIURL:      server.URL,
		Token:       "test-token",
	}

	client := NewClient(cfg, newTestLogger())

	info, err := client.GetClusterInfo(context.Background(), "BCS-K8S-00001")

	assert.Error(t, err)
	assert.Nil(t, info)
	assert.Contains(t, err.Error(), "500")
}

func TestGetClusterInfo_InvalidJSON(t *testing.T) {
	// 测试场景：服务端返回无效的 JSON
	// 预期结果：返回 JSON 解析错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("invalid json response"))
	}))
	defer server.Close()

	cfg := &Config{
		GatewayHost: server.URL,
		APIURL:      server.URL,
		Token:       "test-token",
	}

	client := NewClient(cfg, newTestLogger())

	info, err := client.GetClusterInfo(context.Background(), "BCS-K8S-00001")

	assert.Error(t, err)
	assert.Nil(t, info)
	assert.Contains(t, err.Error(), "unmarshal")
}

func TestGetClusterInfo_ContextCanceled(t *testing.T) {
	// 测试场景：请求过程中 context 被取消
	// 预期结果：返回 context canceled 错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 模拟慢响应
		time.Sleep(100 * time.Millisecond)
		resp := apiResponse[ClusterInfo]{
			Code:    0,
			Message: "success",
			Data:    ClusterInfo{ClusterID: "BCS-K8S-00001"},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := &Config{
		GatewayHost: server.URL,
		APIURL:      server.URL,
		Token:       "test-token",
	}

	client := NewClient(cfg, newTestLogger())

	// 创建一个立即取消的 context
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	info, err := client.GetClusterInfo(ctx, "BCS-K8S-00001")

	assert.Error(t, err)
	assert.Nil(t, info)
	assert.Contains(t, err.Error(), "context canceled")
}

func TestGetClusterInfo_Timeout(t *testing.T) {
	// 测试场景：请求超时
	// 预期结果：返回超时错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 模拟长时间响应
		time.Sleep(2 * time.Second)
		resp := apiResponse[ClusterInfo]{
			Code:    0,
			Message: "success",
			Data:    ClusterInfo{ClusterID: "BCS-K8S-00001"},
		}
		json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	cfg := &Config{
		GatewayHost: server.URL,
		APIURL:      server.URL,
		Token:       "test-token",
		Timeout:     100 * time.Millisecond, // 设置短超时
	}

	client := NewClient(cfg, newTestLogger())

	info, err := client.GetClusterInfo(context.Background(), "BCS-K8S-00001")

	assert.Error(t, err)
	assert.Nil(t, info)
}

func TestGetClusterInfo_DifferentProviders(t *testing.T) {
	// 测试场景：验证不同云厂商的集群信息
	// 预期结果：正确返回不同 Provider 的集群信息

	testCases := []struct {
		name             string
		provider         string
		expectedProvider string
	}{
		{name: "TKE provider", provider: "TKE", expectedProvider: "TKE"},
		{name: "EKS provider", provider: "EKS", expectedProvider: "EKS"},
		{name: "ACK provider", provider: "ACK", expectedProvider: "ACK"},
		{name: "Self-built", provider: "SELF", expectedProvider: "SELF"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				resp := apiResponse[ClusterInfo]{
					Code:    0,
					Message: "success",
					Data: ClusterInfo{
						ClusterID:   "BCS-K8S-00001",
						ClusterName: "test-cluster",
						Status:      "RUNNING",
						Provider:    tc.provider,
						Region:      "ap-guangzhou",
					},
				}
				w.Header().Set("Content-Type", "application/json")
				json.NewEncoder(w).Encode(resp)
			}))
			defer server.Close()

			cfg := &Config{
				GatewayHost: server.URL,
				APIURL:      server.URL,
				Token:       "test-token",
			}

			client := NewClient(cfg, newTestLogger())

			info, err := client.GetClusterInfo(context.Background(), "BCS-K8S-00001")

			require.NoError(t, err)
			assert.Equal(t, tc.expectedProvider, info.Provider)
		})
	}
}

func TestCreateCluster_Success(t *testing.T) {
	// 测试场景：成功调用 BCS create_cluster 创建托管集群
	// 前置条件：BCS API 返回 code=0、data.clusterID 和 task.taskID
	// 输入数据：完整 CreateClusterRequest
	// 预期结果：请求方法、路径、认证头、请求体正确，响应解析出集群与任务信息

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/bcsapi/v4/clustermanager/v1/cluster", r.URL.Path)
		assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))

		var payload map[string]interface{}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&payload))
		assert.Equal(t, "1a193c8b5de5440a887a1c5126ceea77", payload["projectID"])
		assert.Equal(t, "100148", payload["businessID"])
		assert.Equal(t, "k8s", payload["engineType"])
		assert.Equal(t, true, payload["isExclusive"])
		assert.Equal(t, "single", payload["clusterType"])
		assert.Equal(t, "joeecai", payload["creator"])
		assert.Equal(t, "MANAGED_CLUSTER", payload["manageType"])
		assert.Equal(t, "joeecai-test", payload["clusterName"])
		assert.Equal(t, "stag", payload["environment"])
		assert.Equal(t, "tencentCloud", payload["provider"])
		assert.Equal(t, "created by bk-env", payload["description"])
		assert.Equal(t, "ap-nanjing", payload["region"])
		assert.Equal(t, "overlay", payload["networkType"])
		assert.Equal(t, "vpc-faovacc5", payload["vpcID"])
		assert.Equal(t, "", payload["nodeTemplateID"])

		basic := payload["clusterBasicSettings"].(map[string]interface{})
		assert.Equal(t, "img-jebhne9p", basic["OS"])
		assert.Equal(t, "1.30.0", basic["version"])
		assert.Equal(t, true, basic["isAutoUpgradeClusterLevel"])

		network := payload["networkSettings"].(map[string]interface{})
		assert.Equal(t, float64(2048), network["cidrStep"])
		assert.Equal(t, float64(64), network["maxNodePodNum"])
		assert.Equal(t, float64(128), network["maxServiceNum"])
		assert.Equal(t, false, network["enableVPCCni"])
		assert.Equal(t, true, network["isStaticIpMode"])
		assert.Equal(t, float64(300), network["claimExpiredSeconds"])
		assert.Equal(t, "tke-route-eni", network["networkMode"])

		subnetSource := network["subnetSource"].(map[string]interface{})
		assert.Empty(t, subnetSource["new"])
		assert.Empty(t, payload["master"])
		assert.Equal(t, []interface{}{"198.51.100.23"}, payload["nodes"])

		resp := createClusterAPIResponse{
			Code:    0,
			Message: "success",
			Result:  true,
			Data: CreateClusterData{
				ClusterID:   "BCS-K8S-16026",
				ClusterName: "joeecai-test",
				Provider:    "tencentCloud",
				Region:      "ap-nanjing",
				VpcID:       "vpc-faovacc5",
				ProjectID:   "1a193c8b5de5440a887a1c5126ceea77",
				BusinessID:  "100148",
				Environment: "stag",
				EngineType:  "k8s",
				IsExclusive: true,
				ClusterType: "single",
				ManageType:  "MANAGED_CLUSTER",
				Status:      "INITIALIZATION",
				NetworkType: "overlay",
				Description: "created by bk-env",
			},
			Task: CreateClusterTask{
				TaskID: "67a68942-6426-40e2-acba-054398eb8b90",
				Status: "INITIALIZING",
			},
		}
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(resp))
	}))
	defer server.Close()

	client := NewClient(&Config{GatewayHost: server.URL, APIURL: server.URL, Token: "test-token"}, newTestLogger())

	resp, err := client.CreateCluster(context.Background(), newTestCreateClusterRequest())

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "BCS-K8S-16026", resp.Data.ClusterID)
	assert.Equal(t, "joeecai-test", resp.Data.ClusterName)
	assert.Equal(t, "tencentCloud", resp.Data.Provider)
	assert.Equal(t, "ap-nanjing", resp.Data.Region)
	assert.Equal(t, "vpc-faovacc5", resp.Data.VpcID)
	assert.Equal(t, "67a68942-6426-40e2-acba-054398eb8b90", resp.Task.TaskID)
	assert.Equal(t, "INITIALIZING", resp.Task.Status)
}

func TestCreateCluster_CreatedStatus_ShouldSucceed(t *testing.T) {
	// 测试场景：BCS create_cluster 返回 201 Created
	// 前置条件：HTTP 状态码为 201 且响应 code 为 0
	// 输入数据：完整 CreateClusterRequest
	// 预期结果：按成功响应解析集群 ID

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := createClusterAPIResponse{
			Code:    0,
			Message: "success",
			Result:  true,
			Data:    CreateClusterData{ClusterID: "BCS-K8S-16026"},
			Task:    CreateClusterTask{TaskID: "mock-task", Status: "INITIALIZING"},
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		require.NoError(t, json.NewEncoder(w).Encode(resp))
	}))
	defer server.Close()

	client := NewClient(&Config{GatewayHost: server.URL, APIURL: server.URL, Token: "test-token"}, newTestLogger())

	resp, err := client.CreateCluster(context.Background(), newTestCreateClusterRequest())

	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "BCS-K8S-16026", resp.Data.ClusterID)
}

func TestCreateCluster_APIError_ShouldReturnError(t *testing.T) {
	// 测试场景：BCS API 返回业务错误码
	// 前置条件：HTTP 状态码为 200 但响应 code 非 0
	// 输入数据：完整 CreateClusterRequest
	// 预期结果：返回包含 BCS 错误消息的错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := createClusterAPIResponse{Code: 1001, Message: "create cluster failed"}
		w.Header().Set("Content-Type", "application/json")
		require.NoError(t, json.NewEncoder(w).Encode(resp))
	}))
	defer server.Close()

	client := NewClient(&Config{GatewayHost: server.URL, APIURL: server.URL, Token: "test-token"}, newTestLogger())

	resp, err := client.CreateCluster(context.Background(), newTestCreateClusterRequest())

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "create cluster failed")
}

func TestCreateCluster_HTTPError_ShouldReturnError(t *testing.T) {
	// 测试场景：HTTP 请求返回非 200 状态码
	// 前置条件：BCS API 返回 500
	// 输入数据：完整 CreateClusterRequest
	// 预期结果：返回 HTTP 状态错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte("internal server error"))
	}))
	defer server.Close()

	client := NewClient(&Config{GatewayHost: server.URL, APIURL: server.URL, Token: "test-token"}, newTestLogger())

	resp, err := client.CreateCluster(context.Background(), newTestCreateClusterRequest())

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "500")
}

func TestCreateCluster_InvalidResponse_ShouldReturnError(t *testing.T) {
	// 测试场景：BCS 返回无效 JSON
	// 前置条件：HTTP 状态码为 200 但响应体不是合法 JSON
	// 输入数据：完整 CreateClusterRequest
	// 预期结果：返回 JSON 解析错误

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("invalid json response"))
	}))
	defer server.Close()

	client := NewClient(&Config{GatewayHost: server.URL, APIURL: server.URL, Token: "test-token"}, newTestLogger())

	resp, err := client.CreateCluster(context.Background(), newTestCreateClusterRequest())

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unmarshal")
}

func newTestCreateClusterRequest() *CreateClusterRequest {
	return &CreateClusterRequest{
		ProjectID:      "1a193c8b5de5440a887a1c5126ceea77",
		BusinessID:     "100148",
		EngineType:     "k8s",
		IsExclusive:    true,
		ClusterType:    "single",
		Creator:        "joeecai",
		ManageType:     "MANAGED_CLUSTER",
		ClusterName:    "joeecai-test",
		Environment:    "stag",
		Provider:       "tencentCloud",
		Description:    "created by bk-env",
		Region:         "ap-nanjing",
		NetworkType:    "overlay",
		VpcID:          "vpc-faovacc5",
		Master:         []string{},
		Nodes:          []string{"198.51.100.23"},
		NodeTemplateID: "",
		ClusterBasicSettings: CreateClusterBasicSettings{
			OS:                        "img-jebhne9p",
			Version:                   "1.30.0",
			IsAutoUpgradeClusterLevel: true,
		},
		ClusterAdvancedSettings: CreateClusterAdvancedSettings{},
		NetworkSettings: CreateClusterNetworkSettings{
			CidrStep:            2048,
			MaxNodePodNum:       64,
			MaxServiceNum:       128,
			EnableVPCCni:        false,
			IsStaticIPMode:      true,
			ClaimExpiredSeconds: 300,
			NetworkMode:         "tke-route-eni",
			SubnetSource: CreateClusterSubnetSource{
				New: []string{},
			},
		},
	}
}

func TestK8sClient(t *testing.T) {
	// 测试场景：创建 K8s clientset
	// 预期结果：clientset 正确创建（注意：这里只测试创建不测试连接）

	cfg := &Config{
		GatewayHost: "https://bcs-gateway.example.com",
		APIURL:      "https://bcs-api.example.com",
		Token:       "test-token",
	}

	client := newClient(cfg, newTestLogger())

	clientset, err := client.K8sClient("BCS-K8S-00001")

	require.NoError(t, err)
	assert.NotNil(t, clientset)
}

func TestDynamicClient(t *testing.T) {
	// 测试场景：创建 dynamic client
	// 预期结果：client 正确创建

	cfg := &Config{
		GatewayHost: "https://bcs-gateway.example.com",
		APIURL:      "https://bcs-api.example.com",
		Token:       "test-token",
	}

	client := newClient(cfg, newTestLogger())

	dynamicClient, err := client.DynamicClient("BCS-K8S-00001")

	require.NoError(t, err)
	assert.NotNil(t, dynamicClient)
}

func TestGetRestConfig(t *testing.T) {
	// 测试场景：验证 REST 配置正确生成
	// 预期结果：Host、Token、QPS、Burst 正确设置

	cfg := &Config{
		GatewayHost: "https://bcs-gateway.example.com",
		APIURL:      "https://bcs-api.example.com",
		Token:       "test-token",
		QPS:         50,
		Burst:       100,
	}

	client := newClient(cfg, newTestLogger())

	restConfig := client.getRestConfig("BCS-K8S-00001")

	assert.Equal(t, "https://bcs-gateway.example.com/clusters/BCS-K8S-00001", restConfig.Host)
	assert.Equal(t, "test-token", restConfig.BearerToken)
	assert.Equal(t, float32(50), restConfig.QPS)
	assert.Equal(t, 100, restConfig.Burst)
	assert.True(t, restConfig.Insecure) // 因为 TLSConfig 为 nil
}

func TestGetRestConfig_WithTLSConfig(t *testing.T) {
	// 测试场景：显式配置 TLS 时，Insecure 应与 InsecureSkipVerify 保持一致
	// 预期结果：InsecureSkipVerify=true 时 Insecure=true；false 时 Insecure=false

	testCases := []struct {
		name               string
		insecureSkipVerify bool
		expectedInsecure   bool
	}{
		{
			name:               "insecure_skip_verify_true",
			insecureSkipVerify: true,
			expectedInsecure:   true,
		},
		{
			name:               "insecure_skip_verify_false",
			insecureSkipVerify: false,
			expectedInsecure:   false,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &Config{
				GatewayHost: "https://bcs-gateway.example.com",
				APIURL:      "https://bcs-api.example.com",
				Token:       "test-token",
				QPS:         50,
				Burst:       100,
				TLSConfig: &tls.Config{
					InsecureSkipVerify: tc.insecureSkipVerify,
				},
			}

			client := newClient(cfg, newTestLogger())
			restConfig := client.getRestConfig("BCS-K8S-00001")

			assert.Equal(t, tc.expectedInsecure, restConfig.Insecure)
		})
	}
}

func TestDoRequest_InvalidMethod(t *testing.T) {
	// 测试场景：无效的 HTTP 方法
	// 预期结果：返回错误

	cfg := &Config{
		GatewayHost: "https://bcs-gateway.example.com",
		APIURL:      "://invalid-url", // 无效 URL
		Token:       "test-token",
	}

	client := newClient(cfg, newTestLogger())

	_, err := client.doRequest(context.Background(), "GET", "://invalid", nil)

	assert.Error(t, err)
}

func TestDoRequest_ConnectionError(t *testing.T) {
	// 测试场景：连接错误
	// 预期结果：返回错误

	cfg := &Config{
		GatewayHost: "https://bcs-gateway.example.com",
		APIURL:      "https://non-existent-host.example.com:12345",
		Token:       "test-token",
		Timeout:     1 * time.Second, // 设置短超时以加快测试
	}

	client := newClient(cfg, newTestLogger())

	_, err := client.doRequest(context.Background(), "GET", "https://non-existent-host.example.com:12345/test", nil)

	assert.Error(t, err)
}

func TestParseResponse_InvalidJSON(t *testing.T) {
	// 测试场景：无效的 JSON 响应
	// 预期结果：返回错误

	_, err := parseResponse[ClusterInfo]([]byte("invalid json"))

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshal")
}

func TestParseResponse_APIErrorCode(t *testing.T) {
	// 测试场景：API 返回非零错误码
	// 预期结果：返回错误

	resp := apiResponse[ClusterInfo]{
		Code:    1001,
		Message: "cluster not found",
	}
	body, _ := json.Marshal(resp)

	_, err := parseResponse[ClusterInfo](body)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cluster not found")
}

func TestClusterInfo_Struct(t *testing.T) {
	// 测试场景：验证 ClusterInfo 结构体序列化
	// 预期结果：JSON tag 正确（使用驼峰命名）

	info := ClusterInfo{
		ClusterID:   "BCS-K8S-00001",
		ClusterName: "test-cluster",
		Status:      "RUNNING",
		Provider:    "TKE",
		Region:      "ap-guangzhou",
	}

	data, err := json.Marshal(info)
	require.NoError(t, err)

	var parsed map[string]string
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	// 验证 JSON tag 使用驼峰命名
	assert.Equal(t, "BCS-K8S-00001", parsed["clusterID"])
	assert.Equal(t, "test-cluster", parsed["clusterName"])
	assert.Equal(t, "RUNNING", parsed["status"])
	assert.Equal(t, "TKE", parsed["provider"])
	assert.Equal(t, "ap-guangzhou", parsed["region"])
}

func TestConfig_Struct(t *testing.T) {
	// 测试场景：验证 Config 结构体
	// 预期结果：所有字段正确设置

	cfg := &Config{
		GatewayHost: "https://bcs-gateway.example.com",
		APIURL:      "https://bcs-api.example.com",
		Token:       "test-token",
		Timeout:     30 * time.Second,
		QPS:         100,
		Burst:       200,
	}

	assert.Equal(t, "https://bcs-gateway.example.com", cfg.GatewayHost)
	assert.Equal(t, "https://bcs-api.example.com", cfg.APIURL)
	assert.Equal(t, "test-token", cfg.Token)
	assert.Equal(t, 30*time.Second, cfg.Timeout)
	assert.Equal(t, float32(100), cfg.QPS)
	assert.Equal(t, 200, cfg.Burst)
}
