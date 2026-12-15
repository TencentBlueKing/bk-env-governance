// Package component contains E2E coverage for component APIs.
package component

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

const namespaceComponentType = "namespace"

// TestNamespaceSharedCluster_ManagedCreateSchema 锁定系统空间 namespace 模板：
// managed create schema 必须含 cluster_mode，且不得暴露 bcs_project_code。
func TestNamespaceSharedCluster_ManagedCreateSchema(t testctx.T) {
	c := e2e.NewClient()
	ctx := context.Background()

	resp, err := c.Component.ListTemplates(ctx, "-", 1, 100)
	if err != nil {
		t.Skipf("cannot list templates from system space: %v", err)
	}
	require.NotNil(t, resp.JSON)

	tpl := namespaceFindSystemTemplate(t, resp.JSON)
	properties := namespaceManagedCreateProperties(t, tpl)

	_, hasClusterMode := properties["cluster_mode"]
	require.True(t, hasClusterMode, "managed create schema 应包含 cluster_mode")
	_, hasProjectCode := properties["bcs_project_code"]
	require.False(t, hasProjectCode, "managed create schema 不应包含 bcs_project_code")

	_, hasActualName := properties["actual_name"]
	require.False(t, hasActualName, "managed create schema 不应再拆 actual_name 独立字段")

	nameField, ok := properties["name"].(map[string]interface{})
	require.True(t, ok, "name 应为对象")
	require.Contains(t, dbmGetStringOptional(nameField, "description"), "ieg-")

	namespaceAssertClusterModeSelect(t, properties)
}

// TestNamespaceSharedCluster_SharedModeOnClusterOutsideAllowlist 覆盖白名单约束：
// 集群确实在 BCS 共享集群列表里，但没被 bcs.allow_shared_cluster_ids 放行，
// managed 创建必须在调 Kubernetes 之前挡住。
func TestNamespaceSharedCluster_SharedModeOnClusterOutsideAllowlist(t testctx.T) {
	clusterID := "BCS-K8S-E2E-SHARED"
	namespaceMockExtAPI(t).AddSharedCluster(setup.MockSharedCluster{
		ClusterID:   clusterID,
		ClusterName: "E2E 共享集群",
		Region:      "ap-shanghai",
		Provider:    "tencentCloud",
	})

	result := namespaceExecuteCreate(t, map[string]interface{}{
		"cluster_id":       clusterID,
		"name":             "e2e-shared-ns",
		"cluster_mode":     "shared",
		"bcs_project_code": "e2e-project",
		"creator":          "admin",
	})

	require.False(t, result.Success, "白名单外的共享集群不应创建成功")
	require.Equal(t, "VALIDATION_ERROR", result.ErrorCode)
	require.Contains(t, result.ErrorMessage, "cluster_id")
	require.Contains(t, result.ErrorMessage, "不支持在该共享集群上创建命名空间")
}

// TestNamespaceSharedCluster_SharedModeOnNonSharedCluster 覆盖形态判定：
// 集群不在 BCS 共享集群列表里时，填 shared 模式必须被拒。
func TestNamespaceSharedCluster_SharedModeOnNonSharedCluster(t testctx.T) {
	namespaceMockExtAPI(t)

	result := namespaceExecuteCreate(t, map[string]interface{}{
		"cluster_id":       "BCS-K8S-E2E-INDEPENDENT",
		"name":             "e2e-shared-on-independent",
		"cluster_mode":     "shared",
		"bcs_project_code": "e2e-project",
		"creator":          "admin",
	})

	require.False(t, result.Success, "非共享集群不应允许 shared 模式")
	require.Equal(t, "VALIDATION_ERROR", result.ErrorCode)
	require.Contains(t, result.ErrorMessage, "cluster_id")
	require.Contains(t, result.ErrorMessage, "该集群不是共享集群")
}

func namespaceMockExtAPI(t testctx.T) *setup.MockExtAPIServer {
	t.Helper()
	mock := setup.CurrentMockExtAPIServer()
	require.NotNil(t, mock)
	return mock
}

type namespaceActionResult struct {
	Success      bool
	ErrorCode    string
	ErrorMessage string
}

// namespaceExecuteCreate 经 gateway → plugin-server → platform-plugin 触发 namespace 托管创建。
func namespaceExecuteCreate(t testctx.T, config map[string]interface{}) *namespaceActionResult {
	t.Helper()

	config["component_type"] = namespaceComponentType
	config["provider"] = "system"

	resp, err := e2e.NewClient().Plugin.ExecuteAction(
		context.Background(), "platform-plugin", "create",
		namespaceComponentType, "cmp-namespace-e2e", config,
	)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	result := &namespaceActionResult{}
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

func namespaceFindSystemTemplate(t testctx.T, payload map[string]interface{}) map[string]interface{} {
	t.Helper()

	var templates []interface{}
	for _, key := range []string{"templates", "items", "component_templates"} {
		templates = dbmGetSliceOptional(payload, key)
		if templates != nil {
			break
		}
	}
	require.NotNil(t, templates, "ListTemplates 应返回模板列表")

	for _, raw := range templates {
		tpl, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		provider := dbmGetStringOptional(tpl, "provider")
		componentType := dbmGetStringOptional(tpl, "componentType")
		if componentType == "" {
			componentType = dbmGetStringOptional(tpl, "component_type")
		}
		if provider == "system" && componentType == "namespace" {
			return tpl
		}
	}

	require.Fail(t, "system namespace template not found in system space")
	return nil
}

func namespaceManagedCreateProperties(t testctx.T, tpl map[string]interface{}) map[string]interface{} {
	t.Helper()

	instanceTypes := namespaceNestedMap(t, tpl, "instanceTypes", "instance_types")
	managed := namespaceNestedMap(t, instanceTypes, "managed")
	lifecycle := namespaceNestedMap(t, managed, "lifecycle")
	create := namespaceNestedMap(t, lifecycle, "create")
	inputSchema := namespaceNestedMap(t, create, "inputSchema", "input_schema")
	return namespaceNestedMap(t, inputSchema, "properties")
}

func namespaceAssertClusterModeSelect(t testctx.T, properties map[string]interface{}) {
	t.Helper()

	clusterMode, ok := properties["cluster_mode"].(map[string]interface{})
	require.True(t, ok, "cluster_mode 应为对象")
	require.Equal(t, "independent", dbmGetStringOptional(clusterMode, "default"),
		"cluster_mode.default 应为 independent")

	uiComponent, ok := dbmGetMapOptional(clusterMode, "ui:component")
	require.True(t, ok, "cluster_mode 应含 ui:component")
	require.Equal(t, "select", dbmGetStringOptional(uiComponent, "name"),
		"cluster_mode ui:component.name 应为 select")

	datasource := dbmGetSliceOptional(uiComponent, "datasource")
	require.Len(t, datasource, 2, "cluster_mode datasource 应有两项")

	values := make(map[string]bool, len(datasource))
	for _, raw := range datasource {
		item, ok := raw.(map[string]interface{})
		require.True(t, ok, "datasource 项应为对象")
		values[dbmGetStringOptional(item, "value")] = true
	}
	require.True(t, values["independent"], "datasource 应包含 independent")
	require.True(t, values["shared"], "datasource 应包含 shared")
}

func namespaceNestedMap(t testctx.T, payload map[string]interface{}, keys ...string) map[string]interface{} {
	t.Helper()
	for _, key := range keys {
		if nested, ok := dbmGetMapOptional(payload, key); ok {
			return nested
		}
	}
	require.Failf(t, "missing nested map", "none of keys %v present", keys)
	return nil
}
