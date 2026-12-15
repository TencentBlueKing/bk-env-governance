package space

import (
	"context"
	"errors"
	"fmt"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/space"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bkcc"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type stubBkccClient struct {
	result   *bkcc.SearchBusinessesResult
	err      error
	params   bkcc.SearchBusinessesParams
	userAuth auth.UserAuth
	called   bool
}

func (s *stubBkccClient) SearchBusinesses(
	ctx context.Context,
	params bkcc.SearchBusinessesParams,
) (*bkcc.SearchBusinessesResult, error) {
	s.called = true
	s.params = params
	s.userAuth = auth.UserAuthFromContext(ctx)
	if s.err != nil {
		return nil, s.err
	}
	return s.result, nil
}

func TestSearchBkccBusinesses(t *testing.T) {
	t.Parallel()

	biz := bkcc.Business{
		BkBizID:         2001,
		BkBizName:       "蓝鲸游戏",
		BkBizMaintainer: "alice",
		BkBizProductor:  "bob",
		BkBizDeveloper:  "carol",
		BkBizTester:     "dave",
	}

	t.Run("返回当前用户可见业务并透传关键字", func(t *testing.T) {
		t.Parallel()
		client := &stubBkccClient{result: &bkcc.SearchBusinessesResult{
			Count:      1,
			Businesses: []bkcc.Business{biz},
		}}
		svc := NewService(WithBkccClient(client))

		rsp, err := svc.SearchBkccBusinesses(
			testutil.MockContext("u1", "alice", "Alice"),
			&pb.SearchBkccBusinessesRequest{Keyword: "蓝鲸"},
		)
		require.NoError(t, err)
		require.Equal(t, "alice", client.userAuth.Username)
		require.Equal(t, "蓝鲸", client.params.Keyword)
		require.Equal(t, int32(1), rsp.GetCount())
		require.Len(t, rsp.GetBusinesses(), 1)
		got := rsp.Businesses[0]
		require.Equal(t, int64(2001), got.GetBkBizId())
		require.Equal(t, "蓝鲸游戏", got.GetBkBizName())
		require.Equal(t, "alice", got.GetBkBizMaintainer())
		require.Equal(t, "bob", got.GetBkBizProductor())
		require.Equal(t, "carol", got.GetBkBizDeveloper())
		require.Equal(t, "dave", got.GetBkBizTester())
		require.Empty(t, got.GetLevel2BizId())
	})

	t.Run("有二级业务 ID 时透传到响应", func(t *testing.T) {
		t.Parallel()
		withLevel2 := biz
		withLevel2.Level2BizID = "9001"
		client := &stubBkccClient{result: &bkcc.SearchBusinessesResult{
			Count:      1,
			Businesses: []bkcc.Business{withLevel2},
		}}
		svc := NewService(WithBkccClient(client))

		rsp, err := svc.SearchBkccBusinesses(
			testutil.DefaultMockContext(),
			&pb.SearchBkccBusinessesRequest{},
		)
		require.NoError(t, err)
		require.Equal(t, "9001", rsp.Businesses[0].GetLevel2BizId())
	})

	t.Run("按业务 ID 精确过滤", func(t *testing.T) {
		t.Parallel()
		client := &stubBkccClient{result: &bkcc.SearchBusinessesResult{
			Count:      1,
			Businesses: []bkcc.Business{biz},
		}}
		svc := NewService(WithBkccClient(client))

		_, err := svc.SearchBkccBusinesses(
			testutil.DefaultMockContext(),
			&pb.SearchBkccBusinessesRequest{BkBizId: 2001},
		)
		require.NoError(t, err)
		require.Equal(t, int64(2001), client.params.BkBizID)
	})

	t.Run("透传用户凭证以用户态访问 CC", func(t *testing.T) {
		t.Parallel()
		client := &stubBkccClient{result: &bkcc.SearchBusinessesResult{Businesses: []bkcc.Business{}}}
		svc := NewService(WithBkccClient(client))

		ctx := metadata.NewIncomingContext(context.Background(), metadata.New(map[string]string{
			"x-user-name":             "alice",
			"x-user-credential-type":  auth.CredTypeBkTicket,
			"x-user-credential-value": "ticket-value",
		}))
		_, err := svc.SearchBkccBusinesses(ctx, &pb.SearchBkccBusinessesRequest{})
		require.NoError(t, err)
		require.Equal(t, auth.CredTypeBkTicket, client.userAuth.Cred.Type)
		require.Equal(t, "ticket-value", client.userAuth.Cred.Value)
	})

	t.Run("Handler 转发", func(t *testing.T) {
		t.Parallel()
		client := &stubBkccClient{result: &bkcc.SearchBusinessesResult{
			Count:      1,
			Businesses: []bkcc.Business{biz},
		}}
		h := NewHandler(nil, WithHandlerBkccClient(client))
		var rsp pb.SearchBkccBusinessesResponse
		err := h.SearchBkccBusinesses(testutil.DefaultMockContext(), &pb.SearchBkccBusinessesRequest{}, &rsp)
		require.NoError(t, err)
		require.Len(t, rsp.GetBusinesses(), 1)
		require.Equal(t, int64(2001), rsp.Businesses[0].GetBkBizId())
	})

	t.Run("网关地址未配置映射为 Unavailable", func(t *testing.T) {
		t.Parallel()
		client := &stubBkccClient{err: gateway.ErrAPIURLRequired}
		svc := NewService(WithBkccClient(client))
		_, err := svc.SearchBkccBusinesses(testutil.DefaultMockContext(), &pb.SearchBkccBusinessesRequest{})
		require.Equal(t, codes.Unavailable, status.Code(err))
		require.Contains(t, err.Error(), "第三方服务未配置")
	})

	t.Run("缺少用户凭证映射为 Unauthenticated", func(t *testing.T) {
		t.Parallel()
		client := &stubBkccClient{err: gateway.ErrCredentialRequired}
		svc := NewService(WithBkccClient(client))
		_, err := svc.SearchBkccBusinesses(testutil.DefaultMockContext(), &pb.SearchBkccBusinessesRequest{})
		require.Equal(t, codes.Unauthenticated, status.Code(err))
		require.Contains(t, err.Error(), "missing user credential")
	})

	t.Run("缺少用户名映射为 Unauthenticated", func(t *testing.T) {
		t.Parallel()
		client := &stubBkccClient{err: gateway.ErrUsernameRequired}
		svc := NewService(WithBkccClient(client))
		_, err := svc.SearchBkccBusinesses(testutil.DefaultMockContext(), &pb.SearchBkccBusinessesRequest{})
		require.Equal(t, codes.Unauthenticated, status.Code(err))
		require.Contains(t, err.Error(), "missing user identity")
	})

	t.Run("CC 无权限映射为 PermissionDenied", func(t *testing.T) {
		t.Parallel()
		client := &stubBkccClient{err: fmt.Errorf("%w: HTTP 403", gateway.ErrPermissionDenied)}
		svc := NewService(WithBkccClient(client))
		_, err := svc.SearchBkccBusinesses(testutil.DefaultMockContext(), &pb.SearchBkccBusinessesRequest{})
		require.Equal(t, codes.PermissionDenied, status.Code(err))
	})

	t.Run("CC 身份失效映射为 Unauthenticated", func(t *testing.T) {
		t.Parallel()
		client := &stubBkccClient{err: fmt.Errorf("%w: HTTP 401", gateway.ErrUnauthenticated)}
		svc := NewService(WithBkccClient(client))
		_, err := svc.SearchBkccBusinesses(testutil.DefaultMockContext(), &pb.SearchBkccBusinessesRequest{})
		require.Equal(t, codes.Unauthenticated, status.Code(err))
	})

	t.Run("CC 调用失败", func(t *testing.T) {
		t.Parallel()
		client := &stubBkccClient{err: errors.New("upstream timeout")}
		svc := NewService(WithBkccClient(client))
		_, err := svc.SearchBkccBusinesses(testutil.DefaultMockContext(), &pb.SearchBkccBusinessesRequest{})
		require.Equal(t, codes.Internal, status.Code(err))
		require.Contains(t, err.Error(), "upstream timeout")
	})
}
