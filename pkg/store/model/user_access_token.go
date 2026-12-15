package model

import "time"

// UserAccessToken 平台代用户持有的蓝鲸 auth_api 令牌。
// 不嵌 BaseModel：软删除会与 username 唯一索引冲突，令牌也不应保留历史。
// 令牌为空的记录是换取进行中的占位行。
type UserAccessToken struct {
	ID                 uint64     `gorm:"primaryKey;autoIncrement"`
	Username           string     `gorm:"size:64;not null;uniqueIndex:uk_user_access_tokens_username"`
	AccessTokenCipher  string     `gorm:"type:text"`
	RefreshTokenCipher string     `gorm:"type:text"`
	EncryptionKeyID    string     `gorm:"size:64"`
	ExpiresAt          *time.Time `gorm:"index"`
	RefreshedAt        *time.Time
	FailCount          int       `gorm:"not null;default:0"`
	LastSeenAt         time.Time `gorm:"index"`
	LockOwner          string    `gorm:"size:128"`
	LockUntil          *time.Time
	CreatedAt          time.Time `gorm:"autoCreateTime"`
	UpdatedAt          time.Time `gorm:"autoUpdateTime"`
}

// TableName returns the table name.
func (UserAccessToken) TableName() string {
	return "user_access_tokens"
}

// HasToken 是否已换取到令牌（占位行为假）。
func (t *UserAccessToken) HasToken() bool {
	return t.AccessTokenCipher != "" && t.ExpiresAt != nil
}

// ValidAt 令牌在 now 时是否仍有效。
func (t *UserAccessToken) ValidAt(now time.Time) bool {
	return t.HasToken() && t.ExpiresAt.After(now)
}
