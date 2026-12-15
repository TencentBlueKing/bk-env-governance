package space

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	environmentstore "github.com/Tencent/bk-env-governance/pkg/store/environment"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	spacestore "github.com/Tencent/bk-env-governance/pkg/store/space"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
)

func setupSpaceNumberingService(t *testing.T) (*Service, string) {
	t.Helper()
	db := testutil.SetupTestDB(
		t,
		&model.Space{},
		&model.Environment{},
		&model.SpaceEnvironmentNumbering{},
		&model.EnvironmentNumberRange{},
		&model.EnvironmentNumberBinding{},
		&model.EnvironmentNumberBindingHistory{},
	)
	spStore := spacestore.NewMySQLStore(db)
	numStore := environmentstore.NewMySQLEnvironmentNumberingStore(db)
	require.NoError(t, spStore.Create(context.Background(), &model.Space{
		SpaceID: "space-sgame",
		Name:    "sgame-test",
		Status:  model.StatusActive,
		Owner:   "sheenwang",
	}))
	svc := NewService(
		WithStore(spStore),
		WithEnvironmentNumberingStore(numStore),
		WithGlobalAdminChecker(auth.NewStaticGlobalAdminChecker([]string{"platform-admin"})),
	)
	return svc, "space-sgame"
}

func TestSpaceService_Numbering_PermissionsAndLifecycle(t *testing.T) {
	svc, spaceID := setupSpaceNumberingService(t)

	memberCtx := testutil.MockContext("normal-member", "normal-member", "Member")
	adminCtx := testutil.MockContext("platform-admin", "platform-admin", "Admin")

	// 1. 普通空间成员可只读查询，can_manage = false，默认关闭且 max_count = 32
	getResp, err := svc.GetSpaceNumbering(memberCtx, &pb.GetSpaceNumberingRequest{SpaceId: spaceID})
	require.NoError(t, err)
	assert.False(t, getResp.GetConfig().GetEnabled())
	assert.Equal(t, int32(32), getResp.GetConfig().GetMaxCount())
	assert.False(t, getResp.GetConfig().GetCanManage())
	assert.Empty(t, getResp.GetRanges())

	// 2. 普通成员（即使空间管理员）执行写操作被拒绝
	_, err = svc.UpdateSpaceNumbering(memberCtx, &pb.UpdateSpaceNumberingRequest{
		SpaceId: spaceID,
		Enabled: true,
	})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	_, err = svc.CreateSpaceNumberRange(memberCtx, &pb.CreateSpaceNumberRangeRequest{
		SpaceId:     spaceID,
		StartNumber: 10000,
		EndNumber:   10499,
	})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	// 3. 平台管理员开启空间开关（含自定义冷却时间）并登记号段
	cooldown := int32(300)
	updResp, err := svc.UpdateSpaceNumbering(adminCtx, &pb.UpdateSpaceNumberingRequest{
		SpaceId:         spaceID,
		Enabled:         true,
		MaxCount:        32,
		CooldownSeconds: &cooldown,
		ExternalScope:   "Tcaplus 测试 App A、北极星 sgame-test",
	})
	require.NoError(t, err)
	assert.True(t, updResp.GetConfig().GetEnabled())
	assert.True(t, updResp.GetConfig().GetCanManage())
	assert.Equal(t, int32(32), updResp.GetConfig().GetMaxCount())
	assert.Equal(t, int32(300), updResp.GetConfig().GetCooldownSeconds())

	addResp, err := svc.CreateSpaceNumberRange(adminCtx, &pb.CreateSpaceNumberRangeRequest{
		SpaceId:          spaceID,
		StartNumber:      10000,
		EndNumber:        10499,
		VerificationNote: "已确认 Avatar 排除 10000~10499",
	})
	require.NoError(t, err)
	require.NotNil(t, addResp.GetRange())
	rangeID := addResp.GetRange().GetRangeId()
	assert.Equal(t, int32(10000), addResp.GetRange().GetStartNumber())
	assert.Equal(t, int64(500), addResp.GetRange().GetMaxContiguousAvailable())
	assert.Equal(t, int64(0), addResp.GetRange().GetCoolingCount())
	assert.Equal(t, int64(500), addResp.GetSummary().GetRemainingCount())
	assert.Equal(t, int64(500), addResp.GetSummary().GetMaxContiguousAvailable())

	// 4. 重叠号段返回 AlreadyExists
	_, err = svc.CreateSpaceNumberRange(adminCtx, &pb.CreateSpaceNumberRangeRequest{
		SpaceId:     spaceID,
		StartNumber: 10400,
		EndNumber:   10600,
	})
	require.Equal(t, codes.AlreadyExists, status.Code(err))

	// 5. 暂停与恢复号段
	pauseResp, err := svc.UpdateSpaceNumberRange(adminCtx, &pb.UpdateSpaceNumberRangeRequest{
		SpaceId: spaceID,
		RangeId: rangeID,
		Enabled: false,
	})
	require.NoError(t, err)
	assert.False(t, pauseResp.GetRange().GetEnabled())
	assert.Equal(t, int64(0), pauseResp.GetSummary().GetRemainingCount())

	resumeResp, err := svc.UpdateSpaceNumberRange(adminCtx, &pb.UpdateSpaceNumberRangeRequest{
		SpaceId: spaceID,
		RangeId: rangeID,
		Enabled: true,
	})
	require.NoError(t, err)
	assert.True(t, resumeResp.GetRange().GetEnabled())
	assert.Equal(t, int64(500), resumeResp.GetSummary().GetRemainingCount())

	// 6. 普通成员再次查询可见最新配置和号段
	memberView, err := svc.GetSpaceNumbering(memberCtx, &pb.GetSpaceNumberingRequest{SpaceId: spaceID})
	require.NoError(t, err)
	assert.True(t, memberView.GetConfig().GetEnabled())
	assert.False(t, memberView.GetConfig().GetCanManage())
	assert.Len(t, memberView.GetRanges(), 1)
}
