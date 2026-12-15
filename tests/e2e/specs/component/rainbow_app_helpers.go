package component

import (
	"context"
	"fmt"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

const (
	rainbowDeployTimeout = 30 * time.Second
	rainbowPollInterval  = 1 * time.Second
)

func rainbowFindTemplateID(t testctx.T) string {
	t.Helper()
	return rainbowFindTemplateIDByType(t, "rainbow_app")
}

func rainbowFindTemplateIDByType(t testctx.T, componentType string) string {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Component.ListTemplates(ctx, "-", 1, 200)
	if err != nil {
		t.Skipf("cannot list templates from system space: %v", err)
	}
	require.NotNil(t, resp.JSON)

	var templates []interface{}
	for _, key := range []string{"templates", "items", "component_templates"} {
		templates = dbmGetSliceOptional(resp.JSON, key)
		if templates != nil {
			break
		}
	}
	if templates == nil {
		t.Skipf("%s template not registered in system space", componentType)
	}

	for _, raw := range templates {
		tpl, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		provider := dbmGetStringOptional(tpl, "provider")
		compType := dbmGetStringOptional(tpl, "componentType")
		if compType == "" {
			compType = dbmGetStringOptional(tpl, "component_type")
		}
		if provider == "system" && compType == componentType {
			templateID := dbmGetStringOptional(tpl, "templateId")
			if templateID == "" {
				templateID = dbmGetStringOptional(tpl, "template_id")
			}
			if templateID == "" {
				templateID = dbmGetStringOptional(tpl, "id")
			}
			if templateID != "" {
				return templateID
			}
		}
	}

	t.Skipf("%s template not found; ensure platform-plugin registered it", componentType)
	return ""
}

func rainbowCreateManagedComponent(
	t testctx.T,
	c *client.Client,
	spaceID, envID, templateID string,
	inputConfig map[string]interface{},
) string {
	t.Helper()
	return rainbowCreateManagedComponentWithOpts(t, c, spaceID, envID, templateID, inputConfig, nil)
}

func rainbowCreateManagedComponentWithOpts(
	t testctx.T,
	c *client.Client,
	spaceID, envID, templateID string,
	inputConfig map[string]interface{},
	extra map[string]interface{},
) string {
	t.Helper()
	ctx := context.Background()

	namePrefix := "rainbow"
	if extra != nil {
		if p, ok := extra["namePrefix"].(string); ok && p != "" {
			namePrefix = p
		}
	}

	payload := map[string]interface{}{
		"templateId":  templateID,
		"name":        fmt.Sprintf("%s_%s", namePrefix, fixtures.RandomSuffix()[:10]),
		"displayName": "E2E Rainbow Component",
		"description": "E2E rainbow component",
		"inputConfig": inputConfig,
	}
	for k, v := range extra {
		if k == "namePrefix" {
			continue
		}
		payload[k] = v
	}

	resp, err := c.Component.CreateInstance(ctx, spaceID, envID, payload)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	componentID := dbmGetStringOptional(resp.JSON, "componentId")
	if componentID == "" {
		componentID = dbmGetStringOptional(resp.JSON, "component_id")
	}
	if componentID == "" {
		if inst, ok := dbmGetMapOptional(resp.JSON, "instance"); ok {
			componentID = dbmGetStringOptional(inst, "componentId")
			if componentID == "" {
				componentID = dbmGetStringOptional(inst, "component_id")
			}
		}
	}
	require.NotEmpty(t, componentID)
	return componentID
}

func rainbowWaitDeploySuccess(t testctx.T, c *client.Client, spaceID, envID string) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(rainbowDeployTimeout)

	resp, err := c.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	for time.Now().Before(deadline) {
		envResp, err := c.Environment.Get(ctx, spaceID, envID)
		require.NoError(t, err)
		env := dbmGetMap(t, envResp.JSON, "environment")
		status := dbmGetStringOptional(env, "status")
		if status == "running" || status == "Running" {
			return
		}
		if status == "failed" || status == "Failed" {
			t.Fatalf("environment deploy failed: %v", env)
		}
		time.Sleep(rainbowPollInterval)
	}
	t.Fatalf("deploy did not complete within %s", rainbowDeployTimeout)
}

