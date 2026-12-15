// Package iam 提供权限中心 management API 客户端。
package iam

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/gateway"
)

const (
	// APIName 蓝鲸 APIGW 上的 IAM 网关名，用于渲染 url_tmpl 的 apiName。
	APIName = "bk-iam"
	// ConflictCode 创建分级管理员时名称冲突。
	ConflictCode = 1902409
	// NeverExpireTimestamp 用户组成员永不过期。
	NeverExpireTimestamp = 4102444800
	// listPageSize 分级管理员 / 用户组撞名回查单页上限。超出则视为未找到，幂等回查失败。
	listPageSize = "15000"
	// memberPageSize 用户组成员列表单页上限。
	memberPageSize = "10000"

	pathGradeManagers = "/api/v1/open/management/grade_managers/"
	pathGroupPolicies = "/api/v1/open/management/groups/%d/policies/"
	pathUserGroups    = "/api/v2/open/management/systems/%s/grade_managers/%d/groups/"
	pathGroupMembers  = "/api/v2/open/management/systems/%s/groups/%d/members/"
	userMemberType    = "user"
)

// Client 权限中心 management API。一律应用态调用。
type Client interface {
	CreateGradeManager(ctx context.Context, req CreateGradeManagerRequest) (int, error)
	CreateUserGroups(ctx context.Context, gradeManagerID int, groups ...UserGroupParam) ([]UserGroup, error)
	GrantUserGroupPolicies(ctx context.Context, groupID int, scopes []AuthorizationScope) error
	AddUserGroupMembers(ctx context.Context, groupID int, members []string) error
	DeleteUserGroupMembers(ctx context.Context, groupID int, members []string) error
	ListUserGroupMembers(ctx context.Context, groupID int) ([]UserMember, error)
}

type client struct {
	gw       *gateway.Client
	systemID string
}

// NewClient 创建 IAM management 客户端。systemID 写入分级管理员与 v2 路径。
// 固定应用态鉴权，不把请求 ctx 里的用户名或凭证带给权限中心。
func NewClient(gw *gateway.Client, systemID string) Client {
	return &client{gw: gw.WithAuth(auth.UserAuth{}), systemID: systemID}
}

func (c *client) CreateGradeManager(ctx context.Context, req CreateGradeManagerRequest) (int, error) {
	httpReq, err := c.gw.Request(ctx)
	if err != nil {
		return 0, fmt.Errorf("iam: create grade manager: %w", err)
	}
	result, err := gateway.ParseResponse(httpReq.SetBody(createGradeManagerBody{
		System:              c.systemID,
		Name:                req.Name,
		Description:         req.Description,
		Members:             req.Members,
		AuthorizationScopes: req.AuthorizationScopes,
		SubjectScopes:       []subjectScope{{Type: "*", ID: "*"}},
	}).Post(pathGradeManagers))
	if isConflict(err) {
		return c.getGradeManagerByName(ctx, req.Name)
	}
	if err != nil {
		return 0, fmt.Errorf("iam: create grade manager: %w", err)
	}
	var data struct {
		ID int `json:"id"`
	}
	if err := decodeData(result, &data); err != nil {
		return 0, fmt.Errorf("iam: create grade manager: decode id: %w", err)
	}
	return data.ID, nil
}

func (c *client) getGradeManagerByName(ctx context.Context, name string) (int, error) {
	httpReq, err := c.gw.Request(ctx)
	if err != nil {
		return 0, fmt.Errorf("iam: list grade managers: %w", err)
	}
	result, err := gateway.ParseResponse(httpReq.SetQueryParams(map[string]string{
		"system":    c.systemID,
		"page":      "1",
		"page_size": listPageSize,
	}).Get(pathGradeManagers))
	if err != nil {
		return 0, fmt.Errorf("iam: list grade managers: %w", err)
	}
	var data struct {
		Results []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"results"`
	}
	if err := decodeData(result, &data); err != nil {
		return 0, fmt.Errorf("iam: list grade managers: decode: %w", err)
	}
	for _, item := range data.Results {
		if item.Name == name {
			return item.ID, nil
		}
	}
	return 0, fmt.Errorf("iam: grade manager %s not found", name)
}

func (c *client) CreateUserGroups(
	ctx context.Context,
	gradeManagerID int,
	groups ...UserGroupParam,
) ([]UserGroup, error) {
	path := fmt.Sprintf(pathUserGroups, c.systemID, gradeManagerID)
	httpReq, err := c.gw.Request(ctx)
	if err != nil {
		return nil, fmt.Errorf("iam: create user groups: %w", err)
	}
	result, err := gateway.ParseResponse(httpReq.SetBody(map[string]any{"groups": groups}).Post(path))
	if isConflict(err) {
		return c.getUserGroupsByName(ctx, gradeManagerID, groups)
	}
	if err != nil {
		return nil, fmt.Errorf("iam: create user groups: %w", err)
	}
	var ids []int
	if err := decodeData(result, &ids); err != nil {
		return nil, fmt.Errorf("iam: create user groups: decode: %w", err)
	}
	if len(ids) != len(groups) {
		return nil, fmt.Errorf("iam: create user groups: id count %d does not match group count %d", len(ids), len(groups))
	}
	out := make([]UserGroup, len(ids))
	for i, id := range ids {
		out[i] = UserGroup{
			ID:          id,
			Name:        groups[i].Name,
			Description: groups[i].Description,
			Readonly:    groups[i].Readonly,
		}
	}
	return out, nil
}

func (c *client) getUserGroupsByName(
	ctx context.Context,
	gradeManagerID int,
	groups []UserGroupParam,
) ([]UserGroup, error) {
	httpReq, err := c.gw.Request(ctx)
	if err != nil {
		return nil, fmt.Errorf("iam: list user groups: %w", err)
	}
	result, err := gateway.ParseResponse(httpReq.SetQueryParams(map[string]string{
		"page":      "1",
		"page_size": listPageSize,
	}).Get(fmt.Sprintf(pathUserGroups, c.systemID, gradeManagerID)))
	if err != nil {
		return nil, fmt.Errorf("iam: list user groups: %w", err)
	}
	var data struct {
		Results []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"results"`
	}
	if err := decodeData(result, &data); err != nil {
		return nil, fmt.Errorf("iam: list user groups: decode: %w", err)
	}
	byName := make(map[string]int, len(data.Results))
	for _, item := range data.Results {
		byName[item.Name] = item.ID
	}
	out := make([]UserGroup, len(groups))
	for i, g := range groups {
		id, ok := byName[g.Name]
		if !ok {
			return nil, fmt.Errorf("iam: user group %s not found", g.Name)
		}
		out[i] = UserGroup{
			ID:          id,
			Name:        g.Name,
			Description: g.Description,
			Readonly:    g.Readonly,
		}
	}
	return out, nil
}

