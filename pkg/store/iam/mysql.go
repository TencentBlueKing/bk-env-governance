package iam

import (
	"context"
	"errors"

	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type mysqlStore struct {
	db *gorm.DB
}

// NewMySQLStore 创建基于 MySQL 的 IAM 存储。
func NewMySQLStore(db *gorm.DB) Store {
	return &mysqlStore{db: db}
}

func (s *mysqlStore) GetGradeManagerBySpaceID(ctx context.Context, spaceID string) (*model.IAMGradeManager, error) {
	var gm model.IAMGradeManager
	err := s.db.WithContext(ctx).Where("space_id = ?", spaceID).First(&gm).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &gm, nil
}

func (s *mysqlStore) CreateGradeManager(ctx context.Context, gm *model.IAMGradeManager) error {
	return s.db.WithContext(ctx).Create(gm).Error
}

func (s *mysqlStore) GetAdminRoleBySpaceID(ctx context.Context, spaceID string) (*model.IAMRole, error) {
	var role model.IAMRole
	err := s.db.WithContext(ctx).
		Where("space_id = ? AND role_code = ?", spaceID, model.IAMRoleCodeAdmin).
		First(&role).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &role, nil
}

func (s *mysqlStore) CreateRole(ctx context.Context, role *model.IAMRole) error {
	return s.db.WithContext(ctx).Create(role).Error
}
