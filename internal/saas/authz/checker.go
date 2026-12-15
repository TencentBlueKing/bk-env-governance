// Package authz 抽象 SaaS 侧权限检查接口，现阶段经由 bkenv 空间/环境二级权限校验并配合短时进程内缓存，
// 预留后续平滑演进至蓝鲸权限中心（IAM）的扩展边界。
package authz

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Tencent/bk-env-governance/internal/saas/auth"
)

var (
	// ErrPermissionDenied 表示用户不具备目标资源的操作权限（对应 HTTP 403）。
	ErrPermissionDenied = errors.New("permission denied")
	// ErrConflict 表示业务状态或数据唯一性冲突（对应 HTTP 409）。
	ErrConflict = errors.New("resource conflict")
	// ErrBadRequest 表示请求参数不合法（对应 HTTP 400）。
	ErrBadRequest = errors.New("bad request")
)

// DeniedError 携带角色与拒绝原因的权限不足错误。
type DeniedError struct {
	Permission string
	Role       string
	Reason     string
}

// Error 返回权限不足错误描述。
func (e *DeniedError) Error() string {
	if strings.TrimSpace(e.Reason) != "" {
		return fmt.Sprintf("permission denied (%s): %s", e.Permission, e.Reason)
	}
	return fmt.Sprintf("permission denied: %s", e.Permission)
}

// Unwrap 允许 errors.Is(err, ErrPermissionDenied) 识别。
func (e *DeniedError) Unwrap() error {
	return ErrPermissionDenied
}

// HTTPStatus 将 authz 错误映射为明确的 HTTP 状态码，区分 403 权限不足与 400/409 业务冲突。
func HTTPStatus(err error) int {
	switch {
	case err == nil:
		return http.StatusOK
	case errors.Is(err, ErrPermissionDenied):
		return http.StatusForbidden
	case errors.Is(err, ErrBadRequest):
		return http.StatusBadRequest
	case errors.Is(err, ErrConflict):
		return http.StatusConflict
	default:
		return http.StatusBadGateway
	}
}

// CheckRequest 描述一次空间/环境/组件级权限校验请求。
type CheckRequest struct {
	SpaceID      string `json:"spaceId"`
	UserID       string `json:"userId"`
	Permission   string `json:"permission"`
	ResourceType string `json:"resourceType,omitempty"`
	ResourceID   string `json:"resourceId,omitempty"`
}

// CheckResult 描述权限校验结果。
type CheckResult struct {
	Allowed      bool   `json:"allowed"`
	Role         string `json:"role"`
	DeniedReason string `json:"deniedReason"`
}

// PermissionChecker 定义 SaaS 后端权限检查抽象接口（支持 bkenv 校验与未来 IAM 校验实现）。
type PermissionChecker interface {
	Check(ctx context.Context, req CheckRequest) (*CheckResult, error)
	Ensure(ctx context.Context, req CheckRequest) error
}

// JSONPoster 抽象向上游发送 JSON POST 请求的能力（生产实现为 internal/saas/client.Client）。
// 实现方须负责剥掉 bkenv 网关的 {"data": ...} 包装，并按凭证策略透传用户身份。
type JSONPoster interface {
	PostJSON(ctx context.Context, path string, reqBody any, respOut any) error
}

// BkenvChecker 通过调用 bkenv 平台成员服务接口执行空间/环境二级权限校验。
type BkenvChecker struct {
	poster JSONPoster
}

// NewBkenvChecker 创建基于 bkenv API 的权限检查器。
func NewBkenvChecker(poster JSONPoster) (*BkenvChecker, error) {
	if poster == nil {
		return nil, errors.New("json poster must not be nil")
	}
	return &BkenvChecker{poster: poster}, nil
}

// Check 调用 POST /api/v1/spaces/{spaceId}/permissions/check 校验用户权限。
func (c *BkenvChecker) Check(ctx context.Context, req CheckRequest) (*CheckResult, error) {
	if err := validateCheckRequest(&req, ctx); err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/api/v1/spaces/%s/permissions/check", url.PathEscape(req.SpaceID))
	var res CheckResult
	if err := c.poster.PostJSON(ctx, path, req, &res); err != nil {
		return nil, fmt.Errorf("check permission via bkenv: %w", err)
	}
	return &res, nil
}

