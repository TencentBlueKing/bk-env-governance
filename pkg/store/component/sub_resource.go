package component

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/go-sql-driver/mysql"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/idgen"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ComponentSubResourceStore defines storage operations for component sub-resources.
type ComponentSubResourceStore interface {
	// Create inserts a sub-resource; an empty ID is generated.
	// A duplicate (parent_component_id, sub_type, slot_key) is rejected by the unique index.
	Create(ctx context.Context, sub *model.ComponentSubResource) error

	// Update saves all columns of an existing sub-resource by ID.
	Update(ctx context.Context, sub *model.ComponentSubResource) error

	// Delete physically removes a sub-resource by ID.
	Delete(ctx context.Context, id string) error

	// GetBySlot retrieves a sub-resource by its identity; returns nil when absent.
	GetBySlot(ctx context.Context, parentComponentID, subType, slotKey string) (*model.ComponentSubResource, error)

	// ListByParent lists all sub-resources of a parent component ordered by (sub_type, slot_key).
	ListByParent(ctx context.Context, parentComponentID string) ([]*model.ComponentSubResource, error)

	// DeleteByParent physically removes all sub-resources of a parent component.
	DeleteByParent(ctx context.Context, parentComponentID string) error

	// DeleteByOwner physically removes the sub-resources owned by ownerComponentID on a parent component.
	DeleteByOwner(ctx context.Context, parentComponentID, ownerComponentID string) error

	// Reserve inserts sub with the lowest value in [min, max] not yet taken by the same
	// (parent_component_id, alloc_pool) and writes it back to sub.AllocValue; it returns ErrAllocRangeExhausted
	// when no value is free. Uniqueness is enforced by uk_parent_pool_value, so concurrent reservations never share
	// a value.
	Reserve(ctx context.Context, sub *model.ComponentSubResource, minValue, maxValue int) error

	// ReserveFixed inserts sub occupying the given value; it returns *AllocConflictError when the value is taken.
	ReserveFixed(ctx context.Context, sub *model.ComponentSubResource, value int) error
}

// ErrAllocRangeExhausted 表示分配区间内已无空闲值。
var ErrAllocRangeExhausted = errors.New("ALLOC_RANGE_EXHAUSTED")

// AllocConflictError 表示指定值已被同一物理宿主上的其他子资源占用。
type AllocConflictError struct {
	Pool  string
	Value int
	// Holder 当前占用该值的子资源；并发释放时可能为空
	Holder *model.ComponentSubResource
}

func (e *AllocConflictError) Error() string {
	if e.Holder == nil {
		return fmt.Sprintf("%s:%d 已被占用", e.Pool, e.Value)
	}
	return fmt.Sprintf("%s:%d 已被组件 %s 的 %s/%s 占用",
		e.Pool, e.Value, e.Holder.Owner(), e.Holder.SubType, e.Holder.SlotKey)
}

type mysqlComponentSubResourceStore struct {
	db *gorm.DB
}

// NewMySQLComponentSubResourceStore creates a MySQL-based component sub-resource store.
func NewMySQLComponentSubResourceStore(db *gorm.DB) ComponentSubResourceStore {
	return &mysqlComponentSubResourceStore{db: db}
}

func (s *mysqlComponentSubResourceStore) Create(ctx context.Context, sub *model.ComponentSubResource) error {
	if sub.ID == "" {
		sub.ID = idgen.SubResourceID()
	}
	return s.db.WithContext(ctx).Create(sub).Error
}

func (s *mysqlComponentSubResourceStore) Update(ctx context.Context, sub *model.ComponentSubResource) error {
	return s.db.WithContext(ctx).Save(sub).Error
}

func (s *mysqlComponentSubResourceStore) Delete(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Where("id = ?", id).Delete(&model.ComponentSubResource{}).Error
}

func (s *mysqlComponentSubResourceStore) GetBySlot(
	ctx context.Context,
	parentComponentID, subType, slotKey string,
) (*model.ComponentSubResource, error) {
	var sub model.ComponentSubResource
	err := s.db.WithContext(ctx).
		Where("parent_component_id = ? AND sub_type = ? AND slot_key = ?", parentComponentID, subType, slotKey).
		First(&sub).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &sub, nil
}

func (s *mysqlComponentSubResourceStore) ListByParent(
	ctx context.Context,
	parentComponentID string,
) ([]*model.ComponentSubResource, error) {
	var subs []*model.ComponentSubResource
	err := s.db.WithContext(ctx).
		Where("parent_component_id = ?", parentComponentID).
		Order("sub_type ASC, slot_key ASC").
		Find(&subs).Error
	if err != nil {
		return nil, err
	}
	return subs, nil
}

