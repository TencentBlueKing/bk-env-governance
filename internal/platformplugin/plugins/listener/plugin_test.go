package listener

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
	createListenerID   string
	createListenerErr  error
	lastCreateListener *hcm.CreateListenerReq
	listLBResp         []hcm.LoadBalancerInfo
	listLBErr          error

	getListenerResp   *hcm.ListenerDetail
	getListenerErr    error
	getListenerCalls  int
	listListenersResp []hcm.ListenerInfo
	listListenersErr  error

	updateListenerErr  error
	lastUpdateListener *hcm.UpdateListenerReq

	createRulesTaskID string
	createRulesErr    error
	lastCreateRules   *hcm.BatchCreateRulesReq

	listRulesResp []hcm.ListenerRuleInfo
	listRulesErr  error

	updateRuleErr    error
	lastUpdateRule   *hcm.UpdateRuleReq
	lastUpdateRuleID string

	deleteRulesErr error
	deletedRuleIDs []string

	deleteListenerErr  error
	deletedListenerIDs []string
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
	return m.listLBResp, m.listLBErr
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
func (m *mockHCMClient) CreateTargetGroup(context.Context, int64, *hcm.CreateTargetGroupReq) ([]string, error) {
	return nil, nil
}
func (m *mockHCMClient) UpdateTargetGroup(context.Context, int64, string, *hcm.UpdateTargetGroupReq) error {
	return nil
}
func (m *mockHCMClient) GetTargetGroup(context.Context, int64, string) (*hcm.TargetGroupDetail, error) {
	return nil, nil
}
func (m *mockHCMClient) ListBizTargetGroups(context.Context, int64, string) ([]hcm.TargetGroupInfo, error) {
	return nil, nil
}
func (m *mockHCMClient) BatchDeleteTargetGroup(context.Context, int64, []string) error { return nil }
func (m *mockHCMClient) BatchCreateTargetGroupRS(context.Context, int64, *hcm.BatchCreateTargetGroupRSReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) BatchDeleteRS(context.Context, int64, []string) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateTargetGroupRSPort(context.Context, int64, string, *hcm.UpdateRSPortReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) UpdateTargetGroupRSWeight(context.Context, int64, *hcm.UpdateRSWeightReq) (string, error) {
	return "", nil
}
func (m *mockHCMClient) CreateBizListener(_ context.Context, _ int64, _ string, req *hcm.CreateListenerReq) (string, error) {
	m.lastCreateListener = req
	return m.createListenerID, m.createListenerErr
}
func (m *mockHCMClient) UpdateBizListener(_ context.Context, _ int64, _ string, req *hcm.UpdateListenerReq) error {
	m.lastUpdateListener = req
	return m.updateListenerErr
}
func (m *mockHCMClient) GetBizListener(_ context.Context, _ int64, _ string) (*hcm.ListenerDetail, error) {
	m.getListenerCalls++
	return m.getListenerResp, m.getListenerErr
}
func (m *mockHCMClient) ListBizListeners(context.Context, int64, string) ([]hcm.ListenerInfo, error) {
	return m.listListenersResp, m.listListenersErr
}
func (m *mockHCMClient) BatchDeleteListener(_ context.Context, _ int64, ids []string) (string, error) {
	m.deletedListenerIDs = ids
	return "", m.deleteListenerErr
}
func (m *mockHCMClient) BatchCreateTCloudRules(_ context.Context, _ int64, _ string, req *hcm.BatchCreateRulesReq) (string, error) {
	m.lastCreateRules = req
	return m.createRulesTaskID, m.createRulesErr
}
func (m *mockHCMClient) UpdateTCloudRule(_ context.Context, _ int64, _ string, ruleID string, req *hcm.UpdateRuleReq) error {
	m.lastUpdateRule = req
	m.lastUpdateRuleID = ruleID
	return m.updateRuleErr
}
func (m *mockHCMClient) ListTCloudBizListenerRules(_ context.Context, _ int64, _ string) ([]hcm.ListenerRuleInfo, error) {
	return m.listRulesResp, m.listRulesErr
}
func (m *mockHCMClient) BatchDeleteTCloudURLRule(_ context.Context, _ int64, _ string, ruleIDs []string) error {
	m.deletedRuleIDs = ruleIDs
	return m.deleteRulesErr
}

