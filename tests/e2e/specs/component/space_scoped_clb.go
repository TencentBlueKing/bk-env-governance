package component

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const (
	spaceScopedCLBTimeout      = 120 * time.Second
	spaceScopedCLBPollInterval = 2 * time.Second
)

// spaceScopedCLBFixture 准备 Mock HCM、CLB 模板与空间，返回可创建空间级托管 CLB 的上下文。
type spaceScopedCLBFixture struct {
	c          *client.Client
	ctx        context.Context
	mock       *setup.MockHCmServer
	templateID string
	spaceID    string
}

func newSpaceScopedCLBFixture(t testctx.T) *spaceScopedCLBFixture {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()
	mock := setup.CurrentMockHCmServer()
	if mock == nil {
		startMockHCmForDocker(t)
		mock = mockHCmServerInstance
	}
	require.NotNil(t, mock, "mock HCM server must be running")
	spaceID := cvmCreateSpace(t, c, ctx)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })
	return &spaceScopedCLBFixture{c: c, ctx: ctx, mock: mock, templateID: clbPolicyTemplateID(t, c, ctx), spaceID: spaceID}
}

// publicHTTPPolicies 空间级公共 HTTP-80 监听器及其默认规则。
func publicHTTPPolicies() map[string]interface{} {
	return map[string]interface{}{
		"listeners": []interface{}{map[string]interface{}{"protocol": "HTTP", "port": 80}},
		"rules": []interface{}{
			map[string]interface{}{"listener": "HTTP-80", "domain": "shared.example.com", "path": "/"},
		},
	}
}

// create 创建空间级托管公网 CLB；policies 为空时不声明策略。
func (f *spaceScopedCLBFixture) create(t testctx.T, policies map[string]interface{}) string {
	t.Helper()
	return f.createWith(t, nil, policies)
}

// createWith 创建空间级托管公网 CLB，extraInput 追加到基础配置。
func (f *spaceScopedCLBFixture) createWith(
	t testctx.T,
	extraInput map[string]interface{},
	policies map[string]interface{},
) string {
	t.Helper()
	inputConfig := map[string]interface{}{
		"bk_biz_id":            1,
		"region":               "ap-guangzhou",
		"load_balancer_type":   "OPEN",
		"cloud_vpc_id":         "vpc-e2e-shared",
		"internet_charge_type": "TRAFFIC_POSTPAID_BY_HOUR",
		"name":                 fmt.Sprintf("e2e-shared-%s", fixtures.RandomSuffix()[:8]),
	}
	for k, v := range extraInput {
		inputConfig[k] = v
	}
	payload := map[string]interface{}{
		"templateId":       f.templateID,
		"name":             fmt.Sprintf("shared_clb_%s", fixtures.RandomSuffix()[:8]),
		"displayName":      "E2E 空间级共享 CLB",
		"inputConfig":      inputConfig,
		"customAttributes": map[string]interface{}{"owner": "e2e"},
	}
	if len(policies) > 0 {
		payload["policies"] = policies
	}
	resp, err := f.c.Component.CreateSpaceScopedComponent(f.ctx, f.spaceID, payload)
	require.NoError(t, err)
	instance := dbmGetMap(t, resp.JSON, "instance")
	require.Empty(t, dbmGetStringOptional(instance, "environmentId"))
	if len(policies) > 0 {
		saved, ok := dbmGetMapOptional(instance, "policies")
		require.True(t, ok, "space-scoped create should persist policies")
		require.NotEmpty(t, saved["listeners"])
	}
	return dbmGetStringOptional(instance, "componentId")
}

func (f *spaceScopedCLBFixture) get(componentID string) (*client.Response, error) {
	return f.c.Component.GetSpaceScopedComponent(f.ctx, f.spaceID, componentID)
}

