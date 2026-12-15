package scene

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/internal/saas/model"
	"github.com/Tencent/bk-env-governance/internal/saas/store"
)

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	dsn := fmt.Sprintf("file:%s_%d?mode=memory&cache=shared", t.Name(), time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	st, err := store.NewWithDB(db)
	require.NoError(t, err)
	require.NoError(t, st.Migrate(context.Background()))
	t.Cleanup(func() {
		_ = st.Close()
	})
	return st
}

func TestBuiltinPacksAndMergeEffectiveConfig(t *testing.T) {
	packs := BuiltinPacks()
	require.Len(t, packs, 2)
	assert.Equal(t, PackIDGameSandbox, packs[0].PackID)
	assert.Equal(t, PackIDStandard, packs[1].PackID)

	gameSpec := ParsePackSpec(packs[0].SpecJSON)
	assert.True(t, gameSpec.SupportsAvatarView)
	assert.NotEmpty(t, gameSpec.Description)
	assert.Empty(t, gameSpec.VersionCatalog)
	assert.Empty(t, gameSpec.OpsScripts)
	require.NotNil(t, gameSpec.TcaplusTemplate)

	// 选中支持 Avatar 视图的场景包即自动生效，无需空间单独开关
	merged := MergeEffectiveConfig(gameSpec, SpaceSceneConfig{
		DestroyKeepZoneDefault: true,
		TcaplusTemplate:        &TcaplusTemplateConfig{AppID: 3001, SetID: 4001, Min: 100, Max: 199},
	})
	assert.True(t, merged.AvatarView)
	assert.True(t, merged.DestroyKeepZoneDefault)
	assert.Equal(t, int64(3001), merged.TcaplusTemplate.AppID)

	// 标准场景包不支持 Avatar 视图，即使空间历史配置中 avatarView=true 也不生效
	stdSpec := ParsePackSpec(packs[1].SpecJSON)
	assert.False(t, stdSpec.SupportsAvatarView)
	mergedStd := MergeEffectiveConfig(stdSpec, SpaceSceneConfig{AvatarView: true})
	assert.False(t, mergedStd.AvatarView)
}

func TestBuildReleaseStepsAndTranslateProcessAction(t *testing.T) {
	steps, err := BuildReleaseSteps("comp-game", "comp-tcaplus", ReleaseOptions{
		Versions:         map[string]int64{"comp-game": 3, "comp-tcaplus": 7},
		StopBeforeUpdate: true,
		Truncate:         true,
	})
	require.NoError(t, err)
	require.Len(t, steps, 4)
	assert.Equal(t, "stop", steps[0].Operation)
	assert.Equal(t, "comp-game", steps[0].ComponentID)
	require.NotNil(t, steps[1].Deploy)
	assert.Equal(t, "comp-tcaplus", steps[1].ComponentID)
	assert.Equal(t, "truncate", steps[2].Operation)
	require.NotNil(t, steps[3].Deploy)
	assert.EqualValues(t, 3, steps[3].Deploy.ExpectedSpecVersion)
	assert.EqualValues(t, 7, steps[1].Deploy.ExpectedSpecVersion)
	assert.Equal(t, "comp-game", steps[3].ComponentID)

	_, err = BuildReleaseSteps("", "", ReleaseOptions{})
	require.Error(t, err)
	// 同一构建发布完成后重复提交，即使请求包含清档，也不能单独再建清档任务。
	_, err = BuildReleaseSteps("game", "tc", ReleaseOptions{Truncate: true})
	require.ErrorContains(t, err, "没有待部署")

	spec, err := TranslateProcessAction("restart")
	require.NoError(t, err)
	assert.Equal(t, []string{"stop", "start"}, spec.ActionNames)

	spec, err = TranslateProcessAction("stop")
	require.NoError(t, err)
	assert.Equal(t, []string{"stop"}, spec.ActionNames)

	spec, err = TranslateProcessAction("start")
	require.NoError(t, err)
	assert.Equal(t, []string{"start"}, spec.ActionNames)

	spec, err = TranslateProcessAction("reload")
	require.NoError(t, err)
	assert.Equal(t, []string{"start"}, spec.ActionNames)

	assert.False(t, ParsePackSpec("").SupportsAvatarView)
	assert.False(t, ParseSpaceConfig("").AvatarView)

	_, err = TranslateProcessAction("unknown")
	require.Error(t, err)
}

