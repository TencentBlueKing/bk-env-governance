// Package helmrelease provides package functionality.
package helmrelease

import (
	"context"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/assert"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
)

const helmComponentType = "helm_release"

// helmMockServer 返回当前 E2E 环境中的 Mock Helm Manager Server
func helmMockServer(t testctx.T) *setup.MockHelmManagerServer {
	t.Helper()
	if s := setup.CurrentMockHelmManagerServer(); s != nil {
		return s
	}
	t.Skip("mock helm manager server is not available in the current E2E mode")
	return nil
}

// TestHelmRelease_Lifecycle 测试 Helm Release 完整生命周期（使用 Mock Helm Manager）
// 覆盖异步轮询场景：Create 返回 ComponentReady=false，轮询 Get 直到 deployed
// TestHelmRelease_Lifecycle verifies the Helm release lifecycle against the mock manager.
func TestHelmRelease_Lifecycle(t testctx.T) {
	_ = helmMockServer(t) // 确保 mock server 可用
	ctx := context.Background()
	_ = e2e.NewClient()

	releaseName := "e2e-helm-" + fixtures.RandomSuffix()
	namespace := "default"
	projectCode := "e2e-project"
	clusterID := "BCS-K8S-E2E"

	// --- Create ---

	t.Run("Create", func(t testctx.T) {
		result, err := executeAction(ctx, t, "create", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
			"repository":     "e2e-repo",
			"chart":          "nginx",
			"version":        "1.0.0",
			"values":         "replicaCount: 1",
		})
		require.NoError(t, err, "创建 Helm Release 失败")
		require.True(t, result.Success, "创建失败: code=%s msg=%s", result.ErrorCode, result.ErrorMessage)

		// Create 应返回 ComponentReady=false（异步中间状态）
		assert.False(t, result.ComponentReady, "Create 应返回 ComponentReady=false")
		assert.Equal(t, "progressing", result.ComponentPhase)

		if result.Output != nil {
			t.Logf(
				"release_name=%v chart=%v phase=%v",
				result.Output["release_name"],
				result.Output["chart"],
				result.Output["status"],
			)
		}
	})

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = executeAction(cleanupCtx, t, "delete", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
	})

	// --- Get (polling until deployed) ---

	t.Run("Get_Deployed", func(t testctx.T) {
		// Mock 默认在 upgrade 后状态为 deployed，Get 应返回 Ready=true
		result, err := executeAction(ctx, t, "get", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
		require.NoError(t, err, "查询 Helm Release 失败")
		require.True(t, result.Success, "查询失败: code=%s msg=%s", result.ErrorCode, result.ErrorMessage)
		require.NotNil(t, result.Output, "output should not be nil")

		assert.Equal(t, releaseName, result.Output["release_name"])
		assert.Equal(t, namespace, result.Output["namespace"])
		assert.True(t, result.ComponentReady, "Get 应返回 ComponentReady=true (deployed)")
		assert.Equal(t, "deployed", result.ComponentPhase)
		t.Logf(
			"revision=%v chart=%v chart_version=%v",
			result.Output["revision"],
			result.Output["chart"],
			result.Output["chart_version"],
		)
	})

	// --- Update ---

	t.Run("Update", func(t testctx.T) {
		result, err := executeAction(ctx, t, "update", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
			"repository":     "e2e-repo",
			"chart":          "nginx",
			"version":        "2.0.0",
			"values":         "replicaCount: 2",
		})
		require.NoError(t, err, "更新 Helm Release 失败")
		require.True(t, result.Success, "更新失败: code=%s msg=%s", result.ErrorCode, result.ErrorMessage)

		// Update 也应返回 ComponentReady=false
		assert.False(t, result.ComponentReady, "Update 应返回 ComponentReady=false")
		assert.Equal(t, "progressing", result.ComponentPhase)
	})

	// --- HealthCheck ---

	t.Run("HealthCheck", func(t testctx.T) {
		result, err := executeAction(ctx, t, "health_check", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
		require.NoError(t, err, "健康检查失败")
		require.True(t, result.Success, "健康检查失败: code=%s msg=%s", result.ErrorCode, result.ErrorMessage)

		t.Logf("component_ready=%v component_phase=%v", result.ComponentReady, result.ComponentPhase)
		assert.True(t, result.ComponentReady, "deployed release 应 healthy")
	})

	// --- Delete ---

	t.Run("Delete", func(t testctx.T) {
		result, err := executeAction(ctx, t, "delete", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
		require.NoError(t, err, "删除 Helm Release 失败")
		require.True(t, result.Success, "删除失败: code=%s msg=%s", result.ErrorCode, result.ErrorMessage)
	})

	// --- Verify Deleted ---

	t.Run("VerifyDeleted", func(t testctx.T) {
		result, err := executeAction(ctx, t, "get", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
		require.NoError(t, err, "查询操作失败")
		assert.False(t, result.Success, "已删除的 Release Get 应失败")
	})

	// --- Idempotent Delete ---

	t.Run("IdempotentDelete", func(t testctx.T) {
		result, err := executeAction(ctx, t, "delete", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
		require.NoError(t, err, "幂等删除失败")
		require.True(t, result.Success, "幂等删除应该成功: code=%s msg=%s", result.ErrorCode, result.ErrorMessage)
	})
}

// TestHelmRelease_AsyncPolling 测试异步轮询场景
// 使用 Mock 的 StatusOverride 模拟 release 从 progressing 变为 deployed
func TestHelmRelease_AsyncPolling(t testctx.T) {
	mock := helmMockServer(t)
	ctx := context.Background()
	_ = e2e.NewClient()

	releaseName := "e2e-poll-" + fixtures.RandomSuffix()
	namespace := "default"
	projectCode := "e2e-project"
	clusterID := "BCS-K8S-E2E"

	// 设置状态覆盖：Create 后 Get 返回 pending-install
	mock.SetStatusOverride(releaseName, "pending-install")

	t.Cleanup(func() {
		mock.SetStatusOverride(releaseName, "")
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = executeAction(cleanupCtx, t, "delete", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
	})

	// Create 返回 progressing
	t.Run("Create_ReturnsProgressing", func(t testctx.T) {
		result, err := executeAction(ctx, t, "create", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
			"repository":     "e2e-repo",
			"chart":          "nginx",
			"version":        "1.0.0",
		})
		require.NoError(t, err)
		require.True(t, result.Success)
		assert.False(t, result.ComponentReady)
		assert.Equal(t, "progressing", result.ComponentPhase)
	})

	// Get 在 pending 状态时返回 Ready=false
	t.Run("Get_WhilePending_ReturnsNotReady", func(t testctx.T) {
		result, err := executeAction(ctx, t, "get", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
		require.NoError(t, err)
		require.True(t, result.Success)
		assert.False(t, result.ComponentReady, "pending 状态应返回 Ready=false")
	})

	// 清除状态覆盖，模拟 release 变为 deployed
	mock.SetStatusOverride(releaseName, "")

	// Get 在 deployed 时返回 Ready=true
	t.Run("Get_AfterDeployed_ReturnsReady", func(t testctx.T) {
		result, err := executeAction(ctx, t, "get", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
		require.NoError(t, err)
		require.True(t, result.Success)
		assert.True(t, result.ComponentReady, "deployed 状态应返回 Ready=true")
		assert.Equal(t, "deployed", result.ComponentPhase)
	})
}

// TestHelmRelease_TerminalPhaseFailed 测试 Release 部署失败时的终态响应
// Mock 设置状态为 failed，验证 Get 返回 ComponentReady=false + ComponentPhase=failed
// task-server 的 pollForCompletion 应检测到此终态并立即停止轮询（单元测试已覆盖）
func TestHelmRelease_TerminalPhaseFailed(t testctx.T) {
	mock := helmMockServer(t)
	ctx := context.Background()
	_ = e2e.NewClient()

	releaseName := "e2e-fail-" + fixtures.RandomSuffix()
	namespace := "default"
	projectCode := "e2e-project"
	clusterID := "BCS-K8S-E2E"

	t.Cleanup(func() {
		mock.SetStatusOverride(releaseName, "")
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, _ = executeAction(cleanupCtx, t, "delete", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
	})

	// Create release（mock 默认状态 deployed）
	t.Run("Create", func(t testctx.T) {
		result, err := executeAction(ctx, t, "create", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
			"repository":     "e2e-repo",
			"chart":          "nginx",
			"version":        "1.0.0",
		})
		require.NoError(t, err)
		require.True(t, result.Success)
		assert.False(t, result.ComponentReady)
		assert.Equal(t, "progressing", result.ComponentPhase)
	})

	// 设置状态覆盖为 failed，模拟 Helm Manager 返回部署失败
	mock.SetStatusOverride(releaseName, "failed")

	// Get 在 failed 状态时应返回 ComponentReady=false + ComponentPhase=failed
	t.Run("Get_Failed_ReturnsTerminalPhase", func(t testctx.T) {
		result, err := executeAction(ctx, t, "get", helmComponentType, releaseName, map[string]interface{}{
			"component_type": helmComponentType,
			"project_code":   projectCode,
			"cluster_id":     clusterID,
			"namespace":      namespace,
			"release_name":   releaseName,
		})
		require.NoError(t, err)
		require.True(t, result.Success)
		assert.False(t, result.ComponentReady, "failed 状态应返回 Ready=false")
		assert.Equal(t, "failed", result.ComponentPhase, "应返回终态 phase=failed")
	})
}

// TestHelmRelease_Create_MissingRequiredFields 测试缺少必填字段时的错误处理
func TestHelmRelease_Create_MissingRequiredFields(t testctx.T) {
	ctx := context.Background()

	tests := []struct {
		name   string
		config map[string]interface{}
	}{
		{
			name: "MissingProjectCode",
			config: map[string]interface{}{
				"component_type": helmComponentType,
				"cluster_id":     "BCS-K8S-00000",
				"namespace":      "default",
				"release_name":   "test-release",
				"repository":     "repo",
				"chart":          "nginx",
			},
		},
		{
			name: "MissingChart",
			config: map[string]interface{}{
				"component_type": helmComponentType,
				"project_code":   "proj",
				"cluster_id":     "BCS-K8S-00000",
				"namespace":      "default",
				"release_name":   "test-release",
				"repository":     "repo",
			},
		},
		{
			name: "MissingReleaseName",
			config: map[string]interface{}{
				"component_type": helmComponentType,
				"project_code":   "proj",
				"cluster_id":     "BCS-K8S-00000",
				"namespace":      "default",
				"repository":     "repo",
				"chart":          "nginx",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t testctx.T) {
			result, err := executeAction(ctx, t, "create", helmComponentType, "bad-release", tc.config)
			if err != nil {
				return
			}
			assert.False(t, result.Success, "create with missing fields should fail")
		})
	}
}
