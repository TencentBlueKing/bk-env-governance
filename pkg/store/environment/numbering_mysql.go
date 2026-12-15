package environment

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Tencent/bk-env-governance/pkg/idgen"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type mysqlEnvironmentNumberingStore struct {
	db    *gorm.DB
	clock func() time.Time
}

// NewMySQLEnvironmentNumberingStore 创建基于 MySQL 的环境编号存储实例。
func NewMySQLEnvironmentNumberingStore(db *gorm.DB) EnvironmentNumberingStore {
	return &mysqlEnvironmentNumberingStore{
		db:    db,
		clock: time.Now,
	}
}

func (s *mysqlEnvironmentNumberingStore) now() time.Time {
	if s.clock != nil {
		return s.clock()
	}
	return time.Now()
}

// withForUpdate 在支持行锁的数据库（MySQL）上追加 FOR UPDATE 排他锁；SQLite 单测自动降级为普通查询。
func withForUpdate(tx *gorm.DB) *gorm.DB {
	if tx.Dialector != nil && tx.Name() == "sqlite" {
		return tx
	}
	return tx.Clauses(clause.Locking{Strength: "UPDATE"})
}

func defaultSpaceNumberingConfig(spaceID string) *model.SpaceEnvironmentNumbering {
	return &model.SpaceEnvironmentNumbering{
		SpaceID:         spaceID,
		Enabled:         false,
		MaxCount:        model.DefaultSpaceMaxNumberCount,
		CooldownSeconds: model.DefaultNumberingCooldownSeconds,
	}
}

func validateMaxCount(maxCount int) error {
	if maxCount < 1 || maxCount > model.PlatformMaxNumberCount {
		return fmt.Errorf(
			"%w: max_count 必须在 1 到 %d 之间（当前值：%d）",
			ErrNumberingInvalidArgument,
			model.PlatformMaxNumberCount,
			maxCount,
		)
	}
	return nil
}

func validateCooldownSeconds(cooldown int) error {
	if cooldown < 0 || cooldown > model.MaxNumberingCooldownSeconds {
		return fmt.Errorf(
			"%w: cooldown_seconds 必须在 0 到 %d 之间（当前值：%d）",
			ErrNumberingInvalidArgument,
			model.MaxNumberingCooldownSeconds,
			cooldown,
		)
	}
	return nil
}

func validateRangeBounds(start, end int64) error {
	if start < model.MinEnvironmentNumber || end < start || end > model.MaxEnvironmentNumber {
		return fmt.Errorf(
			"%w: 号段起止编号必须满足 %d <= start_number <= end_number <= %d（当前：%d ~ %d）",
			ErrNumberingInvalidArgument,
			model.MinEnvironmentNumber,
			model.MaxEnvironmentNumber,
			start,
			end,
		)
	}
	return nil
}

func errLimitExceeded(requested, maxCount int) error {
	return fmt.Errorf(
		"%w: 申请的环境编号数量 %d 超过当前允许上限 %d",
		ErrNumberingCountExceedsLimit,
		requested,
		maxCount,
	)
}

func errCapacityExhausted(requested int, maxAvailableContiguous int64) error {
	return fmt.Errorf(
		"%w: 号段剩余连续容量不足：当前申请数量为 %d，当前空间最大可用连续长度为 %d",
		ErrNumberingResourceExhausted,
		requested,
		maxAvailableContiguous,
	)
}

// ensureAndLockSpaceConfig 在事务中确保空间编号配置行存在，并对其加 FOR UPDATE 行锁。
func ensureAndLockSpaceConfig(
	tx *gorm.DB,
	spaceID string,
) (*model.SpaceEnvironmentNumbering, error) {
	var cfg model.SpaceEnvironmentNumbering
	err := withForUpdate(tx).Where("space_id = ?", spaceID).First(&cfg).Error
	if err == nil {
		return &cfg, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	seed := defaultSpaceNumberingConfig(spaceID)
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "space_id"}},
		DoNothing: true,
	}).Create(seed).Error; err != nil {
		return nil, err
	}

	if err := withForUpdate(tx).Where("space_id = ?", spaceID).First(&cfg).Error; err != nil {
		return nil, err
	}
	return &cfg, nil
}

