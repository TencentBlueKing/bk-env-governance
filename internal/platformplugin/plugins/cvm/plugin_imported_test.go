package cvm

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// importedConfig 构造导入已有 CVM 的运行时配置（单台，按实例 ID）
func importedConfig() map[string]any {
	return map[string]any{
		"instance_type": string(types.InstanceTypeImported),
		"bk_biz_id":     "213",
		"account_id":    "acc-001",
		"region":        "ap-shanghai",
		"instance_ids":  "ins-abcd1234",
	}
}

// importedCVM 构造云上已存在的主机信息
func importedCVM(status string) hcm.CVMInfo {
	return seedCVM("ins-abcd1234", "10.0.0.6", status)
}

// seedCVM 构造指定实例 ID / 内网 IP / 状态的云上主机
func seedCVM(cloudID, ip, status string) hcm.CVMInfo {
	return hcm.CVMInfo{
		ID:                   "cvm-hcm-" + cloudID,
		CloudID:              cloudID,
		Name:                 "legacy-" + cloudID,
		Region:               "ap-shanghai",
		Zone:                 "ap-shanghai-2",
		Status:               status,
		AccountID:            "acc-001",
		PrivateIPv4Addresses: []string{ip},
	}
}

// outputField 从 ExecuteComponentResponse.Output 中提取字段
func outputField(t *testing.T, resp *plugin.ExecuteComponentResponse, key string) any {
	t.Helper()
	require.NotNil(t, resp.Output)
	structVal, ok := resp.Output.(interface{ AsMap() map[string]any })
	require.True(t, ok, "output should support AsMap")
	return structVal.AsMap()[key]
}

// outputSlice 提取数组型输出字段
func outputSlice(t *testing.T, resp *plugin.ExecuteComponentResponse, key string) []any {
	t.Helper()
	value := outputField(t, resp, key)
	if value == nil {
		return nil
	}
	items, ok := value.([]any)
	require.True(t, ok, "%s should be an array", key)
	return items
}

// outputStatusMessage 提取聚合状态的 message
func outputStatusMessage(t *testing.T, resp *plugin.ExecuteComponentResponse) string {
	t.Helper()
	status, ok := outputField(t, resp, "status").(map[string]any)
	require.True(t, ok, "status should be an object")
	message, _ := status["message"].(string)
	return message
}

// hostCloudIDs 从 hosts 明细中提取实例 ID
func hostCloudIDs(t *testing.T, resp *plugin.ExecuteComponentResponse) []string {
	t.Helper()
	ids := make([]string, 0)
	for _, item := range outputSlice(t, resp, "hosts") {
		host, ok := item.(map[string]any)
		require.True(t, ok, "host entry should be an object")
		cloudID, _ := host["cloud_id"].(string)
		ids = append(ids, cloudID)
	}
	return ids
}

// importedCreate 执行导入并返回响应
func importedCreate(t *testing.T, mock *mockHCMClient, config map[string]any) *plugin.ExecuteComponentResponse {
	t.Helper()
	output, err := newTestPlugin(mock).Create(context.Background(), config)
	require.NoError(t, err)
	resp, ok := output.(*plugin.ExecuteComponentResponse)
	require.True(t, ok)
	return resp
}

// ==================== Imported Create Tests ====================

func TestCreate_Imported_ByCloudID_Success(t *testing.T) {
	// 测试场景：按云主机实例 ID（cloud_id）导入运行中主机，应回填 ips/cloud_ids 并就绪
	mock := &mockHCMClient{
		listBizCvmsResp: []hcm.CVMInfo{importedCVM("RUNNING")},
	}

	resp := importedCreate(t, mock, importedConfig())
	assert.True(t, resp.Success)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, statusRunning, resp.ComponentPhase)

	assert.Equal(t, []any{"10.0.0.6"}, outputSlice(t, resp, "ips"))
	assert.Equal(t, []any{"ins-abcd1234"}, outputSlice(t, resp, "cloud_ids"))
	assert.Equal(t, []string{"ins-abcd1234"}, hostCloudIDs(t, resp))
	assert.Nil(t, outputField(t, resp, "missing_targets"), "全部找到时不应输出 missing_targets")
	assert.Nil(t, outputField(t, resp, "asset_ids"),
		"bk-hcm 业务主机接口不返回固资号，imported 不输出 asset_ids")

	// 查询请求应按 cloud_id + account_id 过滤，且不应提交申领工单
	require.NotNil(t, mock.lastListBizCvmsReq)
	assert.Equal(t, []string{"ins-abcd1234"}, mock.lastListBizCvmsReq.CloudIDs)
	assert.Equal(t, "acc-001", mock.lastListBizCvmsReq.AccountID)
	assert.EqualValues(t, 213, mock.lastListBizCvmsBkBizID)
	assert.Nil(t, mock.lastApplyReq)
}