// rainbowWaitDeploySettled waits until env is running or failed (for expected-failure cases).
func rainbowWaitDeploySettled(t testctx.T, c *client.Client, spaceID, envID string) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(rainbowDeployTimeout)

	resp, err := c.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	for time.Now().Before(deadline) {
		envResp, err := c.Environment.Get(ctx, spaceID, envID)
		require.NoError(t, err)
		env := dbmGetMap(t, envResp.JSON, "environment")
		status := dbmGetStringOptional(env, "status")
		if status == "running" || status == "Running" || status == "failed" || status == "Failed" {
			return
		}
		time.Sleep(rainbowPollInterval)
	}
	t.Fatalf("deploy did not settle within %s", rainbowDeployTimeout)
}

// rainbowWaitDeployFailed triggers deploy and waits until the environment reaches failed.
func rainbowWaitDeployFailed(t testctx.T, c *client.Client, spaceID, envID string) {
	t.Helper()
	ctx := context.Background()
	deadline := time.Now().Add(rainbowDeployTimeout)

	resp, err := c.Environment.Deploy(ctx, spaceID, envID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	for time.Now().Before(deadline) {
		envResp, err := c.Environment.Get(ctx, spaceID, envID)
		require.NoError(t, err)
		env := dbmGetMap(t, envResp.JSON, "environment")
		status := dbmGetStringOptional(env, "status")
		if status == "failed" || status == "Failed" {
			return
		}
		if status == "running" || status == "Running" {
			t.Fatalf("expected environment deploy to fail, got running: %v", env)
		}
		time.Sleep(rainbowPollInterval)
	}
	t.Fatalf("deploy did not fail within %s", rainbowDeployTimeout)
}

type rainbowActionResult struct {
	Success      bool
	ErrorCode    string
	ErrorMessage string
}

// rainbowExecutePluginAction calls platform-plugin via gateway for the given action.
func rainbowExecutePluginAction(
	t testctx.T,
	action, componentID string,
	config map[string]interface{},
) *rainbowActionResult {
	t.Helper()
	c := e2e.NewClient()
	ctx := context.Background()

	if config == nil {
		config = map[string]interface{}{}
	}
	if _, ok := config["component_type"]; !ok {
		config["component_type"] = "rainbow_app"
	}
	if _, ok := config["provider"]; !ok {
		config["provider"] = "system"
	}

	resp, err := c.Plugin.ExecuteAction(ctx, "platform-plugin", action, "rainbow_app", componentID, config)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	result := &rainbowActionResult{}
	if v, ok := resp.JSON["success"]; ok {
		result.Success, _ = v.(bool)
	}
	if v, ok := resp.JSON["errorCode"]; ok {
		result.ErrorCode, _ = v.(string)
	}
	if v, ok := resp.JSON["errorMessage"]; ok {
		result.ErrorMessage, _ = v.(string)
	}
	return result
}

func rainbowExtractOutputValues(t testctx.T, c *client.Client, componentID string) map[string]interface{} {
	t.Helper()
	ctx := context.Background()
	resp, err := c.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	inst := dbmGetMap(t, resp.JSON, "instance")
	outputValues, ok := dbmGetMapOptional(inst, "outputValues")
	if !ok {
		outputValues, ok = dbmGetMapOptional(inst, "output_values")
	}
	require.True(t, ok, "instance should contain output values after deploy")
	return outputValues
}

func rainbowExtractInputConfig(t testctx.T, c *client.Client, componentID string) map[string]interface{} {
	t.Helper()
	ctx := context.Background()
	resp, err := c.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	inst := dbmGetMap(t, resp.JSON, "instance")
	inputConfig, ok := dbmGetMapOptional(inst, "inputConfig")
	if !ok {
		inputConfig, ok = dbmGetMapOptional(inst, "input_config")
	}
	require.True(t, ok, "instance should contain inputConfig after deploy")
	return inputConfig
}
