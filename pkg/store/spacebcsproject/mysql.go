package spacebcsproject

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type mysqlStore struct {
	db *gorm.DB
}

// NewMySQLStore 创建基于 MySQL 的空间 BCS 项目关联存储。
func NewMySQLStore(db *gorm.DB) Store {
	return &mysqlStore{db: db}
}

func (s *mysqlStore) ListBySpaceID(ctx context.Context, spaceID string) ([]*model.SpaceBcsProject, error) {
	bindings := make([]*model.SpaceBcsProject, 0)
	err := s.db.WithContext(ctx).
		Where("space_id = ?", spaceID).
		Order("created_at ASC, id ASC").
		Find(&bindings).Error
	if err != nil {
		return nil, err
	}
	return bindings, nil
}

func (s *mysqlStore) Create(ctx context.Context, binding *model.SpaceBcsProject) error {
	return s.db.WithContext(ctx).Create(binding).Error
}

func (s *mysqlStore) DeleteBySpaceID(ctx context.Context, spaceID string) error {
	return s.db.WithContext(ctx).Where("space_id = ?", spaceID).Delete(&model.SpaceBcsProject{}).Error
}

func (s *mysqlStore) Get(ctx context.Context, spaceID, projectCode string) (*model.SpaceBcsProject, error) {
	var binding model.SpaceBcsProject
	err := s.db.WithContext(ctx).
		Where("space_id = ? AND project_code = ?", spaceID, projectCode).
		First(&binding).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &binding, nil
}

func (s *mysqlStore) GetCreatedBySpaceID(ctx context.Context, spaceID string) (*model.SpaceBcsProject, error) {
	var binding model.SpaceBcsProject
	err := s.db.WithContext(ctx).
		Where("created_space_id = ?", spaceID).
		First(&binding).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &binding, nil
}
