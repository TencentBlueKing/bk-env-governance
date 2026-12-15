package component

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// registerRainbowSpaceScopedSpecs registers Ginkgo specs for a space-scoped rainbow_app
// referenced by rainbow_env components across multiple environments in the same space.
func registerRainbowSpaceScopedSpecs(t *testctx.T) {
	When("空间级 rainbow_app 被多环境 rainbow_env 依赖", Label("type:rainbow"), func() {
		It("AC-001 两个环境依赖同一空间级组件解析到同一 app_id", func(ctx SpecContext) {
			rainbowSpaceScopedAppSharedByMultipleEnvs(*t)
		})

		It("AC-002 依赖的空间级组件未就绪时阻断发布", func(ctx SpecContext) {
			rainbowSpaceScopedAppDependencyNotReadyBlocksDeploy(*t)
		})

		It("AC-003 环境发布不编排其依赖的空间级组件", func(ctx SpecContext) {
			rainbowSpaceScopedAppNotOrchestratedByEnvDeploy(*t)
		})

		It("AC-004 环境仍依赖时删除空间级组件被拒绝", func(ctx SpecContext) {
			rainbowSpaceScopedAppDeleteBlockedByDependency(*t)
		})

		It("AC-005 同空间同名空间级组件创建被拒绝", func(ctx SpecContext) {
			rainbowSpaceScopedAppDuplicateNameRejected(*t)
		})
	})
}

// rainbowCreateEnvInSpace creates an environment in an existing space and registers cleanup.
func rainbowCreateEnvInSpace(t testctx.T, c *client.Client, spaceID string) string {
	t.Helper()
	ctx := context.Background()

	envResp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := dbmGetMap(t, envResp.JSON, "environment")
	envID := dbmGetStringOptional(env, "environmentId")
	if envID == "" {
		envID = dbmGetStringOptional(env, "environment_id")
	}
	require.NotEmpty(t, envID)
	t.Cleanup(func() { _, _ = c.Environment.DeleteWithForce(ctx, spaceID, envID, true) })
	return envID
}

// rainbowCreateSpaceScopedApp creates a space-scoped rainbow_app instance (not deployed yet).
func rainbowCreateSpaceScopedApp(
	t testctx.T, c *client.Client, spaceID, appTemplateID, name string,
) string {
	t.Helper()
	ctx := context.Background()

	createResp, err := c.Component.CreateSpaceScopedComponent(ctx, spaceID, map[string]interface{}{
		"templateId":  appTemplateID,
		"name":        name,
		"displayName": "E2E Space Scoped Rainbow App",
		"inputConfig": map[string]interface{}{
			"app_name": fmt.Sprintf("e2e-rainbow-%s", fixtures.RandomSuffix()[:8]),
		},
	})
	require.NoError(t, err)
	appInstance := getMap(t, createResp.JSON, "instance")
	return getString(t, appInstance, "componentId")
}

// rainbowWaitSpaceScopedDeploySuccess triggers DeploySpaceScopedComponent and waits until the
// component reaches running, driving it through the real task pipeline so it produces OutputValues.
func rainbowWaitSpaceScopedDeploySuccess(t testctx.T, c *client.Client, spaceID, componentID string) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(rainbowDeployTimeout)

	deployResp, err := c.Component.DeploySpaceScopedComponent(ctx, spaceID, componentID)
	require.NoError(t, err)
	require.NotNil(t, deployResp.JSON)

	for time.Now().Before(deadline) {
		getResp, err := c.Component.GetSpaceScopedComponent(ctx, spaceID, componentID)
		require.NoError(t, err)
		inst := dbmGetMap(t, getResp.JSON, "instance")
		status := dbmGetStringOptional(inst, "status")
		if status == "running" || status == "Running" {
			return
		}
		if status == "failed" || status == "Failed" {
			t.Fatalf("space-scoped component deploy failed: %v", inst)
		}
		time.Sleep(rainbowPollInterval)
	}
	t.Fatalf("space-scoped component deploy did not complete within %s", rainbowDeployTimeout)
}

