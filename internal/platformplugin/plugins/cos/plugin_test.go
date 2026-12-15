package cos

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

type mockHCMClient struct {
	createCloudName string
	createErr       error
	listBuckets     []hcm.COSBucketInfo
	listErr         error
	deleteErr       error

	lastCreateReq *hcm.CreateCOSBucketReq
	lastListReq   *hcm.ListCOSBucketsReq
	lastDeleteReq *hcm.DeleteCOSBucketReq
}

func (m *mockHCMClient) CreateBizApplicationForCreateLoadBalancer(_ context.Context, _ *hcm.CreateCLBApplicationReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) GetApplication(_ context.Context, _ string) (*hcm.ApplicationDetail, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteLoadBalancer(_ context.Context, _ int64, _ []string) error {
	return nil
}
func (m *mockHCMClient) ListBizLoadBalancers(_ context.Context, _ int64, _ []string) ([]hcm.LoadBalancerInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListRegions(_ context.Context, _ string) ([]hcm.RegionInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListVpcs(_ context.Context, _ *hcm.ListVpcsReq) ([]hcm.VpcInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListSubnets(_ context.Context, _ *hcm.ListSubnetsReq) ([]hcm.SubnetInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListZones(_ context.Context, _ string) ([]hcm.ZoneInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListAccounts(_ context.Context, _ *hcm.ListAccountsReq) ([]hcm.AccountInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) CreateCOSBucket(_ context.Context, req *hcm.CreateCOSBucketReq) (string, error) {
	m.lastCreateReq = req
	return m.createCloudName, m.createErr
}
func (m *mockHCMClient) ListCOSBuckets(_ context.Context, req *hcm.ListCOSBucketsReq) ([]hcm.COSBucketInfo, error) {
	m.lastListReq = req
	return m.listBuckets, m.listErr
}
func (m *mockHCMClient) DeleteCOSBucket(_ context.Context, req *hcm.DeleteCOSBucketReq) error {
	m.lastDeleteReq = req
	return m.deleteErr
}
func (m *mockHCMClient) CreateCVMApplyOrder(_ context.Context, _ string, _ *hcm.CreateCVMApplyOrderReq) (*hcm.CreateCVMApplyOrderResp, error) {
	return nil, nil
}
func (m *mockHCMClient) CreateCVMRecycleOrder(_ context.Context, _ string, _ *hcm.CreateCVMRecycleOrderReq) (*hcm.CreateCVMRecycleOrderResp, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizApplyOrders(_ context.Context, _ string, _ *hcm.ListBizApplyOrdersReq) ([]hcm.BizApplyOrderInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListDeviceApply(_ context.Context, _ string, _ int) ([]hcm.DeviceApplyInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) GetBizCvm(_ context.Context, _ int64, _ string) (*hcm.CVMInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizCvms(_ context.Context, _ int64, _ *hcm.ListBizCvmsReq) ([]hcm.CVMInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) CreateTargetGroup(_ context.Context, _ int64, _ *hcm.CreateTargetGroupReq) ([]string, error) {
	return nil, nil
}
func (m *mockHCMClient) UpdateTargetGroup(_ context.Context, _ int64, _ string, _ *hcm.UpdateTargetGroupReq) error {
	return nil
}
func (m *mockHCMClient) GetTargetGroup(_ context.Context, _ int64, _ string) (*hcm.TargetGroupDetail, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizTargetGroups(_ context.Context, _ int64, _ string) ([]hcm.TargetGroupInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteTargetGroup(_ context.Context, _ int64, _ []string) error {
	return nil
}
func (m *mockHCMClient) BatchCreateTargetGroupRS(_ context.Context, _ int64, _ *hcm.BatchCreateTargetGroupRSReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) BatchDeleteRS(_ context.Context, _ int64, _ []string) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateTargetGroupRSPort(_ context.Context, _ int64, _ string, _ *hcm.UpdateRSPortReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateTargetGroupRSWeight(_ context.Context, _ int64, _ *hcm.UpdateRSWeightReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) CreateBizListener(_ context.Context, _ int64, _ string, _ *hcm.CreateListenerReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateBizListener(_ context.Context, _ int64, _ string, _ *hcm.UpdateListenerReq) error {
	return nil
}
func (m *mockHCMClient) GetBizListener(_ context.Context, _ int64, _ string) (*hcm.ListenerDetail, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizListeners(_ context.Context, _ int64, _ string) ([]hcm.ListenerInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteListener(_ context.Context, _ int64, _ []string) (string, error) {
	return "", nil
}
func (m *mockHCMClient) BatchCreateTCloudRules(_ context.Context, _ int64, _ string, _ *hcm.BatchCreateRulesReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateTCloudRule(_ context.Context, _ int64, _ string, _ string, _ *hcm.UpdateRuleReq) error {
	return nil
}
func (m *mockHCMClient) ListTCloudBizListenerRules(_ context.Context, _ int64, _ string) ([]hcm.ListenerRuleInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteTCloudURLRule(_ context.Context, _ int64, _ string, _ []string) error {
	return nil
}

func (m *mockHCMClient) UpdateTargetGroupHealthCheck(_ context.Context, _ int64, _ string, _ map[string]any) error {
	return nil
}

func (m *mockHCMClient) ListTaskManagementStates(_ context.Context, _ int64, _ []string) ([]hcm.TaskManagementState, error) {
	return nil, nil
}

func newTestPlugin(mock *mockHCMClient) *cosPlugin {
	p := New(mock, zap.NewNop())
	return p.(*cosPlugin)
}

// defaultConfig 模拟 handler 完成 EnrichConfig 之后交给插件的 config，
// 因此 manager / bak_manager 已由创建人补全。
func defaultConfig() map[string]interface{} {
	return map[string]interface{}{
		"bk_biz_id":   float64(213),
		"region":      "ap-guangzhou",
		"name":        "mybucket",
		"manager":     "testuser",
		"bak_manager": "testuser",
	}
}

// ==================== Create Tests ====================

func TestCreate_Success(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		createCloudName: "mybucket-1258344700",
	})

	output, err := p.Create(context.Background(), defaultConfig())
	require.NoError(t, err)

	cosOutput, ok := output.(*types.COSOutput)
	require.True(t, ok)
	assert.Equal(t, "mybucket-1258344700", cosOutput.CloudName)
	assert.Equal(t, "ap-guangzhou", cosOutput.Region)
	assert.False(t, cosOutput.Status.Ready)
	assert.Equal(t, "pending", cosOutput.Status.Phase)
}

func TestCreate_WithMAZ(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		createCloudName: "mybucket-1258344700",
	})

	config := defaultConfig()
	config["bucket_az_config"] = "MAZ"

	output, err := p.Create(context.Background(), config)
	require.NoError(t, err)

	cosOutput := output.(*types.COSOutput)
	assert.Equal(t, "mybucket-1258344700", cosOutput.CloudName)
	assert.False(t, cosOutput.Status.Ready)
}

func TestCreate_MissingBkBizID(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	_, err := p.Create(context.Background(), map[string]interface{}{
		"region": "ap-guangzhou",
		"name":   "mybucket",
	})
	assert.Error(t, err)
}

func TestCreate_MissingRegion(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	_, err := p.Create(context.Background(), map[string]interface{}{
		"bk_biz_id": float64(213),
		"name":      "mybucket",
	})
	assert.Error(t, err)
}

func TestCreate_MissingName(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	_, err := p.Create(context.Background(), map[string]interface{}{
		"bk_biz_id": float64(213),
		"region":    "ap-guangzhou",
	})
	assert.Error(t, err)
}

func TestCreate_MissingManager(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	_, err := p.Create(context.Background(), map[string]interface{}{
		"bk_biz_id": float64(213),
		"region":    "ap-guangzhou",
		"name":      "mybucket",
	})
	assert.Error(t, err, "manager 为空时应在插件层拦截，而非透传到 HCM 触发 required 校验失败")
}

func TestCreate_MissingBakManager(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	_, err := p.Create(context.Background(), map[string]interface{}{
		"bk_biz_id": float64(213),
		"region":    "ap-guangzhou",
		"name":      "mybucket",
		"manager":   "testuser",
	})
	assert.Error(t, err, "bak_manager 同为 HCM 必填字段，为空时应在插件层拦截")
}

func TestCreate_HCMError(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		createErr: fmt.Errorf("hcm unavailable"),
	})

	_, err := p.Create(context.Background(), defaultConfig())
	assert.Error(t, err)
}

// ==================== Get Tests ====================

func TestGet_BucketFound(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		listBuckets: []hcm.COSBucketInfo{
			{CloudName: "mybucket-1258344700", Region: "ap-guangzhou"},
			{CloudName: "other-bucket-1258344700", Region: "ap-guangzhou"},
		},
	})

	output, err := p.Get(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
	})
	require.NoError(t, err)

	cosOutput := output.(*types.COSOutput)
	assert.Equal(t, "mybucket-1258344700", cosOutput.CloudName)
	assert.True(t, cosOutput.Status.Ready)
	assert.Equal(t, "running", cosOutput.Status.Phase)
}

func TestGet_BucketNotFound(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		listBuckets: []hcm.COSBucketInfo{
			{CloudName: "other-bucket-1258344700", Region: "ap-guangzhou"},
		},
	})

	output, err := p.Get(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
	})
	require.NoError(t, err)

	cosOutput := output.(*types.COSOutput)
	assert.Equal(t, "mybucket-1258344700", cosOutput.CloudName)
	assert.False(t, cosOutput.Status.Ready)
	assert.Equal(t, "pending", cosOutput.Status.Phase)
}

func TestGet_NoCloudName(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	output, err := p.Get(context.Background(), map[string]interface{}{
		"bk_biz_id": float64(213),
		"region":    "ap-guangzhou",
	})
	require.NoError(t, err)

	cosOutput := output.(*types.COSOutput)
	assert.False(t, cosOutput.Status.Ready)
	assert.Equal(t, "pending", cosOutput.Status.Phase)
}

func TestGet_ListError(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		listErr: fmt.Errorf("list failed"),
	})

	_, err := p.Get(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
	})
	assert.Error(t, err)
}

// ==================== Delete Tests ====================

func TestDelete_Success(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
	})
	assert.NoError(t, err)
}

