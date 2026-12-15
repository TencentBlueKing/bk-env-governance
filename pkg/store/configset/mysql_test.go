package configset

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func setupStore(t *testing.T) Store {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.ConfigSet{}, &model.ConfigSetVersion{}))
	return NewMySQLStore(db)
}

func newConfigSet(spaceID, name string) (*model.ConfigSet, *model.ConfigSetVersion) {
	return &model.ConfigSet{ConfigSetID: "configset-" + spaceID + name, SpaceID: spaceID, Name: name},
		&model.ConfigSetVersion{Files: model.ConfigSetFiles{{Name: "a.sh", Content: "echo a", SHA256: "x"}}, TotalBytes: 6}
}

func TestStore_CreateGetVersion(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()
	b, v := newConfigSet("sp1", "game")
	require.NoError(t, s.Create(ctx, b, v))
	assert.Equal(t, 1, b.LatestVersion)

	dup, dupV := newConfigSet("sp1", "game")
	dup.ConfigSetID = "configset-other"
	assert.ErrorIs(t, s.Create(ctx, dup, dupV), ErrAlreadyExists)

	// 不同空间可同名
	other, otherV := newConfigSet("sp2", "game")
	require.NoError(t, s.Create(ctx, other, otherV))

	gotB, gotV, err := s.GetVersion(ctx, "sp1", "game", 0)
	require.NoError(t, err)
	require.NotNil(t, gotV)
	assert.Equal(t, b.ConfigSetID, gotB.ConfigSetID)
	assert.Equal(t, "echo a", gotV.Files[0].Content)

	missing, _, err := s.GetVersion(ctx, "sp1", "none", 0)
	require.NoError(t, err)
	assert.Nil(t, missing)

	_, noVer, err := s.GetVersion(ctx, "sp1", "game", 9)
	require.NoError(t, err)
	assert.Nil(t, noVer)
}

func TestStore_AppendVersionConflict(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()
	b, v := newConfigSet("sp1", "game")
	require.NoError(t, s.Create(ctx, b, v))

	next := &model.ConfigSetVersion{Files: model.ConfigSetFiles{{Name: "a.sh", Content: "echo b"}}, TotalBytes: 6}
	b.DisplayName = "游戏"
	require.NoError(t, s.AppendVersion(ctx, b, next, 1))
	assert.Equal(t, 2, b.LatestVersion)
	assert.Equal(t, 2, next.Version)

	stale := &model.ConfigSetVersion{Files: model.ConfigSetFiles{}}
	assert.ErrorIs(t, s.AppendVersion(ctx, b, stale, 1), ErrVersionConflict)

	_, v1, err := s.GetVersion(ctx, "sp1", "game", 1)
	require.NoError(t, err)
	assert.Equal(t, "echo a", v1.Files[0].Content, "旧版本不可变")
	got, err := s.Get(ctx, "sp1", "game")
	require.NoError(t, err)
	assert.Equal(t, "游戏", got.DisplayName)

	got.Description = "desc"
	assert.ErrorIs(t, s.UpdateMeta(ctx, got, 1), ErrVersionConflict)
	require.NoError(t, s.UpdateMeta(ctx, got, 2))
}

func TestStore_ListCountsDelete(t *testing.T) {
	s := setupStore(t)
	ctx := context.Background()
	for _, name := range []string{"b-two", "a-one"} {
		b, v := newConfigSet("sp1", name)
		require.NoError(t, s.Create(ctx, b, v))
	}
	items, total, err := s.List(ctx, "sp1", &ListOptions{Page: 1, PageSize: 10, Keyword: "one"})
	require.NoError(t, err)
	assert.EqualValues(t, 1, total)
	require.Len(t, items, 1)

	items, total, err = s.List(ctx, "sp1", nil)
	require.NoError(t, err)
	assert.EqualValues(t, 2, total)
	assert.Equal(t, "a-one", items[0].Name)

	assert.Equal(t, 1, items[0].FileCount)

	assert.ErrorIs(t, s.Delete(ctx, "sp1", "missing"), ErrNotFound)
	require.NoError(t, s.Delete(ctx, "sp1", "a-one"))
	got, err := s.Get(ctx, "sp1", "a-one")
	require.NoError(t, err)
	assert.Nil(t, got)

	// 硬删除后可同名重建
	b, v := newConfigSet("sp1", "a-one")
	require.NoError(t, s.Create(ctx, b, v))

}
