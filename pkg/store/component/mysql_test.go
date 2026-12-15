package component

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func TestMySQLComponentTemplateStore_ListTemplateCandidates(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.ComponentTemplate{})
	store := NewMySQLComponentTemplateStore(db)
	ctx := context.Background()

	seed := []*model.ComponentTemplate{
		{TemplateID: "space-published", SpaceID: "space-1", Name: "mysql", Provider: "system", Version: "1", Status: model.StatusPublished, Enabled: true},
		{TemplateID: "space-disabled", SpaceID: "space-1", Name: "mysql", Provider: "system", Version: "2", Status: model.StatusPublished, Enabled: false},
		{TemplateID: "public-deprecated", SpaceID: "", Name: "mysql", Provider: "system", Version: "1", Status: model.StatusDeprecated, Enabled: true},
		{TemplateID: "other-provider", SpaceID: "space-1", Name: "mysql", Provider: "dbm", Version: "1", Status: model.StatusPublished, Enabled: true},
	}
	for _, template := range seed {
		require.NoError(t, store.Create(ctx, template))
	}

	spaceCandidates, err := store.ListTemplateCandidates(ctx, "space-1", "system", "mysql")
	require.NoError(t, err)
	require.Len(t, spaceCandidates, 2)

	publicCandidates, err := store.ListTemplateCandidates(ctx, "", "system", "mysql")
	require.NoError(t, err)
	require.Len(t, publicCandidates, 1)
	require.Equal(t, model.StatusDeprecated, publicCandidates[0].Status)
}

func TestMySQLComponentInstanceStore_RestoreDeletedRestoresExactSoftDeletedRow(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.ComponentInstance{})
	store := NewMySQLComponentInstanceStore(db)
	ctx := context.Background()
	instance := &model.ComponentInstance{
		ComponentID: "cmp-restore", SpaceID: "space-1", Name: "mysql-main",
		Dependencies: model.JSON(`[{"component_id":"cmp-shared","is_required":true}]`),
	}
	require.NoError(t, store.Create(ctx, instance))
	require.NoError(t, store.Delete(ctx, instance.ID))
	deleted, err := store.GetByComponentID(ctx, instance.ComponentID)
	require.NoError(t, err)
	require.Nil(t, deleted)

	require.NoError(t, store.RestoreDeleted(ctx, instance))
	restored, err := store.GetByComponentID(ctx, instance.ComponentID)
	require.NoError(t, err)
	require.Equal(t, instance.ID, restored.ID)
	require.JSONEq(t, string(instance.Dependencies), string(restored.Dependencies))
}

func TestUpdateTransactionLocksStableIDs(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.ComponentInstance{})
	for _, id := range []uint64{10, 20, 30} {
		require.NoError(t, db.Create(&model.ComponentInstance{
			BaseModel:   model.BaseModel{ID: id},
			ComponentID: "component-" + string(rune('a'+id/10)),
			SpaceID:     "space-1",
			Name:        "component",
			DisplayName: "before",
		}).Error)
	}

	var sqlLog bytes.Buffer
	session := db.Session(&gorm.Session{
		Logger: logger.New(log.New(&sqlLog, "", 0), logger.Config{LogLevel: logger.Info}),
	})
	var sawForUpdate bool
	callbackName := "test:observe-component-update-lock"
	require.NoError(t, session.Callback().Query().Before("gorm:query").Register(
		callbackName,
		func(tx *gorm.DB) {
			if tx.Statement.Table != "component_instances" {
				return
			}
			lockClause, ok := tx.Statement.Clauses["FOR"]
			if !ok {
				return
			}
			locking, ok := lockClause.Expression.(clause.Locking)
			sawForUpdate = ok && locking.Strength == clause.LockingStrengthUpdate
		},
	))
	t.Cleanup(func() {
		_ = session.Callback().Query().Remove(callbackName)
	})

	store := &mysqlComponentInstanceStore{db: session}
	injected := errors.New("rollback transaction")
	var boundStore *mysqlComponentInstanceStore
	err := store.WithUpdateTransaction(
		context.Background(),
		[]uint64{30, 10, 20, 20},
		func(bound ComponentInstanceStore) error {
			var ok bool
			boundStore, ok = bound.(*mysqlComponentInstanceStore)
			require.True(t, ok)
			require.NotSame(t, store.db, boundStore.db)

			instance, getErr := bound.Get(context.Background(), 10)
			if getErr != nil {
				return getErr
			}
			instance.DisplayName = "must-rollback"
			if updateErr := bound.Update(context.Background(), instance); updateErr != nil {
				return updateErr
			}
			return injected
		},
	)
	require.ErrorIs(t, err, injected)
	require.NotNil(t, boundStore)
	require.True(t, sawForUpdate)
	require.Contains(t, strings.ToUpper(sqlLog.String()), "ORDER BY ID ASC")

	instance, err := store.Get(context.Background(), 10)
	require.NoError(t, err)
	require.Equal(t, "before", instance.DisplayName)
}

// TestMySQLComponentInstanceStore_ExistsSpaceScopedName 锁定空间级名称存在性查询的三条语义：
// 仅限本空间、仅限空间级实例（environment_id IS NULL）、名称比较忽略大小写。
func TestMySQLComponentInstanceStore_ExistsSpaceScopedName(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.ComponentInstance{})
	store := NewMySQLComponentInstanceStore(db)
	ctx := context.Background()

	envID := uint64(1)
	seed := []*model.ComponentInstance{
		{ComponentID: "cmp-space-scoped", SpaceID: "space-1", Name: "RainbowApp"},
		{ComponentID: "cmp-env-scoped", SpaceID: "space-1", EnvironmentID: &envID, Name: "EnvOnlyApp"},
		{ComponentID: "cmp-other-space", SpaceID: "space-2", Name: "OtherSpaceApp"},
	}
	for _, instance := range seed {
		require.NoError(t, store.Create(ctx, instance))
	}

	tests := []struct {
		desc         string
		spaceID      string
		instanceName string
		want         bool
	}{
		{"同空间空间级实例同名命中", "space-1", "RainbowApp", true},
		{"名称比较忽略大小写", "space-1", "rAINBOWapp", true},
		{"同空间同名实例属于某环境，不视为占用", "space-1", "EnvOnlyApp", false},
		{"同名空间级实例属于其他空间", "space-1", "OtherSpaceApp", false},
		{"空间内不存在该名称", "space-1", "Unknown", false},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			got, err := store.ExistsSpaceScopedName(ctx, tt.spaceID, tt.instanceName)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

// TestMySQLComponentInstanceStore_ExistsSpaceScopedName_IgnoresSoftDeleted 锁定删除后名称可复用：
// 实例删除走 GORM 软删除，已删除实例不应继续占用空间级名称。
func TestMySQLComponentInstanceStore_ExistsSpaceScopedName_IgnoresSoftDeleted(t *testing.T) {
	db := testutil.SetupTestDB(t, &model.ComponentInstance{})
	store := NewMySQLComponentInstanceStore(db)
	ctx := context.Background()

	instance := &model.ComponentInstance{ComponentID: "cmp-1", SpaceID: "space-1", Name: "RainbowApp"}
	require.NoError(t, store.Create(ctx, instance))

	exists, err := store.ExistsSpaceScopedName(ctx, "space-1", "RainbowApp")
	require.NoError(t, err)
	require.True(t, exists)

	require.NoError(t, store.Delete(ctx, instance.ID))

	exists, err = store.ExistsSpaceScopedName(ctx, "space-1", "RainbowApp")
	require.NoError(t, err)
	require.False(t, exists)
}
