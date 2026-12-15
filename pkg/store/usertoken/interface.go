// Package usertoken provides storage for platform-managed user access tokens.
package usertoken

import (
	"context"
	"errors"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ErrLeaseLost 当前副本已不再持有该用户的租约（已过期被抢走或记录已删除）。
var ErrLeaseLost = errors.New("user access token lease lost")

// TokenFields 换取或刷新成功后写入的字段，令牌已加密。
type TokenFields struct {
	AccessTokenCipher  string
	RefreshTokenCipher string
	EncryptionKeyID    string
	ExpiresAt          time.Time
	RefreshedAt        time.Time
}

// Store 用户令牌仓储。租约用条件 UPDATE / 占位行实现，不在事务内持有。
type Store interface {
	// Get 按用户名查询，不存在返回 nil, nil。
	Get(ctx context.Context, username string) (*model.UserAccessToken, error)
	// InsertPlaceholder 插入带租约的占位行；已有记录时返回 false。
	InsertPlaceholder(ctx context.Context, username, owner string, now, lockUntil time.Time) (bool, error)
	// AcquireLease 对已有记录抢租约，仅当无人持有或租约已过期时成功。
	AcquireLease(ctx context.Context, username, owner string, now, lockUntil time.Time) (bool, error)
	// SaveToken 写入令牌并清零 fail_count、释放租约；未持有租约返回 ErrLeaseLost。
	SaveToken(ctx context.Context, username, owner string, fields TokenFields) error
	// RecordFailure fail_count 加一并保留租约，返回新的失败次数；未持有租约返回 ErrLeaseLost。
	RecordFailure(ctx context.Context, username, owner string) (int, error)
	// ReleaseLease 释放本副本持有的租约。
	ReleaseLease(ctx context.Context, username, owner string) error
	// TouchLastSeen 更新最近一次网页登录时间。
	TouchLastSeen(ctx context.Context, username string, at time.Time) error
	// Delete 硬删除。
	Delete(ctx context.Context, username string) error
	// DeleteOwned 仅当本副本持有租约时硬删除。
	DeleteOwned(ctx context.Context, username, owner string) error
	// ListDue 按 id 升序分批返回待处理记录：令牌在 refreshBefore 前过期，或 last_seen_at 早于 idleBefore。
	ListDue(
		ctx context.Context, refreshBefore, idleBefore time.Time, afterID uint64, limit int,
	) ([]model.UserAccessToken, error)
}
