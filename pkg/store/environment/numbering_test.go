package environment

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func setupNumberingTestStore(t *testing.T) (EnvironmentStore, EnvironmentNumberingStore) {
	t.Helper()
	envStore, numStore, _, _ := setupNumberingTestStoreWithClock(t, time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC))
	return envStore, numStore
}

func setupNumberingTestStoreWithClock(
	t *testing.T,
	initialTime time.Time,
) (EnvironmentStore, EnvironmentNumberingStore, *time.Time, *gorm.DB) {
	t.Helper()
	db := testutil.SetupTestDB(
		t,
		&model.Environment{},
		&model.SpaceEnvironmentNumbering{},
		&model.EnvironmentNumberRange{},
		&model.EnvironmentNumberBinding{},
		&model.EnvironmentNumberBindingHistory{},
	)
	now := initialTime
	numStore := &mysqlEnvironmentNumberingStore{
		db:    db,
		clock: func() time.Time { return now },
	}
	return NewMySQLEnvironmentStore(db), numStore, &now, db
}

func intPtr(v int) *int {
	return &v
}

func TestNumberingStore_SpaceConfigAndRanges(t *testing.T) {
	ctx := context.Background()
	_, store := setupNumberingTestStore(t)

	// 默认未配置时概览返回关闭状态、默认 max_count=32、默认冷却时间 600 秒
	overview, err := store.GetSpaceOverview(ctx, "space-sgame")
	require.NoError(t, err)
	assert.False(t, overview.Config.Enabled)
	assert.Equal(t, model.DefaultSpaceMaxNumberCount, overview.Config.MaxCount)
	assert.Equal(t, model.DefaultNumberingCooldownSeconds, overview.Config.CooldownSeconds)
	assert.Empty(t, overview.Ranges)
	assert.Equal(t, int64(0), overview.Summary.MaxContiguousAvailable)

	// 超出平台上限 32 被拒绝
	_, err = store.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
		SpaceID:   "space-sgame",
		Enabled:   true,
		MaxCount:  33,
		UpdatedBy: "admin",
	})
	require.ErrorIs(t, err, ErrNumberingInvalidArgument)

	// 非法冷却时间（负数或超过 7 天）被拒绝
	_, err = store.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
		SpaceID:         "space-sgame",
		Enabled:         true,
		MaxCount:        32,
		CooldownSeconds: intPtr(-1),
		UpdatedBy:       "admin",
	})
	require.ErrorIs(t, err, ErrNumberingInvalidArgument)
	_, err = store.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
		SpaceID:         "space-sgame",
		Enabled:         true,
		MaxCount:        32,
		CooldownSeconds: intPtr(model.MaxNumberingCooldownSeconds + 1),
		UpdatedBy:       "admin",
	})
	require.ErrorIs(t, err, ErrNumberingInvalidArgument)

	// 正常启用空间编号配置（未传 CooldownSeconds 保持默认 600 秒）
	cfg, err := store.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
		SpaceID:       "space-sgame",
		Enabled:       true,
		MaxCount:      32,
		ExternalScope: "Tcaplus App A / 北极星 sgame-test",
		UpdatedBy:     "admin",
	})
	require.NoError(t, err)
	assert.True(t, cfg.Enabled)
	assert.Equal(t, 32, cfg.MaxCount)
	assert.Equal(t, 600, cfg.CooldownSeconds)

	// 显式将冷却时间设为 0（立即可复用），随后不传该字段再次更新应保留 0
	cfg, err = store.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
		SpaceID:         "space-sgame",
		Enabled:         true,
		MaxCount:        32,
		CooldownSeconds: intPtr(0),
		UpdatedBy:       "admin",
	})
	require.NoError(t, err)
	assert.Equal(t, 0, cfg.CooldownSeconds)

	cfg, err = store.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
		SpaceID:   "space-sgame",
		Enabled:   true,
		MaxCount:  16,
		UpdatedBy: "admin",
	})
	require.NoError(t, err)
	assert.Equal(t, 16, cfg.MaxCount)
	assert.Equal(t, 0, cfg.CooldownSeconds)

	// 登记第一个号段
	r1, err := store.CreateRange(ctx, CreateNumberRangeParams{
		SpaceID:          "space-sgame",
		StartNumber:      10000,
		EndNumber:        10009,
		VerificationNote: "Avatar 已排除 10000~10009",
		Operator:         "admin",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(10), r1.TotalCount())

	overview, err = store.GetSpaceOverview(ctx, "space-sgame")
	require.NoError(t, err)
	require.Len(t, overview.Ranges, 1)
	assert.Equal(t, int64(10), overview.Ranges[0].RemainingCount)
	assert.Equal(t, int64(10), overview.Ranges[0].MaxContiguousAvailable)

	// 重叠号段被拒绝（边界相交 / 包含）
	_, err = store.CreateRange(ctx, CreateNumberRangeParams{
		SpaceID:     "space-sgame",
		StartNumber: 10009,
		EndNumber:   10020,
		Operator:    "admin",
	})
	require.ErrorIs(t, err, ErrNumberingRangeOverlap)

	// 暂停号段后，仍不允许与已暂停历史号段重叠
	_, err = store.SetRangeEnabled(ctx, "space-sgame", r1.RangeID, false, "admin")
	require.NoError(t, err)
	_, err = store.CreateRange(ctx, CreateNumberRangeParams{
		SpaceID:     "space-sgame",
		StartNumber: 10005,
		EndNumber:   10015,
		Operator:    "admin",
	})
	require.ErrorIs(t, err, ErrNumberingRangeOverlap)

	// 非法号段边界（含 0 与超过 2147483647）
	_, err = store.CreateRange(ctx, CreateNumberRangeParams{
		SpaceID:     "space-sgame",
		StartNumber: 0,
		EndNumber:   10,
	})
	require.ErrorIs(t, err, ErrNumberingInvalidArgument)
	_, err = store.CreateRange(ctx, CreateNumberRangeParams{
		SpaceID:     "space-sgame",
		StartNumber: 2147483640,
		EndNumber:   2147483648,
	})
	require.ErrorIs(t, err, ErrNumberingInvalidArgument)

	// 支持直到 2147483647 上限不溢出
	rMax, err := store.CreateRange(ctx, CreateNumberRangeParams{
		SpaceID:     "space-sgame",
		StartNumber: 2147483646,
		EndNumber:   2147483647,
		Operator:    "admin",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(2), rMax.TotalCount())
}

func TestNumberingStore_BestFitSelectionAndFragmentProtection(t *testing.T) {
	ctx := context.Background()
	envStore, numStore, _, _ := setupNumberingTestStoreWithClock(t, time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC))

	// 关闭冷却期以便专注验证 Best-Fit 区间选择行为
	_, err := numStore.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
		SpaceID:         "space-bf",
		Enabled:         true,
		MaxCount:        8,
		CooldownSeconds: intPtr(0),
		UpdatedBy:       "admin",
	})
	require.NoError(t, err)

	// 单个号段 [100, 119]（共 20 个号）
	_, err = numStore.CreateRange(ctx, CreateNumberRangeParams{
		SpaceID:     "space-bf",
		StartNumber: 100,
		EndNumber:   119,
		Operator:    "admin",
	})
	require.NoError(t, err)

	createEnv := func(envID string, count int) {
		require.NoError(t, envStore.Create(ctx, &model.Environment{
			EnvironmentID:        envID,
			SpaceID:              "space-bf",
			Name:                 envID,
			Status:               model.StatusUndeployed,
			RequestedNumberCount: intPtr(count),
		}))
	}

	// 依次分配制造以下占用格局：
	// env-a: [100..103] (4)
	// env-b: [104..104] (1)
	// env-c: [105..106] (2)
	// env-d: [107..107] (1)
	// 剩余尾部: [108..119] (12)
	createEnv("env-a", 4)
	resA, err := numStore.AllocateForEnvironment(ctx, "space-bf", "env-a", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(100), resA.Binding.FirstNumber)

	createEnv("env-b", 1)
	resB, err := numStore.AllocateForEnvironment(ctx, "space-bf", "env-b", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(104), resB.Binding.FirstNumber)

	createEnv("env-c", 2)
	resC, err := numStore.AllocateForEnvironment(ctx, "space-bf", "env-c", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(105), resC.Binding.FirstNumber)

	createEnv("env-d", 1)
	resD, err := numStore.AllocateForEnvironment(ctx, "space-bf", "env-d", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(107), resD.Binding.FirstNumber)

	// 释放 env-a([100..103], 长 4) 与 env-c([105..106], 长 2)
	// 当前空闲连续区间：
	//   - [100..103] 长度 4
	//   - [105..106] 长度 2
	//   - [108..119] 长度 12
	released, err := numStore.ReleaseForEnvironment(ctx, "space-bf", "env-a", "u1", "destroy_teardown")
	require.NoError(t, err)
	assert.True(t, released)
	released, err = numStore.ReleaseForEnvironment(ctx, "space-bf", "env-c", "u1", "destroy_teardown")
	require.NoError(t, err)
	assert.True(t, released)

	// 验证 Best-Fit：申请 2 个编号时，选择最窄的 [105..106]（长 2），保留 [100..103]（长 4）。
	createEnv("env-e", 2)
	resE, err := numStore.AllocateForEnvironment(ctx, "space-bf", "env-e", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(105), resE.Binding.FirstNumber)
	assert.Equal(t, []int32{105, 106}, resE.Binding.Numbers())

	// [100..103] 未被切碎，此时申请 4 个编号命中 [100..103]（长 4 < 尾部 12）。
	createEnv("env-f", 4)
	resF, err := numStore.AllocateForEnvironment(ctx, "space-bf", "env-f", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(100), resF.Binding.FirstNumber)
	assert.Equal(t, []int32{100, 101, 102, 103}, resF.Binding.Numbers())

	// 验证等宽取最小起始编号：释放两个长度为 1 的空闲连续区间 [104] 与 [107]。
	_, err = numStore.ReleaseForEnvironment(ctx, "space-bf", "env-b", "u1", "destroy_teardown")
	require.NoError(t, err)
	_, err = numStore.ReleaseForEnvironment(ctx, "space-bf", "env-d", "u1", "destroy_teardown")
	require.NoError(t, err)

	createEnv("env-g", 1)
	resG, err := numStore.AllocateForEnvironment(ctx, "space-bf", "env-g", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(104), resG.Binding.FirstNumber)

	// 关键验证 4（相邻释放自动合并）：释放 env-f([100..103]) 与 env-g([104])，应合并为 [100..104]（长 5）
	_, err = numStore.ReleaseForEnvironment(ctx, "space-bf", "env-f", "u1", "destroy_teardown")
	require.NoError(t, err)
	_, err = numStore.ReleaseForEnvironment(ctx, "space-bf", "env-g", "u1", "destroy_teardown")
	require.NoError(t, err)

	createEnv("env-h", 5)
	resH, err := numStore.AllocateForEnvironment(ctx, "space-bf", "env-h", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(100), resH.Binding.FirstNumber)
	assert.Equal(t, []int32{100, 101, 102, 103, 104}, resH.Binding.Numbers())
}

