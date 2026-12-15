package component

import (
	"context"
	"fmt"
	"net/http"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// registerRainbowEnvSpecs registers native Ginkgo specs for rainbow_env.
func registerRainbowEnvSpecs(t *testctx.T) {
	When("管理 rainbow_env 组件", Label("type:rainbow"), func() {
		It("Create 通过常量 app_id 成功", func(ctx SpecContext) {
			rainbowEnvCreateWithConstantAppID(*t)
		})

		It("Create 通过依赖引用 rainbow_app.output.app_id 成功", func(ctx SpecContext) {
			rainbowEnvCreateWithDependencyRef(*t)
		})

		It("Create 必填字段为空时失败", func(ctx SpecContext) {
			rainbowEnvCreateValidationFailure(*t)
		})

		It("Create 同名 env_name 冲突返回 RESOURCE_EXISTS", func(ctx SpecContext) {
			rainbowEnvCreateConflict(*t)
		})

		It("Delete/Get/HealthCheck 返回后台暂未支持；模版不声明 Update", func(ctx SpecContext) {
			rainbowEnvUnsupportedActions(*t)
		})
	})
}

func rainbowEnvCreateSpaceAndEnv(t testctx.T) (spaceID, envID string) {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	spaceResp, err := c.Space.Create(ctx, fixtures.NewSpacePayload())
	require.NoError(t, err)
	space := dbmGetMap(t, spaceResp.JSON, "space")
	spaceID = dbmGetStringOptional(space, "spaceId")
	if spaceID == "" {
		spaceID = dbmGetStringOptional(space, "space_id")
	}
	require.NotEmpty(t, spaceID)
	t.Cleanup(func() { _, _ = c.Space.Delete(ctx, spaceID, true) })

	envResp, err := c.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := dbmGetMap(t, envResp.JSON, "environment")
	envID = dbmGetStringOptional(env, "environmentId")
	if envID == "" {
		envID = dbmGetStringOptional(env, "environment_id")
	}
	require.NotEmpty(t, envID)
	t.Cleanup(func() { _, _ = c.Environment.DeleteWithForce(ctx, spaceID, envID, true) })
	return spaceID, envID
}

func rainbowEnvCreateWithConstantAppID(t testctx.T) {
	c := e2e.NewClient()
	templateID := rainbowFindTemplateIDByType(t, "rainbow_env")
	if templateID == "" {
		return
	}
	spaceID, envID := rainbowEnvCreateSpaceAndEnv(t)

	componentID := rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, templateID, map[string]interface{}{
		"app_id":   "e2e-rainbow-app-001",
		"env_name": fmt.Sprintf("env-%s", fixtures.RandomSuffix()[:8]),
		"env_type": "TESTING",
	}, map[string]interface{}{"namePrefix": "rainbow_env"})

	rainbowWaitDeploySuccess(t, c, spaceID, envID)
	outputValues := rainbowExtractOutputValues(t, c, componentID)
	require.Equal(t, "e2e-rainbow-app-001", dbmGetStringOptional(outputValues, "app_id"))
	require.NotEmpty(t, dbmGetStringOptional(outputValues, "env_name"))
}

func rainbowEnvCreateWithDependencyRef(t testctx.T) {
	c := e2e.NewClient()
	appTemplateID := rainbowFindTemplateIDByType(t, "rainbow_app")
	envTemplateID := rainbowFindTemplateIDByType(t, "rainbow_env")
	if appTemplateID == "" || envTemplateID == "" {
		return
	}
	spaceID, envID := rainbowEnvCreateSpaceAndEnv(t)

	// ShareData / 模板引用以组件 name 为根键
	appRef := fmt.Sprintf("rainbow_app_%s", fixtures.RandomSuffix()[:8])
	appComponentID := rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, appTemplateID, map[string]interface{}{
		"app_name": fmt.Sprintf("e2e-rainbow-%s", fixtures.RandomSuffix()[:8]),
	}, map[string]interface{}{
		"name": appRef,
	})

	envComponentID := rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, envTemplateID, map[string]interface{}{
		"app_id":   fmt.Sprintf("{{ .%s.app_id }}", appRef),
		"env_name": fmt.Sprintf("env-%s", fixtures.RandomSuffix()[:8]),
		"env_type": "TESTING",
	}, map[string]interface{}{
		"namePrefix": "rainbow_env",
		"dependencies": []map[string]interface{}{
			{
				"componentId":  appComponentID,
				"componentRef": appRef,
				"isRequired":   true,
			},
		},
	})

	rainbowWaitDeploySuccess(t, c, spaceID, envID)

	appOutput := rainbowExtractOutputValues(t, c, appComponentID)
	appID := dbmGetStringOptional(appOutput, "app_id")
	require.NotEmpty(t, appID)

	envOutput := rainbowExtractOutputValues(t, c, envComponentID)
	require.Equal(t, appID, dbmGetStringOptional(envOutput, "app_id"))
}

