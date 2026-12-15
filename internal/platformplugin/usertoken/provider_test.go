package usertoken

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Tencent/bk-env-governance/api/proto/usertoken"
)

var t0 = time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)

type fakeClient struct {
	tokens      map[string]*pb.GetUserAccessTokenResponse
	err         error
	gets        int
	invalidated []string
}

func (f *fakeClient) GetUserAccessToken(
	_ context.Context, in *pb.GetUserAccessTokenRequest, _ ...grpc.CallOption,
) (*pb.GetUserAccessTokenResponse, error) {
	f.gets++
	if f.err != nil {
		return nil, f.err
	}
	rsp, ok := f.tokens[in.GetUsername()]
	if !ok {
		return nil, status.Error(codes.NotFound, "no token")
	}
	return rsp, nil
}

func (f *fakeClient) InvalidateUserAccessToken(
	_ context.Context, in *pb.InvalidateUserAccessTokenRequest, _ ...grpc.CallOption,
) (*emptypb.Empty, error) {
	f.invalidated = append(f.invalidated, in.GetUsername())
	delete(f.tokens, in.GetUsername())
	return &emptypb.Empty{}, nil
}

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func newProvider(f *fakeClient, c *clock) *GRPCProvider {
	return NewGRPCProvider(f, WithClock(c.Now))
}

func tokenRsp(value string, expires time.Time) *pb.GetUserAccessTokenResponse {
	return &pb.GetUserAccessTokenResponse{AccessToken: value, ExpiresAt: timestamppb.New(expires)}
}

func TestProvider_CachesSuccess(t *testing.T) {
	f := &fakeClient{tokens: map[string]*pb.GetUserAccessTokenResponse{
		"alice": tokenRsp("at-1", t0.Add(24*time.Hour)),
	}}
	c := &clock{now: t0}
	p := newProvider(f, c)

	tok, err := p.AccessToken(context.Background(), "alice")
	require.NoError(t, err)
	assert.Equal(t, "at-1", tok)

	c.now = t0.Add(4 * time.Minute)
	_, err = p.AccessToken(context.Background(), "alice")
	require.NoError(t, err)
	assert.Equal(t, 1, f.gets, "5 分钟内命中缓存")

	c.now = t0.Add(6 * time.Minute)
	_, err = p.AccessToken(context.Background(), "alice")
	require.NoError(t, err)
	assert.Equal(t, 2, f.gets)
}

func TestProvider_CacheNeverOutlivesExpiry(t *testing.T) {
	f := &fakeClient{tokens: map[string]*pb.GetUserAccessTokenResponse{
		"alice": tokenRsp("at-1", t0.Add(time.Minute)),
	}}
	c := &clock{now: t0}
	p := newProvider(f, c)
	_, err := p.AccessToken(context.Background(), "alice")
	require.NoError(t, err)

	c.now = t0.Add(2 * time.Minute)
	_, err = p.AccessToken(context.Background(), "alice")
	require.NoError(t, err)
	assert.Equal(t, 2, f.gets)
}

func TestProvider_NotFoundIsNotCached(t *testing.T) {
	f := &fakeClient{tokens: map[string]*pb.GetUserAccessTokenResponse{}}
	p := newProvider(f, &clock{now: t0})

	_, err := p.AccessToken(context.Background(), "alice")
	require.ErrorIs(t, err, ErrNoToken)

	f.tokens["alice"] = tokenRsp("at-1", t0.Add(time.Hour))
	tok, err := p.AccessToken(context.Background(), "alice")
	require.NoError(t, err, "登录后重试立即生效")
	assert.Equal(t, "at-1", tok)
}

func TestProvider_ErrorMapping(t *testing.T) {
	for name, tc := range map[string]struct {
		err         error
		unavailable bool
	}{
		"不可达":  {status.Error(codes.Unavailable, "down"), true},
		"超时":   {status.Error(codes.DeadlineExceeded, "slow"), true},
		"内部错误": {status.Error(codes.Internal, "boom"), true},
		"参数错误": {status.Error(codes.InvalidArgument, "username is required"), false},
		"go-micro 包装的参数错误": {status.Error(codes.Unknown,
			"rpc error: code = InvalidArgument desc = usertoken: username is required"), false},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProvider(&fakeClient{err: tc.err}, &clock{now: t0})
			_, err := p.AccessToken(context.Background(), "alice")
			require.Error(t, err)
			assert.Equal(t, tc.unavailable, isUnavailable(err))
			assert.NotErrorIs(t, err, ErrNoToken)
		})
	}
}

func TestProvider_InvalidateClearsCacheAndRemote(t *testing.T) {
	f := &fakeClient{tokens: map[string]*pb.GetUserAccessTokenResponse{
		"alice": tokenRsp("at-1", t0.Add(time.Hour)),
	}}
	p := newProvider(f, &clock{now: t0})
	_, err := p.AccessToken(context.Background(), "alice")
	require.NoError(t, err)

	require.NoError(t, p.Invalidate(context.Background(), "alice"))
	assert.Equal(t, []string{"alice"}, f.invalidated)
	_, err = p.AccessToken(context.Background(), "alice")
	require.ErrorIs(t, err, ErrNoToken)
}

func isUnavailable(err error) bool {
	return errors.Is(err, ErrUnavailable)
}

func TestProvider_GoMicroWrappedNotFoundIsNoToken(t *testing.T) {
	// go-micro gRPC 服务端把 NotFound 包成 Unknown，须解析出原码，否则「未登录」会被当成服务不可用
	p := newProvider(&fakeClient{err: status.Error(codes.Unknown,
		"rpc error: code = NotFound desc = usertoken: no valid access token")}, &clock{now: t0})
	_, err := p.AccessToken(context.Background(), "alice")
	require.ErrorIs(t, err, ErrNoToken)
}