func (m *mockHCMClient) UpdateTargetGroupHealthCheck(_ context.Context, _ int64, _ string, _ map[string]any) error {
	return nil
}

func (m *mockHCMClient) ListTaskManagementStates(_ context.Context, _ int64, _ []string) ([]hcm.TaskManagementState, error) {
	return nil, nil
}

func newTestPlugin(mock *mockHCMClient) *listenerPlugin {
	p := New(mock, zap.NewNop())
	return p.(*listenerPlugin)
}

func TestListenerCreateInputSchema_ShouldExposeHelpfulDropdowns(t *testing.T) {
	schema := listenerCreateInputSchema()
	properties := schema["properties"].(map[string]interface{})

	targetGroupID := properties["target_group_id"].(map[string]interface{})
	assert.Equal(t, "默认可引用 TargetGroup 组件输出，也支持手动填写目标组 ID", targetGroupID["description"])
	assert.Equal(t, "请输入或引用目标组 ID", targetGroupID["ui:component"].(map[string]interface{})["placeholder"])

	protocol := properties["protocol"].(map[string]interface{})
	assert.Equal(t, "TCP", protocol["default"])
	assert.Equal(t, "select", protocol["ui:component"].(map[string]interface{})["name"])
	assert.Len(t, protocol["ui:component"].(map[string]interface{})["datasource"], 4)

	scheduler := properties["scheduler"].(map[string]interface{})
	assert.Equal(t, "WRR", scheduler["default"])
	assert.Equal(t, "select", scheduler["ui:component"].(map[string]interface{})["name"])
	assert.Len(t, scheduler["ui:component"].(map[string]interface{})["datasource"], 3)

	sessionType := properties["session_type"].(map[string]interface{})
	assert.Equal(t, "NORMAL", sessionType["default"])
	assert.Equal(t, "select", sessionType["ui:component"].(map[string]interface{})["name"])
	assert.Len(t, sessionType["ui:component"].(map[string]interface{})["datasource"], 2)

	certificate := properties["certificate"].(map[string]interface{})
	certProperties := certificate["properties"].(map[string]interface{})
	sslMode := certProperties["ssl_mode"].(map[string]interface{})
	assert.Equal(t, "UNIDIRECTIONAL", sslMode["default"])
	assert.Equal(t, "select", sslMode["ui:component"].(map[string]interface{})["name"])
}