func TestCreate_Imported_ByIP_Success(t *testing.T) {
	// 测试场景：仅填内网 IP 导入，应按 private_ipv4_addresses 反查成功
	mock := &mockHCMClient{
		listBizCvmsResp: []hcm.CVMInfo{importedCVM("RUNNING")},
	}

	config := importedConfig()
	delete(config, "instance_ids")
	config["ips"] = "10.0.0.6"

	resp := importedCreate(t, mock, config)
	assert.True(t, resp.ComponentReady)
	require.NotNil(t, mock.lastListBizCvmsReq)
	assert.Empty(t, mock.lastListBizCvmsReq.CloudIDs)
	assert.Equal(t, "10.0.0.6", mock.lastListBizCvmsReq.IP)
}

func TestCreate_Imported_MultipleByCloudIDs_Success(t *testing.T) {
	// 测试场景：一次导入 3 台主机，应聚合输出且仅发起一次 in 查询
	mock := &mockHCMClient{
		seedCVMs: []hcm.CVMInfo{
			seedCVM("ins-001", "10.0.0.1", "RUNNING"),
			seedCVM("ins-002", "10.0.0.2", "RUNNING"),
			seedCVM("ins-003", "10.0.0.3", "RUNNING"),
		},
	}

	config := importedConfig()
	config["instance_ids"] = "ins-001;ins-002;ins-003"

	resp := importedCreate(t, mock, config)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, statusRunning, resp.ComponentPhase)
	assert.Contains(t, outputStatusMessage(t, resp), "3 台")

	assert.ElementsMatch(t, []any{"ins-001", "ins-002", "ins-003"}, outputSlice(t, resp, "cloud_ids"))
	assert.ElementsMatch(t, []any{"10.0.0.1", "10.0.0.2", "10.0.0.3"}, outputSlice(t, resp, "ips"))
	assert.ElementsMatch(t, []string{"ins-001", "ins-002", "ins-003"}, hostCloudIDs(t, resp))

	assert.Len(t, mock.listBizCvmsReqs, 1, "多个实例 ID 应合并为一次 in 查询")
	assert.ElementsMatch(t, []string{"ins-001", "ins-002", "ins-003"}, mock.listBizCvmsReqs[0].CloudIDs)
}

func TestCreate_Imported_MultipleByIPs_Success(t *testing.T) {
	// 测试场景：按多个内网 IP 导入，json_contains 只支持单值，应逐个 IP 查询
	mock := &mockHCMClient{
		seedCVMs: []hcm.CVMInfo{
			seedCVM("ins-001", "10.0.0.1", "RUNNING"),
			seedCVM("ins-002", "10.0.0.2", "RUNNING"),
		},
	}

	config := importedConfig()
	delete(config, "instance_ids")
	config["ips"] = "10.0.0.1, 10.0.0.2"

	resp := importedCreate(t, mock, config)
	assert.True(t, resp.ComponentReady)
	assert.ElementsMatch(t, []any{"ins-001", "ins-002"}, outputSlice(t, resp, "cloud_ids"))

	require.Len(t, mock.listBizCvmsReqs, 2, "每个 IP 各查询一次")
	queriedIPs := []string{mock.listBizCvmsReqs[0].IP, mock.listBizCvmsReqs[1].IP}
	assert.ElementsMatch(t, []string{"10.0.0.1", "10.0.0.2"}, queriedIPs)
}

