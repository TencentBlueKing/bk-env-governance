package tcaplus

import (
	"context"
	"fmt"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// cleanZoneTrans 在 Create/Update/Delete 写入 OMS 之前消化掉残留工单与卡住事务。
//
// 这是 avatar 现网验证过最关键的一步：不做这一步，OMS 会因为"上一次的工单还卡着"
// 直接拒绝同表的新申请，使得本组件无法自愈，必须人工 abort。
//
// 实现要点：
//   - 按 (set_id, app_id, zone_id) 维度逐个清理；多 Zone 失败 fail-fast，避免污染后续步骤
//   - 不修改 state，因为清理本身不变更可声明状态；只在日志层暴露每 Zone 的清理结果
//   - 返回错误时使用 types.ErrOperationFailed，便于上层判定是否可重试
func (p *tcaplusPlugin) cleanZoneTrans(ctx context.Context, setID, appID int64, zoneIDs []int64) error {
	if p.omsClient == nil {
		return types.ErrPrerequisiteNotMet("tcaplus OMS client is not configured")
	}
	for _, zoneID := range zoneIDs {
		res, err := p.omsClient.CleanZoneTrans(ctx, CleanZoneTransRequest{
			SetID:  setID,
			AppID:  appID,
			ZoneID: zoneID,
		})
		if err != nil {
			return types.ErrOperationFailed(
				fmt.Sprintf("clean tcaplus zone transactions for zone %d", zoneID),
				err,
			)
		}
		if res == nil {
			continue
		}
		if len(res.AbortedApplyIDs) > 0 || len(res.AdvancedTransactionIDs) > 0 {
			p.logger.Info("tcaplus zone transactions cleaned",
				zap.Int64("set_id", setID),
				zap.Int64("zone_id", zoneID),
				zap.Strings("aborted_apply_ids", res.AbortedApplyIDs),
				zap.Strings("advanced_transaction_ids", res.AdvancedTransactionIDs),
			)
		}
	}
	return nil
}

// stateZoneIDs 把 state 中的 zones_state 投影为 ID 列表，供 Update/Delete 入口取目标 Zone。
func stateZoneIDs(zones []ZoneState) []int64 {
	if len(zones) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(zones))
	out := make([]int64, 0, len(zones))
	for _, z := range zones {
		if _, ok := seen[z.ZoneID]; ok {
			continue
		}
		seen[z.ZoneID] = struct{}{}
		out = append(out, z.ZoneID)
	}
	return out
}