func TestDelete_MissingCloudName_SkipsCloudDelete(t *testing.T) {
	// managed 且 cloud_name 为空：说明云上 Bucket 未创建成功，跳过云删，直接成功
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	output, err := p.Delete(context.Background(), map[string]interface{}{
		"bk_biz_id": float64(213),
		"region":    "ap-guangzhou",
	})
	require.NoError(t, err)
	assert.Nil(t, output)
	assert.Nil(t, mock.lastDeleteReq, "cloud_name 为空时不应调用 HCM DeleteCOSBucket")
}

func TestDelete_HCMError(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		deleteErr: fmt.Errorf("hcm unavailable"),
	})

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
	})
	assert.Error(t, err)
}

// ==================== HealthCheck Tests ====================

func TestHealthCheck_Healthy(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		listBuckets: []hcm.COSBucketInfo{
			{CloudName: "mybucket-1258344700", Region: "ap-guangzhou"},
		},
	})

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
	})
	require.NoError(t, err)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
}

func TestHealthCheck_Unhealthy_NotFound(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		listBuckets: []hcm.COSBucketInfo{},
	})

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
	})
	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "unhealthy", result.Status)
}

func TestHealthCheck_Unhealthy_NoCloudName(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{})
	require.NoError(t, err)
	assert.False(t, result.Healthy)
}