func (s *mysqlComponentSubResourceStore) DeleteByParent(ctx context.Context, parentComponentID string) error {
	return s.db.WithContext(ctx).
		Where("parent_component_id = ?", parentComponentID).
		Delete(&model.ComponentSubResource{}).Error
}

func (s *mysqlComponentSubResourceStore) DeleteByOwner(
	ctx context.Context,
	parentComponentID, ownerComponentID string,
) error {
	query := s.db.WithContext(ctx).Where("parent_component_id = ?", parentComponentID)
	if parentComponentID == ownerComponentID {
		// 未记录归属的子资源视为物理宿主自有
		query = query.Where("owner_component_id IN ?", []string{ownerComponentID, ""})
	} else {
		query = query.Where("owner_component_id = ?", ownerComponentID)
	}
	return query.Delete(&model.ComponentSubResource{}).Error
}

func (s *mysqlComponentSubResourceStore) Reserve(
	ctx context.Context,
	sub *model.ComponentSubResource,
	minValue, maxValue int,
) error {
	allocated, err := s.reserve(ctx, sub, minValue, maxValue)
	if err != nil || allocated {
		return err
	}
	return fmt.Errorf("%w: %s [%d, %d]", ErrAllocRangeExhausted, sub.AllocPool, minValue, maxValue)
}

func (s *mysqlComponentSubResourceStore) ReserveFixed(
	ctx context.Context,
	sub *model.ComponentSubResource,
	value int,
) error {
	allocated, err := s.reserve(ctx, sub, value, value)
	if err != nil || allocated {
		return err
	}
	holder, _ := s.getByValue(ctx, sub.ParentComponentID, sub.AllocPool, value)
	return &AllocConflictError{Pool: sub.AllocPool, Value: value, Holder: holder}
}

// reserve 按值从小到大尝试写入预占记录，区间内无空闲值时返回 (false, nil)。
// 值的合法范围（如端口 1-65535）由插件在展开时校验。
func (s *mysqlComponentSubResourceStore) reserve(
	ctx context.Context,
	sub *model.ComponentSubResource,
	minValue, maxValue int,
) (bool, error) {
	if sub.AllocPool == "" || minValue > maxValue {
		return false, fmt.Errorf("invalid alloc claim %q [%d, %d]", sub.AllocPool, minValue, maxValue)
	}
	existing, err := s.GetBySlot(ctx, sub.ParentComponentID, sub.SubType, sub.SlotKey)
	if err != nil {
		return false, err
	}
	if existing != nil {
		return false, fmt.Errorf("sub resource %s/%s already exists", sub.SubType, sub.SlotKey)
	}

	var used []int
	err = s.db.WithContext(ctx).Model(&model.ComponentSubResource{}).
		Where("parent_component_id = ? AND alloc_pool = ? AND alloc_value BETWEEN ? AND ?",
			sub.ParentComponentID, sub.AllocPool, minValue, maxValue).
		Pluck("alloc_value", &used).Error
	if err != nil {
		return false, err
	}
	taken := make(map[int]struct{}, len(used))
	for _, v := range used {
		taken[v] = struct{}{}
	}

	if sub.ID == "" {
		sub.ID = idgen.SubResourceID()
	}
	for value := minValue; value <= maxValue; value++ {
		if _, ok := taken[value]; ok {
			continue
		}
		candidate := value
		sub.AllocValue = &candidate
		err := s.db.WithContext(ctx).Create(sub).Error
		if err == nil {
			return true, nil
		}
		sub.AllocValue = nil
		if !isDuplicateKey(err) {
			return false, err
		}
		// 并发预占抢先占用了该值，或同一身份键已被并发写入：后者不会因换值而成功
		if again, getErr := s.GetBySlot(ctx, sub.ParentComponentID, sub.SubType, sub.SlotKey); getErr == nil && again != nil {
			return false, fmt.Errorf("sub resource %s/%s already exists", sub.SubType, sub.SlotKey)
		}
	}
	return false, nil
}

func (s *mysqlComponentSubResourceStore) getByValue(
	ctx context.Context,
	parentComponentID, pool string,
	value int,
) (*model.ComponentSubResource, error) {
	var sub model.ComponentSubResource
	err := s.db.WithContext(ctx).
		Where("parent_component_id = ? AND alloc_pool = ? AND alloc_value = ?", parentComponentID, pool, value).
		First(&sub).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &sub, nil
}

// isDuplicateKey 识别唯一索引冲突（MySQL 1062 与 SQLite UNIQUE constraint）。
func isDuplicateKey(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) {
		return mysqlErr.Number == mysqlDuplicateEntry
	}
	return strings.Contains(err.Error(), "UNIQUE constraint failed")
}

const mysqlDuplicateEntry = 1062