func TestCreate_Imported_PartiallyFound(t *testing.T) {
	// 测试场景：3 台中 1 台查不到。纳管已找到的主机即算成功（Running），
	// 未找到的标识作为提示写入 message 与 missing_targets，不阻塞部署任务。
	mock := &mockHCMClient{
		seedCVMs:     []hcm.CVMInfo{seedCVM("ins-001", "10.0.0.1", "RUNNING"), seedCVM("ins-002", "10.0.0.2", "RUNNING")},
		getBizCvmErr: fmt.Errorf("bk-hcm get cvm error (code=404): cvm not found"),
	}

	config := importedConfig()
	config["instance_ids"] = "ins-001 ins-002 ins-missing"

	resp := importedCreate(t, mock, config)
	assert.True(t, resp.Success)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, statusRunning, resp.ComponentPhase)

	assert.ElementsMatch(t, []any{"ins-001", "ins-002"}, outputSlice(t, resp, "cloud_ids"))
	assert.Equal(t, []any{"ins-missing"}, outputSlice(t, resp, "missing_targets"))
	assert.Contains(t, outputStatusMessage(t, resp), "ins-missing")
}

func TestCreate_Imported_AllInstanceIDsNotFound_StoresEntry(t *testing.T) {
	// 测试场景：实例 ID 全部未在 HCM 命中。部署成功，标识只出现在 missing_targets。
	mock := &mockHCMClient{
		seedCVMs:     []hcm.CVMInfo{},
		getBizCvmErr: fmt.Errorf("bk-hcm get cvm error (code=404): cvm not found"),
	}

	config := importedConfig()
	config["instance_ids"] = "ins-x,ins-y"

	svc := newTestPlugin(mock)
	resp := importedCreate(t, mock, config)
	assert.True(t, resp.Success)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, statusRunning, resp.ComponentPhase)
	assert.Empty(t, outputSlice(t, resp, "cloud_ids"))
	assert.Empty(t, outputSlice(t, resp, "ips"))
	assert.Empty(t, hostCloudIDs(t, resp))
	assert.ElementsMatch(t, []any{"ins-x", "ins-y"}, outputSlice(t, resp, "missing_targets"))
	assert.Contains(t, outputStatusMessage(t, resp), "已按录入保存")
	assert.Contains(t, outputStatusMessage(t, resp), "ins-x")
	assert.Contains(t, outputStatusMessage(t, resp), "ins-y")

	got, err := svc.Get(context.Background(), config)
	require.NoError(t, err)
	getResp, ok := got.(*plugin.ExecuteComponentResponse)
	require.True(t, ok)
	assert.True(t, getResp.ComponentReady)
	assert.ElementsMatch(t, []any{"ins-x", "ins-y"}, outputSlice(t, getResp, "missing_targets"))
}

func TestCreate_Imported_AllIPsNotFound_StoresEntry(t *testing.T) {
	// 测试场景：内网 IP 全部未命中。输出 ips 保持为空，IP 只写入 missing_targets。
	mock := &mockHCMClient{seedCVMs: []hcm.CVMInfo{}}

	config := importedConfig()
	delete(config, "instance_ids")
	config["ips"] = "198.51.100.27"

	resp := importedCreate(t, mock, config)
	assert.True(t, resp.ComponentReady)
	assert.Empty(t, outputSlice(t, resp, "ips"))
	assert.Empty(t, outputSlice(t, resp, "cloud_ids"))
	assert.Equal(t, []any{"198.51.100.27"}, outputSlice(t, resp, "missing_targets"))
}

func TestCreate_Imported_HCMListError_StillFails(t *testing.T) {
	// 测试场景：HCM 列表接口失败不是「未命中」，部署仍然失败。
	mock := &mockHCMClient{
		listBizCvmsErr: fmt.Errorf("hcm unavailable"),
	}

	config := importedConfig()
	config["instance_ids"] = "ins-x"

	_, err := newTestPlugin(mock).Create(context.Background(), config)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "已按录入保存")
}

