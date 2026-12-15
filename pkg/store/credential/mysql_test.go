package credential

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func setupCredentialTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Credential{}, &model.CredentialType{}))
	return db
}

func TestMySQLCredentialTypeStore_Update(t *testing.T) {
	db := setupCredentialTestDB(t)
	store := NewMySQLCredentialTypeStore(db)
	ctx := context.Background()

	t.Run("allows mutable fields", func(t *testing.T) {
		credType := &model.CredentialType{
			Code:     "generic",
			Name:     "通用密钥",
			Provider: "",
		}
		require.NoError(t, store.Create(ctx, credType))

		credType.Name = "通用密钥（更新）"
		require.NoError(t, store.Update(ctx, credType))

		got, err := store.GetByCode(ctx, "generic")
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "通用密钥（更新）", got.Name)
	})

	t.Run("overwrites all fields (full Save semantics)", func(t *testing.T) {
		credType := &model.CredentialType{
			Code:        "full-overwrite",
			Name:        "Original",
			Description: "original description",
			Provider:    "",
		}
		require.NoError(t, store.Create(ctx, credType))

		// Save 是全量覆盖：清空 Description 后，DB 中也应为空而非保留旧值。
		// 这验证了 "NOTE: Save 是全量覆盖更新字段" 契约，
		// 调用方必须传入完整对象，否则未设置的字段会被清空。
		credType.Description = ""
		require.NoError(t, store.Update(ctx, credType))

		got, err := store.GetByCode(ctx, "full-overwrite")
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Empty(t, got.Description,
			"Save is full overwrite: cleared field must be empty, not retained from DB")
	})

	t.Run("returns not found for missing credential type", func(t *testing.T) {
		credType := &model.CredentialType{
			Code:     "missing",
			Name:     "n",
			Provider: "aws",
		}
		credType.ID = 999
		err := store.Update(ctx, credType)
		assert.ErrorIs(t, err, ErrCredentialTypeNotFound)
	})

	t.Run("rejects immutable fields", func(t *testing.T) {
		tests := []struct {
			name   string
			mutate func(*model.CredentialType)
		}{
			{
				name: "code",
				mutate: func(c *model.CredentialType) {
					c.Code = "other"
				},
			},
			{
				name: "provider",
				mutate: func(c *model.CredentialType) {
					c.Provider = "tencent"
				},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				credType := &model.CredentialType{
					Code:     "cloud-access-key-" + tt.name,
					Name:     "n",
					Provider: "aws",
				}
				require.NoError(t, store.Create(ctx, credType))

				tt.mutate(credType)
				err := store.Update(ctx, credType)
				assert.ErrorIs(t, err, ErrCredentialTypeImmutableField)
			})
		}
	})
}

func TestMySQLCredentialStore_Update(t *testing.T) {
	db := setupCredentialTestDB(t)
	store := NewMySQLCredentialStore(db)
	ctx := context.Background()

	t.Run("allows mutable fields", func(t *testing.T) {
		cred := &model.Credential{
			SpaceID:  "space-1",
			Name:     "my-cred",
			Type:     "generic",
			Provider: "",
			Status:   model.StatusActive,
		}
		require.NoError(t, store.Create(ctx, cred))

		cred.DisplayName = "updated"
		require.NoError(t, store.Update(ctx, cred))

		got, err := store.Get(ctx, cred.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, "updated", got.DisplayName)
	})

	t.Run("overwrites all fields (full Save semantics)", func(t *testing.T) {
		cred := &model.Credential{
			SpaceID:     "space-1",
			Name:        "full-overwrite-cred",
			Type:        "generic",
			Provider:    "",
			Status:      model.StatusActive,
			Description: "original description",
		}
		require.NoError(t, store.Create(ctx, cred))

		// Save 是全量覆盖：清空 Description 后，DB 中也应为空而非保留旧值。
		cred.Description = ""
		require.NoError(t, store.Update(ctx, cred))

		got, err := store.Get(ctx, cred.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Empty(t, got.Description,
			"Save is full overwrite: cleared field must be empty, not retained from DB")
	})

	t.Run("returns not found for missing credential", func(t *testing.T) {
		cred := &model.Credential{
			SpaceID:  "space-1",
			Name:     "missing",
			Type:     "generic",
			Provider: "",
			Status:   model.StatusActive,
		}
		cred.ID = 999
		err := store.Update(ctx, cred)
		assert.ErrorIs(t, err, ErrCredentialNotFound)
	})

	t.Run("rejects immutable fields", func(t *testing.T) {
		tests := []struct {
			name   string
			mutate func(*model.Credential)
		}{
			{
				name: "type",
				mutate: func(c *model.Credential) {
					c.Type = "other"
				},
			},
			{
				name: "provider",
				mutate: func(c *model.Credential) {
					c.Provider = "tencent"
				},
			},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				cred := &model.Credential{
					SpaceID:  "space-1",
					Name:     "my-cred-" + tt.name,
					Type:     "generic",
					Provider: "aws",
					Status:   model.StatusActive,
				}
				require.NoError(t, store.Create(ctx, cred))

				tt.mutate(cred)
				err := store.Update(ctx, cred)
				assert.ErrorIs(t, err, ErrCredentialImmutableField)
			})
		}
	})
}

