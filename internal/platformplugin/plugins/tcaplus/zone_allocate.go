package tcaplus

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	zoneIDLowerBound = 1
	zoneIDUpperBound = 99999
	zoneNameMaxBytes = 63
	// zoneAllocateMaxConflicts 是目标 ZoneID 被他人抢占后换 ID 重试的上限。
	zoneAllocateMaxConflicts = 5
	// omsCodeInvalidParam 是 OMS 通用参数错误码：重复 ID / 名称、名称非法、ID 越界、存在未完结事务都返回该码。
	omsCodeInvalidParam = 102
)

// zoneRange 是托管组件声明的 ZoneID 分配闭区间。
type zoneRange struct {
	Min int64 `json:"min"`
	Max int64 `json:"max"`
}

func validateZoneRange(r *zoneRange) error {
	if r == nil {
		return types.ErrValidation("zone_range", "zone_range is required for managed zones")
	}
	if r.Min < zoneIDLowerBound || r.Max > zoneIDUpperBound || r.Min > r.Max {
		return types.ErrValidation("zone_range",
			fmt.Sprintf("zone_range must satisfy %d <= min <= max <= %d", zoneIDLowerBound, zoneIDUpperBound))
	}
	return nil
}

// sanitizeASCIIZoneIdentifier 将 OMS Zone 名称中非 ASCII 字母、数字、下划线的字符替换为下划线。
func sanitizeASCIIZoneIdentifier(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// managedZoneName 由环境名（可选）与组件 ID 派生 Zone 名称：
//   - 有环境名：bkenv_<env_name>_<component_id>（超过 63 字节上限时自动截断 env_name 段）
//   - 无环境名：bkenv_<component_id>
//
// OMS 名称只允许字母、数字与下划线。
func managedZoneName(componentID string, envNames ...string) string {
	const prefix = "bkenv_"
	cmpPart := sanitizeASCIIZoneIdentifier(componentID)
	var envPart string
	if len(envNames) > 0 {
		envPart = strings.Trim(sanitizeASCIIZoneIdentifier(strings.TrimSpace(envNames[0])), "_")
	}
	if envPart == "" {
		return prefix + cmpPart
	}
	maxEnvLen := zoneNameMaxBytes - len(prefix) - 1 - len(cmpPart)
	if maxEnvLen <= 0 {
		return prefix + cmpPart
	}
	if len(envPart) > maxEnvLen {
		envPart = strings.TrimRight(envPart[:maxEnvLen], "_")
	}
	if envPart == "" {
		return prefix + cmpPart
	}
	return prefix + envPart + "_" + cmpPart
}

// isOwnManagedZoneName 判断 Zone 名称是否符合本组件的托管派生命名（bkenv_<env_name>_<cmp_id> 或 bkenv_<cmp_id>）。
func isOwnManagedZoneName(zoneName, componentID string) bool {
	cmpPart := sanitizeASCIIZoneIdentifier(componentID)
	if cmpPart == "" {
		return false
	}
	if zoneName == "bkenv_"+cmpPart {
		return true
	}
	return strings.HasPrefix(zoneName, "bkenv_") && strings.HasSuffix(zoneName, "_"+cmpPart)
}

func isOMSBusinessCode(err error, code int) bool {
	var businessErr *OMSBusinessError
	return errors.As(err, &businessErr) && businessErr.RawCode == code
}

// allocateManagedZone 在 zone_range 内为本组件找回或新建唯一的托管 Zone。
//
// 顺序：按名称找回（崩溃恢复）→ 取最小空闲 ID 建区 → 建区返回 102 时重新列举，
// 出现本组件名称则沿用，目标 ID 被他人占用则换下一个，其余情况原样上报。
func (p *tcaplusPlugin) allocateManagedZone(ctx context.Context, input createInput) (ZoneState, error) {
	name := managedZoneName(input.ComponentID, input.EnvironmentName)
	baseName := managedZoneName(input.ComponentID)
	if len(name) > zoneNameMaxBytes {
		return ZoneState{}, types.ErrValidation("component_id",
			fmt.Sprintf("derived zone name %q exceeds %d bytes", name, zoneNameMaxBytes))
	}
	createToken := managedCreateToken(input.ComponentID, input.SetID)
	zoneTag := managedZoneTag(input.ComponentID, createToken)
	newState := func(zoneID int64, zoneName string) ZoneState {
		return ZoneState{
			ZoneKey:        "world-m0",
			ZoneID:         zoneID,
			ZoneName:       zoneName,
			Source:         "managed",
			ZoneTag:        zoneTag,
			CreateToken:    createToken,
			Phase:          phaseCreating,
			LastModifiedAt: p.clock().UTC().Format(time.RFC3339),
		}
	}

	zones, err := p.omsClient.ListAppZones(ctx, input.AppID)
	if err != nil {
		return ZoneState{}, types.ErrOperationFailed("list tcaplus zones in app", err)
	}
	conflicts := 0
	for {
		if own, ok := findZoneByNames(zones, name, baseName); ok {
			if err := p.verifyOwnZone(ctx, input, own.ZoneID, own.ZoneName, zoneTag); err != nil {
				return ZoneState{}, err
			}
			p.logger.Info("tcaplus managed zone recovered by name",
				zap.String("component_id", input.ComponentID),
				zap.Int64("zone_id", own.ZoneID),
				zap.String("zone_name", own.ZoneName),
			)
			return newState(own.ZoneID, own.ZoneName), nil
		}

		zoneID, ok := lowestFreeZoneID(zones, *input.ZoneRange)
		if !ok {
			return ZoneState{}, types.ErrValidation("zone_range", fmt.Sprintf(
				"ZONE_RANGE_EXHAUSTED: no free zone id in [%d, %d] of app %d",
				input.ZoneRange.Min, input.ZoneRange.Max, input.AppID))
		}
		_, createErr := p.omsClient.CreateZone(ctx, CreateZoneRequest{
			SetID:    input.SetID,
			AppID:    input.AppID,
			ZoneID:   zoneID,
			ZoneName: name,
			ZoneTag:  zoneTag,
		})
		if createErr == nil {
			p.logger.Info("tcaplus managed zone allocated",
				zap.String("component_id", input.ComponentID),
				zap.Int64("set_id", input.SetID),
				zap.Int64("zone_id", zoneID),
				zap.String("zone_name", name),
			)
			return newState(zoneID, name), nil
		}
		if !isOMSBusinessCode(createErr, omsCodeInvalidParam) {
			return ZoneState{}, types.ErrOperationFailed("create tcaplus zone", createErr)
		}

		zones, err = p.omsClient.ListAppZones(ctx, input.AppID)
		if err != nil {
			return ZoneState{}, types.ErrOperationFailed("list tcaplus zones in app", err)
		}
		if _, ok := findZoneByNames(zones, name, baseName); ok {
			continue
		}
		conflicts++
		if !zoneIDTaken(zones, zoneID) || conflicts >= zoneAllocateMaxConflicts {
			return ZoneState{}, types.ErrOperationFailed("create tcaplus zone", createErr)
		}
		p.logger.Info("tcaplus zone id taken concurrently, trying next",
			zap.String("component_id", input.ComponentID),
			zap.Int64("zone_id", zoneID),
		)
	}
}

// verifyOwnZone 按 ID 精确查询（列表不返回 zone_tag），确认同名 Zone 由本组件在同一 Set 下创建。
func (p *tcaplusPlugin) verifyOwnZone(
	ctx context.Context, input createInput, zoneID int64, name, zoneTag string,
) error {
	info, err := p.omsClient.GetZone(ctx, input.AppID, zoneID)
	if err != nil {
		return types.ErrOperationFailed("query tcaplus zone", err)
	}
	if info.SetID != input.SetID || info.ZoneTag != zoneTag {
		return types.ErrResourceExists("tcaplus_zone", "ZONE_NAME_CONFLICT:"+name,
			fmt.Sprintf("zone_id=%d,set_id=%d", zoneID, info.SetID))
	}
	return nil
}

func findZoneByNames(zones []ZoneInfo, names ...string) (ZoneInfo, bool) {
	for _, target := range names {
		if target == "" {
			continue
		}
		for _, zone := range zones {
			if zone.ZoneName == target {
				return zone, true
			}
		}
	}
	return ZoneInfo{}, false
}

func zoneIDTaken(zones []ZoneInfo, zoneID int64) bool {
	for _, zone := range zones {
		if zone.ZoneID == zoneID {
			return true
		}
	}
	return false
}

func lowestFreeZoneID(zones []ZoneInfo, r zoneRange) (int64, bool) {
	used := make(map[int64]struct{}, len(zones))
	for _, zone := range zones {
		used[zone.ZoneID] = struct{}{}
	}
	for id := r.Min; id <= r.Max; id++ {
		if _, ok := used[id]; !ok {
			return id, true
		}
	}
	return 0, false
}