func TestNumberingStore_CooldownIsolationAndAutoExpiry(t *testing.T) {
	ctx := context.Background()
	baseTime := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	envStore, numStore, now, db := setupNumberingTestStoreWithClock(t, baseTime)

	// 配置 600 秒冷却期
	_, err := numStore.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
		SpaceID:         "space-cool",
		Enabled:         true,
		MaxCount:        8,
		CooldownSeconds: intPtr(600),
		UpdatedBy:       "admin",
	})
	require.NoError(t, err)

	// 号段 [200, 205] 共 6 个号
	_, err = numStore.CreateRange(ctx, CreateNumberRangeParams{
		SpaceID:     "space-cool",
		StartNumber: 200,
		EndNumber:   205,
		Operator:    "admin",
	})
	require.NoError(t, err)

	createEnv := func(envID string, count int) {
		require.NoError(t, envStore.Create(ctx, &model.Environment{
			EnvironmentID:        envID,
			SpaceID:              "space-cool",
			Name:                 envID,
			Status:               model.StatusUndeployed,
			RequestedNumberCount: intPtr(count),
		}))
	}

	// 分配 env-1 -> [200..203]（占 4 个），剩余 [204..205]（2 个）
	createEnv("env-1", 4)
	res1, err := numStore.AllocateForEnvironment(ctx, "space-cool", "env-1", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(200), res1.Binding.FirstNumber)

	// 12:00 销毁释放 env-1 -> 进入 600 秒冷却期（截止 12:10），归档到历史表
	released, err := numStore.ReleaseForEnvironment(ctx, "space-cool", "env-1", "u1", "destroy_teardown")
	require.NoError(t, err)
	assert.True(t, released)

	// 重复释放应幂等返回 false, nil
	releasedAgain, err := numStore.ReleaseForEnvironment(ctx, "space-cool", "env-1", "u1", "destroy_teardown")
	require.NoError(t, err)
	assert.False(t, releasedAgain)

	// 验证历史归档记录
	var history []*model.EnvironmentNumberBindingHistory
	require.NoError(t, db.Where("space_id = ?", "space-cool").Order("released_at DESC, id DESC").Find(&history).Error)
	require.Len(t, history, 1)
	assert.Equal(t, "env-1", history[0].EnvironmentID)
	assert.Equal(t, "destroy_teardown", history[0].ReleaseReason)
	require.NotNil(t, history[0].CooldownUntil)
	assert.Equal(t, baseTime.Add(600*time.Second), *history[0].CooldownUntil)

	// 12:05（仍在冷却期内）：统计显示 allocated=0, cooling=4, remaining=2, max_contiguous=2
	*now = baseTime.Add(5 * time.Minute)
	overview, err := numStore.GetSpaceOverview(ctx, "space-cool")
	require.NoError(t, err)
	assert.Equal(t, int64(0), overview.Summary.AllocatedCount)
	assert.Equal(t, int64(4), overview.Summary.CoolingCount)
	assert.Equal(t, int64(2), overview.Summary.RemainingCount)
	assert.Equal(t, int64(2), overview.Summary.MaxContiguousAvailable)

	// 冷却期内申请 4 个编号：冷却区间不可分配，当前最大可用连续长度为 2，请求被拒绝。
	createEnv("env-2", 4)
	_, err = numStore.AllocateForEnvironment(ctx, "space-cool", "env-2", "u2")
	require.ErrorIs(t, err, ErrNumberingResourceExhausted)
	assert.Contains(t, err.Error(), "当前申请数量为 4")
	assert.Contains(t, err.Error(), "当前空间最大可用连续长度为 2")

	// 冷却期内申请 2 个编号：分配到非冷却区间 [204..205]。
	createEnv("env-3", 2)
	res3, err := numStore.AllocateForEnvironment(ctx, "space-cool", "env-3", "u2")
	require.NoError(t, err)
	assert.Equal(t, int64(204), res3.Binding.FirstNumber)

	// 12:10 冷却期到期（cooldown_until <= now），[200..203] 自动恢复为可分配状态。
	*now = baseTime.Add(10 * time.Minute)
	overview, err = numStore.GetSpaceOverview(ctx, "space-cool")
	require.NoError(t, err)
	assert.Equal(t, int64(2), overview.Summary.AllocatedCount)
	assert.Equal(t, int64(0), overview.Summary.CoolingCount)
	assert.Equal(t, int64(4), overview.Summary.RemainingCount)
	assert.Equal(t, int64(4), overview.Summary.MaxContiguousAvailable)

	// 此时 env-2 申请 4 个编号，分配到已过冷却期的 [200..203]。
	res2, err := numStore.AllocateForEnvironment(ctx, "space-cool", "env-2", "u2")
	require.NoError(t, err)
	assert.Equal(t, int64(200), res2.Binding.FirstNumber)
	assert.Equal(t, []int32{200, 201, 202, 203}, res2.Binding.Numbers())
}