func TestListenerCreateInputSchema_ShouldConfigureProtocolReactions(t *testing.T) {
	schema := listenerCreateInputSchema()
	properties := schema["properties"].(map[string]interface{})

	endPort := properties["end_port"].(map[string]interface{})
	endPortReactions := endPort["ui:reactions"].([]map[string]interface{})
	assert.Equal(t, "init", endPortReactions[0]["lifetime"])
	assert.Equal(t,
		"{{ $rootData.protocol === 'TCP' || $rootData.protocol === 'UDP' }}",
		endPortReactions[0]["if"],
	)
	assert.Equal(t, "protocol", endPortReactions[1]["source"])
	assert.Equal(t, "{{ $dep[0].value === 'TCP' || $dep[0].value === 'UDP' }}", endPortReactions[1]["if"])

	defaultDomain := properties["default_domain"].(map[string]interface{})
	defaultDomainReactions := defaultDomain["ui:reactions"].([]map[string]interface{})
	assert.Equal(t, "init", defaultDomainReactions[0]["lifetime"])
	assert.Equal(t,
		"{{ $rootData.protocol === 'HTTP' || $rootData.protocol === 'HTTPS' }}",
		defaultDomainReactions[0]["if"],
	)
	assert.Equal(t, "protocol", defaultDomainReactions[1]["source"])
	assert.Equal(t, "{{ $dep[0].value === 'HTTP' || $dep[0].value === 'HTTPS' }}", defaultDomainReactions[1]["if"])

	defaultURL := properties["default_url"].(map[string]interface{})
	defaultURLReactions := defaultURL["ui:reactions"].([]map[string]interface{})
	assert.Equal(t, "init", defaultURLReactions[0]["lifetime"])
	assert.Equal(t,
		"{{ $rootData.protocol === 'HTTP' || $rootData.protocol === 'HTTPS' }}",
		defaultURLReactions[0]["if"],
	)
	assert.Equal(t, "protocol", defaultURLReactions[1]["source"])
	assert.Equal(t, "{{ $dep[0].value === 'HTTP' || $dep[0].value === 'HTTPS' }}", defaultURLReactions[1]["if"])

	sniSwitch := properties["sni_switch"].(map[string]interface{})
	sniSwitchReactions := sniSwitch["ui:reactions"].([]map[string]interface{})
	assert.Equal(t, "init", sniSwitchReactions[0]["lifetime"])
	assert.Equal(t,
		"{{ $rootData.protocol === 'HTTPS' }}",
		sniSwitchReactions[0]["if"],
	)
	assert.Equal(t, "protocol", sniSwitchReactions[1]["source"])
	assert.Equal(t, "{{ $dep[0].value === 'HTTPS' }}", sniSwitchReactions[1]["if"])

	protocol := properties["protocol"].(map[string]interface{})
	protocolReactions := protocol["ui:reactions"].([]map[string]interface{})
	assert.Equal(t, "certificate", protocolReactions[0]["target"])
	assert.Equal(t, "{{ $self.value === 'HTTPS' }}", protocolReactions[0]["if"])

	certificate := properties["certificate"].(map[string]interface{})
	assert.Equal(t, "证书配置", certificate["title"])
	assert.NotNil(t, certificate["ui:group"])
	_, hasCertificateReactions := certificate["ui:reactions"]
	assert.False(t, hasCertificateReactions, "certificate visibility controlled by protocol active reaction")

	certProperties := certificate["properties"].(map[string]interface{})
	sslMode := certProperties["ssl_mode"].(map[string]interface{})
	assert.Equal(t, "UNIDIRECTIONAL", sslMode["default"])

	caCloudID := certProperties["ca_cloud_id"].(map[string]interface{})
	assert.Equal(t, "", caCloudID["default"])
	caCloudIDReactions := caCloudID["ui:reactions"].([]map[string]interface{})
	assert.Equal(t, "init", caCloudIDReactions[0]["lifetime"])
	assert.Equal(t,
		"{{ $rootData.certificate && $rootData.certificate.ssl_mode === 'MUTUAL' }}",
		caCloudIDReactions[0]["if"],
	)
	assert.Equal(t, "certificate.ssl_mode", caCloudIDReactions[1]["source"])
	assert.Equal(t, "{{ $dep[0].value === 'MUTUAL' }}", caCloudIDReactions[1]["if"])

	certCloudIDs := certProperties["cert_cloud_ids"].(map[string]interface{})
	assert.Equal(t, "string", certCloudIDs["type"])
	assert.Equal(t, "", certCloudIDs["default"])

	_, hasRules := properties["rules"]
	assert.False(t, hasRules)
}

func TestListenerUpdateInputSchema_ShouldNotExposeInternalIDs(t *testing.T) {
	schema := listenerUpdateInputSchema()
	properties := schema["properties"].(map[string]interface{})
	required := schema["required"].([]string)

	for _, field := range []string{"listener_id", "hcm_lb_id", "target_group_id"} {
		_, exists := properties[field]
		assert.False(t, exists, field)
		assert.NotContains(t, required, field)
	}
}

func TestListenerTemplate_ShouldNotExposeUpdateLifecycle(t *testing.T) {
	tmpl := listenerTemplate()
	assert.Equal(t, "component", tmpl.Layer)
	assert.Equal(t, "v1.2.2", tmpl.Version)
	managed := tmpl.InstanceTypes[types.InstanceTypeManaged]
	require.NotNil(t, managed)
	require.NotNil(t, managed.Lifecycle)
	assert.Nil(t, managed.Lifecycle.Update)
}

func TestListenerCreateInputSchema_ShouldUseBetterFieldOrderForHTTPS(t *testing.T) {
	schema := listenerCreateInputSchema()
	order := schema["ui:order"].([]string)

	assert.Equal(t, []string{
		"bk_biz_id",
		"hcm_lb_id",
		"target_group_id",
		"name",
		"protocol",
		"port",
		"end_port",
		"scheduler",
		"session_type",
		"session_expire",
		"default_domain",
		"default_url",
		"sni_switch",
		"certificate",
	}, order)
}

