package bkrepo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"go.uber.org/zap"
)

// ErrNotFound 表示目标 BKRepo 文件不存在。
var ErrNotFound = errors.New("未找到指定文件")

// ErrFileTooLarge 表示目标 BKRepo 文件超出只读读取大小上限。
var ErrFileTooLarge = errors.New("文件内容超出大小限制")

// DefaultMaxReadFileBytes 为平台代理读取单个 BKRepo 文本/元数据文件的默认大小上限（4 MiB）。
const DefaultMaxReadFileBytes int64 = 4 << 20

// ReadOnlyClient 通过单次请求传入的空间级账号只读访问 BKRepo，无平台默认账号回退。
type ReadOnlyClient struct {
	r *Resolver
}

// NewReadOnlyClient 创建通用空间级只读 BKRepo 客户端，仅配置 BKRepo 服务地址与超时时间。
func NewReadOnlyClient(endpoint string, timeout time.Duration, logger *zap.Logger) (*ReadOnlyClient, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || timeout <= 0 {
		return nil, fmt.Errorf("无效的 BKRepo 地址或超时时间")
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &ReadOnlyClient{r: &Resolver{
		cfg:           Config{APIURL: endpoint},
		segmentRegexp: regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`),
		httpClient:    &http.Client{Timeout: timeout},
		logger:        logger,
	}}, nil
}

// ListNodes 分页列举空间仓库指定目录下的节点。
func (c *ReadOnlyClient) ListNodes(
	ctx context.Context, repo *Repository, dirPath string, folderOnly bool, page, size int64,
) (*ListNodesResponse, error) {
	if repo == nil || page < 1 || size < 1 || size > 1000 {
		return nil, fmt.Errorf("%w: 缺少仓库坐标或分页无效", ErrInvalidPath)
	}
	cleanPath, err := c.validatePath(dirPath, true)
	if err != nil {
		return nil, err
	}
	filter := func(Node) bool { return true }
	if folderOnly {
		filter = foldersOnly
	}
	return c.r.listNodes(ctx, repo, cleanPath, page, size, true, filter)
}

// ReadFile 读取空间仓库指定路径的受限大小文件内容。
func (c *ReadOnlyClient) ReadFile(
	ctx context.Context, repo *Repository, filePath string, maxBytes int64,
) ([]byte, error) {
	if repo == nil {
		return nil, fmt.Errorf("%w: 缺少仓库坐标", ErrInvalidPath)
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxReadFileBytes
	}
	cleanPath, err := c.validatePath(filePath, false)
	if err != nil {
		return nil, err
	}
	target, err := c.r.target(repo)
	if err != nil {
		return nil, err
	}
	endpoint, err := c.r.downloadURL(target, strings.TrimPrefix(cleanPath, "/"))
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	target.setBasicAuth(req)
	resp, err := c.r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("下载文件失败，BKRepo HTTP 状态 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxBytes {
		return nil, fmt.Errorf("%w: 最大允许 %d 字节", ErrFileTooLarge, maxBytes)
	}
	return body, nil
}

func (c *ReadOnlyClient) validatePath(raw string, allowRoot bool) (string, error) {
	if strings.ContainsAny(raw, "\\\x00") {
		return "", fmt.Errorf("%w: 路径包含非法字符", ErrInvalidPath)
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "/" {
		if allowRoot {
			return "/", nil
		}
		return "", fmt.Errorf("%w: 文件路径不能为空", ErrInvalidPath)
	}
	parts := strings.Split(strings.Trim(trimmed, "/"), "/")
	for _, seg := range parts {
		if seg == "" {
			return "", fmt.Errorf("%w: 路径包含空目录段", ErrInvalidPath)
		}
		if err := c.r.validateSegment("path", seg); err != nil {
			return "", err
		}
	}
	return "/" + path.Join(parts...), nil
}
