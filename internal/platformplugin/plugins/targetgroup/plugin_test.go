package targetgroup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/hcm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

type mockHCMClient struct {
	createTargetGroupIDs  []string
	createTargetGroupErr  error
	lastCreateTargetGroup *hcm.CreateTargetGroupReq
	createTargetGroupCall int

	createRSFlowID string
	createRSErr    error
	lastCreateRS   *hcm.BatchCreateTargetGroupRSReq

	getTargetGroupResp *hcm.TargetGroupDetail
	getTargetGroupErr  error

	listTargetGroupsResp []hcm.TargetGroupInfo
	listTargetGroupsErr  error

	updateTargetGroupErr  error
	lastUpdateTargetGroup *hcm.UpdateTargetGroupReq

	deleteRSTaskID string
	deleteRSErr    error
	deletedRSIDs   []string

	updatePortFlowID string
	updatePortErr    error
	lastUpdatePort   *hcm.UpdateRSPortReq

	updateWeightTaskID string
	updateWeightErr    error
	lastUpdateWeight   *hcm.UpdateRSWeightReq

	deleteTargetGroupErr error
	deletedTargetGroups  []string
}

func (m *mockHCMClient) CreateBizApplicationForCreateLoadBalancer(context.Context, *hcm.CreateCLBApplicationReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) CreateCVMApplyOrder(context.Context, string, *hcm.CreateCVMApplyOrderReq) (*hcm.CreateCVMApplyOrderResp, error) {
	return nil, nil
}
func (m *mockHCMClient) CreateCVMRecycleOrder(context.Context, string, *hcm.CreateCVMRecycleOrderReq) (*hcm.CreateCVMRecycleOrderResp, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizApplyOrders(context.Context, string, *hcm.ListBizApplyOrdersReq) ([]hcm.BizApplyOrderInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListDeviceApply(context.Context, string, int) ([]hcm.DeviceApplyInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) GetBizCvm(context.Context, int64, string) (*hcm.CVMInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizCvms(context.Context, int64, *hcm.ListBizCvmsReq) ([]hcm.CVMInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) GetApplication(context.Context, string) (*hcm.ApplicationDetail, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteLoadBalancer(context.Context, int64, []string) error { return nil }
func (m *mockHCMClient) ListBizLoadBalancers(context.Context, int64, []string) ([]hcm.LoadBalancerInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListRegions(context.Context, string) ([]hcm.RegionInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListVpcs(context.Context, *hcm.ListVpcsReq) ([]hcm.VpcInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListSubnets(context.Context, *hcm.ListSubnetsReq) ([]hcm.SubnetInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) ListZones(context.Context, string) ([]hcm.ZoneInfo, error) { return nil, nil }
func (m *mockHCMClient) ListAccounts(context.Context, *hcm.ListAccountsReq) ([]hcm.AccountInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) CreateCOSBucket(context.Context, *hcm.CreateCOSBucketReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) ListCOSBuckets(context.Context, *hcm.ListCOSBucketsReq) ([]hcm.COSBucketInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) DeleteCOSBucket(context.Context, *hcm.DeleteCOSBucketReq) error { return nil }
func (m *mockHCMClient) CreateTargetGroup(_ context.Context, _ int64, req *hcm.CreateTargetGroupReq) ([]string, error) {
	m.lastCreateTargetGroup = req
	m.createTargetGroupCall++
	return m.createTargetGroupIDs, m.createTargetGroupErr
}
func (m *mockHCMClient) UpdateTargetGroup(_ context.Context, _ int64, _ string, req *hcm.UpdateTargetGroupReq) error {
	m.lastUpdateTargetGroup = req
	return m.updateTargetGroupErr
}
func (m *mockHCMClient) GetTargetGroup(_ context.Context, _ int64, _ string) (*hcm.TargetGroupDetail, error) {
	return m.getTargetGroupResp, m.getTargetGroupErr
}
func (m *mockHCMClient) ListBizTargetGroups(context.Context, int64, string) ([]hcm.TargetGroupInfo, error) {
	return m.listTargetGroupsResp, m.listTargetGroupsErr
}
func (m *mockHCMClient) BatchDeleteTargetGroup(_ context.Context, _ int64, ids []string) error {
	m.deletedTargetGroups = ids
	return m.deleteTargetGroupErr
}
func (m *mockHCMClient) BatchCreateTargetGroupRS(_ context.Context, _ int64, req *hcm.BatchCreateTargetGroupRSReq) (string, error) {
	m.lastCreateRS = req
	return m.createRSFlowID, m.createRSErr
}
func (m *mockHCMClient) BatchDeleteRS(_ context.Context, _ int64, targetIDs []string) (string, error) {
	m.deletedRSIDs = targetIDs
	return m.deleteRSTaskID, m.deleteRSErr
}
func (m *mockHCMClient) UpdateTargetGroupRSPort(_ context.Context, _ int64, _ string, req *hcm.UpdateRSPortReq) (string, error) {
	m.lastUpdatePort = req
	return m.updatePortFlowID, m.updatePortErr
}
func (m *mockHCMClient) UpdateTargetGroupRSWeight(_ context.Context, _ int64, req *hcm.UpdateRSWeightReq) (string, error) {
	m.lastUpdateWeight = req
	return m.updateWeightTaskID, m.updateWeightErr
}
func (m *mockHCMClient) CreateBizListener(context.Context, int64, string, *hcm.CreateListenerReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateBizListener(context.Context, int64, string, *hcm.UpdateListenerReq) error {
	return nil
}
func (m *mockHCMClient) GetBizListener(context.Context, int64, string) (*hcm.ListenerDetail, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizListeners(context.Context, int64, string) ([]hcm.ListenerInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteListener(context.Context, int64, []string) (string, error) {
	return "", nil
}
func (m *mockHCMClient) BatchCreateTCloudRules(context.Context, int64, string, *hcm.BatchCreateRulesReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateTCloudRule(context.Context, int64, string, string, *hcm.UpdateRuleReq) error {
	return nil
}
func (m *mockHCMClient) ListTCloudBizListenerRules(context.Context, int64, string) ([]hcm.ListenerRuleInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteTCloudURLRule(context.Context, int64, string, []string) error {
	return nil
}

func (m *mockHCMClient) UpdateTargetGroupHealthCheck(context.Context, int64, string, map[string]any) error {
	return nil
}

func (m *mockHCMClient) ListTaskManagementStates(context.Context, int64, []string) ([]hcm.TaskManagementState, error) {
	return nil, nil
}

func newTestPlugin(mock *mockHCMClient) *targetGroupPlugin {
	p := New(mock, zap.NewNop())
	return p.(*targetGroupPlugin)
}

func TestTemplate_ShouldUseRegistrableTemplateName(t *testing.T) {
	tmpl := targetGroupTemplate()

	assert.Equal(t, "target-group", tmpl.Name)
	assert.Equal(t, string(types.ComponentTypeTargetGroup), tmpl.ComponentType)
	assert.Equal(t, "component", tmpl.Layer)
	assert.Equal(t, "v1.1.2", tmpl.Version)
}

func TestTargetGroupCreateInputSchema_ShouldExposeHelpfulDropdowns(t *testing.T) {
	schema := targetGroupCreateInputSchema()
	properties := schema["properties"].(map[string]interface{})

	region := properties["region"].(map[string]interface{})
	assert.Equal(t, "select", region["ui:component"].(map[string]interface{})["name"])
	assert.Equal(t, "请选择地域", region["ui:component"].(map[string]interface{})["placeholder"])

	cloudVpcID := properties["cloud_vpc_id"].(map[string]interface{})
	assert.Equal(t, "select", cloudVpcID["ui:component"].(map[string]interface{})["name"])
	assert.Equal(t, "请先选择地域", cloudVpcID["ui:component"].(map[string]interface{})["placeholder"])

	protocol := properties["protocol"].(map[string]interface{})
	assert.Equal(t, "TCP", protocol["default"])
	assert.Equal(t, "select", protocol["ui:component"].(map[string]interface{})["name"])
	assert.Len(t, protocol["ui:component"].(map[string]interface{})["datasource"], 4)

	rsList := properties["rs_list"].(map[string]interface{})
	rsProperties := rsList["items"].(map[string]interface{})["properties"].(map[string]interface{})
	instType := rsProperties["inst_type"].(map[string]interface{})
	assert.Equal(t, "select", instType["ui:component"].(map[string]interface{})["name"])
	assert.Len(t, instType["ui:component"].(map[string]interface{})["datasource"], 1)
}

func TestTargetGroupUpdateInputSchema_ShouldNotExposeTargetGroupID(t *testing.T) {
	schema := targetGroupUpdateInputSchema()
	properties := schema["properties"].(map[string]interface{})
	required := schema["required"].([]string)

	_, exists := properties["target_group_id"]
	assert.False(t, exists)
	assert.NotContains(t, required, "target_group_id")
}

func validConfig() map[string]interface{} {
	return map[string]interface{}{
		"bk_biz_id":       float64(1068),
		"name":            "tg-demo",
		"protocol":        "TCP",
		"port":            float64(8080),
		"region":          "ap-guangzhou",
		"cloud_vpc_id":    "vpc-001",
		"memo":            "demo",
		"target_group_id": "tg-001",
		"rs_list": []interface{}{
			map[string]interface{}{
				"inst_type":     "CVM",
				"cloud_inst_id": "ins-1",
				"ip":            "10.1.1.1",
				"port":          float64(8080),
				"weight":        float64(10),
			},
		},
	}
}

func TestCreate_Success(t *testing.T) {
	mock := &mockHCMClient{
		createTargetGroupIDs: []string{"tg-001"},
		createRSFlowID:       "flow-001",
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "target_group_id")

	result, err := p.Create(context.Background(), cfg)
	require.NoError(t, err)

	output, ok := result.(*types.TargetGroupOutput)
	require.True(t, ok)
	assert.Equal(t, "tg-001", output.TargetGroupID)
	assert.Equal(t, "flow-001", output.FlowID)
	assert.False(t, output.Status.Ready)
	require.NotNil(t, mock.lastCreateTargetGroup)
	require.NotNil(t, mock.lastCreateRS)
	assert.Equal(t, "tg-demo", mock.lastCreateTargetGroup.Name)
	assert.Equal(t, "ins-1", mock.lastCreateRS.TargetGroups[0].Targets[0].CloudInstID)
	assert.Equal(t, "10.1.1.1", mock.lastCreateRS.TargetGroups[0].Targets[0].IP)
}

func TestCreate_RSCreateFailed_ShouldReturnPartialOutput(t *testing.T) {
	// 测试场景：目标组已创建成功，但创建 RS 失败时应返回部分输出供重试复用。
	// 前置条件：CreateTargetGroup 成功返回目标组 ID，BatchCreateTargetGroupRS 返回错误。
	// 输入数据：带 1 个 RS 的合法目标组配置。
	// 预期结果：返回错误，同时 output 中包含 target_group_id，避免下次重试重新创建目标组。
	mock := &mockHCMClient{
		createTargetGroupIDs: []string{"tg-001"},
		createRSErr:          assert.AnError,
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "target_group_id")

	result, err := p.Create(context.Background(), cfg)
	require.Error(t, err)
	require.NotNil(t, result)

	output, ok := result.(*types.TargetGroupOutput)
	require.True(t, ok)
	assert.Equal(t, "tg-001", output.TargetGroupID)
	assert.Equal(t, "tg-demo", output.Name)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, targetGroupPhasePending, output.Status.Phase)
	assert.Contains(t, output.Status.Message, "RS")
	assert.Equal(t, 1, mock.createTargetGroupCall)
}

func TestCreate_RetryShouldReuseExistingTargetGroup(t *testing.T) {
	// 测试场景：首次创建后 RS 同步失败，重试时应复用已存在目标组而不是再次创建。
	// 前置条件：业务下已存在同名、同协议、同端口的目标组，且详情中的 region/VPC 与期望一致。
	// 输入数据：不带 target_group_id 的创建配置。
	// 预期结果：不再调用 CreateTargetGroup，而是直接对已存在目标组补齐 RS。
	mock := &mockHCMClient{
		listTargetGroupsResp: []hcm.TargetGroupInfo{
			{
				ID:       "tg-existing",
				Name:     "tg-demo",
				Protocol: "TCP",
				Port:     8080,
			},
		},
		getTargetGroupResp: &hcm.TargetGroupDetail{
			ID:         "tg-existing",
			CloudID:    "cloud-tg-existing",
			Name:       "tg-demo",
			Protocol:   "TCP",
			Port:       8080,
			Region:     "ap-guangzhou",
			CloudVpcID: "vpc-001",
		},
		createRSFlowID: "flow-retry",
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "target_group_id")

	result, err := p.Create(context.Background(), cfg)
	require.NoError(t, err)

	output, ok := result.(*types.TargetGroupOutput)
	require.True(t, ok)
	assert.Equal(t, "tg-existing", output.TargetGroupID)
	assert.Equal(t, "flow-retry", output.FlowID)
	assert.Equal(t, 0, mock.createTargetGroupCall)
	require.NotNil(t, mock.lastCreateRS)
	assert.Equal(t, "tg-existing", mock.lastCreateRS.TargetGroups[0].TargetGroupID)
	assert.Equal(t, "ins-1", mock.lastCreateRS.TargetGroups[0].Targets[0].CloudInstID)
}

func TestGet_ReadyWhenRSCountMatches(t *testing.T) {
	mock := &mockHCMClient{
		getTargetGroupResp: &hcm.TargetGroupDetail{
			ID:       "tg-001",
			CloudID:  "cloud-tg-001",
			Name:     "tg-demo",
			Protocol: "TCP",
			Port:     8080,
			TargetList: []hcm.TargetGroupTarget{
				{ID: "target-001", CloudInstID: "ins-1", Port: 8080, Weight: 10},
			},
		},
	}
	p := newTestPlugin(mock)

	result, err := p.Get(context.Background(), validConfig())
	require.NoError(t, err)

	output := result.(*types.TargetGroupOutput)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "running", output.Status.Phase)
	assert.Equal(t, 1, output.RSCount)
}

func TestUpdate_RSChangesShouldCallDiffOperations(t *testing.T) {
	mock := &mockHCMClient{
		getTargetGroupResp: &hcm.TargetGroupDetail{
			ID:         "tg-001",
			CloudID:    "cloud-tg-001",
			Name:       "tg-demo",
			Protocol:   "TCP",
			Port:       8080,
			Region:     "ap-guangzhou",
			CloudVpcID: "vpc-001",
			Memo:       "old",
			TargetList: []hcm.TargetGroupTarget{
				{ID: "target-001", CloudInstID: "ins-1", Port: 8081, Weight: 5},
				{ID: "target-002", CloudInstID: "ins-2", Port: 8080, Weight: 10},
			},
		},
		updatePortFlowID:   "flow-port",
		updateWeightTaskID: "task-weight",
		deleteRSTaskID:     "task-delete",
		createRSFlowID:     "flow-create",
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	cfg["memo"] = "new"
	cfg["rs_list"] = []interface{}{
		map[string]interface{}{
			"inst_type":     "CVM",
			"cloud_inst_id": "ins-1",
			"port":          float64(8080),
			"weight":        float64(10),
		},
		map[string]interface{}{
			"inst_type":     "CVM",
			"cloud_inst_id": "ins-3",
			"ip":            "10.1.1.3",
			"port":          float64(9090),
			"weight":        float64(20),
		},
	}

	result, err := p.Update(context.Background(), cfg)
	require.NoError(t, err)

	output := result.(*types.TargetGroupOutput)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "flow-create", output.FlowID)
	require.NotNil(t, mock.lastUpdateTargetGroup)
	assert.Equal(t, "new", mock.lastUpdateTargetGroup.Memo)
	assert.Equal(t, []string{"target-002"}, mock.deletedRSIDs)
	require.NotNil(t, mock.lastUpdatePort)
	assert.Equal(t, 8080, mock.lastUpdatePort.NewPort)
	require.NotNil(t, mock.lastUpdateWeight)
	assert.Equal(t, 10, mock.lastUpdateWeight.NewWeight)
	require.NotNil(t, mock.lastCreateRS)
	assert.Equal(t, "ins-3", mock.lastCreateRS.TargetGroups[0].Targets[0].CloudInstID)
	assert.Equal(t, "10.1.1.3", mock.lastCreateRS.TargetGroups[0].Targets[0].IP)
}

func TestUpdate_ShouldResolveTargetGroupIDFromOutputValues(t *testing.T) {
	mock := &mockHCMClient{
		getTargetGroupResp: &hcm.TargetGroupDetail{
			ID:         "tg-001",
			CloudID:    "cloud-tg-001",
			Name:       "tg-demo",
			Protocol:   "TCP",
			Port:       8080,
			Region:     "ap-guangzhou",
			CloudVpcID: "vpc-001",
			Memo:       "demo",
			TargetList: []hcm.TargetGroupTarget{
				{ID: "target-001", CloudInstID: "ins-1", Port: 8080, Weight: 10},
			},
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "target_group_id")
	cfg["output_values"] = map[string]interface{}{
		"target_group_id": "tg-001",
	}

	result, err := p.Update(context.Background(), cfg)
	require.NoError(t, err)

	output := result.(*types.TargetGroupOutput)
	assert.Equal(t, "tg-001", output.TargetGroupID)
}

func TestDelete_Success(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	_, err := p.Delete(context.Background(), validConfig())
	require.NoError(t, err)
	assert.Equal(t, []string{"tg-001"}, mock.deletedTargetGroups)
}