func validConfig() map[string]interface{} {
	return map[string]interface{}{
		"bk_biz_id":       float64(1068),
		"hcm_lb_id":       "lb-001",
		"listener_id":     "listener-001",
		"name":            "listener-demo",
		"protocol":        "HTTPS",
		"port":            float64(443),
		"scheduler":       "WRR",
		"session_type":    "NORMAL",
		"session_expire":  float64(30),
		"target_group_id": "tg-001",
		"default_domain":  "demo.example.com",
		"default_url":     "/",
		"certificate":     map[string]interface{}{"ssl_mode": "UNIDIRECTIONAL", "cert_cloud_ids": []interface{}{"cert-001"}},
		"rules": []interface{}{
			map[string]interface{}{"domain": "demo.example.com", "url": "/"},
		},
	}
}

func TestCreate_SuccessWithRules(t *testing.T) {
	mock := &mockHCMClient{
		createListenerID: "lbl-pp6vxa4m",
		listLBResp: []hcm.LoadBalancerInfo{
			{ID: "lb-001", Status: "1"},
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")

	result, err := p.Create(context.Background(), cfg)
	require.NoError(t, err)

	output := result.(*types.ListenerOutput)
	assert.Empty(t, output.ListenerID)
	assert.Equal(t, "lbl-pp6vxa4m", output.CloudID)
	assert.False(t, output.Status.Ready)
	require.NotNil(t, mock.lastCreateListener)
	assert.Equal(t, "tg-001", mock.lastCreateListener.TargetGroupID)
	assert.Equal(t, "demo.example.com", mock.lastCreateListener.Domain)
	assert.Equal(t, "/", mock.lastCreateListener.URL)
	assert.Nil(t, mock.lastCreateRules)
}

func TestCreate_ShouldRejectWhenLoadBalancerStatusNotReady(t *testing.T) {
	mock := &mockHCMClient{
		listLBResp: []hcm.LoadBalancerInfo{
			{ID: "lb-001", Status: "0"},
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")

	_, err := p.Create(context.Background(), cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "load balancer status must be 1")
	assert.Nil(t, mock.lastCreateListener)
}

func TestCreate_ShouldBeIdempotentWhenListenerIDAlreadyExists(t *testing.T) {
	mock := &mockHCMClient{
		listLBResp: []hcm.LoadBalancerInfo{
			{ID: "lb-001", Status: "0"},
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	cfg["cloud_id"] = "lbl-existing"

	result, err := p.Create(context.Background(), cfg)
	require.NoError(t, err)

	output := result.(*types.ListenerOutput)
	assert.Equal(t, "listener-001", output.ListenerID)
	assert.Equal(t, "lbl-existing", output.CloudID)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "pending", output.Status.Phase)
	assert.Nil(t, mock.lastCreateListener)
}

func TestGet_ShouldBeReadyWhenCloudIDMatchesAndBindingSuccessFromList(t *testing.T) {
	mock := &mockHCMClient{
		listListenersResp: []hcm.ListenerInfo{
			{
				ID:            "listener-001",
				CloudID:       "cloud-listener-001",
				Name:          "listener-demo",
				Protocol:      "HTTPS",
				Port:          443,
				TargetGroupID: "tg-001",
				BindingStatus: "success",
			},
		},
		getListenerResp: &hcm.ListenerDetail{
			ID:            "listener-001",
			CloudID:       "cloud-listener-001",
			Name:          "listener-detail",
			Protocol:      "HTTPS",
			Port:          443,
			TargetGroupID: "tg-001",
		},
		listRulesResp: []hcm.ListenerRuleInfo{
			{ID: "rule-001", Domain: "demo.example.com", URL: "/"},
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")
	cfg["cloud_id"] = "cloud-listener-001"

	result, err := p.Get(context.Background(), cfg)
	require.NoError(t, err)

	output := result.(*types.ListenerOutput)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "running", output.Status.Phase)
	assert.Equal(t, 1, output.RuleCount)
	assert.Equal(t, "listener-detail", output.Name)
	assert.Equal(t, "success", output.BindingStatus)
	assert.Equal(t, 1, mock.getListenerCalls)
}

func TestGet_ShouldResolveActualIDFromCloudID(t *testing.T) {
	mock := &mockHCMClient{
		listListenersResp: []hcm.ListenerInfo{
			{
				ID:            "listener-001",
				CloudID:       "lbl-pp6vxa4m",
				Name:          "listener-demo",
				Protocol:      "HTTPS",
				Port:          443,
				TargetGroupID: "tg-001",
				BindingStatus: "success",
			},
		},
		getListenerResp: &hcm.ListenerDetail{
			ID:            "listener-001",
			CloudID:       "lbl-pp6vxa4m",
			Name:          "listener-detail",
			Protocol:      "HTTPS",
			Port:          443,
			TargetGroupID: "tg-001",
		},
		listRulesResp: []hcm.ListenerRuleInfo{
			{ID: "rule-001", Domain: "demo.example.com", URL: "/"},
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")
	cfg["cloud_id"] = "lbl-pp6vxa4m"

	result, err := p.Get(context.Background(), cfg)
	require.NoError(t, err)

	output := result.(*types.ListenerOutput)
	assert.Equal(t, "listener-001", output.ListenerID)
	assert.Equal(t, "lbl-pp6vxa4m", output.CloudID)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "listener-detail", output.Name)
	assert.Equal(t, 1, mock.getListenerCalls)
}

func TestUpdate_ShouldReturnOperationNotSupported(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	_, err := p.Update(context.Background(), validConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "operation 'update' is not supported")
}

func TestDelete_Success(t *testing.T) {
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	_, err := p.Delete(context.Background(), validConfig())
	require.NoError(t, err)
	assert.Equal(t, []string{"listener-001"}, mock.deletedListenerIDs)
}

func TestDelete_ShouldResolveActualIDFromCloudID(t *testing.T) {
	mock := &mockHCMClient{
		listListenersResp: []hcm.ListenerInfo{
			{
				ID:            "listener-001",
				CloudID:       "lbl-pp6vxa4m",
				Name:          "listener-demo",
				Protocol:      "HTTPS",
				Port:          443,
				TargetGroupID: "tg-001",
			},
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")
	cfg["cloud_id"] = "lbl-pp6vxa4m"

	_, err := p.Delete(context.Background(), cfg)
	require.NoError(t, err)
	assert.Equal(t, []string{"listener-001"}, mock.deletedListenerIDs)
}

func TestDelete_ShouldSucceedWhenCloudIDNotFoundInList(t *testing.T) {
	// 测试场景：Delete 时 cloud_id 在负载均衡下找不到对应监听器，应视为已删除而静默成功（幂等）
	// 前置条件：监听器列表中不包含指定 cloud_id
	// 预期结果：返回 nil（不报错），且 BatchDeleteListener 不被调用
	mock := &mockHCMClient{
		listLBResp: []hcm.LoadBalancerInfo{
			{ID: "lb-001", Status: "1"},
		},
		listListenersResp: []hcm.ListenerInfo{
			{
				ID:      "listener-999",
				CloudID: "lbl-other",
			},
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")
	cfg["cloud_id"] = "lbl-already-deleted"

	_, err := p.Delete(context.Background(), cfg)
	require.NoError(t, err)
	assert.Empty(t, mock.deletedListenerIDs)
}

func TestDelete_ShouldFailWhenBothListenerIDAndCloudIDAreMissing(t *testing.T) {
	// 测试场景：Delete 时 listener_id 和 cloud_id 均缺失，应返回参数校验错误
	// 前置条件：rawConfig 不含 listener_id 且不含 cloud_id
	// 预期结果：返回 validation 错误
	mock := &mockHCMClient{}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")

	_, err := p.Delete(context.Background(), cfg)
	require.Error(t, err)
	assert.Empty(t, mock.deletedListenerIDs)
}

func TestGet_ShouldReturnPendingWhenCloudIDMissing(t *testing.T) {
	mock := &mockHCMClient{
		listListenersResp: []hcm.ListenerInfo{
			{
				ID:            "listener-001",
				Name:          "listener-demo",
				Protocol:      "HTTPS",
				Port:          443,
				EndPort:       0,
				Scheduler:     "WRR",
				TargetGroupID: "tg-001",
				BindingStatus: "binding",
			},
		},
		listRulesResp: []hcm.ListenerRuleInfo{
			{ID: "rule-001", Domain: "demo.example.com", URL: "/"},
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")

	result, err := p.Get(context.Background(), cfg)
	require.NoError(t, err)

	output := result.(*types.ListenerOutput)
	assert.Empty(t, output.ListenerID)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "pending", output.Status.Phase)
	assert.Zero(t, mock.getListenerCalls)
}

func TestGet_ShouldBeReadyForHTTPSWhenBindingStatusIsNotSuccess(t *testing.T) {
	mock := &mockHCMClient{
		listListenersResp: []hcm.ListenerInfo{
			{
				ID:            "listener-001",
				CloudID:       "lbl-pp6vxa4m",
				Name:          "listener-demo",
				Protocol:      "HTTPS",
				Port:          443,
				TargetGroupID: "tg-001",
				BindingStatus: "binding",
			},
		},
		getListenerResp: &hcm.ListenerDetail{
			ID:            "listener-001",
			CloudID:       "lbl-pp6vxa4m",
			Name:          "listener-detail",
			Protocol:      "HTTPS",
			Port:          443,
			TargetGroupID: "tg-001",
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")
	cfg["cloud_id"] = "lbl-pp6vxa4m"

	result, err := p.Get(context.Background(), cfg)
	require.NoError(t, err)

	output := result.(*types.ListenerOutput)
	assert.Equal(t, "listener-001", output.ListenerID)
	assert.Equal(t, "lbl-pp6vxa4m", output.CloudID)
	assert.Equal(t, "listener-detail", output.Name)
	assert.Equal(t, "binding", output.BindingStatus)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "running", output.Status.Phase)
	assert.Equal(t, 1, mock.getListenerCalls)
}

func TestGet_ShouldReturnPendingForTCPWhenBindingStatusIsNotSuccess(t *testing.T) {
	mock := &mockHCMClient{
		listListenersResp: []hcm.ListenerInfo{
			{
				ID:            "listener-001",
				CloudID:       "lbl-pp6vxa4m",
				Name:          "listener-demo",
				Protocol:      "TCP",
				Port:          443,
				TargetGroupID: "tg-001",
				BindingStatus: "binding",
			},
		},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")
	cfg["cloud_id"] = "lbl-pp6vxa4m"
	cfg["protocol"] = "TCP"

	result, err := p.Get(context.Background(), cfg)
	require.NoError(t, err)

	output := result.(*types.ListenerOutput)
	assert.Empty(t, output.ListenerID)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "pending", output.Status.Phase)
	assert.Zero(t, mock.getListenerCalls)
}

func TestGet_ShouldReturnPendingWhenListenerNotFoundYet(t *testing.T) {
	mock := &mockHCMClient{
		listListenersResp: []hcm.ListenerInfo{},
	}
	p := newTestPlugin(mock)

	cfg := validConfig()
	delete(cfg, "listener_id")

	result, err := p.Get(context.Background(), cfg)
	require.NoError(t, err)

	output := result.(*types.ListenerOutput)
	assert.Empty(t, output.ListenerID)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "pending", output.Status.Phase)
}

func TestBuildActionDebugInfo_ShouldResolveIDsFromOutputValues(t *testing.T) {
	cfg := validConfig()
	delete(cfg, "listener_id")
	delete(cfg, "hcm_lb_id")
	delete(cfg, "target_group_id")
	cfg["output_values"] = map[string]interface{}{
		"cloud_id":        "cloud-from-output",
		"hcm_lb_id":       "lb-from-output",
		"target_group_id": "tg-from-output",
	}

	var config types.ListenerConfig
	require.NoError(t, types.ParseConfig(cfg, &config))

	info := buildActionDebugInfo("update", cfg, &config)
	assert.Equal(t, "update", info.Action)
	assert.Equal(t, int64(1068), info.BkBizID)
	assert.Equal(t, "cloud-from-output", info.CloudID)
	assert.Equal(t, "lb-from-output", info.HCMLBID)
	assert.Equal(t, "tg-from-output", info.TargetGroupID)
	assert.True(t, info.HasOutputValues)
	assert.Equal(t, 1, info.RuleCount)
}

func TestBuildCreateListenerReq_ShouldOmitCertificateForTCP(t *testing.T) {
	req := buildCreateListenerReq(&types.ListenerConfig{
		Name:          "tcp-listener",
		Protocol:      "TCP",
		Port:          8001,
		EndPort:       8001,
		Scheduler:     "WRR",
		SessionType:   "NORMAL",
		SessionExpire: 30,
		TargetGroupID: "tg-001",
		Certificate: &types.ListenerCertConfig{
			SSLMode:      "MUTUAL",
			CertCloudIDs: []string{},
		},
	})

	require.NotNil(t, req)
	assert.Nil(t, req.Certificate)
	assert.Equal(t, 8001, req.Port)
	assert.Equal(t, 0, req.EndPort)
}

func TestBuildCreateListenerReq_ShouldKeepCertificateForHTTPS(t *testing.T) {
	req := buildCreateListenerReq(&types.ListenerConfig{
		Name:          "https-listener",
		Protocol:      "HTTPS",
		Port:          443,
		Scheduler:     "WRR",
		SessionType:   "NORMAL",
		SessionExpire: 30,
		TargetGroupID: "tg-001",
		Certificate: &types.ListenerCertConfig{
			SSLMode:      "MUTUAL",
			CertCloudIDs: []string{"cert-001"},
		},
	})

	require.NotNil(t, req)
	require.NotNil(t, req.Certificate)
	assert.Equal(t, "MUTUAL", req.Certificate.SSLMode)
	assert.Equal(t, []string{"cert-001"}, req.Certificate.CertCloudIDs)
}

func TestBuildCreateListenerReq_ShouldKeepEndPortWhenPortRangeUsed(t *testing.T) {
	req := buildCreateListenerReq(&types.ListenerConfig{
		Name:          "tcp-range-listener",
		Protocol:      "TCP",
		Port:          8001,
		EndPort:       8005,
		Scheduler:     "WRR",
		SessionType:   "NORMAL",
		SessionExpire: 0,
		TargetGroupID: "tg-001",
	})

	require.NotNil(t, req)
	assert.Equal(t, 8001, req.Port)
	assert.Equal(t, 8005, req.EndPort)
}

func TestBuildCreateListenerReq_ShouldDropEndPortForHTTP(t *testing.T) {
	req := buildCreateListenerReq(&types.ListenerConfig{
		Name:          "http-listener",
		Protocol:      "HTTP",
		Port:          80,
		EndPort:       8080,
		Scheduler:     "WRR",
		SessionType:   "NORMAL",
		SessionExpire: 30,
		TargetGroupID: "tg-001",
		DefaultDomain: "www.baidu.com",
		DefaultURL:    "/",
	})

	require.NotNil(t, req)
	assert.Equal(t, 80, req.Port)
	assert.Equal(t, 0, req.EndPort)
	assert.Equal(t, "www.baidu.com", req.Domain)
	assert.Equal(t, "/", req.URL)
}

func TestBuildCreateListenerReq_ShouldIgnoreRulesForHTTPS(t *testing.T) {
	req := buildCreateListenerReq(&types.ListenerConfig{
		Name:          "https-listener",
		Protocol:      "HTTPS",
		Port:          443,
		Scheduler:     "WRR",
		SessionType:   "NORMAL",
		SessionExpire: 30,
		TargetGroupID: "tg-001",
		DefaultDomain: "www.baidu.com",
		DefaultURL:    "/",
		Rules: []types.ListenerRuleConfig{
			{Domain: "other.example.com", URL: "/other"},
		},
		Certificate: &types.ListenerCertConfig{
			SSLMode:      "UNIDIRECTIONAL",
			CertCloudIDs: []string{"cert-001"},
		},
	})

	require.NotNil(t, req)
	assert.Equal(t, "www.baidu.com", req.Domain)
	assert.Equal(t, "/", req.URL)
	require.NotNil(t, req.Certificate)
	assert.Equal(t, []string{"cert-001"}, req.Certificate.CertCloudIDs)
}

func TestValidateCreateConfig_ShouldAllowZeroSessionExpire(t *testing.T) {
	cfg := &types.ListenerConfig{
		BkBizID:       1068,
		HCMLBID:       "lb-001",
		Name:          "listener-demo",
		Protocol:      "TCP",
		Port:          80,
		Scheduler:     "WRR",
		SessionType:   "NORMAL",
		SessionExpire: 0,
		TargetGroupID: "tg-001",
	}

	require.NoError(t, validateCreateConfig(cfg))
}
