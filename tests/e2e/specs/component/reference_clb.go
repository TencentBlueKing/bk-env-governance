package component

import (
	"fmt"
	"net/http"
	"sort"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const referenceCLBDeployTimeout = 120 * time.Second

// referencePolicies 环境侧策略：从公共 CLB 默认端口池分配四层监听器 dirsvr 挂载沙箱 IP，
// 并在公共 HTTP-80 监听器下挂本环境域名。
func referencePolicies(domain, sandboxIP string) map[string]interface{} {
	return map[string]interface{}{
		"listeners": []interface{}{map[string]interface{}{"name": "dirsvr", "protocol": "TCP"}},
		"rules": []interface{}{
			map[string]interface{}{
				"listener": "dirsvr", "backend_type": "IP", "backends": sandboxIP, "backend_port": 8201,
			},
			map[string]interface{}{
				"listener": "HTTP-80", "domain": domain, "path": "/",
				"backend_type": "IP", "backends": sandboxIP, "backend_port": 8080,
			},
		},
	}
}

// referenceEnv 是绑定公共 CLB 的一个环境及其引用实例。
type referenceEnv struct {
	envID       string
	componentID string
}

func (f *spaceScopedCLBFixture) createReferenceEnv(
	t testctx.T,
	sourceName string,
	policies map[string]interface{},
) referenceEnv {
	t.Helper()
	envID := cvmCreateEnv(t, f.c, f.ctx, f.spaceID)
	t.Cleanup(func() { _, _ = f.c.Environment.DeleteWithForce(f.ctx, f.spaceID, envID, true) })

	resp, err := f.c.Environment.SaveCanvas(f.ctx, f.spaceID, envID, f.referenceCanvas(sourceName))
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, "body=%s", string(resp.Body))
	componentID := importedFindComponentID(t, f.c, f.ctx, f.spaceID, envID, "clb_pub")
	require.NotEmpty(t, componentID)
	_, err = f.c.Component.UpdateInstance(f.ctx, componentID, map[string]interface{}{"policies": policies})
	require.NoError(t, err)
	return referenceEnv{envID: envID, componentID: componentID}
}

// referenceCanvas 画布中只有一个绑定 sourceName 的环境引用实例 clb_pub。
func (f *spaceScopedCLBFixture) referenceCanvas(sourceName string) map[string]interface{} {
	return fixtures.NewSaveCanvasPayload([]map[string]interface{}{{
		"templateId": f.templateID, "name": "clb_pub", "displayName": "公网接入 CLB", "componentRef": "clb_pub",
		"provider": "system", "instanceType": "reference",
		"inputConfig": map[string]interface{}{"source_component": sourceName},
	}})
}

func (f *spaceScopedCLBFixture) deployEnv(t testctx.T, envID string) {
	t.Helper()
	resp, err := f.c.Environment.Deploy(f.ctx, f.spaceID, envID)
	require.NoError(t, err)
	// 只有删除变更时，发布返回的是删除任务 ID
	taskID := dbmGetStringOptional(resp.JSON, "deleteTaskId")
	if taskID == "" {
		taskID = dbmExtractTaskIDFromDeploy(t, f.c, resp.JSON, f.spaceID, envID)
	}
	require.NotEmpty(t, taskID, "body=%s", string(resp.Body))
	dbmWaitForTaskSuccess(t, f.c, taskID, referenceCLBDeployTimeout)
}

// listenerSummary 以 "名称:端口" 返回监听器，便于断言。
func listenerSummary(listeners []setup.MockCLBListener) []string {
	out := make([]string, 0, len(listeners))
	for _, l := range listeners {
		out = append(out, fmt.Sprintf("%s:%d", l.Name, l.Port))
	}
	sort.Strings(out)
	return out
}

func ruleDomains(t testctx.T, listeners []setup.MockCLBListener, name string) []string {
	t.Helper()
	var out []string
	for _, rule := range listenerByName(t, listeners, name).Rules {
		out = append(out, rule.Domain)
	}
	sort.Strings(out)
	return out
}

