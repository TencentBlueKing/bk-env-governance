// Package plugin provides package functionality.
package plugin

import (
	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

const (
	// CategoryBase 基础环境类组件分类。
	CategoryBase = "base"
	// CategoryCompute 计算与应用类组件分类。
	CategoryCompute = "compute"
	// CategoryDatabase 数据库类组件分类。
	CategoryDatabase = "database"
	// CategoryStorage 存储类组件分类。
	CategoryStorage = "storage"
	// CategoryNetwork 网络与接入类组件分类。
	CategoryNetwork = "network"
	// CategoryMiddleware 中间件类组件分类。
	CategoryMiddleware = "middleware"
	// CategoryApplication 应用类组件分类。
	CategoryApplication = "application"
	// CategoryObservability 可观测类组件分类。
	CategoryObservability = "observability"
)

// ComponentTemplateMeta 按 ComponentType 共享的稳定元信息。
//
// 同一 ComponentType 的所有 Provider 插件共用此结构，仅 Provider / InstanceTypes
// 按 Provider 差异化填写。
type ComponentTemplateMeta struct {
	// Name 模版名称唯一标识（如 "cluster"、"mysql"），同 ComponentType 不同 Provider 保持相同
	Name string
	// DisplayName 前端展示名称
	DisplayName string
	// Description 模版描述
	Description string
	// Version 模版版本号，建议 semver（如 "v1.0.0"）
	Version string
	// Status 模板状态（可选）：published/deprecated；空值默认 published
	Status string
	// Category 分类，见下方常量
	Category string
	// ComponentType 组件类型常量（如 types.ComponentTypeMySQL）
	ComponentType types.ComponentType
	// Tags 标签列表，不同 Provider 可在 ProviderTemplateExt.ExtraTags 中追加
	Tags []string
	// Icon 图标 URL（可选）
	Icon string
	// Layer 模板层级（可选）：resource/component/application
	Layer string
	// SubResourceTypes 子资源类型声明（可选）
	SubResourceTypes []*SubResourceTypeDefinition
	// PolicyContracts 策略契约声明（可选）
	PolicyContracts []*PolicyContractDefinition
	// Application 应用定义（仅 layer=application，可选）
	Application *componentpb.ApplicationDefinition
}

// ProviderTemplateExt 按 Provider 变化的扩展信息。
//
// 与 ComponentTemplateMeta 合并后生成完整的 TemplateDefinition。
type ProviderTemplateExt struct {
	// Provider 组件提供者（如 types.ProviderSystem、types.ProviderDBM）
	Provider types.ProviderType
	// ExtraMetadata 在通用 Metadata（source/auto_register）之外追加的 k-v 对
	ExtraMetadata map[string]interface{}
	// ExtraTags 在 ComponentTemplateMeta.Tags 基础上追加的标签
	ExtraTags []string
	// OverrideIcon 若非空，覆盖 ComponentTemplateMeta.Icon
	OverrideIcon string
	// SubResourceTypes 若非空，覆盖 ComponentTemplateMeta.SubResourceTypes
	SubResourceTypes []*SubResourceTypeDefinition
	// PolicyContracts 若非空，覆盖 ComponentTemplateMeta.PolicyContracts
	PolicyContracts []*PolicyContractDefinition
}

// BuildTemplateDefinition 将 ComponentTemplateMeta、ProviderTemplateExt 以及 InstanceTypes
// 合并为完整的 TemplateDefinition。
//
// 规则：
//   - Name / DisplayName / Description / Version / Category / ComponentType
//     均来自 meta（Provider 侧不可覆盖，保证同 ComponentType 命名一致）。
//   - Provider 来自 ext.Provider。
//   - Tags = meta.Tags + ext.ExtraTags（去重）。
//   - Metadata 基础值为 {"source":"platform-plugin","auto_register":true}，
//     ext.ExtraMetadata 中的 k-v 追加覆盖其上。
//   - Icon 优先取 ext.OverrideIcon，否则取 meta.Icon。
//   - SubResourceTypes / PolicyContracts 优先取 ext，否则取 meta。
func BuildTemplateDefinition(
	meta ComponentTemplateMeta,
	ext ProviderTemplateExt,
	instanceTypes map[types.InstanceType]*InstanceTypeDefinition,
) *TemplateDefinition {
	subResourceTypes := meta.SubResourceTypes
	if len(ext.SubResourceTypes) > 0 {
		subResourceTypes = ext.SubResourceTypes
	}
	policyContracts := meta.PolicyContracts
	if len(ext.PolicyContracts) > 0 {
		policyContracts = ext.PolicyContracts
	}
	return &TemplateDefinition{
		Name:             meta.Name,
		DisplayName:      meta.DisplayName,
		Description:      meta.Description,
		Version:          meta.Version,
		Category:         meta.Category,
		Provider:         string(ext.Provider),
		ComponentType:    string(meta.ComponentType),
		Layer:            meta.Layer,
		Status:           meta.Status,
		Application:      meta.Application,
		Icon:             resolveIcon(meta.Icon, ext.OverrideIcon),
		Tags:             mergeTags(meta.Tags, ext.ExtraTags),
		Metadata:         mergeMetadata(ext.ExtraMetadata),
		InstanceTypes:    instanceTypes,
		SubResourceTypes: subResourceTypes,
		PolicyContracts:  policyContracts,
	}
}

// resolveIcon 返回有效图标 URL：ext 优先，否则取 meta 的。
func resolveIcon(metaIcon, extIcon string) string {
	if extIcon != "" {
		return extIcon
	}
	return metaIcon
}

// mergeTags 合并两组标签并去重，保持稳定顺序（meta 在前，ext 追加在后）。
func mergeTags(base, extra []string) []string {
	seen := make(map[string]struct{}, len(base)+len(extra))
	result := make([]string, 0, len(base)+len(extra))
	for _, t := range base {
		if _, ok := seen[t]; !ok {
			seen[t] = struct{}{}
			result = append(result, t)
		}
	}
	for _, t := range extra {
		if _, ok := seen[t]; !ok {
			seen[t] = struct{}{}
			result = append(result, t)
		}
	}
	return result
}

// mergeMetadata 生成最终 Metadata：先注入通用字段，再用 extra 覆盖/追加。
func mergeMetadata(extra map[string]interface{}) map[string]interface{} {
	m := map[string]interface{}{
		"source":        "platform-plugin",
		"auto_register": true,
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// -----------------------------------------------------------------------------
// 新增 "同 ComponentType 不同 Provider" 插件接入规范
// -----------------------------------------------------------------------------
//
// 步骤一：在已有插件包中导出 ComponentTemplateMeta（已完成）
//
//	例如 mysql 包已导出：
//	    var MySQLTemplateMeta = plugin.ComponentTemplateMeta{ ... }
//
// 步骤二：新建一个插件包（如 internal/platformplugin/plugins/mysql-dbm/）
//
//	// plugin.go
//	package mysqldbm
//
//	import (
//	    "github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
//	    "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/mysql"
//	    "github.com/Tencent/bk-env-governance/internal/platformplugin/types"
//	)
//
//	type dbmMySQLPlugin struct {
//	    *plugin.BasePlugin
//	    // ... DBM 特有字段
//	}
//
//	func New( /* DBM 特有依赖 */ ) plugin.Plugin {
//	    tmpl := plugin.BuildTemplateDefinition(
//	        mysql.MySQLTemplateMeta,                      // ← 复用 ComponentTemplateMeta
//	        plugin.ProviderTemplateExt{
//	            Provider: types.ProviderDBM,
//	            ExtraMetadata: map[string]interface{}{    // ← 可选：DBM 专有元数据
//	                "dbm_env": "prod",
//	            },
//	        },
//	        map[types.InstanceType]*plugin.InstanceTypeDefinition{   // ← DBM 自己的 InstanceTypes
//	            types.InstanceTypeManaged: { ... },
//	        },
//	    )
//	    return &dbmMySQLPlugin{
//	        BasePlugin: plugin.NewBasePlugin(types.ProviderDBM, types.ComponentTypeMySQL, tmpl),
//	    }
//	}
//
// 步骤三：在 platformplugin 初始化入口注册新插件
//
//	plugin.Register(mysqldbm.New(...))
//
// 注：Name 保持与 MySQLTemplateMeta.Name 相同（"mysql"），
//     注册表与 component-service 均以 provider+component_type 复合键区分，不会冲突。
