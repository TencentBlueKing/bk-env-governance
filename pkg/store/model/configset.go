// Package model defines database models for the application.
package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"
)

// ConfigSet 配置集主表：空间内按名称唯一的一组具名文本文件，记录最新版本号（从 1 递增）。
// 删除配置集时硬删除主表与版本记录，避免同名重建冲突，因此不嵌入软删除字段。
type ConfigSet struct {
	ID uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	// ConfigSetID 业务 ID，全局唯一。
	ConfigSetID string `gorm:"column:configset_id;size:64;not null;uniqueIndex:uk_configset_id" json:"configset_id"`
	// SpaceID 所属空间业务 ID
	SpaceID string `gorm:"size:64;not null;uniqueIndex:uk_space_configset_name,priority:1" json:"space_id"`
	// Name kebab-case 名称，空间内唯一，即引用表达式中的配置集名
	Name        string `gorm:"size:128;not null;uniqueIndex:uk_space_configset_name,priority:2" json:"name"`
	DisplayName string `gorm:"size:256;not null;default:''" json:"display_name"`
	Description string `gorm:"type:text" json:"description,omitempty"`
	// FileCount 仅在列表查询时从当前文件快照计算。
	FileCount int `gorm:"->;-:migration" json:"-"`
	// LatestVersion 编辑修订号，元数据或文件变化时递增。
	LatestVersion int       `gorm:"not null;default:1" json:"latest_version"`
	CreatedBy     string    `gorm:"size:64;not null;default:''" json:"created_by"`
	UpdatedBy     string    `gorm:"size:64;not null;default:''" json:"updated_by"`
	CreatedAt     time.Time `gorm:"not null" json:"created_at"`
	UpdatedAt     time.Time `gorm:"not null" json:"updated_at"`
}

// TableName returns the table name for ConfigSet.
func (ConfigSet) TableName() string {
	return "configsets"
}

// ConfigSetFile 配置集中的一个具名文本文件；SHA256 为正文摘要（十六进制小写）。
type ConfigSetFile struct {
	Name        string `json:"name"`
	Content     string `json:"content"`
	SHA256      string `json:"sha256"`
	Description string `json:"description,omitempty"`
	Group       string `json:"group,omitempty"`
}

// ConfigSetFiles 以 JSON 数组存储在 MEDIUMTEXT 列中的文件列表。
type ConfigSetFiles []ConfigSetFile

// Value implements the driver.Valuer interface.
func (f ConfigSetFiles) Value() (driver.Value, error) {
	if f == nil {
		f = ConfigSetFiles{}
	}
	b, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Scan implements the sql.Scanner interface.
func (f *ConfigSetFiles) Scan(value interface{}) error {
	if value == nil {
		*f = nil
		return nil
	}
	switch v := value.(type) {
	case []byte:
		return json.Unmarshal(v, f)
	case string:
		return json.Unmarshal([]byte(v), f)
	default:
		return errors.New("invalid type for ConfigSetFiles")
	}
}

// Find 按文件名查找文件。
func (f ConfigSetFiles) Find(name string) (ConfigSetFile, bool) {
	for _, file := range f {
		if file.Name == name {
			return file, true
		}
	}
	return ConfigSetFile{}, false
}

// ConfigSetVersion 配置集版本：每次保存文件追加一条记录，写入后不再修改。
type ConfigSetVersion struct {
	ID          uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	ConfigSetID string `gorm:"column:configset_id;size:64;not null;uniqueIndex:uk_configset_version,priority:1" json:"configset_id"` //nolint:lll // gorm 列名与多索引标签不可拆行
	SpaceID     string `gorm:"size:64;not null;index:idx_configset_versions_space_id" json:"space_id"`
	Version     int    `gorm:"not null;uniqueIndex:uk_configset_version,priority:2" json:"version"`
	// Files JSON 数组：[{name, content, sha256, description}]
	Files      ConfigSetFiles `gorm:"type:mediumtext;not null" json:"files"`
	TotalBytes int            `gorm:"not null" json:"total_bytes"`
	// Memo 变更说明
	Memo      string    `gorm:"size:512;not null;default:''" json:"memo"`
	CreatedBy string    `gorm:"size:64;not null;default:''" json:"created_by"`
	CreatedAt time.Time `gorm:"not null" json:"created_at"`
}

// TableName returns the table name for ConfigSetVersion.
func (ConfigSetVersion) TableName() string {
	return "configset_versions"
}

// ConfigSetFileRef 组件生效配置使用的一个配置集文件版本，记录在 component_instances.configset_refs。
type ConfigSetFileRef struct {
	ConfigSet string `json:"configset"`
	Version   int    `json:"version"`
	File      string `json:"file"`
	SHA256    string `json:"sha256"`
}

// ConfigSetRefs 组件生效配置使用的配置集文件版本列表（JSON 列）。
type ConfigSetRefs []ConfigSetFileRef

// Value implements the driver.Valuer interface.
func (r ConfigSetRefs) Value() (driver.Value, error) {
	if len(r) == 0 {
		return nil, nil
	}
	return json.Marshal(r)
}

// Scan implements the sql.Scanner interface.
func (r *ConfigSetRefs) Scan(value interface{}) error {
	if value == nil {
		*r = nil
		return nil
	}
	switch v := value.(type) {
	case []byte:
		return json.Unmarshal(v, r)
	case string:
		return json.Unmarshal([]byte(v), r)
	default:
		return errors.New("invalid type for ConfigSetRefs")
	}
}

// VersionOf 返回记录中某配置集的版本号；未记录返回 0。
func (r ConfigSetRefs) VersionOf(configset string) int {
	for _, ref := range r {
		if ref.ConfigSet == configset {
			return ref.Version
		}
	}
	return 0
}

// Uses 判断记录中是否使用了某配置集。
func (r ConfigSetRefs) Uses(configset string) bool {
	return r.VersionOf(configset) > 0
}
