package hcm

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetBizCvm_Success(t *testing.T) {
	// 测试场景：按 HCM 主机 ID 查询业务下主机详情，应正确解析响应字段
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/213/cvms/cvm-hcm-001", r.URL.Path)

		resp := getBizCvmResp{
			Code: 0,
			Data: &CVMInfo{
				ID:                   "cvm-hcm-001",
				CloudID:              "ins-abcd1234",
				Name:                 "legacy-cvm",
				Status:               "RUNNING",
				Region:               "ap-shanghai",
				Zone:                 "ap-shanghai-2",
				PrivateIPv4Addresses: []string{"10.0.0.6"},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	cvm, err := client.GetBizCvm(context.Background(), 213, "cvm-hcm-001")
	require.NoError(t, err)
	require.NotNil(t, cvm)
	assert.Equal(t, "ins-abcd1234", cvm.CloudID)
	assert.Equal(t, "RUNNING", cvm.Status)
	assert.Equal(t, []string{"10.0.0.6"}, cvm.PrivateIPv4Addresses)
}

func TestGetBizCvm_HCMError_ShouldReturnError(t *testing.T) {
	// 测试场景：HCM 返回业务错误码时应返回错误
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := getBizCvmResp{Code: 404, Message: "cvm not found"}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	_, err := client.GetBizCvm(context.Background(), 213, "cvm-missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cvm not found")
}

func TestGetBizCvm_MissingID_ShouldReturnError(t *testing.T) {
	// 测试场景：未提供主机 ID 时应直接返回错误，不发起请求
	handler := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Fatal("should not send request when cvm id is missing")
	})

	client := newTestClient(t, handler)

	_, err := client.GetBizCvm(context.Background(), 213, "")
	require.Error(t, err)
}

func TestListBizCvms_ByCloudIDAndIP_Success(t *testing.T) {
	// 测试场景：按 cloud_id + 内网 IP 反查主机，应构造 in/json_contains 过滤条件
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/api/v1/cloud/bizs/213/cvms/list", r.URL.Path)

		var reqBody struct {
			Filter struct {
				Op    string `json:"op"`
				Rules []struct {
					Field string      `json:"field"`
					Op    string      `json:"op"`
					Value interface{} `json:"value"`
				} `json:"rules"`
			} `json:"filter"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		assert.Equal(t, "and", reqBody.Filter.Op)
		require.Len(t, reqBody.Filter.Rules, 2)
		assert.Equal(t, "cloud_id", reqBody.Filter.Rules[0].Field)
		assert.Equal(t, "in", reqBody.Filter.Rules[0].Op)
		assert.Equal(t, "private_ipv4_addresses", reqBody.Filter.Rules[1].Field)
		assert.Equal(t, "json_contains", reqBody.Filter.Rules[1].Op)

		resp := map[string]interface{}{
			"code":    0,
			"message": "",
			"data": map[string]interface{}{
				"count": 1,
				"details": []CVMInfo{{
					ID:                   "cvm-hcm-001",
					CloudID:              "ins-abcd1234",
					Status:               "RUNNING",
					PrivateIPv4Addresses: []string{"10.0.0.6"},
				}},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	cvms, err := client.ListBizCvms(context.Background(), 213, &ListBizCvmsReq{
		CloudIDs: []string{"ins-abcd1234"},
		IP:       "10.0.0.6",
	})
	require.NoError(t, err)
	require.Len(t, cvms, 1)
	assert.Equal(t, "ins-abcd1234", cvms[0].CloudID)
	assert.Equal(t, "cvm-hcm-001", cvms[0].ID)
}

func TestListBizCvms_WithAccountFilter(t *testing.T) {
	// 测试场景：提供云账号时应追加 account_id eq 过滤条件
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var reqBody struct {
			Filter struct {
				Rules []struct {
					Field string      `json:"field"`
					Op    string      `json:"op"`
					Value interface{} `json:"value"`
				} `json:"rules"`
			} `json:"filter"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&reqBody))
		require.Len(t, reqBody.Filter.Rules, 2)
		assert.Equal(t, "private_ipv4_addresses", reqBody.Filter.Rules[0].Field)
		assert.Equal(t, "account_id", reqBody.Filter.Rules[1].Field)
		assert.Equal(t, "eq", reqBody.Filter.Rules[1].Op)

		resp := map[string]interface{}{
			"code":    0,
			"message": "",
			"data":    map[string]interface{}{"count": 0, "details": []CVMInfo{}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})

	client := newTestClient(t, handler)

	cvms, err := client.ListBizCvms(context.Background(), 213, &ListBizCvmsReq{
		IP:        "10.0.0.6",
		AccountID: "acc-001",
	})
	require.NoError(t, err)
	assert.Empty(t, cvms)
}

func TestListBizCvms_MissingIdentifiers_ShouldReturnError(t *testing.T) {
	// 测试场景：cloud_id 与 IP 均未提供时应直接返回错误，不发起请求
	handler := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Fatal("should not send request when identifiers are missing")
	})

	client := newTestClient(t, handler)

	_, err := client.ListBizCvms(context.Background(), 213, &ListBizCvmsReq{})
	require.Error(t, err)

	_, err = client.ListBizCvms(context.Background(), 213, nil)
	require.Error(t, err)
}