func listSpaceActiveBindingsTx(
	tx *gorm.DB,
	spaceID string,
	forUpdate bool,
) ([]*model.EnvironmentNumberBinding, error) {
	q := tx
	if forUpdate {
		q = withForUpdate(q)
	}
	var bindings []*model.EnvironmentNumberBinding
	if err := q.Where("space_id = ?", spaceID).
		Order("first_number ASC").
		Find(&bindings).Error; err != nil {
		return nil, err
	}
	return bindings, nil
}

func listSpaceCoolingHistoryTx(
	tx *gorm.DB,
	spaceID string,
	now time.Time,
) ([]*model.EnvironmentNumberBindingHistory, error) {
	var cooling []*model.EnvironmentNumberBindingHistory
	if err := tx.Where("space_id = ? AND cooldown_until IS NOT NULL AND cooldown_until > ?", spaceID, now).
		Order("first_number ASC").
		Find(&cooling).Error; err != nil {
		return nil, err
	}
	return cooling, nil
}

func (s *mysqlEnvironmentNumberingStore) GetSpaceConfig(
	ctx context.Context,
	spaceID string,
) (*model.SpaceEnvironmentNumbering, error) {
	if strings.TrimSpace(spaceID) == "" {
		return nil, fmt.Errorf("%w: space_id 不能为空", ErrNumberingInvalidArgument)
	}
	var cfg model.SpaceEnvironmentNumbering
	err := s.db.WithContext(ctx).Where("space_id = ?", spaceID).First(&cfg).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &cfg, nil
}

func (s *mysqlEnvironmentNumberingStore) UpsertSpaceConfig(
	ctx context.Context,
	params UpdateSpaceNumberingParams,
) (*model.SpaceEnvironmentNumbering, error) {
	if strings.TrimSpace(params.SpaceID) == "" {
		return nil, fmt.Errorf("%w: space_id 不能为空", ErrNumberingInvalidArgument)
	}
	maxCount := params.MaxCount
	if maxCount == 0 {
		maxCount = model.DefaultSpaceMaxNumberCount
	}
	if err := validateMaxCount(maxCount); err != nil {
		return nil, err
	}
	if params.CooldownSeconds != nil {
		if err := validateCooldownSeconds(*params.CooldownSeconds); err != nil {
			return nil, err
		}
	}

	var updated *model.SpaceEnvironmentNumbering
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		cfg, err := ensureAndLockSpaceConfig(tx, params.SpaceID)
		if err != nil {
			return err
		}
		cfg.Enabled = params.Enabled
		cfg.MaxCount = maxCount
		if params.CooldownSeconds != nil {
			cfg.CooldownSeconds = *params.CooldownSeconds
		}
		cfg.ExternalScope = strings.TrimSpace(params.ExternalScope)
		cfg.UpdatedBy = strings.TrimSpace(params.UpdatedBy)
		if err := tx.Save(cfg).Error; err != nil {
			return err
		}
		updated = cfg
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (s *mysqlEnvironmentNumberingStore) CreateRange(
	ctx context.Context,
	params CreateNumberRangeParams,
) (*model.EnvironmentNumberRange, error) {
	if strings.TrimSpace(params.SpaceID) == "" {
		return nil, fmt.Errorf("%w: space_id 不能为空", ErrNumberingInvalidArgument)
	}
	if err := validateRangeBounds(params.StartNumber, params.EndNumber); err != nil {
		return nil, err
	}

	var created *model.EnvironmentNumberRange
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := ensureAndLockSpaceConfig(tx, params.SpaceID); err != nil {
			return err
		}

		// 查询空间内所有历史号段（无论启停），确保新区间与所有历史号段互斥。
		var existing []*model.EnvironmentNumberRange
		if err := withForUpdate(tx).
			Where("space_id = ?", params.SpaceID).
			Order("start_number ASC").
			Find(&existing).Error; err != nil {
			return err
		}

		for _, r := range existing {
			if r.StartNumber <= params.EndNumber && r.EndNumber >= params.StartNumber {
				return fmt.Errorf(
					"%w: 号段区间与已有号段 %s（%d ~ %d）重叠",
					ErrNumberingRangeOverlap,
					r.RangeID,
					r.StartNumber,
					r.EndNumber,
				)
			}
		}

		operator := strings.TrimSpace(params.Operator)
		newRange := &model.EnvironmentNumberRange{
			RangeID:          idgen.NumberRangeID(),
			SpaceID:          params.SpaceID,
			StartNumber:      params.StartNumber,
			EndNumber:        params.EndNumber,
			Enabled:          true,
			VerificationNote: strings.TrimSpace(params.VerificationNote),
			CreatedBy:        operator,
			UpdatedBy:        operator,
		}
		if err := tx.Create(newRange).Error; err != nil {
			return err
		}
		created = newRange
		return nil
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (s *mysqlEnvironmentNumberingStore) SetRangeEnabled(
	ctx context.Context,
	spaceID, rangeID string,
	enabled bool,
	operator string,
) (*model.EnvironmentNumberRange, error) {
	if strings.TrimSpace(spaceID) == "" || strings.TrimSpace(rangeID) == "" {
		return nil, fmt.Errorf("%w: space_id 与 range_id 不能为空", ErrNumberingInvalidArgument)
	}

	var target model.EnvironmentNumberRange
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := ensureAndLockSpaceConfig(tx, spaceID); err != nil {
			return err
		}

		if err := withForUpdate(tx).
			Where("space_id = ? AND range_id = ?", spaceID, rangeID).
			First(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("%w: range_id=%s", ErrNumberingRangeNotFound, rangeID)
			}
			return err
		}

		target.Enabled = enabled
		target.UpdatedBy = strings.TrimSpace(operator)
		return tx.Model(&model.EnvironmentNumberRange{}).
			Where("id = ?", target.ID).
			Updates(map[string]any{
				"enabled":    target.Enabled,
				"updated_by": target.UpdatedBy,
			}).Error
	})
	if err != nil {
		return nil, err
	}
	return &target, nil
}