// deploy 触发空间级部署并等待部署任务成功，返回交付的 CLB cloud_id。
// 按任务等待而非组件状态：重新部署时组件在新任务开始前已处于 running。
func (f *spaceScopedCLBFixture) deploy(t testctx.T, componentID string) string {
	t.Helper()
	resp, err := f.c.Component.DeploySpaceScopedComponent(f.ctx, f.spaceID, componentID)
	require.NoError(t, err)
	taskID := dbmGetStringOptional(resp.JSON, "taskId")
	require.NotEmpty(t, taskID)
	dbmWaitForTaskSuccess(t, f.c, taskID, spaceScopedCLBTimeout)

	getResp, err := f.get(componentID)
	require.NoError(t, err)
	require.Equal(t, "running", dbmGetStringOptional(dbmGetMap(t, getResp.JSON, "instance"), "status"))
	cloudID := dbmGetStringOptional(dbmExtractOutputValues(t, f.c, componentID), "load_balancer_id")
	require.NotEmpty(t, cloudID, "deployed CLB should output load_balancer_id")
	return cloudID
}

// waitRemoved 等待空间级组件记录被删除（GET 返回 404）。
func (f *spaceScopedCLBFixture) waitRemoved(t testctx.T, componentID string) {
	t.Helper()
	deadline := time.Now().Add(spaceScopedCLBTimeout)
	for time.Now().Before(deadline) {
		resp, err := f.get(componentID)
		if err != nil && resp != nil && resp.StatusCode == http.StatusNotFound {
			return
		}
		require.NoError(t, err)
		inst := dbmGetMap(t, resp.JSON, "instance")
		if dbmGetStringOptional(inst, "status") == "failed" {
			t.Fatalf("space-scoped CLB destroy failed: %v", inst["statusMessage"])
		}
		time.Sleep(spaceScopedCLBPollInterval)
	}
	t.Fatalf("space-scoped component %s was not removed within %s", componentID, spaceScopedCLBTimeout)
}

// TestSpaceScopedCLB_DeployAndDestroy 覆盖空间级托管 CLB 闭环：带公共监听器创建 → 空间级部署交付 CLB 与监听器 →
// 删除走销毁任务，先回收监听器再删除 CLB，最后删除平台记录。
func TestSpaceScopedCLB_DeployAndDestroy(t testctx.T) {
	f := newSpaceScopedCLBFixture(t)
	targetGroupsBefore := f.mock.CLBTargetGroupCount()
	componentID := f.create(t, publicHTTPPolicies())
	cloudID := f.deploy(t, componentID)

	hcmID := "hcm-" + cloudID
	listeners := f.mock.CLBListeners(hcmID)
	require.Len(t, listeners, 1, "public HTTP-80 listener should be created on the shared CLB")
	assert.Equal(t, "HTTP", listeners[0].Protocol)
	require.Len(t, listeners[0].Rules, 1)
	assert.Equal(t, "shared.example.com", listeners[0].Rules[0].Domain)

	_, err := f.c.Component.DeleteSpaceScopedComponent(f.ctx, f.spaceID, componentID)
	require.NoError(t, err)
	f.waitRemoved(t, componentID)

	assert.False(t, f.mock.CLBInstanceExists(cloudID), "destroy task should delete the managed CLB")
	assert.Empty(t, f.mock.CLBListeners(hcmID), "listeners should be reclaimed before the CLB is deleted")
	assert.Equal(t, targetGroupsBefore, f.mock.CLBTargetGroupCount(), "target groups should be reclaimed")
}

// gamePortPolicies 两个从默认端口池分配端口的四层监听器，后端按 IP 挂载沙箱（ENI）。
func gamePortPolicies(dirBackends string) map[string]interface{} {
	return map[string]interface{}{
		"listeners": []interface{}{
			map[string]interface{}{"name": "dirsvr", "protocol": "TCP"},
			map[string]interface{}{"name": "gamesvr", "protocol": "TCP"},
		},
		"rules": []interface{}{
			map[string]interface{}{
				"listener": "dirsvr", "backend_type": "IP", "backends": dirBackends, "backend_port": 8201,
			},
			map[string]interface{}{
				"listener": "gamesvr", "backend_type": "IP",
				"backends": []interface{}{map[string]interface{}{"ip": "10.1.0.8", "port": 8101, "weight": 20}},
			},
		},
	}
}

func listenerByName(t testctx.T, listeners []setup.MockCLBListener, name string) setup.MockCLBListener {
	t.Helper()
	for _, l := range listeners {
		if l.Name == name {
			return l
		}
	}
	t.Fatalf("listener %s not found", name)
	return setup.MockCLBListener{}
}

