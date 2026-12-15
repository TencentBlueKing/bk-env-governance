// Package cmdb provides package functionality.
package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestClient_signAndRequest(t *testing.T) {
	var gotSig, gotTS, gotApp string
	var gotBody map[string]interface{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		gotApp = r.Header.Get("x-app-id")
		gotTS = r.Header.Get("x-timestamp")
		gotSig = r.Header.Get("x-signature")
		require.NotEmpty(t, gotTS)
		require.Len(t, gotSig, 64) // hex sha256

		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(
			`{"code":0,"message":"ok","data":{"list":[{"businessGroupId":"1",` +
				`"businessGroupName":"BG1"}],"scrollId":""}}`,
		))
	}))
	defer ts.Close()

	c := NewClient(&CMDBConfig{
		APIURL: ts.URL,
		AppID:  "aid",
		AppKey: "secret",
	}, zap.NewNop()).(*cmdbClient)

	raws, err := c.fetchPage(
		context.Background(),
		pathBusinessGroups,
		map[string]interface{}{},
		[]string{"businessGroupId"},
		10,
	)
	require.NoError(t, err)
	require.Len(t, raws, 1)
	require.Equal(t, "aid", gotApp)
	// 首屏必须发送 scrollId="0"，确保 CMDB 正确处理 condition 过滤
	require.Equal(t, "0", gotBody["scrollId"], "initial request must send scrollId=0")

	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(raws[0], &m))
	require.Equal(t, "BG1", m["businessGroupName"])
}

func TestClient_QueryBusinessDepartments_FilterConditionSent(t *testing.T) {
	var gotBody map[string]interface{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		_, _ = w.Write([]byte(
			`{"code":0,"message":"ok","data":{"list":[{"businessDepartmentId":"3",` +
				`"businessDepartmentName":"互动娱乐事业部"}],"scrollId":""}}`,
		))
	}))
	defer ts.Close()

	c := NewClient(&CMDBConfig{APIURL: ts.URL, AppID: "a", AppKey: "b", Timeout: 5 * time.Second}, zap.NewNop())
	depts, err := c.QueryBusinessDepartments(context.Background(), "互动娱乐事业部", "", 10)
	require.NoError(t, err)
	require.Len(t, depts, 1)
	require.Equal(t, "互动娱乐事业部", depts[0].Name)

	// 验证 condition 过滤条件已正确发送给 CMDB
	cond, ok := gotBody["condition"].(map[string]interface{})
	require.True(t, ok, "condition must be present in request body")
	nameFilter, ok := cond["businessDepartmentName"].(map[string]interface{})
	require.True(t, ok, "businessDepartmentName condition must be present")
	require.Equal(t, "IN", nameFilter["operator"])
	values, ok := nameFilter["value"].([]interface{})
	require.True(t, ok)
	require.Equal(t, "互动娱乐事业部", values[0])
	// 验证 scrollId 首屏为 "0"
	require.Equal(t, "0", gotBody["scrollId"])
}

func TestClient_QueryBusinessGroups(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(
			`{"code":0,"message":"ok","data":{"list":[{"businessGroupId":"x",` +
				`"businessGroupName":"Y"}],"scrollId":""}}`,
		))
	}))
	defer ts.Close()

	c := NewClient(&CMDBConfig{APIURL: ts.URL, AppID: "a", AppKey: "b", Timeout: 5 * time.Second}, zap.NewNop())
	groups, err := c.QueryBusinessGroups(context.Background())
	require.NoError(t, err)
	require.Len(t, groups, 1)
	require.Equal(t, "x", groups[0].ID)
	require.Equal(t, "Y", groups[0].Name)
}

func Test_decodeCMDBEnvelope_stringCode(t *testing.T) {
	data, err := decodeCMDBEnvelope([]byte(`{"code":"0","message":"ok","data":{"list":[],"scrollId":""}}`))
	require.NoError(t, err)
	require.Contains(t, string(data), `"list"`)
}

func TestClient_QueryBusinessLevel1_EmptyFilter(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(
			`{"code":0,"message":"ok","data":{"list":[{"businessLevel1Id":"b1",` +
				`"businessLevel1Name":"L1"}],"scrollId":""}}`,
		))
	}))
	defer ts.Close()

	c := NewClient(&CMDBConfig{APIURL: ts.URL, AppID: "a", AppKey: "b", Timeout: 5 * time.Second}, zap.NewNop())
	list, err := c.QueryBusinessLevel1(context.Background(), &BusinessLevel1Filter{}, 10)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, "b1", list[0].ID)
	require.Equal(t, "L1", list[0].Name)
}

