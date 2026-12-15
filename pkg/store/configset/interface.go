// Package configset 提供配置集（configsets / configset_versions）的存储接口与 MySQL 实现。
package configset

import (
	"context"
	"errors"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

var (
	// ErrVersionConflict 更新时期望版本号与当前最新版本号不一致。
	ErrVersionConflict = errors.New("configset version conflict")
	// ErrAlreadyExists 同空间内已存在同名配置集。
	ErrAlreadyExists = errors.New("configset already exists")
	// ErrNotFound 配置集不存在。
	ErrNotFound = errors.New("configset not found")
)

// ListOptions 列表分页参数。
type ListOptions struct {
	Page     int
	PageSize int
	// Keyword 按名称或展示名模糊匹配
	Keyword string
}

// Store 配置集存储。所有查询按空间 ID 过滤。
type Store interface {
	// Create 在一个事务内写入主表与第 1 版。同名已存在返回 ErrAlreadyExists。
	Create(ctx context.Context, configset *model.ConfigSet, version *model.ConfigSetVersion) error

	// Get 按空间与名称查询主表；不存在返回 nil, nil。
	Get(ctx context.Context, spaceID, name string) (*model.ConfigSet, error)

	// GetVersion 查询指定版本；version<=0 时取最新版本。不存在返回 nil, nil。
	GetVersion(ctx context.Context, spaceID, name string, version int) (*model.ConfigSet, *model.ConfigSetVersion, error)

	// List 分页列出空间内的配置集（不含正文）。
	List(ctx context.Context, spaceID string, opts *ListOptions) ([]*model.ConfigSet, int64, error)

	// UpdateMeta 只更新展示名与描述，校验期望版本号。
	UpdateMeta(ctx context.Context, configset *model.ConfigSet, expectedVersion int) error

	// AppendVersion 在一个事务内校验期望版本号、写入下一版本并更新主表版本号与元数据。
	// 成功后 configset.LatestVersion 与 version.Version 均为新版本号。
	AppendVersion(
		ctx context.Context, configset *model.ConfigSet, version *model.ConfigSetVersion, expectedVersion int,
	) error

	// Delete 硬删除配置集及其全部版本。
	Delete(ctx context.Context, spaceID, name string) error
}
