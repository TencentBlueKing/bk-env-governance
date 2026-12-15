package environment

import (
	"context"
	"errors"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// 环境编号存储层哨兵错误，供服务层精确映射为 gRPC 状态码。
var (
	// ErrNumberingInvalidArgument 参数非法（如 count <= 0、起止号段非法、超出平台硬上限等）。
	ErrNumberingInvalidArgument = errors.New("invalid environment numbering argument")
	// ErrNumberingSpaceDisabled 空间未开启环境编号分配开关。
	ErrNumberingSpaceDisabled = errors.New("environment numbering is disabled for space")
	// ErrNumberingCountExceedsLimit 申请编号数量超过空间允许上限。
	ErrNumberingCountExceedsLimit = errors.New("requested number count exceeds space max_count")
	// ErrNumberingRangeOverlap 新号段与空间内已有号段存在重叠。
	ErrNumberingRangeOverlap = errors.New("number range overlaps with existing range")
	// ErrNumberingRangeNotFound 号段不存在。
	ErrNumberingRangeNotFound = errors.New("number range not found")
	// ErrNumberingResourceExhausted 空间内无满足连续长度要求的可用号段。
	ErrNumberingResourceExhausted = errors.New("insufficient contiguous environment numbers")
	// ErrNumberingEnvironmentNotFound 目标环境不存在。
	ErrNumberingEnvironmentNotFound = errors.New("environment not found for numbering")
	// ErrNumberingSpaceMismatch 环境与空间归属不匹配。
	ErrNumberingSpaceMismatch = errors.New("environment does not belong to space")
)

// UpdateSpaceNumberingParams 更新空间编号配置的入参。
// CooldownSeconds 为 nil 时保留原配置值（首次配置时采用默认值 DefaultNumberingCooldownSeconds）；
// 显式传 0 表示关闭冷却期、销毁后立即可复用。
type UpdateSpaceNumberingParams struct {
	SpaceID         string
	Enabled         bool
	MaxCount        int
	CooldownSeconds *int
	ExternalScope   string
	UpdatedBy       string
}

// CreateNumberRangeParams 新增空间专用号段的入参。
type CreateNumberRangeParams struct {
	SpaceID          string
	StartNumber      int64
	EndNumber        int64
	VerificationNote string
	Operator         string
}

// NumberRangeOverview 单个号段的实时容量统计视图（由活跃绑定与冷却期记录动态计算）。
type NumberRangeOverview struct {
	Range                  *model.EnvironmentNumberRange
	TotalCount             int64
	AllocatedCount         int64
	CoolingCount           int64
	RemainingCount         int64
	MaxContiguousAvailable int64
}

// SpaceNumberingSummary 空间号段容量聚合统计。
type SpaceNumberingSummary struct {
	TotalCount             int64
	AllocatedCount         int64
	CoolingCount           int64
	RemainingCount         int64
	MaxContiguousAvailable int64
}

// SpaceNumberingOverview 空间编号配置、号段列表及容量汇总。
type SpaceNumberingOverview struct {
	Config  *model.SpaceEnvironmentNumbering
	Ranges  []NumberRangeOverview
	Summary SpaceNumberingSummary
}

// AllocateResult 单次分配或复用绑定的结果。
type AllocateResult struct {
	Binding      *model.EnvironmentNumberBinding
	AlreadyBound bool
}

// EnvironmentNumberingStore 定义空间环境编号配置、号段管理与事务发号/回收存储接口。
type EnvironmentNumberingStore interface {
	// GetSpaceConfig 获取空间编号配置；若未配置则返回 nil, nil。
	GetSpaceConfig(ctx context.Context, spaceID string) (*model.SpaceEnvironmentNumbering, error)

	// UpsertSpaceConfig 在行锁保护下创建或更新空间编号配置。
	UpsertSpaceConfig(ctx context.Context, params UpdateSpaceNumberingParams) (*model.SpaceEnvironmentNumbering, error)

	// CreateRange 在空间配置行锁保护下校验区间无重叠并新增专用号段。
	CreateRange(ctx context.Context, params CreateNumberRangeParams) (*model.EnvironmentNumberRange, error)

	// SetRangeEnabled 暂停或恢复指定空间下的某个号段；存量已绑定环境不受影响。
	SetRangeEnabled(
		ctx context.Context,
		spaceID, rangeID string,
		enabled bool,
		operator string,
	) (*model.EnvironmentNumberRange, error)

	// GetSpaceOverview 查询空间编号配置、全部号段（按 start_number 升序，含实时容量）及容量汇总。
	GetSpaceOverview(ctx context.Context, spaceID string) (*SpaceNumberingOverview, error)

	// CheckCapacity 只读预检空间开关、上限及号段最大连续可用长度（供预览与 dry-run 使用）。
	CheckCapacity(ctx context.Context, spaceID string, requestedCount int) (*SpaceNumberingSummary, error)

	// AllocateForEnvironment 在单个数据库事务内使用 Best-Fit 策略为环境分配连续正整数编号或复用已有绑定。
	// 加锁顺序固定为：environments -> space_environment_numbering -> environment_number_ranges -> environment_number_bindings。
	AllocateForEnvironment(
		ctx context.Context,
		spaceID, envID, operator string,
	) (*AllocateResult, error)

	// ReleaseForEnvironment 在单个数据库事务内释放指定环境的活跃编号绑定并归档至历史表（幂等）。
	// 加锁顺序固定为：space_environment_numbering -> environment_number_bindings。
	ReleaseForEnvironment(
		ctx context.Context,
		spaceID, envID, operator, reason string,
	) (bool, error)

	// GetBindingByEnvironmentID 查询环境的当前活跃编号绑定；未绑定或已释放返回 nil, nil。
	GetBindingByEnvironmentID(ctx context.Context, envID string) (*model.EnvironmentNumberBinding, error)

	// BatchGetBindingsByEnvironmentIDs 批量查询多个环境的当前活跃编号绑定，返回 environment_id -> binding 映射。
	BatchGetBindingsByEnvironmentIDs(
		ctx context.Context,
		envIDs []string,
	) (map[string]*model.EnvironmentNumberBinding, error)
}
