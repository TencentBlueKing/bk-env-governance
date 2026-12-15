// Package bkci 提供蓝盾（bkci / devops）项目创建客户端。
//
// 内部版容器项目由蓝盾创建后同步至 BCS。查询一律走 BCS，本包只覆盖用户态创建。
// 不接收 CC 业务字段；运营产品与组织由调用方按需填入。网关名 devops。
package bkci

import (
	"context"

	"github.com/go-resty/resty/v2"

	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

const (
	// APIName 蓝鲸 APIGW 上的蓝盾网关名，用于渲染 url_tmpl 的 apiName。
	APIName = "devops"

	pathCreateProject = "/v4/apigw-user/projects/project_create"

	projectTypeSupportProduct = 5
	// defaultProjectDescription 内建项目写入蓝盾的固定描述。调用方可覆盖。
	defaultProjectDescription = "由蓝鲸环境治理平台代建"
)

// Client 蓝盾项目创建客户端。网关根地址由装配方按 APIName 渲染。
type Client interface {
	CreateProject(ctx context.Context, req *CreateProjectRequest) error
}

type client struct {
	gw *gateway.Client
}

// NewClient 创建蓝盾项目客户端。gw 由装配方用共享 gateway.Config 构造。
func NewClient(gw *gateway.Client) Client {
	return &client{gw: gw}
}

func (c *client) CreateProject(ctx context.Context, req *CreateProjectRequest) error {
	httpReq, err := c.newUserRequest(ctx)
	if err != nil {
		return err
	}
	description := req.Description
	if description == "" {
		description = defaultProjectDescription
	}
	body := map[string]any{
		"projectName": req.ProjectName,
		"englishName": req.EnglishName,
		"projectType": projectTypeSupportProduct,
		"description": description,
	}
	if req.ProductID != "" && req.ProductName != "" {
		body["productId"] = req.ProductID
		body["productName"] = req.ProductName
	}
	if req.Organization != nil {
		body["bgId"] = req.Organization.BgID
		body["bgName"] = req.Organization.BgName
		body["deptId"] = req.Organization.DeptID
		body["deptName"] = req.Organization.DeptName
	}
	_, err = gateway.ParseResponse(httpReq.SetBody(body).Post(pathCreateProject))
	return err
}

func (c *client) newUserRequest(ctx context.Context) (*resty.Request, error) {
	return c.gw.Request(ctx, gateway.RequireUsername, gateway.RequireCredential)
}
