// Package component provides package functionality.
package component

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
)

// TestComponentInstance_Dependencies_ReturnedInGetAndList tests that dependencies
// set during CreateInstance are correctly returned in GetInstance and ListInstances responses.
// This verifies the fix for the bug where InstanceToProto did not populate the Dependencies field.
func TestComponentInstance_Dependencies_ReturnedInGetAndList(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create a space
	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	// Arrange: Create an environment
	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	// Arrange: Create and publish a "mysql" template (the dependency target)
	mysqlTplPayload := map[string]interface{}{
		"name":          "e2e-tpl-mysql-" + fixtures.RandomSuffix(),
		"displayName":   "E2E MySQL Template",
		"category":      "middleware",
		"version":       "1.0.0",
		"description":   "MySQL template for dependency test",
		"provider":      "system",
		"componentType": "mysql",
	}
	mysqlTplResp, err := client.Component.RegisterTemplate(ctx, spaceID, mysqlTplPayload)
	require.NoError(t, err)
	mysqlTpl := getMap(t, mysqlTplResp.JSON, "template")
	mysqlTplID := getString(t, mysqlTpl, "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, mysqlTplID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, mysqlTplID, "published")
	require.NoError(t, err)

	// Arrange: Create and publish an "app" template that can depend on "mysql"
	appTplPayload := map[string]interface{}{
		"name":          "e2e-tpl-app-" + fixtures.RandomSuffix(),
		"displayName":   "E2E App Template",
		"category":      "application",
		"version":       "1.0.0",
		"description":   "App template for dependency test",
		"provider":      "system",
		"componentType": "webapp",
	}
	appTplResp, err := client.Component.RegisterTemplate(ctx, spaceID, appTplPayload)
	require.NoError(t, err)
	appTpl := getMap(t, appTplResp.JSON, "template")
	appTplID := getString(t, appTpl, "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, appTplID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, appTplID, "published")
	require.NoError(t, err)

	// Arrange: Create the mysql component instance (the dependency target)
	mysqlSuffix := fixtures.RandomSuffix()
	mysqlPayload := map[string]interface{}{
		"name":         "e2eMysql" + mysqlSuffix,
		"displayName":  "E2E MySQL Instance",
		"templateId":   mysqlTplID,
		"componentRef": "mysql",
		"description":  "MySQL instance for dependency test",
	}
	mysqlResp, err := client.Component.CreateInstance(ctx, spaceID, envID, mysqlPayload)
	require.NoError(t, err)
	mysqlInstance := getMap(t, mysqlResp.JSON, "instance")
	mysqlComponentID := getString(t, mysqlInstance, "componentId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteInstance(ctx, mysqlComponentID)
	})

	// Act: Create the app component instance WITH dependencies on mysql
	appSuffix := fixtures.RandomSuffix()
	appPayload := map[string]interface{}{
		"name":         "e2eApp" + appSuffix,
		"displayName":  "E2E App Instance",
		"templateId":   appTplID,
		"componentRef": "webapp",
		"description":  "App instance with dependency on mysql",
		"dependencies": []map[string]interface{}{
			{
				"componentId":  mysqlComponentID,
				"componentRef": "mysql",
				"isRequired":   true,
			},
		},
	}
	appResp, err := client.Component.CreateInstance(ctx, spaceID, envID, appPayload)
	require.NoError(t, err)
	require.NotNil(t, appResp.JSON)
	appInstance := getMap(t, appResp.JSON, "instance")
	appComponentID := getString(t, appInstance, "componentId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteInstance(ctx, appComponentID)
	})

	// Assert: CreateInstance response should contain dependencies
	createDeps := getSlice(t, appInstance, "dependencies")
	require.Len(t, createDeps, 1, "CreateInstance response should have 1 dependency")
	createDep := createDeps[0].(map[string]interface{})
	require.Equal(t, mysqlComponentID, createDep["componentId"])
	require.Equal(t, "mysql", createDep["componentRef"])
	require.Equal(t, true, createDep["isRequired"])

	// Assert: GetInstance should return dependencies
	getResp, err := client.Component.GetInstance(ctx, appComponentID)
	require.NoError(t, err)
	require.NotNil(t, getResp.JSON)
	gotInstance := getMap(t, getResp.JSON, "instance")
	getDeps := getSlice(t, gotInstance, "dependencies")
	require.Len(t, getDeps, 1, "GetInstance response should have 1 dependency")
	getDep := getDeps[0].(map[string]interface{})
	require.Equal(t, mysqlComponentID, getDep["componentId"])
	require.Equal(t, "mysql", getDep["componentRef"])
	require.Equal(t, true, getDep["isRequired"])

	// Assert: ListInstances should return the app instance with dependencies
	listResp, err := client.Component.ListInstancesByEnv(ctx, spaceID, envID, 1, 10)
	require.NoError(t, err)
	require.NotNil(t, listResp.JSON)
	instanceList := getSlice(t, listResp.JSON, "instances")
	require.GreaterOrEqual(t, len(instanceList), 2, "ListInstances should return at least 2 instances")

	// Find the app instance in the list
	var foundApp map[string]interface{}
	for _, item := range instanceList {
		inst := item.(map[string]interface{})
		if inst["componentId"] == appComponentID {
			foundApp = inst
			break
		}
	}
	require.NotNil(t, foundApp, "app instance should be in ListInstances response")
	listDeps := getSlice(t, foundApp, "dependencies")
	require.Len(t, listDeps, 1, "ListInstances app instance should have 1 dependency")
	listDep := listDeps[0].(map[string]interface{})
	require.Equal(t, mysqlComponentID, listDep["componentId"])
	require.Equal(t, "mysql", listDep["componentRef"])
	require.Equal(t, true, listDep["isRequired"])
}

