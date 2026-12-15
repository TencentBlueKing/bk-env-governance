package scene

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Tencent/bk-env-governance/internal/saas/model"
	"github.com/Tencent/bk-env-governance/internal/saas/store"
)

// Repository 定义场景配置包、空间绑定、环境扩展元数据与区表保留池的持久化协议。
type Repository interface {
	ListScenePacks(ctx context.Context) ([]model.ScenePack, error)
	GetScenePack(ctx context.Context, packID string) (*model.ScenePack, error)
	GetSpaceBinding(ctx context.Context, spaceID string) (*model.SpaceSceneBinding, error)
	UpsertSpaceBinding(ctx context.Context, binding *model.SpaceSceneBinding) error
	ListEnvExtensions(ctx context.Context, spaceID string) ([]model.EnvExtension, error)
	GetEnvExtension(ctx context.Context, spaceID, envID string) (*model.EnvExtension, error)
	ChangeEnvExtension(context.Context, string, string, func(*model.EnvExtension) error) (*model.EnvExtension, error)
	UpsertEnvExtension(ctx context.Context, ext *model.EnvExtension) error
	ListZoneReservations(ctx context.Context, spaceID string) ([]model.TcaplusZoneReservation, error)
	CreateZoneReservation(ctx context.Context, res *model.TcaplusZoneReservation) error
	ReleaseZoneReservation(ctx context.Context, spaceID, reservationID string) error
}

// NewRepository 根据 Store 是否启用返回 MySQL 仓库或进程内降级仓库。
func NewRepository(st *store.Store) Repository {
	if st != nil && st.DB() != nil {
		return &gormRepository{db: st.DB()}
	}
	return newMemoryRepository()
}

type gormRepository struct {
	db       *gorm.DB
	seedOnce sync.Once
}

func (r *gormRepository) ensureSeeded(ctx context.Context) {
	r.seedOnce.Do(func() {
		for _, pack := range BuiltinPacks() {
			var existing model.ScenePack
			err := r.db.WithContext(ctx).Where("pack_id = ?", pack.PackID).First(&existing).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				p := pack
				_ = r.db.WithContext(ctx).Create(&p).Error
				continue
			}
			if err == nil && existing.UpdatedBy == "system" && pack.Version > existing.Version {
				existing.SpecJSON = pack.SpecJSON
				existing.Version = pack.Version
				existing.Name = pack.Name
				existing.DefaultView = pack.DefaultView
				_ = r.db.WithContext(ctx).Save(&existing).Error
			}
		}
	})
}

func (r *gormRepository) ListScenePacks(ctx context.Context) ([]model.ScenePack, error) {
	r.ensureSeeded(ctx)
	var packs []model.ScenePack
	if err := r.db.WithContext(ctx).Where("enabled = ?", true).Order("id ASC").Find(&packs).Error; err != nil {
		return nil, fmt.Errorf("list scene packs: %w", err)
	}
	if len(packs) == 0 {
		return BuiltinPacks(), nil
	}
	return packs, nil
}

func (r *gormRepository) GetScenePack(ctx context.Context, packID string) (*model.ScenePack, error) {
	r.ensureSeeded(ctx)
	var pack model.ScenePack
	err := r.db.WithContext(ctx).Where("pack_id = ?", strings.TrimSpace(packID)).First(&pack).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		for _, bp := range BuiltinPacks() {
			if bp.PackID == packID {
				cp := bp
				return &cp, nil
			}
		}
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get scene pack %s: %w", packID, err)
	}
	return &pack, nil
}

func (r *gormRepository) GetSpaceBinding(ctx context.Context, spaceID string) (*model.SpaceSceneBinding, error) {
	var binding model.SpaceSceneBinding
	err := r.db.WithContext(ctx).
		Where("space_id = ?", strings.TrimSpace(spaceID)).
		Order("is_default DESC, updated_at DESC").
		First(&binding).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get space binding %s: %w", spaceID, err)
	}
	return &binding, nil
}

