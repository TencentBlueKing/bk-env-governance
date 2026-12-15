package txcmdb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestAssetIDForIP(t *testing.T) {
	// 测试场景：IPv4 各段补齐三位，非法输入不得生成固资号。
	t.Parallel()
	assetID, err := AssetIDForIP("198.51.100.31")
	require.NoError(t, err)
	require.Equal(t, "TDKIEG198051100031", assetID)
	for _, ip := range []string{"", " ", "::1", "::ffff:198.51.100.31", "256.2.3.4", "1.2.3", "01.2.3.4", " 1.2.3.4"} {
		t.Run(ip, func(t *testing.T) {
			got, err := AssetIDForIP(ip)
			require.Error(t, err)
			require.Empty(t, got)
		})
	}
}

func TestQueryContainer(t *testing.T) {
	// 测试场景：按固资号精确查询，HTTPS 签名及内网 IPv4 列表与参考协议一致。
	t.Parallel()
	c := containerTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readContainerRequest(t, r, "/cmdb-service-federal-query/queryContainerByBaseCondition")
		require.Equal(t, map[string]any{"serverAssetId": map[string]any{
			"operator": "IN", "value": []any{"asset"},
		}}, body["condition"])
		require.Contains(t, body["resultColumn"], "innerServerIpv4")
		_, _ = w.Write([]byte(`{"code":"0","data":{"list":[{"serverId":9007199254740993,
			"serverAssetId":"asset","parentServerAssetId":"parent","innerServerIpv4":[
			{"ip":"10.2.3.4"},{"ip":"10.2.3.5"}],"serverIpv4":[{"ip":"1.1.1.1"}]}]}}`))
	}))
	var api ContainerClient = c
	got, err := api.QueryContainer(context.Background(), "asset")
	require.NoError(t, err)
	require.Equal(t, &Container{ServerID: 9007199254740993, AssetID: "asset",
		IPs: []string{"10.2.3.4", "10.2.3.5"}}, got)
}

func TestQueryContainerResponses(t *testing.T) {
	// 测试场景：空列表视为不存在，业务失败必须报错。
	t.Parallel()
	for _, response := range []string{`{"code":"1","data":{"list":[]}}`, `{"code":"0"}`, `not-json`} {
		got, err := containerResponseClient(t, response).QueryContainer(context.Background(), "asset")
		require.Error(t, err)
		require.Nil(t, got)
	}
	got, err := containerResponseClient(t, `{"code":"0","data":{"list":[]}}`).
		QueryContainer(context.Background(), "asset")
	require.NoError(t, err)
	require.Nil(t, got)
}

func TestQueryHostAsset(t *testing.T) {
	// 测试场景：serverIp IN 精确筛选且必须唯一返回有效固资号。
	t.Parallel()
	c := containerTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readContainerRequest(t, r, "/cmdb-service-federal-query/queryVirtualMachineByBaseCondition")
		require.Equal(t, map[string]any{"serverIp": map[string]any{
			"operator": "IN", "value": []any{"10.2.3.4"},
		}}, body["condition"])
		require.Equal(t, []any{"serverAssetId"}, body["resultColumn"])
		_, _ = w.Write([]byte(`{"code":"0","data":{"list":[{"serverAssetId":"parent"}]}}`))
	}))
	got, err := c.QueryHostAsset(context.Background(), "10.2.3.4")
	require.NoError(t, err)
	require.Equal(t, "parent", got)
	for _, response := range []string{
		`{"code":"0","data":{"list":[]}}`, `{"code":"0","data":{"list":[{"serverAssetId":""}]}}`,
		`{"code":"1","data":{"list":[{"serverAssetId":"parent"}]}}`,
		`{"code":"0","data":{"list":[{"serverAssetId":"a"},{"serverAssetId":"b"}]}}`,
	} {
		got, err := containerResponseClient(t, response).QueryHostAsset(context.Background(), "10.2.3.4")
		require.Error(t, err)
		require.Empty(t, got)
	}
}

func TestAddContainer(t *testing.T) {
	// 测试场景：创建字段及每行返回值对应参考协议，配置值由调用方传入。
	t.Parallel()
	c := containerTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := readContainerRequest(t, r, "/cmdb-service-container-domain/addContainer")
		require.Equal(t, "alice", body["operator"])
		require.NotEmpty(t, body["reason"])
		rows := body["data"].([]any)
		require.Len(t, rows, 1)
		row := rows[0].(map[string]any)
		_, err := uuid.Parse(row["uuid"].(string))
		require.NoError(t, err)
		_, err = time.Parse("2006-01-02", row["onshelfDate"].(string))
		require.NoError(t, err)
		delete(row, "uuid")
		delete(row, "onshelfDate")
		require.Equal(t, map[string]any{
			"serverTypeId": "18", "serverStatusId": "16", "serverSn": "assetSN", "serverAssetId": "asset",
			"raidId": float64(1), "parentServerAssetId": "parent", "alarmLevelId": "5", "assetTypeId": "1",
			"businessLevel3Id": float64(123), "classifyLevelId": "3", "importantLevelId": "2",
			"maintainer": "alice", "maintainerBak": "alice", "maintenanceDepartmentId": float64(7),
			"memo": "创建docker虚拟机", "containerModel": "model", "osKernelVersion": "kernel", "osName": "linux",
		}, row)
		_, _ = w.Write([]byte(`{"code":"0","data":{"errorRows":0,"result":[{"code":"0",
			"data":{"serverId":9007199254740993,"serverAssetId":"asset"}}]}}`))
	}))
	got, err := c.AddContainer(context.Background(), validAddContainerRequest())
	require.NoError(t, err)
	require.Equal(t, &Container{ServerID: 9007199254740993, AssetID: "asset"}, got)
}