func (s *mysqlEnvironmentNumberingStore) GetSpaceOverview(
	ctx context.Context,
	spaceID string,
) (*SpaceNumberingOverview, error) {
	if strings.TrimSpace(spaceID) == "" {
		return nil, fmt.Errorf("%w: space_id 不能为空", ErrNumberingInvalidArgument)
	}
	cfg, err := s.GetSpaceConfig(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		cfg = defaultSpaceNumberingConfig(spaceID)
	}

	var ranges []*model.EnvironmentNumberRange
	if err := s.db.WithContext(ctx).
		Where("space_id = ?", spaceID).
		Order("start_number ASC").
		Find(&ranges).Error; err != nil {
		return nil, err
	}

	bindings, err := listSpaceActiveBindingsTx(s.db.WithContext(ctx), spaceID, false)
	if err != nil {
		return nil, err
	}
	cooling, err := listSpaceCoolingHistoryTx(s.db.WithContext(ctx), spaceID, s.now())
	if err != nil {
		return nil, err
	}

	rangeOverviews, summary, _ := computeSpaceStats(ranges, bindings, cooling)
	return &SpaceNumberingOverview{
		Config:  cfg,
		Ranges:  rangeOverviews,
		Summary: summary,
	}, nil
}

func (s *mysqlEnvironmentNumberingStore) CheckCapacity(
	ctx context.Context,
	spaceID string,
	requestedCount int,
) (*SpaceNumberingSummary, error) {
	if strings.TrimSpace(spaceID) == "" {
		return nil, fmt.Errorf("%w: space_id 不能为空", ErrNumberingInvalidArgument)
	}
	if requestedCount <= 0 {
		return nil, fmt.Errorf("%w: 申请编号数量必须大于 0", ErrNumberingInvalidArgument)
	}
	if requestedCount > model.PlatformMaxNumberCount {
		return nil, errLimitExceeded(requestedCount, model.PlatformMaxNumberCount)
	}

	overview, err := s.GetSpaceOverview(ctx, spaceID)
	if err != nil {
		return nil, err
	}
	if !overview.Config.Enabled {
		return nil, ErrNumberingSpaceDisabled
	}
	if requestedCount > overview.Config.MaxCount {
		return nil, errLimitExceeded(requestedCount, overview.Config.MaxCount)
	}
	if overview.Summary.MaxContiguousAvailable < int64(requestedCount) {
		return nil, errCapacityExhausted(requestedCount, overview.Summary.MaxContiguousAvailable)
	}
	return &overview.Summary, nil
}

