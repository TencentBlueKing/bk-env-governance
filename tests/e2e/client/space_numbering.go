package client

import (
	"context"
	"fmt"
)

// GetNumbering 查询空间环境编号配置、号段列表及容量汇总。
func (c *SpaceClient) GetNumbering(ctx context.Context, spaceID string) (*Response, error) {
	return c.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/spaces/%s/numbering", spaceID), nil)
}

// UpdateNumbering 更新空间环境编号开关、单环境上限与外部系统范围说明。
func (c *SpaceClient) UpdateNumbering(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/spaces/%s/numbering", spaceID), payload)
}

// CreateNumberRange 在空间下追加专用环境号段。
func (c *SpaceClient) CreateNumberRange(
	ctx context.Context,
	spaceID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/spaces/%s/numbering/ranges", spaceID), payload)
}

// UpdateNumberRange 暂停或恢复空间下的指定号段。
func (c *SpaceClient) UpdateNumberRange(
	ctx context.Context,
	spaceID, rangeID string,
	payload map[string]interface{},
) (*Response, error) {
	return c.client.DoJSON(
		ctx,
		"PATCH",
		fmt.Sprintf("/api/v1/spaces/%s/numbering/ranges/%s", spaceID, rangeID),
		payload,
	)
}
