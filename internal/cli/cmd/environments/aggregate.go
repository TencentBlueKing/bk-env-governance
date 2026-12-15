// Package environments provides CLI commands for environments and templates.
package environments

import (
	"context"
	"errors"
	"fmt"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	compapi "github.com/Tencent/bk-env-governance/internal/apiclient/component"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

// componentPageSize 为组件子查询的固定页大小，与 --page-size（环境列表分页）完全隔离。
const componentPageSize = 100

// maxComponentPages 为组件翻页的硬性页数上限，用于在后端行为异常时兜底防止无界循环。
//
// 取值 1000 的理由：单页固定 componentPageSize=100，上限即 10 万个组件实例，
// 比任何真实环境的组件规模（statistics.totalComponents 量级为个位到百位）高若干个数量级，
// 正常数据不可能触达；命中只可能是后端未按 page 收敛（如忽略 page 参数持续返回新数据）。
// 命中上限时**返回错误而非静默截断** —— Q7 已裁定不做截断，
// fail-fast 优于给脚本一份看起来成功却不完整的输出（G-4）。
const maxComponentPages = 1000

// strippedComponentKeys 为聚合输出必须剔除的草稿相关键：
// 聚合结果只表达「已部署生效」的配置，未部署草稿不进入输出。
var strippedComponentKeys = []string{"desiredConfig", "hasPendingChanges", "pendingChangeType"}

// sanitizeComponentInstance 浅拷贝实例后剔除草稿键。
// 不重命名、不裁剪其他字段、不补默认值，后端新增字段自动透传。
func sanitizeComponentInstance(inst map[string]interface{}) map[string]interface{} {
	sanitized := make(map[string]interface{}, len(inst))
	for k, v := range inst {
		sanitized[k] = v
	}
	for _, key := range strippedComponentKeys {
		delete(sanitized, key)
	}
	return sanitized
}

// stringField 读取字符串字段，缺失或类型不符时返回空字符串。
func stringField(m map[string]interface{}, key string) string {
	v, ok := m[key].(string)
	if !ok {
		return ""
	}
	return v
}

// aggregateEnvironmentComponents 拉取目标环境的组件实例集合。
// 返回值恒为非 nil 切片，保证空环境序列化为 [] 而非 null。
//
// 错误语义：任一页失败即整体失败（fail-fast，E-1），且聚合全程不向 stdout 写入任何字节 ——
// 本文件不含任何 fmt.Fprint*(cmd.OutOrStdout(), ...) 或进度输出，调用方在聚合成功返回后
// 才执行 PrintSingle / PrintList（E-2 / R-7 / AC-08）。
// 返回前统一经 redactAggregationError 兜底脱敏（SEC-6：错误路径不在脱敏例外范围内）。
func aggregateEnvironmentComponents(
	ctx context.Context,
	apiClient *apiclient.Client,
	space string,
	envID string,
) ([]interface{}, error) {
	components, err := collectEnvironmentComponents(ctx, apiClient, space, envID)
	if err != nil {
		return nil, redactAggregationError(err)
	}
	return components, nil
}

// redactAggregationError 在错误离开本命令前做脱敏兜底。
//
// root.go 错误输出通路核对结论（只读核对，未修改 root.go）：
// `internal/cli/cmd/root.go` 的 Execute / executeForTest **没有**调用
// `cmdutil.PrintSafeError`，而是经 formatCLIError 直接调用 `redact.SafeErrorMessage`，
// 效果等价 —— 真实 CLI 的 stderr 输出已被脱敏。此处仍做一层兜底，使本命令返回的 error
// 自身即已脱敏，不依赖上层入口的实现细节（SEC-6 / FR-019 / AC-08）。
// 仅在脱敏确实改变了文本时才重建 error（此时安全优先于错误链）；未命中敏感片段时原样返回，
// 保留 %w 链以便 errors.Is / errors.As 继续可用。
func redactAggregationError(err error) error {
	if err == nil {
		return nil
	}
	safe := redact.SafeErrorMessage(err)
	if safe == err.Error() {
		return err
	}
	return errors.New(safe)
}

// collectEnvironmentComponents 按页拉取并汇总目标环境的组件实例。
func collectEnvironmentComponents(
	ctx context.Context,
	apiClient *apiclient.Client,
	space string,
	envID string,
) ([]interface{}, error) {
	cc, err := apiClient.ComponentClient()
	if err != nil {
		return nil, fmt.Errorf("creating typed component client: %w", err)
	}

	components := make([]interface{}, 0)
	seen := make(map[string]struct{})
	pageSize := int32(componentPageSize)
	// received 累计后端返回的原始条数，用于与后端 total 比较判定翻页终止。
	received := 0

	for page := int32(1); ; page++ {
		// T-0：与响应数据形状无关的硬性兜底。后端若不按 page 收敛（例如忽略 page
		// 持续返回新数据），T-1 / T-2 / T-3 均可能不成立，此处防止无界请求与无界内存增长。
		if page > maxComponentPages {
			return nil, fmt.Errorf(
				"listing components of environment %s: reached the %d page safety limit "+
					"without converging (received %d instances)",
				envID, maxComponentPages, received,
			)
		}

		params := &compapi.ComponentServiceListInstancesParams{Page: &page, PageSize: &pageSize}
		resp, err := cc.ComponentServiceListInstances(ctx, space, envID, params)
		if err != nil {
			return nil, fmt.Errorf("listing components of environment %s (page %d): %w", envID, page, err)
		}

		data, err := apiclient.ParseResponseRaw(resp)
		if err != nil {
			return nil, fmt.Errorf("parsing components of environment %s (page %d): %w", envID, page, err)
		}

		raw, present := data["instances"]
		instances, isArray := raw.([]interface{})
		if !present || !isArray {
			// 区分「合法空页」与「契约异常」：total > 0 却读不到 instances 数组，说明响应形状异常
			// （后端改键名 / 返回体损坏）。静默当空页会让脚本拿到 components: [] 且 exit 0，
			// 与 FR-013「组件数量必须与后端实际数量一致」冲突，因此 fail-fast。
			if total, ok := intField(data, "total"); ok && total > 0 {
				return nil, fmt.Errorf(
					"parsing components of environment %s (page %d): instances field is missing "+
						"while total is %d",
					envID, page, total,
				)
			}
			break // T-1：total 为 0 或缺失时按空页正常收尾
		}
		if len(instances) == 0 {
			break // T-1：本页无数据，正常收尾
		}
		received += len(instances)

		progressed, idCarrying := collectComponentPage(instances, seen, &components)

		if total, ok := intField(data, "total"); ok && total > 0 && received >= total {
			break // T-2：已累计到后端声明的总数
		}
		if idCarrying == 0 {
			// 契约异常：本页非空却无任何实例携带 componentId（真实网关必然返回该字段）。
			// 此时既无法去重、也无法判定进展，缺 componentId 的实例更不得被用来伪造进展
			// （否则可诱导无界循环），因此按 fail-fast 返回可定位错误。
			return nil, fmt.Errorf(
				"parsing components of environment %s (page %d): %d instances carry no componentId",
				envID, page, len(instances),
			)
		}
		if progressed == 0 {
			break // T-3：本页未新增任何 componentId（后端忽略 page 或整页重复），防死循环
		}
		// 注意：禁止以 len(instances) < pageSize 作为终止条件 ——
		// 后端可能下调 pageSize（请求 100 实际返回 10），该条件会在第一页误判结束并静默丢数据。
	}

	return components, nil
}

// collectComponentPage 去重并净化本页实例。
//
// 返回值：
//   - progressed：本页新增的、带 componentId 的实例条数。**只有它**能代表翻页进展 ——
//     缺 componentId 的实例无法去重，若计入进展就能被异常后端用来伪造进展并诱导无界循环。
//   - idCarrying：本页携带 componentId 的实例条数（含重复）。为 0 表示整页都读不到该字段，
//     属契约异常，由调用方 fail-fast。
//
// 缺 componentId 的实例仍然被追加进结果（CLI 不裁剪后端数据），只是不参与去重与进展判定。
//
// 环境归属不在 CLI 侧判定：后端 ListInstances 路由已按环境表数字主键
// 对 environment_id 做严格等值过滤（见 internal/component/service.go），
// 跨环境实例不可能出现在响应中，`environment_id IS NULL` 的空间级组件也被天然排除。
// 响应中的 environmentId 是数字主键的字符串形式，与命令行传入的业务环境 ID
// （如 env-abc123）本就不同源，CLI 侧再做等值比较只会误删全部组件。
// 因此 CLI 对本路由的实例集合是纯透传，AC-12（空间级组件不出现在输出中）
// 由 E2E-5 在真实网关上验证。
func collectComponentPage(
	instances []interface{},
	seen map[string]struct{},
	components *[]interface{},
) (progressed, idCarrying int) {
	for _, raw := range instances {
		inst, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		id := stringField(inst, "componentId")
		if id != "" {
			idCarrying++
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			progressed++
		}
		*components = append(*components, sanitizeComponentInstance(inst))
	}
	return progressed, idCarrying
}

// intField 读取整型字段：ParseResponseRaw 后的数值为 float64。
func intField(m map[string]interface{}, key string) (int, bool) {
	v, ok := m[key].(float64)
	if !ok {
		return 0, false
	}
	return int(v), true
}
