package cvm

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
)

func TestCreate_Imported_CarrierHostFields(t *testing.T) {
	cvm := importedCVM("RUNNING")
	cvm.BkHostID = 9001
	cvm.BkCloudID = 3
	cvm.PrivateIPv4Addresses = []string{"10.0.0.6", "10.0.0.7"}
	resp := importedCreate(t, &mockHCMClient{listBizCvmsResp: []hcm.CVMInfo{cvm}}, importedConfig())

	assert.EqualValues(t, 213, outputField(t, resp, "bk_biz_id"))
	host := outputSlice(t, resp, "hosts")[0].(map[string]any)
	assert.EqualValues(t, 9001, host["bk_host_id"])
	assert.EqualValues(t, 3, host["bk_cloud_id"])
	assert.Equal(t, "10.0.0.6", host["ip"], "取首个内网 IPv4")
	assert.Equal(t, "ins-abcd1234", host["cloud_inst_id"])
	assert.Equal(t, "ins-abcd1234", host["cloud_id"], "保留原字段")
	assert.Equal(t, []any{"10.0.0.6", "10.0.0.7"}, host["ips"])
	assert.Equal(t, true, host["ready"])
}

func completedOrderMock() *mockHCMClient {
	a := seedCVM("ins-a", "198.51.100.20", "RUNNING")
	a.BkHostID = 11
	b := seedCVM("ins-b", "198.51.100.21", "RUNNING")
	b.BkHostID = 12
	return &mockHCMClient{
		listApplyOrdersResp: []hcm.BizApplyOrderInfo{{OrderID: 12345, Stage: "DONE", Status: "DONE"}},
		listDeviceApplyResp: []hcm.DeviceApplyInfo{
			{OrderID: 12345, AssetID: "asset-001", IP: "198.51.100.20"},
			{OrderID: 12345, AssetID: "asset-002", IP: "198.51.100.21"},
		},
		seedCVMs: []hcm.CVMInfo{a, b},
	}
}

func getCompleted(t *testing.T, mock *mockHCMClient) *plugin.ExecuteComponentResponse {
	t.Helper()
	out, err := newTestPlugin(mock).Get(context.Background(), map[string]any{
		"order_id": float64(12345), "order_status": "completed", "bk_biz_id": "213",
	})
	require.NoError(t, err)
	resp, ok := out.(*plugin.ExecuteComponentResponse)
	require.True(t, ok)
	require.True(t, resp.ComponentReady)
	return resp
}

func TestGet_Completed_CarrierHostFields(t *testing.T) {
	resp := getCompleted(t, completedOrderMock())
	assert.EqualValues(t, 213, outputField(t, resp, "bk_biz_id"))
	hosts := outputSlice(t, resp, "hosts")
	require.Len(t, hosts, 2)
	h := hosts[1].(map[string]any)
	assert.EqualValues(t, 12, h["bk_host_id"])
	assert.Equal(t, "198.51.100.21", h["ip"])
	assert.Equal(t, "ins-b", h["cloud_inst_id"])
	assert.Len(t, outputSlice(t, resp, "asset_ids"), 2, "保留原字段")
}

func TestGet_Completed_HostLookupFailureKeepsDelivery(t *testing.T) {
	mock := completedOrderMock()
	mock.listBizCvmsErr = errors.New("hcm down")
	resp := getCompleted(t, mock)
	assert.EqualValues(t, 213, outputField(t, resp, "bk_biz_id"))
	assert.Nil(t, outputField(t, resp, "hosts"), "反查失败时省略 hosts，不影响交付")
}

func TestOutputSchemas_CarrierHostFields(t *testing.T) {
	for name, schema := range map[string]map[string]any{
		"managed": buildCVMOutputSchema(), "imported": buildCVMImportedOutputSchema(),
	} {
		props := schema["properties"].(map[string]any)
		assert.Contains(t, props, "bk_biz_id", name)
		item := props["hosts"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)
		for _, key := range []string{"bk_host_id", "bk_cloud_id", "ip", "cloud_inst_id", "cloud_id"} {
			assert.Contains(t, item, key, name)
		}
	}
}