// rainbowDependencyOnApp builds a single-dependency spec referencing a space-scoped app by
// componentRef (used both as the template's ref key and the created env instance's own name).
func rainbowDependencyOnApp(appComponentID, appRef string) map[string]interface{} {
	return map[string]interface{}{
		"dependencies": []map[string]interface{}{
			{"componentId": appComponentID, "componentRef": appRef, "isRequired": true},
		},
	}
}

func rainbowSpaceScopedAppSharedByMultipleEnvs(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	appTemplateID := rainbowFindTemplateIDByType(t, "rainbow_app")
	envTemplateID := rainbowFindTemplateIDByType(t, "rainbow_env")
	if appTemplateID == "" || envTemplateID == "" {
		return
	}

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })

	appRef := fmt.Sprintf("ssc_app_%s", fixtures.RandomSuffix()[:8])
	appComponentID := rainbowCreateSpaceScopedApp(t, c, spaceID, appTemplateID, appRef)
	rainbowWaitSpaceScopedDeploySuccess(t, c, spaceID, appComponentID)
	appOutput := rainbowExtractOutputValues(t, c, appComponentID)
	appID := dbmGetStringOptional(appOutput, "app_id")
	require.NotEmpty(t, appID)

	envAID := rainbowCreateEnvInSpace(t, c, spaceID)
	envBID := rainbowCreateEnvInSpace(t, c, spaceID)

	depOpts := rainbowDependencyOnApp(appComponentID, appRef)
	depOpts["namePrefix"] = "rainbow_env"
	envAComponentID := rainbowCreateManagedComponentWithOpts(t, c, spaceID, envAID, envTemplateID, map[string]interface{}{
		"app_id":   fmt.Sprintf("{{ .%s.app_id }}", appRef),
		"env_name": fmt.Sprintf("env-%s", fixtures.RandomSuffix()[:8]),
		"env_type": "TESTING",
	}, depOpts)
	envBComponentID := rainbowCreateManagedComponentWithOpts(t, c, spaceID, envBID, envTemplateID, map[string]interface{}{
		"app_id":   fmt.Sprintf("{{ .%s.app_id }}", appRef),
		"env_name": fmt.Sprintf("env-%s", fixtures.RandomSuffix()[:8]),
		"env_type": "TESTING",
	}, depOpts)

	rainbowWaitDeploySuccess(t, c, spaceID, envAID)
	rainbowWaitDeploySuccess(t, c, spaceID, envBID)

	outputA := rainbowExtractOutputValues(t, c, envAComponentID)
	outputB := rainbowExtractOutputValues(t, c, envBComponentID)
	require.Equal(t, appID, dbmGetStringOptional(outputA, "app_id"))
	require.Equal(t, appID, dbmGetStringOptional(outputB, "app_id"))
}

func rainbowSpaceScopedAppDependencyNotReadyBlocksDeploy(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	appTemplateID := rainbowFindTemplateIDByType(t, "rainbow_app")
	envTemplateID := rainbowFindTemplateIDByType(t, "rainbow_env")
	if appTemplateID == "" || envTemplateID == "" {
		return
	}

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })

	appRef := fmt.Sprintf("ssc_notready_%s", fixtures.RandomSuffix()[:8])
	// 关键：仅创建、不调用 DeploySpaceScopedComponent，使其停留在 undeployed 状态
	appComponentID := rainbowCreateSpaceScopedApp(t, c, spaceID, appTemplateID, appRef)

	envID := rainbowCreateEnvInSpace(t, c, spaceID)
	depOpts := rainbowDependencyOnApp(appComponentID, appRef)
	depOpts["namePrefix"] = "rainbow_env"
	_ = rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, envTemplateID, map[string]interface{}{
		"app_id":   fmt.Sprintf("{{ .%s.app_id }}", appRef),
		"env_name": fmt.Sprintf("env-%s", fixtures.RandomSuffix()[:8]),
		"env_type": "TESTING",
	}, depOpts)

	_, err := c.Environment.Deploy(ctx, spaceID, envID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "ENV-DEP-003")
}

