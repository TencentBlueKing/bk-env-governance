// Package bkcc 提供蓝鲸配置平台（BK CMDB / CC）开放接口客户端。
//
// 经 pkg/extapi/gateway 调用，身份由网关客户端解析，与 pkg/extapi/cmdb
// （内部统一查询平台及配置写死用户名的 bkcmdb 客户端）相互独立。
package bkcc

import (
	"context"
	"strings"

	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/go-resty/resty/v2"
	"github.com/spf13/cast"

	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

const (
	// APIName 蓝鲸 APIGW 上的 CMDB 网关名，用于渲染 url_tmpl 的 apiName。
	APIName = "bk-cmdb"
	// pathSearchBusiness CMDB Open API，按当前用户权限搜索业务。
	pathSearchBusiness = "/api/v3/open/biz/search/0"
	// businessSearchLimit 固定单页条数，不对外暴露分页。
	// 若后续业务数超过 200，再补翻页。
	businessSearchLimit = 200
)

// Client 蓝鲸 CMDB 业务搜索客户端。网关根地址由装配方按 APIName 渲染。
type Client interface {
	SearchBusinesses(ctx context.Context, params SearchBusinessesParams) (*SearchBusinessesResult, error)
}

type client struct {
	gw *gateway.Client
}

// NewClient 创建蓝鲸 CMDB 客户端。gw 由装配方用共享 gateway.Config 构造。
func NewClient(gw *gateway.Client) Client {
	return &client{gw: gw}
}

func (c *client) SearchBusinesses(
	ctx context.Context,
	params SearchBusinessesParams,
) (*SearchBusinessesResult, error) {
	req, err := c.newRequest(ctx, gateway.RequireCredential, gateway.RequireUsername)
	if err != nil {
		return nil, err
	}

	// 产品约定：仅业务运维可创建空间。open/biz/search 已按凭证做基础过滤，
	// 这里再限定 bk_biz_maintainer，开发/测试/产品人员所属业务不会出现在下拉中。
	rules := []map[string]any{
		propertyRule("bk_biz_maintainer", "contains", c.gw.UserAuth(ctx).Username),
	}
	switch {
	case params.BkBizID > 0:
		rules = append(rules, propertyRule("bk_biz_id", "equal", params.BkBizID))
	case strings.TrimSpace(params.Keyword) != "":
		rules = append(rules, propertyRule("bk_biz_name", "contains", strings.TrimSpace(params.Keyword)))
	}

	body := map[string]any{
		"page": map[string]int32{
			"start": 0,
			"limit": businessSearchLimit,
		},
		"fields": []string{
			"bk_biz_id",
			"bk_biz_name",
			"bk_biz_maintainer",
			"bk_biz_productor",
			"bk_biz_developer",
			"bk_biz_tester",
			"bs2_name_id",
		},
		"biz_property_filter": propertyFilter(rules...),
	}

	result, err := gateway.ParseResponse(req.SetBody(body).Post(pathSearchBusiness))
	if err != nil {
		return nil, err
	}

	data := mapx.GetMap(result, "data")
	businesses := make([]Business, 0)
	for _, item := range mapx.GetList(data, "info") {
		v, ok := item.(map[string]any)
		if !ok {
			continue
		}
		businesses = append(businesses, Business{
			BkBizID:         cast.ToInt64(mapx.Get(v, "bk_biz_id", 0)),
			BkBizName:       cast.ToString(mapx.Get(v, "bk_biz_name", "")),
			BkBizMaintainer: cast.ToString(mapx.Get(v, "bk_biz_maintainer", "")),
			BkBizProductor:  cast.ToString(mapx.Get(v, "bk_biz_productor", "")),
			BkBizDeveloper:  cast.ToString(mapx.Get(v, "bk_biz_developer", "")),
			BkBizTester:     cast.ToString(mapx.Get(v, "bk_biz_tester", "")),
			Level2BizID:     cast.ToString(mapx.Get(v, "bs2_name_id", "")),
		})
	}
	return &SearchBusinessesResult{
		Count:      cast.ToInt64(mapx.Get(data, "count", 0)),
		Businesses: businesses,
	}, nil
}

func (c *client) newRequest(ctx context.Context, authRequires ...gateway.AuthRequirement) (*resty.Request, error) {
	return c.gw.Request(ctx, authRequires...)
}

func propertyFilter(rules ...map[string]any) map[string]any {
	return map[string]any{
		"condition": "AND",
		"rules":     rules,
	}
}

func propertyRule(field, operator string, value any) map[string]any {
	return map[string]any{"field": field, "operator": operator, "value": value}
}