func TestContainerWrites(t *testing.T) {
	// 测试场景：绑定、解绑和删除分别发送有范围的单条写入，禁止无条件解绑。
	t.Parallel()
	for _, operation := range containerWrites() {
		t.Run(operation.name, func(t *testing.T) {
			t.Parallel()
			c := containerTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := readContainerRequest(t, r, operation.path)
				require.Equal(t, "alice", body["operator"])
				require.NotEmpty(t, body["reason"])
				row := body[operation.key].([]any)[0].(map[string]any)
				_, err := uuid.Parse(row["uuid"].(string))
				require.NoError(t, err)
				delete(row, "uuid")
				require.Equal(t, operation.row, row)
				_, _ = w.Write([]byte(`{"code":"0","data":{"errorRows":0,"result":[{"code":"0"}]}}`))
			}))
			require.NoError(t, operation.call(c, context.Background()))
		})
	}
}

func TestContainerWriteResponses(t *testing.T) {
	// 测试场景：顶层成功不能掩盖批次或单行失败，写响应必须完整且类型正确。
	t.Parallel()
	calls := []func(*Client, context.Context) error{func(c *Client, ctx context.Context) error {
		_, err := c.AddContainer(ctx, validAddContainerRequest())
		return err
	}}
	for _, operation := range containerWrites() {
		calls = append(calls, operation.call)
	}
	for _, response := range []string{
		`{"code":"1","data":{"errorRows":0,"result":[{"code":"0"}]}}`,
		`{"code":"0","data":{"errorRows":1,"result":[{"code":"0"}]}}`,
		`{"code":"0","data":{"errorRows":0,"result":[]}}`,
		`{"code":"0","data":{"errorRows":0,"result":[{"code":"1"}]}}`,
	} {
		for _, call := range calls {
			require.Error(t, call(containerResponseClient(t, response), context.Background()))
		}
	}
}

func TestContainerTransportFailures(t *testing.T) {
	// 测试场景：HTTP 失败与取消不得伪装成不存在。
	t.Parallel()
	c := containerTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	_, err := c.QueryContainer(context.Background(), "asset")
	require.ErrorContains(t, err, "500")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = c.QueryContainer(ctx, "asset")
	require.ErrorIs(t, err, context.Canceled)
}

func containerTestClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	ts := httptest.NewTLSServer(handler)
	t.Cleanup(ts.Close)
	c := NewClient(Config{BaseURL: ts.URL, AppID: "app", AppKey: "secret-key"}, zap.NewNop())
	c.resty.SetTransport(ts.Client().Transport)
	return c
}

func containerResponseClient(t *testing.T, response string) *Client {
	t.Helper()
	return containerTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(response))
	}))
}

func readContainerRequest(t *testing.T, r *http.Request, path string) map[string]any {
	t.Helper()
	require.Equal(t, http.MethodPost, r.Method)
	require.Equal(t, path, r.URL.Path)
	require.Equal(t, "app", r.Header.Get("x-app-id"))
	require.Equal(t, "application/json;charset=utf-8", r.Header.Get("Content-Type"))
	require.NotEmpty(t, r.Header.Get("x-timestamp"))
	sum := sha256.Sum256([]byte(r.Header.Get("x-timestamp") + "secret-key"))
	require.Equal(t, hex.EncodeToString(sum[:]), r.Header.Get("x-signature"))
	var body map[string]any
	require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
	return body
}

func validAddContainerRequest() AddContainerRequest {
	return AddContainerRequest{AssetID: "asset", ParentAssetID: "parent", DeviceClass: "model", Operator: "alice",
		OSName: "linux", OSKernelVersion: "kernel", BusinessLevel3ID: 123, MaintenanceDepartmentID: 7}
}

func containerWrites() []struct {
	name, path, key string
	row             map[string]any
	call            func(*Client, context.Context) error
} {
	return []struct {
		name, path, key string
		row             map[string]any
		call            func(*Client, context.Context) error
	}{
		{"绑定", "/cmdb-service-network-domain/addIpv4EquipmentRelationForBG", "data",
			map[string]any{"assetId": []any{"asset"}, "ip": "10.2.3.4"},
			func(c *Client, ctx context.Context) error { return c.BindIPv4(ctx, "10.2.3.4", "asset", "alice") }},
		{"解绑", "/cmdb-service-network-domain/deleteIpv4EquipmentRelationForBG", "condition",
			map[string]any{"addressList": []any{"10.2.3.4"}, "assetIdList": []any{"asset"}, "ip": "10.2.3.4",
				"ipVersionEnum": "IPV4", "deviceType": "SERVER"},
			func(c *Client, ctx context.Context) error { return c.UnbindIPv4(ctx, "10.2.3.4", "asset", "alice") }},
		{"删除", "/cmdb-service-container-domain/deleteContainer", "condition",
			map[string]any{"serverId": float64(123), "serverAssetId": "asset"},
			func(c *Client, ctx context.Context) error { return c.DeleteContainer(ctx, 123, "asset", "alice") }},
	}
}
