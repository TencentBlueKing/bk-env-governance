// Package bcs 提供 BCS 容器项目 OpenAPI 客户端。
package bcs

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/go-resty/resty/v2"

	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

const (
	// APIName 蓝鲸 APIGW 上的 BCS 网关名，用于渲染 url_tmpl 的 apiName。
	APIName                = "bcs-api-gateway"
	pathAuthorizedProjects = "/bcsproject/v1/authorized_projects"
	pathProject            = "/bcsproject/v1/projects/"
	pathSharedClusters     = "/clustermanager/v1/sharedclusters"
	headerBcsUsername      = "X-Bcs-Username"

	// BCS GetProject 在 HTTP 200 下用业务码区分结果。
	codeProjectNotFound   = 40404
	codeProjectViewDenied = 40403
)

// ErrProjectNotFound BCS 侧不存在该项目。
var ErrProjectNotFound = errors.New("bcs: project not found")

// ErrProjectViewDenied 项目在 BCS 侧存在，但当前用户无 project_view。
// 与 ErrProjectNotFound 相对：存在性检查应视为已占用；需要项目详情时再按无权限处理或重试。
var ErrProjectViewDenied = errors.New("bcs: project view denied")

// ErrCreateUnimplemented 当前 edition 不支持新建 BCS 项目。
var ErrCreateUnimplemented = errors.New("bcs: create project is not implemented in this edition")

// Client BCS 容器项目门面。查询与更新一律打 BCS；新建按 edition 走蓝盾或 Unimplemented。
type Client interface {
	ListAuthorizedProjects(ctx context.Context) ([]Project, error)
	GetProject(ctx context.Context, projectCode string) (*Project, error)
	CreateProject(ctx context.Context, req *CreateProjectRequest) error
	UpdateProject(ctx context.Context, req *UpdateProjectRequest) error
	ListSharedClusters(ctx context.Context) ([]SharedCluster, error)
}

// Option 配置 BCS 项目门面。
type Option func(*client)

type client struct {
	gw      *gateway.Client
	creator projectCreator
}

// NewClient 创建 BCS 项目门面。未指定 creator 时 CreateProject 返回 Unimplemented。
func NewClient(gw *gateway.Client, opts ...Option) Client {
	c := &client{gw: gw, creator: ceCreator{}}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

func (c *client) GetProject(ctx context.Context, projectCode string) (*Project, error) {
	req, err := c.newRequest(ctx, gateway.RequireUsername)
	if err != nil {
		return nil, err
	}
	result, err := gateway.ParseResponse(req.Get(pathProject + url.PathEscape(projectCode)))
	if err != nil {
		var apiErr *gateway.APIError
		if errors.As(err, &apiErr) {
			switch apiErr.Code {
			case codeProjectNotFound:
				return nil, fmt.Errorf("%w: %w", ErrProjectNotFound, err)
			case codeProjectViewDenied:
				return nil, fmt.Errorf("%w: %w", ErrProjectViewDenied, err)
			}
		}
		return nil, err
	}
	return parseProject(mapx.GetMap(result, "data")), nil
}

func (c *client) CreateProject(ctx context.Context, req *CreateProjectRequest) error {
	return c.creator.CreateProject(ctx, c.gw.UserAuth(ctx).Username, req)
}

func (c *client) UpdateProject(ctx context.Context, req *UpdateProjectRequest) error {
	httpReq, err := c.newRequest(ctx, gateway.RequireUsername)
	if err != nil {
		return err
	}
	_, err = gateway.ParseResponse(httpReq.SetBody(map[string]any{
		"projectID":  req.ProjectID,
		"businessID": req.BkBizID,
		"kind":       "k8s",
		"useBKRes":   true,
	}).Put(pathProject + url.PathEscape(req.ProjectID)))
	return err
}

func parseProject(v map[string]any) *Project {
	return &Project{
		ID:          mapx.GetStr(v, "projectID"),
		Code:        mapx.GetStr(v, "projectCode"),
		Name:        mapx.GetStr(v, "name"),
		Kind:        mapx.GetStr(v, "kind"),
		Description: mapx.GetStr(v, "description"),
		BkBizID:     mapx.GetStr(v, "businessID"),
		IsOffline:   mapx.GetBool(v, "isOffline"),
	}
}

func (c *client) ListAuthorizedProjects(ctx context.Context) ([]Project, error) {
	req, err := c.newRequest(ctx, gateway.RequireUsername)
	if err != nil {
		return nil, err
	}
	// 上游 authorized_projects 在 all=false 时仅支持 kind 过滤；限定 kind=k8s 可过滤非容器蓝盾项目以减小响应体积。
	result, err := gateway.ParseResponse(req.SetQueryParam("kind", "k8s").Get(pathAuthorizedProjects))
	if err != nil {
		return nil, err
	}

	projects := make([]Project, 0)
	for _, item := range mapx.GetList(result, "data.results") {
		v, ok := item.(map[string]any)
		if !ok {
			continue
		}
		projects = append(projects, *parseProject(v))
	}
	return projects, nil
}

func (c *client) ListSharedClusters(ctx context.Context) ([]SharedCluster, error) {
	req, err := c.newRequest(ctx)
	if err != nil {
		return nil, err
	}
	result, err := gateway.ParseResponse(req.Get(pathSharedClusters))
	if err != nil {
		return nil, err
	}

	raw, ok := result["data"].([]any)
	if !ok {
		return nil, errors.New("bcs: sharedclusters data is not a list")
	}

	clusters := make([]SharedCluster, 0, len(raw))
	for i, item := range raw {
		v, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("bcs: sharedclusters data[%d] is not an object", i)
		}
		clusters = append(clusters, SharedCluster{
			ID:       mapx.GetStr(v, "clusterID"),
			Name:     mapx.GetStr(v, "clusterName"),
			Region:   mapx.GetStr(v, "region"),
			Provider: mapx.GetStr(v, "provider"),
		})
	}
	return clusters, nil
}

func (c *client) newRequest(ctx context.Context, authRequires ...gateway.AuthRequirement) (*resty.Request, error) {
	req, err := c.gw.Request(ctx, authRequires...)
	if err != nil {
		return nil, err
	}
	req.SetHeader(headerBcsUsername, c.gw.UserAuth(ctx).Username)
	return req, nil
}
