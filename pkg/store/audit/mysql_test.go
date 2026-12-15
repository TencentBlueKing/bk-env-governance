package audit

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func setupAuditLogStore(t *testing.T) AuditLogStore {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.AuditLog{}))
	return NewMySQLAuditLogStore(db)
}

func TestEscapeLikePattern(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "abc", escapeLikePattern("abc"))
	assert.Equal(t, "100!%!_a!!b", escapeLikePattern("100%_a!b"))
}

func TestAuditLogStore_ListKeywordAndAllCategories(t *testing.T) {
	t.Parallel()
	store := setupAuditLogStore(t)
	ctx := context.Background()

	records := []*model.AuditLog{
		{
			RequestID:    "req-console-1",
			SpaceID:      "sp-1",
			TraceID:      "trace-console-abc",
			Category:     "component",
			Action:       "console_login",
			ResourceType: "component",
			ResourceID:   "cmp-sandbox-1",
			ResourceName: "sbx-alpha-0",
			Operator: model.AuditOperator{
				UserID:      "u-alice",
				Username:    "alice",
				DisplayName: "Alice Wang",
			},
			Result:      "success",
			IsSensitive: true,
		},
		{
			RequestID:    "req-file-1",
			SpaceID:      "sp-1",
			TraceID:      "trace-file-xyz",
			Category:     "component",
			Action:       "file_upload",
			ResourceType: "component",
			ResourceID:   "cmp-sandbox-2",
			ResourceName: "sbx-100%_beta",
			Operator: model.AuditOperator{
				UserID:      "u-bob",
				Username:    "bob",
				DisplayName: "Bob Li",
			},
			Result:       "failed",
			ErrorMessage: "disk quota exceeded",
			IsSensitive:  true,
		},
		{
			RequestID:    "req-space-1",
			SpaceID:      "sp-1",
			Category:     "space",
			Action:       "create",
			ResourceType: "space",
			ResourceID:   "sp-1",
			ResourceName: "demo-space",
			Operator: model.AuditOperator{
				UserID:   "u-alice",
				Username: "alice",
			},
			Result: "success",
		},
	}
	for _, r := range records {
		require.NoError(t, store.Create(ctx, r))
	}

	// 不指定 Category 时返回 space + component 全量记录
	all, total, err := store.List(ctx, &AuditLogListOptions{SpaceID: "sp-1"})
	require.NoError(t, err)
	assert.Equal(t, int64(3), total)
	assert.Len(t, all, 3)

	// 按资源名关键词搜索
	byName, total, err := store.List(ctx, &AuditLogListOptions{SpaceID: "sp-1", Keyword: "sbx-alpha"})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Equal(t, "req-console-1", byName[0].RequestID)

	// 按错误信息关键词搜索
	byErr, total, err := store.List(ctx, &AuditLogListOptions{SpaceID: "sp-1", Keyword: "disk quota"})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Equal(t, "req-file-1", byErr[0].RequestID)

	// 按操作人显示名搜索
	byOp, total, err := store.List(ctx, &AuditLogListOptions{SpaceID: "sp-1", Keyword: "Alice Wang"})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Equal(t, "req-console-1", byOp[0].RequestID)

	// LIKE 通配符应按字面量匹配，不应匹配到其他记录
	byWildcard, total, err := store.List(ctx, &AuditLogListOptions{SpaceID: "sp-1", Keyword: "100%_"})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	assert.Equal(t, "req-file-1", byWildcard[0].RequestID)
}