func TestHealthCheck_ListError(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{
		listErr: fmt.Errorf("list failed"),
	})

	result, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
	})
	require.NoError(t, err)
	assert.False(t, result.Healthy)
	assert.Equal(t, "error", result.Status)
}

// ==================== Template Tests ====================

func TestTemplate_Metadata(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	tmpl := p.Template()
	assert.Equal(t, "cos", tmpl.Name)
	assert.Equal(t, "storage", tmpl.Category)
	assert.Equal(t, string(types.ComponentTypeCOS), tmpl.ComponentType)
	assert.Equal(t, "component", tmpl.Layer)
	assert.Equal(t, "v2.2.2", tmpl.Version)

	managed, ok := tmpl.InstanceTypes["managed"]
	require.True(t, ok)
	assert.NotNil(t, managed.Lifecycle.Create)
	assert.NotNil(t, managed.Lifecycle.Delete)
	assert.NotNil(t, managed.Lifecycle.Get)
	assert.NotNil(t, managed.Lifecycle.HealthCheck)
}

func TestCOSInputSchema_BkBizIDUsesHiddenBridgeField(t *testing.T) {
	schema := cosInputSchema()
	properties := schema["properties"].(map[string]interface{})
	bkBizID := properties["bk_biz_id"].(map[string]interface{})
	uiComponent := bkBizID["ui:component"].(map[string]interface{})
	uiProps := bkBizID["ui:props"].(map[string]interface{})
	reactions, ok := bkBizID["ui:reactions"].([]interface{})
	require.True(t, ok)
	require.NotEmpty(t, reactions)

	assert.Equal(t, false, uiProps["visible"])
	assert.Equal(t, true, uiComponent["disabled"])
	assert.Equal(
		t,
		"{{ $context.bkBizId }}",
		reactions[0].(map[string]interface{})["then"].(map[string]interface{})["state"].(map[string]interface{})["value"],
	)
}