func TestMySQLCredentialStore_List_KeywordSearch(t *testing.T) {
	db := setupCredentialTestDB(t)
	store := NewMySQLCredentialStore(db)
	ctx := context.Background()

	require.NoError(t, store.Create(ctx, &model.Credential{
		SpaceID:     "space-1",
		Name:        "aws-prod-key",
		DisplayName: "AWS Production Key",
		Type:        "generic",
		Status:      model.StatusActive,
	}))
	require.NoError(t, store.Create(ctx, &model.Credential{
		SpaceID:     "space-1",
		Name:        "rainbow-cred",
		DisplayName: "七彩石凭证",
		Description: "used for rainbow admin api",
		Type:        model.CredTypeRainbow,
		Status:      model.StatusActive,
	}))

	t.Run("matches name", func(t *testing.T) {
		results, total, err := store.List(ctx, &ListOptions{Page: 1, PageSize: 20, Keyword: "aws"})
		require.NoError(t, err)
		assert.EqualValues(t, 1, total)
		require.Len(t, results, 1)
		assert.Equal(t, "aws-prod-key", results[0].Name)
	})

	t.Run("matches display_name", func(t *testing.T) {
		results, total, err := store.List(ctx, &ListOptions{Page: 1, PageSize: 20, Keyword: "七彩石"})
		require.NoError(t, err)
		assert.EqualValues(t, 1, total)
		require.Len(t, results, 1)
		assert.Equal(t, "rainbow-cred", results[0].Name)
	})

	t.Run("matches description", func(t *testing.T) {
		results, total, err := store.List(ctx, &ListOptions{Page: 1, PageSize: 20, Keyword: "admin api"})
		require.NoError(t, err)
		assert.EqualValues(t, 1, total)
		require.Len(t, results, 1)
		assert.Equal(t, "rainbow-cred", results[0].Name)
	})

	t.Run("no match returns empty", func(t *testing.T) {
		results, total, err := store.List(ctx, &ListOptions{Page: 1, PageSize: 20, Keyword: "nonexistent"})
		require.NoError(t, err)
		assert.EqualValues(t, 0, total)
		assert.Empty(t, results)
	})
}

func TestMySQLCredentialStore_ExistsActiveByType(t *testing.T) {
	db := setupCredentialTestDB(t)
	store := NewMySQLCredentialStore(db)
	ctx := context.Background()

	activeCred := &model.Credential{
		SpaceID: "space-1",
		Name:    "rainbow-1",
		Type:    model.CredTypeRainbow,
		Status:  model.StatusActive,
	}
	require.NoError(t, store.Create(ctx, activeCred))
	require.NoError(t, store.Create(ctx, &model.Credential{
		SpaceID: "space-1",
		Name:    "rainbow-disabled",
		Type:    model.CredTypeRainbow,
		Status:  model.StatusDisabled,
	}))

	exists, err := store.ExistsActiveByType(ctx, "space-1", model.CredTypeRainbow, 0)
	require.NoError(t, err)
	assert.True(t, exists)

	exists, err = store.ExistsActiveByType(ctx, "space-2", model.CredTypeRainbow, 0)
	require.NoError(t, err)
	assert.False(t, exists)

	exists, err = store.ExistsActiveByType(ctx, "space-1", model.CredTypeRainbow, activeCred.ID)
	require.NoError(t, err)
	assert.False(t, exists)
}