func TestCreate_Imported_MixedStatus(t *testing.T) {
	// 测试场景：全部找到但有一台已关机。纳管关系已建立故仍为就绪 + Running，
	// 关机主机通过 message 与 hosts 明细暴露，不让组件整体显示异常。
	mock := &mockHCMClient{
		seedCVMs: []hcm.CVMInfo{
			seedCVM("ins-001", "10.0.0.1", "RUNNING"),
			seedCVM("ins-002", "10.0.0.2", "STOPPED"),
			seedCVM("ins-003", "10.0.0.3", "RUNNING"),
		},
	}

	config := importedConfig()
	config["instance_ids"] = "ins-001\nins-002\nins-003"

	resp := importedCreate(t, mock, config)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, statusRunning, resp.ComponentPhase)

	message := outputStatusMessage(t, resp)
	assert.Contains(t, message, "ins-002")
	assert.Contains(t, message, "STOPPED")
	assert.Nil(t, outputField(t, resp, "missing_targets"), "全部找到时不应有 missing_targets")

	// hosts 明细应逐台标注就绪情况，便于定位异常主机
	var stoppedReady, runningReady bool
	for _, item := range outputSlice(t, resp, "hosts") {
		host := item.(map[string]any)
		ready, _ := host["ready"].(bool)
		switch host["cloud_id"] {
		case "ins-002":
			stoppedReady = ready
			assert.Equal(t, "STOPPED", host["status"])
		case "ins-001":
			runningReady = ready
		}
	}
	assert.False(t, stoppedReady)
	assert.True(t, runningReady)
}

func TestCreate_Imported_PartiallyFoundWithAbnormalHost(t *testing.T) {
	// 测试场景：既有未找到的标识、已找到的里又有关机主机。
	// 两类问题都只写进状态信息，组件仍为就绪 + Running。
	mock := &mockHCMClient{
		seedCVMs:     []hcm.CVMInfo{seedCVM("ins-001", "10.0.0.1", "STOPPED")},
		getBizCvmErr: fmt.Errorf("bk-hcm get cvm error (code=404): cvm not found"),
	}

	config := importedConfig()
	config["instance_ids"] = "ins-001；ins-missing"

	resp := importedCreate(t, mock, config)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, statusRunning, resp.ComponentPhase)
	assert.Equal(t, []any{"ins-missing"}, outputSlice(t, resp, "missing_targets"))

	message := outputStatusMessage(t, resp)
	assert.Contains(t, message, "ins-missing", "未找到的标识应写入状态信息")
	assert.Contains(t, message, "STOPPED", "关机主机应写入状态信息")
}

func TestCreate_Imported_DuplicateTargetsDeduplicated(t *testing.T) {
	// 测试场景：重复填写同一实例 ID，应去重后只纳管一台
	mock := &mockHCMClient{
		seedCVMs: []hcm.CVMInfo{seedCVM("ins-001", "10.0.0.1", "RUNNING")},
	}

	config := importedConfig()
	config["instance_ids"] = "ins-001; ins-001"

	resp := importedCreate(t, mock, config)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, []any{"ins-001"}, outputSlice(t, resp, "cloud_ids"))
	assert.Len(t, hostCloudIDs(t, resp), 1)
	require.Len(t, mock.listBizCvmsReqs, 1)
	assert.Equal(t, []string{"ins-001"}, mock.listBizCvmsReqs[0].CloudIDs)
}

