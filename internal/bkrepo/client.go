package bkrepo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"go.uber.org/zap"
)

// Node 描述对调用方暴露的 BKRepo 节点字段。
type Node struct {
	Name             string `json:"name"`
	Folder           bool   `json:"folder"`
	LastModifiedDate string `json:"lastModifiedDate,omitempty"`
	LastModifiedBy   string `json:"lastModifiedBy,omitempty"`
	Size             int64  `json:"size,omitempty"`
	SHA256           string `json:"sha256,omitempty"`
}

// ListNodesResponse 描述 BKRepo 分页列表响应。
type ListNodesResponse struct {
	Nodes      []Node `json:"nodes"`
	PageNumber int64  `json:"pageNumber"`
	PageSize   int64  `json:"pageSize"`
	Total      int64  `json:"total"`
}

// ListBranchesRequest 描述 branch 目录查询参数。
type ListBranchesRequest struct {
	BkBizID    int
	PageNumber int64
	PageSize   int64
	// Repository 非空时查询业务仓库，为空时使用启动配置。
	Repository *Repository
}

// ListVersionsRequest 描述 version 目录查询参数。
type ListVersionsRequest struct {
	BkBizID    int
	Branch     string
	PageNumber int64
	PageSize   int64
	// Repository 非空时查询业务仓库，为空时使用启动配置。
	Repository *Repository
}

// ListArtifactsRequest 描述 artifact 文件查询参数。
type ListArtifactsRequest struct {
	BkBizID    int
	Branch     string
	Version    string
	PageNumber int64
	PageSize   int64
	// Repository 非空时查询业务仓库，为空时使用启动配置。
	Repository *Repository
}

type bkRepoPageResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		Records      []Node `json:"records"`
		PageNumber   int64  `json:"pageNumber"`
		PageSize     int64  `json:"pageSize"`
		TotalRecords int64  `json:"totalRecords"`
	} `json:"data"`
}

// ListBranches 列出 /tcaplus/{bk_biz_id} 下的 branch 目录。
func (r *Resolver) ListBranches(ctx context.Context, req ListBranchesRequest) (*ListNodesResponse, error) {
	if req.BkBizID <= 0 {
		return nil, fmt.Errorf("%w: bk_biz_id must be positive", ErrInvalidPath)
	}
	prefix := "/" + path.Join(strings.Trim(r.cfg.TopPrefix, "/"), strconv.Itoa(req.BkBizID))
	return r.listNodes(ctx, req.Repository, prefix, req.PageNumber, req.PageSize, true, foldersOnly)
}

// ListVersions 列出 /tcaplus/{bk_biz_id}/{branch} 下的 version 目录。
func (r *Resolver) ListVersions(ctx context.Context, req ListVersionsRequest) (*ListNodesResponse, error) {
	if req.BkBizID <= 0 {
		return nil, fmt.Errorf("%w: bk_biz_id must be positive", ErrInvalidPath)
	}
	if err := r.validateSegment("branch", req.Branch); err != nil {
		return nil, err
	}
	prefix := "/" + path.Join(strings.Trim(r.cfg.TopPrefix, "/"), strconv.Itoa(req.BkBizID), req.Branch)
	return r.listNodes(ctx, req.Repository, prefix, req.PageNumber, req.PageSize, true, foldersOnly)
}

// ListArtifacts 列出 /tcaplus/{bk_biz_id}/{branch}/{version} 下的合法制品文件。
func (r *Resolver) ListArtifacts(ctx context.Context, req ListArtifactsRequest) (*ListNodesResponse, error) {
	if req.BkBizID <= 0 {
		return nil, fmt.Errorf("%w: bk_biz_id must be positive", ErrInvalidPath)
	}
	if err := r.validateSegment("branch", req.Branch); err != nil {
		return nil, err
	}
	if err := r.validateSegment("version", req.Version); err != nil {
		return nil, err
	}
	prefix := "/" + path.Join(strings.Trim(r.cfg.TopPrefix, "/"), strconv.Itoa(req.BkBizID), req.Branch, req.Version)
	return r.listNodes(ctx, req.Repository, prefix, req.PageNumber, req.PageSize, false, func(node Node) bool {
		return !node.Folder && hasAllowedExtension(node.Name, r.allowedExtensions)
	})
}

type nodeFilter func(Node) bool

func foldersOnly(node Node) bool {
	return node.Folder
}

func (r *Resolver) listNodes(
	ctx context.Context,
	repository *Repository,
	prefix string,
	pageNumber int64,
	pageSize int64,
	includeFolder bool,
	filter nodeFilter,
) (*ListNodesResponse, error) {
	target, err := r.target(repository)
	if err != nil {
		return nil, err
	}
	listURL, err := r.nodePageURL(target, prefix, pageNumber, pageSize, includeFolder)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create bkrepo list request: %w", err)
	}
	target.setBasicAuth(req)

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("list bkrepo nodes: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("list bkrepo nodes status %d: %s", resp.StatusCode, string(body))
	}
	var decoded bkRepoPageResponse
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		return nil, fmt.Errorf("decode bkrepo list response: %w", err)
	}
	if decoded.Code != 0 {
		return nil, fmt.Errorf("bkrepo list failed: code=%d message=%s", decoded.Code, decoded.Message)
	}

	nodes := make([]Node, 0, len(decoded.Data.Records))
	for _, node := range decoded.Data.Records {
		if filter(node) {
			nodes = append(nodes, node)
		}
	}
	r.logger.Info("bkrepo nodes listed",
		zap.String("prefix", prefix),
		zap.Bool("include_folder", includeFolder),
		zap.Int("node_count", len(nodes)),
	)
	return &ListNodesResponse{
		Nodes:      nodes,
		PageNumber: decoded.Data.PageNumber,
		PageSize:   decoded.Data.PageSize,
		Total:      decoded.Data.TotalRecords,
	}, nil
}

func (r *Resolver) nodePageURL(
	target repoTarget, prefix string, pageNumber int64, pageSize int64, includeFolder bool,
) (string, error) {
	base, err := r.apiURL(target, "repository/api/node/page", prefix)
	if err != nil {
		return "", err
	}
	query := base.Query()
	query.Set("includeFolder", strconv.FormatBool(includeFolder))
	query.Set("includeMetadata", "false")
	query.Set("deep", "false")
	query.Set("sort", "false")
	query.Set("pageNumber", strconv.FormatInt(pageNumber, 10))
	query.Set("pageSize", strconv.FormatInt(pageSize, 10))
	base.RawQuery = query.Encode()
	return base.String(), nil
}

func (r *Resolver) apiURL(target repoTarget, endpoint string, repoPath string) (*url.URL, error) {
	base, err := url.Parse(strings.TrimRight(r.cfg.APIURL, "/"))
	if err != nil {
		return nil, fmt.Errorf("parse bkrepo api url: %w", err)
	}
	base.Path = path.Join(base.Path, endpoint, target.project, target.repo, strings.TrimPrefix(repoPath, "/"))
	return base, nil
}
