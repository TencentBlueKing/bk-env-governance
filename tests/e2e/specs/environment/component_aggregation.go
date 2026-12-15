package environment

import (
	"context"
	"fmt"
	"time"

	"github.com/onsi/gomega"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

// 本文件覆盖 Story 137024826（bkenv get env 聚合组件输入/输出值）所依赖的**网关契约**：
// CLI 输出层行为（json/yaml 结构、flag 宽容语义、脱敏例外、fail-fast）由
// internal/cli 的单测与集成测试覆盖，缺口说明见 spec §13.4 与 tests/e2e/TEST_PLAN.md。

const (
	// componentAggregationEnvScopedCount 为环境域组件数量，≥2 用于验证多实例聚合。
	componentAggregationEnvScopedCount = 3
	// componentAggregationPageSize 故意小于组件总数，强制走翻页路径（对应 FR-013 / AC-07）。
	componentAggregationPageSize = 2
	// componentAggregationTimeout 为组件实例可见的等待上限（异步一律 Eventually，不用固定 sleep）。
	componentAggregationTimeout = 60 * time.Second
	// componentAggregationPoll 为轮询间隔。
	componentAggregationPoll = 2 * time.Second
	// componentAggregationMaxPages 为翻页保护上限，防止后端异常时死循环。
	componentAggregationMaxPages = 20
)

// TestEnvironment_ComponentAggregation_Story137024826 验证网关按环境返回含
// inputConfig 与 outputValues 的组件实例，且可翻页拉全、不混入空间级组件。
func TestEnvironment_ComponentAggregation_Story137024826(t testctx.T) {
	t.Helper()
	cli := e2e.NewClient()
	ctx := context.Background()

	// E2E-1：Arrange —— space + environment + 3 个环境域组件（其一含敏感样例）+ 1 个空间级组件。
	// 全部资源随机后缀命名，清理经 t.Cleanup（testctx 已桥接到 Ginkgo DeferCleanup）。
	spaceID := createSpaceForEnv(t)
	t.Cleanup(func() {
		_, _ = cli.Space.Delete(ctx, spaceID, true)
	})

	envID := componentAggregationCreateEnv(t, cli, spaceID)
	templateID := createPublishedTemplate(t, cli, spaceID)
	t.Cleanup(func() {
		_, _ = cli.Component.DeleteTemplate(ctx, templateID)
	})

	envScopedIDs := make(map[string]struct{}, componentAggregationEnvScopedCount)
	for i := 0; i < componentAggregationEnvScopedCount; i++ {
		// 第 1 个组件的 inputConfig 携带 password 样例：CLI 侧的脱敏例外与 table 路径的
		// 脱敏回归都以该形状为输入（断言在 internal/cli 单测层，本用例只保证契约可产出该形状）。
		componentID := componentAggregationCreateEnvScoped(t, cli, spaceID, envID, templateID, i == 0)
		envScopedIDs[componentID] = struct{}{}
	}

	spaceScopedID := componentAggregationCreateSpaceScoped(t, cli, spaceID, templateID)

	// E2E-2：环境详情响应含 status（对应 FR-012：状态直接取自 GetEnvironment，不触发状态同步）。
	envResp, err := cli.Environment.Get(ctx, spaceID, envID)
	require.NoError(t, err)
	envDetail := getMap(t, envResp.JSON, "environment")
	require.Contains(t, envDetail, "status", "环境详情必须直接返回 status 字段")
	require.NotEmpty(t, getString(t, envDetail, "status"))

	// E2E-6：组件创建后实例可见性为异步，统一用 Eventually 轮询，禁止固定 sleep。
	gomega.NewWithT(t).Eventually(func(g gomega.Gomega) {
		resp, listErr := cli.Component.ListInstances(ctx, spaceID, envID, 1, 100)
		g.Expect(listErr).NotTo(gomega.HaveOccurred())
		g.Expect(componentAggregationInstances(resp.JSON)).
			To(gomega.HaveLen(componentAggregationEnvScopedCount))
	}).WithTimeout(componentAggregationTimeout).
		WithPolling(componentAggregationPoll).
		Should(gomega.Succeed(), "环境域组件实例必须在超时前全部可见")

	// E2E-4：带分页参数逐页请求可拉全，累计条数 == total。
	collected, total := componentAggregationCollectAllPages(t, cli, spaceID, envID)
	require.Equal(t, total, len(collected), "逐页累计条数必须等于后端声明的 total")
	require.Equal(t, componentAggregationEnvScopedCount, total,
		"total 必须等于该环境下创建的环境域组件数")

	for componentID, instance := range collected {
		// E2E-3：响应项含 inputConfig 与 outputValues —— P-1（不逐组件调 GetInstance /
		// GetOutputValues）的关键前提。此断言失败即说明 TR-006 触发，需回 spec 修订聚合方案。
		require.Contains(t, instance, "inputConfig",
			"组件 %s 的列表响应项必须含 inputConfig", componentID)
		require.Contains(t, instance, "outputValues",
			"组件 %s 的列表响应项必须含 outputValues", componentID)

		// E2E-5：集合仅含目标环境的环境域组件（按创建的组件 ID 集合逐一核对）。
		require.Contains(t, envScopedIDs, componentID, "出现了非本用例创建的组件 %s", componentID)

		// 契约事实（与 spec 假设 A-2 不一致，实测结论）：环境域实例的 environmentId 为
		// 环境的**内部数字 ID**（internal/component/converter.go 以 %d 序列化环境表主键），
		// 而非命令行/路由使用的业务 ID（env-xxxxxxxx）。因此该字段只能用于「是否为空间级实例」
		// 的判定，不能与业务环境 ID 做等值比较。
		instanceEnvID := getString(t, instance, "environmentId")
		require.NotEmpty(t, instanceEnvID, "环境域组件的 environmentId 不得为空")
		require.NotEqual(t, envID, instanceEnvID,
			"若此断言失败说明网关已改为返回业务环境 ID，需同步修订 spec A-2 与 CLI 侧过滤实现")
	}

	// E2E-5：空间级组件不出现在环境域组件集合中。
	_, leaked := collected[spaceScopedID]
	require.False(t, leaked, "空间级组件 %s 不得出现在环境域组件集合中", spaceScopedID)
}

// componentAggregationCreateEnv 创建一个用于聚合验证的环境。
func componentAggregationCreateEnv(t testctx.T, cli *client.Client, spaceID string) string {
	t.Helper()
	ctx := context.Background()

	resp, err := cli.Environment.Create(ctx, spaceID, map[string]interface{}{
		"name":        "aggr-env-" + fixtures.RandomSuffix(),
		"displayName": "Component Aggregation Env",
		"description": "E2E environment for story 137024826 component aggregation",
	})
	require.NoError(t, err)

	envID := getString(t, getMap(t, resp.JSON, "environment"), "environmentId")
	require.NotEmpty(t, envID)
	t.Cleanup(func() {
		_, _ = cli.Environment.DeleteWithForce(ctx, spaceID, envID, true)
	})

	return envID
}

// componentAggregationCreateEnvScoped 在目标环境下创建一个环境域组件实例。
// withSensitive 为 true 时 inputConfig 携带 password 样例。
func componentAggregationCreateEnvScoped(
	t testctx.T,
	cli *client.Client,
	spaceID, envID, templateID string,
	withSensitive bool,
) string {
	t.Helper()
	ctx := context.Background()

	suffix := fixtures.RandomSuffix()
	inputConfig := map[string]interface{}{"version": "8.0"}
	if withSensitive {
		inputConfig["password"] = "e2e-" + suffix[:8]
	}

	resp, err := cli.Component.CreateInstance(ctx, spaceID, envID, map[string]interface{}{
		"templateId":   templateID,
		"name":         fmt.Sprintf("e2eAggr%s", suffix[:12]),
		"displayName":  "E2E Aggregation Component",
		"componentRef": fmt.Sprintf("aggr-%s", suffix[:8]),
		"description":  "E2E env-scoped component for story 137024826",
		"inputConfig":  inputConfig,
	})
	require.NoError(t, err)

	componentID := getString(t, getMap(t, resp.JSON, "instance"), "componentId")
	require.NotEmpty(t, componentID)
	t.Cleanup(func() {
		_, _ = cli.Component.DeleteInstance(ctx, componentID)
	})

	return componentID
}

// componentAggregationCreateSpaceScoped 在同一空间下创建一个空间级组件实例。
func componentAggregationCreateSpaceScoped(
	t testctx.T,
	cli *client.Client,
	spaceID, templateID string,
) string {
	t.Helper()
	ctx := context.Background()

	suffix := fixtures.RandomSuffix()
	resp, err := cli.Component.CreateSpaceScopedComponent(ctx, spaceID, map[string]interface{}{
		"templateId":  templateID,
		"name":        fmt.Sprintf("e2eAggrShared%s", suffix[:12]),
		"displayName": "E2E Aggregation Space Scoped Component",
		"description": "E2E space-scoped component for story 137024826",
		"inputConfig": map[string]interface{}{"version": "8.0"},
	})
	require.NoError(t, err)

	componentID := getString(t, getMap(t, resp.JSON, "instance"), "componentId")
	require.NotEmpty(t, componentID)
	t.Cleanup(func() {
		_, _ = cli.Component.DeleteSpaceScopedComponent(ctx, spaceID, componentID)
	})

	return componentID
}

// componentAggregationCollectAllPages 复用既有 ComponentClient.ListInstances 逐页拉全，
// 返回按 componentId 去重后的实例集合与后端声明的 total。
func componentAggregationCollectAllPages(
	t testctx.T,
	cli *client.Client,
	spaceID, envID string,
) (map[string]map[string]interface{}, int) {
	t.Helper()
	ctx := context.Background()

	collected := make(map[string]map[string]interface{})
	total := 0

	for page := 1; page <= componentAggregationMaxPages; page++ {
		resp, err := cli.Component.ListInstances(ctx, spaceID, envID, page, componentAggregationPageSize)
		require.NoError(t, err)

		if pageTotal := componentAggregationTotal(resp.JSON); pageTotal > 0 {
			total = pageTotal
		}

		instances := componentAggregationInstances(resp.JSON)
		if len(instances) == 0 {
			break
		}
		for _, instance := range instances {
			collected[getString(t, instance, "componentId")] = instance
		}
		if total > 0 && len(collected) >= total {
			break
		}
	}

	return collected, total
}

// componentAggregationInstances 从列表响应中提取 instances 数组，形状异常时返回 nil。
// 该函数在 Eventually 轮询体内被调用，因此不做断言、不中断用例。
func componentAggregationInstances(payload map[string]interface{}) []map[string]interface{} {
	if payload == nil {
		return nil
	}
	raw, ok := payload["instances"].([]interface{})
	if !ok {
		return nil
	}

	instances := make([]map[string]interface{}, 0, len(raw))
	for _, item := range raw {
		instance, ok := item.(map[string]interface{})
		if !ok {
			return nil
		}
		instances = append(instances, instance)
	}
	return instances
}

// componentAggregationTotal 读取列表响应的 total 字段，缺失或类型不符时返回 0。
func componentAggregationTotal(payload map[string]interface{}) int {
	if payload == nil {
		return 0
	}
	return int(toFloat64(payload["total"]))
}
