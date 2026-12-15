// Package scene 管理 SaaS 场景配置包、空间绑定配置与场景动作到 bkenv 有序步骤的翻译逻辑。
package scene

import (
	"encoding/json"

	"github.com/Tencent/bk-env-governance/internal/saas/model"
)

const (
	// PackIDGameSandbox 是内置的游戏沙箱场景配置包 ID。
	PackIDGameSandbox = "scene-game-sandbox"
	// PackIDStandard 是内置的标准环境治理配置包 ID。
	PackIDStandard = "scene-standard"

	// ViewModeAvatar 表示 Avatar 场景工作台视图。
	ViewModeAvatar = "avatar"
	// ViewModeDefault 表示平台默认标准治理视图。
	ViewModeDefault = "default"
)

// VersionEntry 描述游戏场景版本线与关联制品（镜像 + bkrepo 表结构包）。
type VersionEntry struct {
	VersionLine string `json:"versionLine"`
	Build       string `json:"build"`
	Image       string `json:"image"`
	SchemaPath  string `json:"schemaPath"`
	SchemaNote  string `json:"schemaNote,omitempty"`
}

// ScriptEntry 描述场景工作台预置运维脚本。
type ScriptEntry struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Cmd   string `json:"cmd"`
}

// TcaplusTemplateConfig 描述空间默认的 Tcaplus Zone 分配模板范围。
type TcaplusTemplateConfig struct {
	AppID int64 `json:"appId"`
	SetID int64 `json:"setId"`
	Min   int   `json:"min"`
	Max   int   `json:"max"`
}

// PackSpec 描述场景配置包的 spec_json 结构。
type PackSpec struct {
	Description        string                 `json:"description,omitempty"`
	SupportsAvatarView bool                   `json:"supportsAvatarView"`
	VersionCatalog     []VersionEntry         `json:"versionCatalog,omitempty"`
	OpsScripts         []ScriptEntry          `json:"opsScripts,omitempty"`
	TcaplusTemplate    *TcaplusTemplateConfig `json:"tcaplusTemplate,omitempty"`
}

// SpaceSceneConfig 描述空间绑定场景包时的 config_json 结构。
type SpaceSceneConfig struct {
	BKRepo                 *RepositoryBinding     `json:"bkrepo,omitempty"`
	ImagePullCredentialID  string                 `json:"imagePullCredentialId,omitempty"`
	AvatarView             bool                   `json:"avatarView"`
	DestroyKeepZoneDefault bool                   `json:"destroyKeepZoneDefault"`
	VersionCatalog         []VersionEntry         `json:"versionCatalog,omitempty"`
	OpsScripts             []ScriptEntry          `json:"opsScripts,omitempty"`
	TcaplusTemplate        *TcaplusTemplateConfig `json:"tcaplusTemplate,omitempty"`
}

// RepositoryBinding 指定空间用于发现 Avatar 构建的业务仓库。
type RepositoryBinding struct {
	CredentialID string `json:"credentialId"`
	Project      string `json:"project"`
	Repo         string `json:"repo"`
	BkBizID      int    `json:"bkBizId"`
}

// BuiltinPacks 返回平台内置的场景配置包清单。
// 版本包与制品来源由上游 CI（如 avatar2 插件归档至 BKRepo/CFS）动态产出，
// 不在内置场景包中硬编码静态版本列表或占位脚本路径。
func BuiltinPacks() []model.ScenePack {
	gameSpec := PackSpec{
		Description:        "面向游戏沙箱与区服场景（sandbox / binary_app / tcaplus），提供 Avatar 工作台视角、区表管理与版本联动更新。",
		SupportsAvatarView: true,
		TcaplusTemplate: &TcaplusTemplateConfig{
			AppID: 2001,
			SetID: 3001,
			Min:   2001,
			Max:   2099,
		},
	}

	stdSpec := PackSpec{
		Description:        "平台默认标准环境治理视图，面向通用基础设施、中间件与微服务应用管理。",
		SupportsAvatarView: false,
	}

	return []model.ScenePack{
		{
			PackID:      PackIDGameSandbox,
			Code:        "game-sandbox",
			Name:        "游戏沙箱场景包",
			Category:    "game",
			DefaultView: ViewModeAvatar,
			SpecJSON:    mustMarshalJSON(gameSpec),
			Version:     2,
			Enabled:     true,
			CreatedBy:   "system",
			UpdatedBy:   "system",
		},
		{
			PackID:      PackIDStandard,
			Code:        "standard",
			Name:        "标准环境治理",
			Category:    "standard",
			DefaultView: ViewModeDefault,
			SpecJSON:    mustMarshalJSON(stdSpec),
			Version:     2,
			Enabled:     true,
			CreatedBy:   "system",
			UpdatedBy:   "system",
		},
	}
}

// ParsePackSpec 解析场景配置包的 spec_json，解析失败时返回零值。
func ParsePackSpec(raw string) PackSpec {
	var spec PackSpec
	if raw == "" {
		return spec
	}
	_ = json.Unmarshal([]byte(raw), &spec)
	return spec
}

// ParseSpaceConfig 解析空间绑定配置的 config_json，解析失败时返回零值。
func ParseSpaceConfig(raw string) SpaceSceneConfig {
	var cfg SpaceSceneConfig
	if raw == "" {
		return cfg
	}
	_ = json.Unmarshal([]byte(raw), &cfg)
	return cfg
}

// MarshalSpaceConfig 序列化空间场景绑定配置。
func MarshalSpaceConfig(cfg SpaceSceneConfig) (string, error) {
	b, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// MergeEffectiveConfig 将场景包默认规格与空间级覆写配置合并为生效配置。
// Avatar 视图是否开启完全由所选场景包的 SupportsAvatarView 决定，避免出现“绑定游戏沙箱包但未开启视图”的中间态。
func MergeEffectiveConfig(spec PackSpec, spaceCfg SpaceSceneConfig) SpaceSceneConfig {
	merged := SpaceSceneConfig{
		BKRepo:                 spaceCfg.BKRepo,
		ImagePullCredentialID:  spaceCfg.ImagePullCredentialID,
		AvatarView:             spec.SupportsAvatarView,
		DestroyKeepZoneDefault: spaceCfg.DestroyKeepZoneDefault,
		VersionCatalog:         spec.VersionCatalog,
		OpsScripts:             spec.OpsScripts,
		TcaplusTemplate:        spec.TcaplusTemplate,
	}
	if len(spaceCfg.VersionCatalog) > 0 {
		merged.VersionCatalog = spaceCfg.VersionCatalog
	}
	if len(spaceCfg.OpsScripts) > 0 {
		merged.OpsScripts = spaceCfg.OpsScripts
	}
	if spaceCfg.TcaplusTemplate != nil {
		merged.TcaplusTemplate = spaceCfg.TcaplusTemplate
	}
	return merged
}

func mustMarshalJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}
