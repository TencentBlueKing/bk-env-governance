package model

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

const (
	// SpaceBcsProjectOriginCreated 创建空间时内建的 BCS 项目。每空间最多一条。
	SpaceBcsProjectOriginCreated = "created"
	// SpaceBcsProjectOriginExisting 建联时 BCS 项目已存在。
	SpaceBcsProjectOriginExisting = "existing"
)

// SpaceBcsProject 空间与 BCS 容器项目的关联。
// 解绑硬删除，不用软删，避免 uk_space_bcs_project 被已解绑行占住。
// ProjectName 是绑定成功时的展示快照，不会随 BCS 侧改名更新，可能过时。
//
// 本表只允许整行 Create / Delete：CreatedSpaceID 由 BeforeCreate 从结构体字段推导，
// 部分字段更新（Updates(map) / Update("origin", ...)）不会把该列带进 SET 子句，
// 会让 uk_space_bcs_created 的内建基数约束失真。改 origin 请删行后重建。
type SpaceBcsProject struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt time.Time `gorm:"autoUpdateTime" json:"updated_at"`
	AuditFields

	SpaceID     string `gorm:"size:64;not null;uniqueIndex:uk_space_bcs_project" json:"space_id"`
	ProjectCode string `gorm:"size:64;not null;uniqueIndex:uk_space_bcs_project" json:"project_code"`
	// ProjectID BCS 项目 ID（32 位）。IAM 授权拼 scope 时必须用它，不能用 project_code 替代。
	ProjectID   string `gorm:"size:64" json:"project_id"`
	ProjectName string `gorm:"size:256" json:"project_name"`

	// Origin 建联时 BCS 项目是否已存在：created=内建，existing=已有。
	Origin string `gorm:"size:16;not null" json:"origin"`
	// CreatedSpaceID 仅 origin=created 时等于 SpaceID，existing 时为 NULL。
	// 唯一索引保证每个空间最多一条内建记录（NULL 不参与唯一冲突）。
	CreatedSpaceID *string `gorm:"size:64;uniqueIndex:uk_space_bcs_created" json:"-"`
}

// TableName 返回空间 BCS 项目关联表名。
func (SpaceBcsProject) TableName() string {
	return "space_bcs_projects"
}

// BeforeCreate 写入 CreatedSpaceID，供 uk_space_bcs_created 在数据库层约束内建基数。
func (p *SpaceBcsProject) BeforeCreate(_ *gorm.DB) error {
	switch p.Origin {
	case SpaceBcsProjectOriginCreated:
		if p.SpaceID != "" {
			id := p.SpaceID
			p.CreatedSpaceID = &id
		}
		return nil
	case SpaceBcsProjectOriginExisting:
		p.CreatedSpaceID = nil
		return nil
	default:
		return fmt.Errorf("space_bcs_project: 非法 origin %q，只允许 created/existing", p.Origin)
	}
}