func (r *gormRepository) UpsertSpaceBinding(ctx context.Context, binding *model.SpaceSceneBinding) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if binding.IsDefault {
			if err := tx.Model(&model.SpaceSceneBinding{}).
				Where("space_id = ? AND pack_id <> ?", binding.SpaceID, binding.PackID).
				Update("is_default", false).Error; err != nil {
				return err
			}
		}
		var existing model.SpaceSceneBinding
		err := tx.Where("space_id = ? AND pack_id = ?", binding.SpaceID, binding.PackID).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return tx.Create(binding).Error
		}
		if err != nil {
			return err
		}
		existing.IsDefault = binding.IsDefault
		existing.ConfigJSON = binding.ConfigJSON
		existing.UpdatedBy = binding.UpdatedBy
		if err := tx.Save(&existing).Error; err != nil {
			return err
		}
		*binding = existing
		return nil
	})
}

func (r *gormRepository) ListEnvExtensions(ctx context.Context, spaceID string) ([]model.EnvExtension, error) {
	var list []model.EnvExtension
	if err := r.db.WithContext(ctx).
		Where("space_id = ?", strings.TrimSpace(spaceID)).
		Order("updated_at DESC").
		Find(&list).Error; err != nil {
		return nil, fmt.Errorf("list env extensions: %w", err)
	}
	return list, nil
}

func (r *gormRepository) GetEnvExtension(ctx context.Context, spaceID, envID string) (*model.EnvExtension, error) {
	var existing model.EnvExtension
	err := r.db.WithContext(ctx).Where("space_id = ? AND env_id = ?", spaceID, envID).First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &existing, err
}

// ChangeEnvExtension 串行化同一环境的变更，避免任务终态回写与空间元数据编辑相互覆盖。
func (r *gormRepository) ChangeEnvExtension(ctx context.Context, spaceID, envID string,
	change func(*model.EnvExtension) error,
) (*model.EnvExtension, error) {
	var current model.EnvExtension
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		seed := &model.EnvExtension{SpaceID: spaceID, EnvID: envID}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(seed).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("space_id = ? AND env_id = ?", spaceID, envID).First(&current).Error; err != nil {
			return err
		}
		before := current
		if err := change(&current); err != nil {
			return err
		}
		if before == current {
			return nil
		}
		return tx.Save(&current).Error
	})
	return &current, err
}

func (r *gormRepository) UpsertEnvExtension(ctx context.Context, ext *model.EnvExtension) error {
	updated, err := r.ChangeEnvExtension(ctx, ext.SpaceID, ext.EnvID, func(current *model.EnvExtension) error {
		mergeEnvMetadata(current, ext)
		return nil
	})
	if err == nil {
		*ext = *updated
	}
	return err
}

func mergeEnvMetadata(existing, ext *model.EnvExtension) {
	if ext.PackID != "" {
		existing.PackID = ext.PackID
	}
	if ext.BizEnvKey != "" {
		existing.BizEnvKey = ext.BizEnvKey
	}
	if ext.CurrentVerLine != "" && existing.ReleaseTaskID == "" {
		existing.CurrentVerLine = ext.CurrentVerLine
	}
	if ext.LastTaskID != "" {
		existing.LastTaskID = ext.LastTaskID
	}
	if ext.TagsJSON != "" {
		existing.TagsJSON = ext.TagsJSON
	}
	existing.UpdatedBy = ext.UpdatedBy
}

func (r *gormRepository) ListZoneReservations(
	ctx context.Context,
	spaceID string,
) ([]model.TcaplusZoneReservation, error) {
	var list []model.TcaplusZoneReservation
	if err := r.db.WithContext(ctx).
		Where("space_id = ? AND status = ?", strings.TrimSpace(spaceID), model.ReservationStatusReserved).
		Order("created_at DESC").
		Find(&list).Error; err != nil {
		return nil, fmt.Errorf("list zone reservations: %w", err)
	}
	return list, nil
}

func (r *gormRepository) CreateZoneReservation(ctx context.Context, res *model.TcaplusZoneReservation) error {
	return r.db.WithContext(ctx).Create(res).Error
}

func (r *gormRepository) ReleaseZoneReservation(ctx context.Context, spaceID, reservationID string) error {
	return r.db.WithContext(ctx).
		Model(&model.TcaplusZoneReservation{}).
		Where("space_id = ? AND reservation_id = ?", strings.TrimSpace(spaceID), strings.TrimSpace(reservationID)).
		Update("status", model.ReservationStatusReleased).Error
}

// memoryRepository 在未启用 saas-mysql 时提供并发安全的内存降级实现，确保前端双视图始终可用。
type memoryRepository struct {
	mu           sync.RWMutex
	packs        map[string]model.ScenePack
	bindings     map[string]model.SpaceSceneBinding
	extensions   map[string]model.EnvExtension
	reservations map[string]model.TcaplusZoneReservation
}

