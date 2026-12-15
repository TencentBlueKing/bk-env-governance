// Package usertoken 为平台插件提供发起人的 access_token：经 environment-server 内部 UserTokenService 获取，
// 成功结果短时缓存。令牌不入日志。
package usertoken

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"google.golang.org/grpc/codes"

	pb "github.com/Tencent/bk-env-governance/api/proto/usertoken"
	"github.com/Tencent/bk-env-governance/pkg/server"
)

const defaultCacheTTL = 5 * time.Minute

var (
	// ErrNoToken 平台没有该用户的有效令牌（用户尚未在网页登录，或令牌已失效）。
	ErrNoToken = errors.New("usertoken: user has no access token")
	// ErrUnavailable environment-server 不可达、超时或内部错误，可重试。
	ErrUnavailable = errors.New("usertoken: token service unavailable")
)

// Provider 按用户名取 access_token。
type Provider interface {
	AccessToken(ctx context.Context, username string) (string, error)
	// Invalidate 作废用户令牌（下游已拒绝该令牌时调用），同时清除本地缓存。
	Invalidate(ctx context.Context, username string) error
}

type cacheEntry struct {
	token string
	until time.Time
}

// GRPCProvider 经 environment-server UserTokenService 获取令牌。
type GRPCProvider struct {
	client pb.UserTokenServiceClient
	ttl    time.Duration
	now    func() time.Time

	mu    sync.Mutex
	cache map[string]cacheEntry
}

// Option 覆盖默认值。
type Option func(*GRPCProvider)

// WithClock 覆盖时钟。
func WithClock(now func() time.Time) Option {
	return func(p *GRPCProvider) { p.now = now }
}

// NewGRPCProvider 构造 Provider。
func NewGRPCProvider(client pb.UserTokenServiceClient, opts ...Option) *GRPCProvider {
	p := &GRPCProvider{client: client, ttl: defaultCacheTTL, now: time.Now, cache: map[string]cacheEntry{}}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

var _ Provider = (*GRPCProvider)(nil)

// AccessToken 先查缓存，未命中再请求 environment-server；只缓存成功结果。
func (p *GRPCProvider) AccessToken(ctx context.Context, username string) (string, error) {
	now := p.now()
	p.mu.Lock()
	entry, ok := p.cache[username]
	p.mu.Unlock()
	if ok && now.Before(entry.until) {
		return entry.token, nil
	}

	rsp, err := p.client.GetUserAccessToken(ctx, &pb.GetUserAccessTokenRequest{Username: username})
	if err != nil {
		return "", mapError(err)
	}
	until := now.Add(p.ttl)
	if exp := rsp.GetExpiresAt().AsTime(); rsp.GetExpiresAt() != nil && exp.Before(until) {
		until = exp
	}
	p.mu.Lock()
	p.cache[username] = cacheEntry{token: rsp.GetAccessToken(), until: until}
	p.mu.Unlock()
	return rsp.GetAccessToken(), nil
}

// Invalidate 作废远端令牌并清除本地缓存。先作废远端，避免并发取令牌把即将作废的令牌重新写回缓存。
func (p *GRPCProvider) Invalidate(ctx context.Context, username string) error {
	_, err := p.client.InvalidateUserAccessToken(ctx, &pb.InvalidateUserAccessTokenRequest{Username: username})
	p.mu.Lock()
	delete(p.cache, username)
	p.mu.Unlock()
	if err != nil {
		return mapError(err)
	}
	return nil
}

// mapError environment-server 为 go-micro 服务，status 会被包成 Unknown，用 server.GRPCCode 解析原码。
func mapError(err error) error {
	switch server.GRPCCode(err) {
	case codes.NotFound:
		return ErrNoToken
	case codes.PermissionDenied, codes.InvalidArgument, codes.Unauthenticated:
		return fmt.Errorf("usertoken: request rejected by environment-server: %w", err)
	default:
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
}