// TestSpaceScopedCLB_DynamicPortsAndEniBackends 覆盖 CLB 端口池与沙箱 IP 后端：监听器省略端口时从默认端口池
// 按最小空闲端口分配并作为策略输出；ENI 后端按 IP 挂载；修改默认端口池与后端 IP 后重新部署，已分配端口不变；
// 销毁时回收监听器与目标组。
func TestSpaceScopedCLB_DynamicPortsAndEniBackends(t testctx.T) {
	f := newSpaceScopedCLBFixture(t)
	targetGroupsBefore := f.mock.CLBTargetGroupCount()
	componentID := f.createWith(t,
		map[string]interface{}{"default_port_range": map[string]interface{}{"min": 10000, "max": 10099}},
		gamePortPolicies("10.1.0.8,10.1.0.9"),
	)
	cloudID := f.deploy(t, componentID)
	hcmID := "hcm-" + cloudID

	listeners := f.mock.CLBListeners(hcmID)
	require.Len(t, listeners, 2)
	dir := listenerByName(t, listeners, "bkenv-"+componentID+"-dirsvr")
	game := listenerByName(t, listeners, "bkenv-"+componentID+"-gamesvr")
	assert.Equal(t, 10000, dir.Port, "按身份键顺序从默认端口池分配最小空闲端口")
	assert.Equal(t, 10001, game.Port)
	assert.Equal(t, []string{"ENI/10.1.0.8:8201:10", "ENI/10.1.0.9:8201:10"}, clbPolicyTargets(f.mock, dir.TargetGroupID))
	assert.Equal(t, []string{"ENI/10.1.0.8:8101:20"}, clbPolicyTargets(f.mock, game.TargetGroupID))

	policiesOut := dbmGetMap(t, dbmExtractOutputValues(t, f.c, componentID), "policies")
	assert.Equal(t, 10000, clbListenerPortOutput(t, policiesOut, "dirsvr"), "分配的端口作为策略输出供下游引用")
	assert.Equal(t, 10001, clbListenerPortOutput(t, policiesOut, "gamesvr"))

	t.Run("RedeployUnchangedKeepsSubResources", func(t testctx.T) {
		// 无变更重新部署须保留全部子资源：不能把输出中的策略状态当作声明而删除监听器；
		// bk-hcm 对 ENI 后端只回填 ip（private_ip_address 为空），须识别已挂载的后端，不重复提交（has exist）。
		redeployedID := f.deploy(t, componentID)
		require.Equal(t, cloudID, redeployedID, "无变更重新部署不重新交付 CLB")
		listeners := f.mock.CLBListeners(hcmID)
		require.Len(t, listeners, 2, "无变更重新部署不增删监听器")
		dir := listenerByName(t, listeners, "bkenv-"+componentID+"-dirsvr")
		game := listenerByName(t, listeners, "bkenv-"+componentID+"-gamesvr")
		assert.Equal(t, []string{"ENI/10.1.0.8:8201:10", "ENI/10.1.0.9:8201:10"}, clbPolicyTargets(f.mock, dir.TargetGroupID))
		assert.Equal(t, []string{"ENI/10.1.0.8:8101:20"}, clbPolicyTargets(f.mock, game.TargetGroupID))
	})

	t.Run("RedeployKeepsAllocatedPorts", func(t testctx.T) {
		_, err := f.c.Component.UpdateSpaceScopedComponent(f.ctx, f.spaceID, componentID, map[string]interface{}{
			"inputConfig": func() map[string]interface{} {
				in := dbmGetMap(t, dbmGetMap(t, mustGet(t, f, componentID), "instance"), "inputConfig")
				in["default_port_range"] = map[string]interface{}{"min": 20000, "max": 20099}
				return in
			}(),
			"policies": gamePortPolicies("10.1.0.9,10.1.0.10"),
		})
		require.NoError(t, err)
		f.deploy(t, componentID)

		listeners := f.mock.CLBListeners(hcmID)
		require.Len(t, listeners, 2)
		dir := listenerByName(t, listeners, "bkenv-"+componentID+"-dirsvr")
		assert.Equal(t, 10000, dir.Port, "修改默认端口池不影响已分配端口")
		assert.Equal(t, []string{"ENI/10.1.0.10:8201:10", "ENI/10.1.0.9:8201:10"},
			clbPolicyTargets(f.mock, dir.TargetGroupID), "沙箱 IP 变化时按 IP 增删后端")
	})

	_, err := f.c.Component.DeleteSpaceScopedComponent(f.ctx, f.spaceID, componentID)
	require.NoError(t, err)
	f.waitRemoved(t, componentID)
	assert.Empty(t, f.mock.CLBListeners(hcmID))
	assert.Equal(t, targetGroupsBefore, f.mock.CLBTargetGroupCount(), "target groups should be reclaimed")
}