func newMemoryRepository() *memoryRepository {
	packs := make(map[string]model.ScenePack)
	for i, p := range BuiltinPacks() {
		p.ID = uint64(i + 1)
		packs[p.PackID] = p
	}
	return &memoryRepository{
		packs:        packs,
		bindings:     make(map[string]model.SpaceSceneBinding),
		extensions:   make(map[string]model.EnvExtension),
		reservations: make(map[string]model.TcaplusZoneReservation),
	}
}

func (m *memoryRepository) ListScenePacks(_ context.Context) ([]model.ScenePack, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.ScenePack, 0, len(m.packs))
	for _, p := range m.packs {
		if p.Enabled {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (m *memoryRepository) GetScenePack(_ context.Context, packID string) (*model.ScenePack, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.packs[strings.TrimSpace(packID)]
	if !ok {
		return nil, nil
	}
	cp := p
	return &cp, nil
}

func (m *memoryRepository) GetSpaceBinding(_ context.Context, spaceID string) (*model.SpaceSceneBinding, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, ok := m.bindings[strings.TrimSpace(spaceID)]
	if !ok {
		return nil, nil
	}
	cp := b
	return &cp, nil
}

func (m *memoryRepository) UpsertSpaceBinding(_ context.Context, binding *model.SpaceSceneBinding) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if binding.CreatedAt.IsZero() {
		binding.CreatedAt = now
	}
	binding.UpdatedAt = now
	m.bindings[strings.TrimSpace(binding.SpaceID)] = *binding
	return nil
}

func (m *memoryRepository) ListEnvExtensions(_ context.Context, spaceID string) ([]model.EnvExtension, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sid := strings.TrimSpace(spaceID)
	out := make([]model.EnvExtension, 0)
	for _, e := range m.extensions {
		if e.SpaceID == sid {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

func (m *memoryRepository) GetEnvExtension(_ context.Context, spaceID, envID string) (*model.EnvExtension, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ext, ok := m.extensions[envID]
	if !ok || ext.SpaceID != spaceID {
		return nil, nil
	}
	return &ext, nil
}

func (m *memoryRepository) ChangeEnvExtension(_ context.Context, spaceID, envID string,
	change func(*model.EnvExtension) error,
) (*model.EnvExtension, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, ok := m.extensions[envID]
	if ok && current.SpaceID != spaceID {
		return nil, gorm.ErrRecordNotFound
	}
	if !ok {
		current = model.EnvExtension{SpaceID: spaceID, EnvID: envID, CreatedAt: time.Now()}
	}
	before := current
	if err := change(&current); err != nil {
		return nil, err
	}
	if !ok || current != before {
		current.UpdatedAt = time.Now()
		m.extensions[envID] = current
	}
	return &current, nil
}

func (m *memoryRepository) UpsertEnvExtension(ctx context.Context, ext *model.EnvExtension) error {
	updated, err := m.ChangeEnvExtension(ctx, ext.SpaceID, ext.EnvID, func(current *model.EnvExtension) error {
		mergeEnvMetadata(current, ext)
		return nil
	})
	if err == nil {
		*ext = *updated
	}
	return err
}

func (m *memoryRepository) ListZoneReservations(
	_ context.Context,
	spaceID string,
) ([]model.TcaplusZoneReservation, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sid := strings.TrimSpace(spaceID)
	out := make([]model.TcaplusZoneReservation, 0)
	for _, r := range m.reservations {
		if r.SpaceID == sid && r.Status == model.ReservationStatusReserved {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *memoryRepository) CreateZoneReservation(_ context.Context, res *model.TcaplusZoneReservation) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	res.CreatedAt = now
	res.UpdatedAt = now
	m.reservations[res.ReservationID] = *res
	return nil
}

func (m *memoryRepository) ReleaseZoneReservation(_ context.Context, spaceID, reservationID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	res, ok := m.reservations[strings.TrimSpace(reservationID)]
	if !ok || res.SpaceID != strings.TrimSpace(spaceID) {
		return nil
	}
	res.Status = model.ReservationStatusReleased
	res.UpdatedAt = time.Now()
	m.reservations[res.ReservationID] = res
	return nil
}