// TestReferenceCLB_TwoEnvironmentsShareSpaceCLB 覆盖环境引用实例共享空间级公共 CLB：
// 两个环境使用同名监听器 dirsvr 各自从默认端口池分配端口，并在公共 HTTP-80 监听器下挂各自域名；
// 引用实例继承公共 CLB 的基础输出；域名冲突被拦截；公共 CLB 仍被引用时拒绝删除；
// 删除一个环境的引用实例只回收该环境的监听器与规则。
func TestReferenceCLB_TwoEnvironmentsShareSpaceCLB(t testctx.T) {
	f := newSpaceScopedCLBFixture(t)
	targetGroupsBefore := f.mock.CLBTargetGroupCount()
	sharedID := f.createWith(t,
		map[string]interface{}{"default_port_range": map[string]interface{}{"min": 10000, "max": 10099}},
		publicHTTPPolicies(),
	)
	cloudID := f.deploy(t, sharedID)
	hcmID := "hcm-" + cloudID
	sharedName := dbmGetStringOptional(dbmGetMap(t, mustGet(t, f, sharedID), "instance"), "name")
	publicListener := "bkenv-" + sharedID + "-HTTP-80"

	envA := f.createReferenceEnv(t, sharedName, referencePolicies("a.example.com", "10.2.0.8"))
	envB := f.createReferenceEnv(t, sharedName, referencePolicies("b.example.com", "10.2.0.9"))
	f.deployEnv(t, envA.envID)
	f.deployEnv(t, envB.envID)

	listeners := f.mock.CLBListeners(hcmID)
	assert.Equal(t, sortedStrings(
		"bkenv-"+envA.componentID+"-dirsvr:10000",
		"bkenv-"+envB.componentID+"-dirsvr:10001",
		publicListener+":80",
	), listenerSummary(listeners), "同名监听器在整台 CLB 上互不冲突，端口按最小空闲端口分配")
	assert.Equal(t, []string{"a.example.com", "b.example.com", "shared.example.com"},
		ruleDomains(t, listeners, publicListener), "各环境的域名规则挂在公共七层监听器下")

	outputs := dbmExtractOutputValues(t, f.c, envA.componentID)
	assert.Equal(t, cloudID, dbmGetStringOptional(outputs, "load_balancer_id"), "引用实例继承公共 CLB 的基础输出")
	assert.Equal(t, 10000, clbListenerPortOutput(t, dbmGetMap(t, outputs, "policies"), "dirsvr"))

	t.Run("DomainConflictRejected", func(t testctx.T) {
		conflicting := referencePolicies("b.example.com", "10.2.0.9")
		conflicting["rules"] = append(conflicting["rules"].([]interface{}), map[string]interface{}{
			"listener": "HTTP-80", "domain": "a.example.com", "path": "/",
		})
		_, err := f.c.Component.UpdateInstance(f.ctx, envB.componentID, map[string]interface{}{"policies": conflicting})
		require.NoError(t, err)

		preview, err := f.c.Environment.PreviewDeploy(f.ctx, f.spaceID, envB.envID)
		require.NoError(t, err)
		changes := dbmGetSliceOptional(preview.JSON, "changes")
		require.Len(t, changes, 1)
		planError := dbmGetStringOptional(changes[0].(map[string]interface{}), "planError")
		assert.Contains(t, planError, envA.componentID, "发布预览指明冲突资源的占用方")

		_, err = f.c.Component.UpdateInstance(f.ctx, envB.componentID, map[string]interface{}{
			"policies": referencePolicies("b.example.com", "10.2.0.9"),
		})
		require.NoError(t, err)
	})

	t.Run("SharedCLBDeleteRejectedWhileReferenced", func(t testctx.T) {
		_, err := f.c.Component.DeleteSpaceScopedComponent(f.ctx, f.spaceID, sharedID)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "CMP-CONF-004")
	})

	t.Run("RemovingOneEnvironmentReclaimsOnlyItsResources", func(t testctx.T) {
		_, err := f.c.Component.DeleteInstance(f.ctx, envA.componentID)
		require.NoError(t, err)
		f.deployEnv(t, envA.envID)

		listeners := f.mock.CLBListeners(hcmID)
		assert.Equal(t, sortedStrings("bkenv-"+envB.componentID+"-dirsvr:10001", publicListener+":80"),
			listenerSummary(listeners))
		assert.Equal(t, []string{"b.example.com", "shared.example.com"}, ruleDomains(t, listeners, publicListener))
		assert.True(t, f.mock.CLBInstanceExists(cloudID), "删除引用实例不销毁公共 CLB")
	})

	_, err := f.c.Component.DeleteInstance(f.ctx, envB.componentID)
	require.NoError(t, err)
	f.deployEnv(t, envB.envID)
	_, err = f.c.Component.DeleteSpaceScopedComponent(f.ctx, f.spaceID, sharedID)
	require.NoError(t, err)
	f.waitRemoved(t, sharedID)
	assert.Empty(t, f.mock.CLBListeners(hcmID))
	assert.Equal(t, targetGroupsBefore, f.mock.CLBTargetGroupCount(), "target groups should be reclaimed")
}

// TestReferenceCLB_DeployRequiresDeployedSource 验证引用的空间级 CLB 尚未部署时环境发布被拒绝（ENV-DEP-003），
// 以及 source_component 不是同空间空间级 CLB 时保存被拒绝。
func TestReferenceCLB_DeployRequiresDeployedSource(t testctx.T) {
	f := newSpaceScopedCLBFixture(t)
	sharedID := f.createWith(t, nil, nil)
	sharedName := dbmGetStringOptional(dbmGetMap(t, mustGet(t, f, sharedID), "instance"), "name")
	env := f.createReferenceEnv(t, sharedName, map[string]interface{}{})

	_, err := f.c.Environment.Deploy(f.ctx, f.spaceID, env.envID)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ENV-DEP-003")

	envID := cvmCreateEnv(t, f.c, f.ctx, f.spaceID)
	t.Cleanup(func() { _, _ = f.c.Environment.DeleteWithForce(f.ctx, f.spaceID, envID, true) })
	resp, err := f.c.Environment.SaveCanvas(f.ctx, f.spaceID, envID, f.referenceCanvas("missing_clb"))
	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Contains(t, string(resp.Body), "ENV-VAL-005")
}