func mustGet(t testctx.T, f *spaceScopedCLBFixture, componentID string) map[string]interface{} {
	t.Helper()
	resp, err := f.get(componentID)
	require.NoError(t, err)
	return resp.JSON
}

// TestSpaceScopedCLB_SkipCleanupKeepsCloudResource 验证 skipCleanup 只删除平台记录，云上 CLB 保留。
// 不声明策略：保留下来的云资源位于共享 mock 中，不能残留监听器与目标组影响其他用例。
func TestSpaceScopedCLB_SkipCleanupKeepsCloudResource(t testctx.T) {
	f := newSpaceScopedCLBFixture(t)
	componentID := f.create(t, nil)
	cloudID := f.deploy(t, componentID)

	_, err := f.c.Component.DeleteSpaceScopedComponentSkipCleanup(f.ctx, f.spaceID, componentID)
	require.NoError(t, err)

	resp, err := f.get(componentID)
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.True(t, f.mock.CLBInstanceExists(cloudID), "skipCleanup must not delete the cloud CLB")
}

// TestSpaceScopedCLB_UndeployedDeleteAndInstanceAPIRejected 验证未部署的空间级组件直接删除记录，
// 且通用 DeleteInstance 拒绝删除空间级组件。
func TestSpaceScopedCLB_UndeployedDeleteAndInstanceAPIRejected(t testctx.T) {
	f := newSpaceScopedCLBFixture(t)
	componentID := f.create(t, publicHTTPPolicies())

	_, err := f.c.Component.DeleteInstance(f.ctx, componentID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "CMP-CONF-009")

	_, err = f.c.Component.DeleteSpaceScopedComponent(f.ctx, f.spaceID, componentID)
	require.NoError(t, err)
	getResp, err := f.get(componentID)
	require.Error(t, err)
	require.Equal(t, http.StatusNotFound, getResp.StatusCode)
}

// TestSpaceScopedCLB_PoliciesRejectEnvironmentReference 验证空间级组件的策略不能引用环境内组件。
func TestSpaceScopedCLB_PoliciesRejectEnvironmentReference(t testctx.T) {
	f := newSpaceScopedCLBFixture(t)

	resp, err := f.c.Component.CreateSpaceScopedComponent(f.ctx, f.spaceID, map[string]interface{}{
		"templateId": f.templateID,
		"name":       fmt.Sprintf("shared_clb_ref_%s", fixtures.RandomSuffix()[:8]),
		"inputConfig": map[string]interface{}{
			"bk_biz_id": 1, "region": "ap-guangzhou", "load_balancer_type": "OPEN",
			"cloud_vpc_id": "vpc-e2e-shared", "internet_charge_type": "TRAFFIC_POSTPAID_BY_HOUR", "name": "e2e-ref",
		},
		"policies": map[string]interface{}{
			"listeners": []interface{}{map[string]interface{}{"protocol": "HTTP", "port": 80}},
			"rules": []interface{}{map[string]interface{}{
				"listener": "HTTP-80", "domain": "a.example.com", "path": "/",
				"backends": "{{ .web_svr.instance_ids }}", "backend_port": 8080,
			}},
		},
	})
	require.Error(t, err)
	require.Equal(t, http.StatusBadRequest, resp.StatusCode, "body=%s", string(resp.Body))
	require.Contains(t, string(resp.Body), "CMP-VAL-018")
}