func TestNumberingStore_RangeBoundaryIsolationAndDisabledRange(t *testing.T) {
	ctx := context.Background()
	envStore, numStore := setupNumberingTestStore(t)

	_, err := numStore.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
		SpaceID:         "space-a",
		Enabled:         true,
		MaxCount:        8,
		CooldownSeconds: intPtr(0),
		UpdatedBy:       "admin",
	})
	require.NoError(t, err)

	// 两个紧邻但独立的号段：[10000, 10001]（长 2）与 [10002, 10003]（长 2）
	// 绝不能跨号段拼接出长度 4！
	r1, err := numStore.CreateRange(ctx, CreateNumberRangeParams{
		SpaceID:     "space-a",
		StartNumber: 10000,
		EndNumber:   10001,
		Operator:    "admin",
	})
	require.NoError(t, err)
	_, err = numStore.CreateRange(ctx, CreateNumberRangeParams{
		SpaceID:     "space-a",
		StartNumber: 10002,
		EndNumber:   10003,
		Operator:    "admin",
	})
	require.NoError(t, err)

	createEnv := func(envID string, count int) {
		require.NoError(t, envStore.Create(ctx, &model.Environment{
			EnvironmentID:        envID,
			SpaceID:              "space-a",
			Name:                 envID,
			Status:               model.StatusUndeployed,
			RequestedNumberCount: intPtr(count),
		}))
	}

	// 申请 4 个号 -> 必须报容量不足（最大连续为 2，不跨号段拼接）
	createEnv("env-4", 4)
	_, err = numStore.AllocateForEnvironment(ctx, "space-a", "env-4", "u1")
	require.ErrorIs(t, err, ErrNumberingResourceExhausted)

	// 暂停号段 1 后，申请 2 个号只能落在号段 2（10002~10003）
	_, err = numStore.SetRangeEnabled(ctx, "space-a", r1.RangeID, false, "admin")
	require.NoError(t, err)
	createEnv("env-2", 2)
	res2, err := numStore.AllocateForEnvironment(ctx, "space-a", "env-2", "u1")
	require.NoError(t, err)
	assert.Equal(t, int64(10002), res2.Binding.FirstNumber)

	// 重复分配同一环境 -> 幂等返回原绑定
	res2Again, err := numStore.AllocateForEnvironment(ctx, "space-a", "env-2", "u2")
	require.NoError(t, err)
	assert.True(t, res2Again.AlreadyBound)
	assert.Equal(t, int64(10002), res2Again.Binding.FirstNumber)

	// 关闭空间开关后：存量已绑定环境仍可复用原绑定，新环境被拒
	_, err = numStore.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
		SpaceID:   "space-a",
		Enabled:   false,
		MaxCount:  8,
		UpdatedBy: "admin",
	})
	require.NoError(t, err)
	res2AfterDisable, err := numStore.AllocateForEnvironment(ctx, "space-a", "env-2", "u1")
	require.NoError(t, err)
	assert.True(t, res2AfterDisable.AlreadyBound)

	createEnv("env-new", 1)
	_, err = numStore.AllocateForEnvironment(ctx, "space-a", "env-new", "u1")
	require.ErrorIs(t, err, ErrNumberingSpaceDisabled)
}

