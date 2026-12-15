package model

import "time"

const (
	// MaxEnvironmentNumber 环境编号支持的最大正整数（32 位有符号整数上限）。
	MaxEnvironmentNumber int64 = 2147483647
	// MinEnvironmentNumber 环境编号支持的最小正整数。
	MinEnvironmentNumber int64 = 1
	// DefaultSpaceMaxNumberCount 空间级单环境默认最大申请编号数。
	DefaultSpaceMaxNumberCount = 32
	// PlatformMaxNumberCount 平台服务端硬性单环境最大申请编号数。
	PlatformMaxNumberCount = 32
	// DefaultNumberingCooldownSeconds 环境销毁后编号默认回收冷却时间（秒，默认 10 分钟）。
	DefaultNumberingCooldownSeconds = 600
	// MaxNumberingCooldownSeconds 空间级允许配置的最大冷却时间（秒，7 天）。
	MaxNumberingCooldownSeconds = 7 * 24 * 3600

	// NumberingStatusPending 已声明申请数量，等待首次有效发布分配。
	NumberingStatusPending = "PENDING"
	// NumberingStatusBound 已完成首次发布事务绑定。
	NumberingStatusBound = "BOUND"
)

// SpaceEnvironmentNumbering 空间级环境编号分配配置。
// 并发分配编号与新增/变更号段时，通过对本表对应 space_id 行加 FOR UPDATE 排他锁实现空间内串行互斥。
type SpaceEnvironmentNumbering struct {
	ID              uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	SpaceID         string    `gorm:"size:64;uniqueIndex;not null" json:"space_id"`
	Enabled         bool      `gorm:"default:false;not null" json:"enabled"`
	MaxCount        int       `gorm:"default:32;not null" json:"max_count"`
	CooldownSeconds int       `gorm:"default:600;not null" json:"cooldown_seconds"`
	ExternalScope   string    `gorm:"type:text" json:"external_scope,omitempty"`
	UpdatedBy       string    `gorm:"size:64" json:"updated_by,omitempty"`
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

// TableName returns the table name for SpaceEnvironmentNumbering.
func (SpaceEnvironmentNumbering) TableName() string {
	return "space_environment_numbering"
}

// EnvironmentNumberRange 表示空间专用的连续正整数号段，范围为闭区间 [StartNumber, EndNumber]。
// 号段的已分配数、冷却中数量、剩余可用数与最大连续可用长度均按活跃绑定与冷却期记录实时计算。
type EnvironmentNumberRange struct {
	ID               uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	RangeID          string    `gorm:"size:64;uniqueIndex;not null" json:"range_id"`
	SpaceID          string    `gorm:"size:64;index:idx_space_start,priority:1;not null" json:"space_id"`
	StartNumber      int64     `gorm:"index:idx_space_start,priority:2;not null" json:"start_number"`
	EndNumber        int64     `gorm:"not null" json:"end_number"`
	Enabled          bool      `gorm:"default:true;not null" json:"enabled"`
	VerificationNote string    `gorm:"type:text" json:"verification_note,omitempty"`
	CreatedBy        string    `gorm:"size:64" json:"created_by,omitempty"`
	UpdatedBy        string    `gorm:"size:64" json:"updated_by,omitempty"`
	CreatedAt        time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt        time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

// TableName returns the table name for EnvironmentNumberRange.
func (EnvironmentNumberRange) TableName() string {
	return "environment_number_ranges"
}

// TotalCount 返回号段总容量。
func (r *EnvironmentNumberRange) TotalCount() int64 {
	if r == nil || r.EndNumber < r.StartNumber {
		return 0
	}
	return r.EndNumber - r.StartNumber + 1
}

// EnvironmentNumberBinding 环境与已分配连续编号的当前活跃绑定记录。
// 仅保留活跃占用中的环境绑定；环境销毁/删除释放编号时，记录会归档至
// environment_number_binding_history 并从本表移除，以便 Best-Fit 复用空闲号段。
type EnvironmentNumberBinding struct {
	ID            uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	EnvironmentID string    `gorm:"size:64;uniqueIndex;not null" json:"environment_id"`
	SpaceID       string    `gorm:"size:64;uniqueIndex:uk_space_first_number,priority:1;not null" json:"space_id"`
	RangeID       string    `gorm:"size:64;index;not null" json:"range_id"`
	FirstNumber   int64     `gorm:"uniqueIndex:uk_space_first_number,priority:2;not null" json:"first_number"`
	Count         int       `gorm:"not null" json:"count"`
	BoundBy       string    `gorm:"size:64" json:"bound_by,omitempty"`
	BoundAt       time.Time `gorm:"not null" json:"bound_at"`
}

// TableName returns the table name for EnvironmentNumberBinding.
func (EnvironmentNumberBinding) TableName() string {
	return "environment_number_bindings"
}

// EnvironmentNumberBindingHistory 保存已释放环境编号的历史归档记录，用于审计追溯与冷却期保护。
// 当 CooldownUntil 非空且晚于当前时间时，该区间处于冷却期，不参与分配。
// 冷却期到期后，该区间自动回归空闲连续区间池，无需后台清理任务。
type EnvironmentNumberBindingHistory struct {
	ID            uint64     `gorm:"primaryKey;autoIncrement" json:"id"`
	EnvironmentID string     `gorm:"size:64;index;not null" json:"environment_id"`
	SpaceID       string     `gorm:"size:64;index:idx_hr,priority:1;index:idx_hc,priority:1;not null" json:"space_id"`
	RangeID       string     `gorm:"size:64;index;not null" json:"range_id"`
	FirstNumber   int64      `gorm:"not null" json:"first_number"`
	Count         int        `gorm:"not null" json:"count"`
	BoundBy       string     `gorm:"size:64" json:"bound_by,omitempty"`
	BoundAt       time.Time  `gorm:"not null" json:"bound_at"`
	ReleasedBy    string     `gorm:"size:64" json:"released_by,omitempty"`
	ReleasedAt    time.Time  `gorm:"index:idx_hr,priority:2;not null" json:"released_at"`
	CooldownUntil *time.Time `gorm:"index:idx_hc,priority:2" json:"cooldown_until,omitempty"`
	ReleaseReason string     `gorm:"size:64" json:"release_reason,omitempty"`
}

// TableName returns the table name for EnvironmentNumberBindingHistory.
func (EnvironmentNumberBindingHistory) TableName() string {
	return "environment_number_binding_history"
}

// Numbers 计算并返回该绑定对应的连续正整数编号列表（int32，适用于 proto3/JSON 数字）。
func (b *EnvironmentNumberBinding) Numbers() []int32 {
	if b == nil || b.Count <= 0 {
		return nil
	}
	nums := make([]int32, b.Count)
	for i := 0; i < b.Count; i++ {
		nums[i] = int32(b.FirstNumber + int64(i))
	}
	return nums
}

// NumbersInt64 计算并返回该绑定对应的连续正整数编号列表（int64，适用于模板渲染）。
func (b *EnvironmentNumberBinding) NumbersInt64() []int64 {
	if b == nil || b.Count <= 0 {
		return nil
	}
	nums := make([]int64, b.Count)
	for i := 0; i < b.Count; i++ {
		nums[i] = b.FirstNumber + int64(i)
	}
	return nums
}