func TestParseImportedTargets(t *testing.T) {
	// 测试场景：标识分隔符解析——分号、逗号、空格、换行、制表符与中文全角标点，
	// 以及数组形态（数组元素内仍可再用分隔符）
	cases := []struct {
		name  string
		value any
		want  []string
	}{
		{"单值", "ins-001", []string{"ins-001"}},
		{"分号", "ins-001;ins-002", []string{"ins-001", "ins-002"}},
		{"逗号加空格", "ins-001, ins-002", []string{"ins-001", "ins-002"}},
		{"空格", "ins-001 ins-002", []string{"ins-001", "ins-002"}},
		{"换行与制表符", "ins-001\nins-002\tins-003", []string{"ins-001", "ins-002", "ins-003"}},
		{"中文全角标点", "ins-001；ins-002，ins-003", []string{"ins-001", "ins-002", "ins-003"}},
		{"混合分隔符与多余空白", " ins-001 ;; ins-002 ,\n ins-003 ", []string{"ins-001", "ins-002", "ins-003"}},
		{"字符串数组", []any{"ins-001", "ins-002"}, []string{"ins-001", "ins-002"}},
		{"数组元素内再分隔", []any{"ins-001;ins-002", "ins-003"}, []string{"ins-001", "ins-002", "ins-003"}},
		{"空字符串", "   ", []string{}},
		{"缺失字段", nil, []string{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, parseImportedTargets(tc.value))
		})
	}
}

func TestCreate_Imported_TooManyTargets(t *testing.T) {
	// 测试场景：超过单组件导入上限，应返回校验错误且不发起查询
	mock := &mockHCMClient{}

	targets := make([]string, 0, maxImportedCVMTargets+1)
	for i := 0; i <= maxImportedCVMTargets; i++ {
		targets = append(targets, fmt.Sprintf("ins-%03d", i))
	}
	config := importedConfig()
	config["instance_ids"] = strings.Join(targets, ";")

	_, err := newTestPlugin(mock).Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), fmt.Sprintf("%d", maxImportedCVMTargets))
	assert.Empty(t, mock.listBizCvmsReqs)
}

func TestCreate_Imported_InstanceIDsTakePrecedenceOverIPs(t *testing.T) {
	// 测试场景：实例 ID 与内网 IP 同时填写时，按二选一语义只使用实例 ID
	mock := &mockHCMClient{
		seedCVMs: []hcm.CVMInfo{seedCVM("ins-001", "10.0.0.1", "RUNNING")},
	}

	config := importedConfig()
	config["instance_ids"] = "ins-001"
	config["ips"] = "10.0.0.9"

	resp := importedCreate(t, mock, config)
	assert.True(t, resp.ComponentReady)
	require.Len(t, mock.listBizCvmsReqs, 1)
	assert.Equal(t, []string{"ins-001"}, mock.listBizCvmsReqs[0].CloudIDs)
	assert.Empty(t, mock.listBizCvmsReqs[0].IP, "填写实例 ID 时不应再按 IP 查询")
}

func TestCreate_Imported_FallbackToGetBizCvm(t *testing.T) {
	// 测试场景：按 cloud_id 反查不到时，应按 HCM 主机 ID 走 get_biz_cvm 兜底直查
	cvm := importedCVM("RUNNING")
	mock := &mockHCMClient{
		listBizCvmsResp: []hcm.CVMInfo{},
		getBizCvmResp:   &cvm,
	}

	config := importedConfig()
	config["instance_ids"] = "cvm-hcm-001"

	resp := importedCreate(t, mock, config)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, "cvm-hcm-001", mock.lastGetBizCvmID)
	assert.EqualValues(t, 213, mock.lastGetBizCvmBkBizID)
}

func TestCreate_Imported_NotFound(t *testing.T) {
	// 测试场景：list 反查与 get 兜底均查不到主机。部署成功，标识只写入 missing_targets。
	mock := &mockHCMClient{
		listBizCvmsResp: []hcm.CVMInfo{},
		getBizCvmErr:    fmt.Errorf("bk-hcm get cvm error (code=404): cvm not found"),
	}

	resp := importedCreate(t, mock, importedConfig())
	assert.True(t, resp.Success)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, statusRunning, resp.ComponentPhase)
	assert.Empty(t, outputSlice(t, resp, "cloud_ids"))
	assert.Empty(t, outputSlice(t, resp, "ips"))
	assert.Empty(t, outputSlice(t, resp, "hosts"))
	assert.ElementsMatch(t, []any{"ins-abcd1234"}, outputSlice(t, resp, "missing_targets"))
	assert.Contains(t, outputStatusMessage(t, resp), "已按录入保存")
}

