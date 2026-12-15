package client

import (
	"context"
	"net/http"
	"net/url"
)

// SaaSClient 调用 SaaS 工作台 API。
type SaaSClient struct {
	client *Client
}

func avatarTemplatesPath(spaceID string) string {
	return "/saas-api/v1/spaces/" + url.PathEscape(spaceID) + "/workbench/templates"
}

// CreateAvatarTemplate 用蓝图创建一个标准环境模板。
func (s *SaaSClient) CreateAvatarTemplate(
	ctx context.Context,
	spaceID string,
	blueprint map[string]any,
) (*Response, error) {
	return s.client.DoJSON(ctx, http.MethodPost, avatarTemplatesPath(spaceID), blueprint)
}

// GetAvatarTemplate 读取标准模板及从它反解的蓝图。
func (s *SaaSClient) GetAvatarTemplate(ctx context.Context, spaceID, templateID string) (*Response, error) {
	return s.client.DoJSON(ctx, http.MethodGet, avatarTemplatesPath(spaceID)+"/"+url.PathEscape(templateID), nil)
}

// UpdateAvatarTemplate 从蓝图更新同一条标准模板。
func (s *SaaSClient) UpdateAvatarTemplate(
	ctx context.Context,
	spaceID, templateID string,
	blueprint map[string]any,
) (*Response, error) {
	return s.client.DoJSON(ctx, http.MethodPut, avatarTemplatesPath(spaceID)+"/"+url.PathEscape(templateID), blueprint)
}