func (s *mysqlEnvironmentNumberingStore) AllocateForEnvironment(
	ctx context.Context,
	spaceID, envID, operator string,
) (*AllocateResult, error) {
	if strings.TrimSpace(spaceID) == "" || strings.TrimSpace(envID) == "" {
		return nil, fmt.Errorf("%w: space_id 与 environment_id 不能为空", ErrNumberingInvalidArgument)
	}

	var result *AllocateResult
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := s.now()

		// 1. 锁定环境行并校验空间归属（加锁顺序第一步：environments）
		var env model.Environment
		if err := withForUpdate(tx).
			Where("environment_id = ?", envID).
			First(&env).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNumberingEnvironmentNotFound
			}
			return err
		}
		if env.SpaceID != spaceID {
			return ErrNumberingSpaceMismatch
		}

		// 2. 查是否已有活跃绑定记录；已有绑定直接复用，无需锁定空间编号配置
		var existing model.EnvironmentNumberBinding
		bindErr := tx.Where("environment_id = ?", envID).First(&existing).Error
		if bindErr == nil {
			result = &AllocateResult{
				Binding:      &existing,
				AlreadyBound: true,
			}
			return nil
		}
		if !errors.Is(bindErr, gorm.ErrRecordNotFound) {
			return bindErr
		}

		// 3. 校验环境确实声明了编号数量
		if env.RequestedNumberCount == nil || *env.RequestedNumberCount <= 0 {
			return fmt.Errorf("%w: 环境 %s 未声明有效的申请编号数量", ErrNumberingInvalidArgument, envID)
		}
		requestedCount := *env.RequestedNumberCount
		if requestedCount > model.PlatformMaxNumberCount {
			return errLimitExceeded(requestedCount, model.PlatformMaxNumberCount)
		}

		// 4. 锁定空间编号配置行（加锁顺序第二步：space_environment_numbering）
		var cfg model.SpaceEnvironmentNumbering
		if err := withForUpdate(tx).
			Where("space_id = ?", spaceID).
			First(&cfg).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNumberingSpaceDisabled
			}
			return err
		}
		if !cfg.Enabled {
			return ErrNumberingSpaceDisabled
		}
		if requestedCount > cfg.MaxCount {
			return errLimitExceeded(requestedCount, cfg.MaxCount)
		}

		// 5. 按固定顺序锁定本空间全部号段与活跃绑定，结合冷却期历史占用计算空闲连续区间，按 Best-Fit 选择目标区间。
		// 加锁顺序：environment_number_ranges -> environment_number_bindings。
		var allRanges []*model.EnvironmentNumberRange
		if err := withForUpdate(tx).
			Where("space_id = ?", spaceID).
			Order("start_number ASC").
			Find(&allRanges).Error; err != nil {
			return err
		}
		activeBindings, err := listSpaceActiveBindingsTx(tx, spaceID, true)
		if err != nil {
			return err
		}
		coolingHistory, err := listSpaceCoolingHistoryTx(tx, spaceID, now)
		if err != nil {
			return err
		}

		_, _, enabledGaps := computeSpaceStats(allRanges, activeBindings, coolingHistory)
		bestGap, maxContiguous := selectBestFitGap(enabledGaps, int64(requestedCount))
		if bestGap == nil {
			return errCapacityExhausted(requestedCount, maxContiguous)
		}

		// 6. 从选中的空闲连续区间头部切出所需长度，写入活跃绑定表。
		binding := &model.EnvironmentNumberBinding{
			EnvironmentID: envID,
			SpaceID:       spaceID,
			RangeID:       bestGap.RangeID,
			FirstNumber:   bestGap.Start,
			Count:         requestedCount,
			BoundBy:       strings.TrimSpace(operator),
			BoundAt:       now,
		}
		if err := tx.Create(binding).Error; err != nil {
			return err
		}

		result = &AllocateResult{
			Binding:      binding,
			AlreadyBound: false,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *mysqlEnvironmentNumberingStore) ReleaseForEnvironment(
	ctx context.Context,
	spaceID, envID, operator, reason string,
) (bool, error) {
	if strings.TrimSpace(spaceID) == "" || strings.TrimSpace(envID) == "" {
		return false, fmt.Errorf("%w: space_id 与 environment_id 不能为空", ErrNumberingInvalidArgument)
	}

	var released bool
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := s.now()

		// 1. 锁定空间编号配置行（与 AllocateForEnvironment 严格串行互斥），同时读取空间冷却时长配置。
		cooldownSeconds := model.DefaultNumberingCooldownSeconds
		var cfg model.SpaceEnvironmentNumbering
		cfgErr := withForUpdate(tx).Where("space_id = ?", spaceID).First(&cfg).Error
		if cfgErr == nil {
			cooldownSeconds = cfg.CooldownSeconds
		} else if !errors.Is(cfgErr, gorm.ErrRecordNotFound) {
			return cfgErr
		}

		// 2. 查询该环境的当前活跃绑定（幂等：不存在则直接返回）。
		var binding model.EnvironmentNumberBinding
		bindErr := withForUpdate(tx).
			Where("environment_id = ? AND space_id = ?", envID, spaceID).
			First(&binding).Error
		if bindErr != nil {
			if errors.Is(bindErr, gorm.ErrRecordNotFound) {
				return nil
			}
			return bindErr
		}

		// 3. 归档到历史表（设置冷却截止时间）并删除活跃绑定。
		// 当 cooldownSeconds == 0 时不设冷却时间，区间立刻回归空闲池；
		// 当 cooldownSeconds > 0 时，区间在 cooldown_until 之前受保护，到期自动参与 Best-Fit 分配。
		var cooldownUntil *time.Time
		if cooldownSeconds > 0 {
			until := now.Add(time.Duration(cooldownSeconds) * time.Second)
			cooldownUntil = &until
		}
		history := &model.EnvironmentNumberBindingHistory{
			EnvironmentID: binding.EnvironmentID,
			SpaceID:       binding.SpaceID,
			RangeID:       binding.RangeID,
			FirstNumber:   binding.FirstNumber,
			Count:         binding.Count,
			BoundBy:       binding.BoundBy,
			BoundAt:       binding.BoundAt,
			ReleasedBy:    strings.TrimSpace(operator),
			ReleasedAt:    now,
			CooldownUntil: cooldownUntil,
			ReleaseReason: strings.TrimSpace(reason),
		}
		if err := tx.Create(history).Error; err != nil {
			return err
		}
		if err := tx.Delete(&binding).Error; err != nil {
			return err
		}
		released = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return released, nil
}

func (s *mysqlEnvironmentNumberingStore) GetBindingByEnvironmentID(
	ctx context.Context,
	envID string,
) (*model.EnvironmentNumberBinding, error) {
	if strings.TrimSpace(envID) == "" {
		return nil, nil
	}
	var binding model.EnvironmentNumberBinding
	err := s.db.WithContext(ctx).Where("environment_id = ?", envID).First(&binding).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &binding, nil
}

func (s *mysqlEnvironmentNumberingStore) BatchGetBindingsByEnvironmentIDs(
	ctx context.Context,
	envIDs []string,
) (map[string]*model.EnvironmentNumberBinding, error) {
	result := make(map[string]*model.EnvironmentNumberBinding)
	if len(envIDs) == 0 {
		return result, nil
	}
	var bindings []*model.EnvironmentNumberBinding
	if err := s.db.WithContext(ctx).
		Where("environment_id IN ?", envIDs).
		Find(&bindings).Error; err != nil {
		return nil, err
	}
	for _, b := range bindings {
		result[b.EnvironmentID] = b
	}
	return result, nil
}
