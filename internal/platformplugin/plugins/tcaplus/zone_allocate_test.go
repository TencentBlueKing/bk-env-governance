package tcaplus

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const allocComponentID = "cmp_j92dwn18"

func newAllocPlugin(t *testing.T, oms *fakeOMSClient) interface {
	Create(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
} {
	t.Helper()
	return New(
		WithSchemaResolver(&fakeResolver{manifest: validManifest()}),
		WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()),
		WithLogger(zaptest.NewLogger(t)),
	).(interface {
		Create(ctx context.Context, cfg map[string]interface{}) (interface{}, error)
	})
}

// allocCreateConfig 返回只声明 zone_range 的托管分区配置（仅建区，避免与建表逻辑耦合）。
func allocCreateConfig(minID, maxID int64, overrides map[string]interface{}) map[string]interface{} {
	cfg := map[string]interface{}{
		"component_id":  allocComponentID,
		"instance_type": "managed",
		"bk_biz_id":     639,
		"app_id":        200,
		"set_id":        100,
		"zone_range":    map[string]interface{}{"min": minID, "max": maxID},
		"create_tables": false,
	}
	for k, v := range overrides {
		cfg[k] = v
	}
	return cfg
}

func ownZoneTag() string {
	return managedZoneTag(allocComponentID, managedCreateToken(allocComponentID, 100))
}

func TestZoneAllocate_PicksLowestFreeIDInRange(t *testing.T) {
	// 测试场景：App 内 10001 已被其他组件占用，范围 [10001,10003]。
	// 预期结果：在 10002 建区，名称为 bkenv_<component_id>，zone_tag 只由 component_id + set_id 派生；
	// 输出 zone_id / zone_id_list 为 10002。
	oms := newFakeOMSClient()
	oms.ensureZone(10001, 300, "other_zone", "")

	res, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10003, nil))

	require.NoError(t, err)
	out := res.(*TcaplusOutput)
	require.Len(t, oms.createZoneRequests, 1)
	req := oms.createZoneRequests[0]
	assert.Equal(t, int64(10002), req.ZoneID)
	assert.Equal(t, "bkenv_cmp_j92dwn18", req.ZoneName)
	assert.Equal(t, ownZoneTag(), req.ZoneTag)
	assert.Equal(t, int64(100), req.SetID)
	assert.Equal(t, int64(10002), out.ZoneID)
	assert.Equal(t, []int64{10002}, out.ZoneIDList)
	assert.Equal(t, int64(200), out.AppID)
	require.Len(t, out.ZonesState, 1)
	assert.Equal(t, phaseReady, out.ZonesState[0].Phase, "仅建区时 Zone 直接就绪")
}

func TestZoneAllocate_WithEnvironmentName_DerivesReadableZoneName(t *testing.T) {
	// 测试场景：携带 environment_name 创建托管组件（含连字符与超长环境名两类情况）。
	// 预期结果：Zone 名称为 bkenv_<env_name>_<component_id>；超长时截断 env_name 段保证总长不超过 63 字节且保留末尾 component_id。
	t.Run("normal env name", func(t *testing.T) {
		oms := newFakeOMSClient()
		res, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10003, map[string]interface{}{
			"environment_name": "qa-daily-01",
		}))
		require.NoError(t, err)
		require.Len(t, oms.createZoneRequests, 1)
		assert.Equal(t, "bkenv_qa_daily_01_cmp_j92dwn18", oms.createZoneRequests[0].ZoneName)
		assert.Equal(t, "bkenv_qa_daily_01_cmp_j92dwn18", res.(*TcaplusOutput).ZonesState[0].ZoneName)
	})

	t.Run("long env name truncated within 63 bytes", func(t *testing.T) {
		oms := newFakeOMSClient()
		longEnv := "feature-very-long-environment-name-for-press-testing-20261106-extra"
		_, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10003, map[string]interface{}{
			"environment_name": longEnv,
		}))
		require.NoError(t, err)
		require.Len(t, oms.createZoneRequests, 1)
		got := oms.createZoneRequests[0].ZoneName
		assert.LessOrEqual(t, len(got), zoneNameMaxBytes)
		assert.True(t, isOwnManagedZoneName(got, allocComponentID))
	})
}

func TestZoneAllocate_ConcurrentOccupation_ShouldTryNextID(t *testing.T) {
	// 测试场景：列举时 10001 空闲，但建区前被其他组件抢占，OMS 返回 102。
	// 预期结果：重新列举后发现 10001 已被他人占用，改用 10002 建区成功。
	oms := newFakeOMSClient()
	oms.createZoneHook = func(req CreateZoneRequest) {
		if req.ZoneID == 10001 {
			oms.ensureZone(10001, 100, "bkenv_cmp_other", "bkenv-cmp_other-1")
		}
	}

	res, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10003, nil))

	require.NoError(t, err)
	assert.Equal(t, int64(10002), res.(*TcaplusOutput).ZoneID)
	require.Len(t, oms.createZoneRequests, 2)
	assert.Equal(t, []int64{10001, 10002},
		[]int64{oms.createZoneRequests[0].ZoneID, oms.createZoneRequests[1].ZoneID})
	assert.Equal(t, 2, oms.listAppZoneCalls)
}

func TestZoneAllocate_ConflictRetriesExhausted_ShouldReturnOMSError(t *testing.T) {
	// 测试场景：每次建区前目标 ID 都被他人抢占。
	// 预期结果：换 ID 5 次后停止，返回 OMS 原始错误。
	oms := newFakeOMSClient()
	oms.createZoneHook = func(req CreateZoneRequest) {
		oms.ensureZone(req.ZoneID, 300, "other_"+string(rune('a'+req.ZoneID-10001)), "")
	}

	_, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10099, nil))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "已存在")
	assert.Len(t, oms.createZoneRequests, zoneAllocateMaxConflicts)
}

