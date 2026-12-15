package store

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/model"
	pkgcfg "github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/log"
)

func openMemoryDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:%s_%d?mode=memory&cache=shared", t.Name(), time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	return db
}

func TestStoreMigrateIdempotentAndCRUD(t *testing.T) {
	st, err := NewWithDB(openMemoryDB(t))
	require.NoError(t, err)
	defer func() {
		require.NoError(t, st.Close())
	}()

	ctx := context.Background()
	require.NoError(t, st.Ping(ctx))

	// 首次迁移与重复迁移均应幂等成功。
	require.NoError(t, st.Migrate(ctx))
	require.NoError(t, st.Migrate(ctx))

	for _, table := range []string{
		"saas_scene_packs",
		"saas_space_scene_bindings",
		"saas_tcaplus_zone_reservations",
		"saas_env_extensions",
	} {
		assert.True(t, st.DB().Migrator().HasTable(table), "expected table %s to exist", table)
	}

	now := time.Now().UTC().Truncate(time.Millisecond)
	pack := &model.ScenePack{
		PackID:      "scene-game-sandbox",
		Code:        "game_sandbox",
		Name:        "游戏沙箱工作台",
		Category:    "game",
		DefaultView: "workbench",
		SpecJSON:    `{"actions":["publish","truncate"]}`,
		Version:     1,
		Enabled:     true,
		CreatedBy:   "sheenwang",
		UpdatedBy:   "sheenwang",
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	require.NoError(t, st.DB().Create(pack).Error)

	// 唯一索引 uk_code 应阻止重复编码写入。
	dupPack := *pack
	dupPack.ID = 0
	dupPack.PackID = "scene-game-sandbox-2"
	require.Error(t, st.DB().Create(&dupPack).Error)

	binding := &model.SpaceSceneBinding{
		SpaceID:    "space-1",
		PackID:     pack.PackID,
		IsDefault:  true,
		ConfigJSON: `{"default_template":"tpl-1"}`,
		UpdatedBy:  "sheenwang",
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	require.NoError(t, st.DB().Create(binding).Error)

	reservation := &model.TcaplusZoneReservation{
		ReservationID: "resv-1",
		SpaceID:       "space-1",
		BizEnvKey:     "dev-01",
		SourceEnvID:   "env-old-1",
		AppID:         1001,
		SetID:         2002,
		ZoneID:        3,
		SchemaMeta:    "v1.2.0",
		Status:        model.ReservationStatusReserved,
		ExpireAt:      now.Add(7 * 24 * time.Hour),
		CreatedBy:     "sheenwang",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	require.NoError(t, st.DB().Create(reservation).Error)

	ext := &model.EnvExtension{
		SpaceID:        "space-1",
		EnvID:          "env-1",
		PackID:         pack.PackID,
		BizEnvKey:      "dev-01",
		CurrentVerLine: "release-202612",
		LastTaskID:     "task-1",
		TagsJSON:       `{"owner":"game"}`,
		UpdatedBy:      "sheenwang",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	require.NoError(t, st.DB().Create(ext).Error)

	// 校验事务提交与回滚。
	err = st.Transaction(ctx, func(tx *gorm.DB) error {
		if txErr := tx.Model(&model.EnvExtension{}).
			Where("env_id = ?", "env-1").
			Update("current_ver_line", "release-rollback").Error; txErr != nil {
			return txErr
		}
		return errors.New("force rollback")
	})
	require.Error(t, err)

	var loaded model.EnvExtension
	require.NoError(t, st.DB().Where("env_id = ?", "env-1").First(&loaded).Error)
	assert.Equal(t, "release-202612", loaded.CurrentVerLine)
}

func TestOpenWithConnectorRetriesAndRecovers(t *testing.T) {
	cfg := config.Default().Database
	cfg.Enabled = true
	cfg.Host = "127.0.0.1"
	cfg.Username = "saas"
	cfg.Database = "bkenv_saas"
	cfg.ConnectRetries = 2
	cfg.ConnectRetryInterval = 5 * time.Millisecond
	cfg.PingTimeout = time.Second

	var attempts int32
	st, err := openWithConnector(context.Background(), cfg, nil, func(_ config.DatabaseConfig) (*gorm.DB, error) {
		n := atomic.AddInt32(&attempts, 1)
		if n < 3 {
			return nil, errors.New("mysql not ready")
		}
		return openMemoryDB(t), nil
	})
	require.NoError(t, err)
	defer func() {
		require.NoError(t, st.Close())
	}()
	assert.Equal(t, int32(3), atomic.LoadInt32(&attempts))
}

func TestOpenWithConnectorExhaustsRetries(t *testing.T) {
	cfg := config.Default().Database
	cfg.Enabled = true
	cfg.Host = "127.0.0.1"
	cfg.Username = "saas"
	cfg.Database = "bkenv_saas"
	cfg.ConnectRetries = 2
	cfg.ConnectRetryInterval = time.Millisecond

	var attempts int32
	_, err := openWithConnector(context.Background(), cfg, nil, func(_ config.DatabaseConfig) (*gorm.DB, error) {
		atomic.AddInt32(&attempts, 1)
		return nil, errors.New("connection refused")
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed after 3 attempts")
	assert.Equal(t, int32(3), atomic.LoadInt32(&attempts))
}

func TestOpenWithConnectorRespectsContextCancel(t *testing.T) {
	cfg := config.Default().Database
	cfg.Enabled = true
	cfg.Host = "127.0.0.1"
	cfg.Username = "saas"
	cfg.Database = "bkenv_saas"
	cfg.ConnectRetries = 5
	cfg.ConnectRetryInterval = 200 * time.Millisecond

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := openWithConnector(ctx, cfg, nil, func(_ config.DatabaseConfig) (*gorm.DB, error) {
		return nil, errors.New("still starting")
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestStoreEdgeCases(t *testing.T) {
	_, err := NewWithDB(nil)
	require.Error(t, err)

	_, err = Open(context.Background(), config.Default().Database, nil)
	require.Error(t, err)

	_, err = openWithConnector(context.Background(), config.Default().Database, nil, nil)
	require.Error(t, err)

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = openWithConnector(cancelledCtx, config.Default().Database, nil, func(_ config.DatabaseConfig) (*gorm.DB, error) {
		return openMemoryDB(t), nil
	})
	require.Error(t, err)
	assert.ErrorIs(t, err, context.Canceled)

	var nilStore *Store
	require.Error(t, nilStore.Ping(context.Background()))
	require.Error(t, nilStore.Migrate(context.Background()))
	require.Error(t, nilStore.Transaction(context.Background(), func(_ *gorm.DB) error { return nil }))
	require.NoError(t, nilStore.Close())
}

func TestOpenWithClosedDBTriggersPingRetryAndLogs(t *testing.T) {
	logger, err := log.New(&pkgcfg.LogConfig{
		Level:  "error",
		Format: "json",
		Output: "stdout",
	})
	require.NoError(t, err)

	cfg := config.Default().Database
	cfg.Enabled = true
	cfg.Host = "127.0.0.1"
	cfg.Username = "saas"
	cfg.Database = "bkenv_saas"
	cfg.ConnectRetries = 1
	cfg.ConnectRetryInterval = time.Millisecond
	cfg.PingTimeout = 0 // 触发默认 pingTimeout 回退分支

	var attempts int32
	st, err := openWithConnector(context.Background(), cfg, logger, func(_ config.DatabaseConfig) (*gorm.DB, error) {
		n := atomic.AddInt32(&attempts, 1)
		db := openMemoryDB(t)
		if n == 1 {
			sqlDB, sqlErr := db.DB()
			require.NoError(t, sqlErr)
			require.NoError(t, sqlDB.Close())
		}
		return db, nil
	})
	require.NoError(t, err)
	defer func() {
		require.NoError(t, st.Close())
	}()
	assert.Equal(t, int32(2), atomic.LoadInt32(&attempts))
}

func TestOpenMySQLUnreachableFastFail(t *testing.T) {
	cfg := config.Default().Database
	cfg.Enabled = true
	cfg.Host = "127.0.0.1"
	cfg.Port = 1
	cfg.Username = "saas"
	cfg.Database = "bkenv_saas"
	cfg.ConnectRetries = 0
	cfg.ConnectRetryInterval = 0

	_, err := Open(context.Background(), cfg, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "127.0.0.1:1/bkenv_saas")
}
