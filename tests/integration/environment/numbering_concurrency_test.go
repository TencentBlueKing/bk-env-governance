//go:build integration

package environment_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/tests/integration/internal/testmysql"
)

func intPtr(v int) *int { return &v }

func TestEnvironmentNumbering_MySQL_ConcurrentAllocation(t *testing.T) {
	ctx := context.Background()
	db := testmysql.Start(t).DB

	require.NoError(t, db.AutoMigrate(
		&model.Environment{},
		&model.SpaceEnvironmentNumbering{},
		&model.EnvironmentNumberRange{},
		&model.EnvironmentNumberBinding{},
		&model.EnvironmentNumberBindingHistory{},
	))

	envStore := environmentstore.NewMySQLEnvironmentStore(db)
	numStore := environmentstore.NewMySQLEnvironmentNumberingStore(db)

	// 准备两个空间，登记相同号段验证跨空间隔离
	for _, spaceID := range []string{"space-sgame", "space-xgame"} {
		_, err := numStore.UpsertSpaceConfig(ctx, environmentstore.UpdateSpaceNumberingParams{
			SpaceID:       spaceID,
			Enabled:       true,
			MaxCount:      32,
			ExternalScope: "integration-test",
			UpdatedBy:     "admin",
		})
		require.NoError(t, err)
		_, err = numStore.CreateRange(ctx, environmentstore.CreateNumberRangeParams{
			SpaceID:          spaceID,
			StartNumber:      10000,
			EndNumber:        10199,
			VerificationNote: "integration test range",
			Operator:         "admin",
		})
		require.NoError(t, err)
	}

	// 场景 1：同空间 20 个环境混合申请 1/4/8 个连续编号并发分配（共 10*1 + 5*4 + 5*8 = 70 个号）
	type envSpec struct {
		envID string
		count int
	}
	specs := make([]envSpec, 0, 20)
	for i := 0; i < 10; i++ {
		specs = append(specs, envSpec{envID: fmt.Sprintf("env-c1-%d", i), count: 1})
	}
	for i := 0; i < 5; i++ {
		specs = append(specs, envSpec{envID: fmt.Sprintf("env-c4-%d", i), count: 4})
	}
	for i := 0; i < 5; i++ {
		specs = append(specs, envSpec{envID: fmt.Sprintf("env-c8-%d", i), count: 8})
	}
	for _, sp := range specs {
		require.NoError(t, envStore.Create(ctx, &model.Environment{
			EnvironmentID:        sp.envID,
			SpaceID:              "space-sgame",
			Name:                 sp.envID,
			Status:               model.StatusUndeployed,
			RequestedNumberCount: intPtr(sp.count),
		}))
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	results := make(map[string]*model.EnvironmentNumberBinding, len(specs))
	errs := make([]error, 0)

	for _, sp := range specs {
		sp := sp
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := numStore.AllocateForEnvironment(ctx, "space-sgame", sp.envID, "worker")
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", sp.envID, err))
				return
			}
			results[sp.envID] = res.Binding
		}()
	}
	wg.Wait()

	require.Empty(t, errs)
	require.Len(t, results, len(specs))

	// 验证所有分配的编号落在 10000~10069 且严格不重叠
	usedNumbers := make(map[int64]string, 70)
	for _, sp := range specs {
		b := results[sp.envID]
		require.NotNil(t, b)
		assert.Equal(t, sp.count, b.Count)
		for _, num := range b.NumbersInt64() {
			if prev, dup := usedNumbers[num]; dup {
				t.Fatalf("number %d allocated to both %s and %s", num, prev, sp.envID)
			}
			usedNumbers[num] = sp.envID
		}
	}
	assert.Len(t, usedNumbers, 70)
	for n := int64(10000); n < 10070; n++ {
		assert.Contains(t, usedNumbers, n)
	}

	// 场景 2：同一环境 10 个协程并发重复发号，仅生成 1 条绑定、不重复扣号
	require.NoError(t, envStore.Create(ctx, &model.Environment{
		EnvironmentID:        "env-same-race",
		SpaceID:              "space-sgame",
		Name:                 "env-same-race",
		Status:               model.StatusUndeployed,
		RequestedNumberCount: intPtr(4),
	}))
	firstNumbers := make(chan int64, 10)
	raceErrs := make(chan error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := numStore.AllocateForEnvironment(ctx, "space-sgame", "env-same-race", "worker")
			if err != nil {
				raceErrs <- err
				return
			}
			firstNumbers <- res.Binding.FirstNumber
		}()
	}
	wg.Wait()
	close(firstNumbers)
	close(raceErrs)
	for err := range raceErrs {
		require.NoError(t, err)
	}
	for num := range firstNumbers {
		assert.Equal(t, int64(10070), num)
	}

	// 验证总活跃已分配数量为 74（70 + 4），剩余 126
	overview, err := numStore.GetSpaceOverview(ctx, "space-sgame")
	require.NoError(t, err)
	assert.Equal(t, int64(74), overview.Summary.AllocatedCount)
	assert.Equal(t, int64(126), overview.Summary.RemainingCount)

	// 场景 3：另一空间使用相同号段范围从 10000 独立分配
	require.NoError(t, envStore.Create(ctx, &model.Environment{
		EnvironmentID:        "env-xgame-1",
		SpaceID:              "space-xgame",
		Name:                 "env-xgame-1",
		Status:               model.StatusUndeployed,
		RequestedNumberCount: intPtr(4),
	}))
	xRes, err := numStore.AllocateForEnvironment(ctx, "space-xgame", "env-xgame-1", "worker")
	require.NoError(t, err)
	assert.Equal(t, int64(10000), xRes.Binding.FirstNumber)

	// 场景 4：碎片跳过 + 容量耗尽 + 追加号段后重试成功
	zeroCooldown := 0
	_, err = numStore.UpsertSpaceConfig(ctx, environmentstore.UpdateSpaceNumberingParams{
		SpaceID:         "space-frag",
		Enabled:         true,
		MaxCount:        32,
		CooldownSeconds: &zeroCooldown,
		UpdatedBy:       "admin",
	})
	require.NoError(t, err)
	_, err = numStore.CreateRange(ctx, environmentstore.CreateNumberRangeParams{
		SpaceID:     "space-frag",
		StartNumber: 20000,
		EndNumber:   20001, // 仅 2 个号
		Operator:    "admin",
	})
	require.NoError(t, err)
	require.NoError(t, envStore.Create(ctx, &model.Environment{
		EnvironmentID:        "env-frag-4",
		SpaceID:              "space-frag",
		Name:                 "env-frag-4",
		Status:               model.StatusUndeployed,
		RequestedNumberCount: intPtr(4),
	}))
	_, err = numStore.AllocateForEnvironment(ctx, "space-frag", "env-frag-4", "worker")
	require.True(t, errors.Is(err, environmentstore.ErrNumberingResourceExhausted))

	// 追加新号段后重试分配成功
	_, err = numStore.CreateRange(ctx, environmentstore.CreateNumberRangeParams{
		SpaceID:     "space-frag",
		StartNumber: 20100,
		EndNumber:   20109,
		Operator:    "admin",
	})
	require.NoError(t, err)
	fragRes, err := numStore.AllocateForEnvironment(ctx, "space-frag", "env-frag-4", "worker")
	require.NoError(t, err)
	assert.Equal(t, int64(20100), fragRes.Binding.FirstNumber)
	assert.Equal(t, []int32{20100, 20101, 20102, 20103}, fragRes.Binding.Numbers())

	// 场景 5：MySQL 并发混合「释放 + Best-Fit 再分配」无死锁、无重叠
	// 将 space-sgame 冷却设为 0，同时释放 5 个已有环境并并发分配 5 个新环境
	_, err = numStore.UpsertSpaceConfig(ctx, environmentstore.UpdateSpaceNumberingParams{
		SpaceID:         "space-sgame",
		Enabled:         true,
		MaxCount:        32,
		CooldownSeconds: &zeroCooldown,
		UpdatedBy:       "admin",
	})
	require.NoError(t, err)

	releaseTargets := []string{"env-c4-0", "env-c4-1", "env-c8-0", "env-c1-0", "env-c1-1"}
	newEnvIDs := []string{"env-reuse-0", "env-reuse-1", "env-reuse-2", "env-reuse-3", "env-reuse-4"}
	for _, id := range newEnvIDs {
		require.NoError(t, envStore.Create(ctx, &model.Environment{
			EnvironmentID:        id,
			SpaceID:              "space-sgame",
			Name:                 id,
			Status:               model.StatusUndeployed,
			RequestedNumberCount: intPtr(2),
		}))
	}

	var mixErrs []error
	for _, id := range releaseTargets {
		id := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, relErr := numStore.ReleaseForEnvironment(ctx, "space-sgame", id, "worker", "destroy_teardown"); relErr != nil {
				mu.Lock()
				mixErrs = append(mixErrs, relErr)
				mu.Unlock()
			}
		}()
	}
	for _, id := range newEnvIDs {
		id := id
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, allocErr := numStore.AllocateForEnvironment(ctx, "space-sgame", id, "worker"); allocErr != nil {
				mu.Lock()
				mixErrs = append(mixErrs, allocErr)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	require.Empty(t, mixErrs)

	// 验证最终空间内全部活跃绑定严格互不重叠，且历史归档正好包含 5 条释放记录
	var finalBindings []*model.EnvironmentNumberBinding
	require.NoError(t, db.Where("space_id = ?", "space-sgame").Order("first_number ASC").Find(&finalBindings).Error)
	finalUsed := make(map[int64]string)
	for _, b := range finalBindings {
		for _, num := range b.NumbersInt64() {
			if prev, dup := finalUsed[num]; dup {
				t.Fatalf("concurrent release+alloc produced duplicate number %d (%s vs %s)", num, prev, b.EnvironmentID)
			}
			finalUsed[num] = b.EnvironmentID
		}
	}
	var history []*model.EnvironmentNumberBindingHistory
	require.NoError(t, db.Where("space_id = ?", "space-sgame").Find(&history).Error)
	assert.Len(t, history, len(releaseTargets))
}
