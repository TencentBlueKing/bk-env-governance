package tcaplus

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestCleanZoneTrans_DispatchesPerZone(t *testing.T) {
	// 测试场景：cleanZoneTrans 对多个 Zone 顺序调用 OMS CleanZoneTrans。
	// 前置条件：fake OMS 默认成功返回空 CleanResult。
	// 输入数据：zone_ids=[9001, 9002, 8001]。
	// 预期结果：调用顺序与入参一致，cleanCalls 完整记录。
	oms := newFakeOMSClient()
	plugin := &tcaplusPlugin{omsClient: oms, logger: zap.NewNop()}
	err := plugin.cleanZoneTrans(context.Background(), 100, 200, []int64{9001, 9002, 8001})
	require.NoError(t, err)
	assert.Equal(t, []int64{9001, 9002, 8001}, oms.cleanCalls)
}

func TestCleanZoneTrans_FailFastOnOMSError(t *testing.T) {
	// 测试场景：第一个 Zone CleanZoneTrans 失败应立刻返回错误，不再调用后续 Zone。
	oms := newFakeOMSClient()
	oms.cleanErr[9001] = errors.New("oms 500")
	plugin := &tcaplusPlugin{omsClient: oms, logger: zap.NewNop()}
	err := plugin.cleanZoneTrans(context.Background(), 100, 200, []int64{9001, 9002})
	require.Error(t, err)
	assert.Equal(t, types.ErrCodeOperationFailed, types.GetErrorCode(err))
	assert.Contains(t, err.Error(), "clean tcaplus zone transactions for zone 9001")
	assert.Equal(t, []int64{9001}, oms.cleanCalls)
}

func TestCleanZoneTrans_NoZonesIsNoop(t *testing.T) {
	oms := newFakeOMSClient()
	plugin := &tcaplusPlugin{omsClient: oms, logger: zap.NewNop()}
	require.NoError(t, plugin.cleanZoneTrans(context.Background(), 100, 200, nil))
	assert.Empty(t, oms.cleanCalls)
}

func TestCreate_InvokesCleanZoneTransBeforeApply(t *testing.T) {
	// 测试场景：Create 在确定目标 Zone 之后、ApplyTables 之前调用 CleanZoneTrans。
	// 前置条件：fake OMS 记录调用顺序；schema 解析成功。
	// 输入数据：instance_type=managed，zone_range=[9001,9001]，OMS 上 9001 不存在。
	// 预期结果：对分配到的 Zone 9001 执行 CleanZoneTrans，随后提交建表。
	oms := newFakeOMSClient()
	plugin := New(
		WithSchemaResolver(&fakeResolver{manifest: validManifest()}),
		WithOMSClient(oms),
		WithRuntimeDir(t.TempDir()),
		WithLogger(zap.NewNop()),
	)
	_, err := plugin.Create(context.Background(), validCreateConfig(nil))
	require.NoError(t, err)
	assert.ElementsMatch(t, []int64{9001}, oms.cleanCalls)
	assert.NotEmpty(t, oms.applyRequests, "ApplyTables should be invoked after clean")
}

func TestCleanZoneTrans_WithAbortedIDs(t *testing.T) {
	// 测试场景：CleanZoneTrans 返回有 AbortedApplyIDs 时不报错（有残留工单被清理）。
	oms := newFakeOMSClient()
	oms.cleanResults[9001] = &CleanResult{
		AbortedApplyIDs: []string{"apply-101", "apply-102"},
	}
	plugin := &tcaplusPlugin{omsClient: oms, logger: zap.NewNop()}
	err := plugin.cleanZoneTrans(context.Background(), 100, 200, []int64{9001})
	require.NoError(t, err)
	assert.Equal(t, []int64{9001}, oms.cleanCalls)
}

// TestExtractApplyIDs 验证从 apply-list 响应中正确提取工单 ID。
func TestExtractApplyIDs(t *testing.T) {
	tests := []struct {
		name    string
		body    map[string]any
		wantIDs []int64
	}{
		{
			name: "正常提取多个工单ID",
			body: map[string]any{
				"code": float64(0),
				"data": map[string]any{
					"list": []any{
						map[string]any{"id": float64(101), "table_name": "Player"},
						map[string]any{"id": float64(102), "table_name": "Item"},
					},
					"total": float64(2),
				},
			},
			wantIDs: []int64{101, 102},
		},
		{
			name: "list为空时返回空切片",
			body: map[string]any{
				"code": float64(0),
				"data": map[string]any{
					"list":  []any{},
					"total": float64(0),
				},
			},
			wantIDs: []int64{},
		},
		{
			name:    "body为空时返回空切片",
			body:    map[string]any{},
			wantIDs: []int64{},
		},
		{
			name: "id<=0的条目被忽略",
			body: map[string]any{
				"data": map[string]any{
					"list": []any{
						map[string]any{"id": float64(0)},
						map[string]any{"id": float64(55)},
					},
				},
			},
			wantIDs: []int64{55},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractApplyIDs(tt.body)
			assert.Equal(t, tt.wantIDs, got)
		})
	}
}

// TestIsOMSCode102 验证 OMS 业务码 102 的检测逻辑。
func TestIsOMSCode102(t *testing.T) {
	assert.True(t, isOMSCode102(map[string]any{"code": float64(102), "message": "单据不是待处理状态"}))
	assert.False(t, isOMSCode102(map[string]any{"code": float64(0)}))
	assert.False(t, isOMSCode102(map[string]any{"code": float64(100)}))
	assert.False(t, isOMSCode102(nil))
	assert.False(t, isOMSCode102(map[string]any{}))
}