func TestZoneAllocate_CrashRecovery_ShouldReuseOwnZone(t *testing.T) {
	// 测试场景：上一次 Create 已建出 bkenv_<component_id>（10005），但输出未落库。
	// 预期结果：按名称找到并核验 set_id / zone_tag 后沿用，不再建区。
	oms := newFakeOMSClient()
	oms.ensureZone(10005, 100, "bkenv_cmp_j92dwn18", ownZoneTag())

	res, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10999, nil))

	require.NoError(t, err)
	assert.Empty(t, oms.createZoneRequests)
	assert.Equal(t, int64(10005), res.(*TcaplusOutput).ZoneID)
}

func TestZoneAllocate_SameNameNotOwned_ShouldConflict(t *testing.T) {
	// 测试场景：App 内已有同名 Zone，但 zone_tag（或 set_id）与本组件不一致。
	// 预期结果：返回 ZONE_NAME_CONFLICT，不建区、不沿用。
	cases := map[string]*ZoneInfo{
		"tag":   {SetID: 100, ZoneID: 10005, ZoneName: "bkenv_cmp_j92dwn18", ZoneTag: "manual"},
		"setID": {SetID: 300, ZoneID: 10005, ZoneName: "bkenv_cmp_j92dwn18", ZoneTag: ownZoneTag()},
	}
	for name, zone := range cases {
		t.Run(name, func(t *testing.T) {
			oms := newFakeOMSClient()
			oms.ensureZone(zone.ZoneID, zone.SetID, zone.ZoneName, zone.ZoneTag)

			_, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10999, nil))

			require.Error(t, err)
			assert.Equal(t, types.ErrCodeResourceExists, types.GetErrorCode(err))
			assert.Contains(t, err.Error(), "ZONE_NAME_CONFLICT")
			assert.Empty(t, oms.createZoneRequests)
		})
	}
}

func TestZoneAllocate_RangeExhausted_ShouldFailWithoutCreate(t *testing.T) {
	oms := newFakeOMSClient()
	oms.ensureZone(10001, 300, "a", "")
	oms.ensureZone(10002, 300, "b", "")

	_, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10002, nil))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "ZONE_RANGE_EXHAUSTED")
	assert.Empty(t, oms.createZoneRequests)
}

func TestZoneAllocate_Other102_ShouldNotRetry(t *testing.T) {
	// 测试场景：建区返回 102（如存在未完结事务），重新列举后既无本组件 Zone、目标 ID 也未被占用。
	// 预期结果：原样返回 OMS 错误，只建区一次。
	oms := newFakeOMSClient()
	oms.createZoneErrs = []error{&OMSBusinessError{RawCode: 102, Message: "存在未完结的事务"}}

	_, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10999, nil))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "存在未完结的事务")
	assert.Len(t, oms.createZoneRequests, 1)
}

func TestZoneAllocate_102ThenOwnZoneAppears_ShouldReuse(t *testing.T) {
	// 测试场景：同一组件的并发重试先建出了 Zone，本次建区返回 102。
	// 预期结果：重新列举找到本组件名称的 Zone，核验后沿用。
	oms := newFakeOMSClient()
	oms.createZoneHook = func(req CreateZoneRequest) {
		oms.ensureZone(10003, 100, req.ZoneName, req.ZoneTag)
	}

	res, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10999, nil))

	require.NoError(t, err)
	assert.Equal(t, int64(10003), res.(*TcaplusOutput).ZoneID)
	assert.Len(t, oms.createZoneRequests, 1)
}

func TestZoneAllocate_ExistingOutput_ShouldReuseWithoutOMSCalls(t *testing.T) {
	// 测试场景：任务重试时输出 zones_state 已记录 Zone（含存量组件按旧 zone_ids 创建的 Zone）。
	// 预期结果：直接沿用，不列举、不建区；范围与 zone_ids 均不再校验。
	oms := newFakeOMSClient()
	cfg := allocCreateConfig(0, 0, map[string]interface{}{
		"zone_range": nil,
		"zone_ids":   []int64{9001},
		"output_values": map[string]interface{}{
			"set_id": 100, "app_id": 200, "zone_id_list": []int64{9001},
			"zones_state": []map[string]interface{}{
				{"zone_key": "world-m0", "zone_id": 9001, "source": "managed", "phase": phaseReady},
			},
		},
	})

	res, err := newAllocPlugin(t, oms).Create(context.Background(), cfg)

	require.NoError(t, err)
	assert.Equal(t, int64(9001), res.(*TcaplusOutput).ZoneID)
	assert.Zero(t, oms.listAppZoneCalls)
	assert.Empty(t, oms.createZoneRequests)
}

func TestZoneAllocate_InvalidInput_ShouldFailValidation(t *testing.T) {
	cases := map[string]map[string]interface{}{
		"min greater than max": {"zone_range": map[string]interface{}{"min": 10002, "max": 10001}},
		"below lower bound":    {"zone_range": map[string]interface{}{"min": 0, "max": 10}},
		"above upper bound":    {"zone_range": map[string]interface{}{"min": 1, "max": 100000}},
		"missing range":        {"zone_range": nil},
		"zone_ids not allowed": {"zone_ids": []int64{9001}},
	}
	for name, overrides := range cases {
		t.Run(name, func(t *testing.T) {
			oms := newFakeOMSClient()

			_, err := newAllocPlugin(t, oms).Create(context.Background(), allocCreateConfig(10001, 10999, overrides))

			require.Error(t, err)
			assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
			assert.Empty(t, oms.createZoneRequests)
		})
	}
}
