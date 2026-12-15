// Package spacebcsproject 提供空间与 BCS 容器项目关联（space_bcs_projects）的存储访问。
package spacebcsproject

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// Store 空间 BCS 项目关联的存储接口。
type Store interface {
	// ListBySpaceID 返回空间已关联的全部 BCS 项目，按关联时间升序。空间无关联时返回空切片。
	ListBySpaceID(ctx context.Context, spaceID string) ([]*model.SpaceBcsProject, error)

	// Get 按空间 + 项目标识返回关联，不存在时返回 nil。
	Get(ctx context.Context, spaceID, projectCode string) (*model.SpaceBcsProject, error)

	// GetCreatedBySpaceID 按空间返回内建 BCS 项目（origin=created，一对一），不存在时返回 nil。
	GetCreatedBySpaceID(ctx context.Context, spaceID string) (*model.SpaceBcsProject, error)

	// Create 写入一条空间 BCS 关联。调用方保证 origin / project_code 合法。
	Create(ctx context.Context, binding *model.SpaceBcsProject) error

	// DeleteBySpaceID 硬删除空间下的全部 BCS 关联（更换或解绑时使用）。
	DeleteBySpaceID(ctx context.Context, spaceID string) error
}