func TestClient_SearchBusinesses_SendsBkapiAuthorizationAndPaging(t *testing.T) {
	var (
		gotAuthHeader string
		gotPath       string
		gotBody       map[string]interface{}
	)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthHeader = r.Header.Get("X-Bkapi-Authorization")
		gotPath = r.URL.Path
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		_, _ = w.Write([]byte(
			`{"result":true,"code":0,"message":"ok","data":{"count":1,"info":[` +
				`{"bk_biz_id":2,"bk_biz_name":"蓝鲸游戏","bk_biz_maintainer":"alice",` +
				`"bk_supplier_account":"0"}]}}`,
		))
	}))
	defer ts.Close()

	c := NewBKCMDBClient(&BKCMDBConfig{
		APIURL:            ts.URL,
		AppCode:           "app-code",
		AppSecret:         "app-secret",
		BkUsername:        "admin",
		BkSupplierAccount: "0",
		Timeout:           5 * time.Second,
	}, zap.NewNop())

	resp, err := c.SearchBusinesses(context.Background(), SearchBusinessesParams{
		Keyword: "蓝鲸",
		Start:   20,
		Limit:   50,
	})
	require.NoError(t, err)
	require.Equal(t, "/api/v3/biz/search/0", gotPath)
	require.NotEmpty(t, gotAuthHeader)
	require.Equal(t, float64(20), gotBody["page"].(map[string]interface{})["start"])
	require.Equal(t, float64(50), gotBody["page"].(map[string]interface{})["limit"])

	filter, ok := gotBody["biz_property_filter"].(map[string]interface{})
	require.True(t, ok)
	rules, ok := filter["rules"].([]interface{})
	require.True(t, ok)
	require.Len(t, rules, 1)
	require.Equal(t, "bk_biz_name", rules[0].(map[string]interface{})["field"])
	require.Equal(t, "contains", rules[0].(map[string]interface{})["operator"])

	require.Equal(t, int64(1), resp.Count)
	require.Len(t, resp.Businesses, 1)
	require.Equal(t, int64(2), resp.Businesses[0].BkBizID)
	require.Equal(t, "蓝鲸游戏", resp.Businesses[0].BkBizName)
}

func TestClient_SearchBusinesses_EmptyKeywordOmitsFilter(t *testing.T) {
	var gotBody map[string]interface{}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		_, _ = w.Write([]byte(`{"result":true,"code":0,"message":"ok","data":{"count":0,"info":[]}}`))
	}))
	defer ts.Close()

	c := NewBKCMDBClient(&BKCMDBConfig{
		APIURL:            ts.URL,
		AppCode:           "app-code",
		AppSecret:         "app-secret",
		BkUsername:        "admin",
		BkSupplierAccount: "0",
		Timeout:           5 * time.Second,
	}, zap.NewNop())

	_, err := c.SearchBusinesses(context.Background(), SearchBusinessesParams{
		Keyword: "   ",
		Start:   0,
		Limit:   0,
	})
	require.NoError(t, err)
	require.NotContains(t, gotBody, "biz_property_filter")
	require.Equal(t, float64(0), gotBody["page"].(map[string]interface{})["start"])
	require.Equal(t, float64(20), gotBody["page"].(map[string]interface{})["limit"])
}

func TestClient_SearchBusinesses_ByBkBizIDUsesPropertyFilter(t *testing.T) {
	var (
		gotAuthHeader string
		gotPath       string
		gotBody       map[string]interface{}
	)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthHeader = r.Header.Get("X-Bkapi-Authorization")
		gotPath = r.URL.Path
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotBody))
		_, _ = w.Write([]byte(
			`{"result":true,"code":0,"message":"ok","data":{"count":1,"info":[` +
				`{"bk_biz_id":42,"bk_biz_name":"蓝鲸平台","bk_biz_maintainer":"alice",` +
				`"bk_biz_productor":"bob","bk_biz_developer":"carol","bk_biz_tester":"dave",` +
				`"bk_supplier_account":"0"}]}}`,
		))
	}))
	defer ts.Close()

	c := NewBKCMDBClient(&BKCMDBConfig{
		APIURL:            ts.URL,
		AppCode:           "app-code",
		AppSecret:         "app-secret",
		BkUsername:        "admin",
		BkSupplierAccount: "0",
		Timeout:           5 * time.Second,
	}, zap.NewNop())

	resp, err := c.SearchBusinesses(context.Background(), SearchBusinessesParams{
		Start:   0,
		Limit:   1,
		BkBizID: 42,
	})
	require.NoError(t, err)
	require.Equal(t, "/api/v3/biz/search/0", gotPath)
	require.NotEmpty(t, gotAuthHeader)
	require.Equal(t, float64(0), gotBody["page"].(map[string]interface{})["start"])
	require.Equal(t, float64(1), gotBody["page"].(map[string]interface{})["limit"])
	filter, ok := gotBody["biz_property_filter"].(map[string]interface{})
	require.True(t, ok)
	rules, ok := filter["rules"].([]interface{})
	require.True(t, ok)
	require.Len(t, rules, 1)
	rule := rules[0].(map[string]interface{})
	require.Equal(t, "bk_biz_id", rule["field"])
	require.Equal(t, "equal", rule["operator"])
	require.Equal(t, float64(42), rule["value"])
	require.Equal(t, int64(1), resp.Count)
	require.Len(t, resp.Businesses, 1)
	require.Equal(t, int64(42), resp.Businesses[0].BkBizID)
	require.Equal(t, "alice", resp.Businesses[0].BkBizMaintainer)
}

func TestClient_errorCode(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":1,"message":"bad","data":null}`))
	}))
	defer ts.Close()

	c := NewClient(&CMDBConfig{APIURL: ts.URL, AppID: "a", AppKey: "b"}, zap.NewNop())
	_, err := c.QueryBusinessGroups(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "code=1")
}