// Ensure 校验权限，若未获允许则返回 *DeniedError（匹配 ErrPermissionDenied）。
func (c *BkenvChecker) Ensure(ctx context.Context, req CheckRequest) error {
	res, err := c.Check(ctx, req)
	if err != nil {
		return err
	}
	if !res.Allowed {
		return &DeniedError{
			Permission: req.Permission,
			Role:       res.Role,
			Reason:     res.DeniedReason,
		}
	}
	return nil
}

func validateCheckRequest(req *CheckRequest, ctx context.Context) error {
	req.SpaceID = strings.TrimSpace(req.SpaceID)
	req.UserID = strings.TrimSpace(req.UserID)
	req.Permission = strings.TrimSpace(req.Permission)
	if req.UserID == "" {
		if u, ok := auth.UserFromContext(ctx); ok {
			req.UserID = strings.TrimSpace(u.Username)
		}
	}
	if req.SpaceID == "" {
		return fmt.Errorf("%w: space_id is required", ErrBadRequest)
	}
	if req.UserID == "" {
		return fmt.Errorf("%w: user_id is required", ErrBadRequest)
	}
	if req.Permission == "" {
		return fmt.Errorf("%w: permission is required", ErrBadRequest)
	}
	return nil
}

type cacheEntry struct {
	result    CheckResult
	expiresAt time.Time
}

// CachedChecker 为任意 PermissionChecker 提供短 TTL 进程内缓存，降低高频权限校验延迟。
type CachedChecker struct {
	delegate PermissionChecker
	ttl      time.Duration
	now      func() time.Time

	mu      sync.RWMutex
	entries map[string]cacheEntry
}

// NewCachedChecker 创建带短时缓存的权限检查器；当 ttl <= 0 时不缓存并直接透传。
func NewCachedChecker(delegate PermissionChecker, ttl time.Duration) *CachedChecker {
	return &CachedChecker{
		delegate: delegate,
		ttl:      ttl,
		now:      time.Now,
		entries:  make(map[string]cacheEntry),
	}
}

// Check 优先命中短时缓存，未命中或过期时回源校验并写入缓存。
func (c *CachedChecker) Check(ctx context.Context, req CheckRequest) (*CheckResult, error) {
	if c.delegate == nil {
		return nil, errors.New("delegate permission checker must not be nil")
	}
	if err := validateCheckRequest(&req, ctx); err != nil {
		return nil, err
	}
	if c.ttl <= 0 {
		return c.delegate.Check(ctx, req)
	}

	key := cacheKey(req)
	now := c.now()

	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		cp := entry.result
		return &cp, nil
	}

	res, err := c.delegate.Check(ctx, req)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.entries[key] = cacheEntry{
		result:    *res,
		expiresAt: c.now().Add(c.ttl),
	}
	c.mu.Unlock()

	cp := *res
	return &cp, nil
}

// Ensure 校验权限并在拒绝时返回 *DeniedError。
func (c *CachedChecker) Ensure(ctx context.Context, req CheckRequest) error {
	res, err := c.Check(ctx, req)
	if err != nil {
		return err
	}
	if !res.Allowed {
		return &DeniedError{
			Permission: req.Permission,
			Role:       res.Role,
			Reason:     res.DeniedReason,
		}
	}
	return nil
}

// Invalidate 按空间与用户粒度主动清理缓存（如角色变更后即时生效）。
func (c *CachedChecker) Invalidate(spaceID, userID string) {
	prefix := strings.TrimSpace(spaceID) + "|" + strings.TrimSpace(userID) + "|"
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.entries {
		if strings.HasPrefix(k, prefix) {
			delete(c.entries, k)
		}
	}
}

// InvalidateAll 清空全部缓存条目。
func (c *CachedChecker) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.entries)
}

func cacheKey(req CheckRequest) string {
	return strings.Join([]string{
		req.SpaceID,
		req.UserID,
		req.Permission,
		req.ResourceType,
		req.ResourceID,
	}, "|")
}