func TestBuildScriptSteps(t *testing.T) {
	scriptParams := map[string]any{
		"configset":       "ops-scripts",
		"file":            "hotfix.sh",
		"args":            []any{"--fast"},
		"env":             map[string]any{"DRY_RUN": "0"},
		"timeout_seconds": 300,
		"target_ips":      []any{"10.0.0.1", "10.0.0.2"},
	}

	t.Run("不联动仅返回单步 run_script", func(t *testing.T) {
		steps, err := BuildScriptSteps("comp-game", scriptParams, "")
		require.NoError(t, err)
		require.Len(t, steps, 1)
		assert.Equal(t, "run_script", steps[0].Operation)
		assert.Equal(t, scriptParams, steps[0].ActionParams)
	})

	t.Run("reload 联动生成 run_script + start 且仅继承 target_ips", func(t *testing.T) {
		steps, err := BuildScriptSteps("comp-game", scriptParams, "reload")
		require.NoError(t, err)
		require.Len(t, steps, 2)
		assert.Equal(t, "run_script", steps[0].Operation)
		assert.Equal(t, "start", steps[1].Operation)
		assert.Equal(t, map[string]any{"target_ips": []string{"10.0.0.1", "10.0.0.2"}}, steps[1].ActionParams)
		assert.NotContains(t, steps[1].ActionParams, "configset")
		assert.NotContains(t, steps[1].ActionParams, "file")
		assert.NotContains(t, steps[1].ActionParams, "timeout_seconds")
	})

	t.Run("restart 联动生成 run_script + stop + start，无 target_ips 时进程参数为空", func(t *testing.T) {
		noTarget := map[string]any{"configset": "ops", "file": "patch.sh"}
		steps, err := BuildScriptSteps("comp-game", noTarget, "restart")
		require.NoError(t, err)
		require.Len(t, steps, 3)
		assert.Equal(t, []string{"run_script", "stop", "start"}, []string{steps[0].Operation, steps[1].Operation, steps[2].Operation})
		assert.Nil(t, steps[1].ActionParams)
		assert.Nil(t, steps[2].ActionParams)
	})

	t.Run("非法 postAction 与空组件 ID 返回错误", func(t *testing.T) {
		_, err := BuildScriptSteps("comp-game", scriptParams, "stop")
		require.ErrorContains(t, err, "unsupported postAction")
		_, err = BuildScriptSteps("", scriptParams, "reload")
		require.ErrorContains(t, err, "componentId")
	})
}

func TestRepositoriesCRUD(t *testing.T) {
	ctx := context.Background()
	for name, repo := range map[string]Repository{
		"memory": NewRepository(nil),
		"gorm":   NewRepository(openTestStore(t)),
	} {
		t.Run(name, func(t *testing.T) {
			packs, err := repo.ListScenePacks(ctx)
			require.NoError(t, err)
			require.GreaterOrEqual(t, len(packs), 2)

			pack, err := repo.GetScenePack(ctx, PackIDGameSandbox)
			require.NoError(t, err)
			require.NotNil(t, pack)

			cfgJSON, err := MarshalSpaceConfig(SpaceSceneConfig{AvatarView: true})
			require.NoError(t, err)
			require.NoError(t, repo.UpsertSpaceBinding(ctx, &model.SpaceSceneBinding{
				SpaceID:    "space-1",
				PackID:     PackIDGameSandbox,
				IsDefault:  true,
				ConfigJSON: cfgJSON,
				UpdatedBy:  "alice",
			}))

			gotBinding, err := repo.GetSpaceBinding(ctx, "space-1")
			require.NoError(t, err)
			require.NotNil(t, gotBinding)
			assert.Equal(t, PackIDGameSandbox, gotBinding.PackID)

			// 重复更新绑定与查询不存在的包/空间
			require.NoError(t, repo.UpsertSpaceBinding(ctx, &model.SpaceSceneBinding{
				SpaceID:    "space-1",
				PackID:     PackIDGameSandbox,
				IsDefault:  true,
				ConfigJSON: cfgJSON,
				UpdatedBy:  "bob",
			}))
			missingPack, err := repo.GetScenePack(ctx, "pack-not-exist")
			require.NoError(t, err)
			assert.Nil(t, missingPack)
			missingBinding, err := repo.GetSpaceBinding(ctx, "space-not-exist")
			require.NoError(t, err)
			assert.Nil(t, missingBinding)

			require.NoError(t, repo.UpsertEnvExtension(ctx, &model.EnvExtension{
				SpaceID:        "space-1",
				EnvID:          "env-1",
				CurrentVerLine: "release-6.5",
				LastTaskID:     "task-100",
				TagsJSON:       `["压测"]`,
				UpdatedBy:      "alice",
			}))
			// 重复更新扩展元数据
			require.NoError(t, repo.UpsertEnvExtension(ctx, &model.EnvExtension{
				SpaceID:        "space-1",
				EnvID:          "env-1",
				PackID:         PackIDGameSandbox,
				BizEnvKey:      "轻舟测试服A",
				CurrentVerLine: "release-6.6",
				LastTaskID:     "task-101",
				TagsJSON:       `["版本验证"]`,
				UpdatedBy:      "bob",
			}))
			exts, err := repo.ListEnvExtensions(ctx, "space-1")
			require.NoError(t, err)
			require.Len(t, exts, 1)
			assert.Equal(t, "release-6.6", exts[0].CurrentVerLine)

			require.NoError(t, repo.CreateZoneReservation(ctx, &model.TcaplusZoneReservation{
				ReservationID: "res-001",
				SpaceID:       "space-1",
				BizEnvKey:     "轻舟测试服",
				SourceEnvID:   "env-1",
				AppID:         2001,
				SetID:         3001,
				ZoneID:        2042,
				Status:        model.ReservationStatusReserved,
				ExpireAt:      time.Now().Add(24 * time.Hour),
				CreatedBy:     "alice",
			}))
			list, err := repo.ListZoneReservations(ctx, "space-1")
			require.NoError(t, err)
			require.Len(t, list, 1)
			assert.Equal(t, 2042, list[0].ZoneID)

			require.NoError(t, repo.ReleaseZoneReservation(ctx, "space-1", "res-001"))
			list, err = repo.ListZoneReservations(ctx, "space-1")
			require.NoError(t, err)
			assert.Empty(t, list)
		})
	}
}