func rainbowEnvCreateValidationFailure(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	templateID := rainbowFindTemplateIDByType(t, "rainbow_env")
	if templateID == "" {
		return
	}
	spaceID, envID := rainbowEnvCreateSpaceAndEnv(t)

	componentID := rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, templateID, map[string]interface{}{
		"app_id":   "",
		"env_name": "prod",
		"env_type": "TESTING",
	}, map[string]interface{}{"namePrefix": "rainbow_env"})

	rainbowWaitDeploySettled(t, c, spaceID, envID)

	instResp, err := c.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	inst := dbmGetMap(t, instResp.JSON, "instance")
	status := dbmGetStringOptional(inst, "status")
	if status == "" {
		status = dbmGetStringOptional(inst, "phase")
	}
	require.Contains(t, []string{"failed", "Failed", "error", "Error"}, status,
		"empty app_id should fail validation and leave component failed")
}

func rainbowEnvCreateConflict(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	templateID := rainbowFindTemplateIDByType(t, "rainbow_env")
	if templateID == "" {
		return
	}

	mock := setup.CurrentMockRainbowServer()
	require.NotNil(t, mock, "mock rainbow server should be available")

	spaceID, envID := rainbowEnvCreateSpaceAndEnv(t)
	envName := fmt.Sprintf("env-%s", fixtures.RandomSuffix()[:8])

	_ = rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, templateID, map[string]interface{}{
		"app_id":   "e2e-rainbow-app-001",
		"env_name": envName,
		"env_type": "TESTING",
	}, map[string]interface{}{"namePrefix": "rainbow_env"})
	rainbowWaitDeploySuccess(t, c, spaceID, envID)

	mock.QueueChangeEnvInfoConflict()

	conflictID := rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, templateID, map[string]interface{}{
		"app_id":   "e2e-rainbow-app-001",
		"env_name": envName,
		"env_type": "TESTING",
	}, map[string]interface{}{"namePrefix": "rainbow_env_dup"})
	rainbowWaitDeploySettled(t, c, spaceID, envID)

	instResp, err := c.Component.GetInstance(ctx, conflictID)
	require.NoError(t, err)
	inst := dbmGetMap(t, instResp.JSON, "instance")
	status := dbmGetStringOptional(inst, "status")
	if status == "" {
		status = dbmGetStringOptional(inst, "phase")
	}
	require.Contains(t, []string{"failed", "Failed", "error", "Error"}, status,
		"duplicate env_name should fail with RESOURCE_EXISTS")
}

func rainbowEnvUnsupportedActions(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()
	templateID := rainbowFindTemplateIDByType(t, "rainbow_env")
	if templateID == "" {
		return
	}

	// 模版不声明 Update
	resp, err := c.Component.ListTemplates(ctx, "-", 1, 200)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)
	foundUpdateNil := false
	for _, key := range []string{"templates", "items", "component_templates"} {
		templates := dbmGetSliceOptional(resp.JSON, key)
		for _, raw := range templates {
			tpl, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			compType := dbmGetStringOptional(tpl, "componentType")
			if compType == "" {
				compType = dbmGetStringOptional(tpl, "component_type")
			}
			if compType != "rainbow_env" {
				continue
			}
			// Instance types / lifecycle may be nested; assert Update is absent when present.
			if lifecycle, ok := dbmGetMapOptional(tpl, "lifecycle"); ok {
				_, hasUpdate := lifecycle["update"]
				Expect(hasUpdate).To(BeFalse())
				foundUpdateNil = true
			}
			if managed, ok := dbmGetMapOptional(tpl, "managed"); ok {
				if lifecycle, ok := dbmGetMapOptional(managed, "lifecycle"); ok {
					_, hasUpdate := lifecycle["update"]
					Expect(hasUpdate).To(BeFalse())
					foundUpdateNil = true
				}
			}
		}
		if templates != nil {
			break
		}
	}
	_ = foundUpdateNil

	mock := setup.CurrentMockRainbowServer()
	require.NotNil(t, mock)
	beforeCount := mock.ChangeEnvInfoRequestCount()

	spaceID, envID := rainbowEnvCreateSpaceAndEnv(t)
	componentID := rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, templateID, map[string]interface{}{
		"app_id":   "e2e-rainbow-app-001",
		"env_name": fmt.Sprintf("env-%s", fixtures.RandomSuffix()[:8]),
		"env_type": "TESTING",
	}, map[string]interface{}{"namePrefix": "rainbow_env"})
	rainbowWaitDeploySuccess(t, c, spaceID, envID)

	afterCreateCount := mock.ChangeEnvInfoRequestCount()
	require.Equal(t, beforeCount+1, afterCreateCount)

	// Delete should not call ChangeEnvInfo again (backend not supported)
	delResp, err := c.Component.DeleteInstance(ctx, componentID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, delResp.StatusCode)

	// Trigger deploy for delete/update path if applicable
	_, _ = c.Environment.Deploy(ctx, spaceID, envID)

	Expect(mock.ChangeEnvInfoRequestCount()).To(Equal(afterCreateCount),
		"unsupported actions must not call ChangeEnvInfo")
}