func (c *client) GrantUserGroupPolicies(ctx context.Context, groupID int, scopes []AuthorizationScope) error {
	path := fmt.Sprintf(pathGroupPolicies, groupID)
	for _, scope := range scopes {
		httpReq, err := c.gw.Request(ctx)
		if err != nil {
			return fmt.Errorf("iam: grant user group policies: %w", err)
		}
		if _, err := gateway.ParseResponse(httpReq.SetBody(scope).Post(path)); err != nil {
			return fmt.Errorf("iam: grant user group policies: %w", err)
		}
	}
	return nil
}

func (c *client) AddUserGroupMembers(ctx context.Context, groupID int, members []string) error {
	bodyMembers := make([]UserMember, 0, len(members))
	for _, id := range members {
		bodyMembers = append(bodyMembers, UserMember{Type: userMemberType, ID: id})
	}
	httpReq, err := c.gw.Request(ctx)
	if err != nil {
		return fmt.Errorf("iam: add user group members: %w", err)
	}
	if _, err := gateway.ParseResponse(httpReq.SetBody(map[string]any{
		"members":    bodyMembers,
		"expired_at": NeverExpireTimestamp,
	}).Post(fmt.Sprintf(pathGroupMembers, c.systemID, groupID))); err != nil {
		return fmt.Errorf("iam: add user group members: %w", err)
	}
	return nil
}

func (c *client) DeleteUserGroupMembers(ctx context.Context, groupID int, members []string) error {
	httpReq, err := c.gw.Request(ctx)
	if err != nil {
		return fmt.Errorf("iam: delete user group members: %w", err)
	}
	path := fmt.Sprintf(pathGroupMembers, c.systemID, groupID)
	if _, err := gateway.ParseResponse(httpReq.SetQueryParams(map[string]string{
		"type": userMemberType,
		"ids":  strings.Join(members, ","),
	}).Delete(path)); err != nil {
		return fmt.Errorf("iam: delete user group members: %w", err)
	}
	return nil
}

func (c *client) ListUserGroupMembers(ctx context.Context, groupID int) ([]UserMember, error) {
	httpReq, err := c.gw.Request(ctx)
	if err != nil {
		return nil, fmt.Errorf("iam: list user group members: %w", err)
	}
	result, err := gateway.ParseResponse(httpReq.SetQueryParams(map[string]string{
		"page":      "1",
		"page_size": memberPageSize,
	}).Get(fmt.Sprintf(pathGroupMembers, c.systemID, groupID)))
	if err != nil {
		return nil, fmt.Errorf("iam: list user group members: %w", err)
	}
	var data struct {
		Results []UserMember `json:"results"`
	}
	if err := decodeData(result, &data); err != nil {
		return nil, fmt.Errorf("iam: list user group members: decode: %w", err)
	}
	return data.Results, nil
}

// isConflict 报告创建请求是否因重名冲突失败：分级管理员回业务码，用户组回 HTTP 409。
func isConflict(err error) bool {
	var httpErr *gateway.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode == http.StatusConflict
	}
	var apiErr *gateway.APIError
	return errors.As(err, &apiErr) && apiErr.Code == ConflictCode
}

func decodeData(result map[string]any, dest any) error {
	raw, err := json.Marshal(result["data"])
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dest)
}
