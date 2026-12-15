package configset

import (
	"context"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type mysqlStore struct {
	db *gorm.DB
}

// NewMySQLStore 创建基于 MySQL 的配置集存储。
func NewMySQLStore(db *gorm.DB) Store {
	return &mysqlStore{db: db}
}

func (s *mysqlStore) Create(ctx context.Context, configset *model.ConfigSet, version *model.ConfigSetVersion) error {
	now := time.Now()
	configset.LatestVersion = 1
	configset.CreatedAt, configset.UpdatedAt = now, now
	version.ConfigSetID, version.SpaceID, version.Version = configset.ConfigSetID, configset.SpaceID, 1
	version.CreatedAt = now
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&model.ConfigSet{}).
			Where("space_id = ? AND name = ?", configset.SpaceID, configset.Name).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrAlreadyExists
		}
		if err := tx.Create(configset).Error; err != nil {
			if isDuplicateKey(err) {
				return ErrAlreadyExists
			}
			return err
		}
		return tx.Create(version).Error
	})
}

func (s *mysqlStore) Get(ctx context.Context, spaceID, name string) (*model.ConfigSet, error) {
	var b model.ConfigSet
	err := s.db.WithContext(ctx).Where("space_id = ? AND name = ?", spaceID, name).First(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (s *mysqlStore) GetVersion(
	ctx context.Context, spaceID, name string, version int,
) (*model.ConfigSet, *model.ConfigSetVersion, error) {
	b, err := s.Get(ctx, spaceID, name)
	if err != nil || b == nil {
		return nil, nil, err
	}
	q := s.db.WithContext(ctx).Where("configset_id = ?", b.ConfigSetID)
	if version <= 0 {
		q = q.Where("version <= ?", b.LatestVersion).Order("version DESC")
	} else {
		q = q.Where("version = ?", version)
	}
	var v model.ConfigSetVersion
	err = q.First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return b, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return b, &v, nil
}

func (s *mysqlStore) List(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.ConfigSet, int64, error) {
	if opts == nil {
		opts = &ListOptions{}
	}
	page, size := opts.Page, opts.PageSize
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	q := s.db.WithContext(ctx).Model(&model.ConfigSet{}).Where("space_id = ?", spaceID)
	if kw := strings.TrimSpace(opts.Keyword); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR display_name LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []*model.ConfigSet
	// 文件数在数据库内计算，历史快照中的正文无需传到服务进程。
	length := "JSON_LENGTH(files)"
	if s.db.Name() == "sqlite" {
		length = "json_array_length(files)"
	}
	countFiles := s.db.Model(&model.ConfigSetVersion{}).Select(length).
		Where("configset_id = configsets.configset_id AND version <= configsets.latest_version").
		Order("version DESC").Limit(1)
	q = q.Select("configsets.*, (?) AS file_count", countFiles).Order("name ASC").Offset((page - 1) * size).Limit(size)
	if err := q.Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *mysqlStore) UpdateMeta(ctx context.Context, configset *model.ConfigSet, expectedVersion int) error {
	now := time.Now()
	res := s.db.WithContext(ctx).Model(&model.ConfigSet{}).
		Where("configset_id = ? AND latest_version = ?", configset.ConfigSetID, expectedVersion).
		Updates(map[string]any{
			"display_name":   configset.DisplayName,
			"description":    configset.Description,
			"updated_by":     configset.UpdatedBy,
			"updated_at":     now,
			"latest_version": expectedVersion + 1,
		})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrVersionConflict
	}
	configset.LatestVersion, configset.UpdatedAt = expectedVersion+1, now
	return nil
}

func (s *mysqlStore) AppendVersion(
	ctx context.Context, configset *model.ConfigSet, version *model.ConfigSetVersion, expectedVersion int,
) error {
	now := time.Now()
	next := expectedVersion + 1
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.ConfigSet{}).
			Where("configset_id = ? AND latest_version = ?", configset.ConfigSetID, expectedVersion).
			Updates(map[string]any{
				"latest_version": next,
				"display_name":   configset.DisplayName,
				"description":    configset.Description,
				"updated_by":     configset.UpdatedBy,
				"updated_at":     now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrVersionConflict
		}
		version.ConfigSetID, version.SpaceID, version.Version = configset.ConfigSetID, configset.SpaceID, next
		version.CreatedAt = now
		if err := tx.Create(version).Error; err != nil {
			if isDuplicateKey(err) {
				return ErrVersionConflict
			}
			return err
		}
		configset.LatestVersion = next
		configset.UpdatedAt = now
		return nil
	})
}

func (s *mysqlStore) Delete(ctx context.Context, spaceID, name string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var b model.ConfigSet
		err := tx.Where("space_id = ? AND name = ?", spaceID, name).First(&b).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := tx.Where("configset_id = ?", b.ConfigSetID).Delete(&model.ConfigSetVersion{}).Error; err != nil {
			return err
		}
		return tx.Where("configset_id = ?", b.ConfigSetID).Delete(&model.ConfigSet{}).Error
	})
}

// isDuplicateKey 兼容 MySQL（1062）与 SQLite（UNIQUE constraint）的唯一键冲突。
func isDuplicateKey(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "1062") || strings.Contains(msg, "UNIQUE constraint failed")
}