// ==================== account_id 透传测试 ====================

func TestCreate_PropagatesAccountID(t *testing.T) {
	mock := &mockHCMClient{createCloudName: "mybucket-1258344700"}
	p := newTestPlugin(mock)

	config := defaultConfig()
	config["account_id"] = "0000002a"

	output, err := p.Create(context.Background(), config)
	require.NoError(t, err)

	require.NotNil(t, mock.lastCreateReq)
	assert.Equal(t, "0000002a", mock.lastCreateReq.AccountID)
	assert.Equal(t, "0000002a", output.(*types.COSOutput).AccountID)
}

func TestCreate_EmptyAccountIDLeavesReqEmpty(t *testing.T) {
	mock := &mockHCMClient{createCloudName: "mybucket-1258344700"}
	p := newTestPlugin(mock)

	_, err := p.Create(context.Background(), defaultConfig())
	require.NoError(t, err)

	require.NotNil(t, mock.lastCreateReq)
	// 插件层留空，由 HCM client 决定回退到配置默认账号
	assert.Empty(t, mock.lastCreateReq.AccountID)
}

func TestGet_PropagatesAccountID(t *testing.T) {
	mock := &mockHCMClient{
		listBuckets: []hcm.COSBucketInfo{{CloudName: "mybucket-1258344700", Region: "ap-guangzhou"}},
	}
	p := newTestPlugin(mock)

	_, err := p.Get(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
		"account_id": "0000002a",
	})
	require.NoError(t, err)

	require.NotNil(t, mock.lastListReq)
	assert.Equal(t, "0000002a", mock.lastListReq.AccountID)
}

func TestDelete_PropagatesAccountID(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	_, err := p.Delete(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
		"account_id": "0000002a",
	})
	require.NoError(t, err)

	require.NotNil(t, mock.lastDeleteReq)
	assert.Equal(t, "0000002a", mock.lastDeleteReq.AccountID)
}

