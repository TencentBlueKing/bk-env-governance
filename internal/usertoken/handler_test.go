package usertoken

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	pb "github.com/Tencent/bk-env-governance/api/proto/usertoken"
)

type fakeSource struct {
	tokens      map[string]AccessToken
	gets        int
	invalidated []string
}

func (f *fakeSource) Get(_ context.Context, username string) (AccessToken, error) {
	f.gets++
	tok, ok := f.tokens[username]
	if !ok {
		return AccessToken{}, ErrNotFound
	}
	return tok, nil
}

func (f *fakeSource) Invalidate(_ context.Context, username string) error {
	f.invalidated = append(f.invalidated, username)
	delete(f.tokens, username)
	return nil
}

func newSource() *fakeSource {
	return &fakeSource{tokens: map[string]AccessToken{"alice": {Value: "secret-at", ExpiresAt: t0}}}
}

func TestHandler_ReturnsToken(t *testing.T) {
	h := NewHandler(newSource(), true, nil)
	var rsp pb.GetUserAccessTokenResponse
	require.NoError(t, h.GetUserAccessToken(context.Background(), &pb.GetUserAccessTokenRequest{Username: "alice"}, &rsp))
	assert.Equal(t, "secret-at", rsp.GetAccessToken())
	assert.True(t, rsp.GetExpiresAt().AsTime().Equal(t0))
}

func TestHandler_NotFound(t *testing.T) {
	h := NewHandler(newSource(), true, nil)
	err := h.GetUserAccessToken(context.Background(), &pb.GetUserAccessTokenRequest{Username: "bob"},
		&pb.GetUserAccessTokenResponse{})
	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestHandler_InvalidateThenNotFound(t *testing.T) {
	src := newSource()
	h := NewHandler(src, true, nil)
	require.NoError(t, h.InvalidateUserAccessToken(context.Background(),
		&pb.InvalidateUserAccessTokenRequest{Username: "alice"}, &emptypb.Empty{}))
	assert.Equal(t, []string{"alice"}, src.invalidated)

	err := h.GetUserAccessToken(context.Background(), &pb.GetUserAccessTokenRequest{Username: "alice"},
		&pb.GetUserAccessTokenResponse{})
	assert.Equal(t, codes.NotFound, status.Code(err))
}

func TestHandler_RequiresUsername(t *testing.T) {
	h := NewHandler(newSource(), true, nil)
	err := h.GetUserAccessToken(context.Background(), &pb.GetUserAccessTokenRequest{Username: " "},
		&pb.GetUserAccessTokenResponse{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestHandler_DisabledReturnsNotFound(t *testing.T) {
	src := newSource()
	h := NewHandler(src, false, nil)
	err := h.GetUserAccessToken(context.Background(), &pb.GetUserAccessTokenRequest{Username: "alice"},
		&pb.GetUserAccessTokenResponse{})
	assert.Equal(t, codes.NotFound, status.Code(err))
	assert.Zero(t, src.gets)
}
