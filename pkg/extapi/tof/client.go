// Package tof 提供企业组织架构 ESB 客户端。
package tof

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/TencentBlueKing/gopkg/mapx"
	"github.com/go-resty/resty/v2"
	"github.com/spf13/cast"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const (
	apiName = "tof"

	pathGetStaffInfo       = "/component/compapi/tof/get_staff_info/"
	pathGetDeptInfo        = "/component/compapi/tof/get_dept_info/"
	pathGetParentDeptInfos = "/component/compapi/tof/get_parent_dept_infos/"
)

// ErrUserIdentityRequired TOF 需要操作人用户名或用户凭证，不能只带应用态。
var ErrUserIdentityRequired = errors.New("tof: bk_username, bk_ticket or access_token is required")

// ErrParentDeptNotFound 指定类型的父部门不存在。
var ErrParentDeptNotFound = errors.New("tof: parent dept not found")

// Client TOF 组织架构客户端。未配置 Endpoint 时 NewClient 返回 nil。
type Client struct {
	appCode   string
	appSecret string
	resty     *resty.Client
}

// NewClient 创建 TOF 客户端。Endpoint 为空时返回 nil，调用方按未配置处理。
func NewClient(cfg Config, logger *zap.Logger) *Client {
	if cfg.Endpoint == "" {
		return nil
	}
	rc := resty.New().
		SetBaseURL(strings.TrimRight(cfg.Endpoint, "/")).
		SetTimeout(30*time.Second).
		SetHeader("Accept", "application/json").
		SetHeader("Content-Type", "application/json")
	httplog.WrapHTTPClient(rc.GetClient(), apiName, logger)
	return &Client{appCode: cfg.AppCode, appSecret: cfg.AppSecret, resty: rc}
}

// GetStaffInfo 按登录名查询员工部门信息。
func (c *Client) GetStaffInfo(ctx context.Context, username string) (*StaffInfo, error) {
	result, err := c.get(ctx, pathGetStaffInfo, map[string]string{"login_name": username})
	if err != nil {
		return nil, err
	}
	data := mapx.GetMap(result, "data")
	return &StaffInfo{
		DeptID:    mapx.GetStr(data, "DepartmentId"),
		DeptName:  mapx.GetStr(data, "DepartmentName"),
		GroupID:   mapx.GetStr(data, "GroupId"),
		GroupName: mapx.GetStr(data, "GroupName"),
	}, nil
}

// GetDeptInfo 按部门 ID 查询部门。
func (c *Client) GetDeptInfo(ctx context.Context, deptID string) (*DeptInfo, error) {
	result, err := c.get(ctx, pathGetDeptInfo, map[string]string{"dept_id": deptID})
	if err != nil {
		return nil, err
	}
	return parseDeptInfo(mapx.GetMap(result, "data")), nil
}

// GetParentDeptInfos 查询指定部门的父部门链。
func (c *Client) GetParentDeptInfos(ctx context.Context, deptID string) ([]DeptInfo, error) {
	result, err := c.get(ctx, pathGetParentDeptInfos, map[string]string{
		"dept_id": deptID,
		"level":   "6", // TOF 组织树向上查询的层数，覆盖 BG → 中心 → 部门
	})
	if err != nil {
		return nil, err
	}
	infos := make([]DeptInfo, 0)
	for _, item := range mapx.GetList(result, "data") {
		v, ok := item.(map[string]any)
		if !ok {
			continue
		}
		infos = append(infos, *parseDeptInfo(v))
	}
	return infos, nil
}

// GetUserOrganization 按用户名解析蓝盾创建项目所需的组织信息。
func (c *Client) GetUserOrganization(ctx context.Context, username string) (*Organization, error) {
	info, err := c.GetStaffInfo(ctx, username)
	if err != nil {
		return nil, err
	}
	// 无部门时视为无组织，下游创建项目会省略组织字段。
	if info.DeptID == "" {
		return nil, nil
	}
	bgInfo, err := c.parentDeptByType(ctx, info.DeptID, info.DeptName, ostBG)
	if err != nil {
		return nil, err
	}
	return &Organization{
		BgID:      bgInfo.ID,
		BgName:    bgInfo.Name,
		DeptID:    info.DeptID,
		DeptName:  info.DeptName,
		GroupID:   info.GroupID,
		GroupName: info.GroupName,
	}, nil
}

func (c *Client) parentDeptByType(
	ctx context.Context,
	deptID, deptName string,
	ost orgStructureType,
) (*DeptInfo, error) {
	if deptID == "" {
		return nil, ErrParentDeptNotFound
	}
	if deptID == "0" || deptID == "1" {
		// TOF 根节点：0/1 表示企业顶层，本身即 BG，不再向上查。
		return &DeptInfo{ID: deptID, Name: deptName}, nil
	}
	parents, err := c.GetParentDeptInfos(ctx, deptID)
	if err != nil {
		return nil, err
	}
	for i := range parents {
		if orgStructureType(cast.ToInt(parents[i].TypeID)) == ost {
			return &parents[i], nil
		}
	}
	cur, err := c.GetDeptInfo(ctx, deptID)
	if err != nil {
		return nil, err
	}
	if orgStructureType(cast.ToInt(cur.TypeID)) == ost {
		return cur, nil
	}
	return nil, ErrParentDeptNotFound
}

func (c *Client) get(ctx context.Context, path string, query map[string]string) (map[string]any, error) {
	authz, err := c.authorization(auth.UserAuthFromContext(ctx))
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(authz)
	if err != nil {
		return nil, err
	}
	resp, err := c.resty.R().
		SetContext(ctx).
		SetQueryParams(query).
		SetHeader("X-Bkapi-Authorization", string(payload)).
		Get(path)
	if err != nil {
		return nil, fmt.Errorf("tof request: %w", err)
	}
	if !resp.IsSuccess() {
		return nil, fmt.Errorf("tof: HTTP %d: %s", resp.StatusCode(), resp.String())
	}
	var result map[string]any
	if err := json.Unmarshal(resp.Body(), &result); err != nil {
		return nil, fmt.Errorf("tof: decode response: %w", err)
	}
	if code := cast.ToInt(result["code"]); code != 0 {
		return nil, fmt.Errorf("tof: code=%d message=%s", code, mapx.GetStr(result, "message"))
	}
	return result, nil
}

func (c *Client) authorization(userAuth auth.UserAuth) (map[string]string, error) {
	if userAuth.Username == "" && userAuth.Cred.IsEmpty() {
		return nil, ErrUserIdentityRequired
	}
	payload := map[string]string{
		"bk_app_code":   c.appCode,
		"bk_app_secret": c.appSecret,
	}
	if userAuth.Username != "" {
		payload["bk_username"] = userAuth.Username
	}
	if !userAuth.Cred.IsEmpty() {
		payload[userAuth.Cred.Type] = userAuth.Cred.Value
	}
	return payload, nil
}

func parseDeptInfo(v map[string]any) *DeptInfo {
	return &DeptInfo{
		TypeID: mapx.GetStr(v, "TypeId"),
		ID:     mapx.GetStr(v, "ID"),
		Name:   mapx.GetStr(v, "Name"),
	}
}
