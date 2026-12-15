package component

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// 本文件验证模板和参数校验；完整 HTTP 交付与回收链路见同包下的 sandbox_lifecycle.go 与 sandbox_delivery_recycle.go。

const sandboxComponentType = "sandbox"

// TestSandbox_TemplateRegistered 验证：平台登记沙箱集群后，系统空间自动注册 sandbox 资源层模板；
// 模板仅提供 managed 实例类型，InputSchema 与 OutputSchema 均不暴露集群、命名空间、节点等集群层信息。
func TestSandbox_TemplateRegistered(t testctx.T) {
	c := e2e.NewClient()
	resp, err := c.Component.ListTemplates(context.Background(), "-", 1, 200)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	tpl := sandboxFindSystemTemplate(t, resp.JSON)
	require.Equal(t, "resource", dbmGetStringOptional(tpl, "layer"), "sandbox 模板层级应为 resource")

	instanceTypes := namespaceNestedMap(t, tpl, "instanceTypes", "instance_types")
	_, hasImported := instanceTypes["imported"]
	require.False(t, hasImported, "sandbox 模板仅提供 managed 实例类型，不暴露 imported")

	managed := namespaceNestedMap(t, instanceTypes, "managed")
	create := namespaceNestedMap(t, namespaceNestedMap(t, managed, "lifecycle"), "create")
	outputProps := namespaceNestedMap(t, namespaceNestedMap(t, create, "outputSchema", "output_schema"), "properties")
	for _, hidden := range []string{"cluster", "cluster_id", "cluster_name", "namespace", "node_selector"} {
		_, exists := outputProps[hidden]
		require.False(t, exists, "outputSchema 不应暴露集群层字段 %s", hidden)
	}
	hosts := namespaceNestedMap(t, outputProps, "hosts")
	hostProps := namespaceNestedMap(t, namespaceNestedMap(t, hosts, "items"), "properties")
	for _, hidden := range []string{"bk_host_id", "bk_cloud_id", "sandbox", "cluster_id", "namespace", "node"} {
		_, exists := hostProps[hidden]
		require.False(t, exists, "hosts[] 不应暴露底层字段 %s", hidden)
	}
	agent := namespaceNestedMap(t, hostProps, "agent_status")
	require.Equal(t, []interface{}{"pending", "installing", "installed", "failed"}, dbmGetSliceOptional(agent, "enum"))

	properties := namespaceManagedCreateProperties(t, tpl)
	for _, field := range []string{"replicas", "runtime", "spec", "image", "root_disk", "data_disks", "volumes"} {
		_, ok := properties[field]
		require.True(t, ok, "managed create schema 应包含字段 %s", field)
	}
	for _, hidden := range []string{"cluster", "cluster_id", "namespace", "node_selector"} {
		_, exposed := properties[hidden]
		require.False(t, exposed, "managed create schema 不应暴露集群层字段 %s", hidden)
	}
}

// TestSandbox_CreateRequiresSpace 验证：托管命名空间按空间生成，缺少空间上下文时拒绝创建。
func TestSandbox_CreateRequiresSpace(t testctx.T) {
	result := sandboxExecute(t, "create", map[string]interface{}{
		"instance_type": "managed",
		"replicas":      1,
		"spec":          map[string]interface{}{"cpu": 2, "memory": "4Gi"},
		"image":         "mirrors.tencent.com/tencentos/tencentos4-gnome:latest",
		"root_disk":     map[string]interface{}{"size": "30Gi"},
	})
	require.False(t, result.Success, "缺少空间上下文时不应创建成功")
	require.Equal(t, "VALIDATION_ERROR", result.ErrorCode)
	require.Contains(t, result.ErrorMessage, "space_id")
}

func sandboxExecute(t testctx.T, action string, config map[string]interface{}) *namespaceActionResult {
	t.Helper()

	config["component_type"] = sandboxComponentType
	config["provider"] = "system"
	resp, err := e2e.NewClient().Plugin.ExecuteAction(
		context.Background(), "platform-plugin", action, sandboxComponentType, "cmp-sandbox-e2e", config,
	)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON)

	result := &namespaceActionResult{}
	result.Success, _ = resp.JSON["success"].(bool)
	result.ErrorCode, _ = resp.JSON["errorCode"].(string)
	result.ErrorMessage, _ = resp.JSON["errorMessage"].(string)
	return result
}

func sandboxFindSystemTemplate(t testctx.T, payload map[string]interface{}) map[string]interface{} {
	t.Helper()

	var templates []interface{}
	for _, key := range []string{"templates", "items", "component_templates"} {
		if templates = dbmGetSliceOptional(payload, key); templates != nil {
			break
		}
	}
	require.NotNil(t, templates, "ListTemplates 应返回模板列表")
	for _, raw := range templates {
		tpl, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		componentType := dbmGetStringOptional(tpl, "componentType")
		if componentType == "" {
			componentType = dbmGetStringOptional(tpl, "component_type")
		}
		if dbmGetStringOptional(tpl, "provider") == "system" && componentType == sandboxComponentType {
			return tpl
		}
	}
	require.Fail(t, "system sandbox template not found in system space")
	return nil
}