func TestCreate_Imported_MissingIdentifier(t *testing.T) {
	// 测试场景：实例 ID 与内网 IP 均未填写，应返回校验错误
	p := newTestPlugin(&mockHCMClient{})

	config := importedConfig()
	delete(config, "instance_ids")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "instance_ids or ips is required")
}

func TestCreate_Imported_MissingBkBizID(t *testing.T) {
	// 测试场景：缺少 bk_biz_id，应返回校验错误
	p := newTestPlugin(&mockHCMClient{})

	config := importedConfig()
	delete(config, "bk_biz_id")

	_, err := p.Create(context.Background(), config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "bk_biz_id")
}

func TestCreate_Imported_QueryError(t *testing.T) {
	// 测试场景：HCM 列表查询失败，应返回内部错误
	p := newTestPlugin(&mockHCMClient{listBizCvmsErr: fmt.Errorf("hcm unavailable")})

	_, err := p.Create(context.Background(), importedConfig())
	assert.Error(t, err)
}

func TestCreate_Imported_CloudStatusStopped(t *testing.T) {
	// 测试场景：唯一一台主机已关机。纳管关系仍成立，故就绪 + Running，
	// 关机状态通过 message 与 hosts 明细体现
	mock := &mockHCMClient{
		listBizCvmsResp: []hcm.CVMInfo{importedCVM("STOPPED")},
	}

	resp := importedCreate(t, mock, importedConfig())
	assert.True(t, resp.Success)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, statusRunning, resp.ComponentPhase)
	assert.Contains(t, outputStatusMessage(t, resp), "STOPPED")

	host, ok := outputSlice(t, resp, "hosts")[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, host["ready"], "hosts 明细仍应逐台标注未就绪")
	assert.Equal(t, "STOPPED", host["status"])
}

func TestCreate_Imported_Recycling(t *testing.T) {
	// 测试场景：云上主机处于回收状态，message 透出回收状态但不阻塞纳管
	cvm := importedCVM("RUNNING")
	cvm.RecycleStatus = "recycling"
	mock := &mockHCMClient{listBizCvmsResp: []hcm.CVMInfo{cvm}}

	resp := importedCreate(t, mock, importedConfig())
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, statusRunning, resp.ComponentPhase)
	assert.Contains(t, outputStatusMessage(t, resp), "recycling")
}

// ==================== Imported Get Tests ====================

func TestGet_Imported_RequeriesCloud(t *testing.T) {
	// 测试场景：查询已导入 CVM 状态，不依赖工单 ID，直接按标识重新查询
	p := newTestPlugin(&mockHCMClient{
		listBizCvmsResp: []hcm.CVMInfo{importedCVM("RUNNING")},
	})

	output, err := p.Get(context.Background(), importedConfig())
	require.NoError(t, err)

	resp := output.(*plugin.ExecuteComponentResponse)
	assert.True(t, resp.ComponentReady)
	assert.Equal(t, statusRunning, resp.ComponentPhase)
}

func TestGet_Imported_RecoversMissingTarget(t *testing.T) {
	// 测试场景：上次未找到的主机在云上出现后，Get 重查应自动补齐并转为就绪
	mock := &mockHCMClient{
		seedCVMs: []hcm.CVMInfo{
			seedCVM("ins-001", "10.0.0.1", "RUNNING"),
			seedCVM("ins-002", "10.0.0.2", "RUNNING"),
		},
	}

	config := importedConfig()
	config["instance_ids"] = "ins-001;ins-002"

	output, err := newTestPlugin(mock).Get(context.Background(), config)
	require.NoError(t, err)

	resp := output.(*plugin.ExecuteComponentResponse)
	assert.True(t, resp.ComponentReady)
	assert.Nil(t, outputField(t, resp, "missing_targets"))
}