func TestHealthCheck_PropagatesAccountID(t *testing.T) {
	mock := &mockHCMClient{
		listBuckets: []hcm.COSBucketInfo{{CloudName: "mybucket-1258344700", Region: "ap-guangzhou"}},
	}
	p := newTestPlugin(mock)

	_, err := p.HealthCheck(context.Background(), map[string]interface{}{
		"cloud_name": "mybucket-1258344700",
		"bk_biz_id":  float64(213),
		"region":     "ap-guangzhou",
		"account_id": "0000002a",
	})
	require.NoError(t, err)

	require.NotNil(t, mock.lastListReq)
	assert.Equal(t, "0000002a", mock.lastListReq.AccountID)
}

func TestCOSInputSchema_HasAccountField(t *testing.T) {
	schema := cosInputSchema()
	properties := schema["properties"].(map[string]interface{})
	account, ok := properties["account_id"].(map[string]interface{})
	require.True(t, ok, "account_id field should exist")

	uiComponent := account["ui:component"].(map[string]interface{})
	assert.Equal(t, "select", uiComponent["name"])
	remoteConfig := uiComponent["remoteConfig"].(map[string]interface{})
	assert.Contains(t, remoteConfig["url"], "/api/v1/plugin-resources/select/accounts")
}

// ==================== EnrichConfig ====================
//
// manager / bak_manager 是 HCM 创建 Bucket 的必填字段，但不暴露给用户填写，
// 由 handler 通过 ActionContext.Operator（组件创建人）注入。

func TestCOSPlugin_EnrichConfig_Create_InjectsManagerAndBakManager(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	config := map[string]interface{}{}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{Operator: "alice"})

	assert.Equal(t, "alice", config["manager"])
	assert.Equal(t, "alice", config["bak_manager"])
}

func TestCOSPlugin_EnrichConfig_Create_KeepsExplicitValues(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	config := map[string]interface{}{"manager": "bob", "bak_manager": "carol"}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{Operator: "alice"})

	assert.Equal(t, "bob", config["manager"])
	assert.Equal(t, "carol", config["bak_manager"])
}

func TestCOSPlugin_EnrichConfig_Create_EmptyOperatorLeavesConfigUntouched(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	config := map[string]interface{}{}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{Operator: ""})

	_, hasManager := config["manager"]
	_, hasBakManager := config["bak_manager"]
	assert.False(t, hasManager)
	assert.False(t, hasBakManager)
}

func TestCOSPlugin_EnrichConfig_NonCreateAction_NoOp(t *testing.T) {
	p := newTestPlugin(&mockHCMClient{})

	for _, action := range []types.ActionType{types.ActionUpdate, types.ActionDelete, types.ActionGet} {
		config := map[string]interface{}{}
		p.EnrichConfig(action, config, plugin.ActionContext{Operator: "alice"})

		assert.Empty(t, config, "action=%s 不应注入 manager 字段", action)
	}
}

func TestCreate_PropagatesManagerToHCMRequest(t *testing.T) {
	mock := &mockHCMClient{createCloudName: "mybucket-1258344700"}
	p := newTestPlugin(mock)

	config := map[string]interface{}{
		"bk_biz_id": float64(213),
		"region":    "ap-guangzhou",
		"name":      "mybucket",
	}
	p.EnrichConfig(types.ActionCreate, config, plugin.ActionContext{Operator: "alice"})

	_, err := p.Create(context.Background(), config)
	require.NoError(t, err)

	require.NotNil(t, mock.lastCreateReq)
	assert.Equal(t, "alice", mock.lastCreateReq.Manager)
	assert.Equal(t, "alice", mock.lastCreateReq.BakManager)
}

// ==================== Helper Tests ====================

func TestParseBkBizID(t *testing.T) {
	assert.Equal(t, int64(213), parseBkBizID(map[string]interface{}{"bk_biz_id": float64(213)}))
	assert.Equal(t, int64(213), parseBkBizID(map[string]interface{}{"bk_biz_id": int64(213)}))
	assert.Equal(t, int64(213), parseBkBizID(map[string]interface{}{"bk_biz_id": int(213)}))
	assert.Equal(t, int64(0), parseBkBizID(map[string]interface{}{}))
	assert.Equal(t, int64(0), parseBkBizID(map[string]interface{}{"bk_biz_id": "not-a-number"}))
}
