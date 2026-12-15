package usertoken

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

type mysqlStore struct {
	db *gorm.DB
}

// NewMySQLStore creates a MySQL-based user access token store.
func NewMySQLStore(db *gorm.DB) Store {
	return &mysqlStore{db: db}
}

func (s *mysqlStore) table(ctx context.Context) *gorm.DB {
	return s.db.WithContext(ctx).Model(&model.UserAccessToken{})
}

func (s *mysqlStore) Get(ctx context.Context, username string) (*model.UserAccessToken, error) {
	var row model.UserAccessToken
	err := s.db.WithContext(ctx).Where("username = ?", username).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *mysqlStore) InsertPlaceholder(
	ctx context.Context, username, owner string, now, lockUntil time.Time,
) (bool, error) {
	row := &model.UserAccessToken{Username: username, LastSeenAt: now, LockOwner: owner, LockUntil: &lockUntil}
	res := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(row)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (s *mysqlStore) AcquireLease(
	ctx context.Context, username, owner string, now, lockUntil time.Time,
) (bool, error) {
	res := s.table(ctx).
		Where("username = ? AND (lock_until IS NULL OR lock_until < ?)", username, now).
		Updates(map[string]any{"lock_owner": owner, "lock_until": lockUntil})
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (s *mysqlStore) SaveToken(ctx context.Context, username, owner string, f TokenFields) error {
	return s.updateOwned(ctx, username, owner, map[string]any{
		"access_token_cipher":  f.AccessTokenCipher,
		"refresh_token_cipher": f.RefreshTokenCipher,
		"encryption_key_id":    f.EncryptionKeyID,
		"expires_at":           f.ExpiresAt,
		"refreshed_at":         f.RefreshedAt,
		"fail_count":           0,
		"lock_owner":           "",
		"lock_until":           nil,
	})
}

func (s *mysqlStore) RecordFailure(ctx context.Context, username, owner string) (int, error) {
	err := s.updateOwned(ctx, username, owner, map[string]any{"fail_count": gorm.Expr("fail_count + 1")})
	if err != nil {
		return 0, err
	}
	row, err := s.Get(ctx, username)
	if err != nil {
		return 0, err
	}
	if row == nil {
		return 0, ErrLeaseLost
	}
	return row.FailCount, nil
}

func (s *mysqlStore) ReleaseLease(ctx context.Context, username, owner string) error {
	return s.table(ctx).
		Where("username = ? AND lock_owner = ?", username, owner).
		Updates(map[string]any{"lock_owner": "", "lock_until": nil}).Error
}

func (s *mysqlStore) TouchLastSeen(ctx context.Context, username string, at time.Time) error {
	return s.table(ctx).Where("username = ?", username).Update("last_seen_at", at).Error
}

func (s *mysqlStore) Delete(ctx context.Context, username string) error {
	return s.db.WithContext(ctx).Where("username = ?", username).Delete(&model.UserAccessToken{}).Error
}

func (s *mysqlStore) DeleteOwned(ctx context.Context, username, owner string) error {
	return s.db.WithContext(ctx).
		Where("username = ? AND lock_owner = ?", username, owner).
		Delete(&model.UserAccessToken{}).Error
}

func (s *mysqlStore) ListDue(
	ctx context.Context, refreshBefore, idleBefore time.Time, afterID uint64, limit int,
) ([]model.UserAccessToken, error) {
	var rows []model.UserAccessToken
	err := s.db.WithContext(ctx).
		Where("id > ?", afterID).
		Where("(access_token_cipher <> '' AND expires_at < ?) OR last_seen_at < ?", refreshBefore, idleBefore).
		Order("id").Limit(limit).Find(&rows).Error
	return rows, err
}

// updateOwned 仅更新本副本持有租约的记录，影响 0 行返回 ErrLeaseLost。
func (s *mysqlStore) updateOwned(ctx context.Context, username, owner string, values map[string]any) error {
	res := s.table(ctx).Where("username = ? AND lock_owner = ?", username, owner).Updates(values)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrLeaseLost
	}
	return nil
}