func TestGet_Imported_NotFound_StoresEntry(t *testing.T) {
	// 测试场景：HCM 没有对应主机时，Get 与 Create 一样按录入保存，已确认字段保持为空。
	svc := newTestPlugin(&mockHCMClient{
		listBizCvmsResp: []hcm.CVMInfo{},
		getBizCvmErr:    fmt.Errorf("bk-hcm get cvm error (code=404): cvm not found"),
	})

	got, err := svc.Get(context.Background(), importedConfig())
	require.NoError(t, err)
	resp, ok := got.(*plugin.ExecuteComponentResponse)
	require.True(t, ok)
	assert.True(t, resp.ComponentReady)
	assert.ElementsMatch(t, []any{"ins-abcd1234"}, outputSlice(t, resp, "missing_targets"))
	assert.Empty(t, outputSlice(t, resp, "cloud_ids"))
	assert.NotContains(t, outputSlice(t, resp, "cloud_ids"), "ins-abcd1234")
}

// ==================== Imported Delete Tests ====================

func TestDelete_Imported_DoesNotRecycle(t *testing.T) {
	// 测试场景：删除导入的 CVM，应仅解除纳管，不提交回收工单
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	output, err := p.Delete(context.Background(), importedConfig())
	require.NoError(t, err)

	resp := output.(*plugin.ExecuteComponentResponse)
	assert.True(t, resp.Success)
	assert.Equal(t, statusDeleted, resp.ComponentPhase)
	assert.Nil(t, mock.lastRecycleReq)
}

// ==================== Imported Template Tests ====================

func TestTemplate_ImportedInstanceType(t *testing.T) {
	// 测试场景：模板应声明 imported 实例类型及其生命周期
	p := newTestPlugin(&mockHCMClient{})

	tmpl := p.Template()
	imported, ok := tmpl.InstanceTypes[types.InstanceTypeImported]
	require.True(t, ok, "template should declare imported instance type")
	require.NotNil(t, imported.Lifecycle)
	assert.NotNil(t, imported.Lifecycle.Create)
	assert.NotNil(t, imported.Lifecycle.Get)
	assert.NotNil(t, imported.Lifecycle.Delete)
	assert.NotNil(t, imported.Lifecycle.HealthCheck)

	schema := imported.Lifecycle.Create.InputSchema
	properties, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, properties, "account_id", "导入表单不提供云账号选项（查询不限定账号）")
	assert.Contains(t, properties, "region")

	// 支持一次导入多台：单个文本域填写，多个标识用分隔符隔开
	for _, field := range []string{"instance_ids", "ips"} {
		spec, ok := properties[field].(map[string]any)
		require.True(t, ok, "%s 应声明为输入字段", field)
		assert.Equal(t, "string", spec["type"], "%s 应为文本域，多台用分隔符隔开", field)
		ui, ok := spec["ui:component"].(map[string]any)
		require.True(t, ok, "%s 应声明 ui:component", field)
		assert.Equal(t, "textarea", ui["type"], "%s 应渲染为文本域以便整列粘贴", field)
		assert.Contains(t, spec["description"], "分隔", "%s 说明应写明分隔方式", field)
	}
	assert.NotContains(t, properties, "instance_id", "单值字段已被数组字段取代")
	assert.NotContains(t, properties, "ip", "单值字段已被数组字段取代")

	required, ok := schema["required"].([]string)
	require.True(t, ok)
	assert.ElementsMatch(t, []string{"bk_biz_id", "region"}, required)
}

func TestTemplate_ImportedOutputSchema(t *testing.T) {
	// 测试场景：imported 输出 schema 声明批量纳管结果，且不含 asset_ids
	p := newTestPlugin(&mockHCMClient{})

	imported, ok := p.Template().InstanceTypes[types.InstanceTypeImported]
	require.True(t, ok)

	for name, schema := range map[string]map[string]any{
		"create": imported.Lifecycle.Create.OutputSchema,
		"get":    imported.Lifecycle.Get.OutputSchema,
	} {
		properties, ok := schema["properties"].(map[string]any)
		require.True(t, ok, "%s outputSchema 应声明 properties", name)
		for _, field := range []string{"cloud_ids", "ips", "hosts", "missing_targets", "status"} {
			assert.Contains(t, properties, field, "%s 应输出 %s", name, field)
		}
		assert.NotContains(t, properties, "asset_ids",
			"%s 不应声明 asset_ids（bk-hcm 业务主机接口不返回固资号）", name)
	}
}
