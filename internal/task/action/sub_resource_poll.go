package action

import (
	"fmt"
	"time"

	"go.uber.org/zap"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/internal/task/actionctx"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	storemodel "github.com/Tencent/bk-env-governance/pkg/store/model"
)

// awaitSubResources 轮询 pending 子资源直至终态或超时，每轮先持久化在途工单号，并将各轮最新结果合并回响应。
func (a *ComponentInstanceAction) awaitSubResources(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	pluginReq *plugin.ExecuteComponentRequest,
	resp *plugin.ExecuteComponentResponse,
) (final *plugin.ExecuteComponentResponse, roundErr error) {
	platformCtx, err := plugin.PlatformContextFromConfig(p.Config)
	if err != nil || platformCtx == nil || len(platformCtx.SubPlan) == 0 {
		// 解析错误由 applySubResourceResults 统一报告
		return resp, nil
	}
	results, _, err := plugin.ParseSubResults(resp.Output)
	if err != nil {
		return resp, nil
	}
	plan := platformCtx.SubPlan
	latest := make(map[string]plugin.SubResult, len(results))
	for _, r := range results {
		latest[subResourceKey(r.SubType, r.SlotKey)] = r
	}
	pending := pendingSubOps(plan, latest)
	if len(pending) == 0 {
		return resp, nil
	}

	final = resp
	interval, deadline := a.subPollInterval, time.Now().Add(a.subPollTimeout)
	if interval <= 0 {
		interval = defaultPollInterval
	}
	if a.subPollTimeout <= 0 {
		deadline = time.Now().Add(resolvePollTimeout(ctx.Context(), p))
	}
	for len(pending) > 0 {
		a.persistPendingSubResources(ctx, inst, p, pending, latest)
		if !time.Now().Add(interval).Before(deadline) {
			break
		}
		select {
		case <-ctx.Context().Done():
			return final, fmt.Errorf("context cancelled while polling sub resources of %s: %w",
				p.ComponentID, ctx.Context().Err())
		case <-time.After(interval):
		}

		roundResp, err := a.pollSubResourcesOnce(ctx, p, pluginReq, final, pending)
		if err != nil {
			if a.logger != nil {
				a.logger.Warn("Sub resource poll failed, will retry",
					zap.String("component_id", p.ComponentID), zap.Error(err))
			}
			continue
		}
		roundResults, _, err := plugin.ParseSubResults(roundResp.Output)
		if err != nil {
			if a.logger != nil {
				a.logger.Warn("Sub resource poll returned invalid results, will retry",
					zap.String("component_id", p.ComponentID), zap.Error(err))
			}
			continue
		}
		for _, r := range roundResults {
			key := subResourceKey(r.SubType, r.SlotKey)
			if prev, ok := latest[key]; ok {
				// 观测状态跨轮累积，避免续查轮未回报的字段（如 account_id）丢失
				r.Observed = mergeObserved(prev.Observed, r.Observed)
				latest[key] = r
			}
		}
		if p.Action == ActionDelete {
			// 删除续查由插件 Delete 承担：子资源全部完成后插件继续销毁本体，以最新一轮输出为准
			final = roundResp
			if !roundResp.Success {
				roundErr = fmt.Errorf("plugin API call failed: %s (code: %s)",
					roundResp.ErrorMessage, roundResp.ErrorCode)
				break
			}
		}
		pending = pendingSubOps(plan, latest)
	}

	if final.Output == nil {
		final.Output = &structpb.Struct{}
	}
	merged := make([]plugin.SubResult, 0, len(plan))
	for _, op := range plan {
		if r, ok := latest[subResourceKey(op.SubType, op.SlotKey)]; ok {
			merged = append(merged, r)
		}
	}
	if err := plugin.SetSubResults(final.Output, merged); err != nil {
		return final, err
	}
	return final, roundErr
}

// pollSubResourcesOnce 携带 pending 子资源调用插件续查一轮（create/update 走 Get，delete 走 Delete）。
func (a *ComponentInstanceAction) pollSubResourcesOnce(
	ctx actionctx.ExecuteContext,
	p *ComponentInstanceParams,
	pluginReq *plugin.ExecuteComponentRequest,
	last *plugin.ExecuteComponentResponse,
	pending []plugin.SubOp,
) (*plugin.ExecuteComponentResponse, error) {
	roundReq := *pluginReq
	roundReq.Config = proto.Clone(pluginReq.Config).(*structpb.Struct)
	if p.Action != ActionDelete {
		roundReq.Action = ActionGet
		roundReq.Timeout = resolvePollRequestTimeout(p, pluginReq)
		a.mergePollConfig(&roundReq, last)
	}

	platformCtx, err := plugin.PlatformContextFromConfig(p.Config)
	if err != nil {
		return nil, err
	}
	platformCtx.SubPlan = pending
	encoded, err := a.revealedPlatformValue(platformCtx)
	if err != nil {
		return nil, err
	}
	value, err := structpb.NewValue(encoded)
	if err != nil {
		return nil, fmt.Errorf("编码执行上下文失败：%w", err)
	}
	roundReq.Config.Fields[plugin.ConfigKeyPlatform] = value

	resp, err := a.pluginClient.ExecuteComponent(ctx.Context(), &roundReq)
	if err != nil {
		return nil, err
	}
	if !resp.Success && p.Action != ActionDelete {
		return nil, fmt.Errorf("%s (code: %s)", resp.ErrorMessage, resp.ErrorCode)
	}
	return resp, nil
}

// persistPendingSubResources 将本轮仍为 pending 的子资源工单号写回子资源行。
func (a *ComponentInstanceAction) persistPendingSubResources(
	ctx actionctx.ExecuteContext,
	inst *storemodel.ComponentInstance,
	p *ComponentInstanceParams,
	pending []plugin.SubOp,
	latest map[string]plugin.SubResult,
) {
	if a.subResourceStore == nil {
		return
	}
	outcomes := make([]subResourceOutcome, 0, len(pending))
	for _, op := range pending {
		outcomes = append(outcomes, subResourceOutcome{op: op, result: latest[subResourceKey(op.SubType, op.SlotKey)]})
	}
	host, owner := subResourceOwnership(inst, p)
	if err := persistSubResourceOutcomes(
		persistContext(ctx), a.subResourceStore, host, owner, outcomes, time.Now(),
	); err != nil && a.logger != nil {
		a.logger.Warn("Failed to persist pending sub resources",
			zap.String("component_id", p.ComponentID), zap.Error(err))
	}
}

// pendingSubOps 返回最新结果为 pending 的计划项，并带上工单号与最新观测状态供下一轮续查。
func pendingSubOps(plan []plugin.SubOp, latest map[string]plugin.SubResult) []plugin.SubOp {
	var pending []plugin.SubOp
	for _, op := range plan {
		r, ok := latest[subResourceKey(op.SubType, op.SlotKey)]
		if !ok || r.State != plugin.SubStatePending {
			continue
		}
		next := op
		next.Ticket = r.Ticket
		next.Observed = mergeObserved(op.Observed, r.Observed)
		pending = append(pending, next)
	}
	return pending
}

// mergeObserved 返回 base 叠加 overlay 后的新观测状态；两者均为空时返回 nil。
func mergeObserved(base, overlay map[string]any) map[string]any {
	if len(base) == 0 && len(overlay) == 0 {
		return nil
	}
	merged := make(map[string]any, len(base)+len(overlay))
	for k, v := range base {
		merged[k] = v
	}
	for k, v := range overlay {
		merged[k] = v
	}
	return merged
}