func TestNumberingStore_CrossSpaceIsolationAndMaxIntBoundary(t *testing.T) {
	ctx := context.Background()
	envStore, numStore := setupNumberingTestStore(t)

	for _, spaceID := range []string{"space-1", "space-2"} {
		_, err := numStore.UpsertSpaceConfig(ctx, UpdateSpaceNumberingParams{
			SpaceID:         spaceID,
			Enabled:         true,
			MaxCount:        32,
			CooldownSeconds: intPtr(0),
			UpdatedBy:       "admin",
		})
		require.NoError(t, err)
		_, err = numStore.CreateRange(ctx, CreateNumberRangeParams{
			SpaceID:     spaceID,
			StartNumber: model.MaxEnvironmentNumber - 1,
			EndNumber:   model.MaxEnvironmentNumber,
			Operator:    "admin",
		})
		require.NoError(t, err)
	}

	// 两个空间登记完全相同的边界号段 [2147483646, 2147483647]，各自独立分配、释放并复用且无溢出
	for _, tc := range []struct {
		spaceID string
		envID   string
		envID2  string
	}{
		{"space-1", "env-s1", "env-s1-reused"},
		{"space-2", "env-s2", "env-s2-reused"},
	} {
		require.NoError(t, envStore.Create(ctx, &model.Environment{
			EnvironmentID:        tc.envID,
			SpaceID:              tc.spaceID,
			Name:                 "boundary",
			Status:               model.StatusUndeployed,
			RequestedNumberCount: intPtr(2),
		}))
		res, err := numStore.AllocateForEnvironment(ctx, tc.spaceID, tc.envID, "tester")
		require.NoError(t, err)
		assert.Equal(t, model.MaxEnvironmentNumber-1, res.Binding.FirstNumber)
		assert.Equal(t, []int32{2147483646, 2147483647}, res.Binding.Numbers())

		overview, err := numStore.GetSpaceOverview(ctx, tc.spaceID)
		require.NoError(t, err)
		require.Len(t, overview.Ranges, 1)
		assert.Equal(t, int64(0), overview.Ranges[0].RemainingCount)
		assert.Equal(t, int64(0), overview.Ranges[0].MaxContiguousAvailable)
		assert.Equal(t, int64(2), overview.Summary.AllocatedCount)

		// 释放后（cooldown=0）再次分配到同一边界区间
		released, err := numStore.ReleaseForEnvironment(ctx, tc.spaceID, tc.envID, "tester", "destroy_teardown")
		require.NoError(t, err)
		assert.True(t, released)

		require.NoError(t, envStore.Create(ctx, &model.Environment{
			EnvironmentID:        tc.envID2,
			SpaceID:              tc.spaceID,
			Name:                 "boundary-2",
			Status:               model.StatusUndeployed,
			RequestedNumberCount: intPtr(2),
		}))
		res2, err := numStore.AllocateForEnvironment(ctx, tc.spaceID, tc.envID2, "tester")
		require.NoError(t, err)
		assert.Equal(t, model.MaxEnvironmentNumber-1, res2.Binding.FirstNumber)
	}
}