func rainbowSpaceScopedAppNotOrchestratedByEnvDeploy(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	appTemplateID := rainbowFindTemplateIDByType(t, "rainbow_app")
	envTemplateID := rainbowFindTemplateIDByType(t, "rainbow_env")
	if appTemplateID == "" || envTemplateID == "" {
		return
	}

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })

	appRef := fmt.Sprintf("ssc_topo_%s", fixtures.RandomSuffix()[:8])
	appComponentID := rainbowCreateSpaceScopedApp(t, c, spaceID, appTemplateID, appRef)
	rainbowWaitSpaceScopedDeploySuccess(t, c, spaceID, appComponentID)
	appOutputBefore := rainbowExtractOutputValues(t, c, appComponentID)

	envID := rainbowCreateEnvInSpace(t, c, spaceID)
	depOpts := rainbowDependencyOnApp(appComponentID, appRef)
	depOpts["namePrefix"] = "rainbow_env"
	_ = rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, envTemplateID, map[string]interface{}{
		"app_id":   fmt.Sprintf("{{ .%s.app_id }}", appRef),
		"env_name": fmt.Sprintf("env-%s", fixtures.RandomSuffix()[:8]),
		"env_type": "TESTING",
	}, depOpts)

	rainbowWaitDeploySuccess(t, c, spaceID, envID)

	getResp, err := c.Component.GetSpaceScopedComponent(ctx, spaceID, appComponentID)
	require.NoError(t, err)
	appInstanceAfter := dbmGetMap(t, getResp.JSON, "instance")
	require.False(t, dbmGetBoolOptional(appInstanceAfter, "hasPendingChanges"),
		"environment deploy must not touch the space-scoped component it depends on")

	appOutputAfter := rainbowExtractOutputValues(t, c, appComponentID)
	require.Equal(t, appOutputBefore["app_id"], appOutputAfter["app_id"])
}

func rainbowSpaceScopedAppDeleteBlockedByDependency(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	appTemplateID := rainbowFindTemplateIDByType(t, "rainbow_app")
	envTemplateID := rainbowFindTemplateIDByType(t, "rainbow_env")
	if appTemplateID == "" || envTemplateID == "" {
		return
	}

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })

	appRef := fmt.Sprintf("ssc_delblock_%s", fixtures.RandomSuffix()[:8])
	appComponentID := rainbowCreateSpaceScopedApp(t, c, spaceID, appTemplateID, appRef)

	envID := rainbowCreateEnvInSpace(t, c, spaceID)
	depOpts := rainbowDependencyOnApp(appComponentID, appRef)
	depOpts["namePrefix"] = "rainbow_env"
	_ = rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, envTemplateID, map[string]interface{}{
		"app_id":   fmt.Sprintf("{{ .%s.app_id }}", appRef),
		"env_name": fmt.Sprintf("env-%s", fixtures.RandomSuffix()[:8]),
		"env_type": "TESTING",
	}, depOpts)

	_, err := c.Component.DeleteSpaceScopedComponent(ctx, spaceID, appComponentID)
	require.Error(t, err)
	require.Contains(t, err.Error(), "CMP-CONF-004")
}

func rainbowSpaceScopedAppDuplicateNameRejected(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	appTemplateID := rainbowFindTemplateIDByType(t, "rainbow_app")
	if appTemplateID == "" {
		return
	}

	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })

	name := fmt.Sprintf("ssc_dup_%s", fixtures.RandomSuffix()[:8])
	_ = rainbowCreateSpaceScopedApp(t, c, spaceID, appTemplateID, name)

	// 完全同名与仅大小写不同都应冲突：唯一性在 DB 侧按 LOWER(name) 比较。
	for _, duplicate := range []string{name, strings.ToUpper(name)} {
		resp, err := c.Component.CreateSpaceScopedComponent(ctx, spaceID, map[string]interface{}{
			"templateId":  appTemplateID,
			"name":        duplicate,
			"displayName": "E2E Duplicate Name",
			"inputConfig": map[string]interface{}{
				"app_name": fmt.Sprintf("e2e-rainbow-%s", fixtures.RandomSuffix()[:8]),
			},
		})
		require.Error(t, err, "duplicate name %q should be rejected", duplicate)
		require.NotNil(t, resp)
		require.Equal(t, http.StatusConflict, resp.StatusCode, "body=%s", string(resp.Body))
		require.Contains(t, string(resp.Body), "CMP-CONF-008")
	}
}