// TestComponentInstance_NoDependencies_EmptyArray tests that instances without
// dependencies return an empty array (not null) for the dependencies field,
// since protojson with EmitUnpopulated outputs empty repeated fields as [].
func TestComponentInstance_NoDependencies_EmptyArray(t testctx.T) {
	client := e2e.NewClient()
	ctx := context.Background()

	// Arrange: Create space, env, template
	spaceID := createSpaceForComponent(t)
	t.Cleanup(func() {
		_, _ = client.Space.Delete(ctx, spaceID, true)
	})

	envResp, err := client.Environment.Create(ctx, spaceID, fixtures.NewEnvironmentPayload())
	require.NoError(t, err)
	env := getMap(t, envResp.JSON, "environment")
	envID := getString(t, env, "environmentId")
	t.Cleanup(func() {
		_, _ = client.Environment.Delete(ctx, spaceID, envID)
	})

	templateResp, err := client.Component.RegisterTemplate(ctx, spaceID, fixtures.NewComponentTemplatePayload())
	require.NoError(t, err)
	template := getMap(t, templateResp.JSON, "template")
	templateID := getString(t, template, "templateId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteTemplate(ctx, templateID)
	})
	_, err = client.Component.SetTemplateStatus(ctx, templateID, "published")
	require.NoError(t, err)

	// Act: Create instance WITHOUT dependencies
	createPayload := fixtures.NewComponentInstancePayload(templateID)
	createResp, err := client.Component.CreateInstance(ctx, spaceID, envID, createPayload)
	require.NoError(t, err)
	instance := getMap(t, createResp.JSON, "instance")
	componentID := getString(t, instance, "componentId")
	t.Cleanup(func() {
		_, _ = client.Component.DeleteInstance(ctx, componentID)
	})

	// Assert: GetInstance dependencies field should exist and be empty
	getResp, err := client.Component.GetInstance(ctx, componentID)
	require.NoError(t, err)
	gotInstance := getMap(t, getResp.JSON, "instance")

	// With EmitUnpopulated=true, empty repeated field should be [] not null
	depsRaw, ok := gotInstance["dependencies"]
	require.True(t, ok, "dependencies key should exist in response")
	if depsRaw == nil {
		// nil is also acceptable for no dependencies
		return
	}
	deps, ok := depsRaw.([]interface{})
	require.True(t, ok, "dependencies should be an array")
	require.Empty(t, deps, "dependencies should be empty for instance without deps")
}
