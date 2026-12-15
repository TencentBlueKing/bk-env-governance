package scene

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"path"
	"reflect"
	"strconv"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/saas/authz"
)

// ReleaseSelection 描述本次选版和经用户确认的有损操作。
type ReleaseSelection struct {
	Branch           string `json:"branch"`
	Version          string `json:"version"`
	ArtifactName     string `json:"artifactName"`
	GameID           string `json:"gameComponentId"`
	SandboxID        string `json:"sandboxComponentId"`
	TcaplusID        string `json:"tcaplusComponentId"`
	StopBeforeUpdate bool   `json:"stopBeforeUpdate"`
	Truncate         bool   `json:"truncate"`
	AllowRecreate    bool   `json:"allowRecreate"`
	ConfirmRootReset bool   `json:"confirmRootReset"`
}

// ReleaseComponent 只读取平台列表中的发布字段。网关将 int64 编码为十进制字符串。
type ReleaseComponent struct {
	ID      string          `json:"componentId"`
	Name    string          `json:"name"`
	Type    string          `json:"componentType"`
	SpaceID string          `json:"spaceId"`
	Input   map[string]any  `json:"inputConfig"`
	Hooks   json.RawMessage `json:"hooks"`
	Version json.Number     `json:"specVersion"`
	Pending bool            `json:"hasPendingChanges"`
}

// ReleaseDraft 保留用户已配置的脚本、挂载点和顶层 Hook。
type ReleaseDraft struct {
	Component *ReleaseComponent
	Input     map[string]any
}

// ReleasePlan 列出本次更新涉及的组件及应当按顺序保存的草稿。
type ReleasePlan struct {
	GameID, SandboxID, TcaplusID string
	Drafts                       []ReleaseDraft
}

func chooseComponent(all []ReleaseComponent, kind, id string) (*ReleaseComponent, error) {
	var match *ReleaseComponent
	for i := range all {
		c := &all[i]
		if strings.ReplaceAll(c.Type, "-", "_") != kind || (id != "" && c.ID != id) {
			continue
		}
		if match != nil {
			return nil, fmt.Errorf("环境中有多个 %s 组件，请明确选择发布目标", kind)
		}
		match = c
	}
	if id != "" && match == nil {
		return nil, fmt.Errorf("目标环境中找不到指定的 %s 组件 %s", kind, id)
	}
	return match, nil
}

func (p *ReleasePlan) add(c *ReleaseComponent, input map[string]any) error {
	if c.Pending {
		return fmt.Errorf("%w: 组件 %s 有未发布草稿，请刷新并处理草稿后重试", authz.ErrConflict, c.ID)
	}
	version, err := c.Version.Int64()
	if err != nil || version <= 0 {
		return fmt.Errorf("组件 %s 缺少草稿版本号", c.ID)
	}
	if !reflect.DeepEqual(c.Input, input) {
		p.Drafts = append(p.Drafts, ReleaseDraft{Component: c, Input: input})
	}
	return nil
}

func object(input map[string]any, key string) map[string]any {
	v, _ := input[key].(map[string]any)
	return v
}
func text(input map[string]any, key string) string { v, _ := input[key].(string); return v }

// intValue 兼容 JSON 反序列化后的 float64、json.Number、整型及数字字符串，避免大整数经 fmt.Sprint 转为科学计数法。
func intValue(raw any) (int, bool) {
	switch v := raw.(type) {
	case int:
		return v, true
	case int32:
		return int(v), true
	case int64:
		return int(v), true
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
			return 0, false
		}
		return int(v), true
	case json.Number:
		n, err := v.Int64()
		return int(n), err == nil
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		return n, err == nil
	default:
		return 0, false
	}
}

// PlanRelease 在任何写请求之前校验环境拓扑、载体能力和全部组件草稿。
func PlanRelease(
	cfg SpaceSceneConfig, m AvatarManifest, sel ReleaseSelection, all []ReleaseComponent,
) (*ReleasePlan, error) {
	if cfg.BKRepo == nil || m.BkBizID != cfg.BKRepo.BkBizID || m.Branch != sel.Branch || m.Version != sel.Version {
		return nil, fmt.Errorf("制品索引与所选业务、分支或构建不一致")
	}
	p := &ReleasePlan{}
	if err := p.planTables(cfg.BKRepo, m, sel, all); err != nil {
		return nil, err
	}
	game, err := chooseComponent(all, "binary_app", sel.GameID)
	if err != nil {
		return nil, err
	}
	if game == nil && m.Image == nil {
		if m.Package != nil || p.TcaplusID == "" {
			return nil, fmt.Errorf("目标环境缺少可接收该构建的游戏组件")
		}
		return p, nil
	}
	if game != nil {
		p.GameID = game.ID
		input := maps.Clone(game.Input)
		pkg := maps.Clone(object(input, "package"))
		if pkg == nil {
			return nil, fmt.Errorf("组件 %s 缺少包来源配置", game.ID)
		}
		if err := mapGamePackage(pkg, m, sel.ArtifactName); err != nil {
			return nil, err
		}
		input["package"] = pkg
		if text(pkg, "source") == "image" {
			if err := p.planImage(cfg, m, sel, all, text(object(input, "carrier"), "name")); err != nil {
				return nil, err
			}
		}
		if err := p.add(game, input); err != nil {
			return nil, err
		}
	} else if err := p.planImage(cfg, m, sel, all, ""); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *ReleasePlan) planTables(
	b *RepositoryBinding, m AvatarManifest, sel ReleaseSelection, all []ReleaseComponent,
) error {
	if m.Tcaplus == nil && !sel.Truncate && !sel.AllowRecreate {
		return nil
	}
	c, err := chooseComponent(all, "tcaplus", sel.TcaplusID)
	if err != nil {
		return err
	}
	if c == nil {
		return fmt.Errorf("目标环境缺少匹配的 Tcaplus 组件")
	}
	p.TcaplusID = c.ID
	if m.Tcaplus == nil {
		return fmt.Errorf("所选构建缺少表结构包，不能请求清档或重建表")
	}
	bizID, ok := intValue(c.Input["bk_biz_id"])
	if !ok || bizID != m.BkBizID || c.Input["create_tables"] != true {
		return fmt.Errorf("组件 %s 的 Tcaplus 业务或建表配置不匹配", c.ID)
	}
	input := maps.Clone(c.Input)
	input["keep_data"] = !sel.AllowRecreate
	input["schema_source"] = map[string]any{
		"type": "bkrepo", "branch": m.Branch, "version": m.Version, "artifact": m.Tcaplus.Artifact,
		"project": b.Project, "repo": b.Repo, "credential_id": b.CredentialID,
	}
	return p.add(c, input)
}

func (p *ReleasePlan) planImage(
	cfg SpaceSceneConfig, m AvatarManifest, sel ReleaseSelection, all []ReleaseComponent, carrier string,
) error {
	c, err := chooseComponent(all, "sandbox", sel.SandboxID)
	if err != nil {
		return err
	}
	if c == nil || (carrier != "" && carrier != c.Name) {
		return fmt.Errorf("镜像发布需要匹配的 sandbox 载体")
	}
	if m.Image == nil || m.Image.URL == "" {
		return fmt.Errorf("该构建没有镜像地址")
	}
	if text(c.Input, "image_update_policy") != "reset" {
		return fmt.Errorf("沙箱组件 %s 的镜像更新策略须设置为“重置根盘（reset）”才能执行镜像发布", c.ID)
	}
	if text(c.Input, "image") != m.Image.URL && !sel.ConfirmRootReset {
		return fmt.Errorf("请确认使用新镜像重置沙箱根盘")
	}
	p.SandboxID = c.ID
	input := maps.Clone(c.Input)
	input["image"] = m.Image.URL
	if text(input, "image_pull_credential_id") == "" && cfg.ImagePullCredentialID != "" {
		input["image_pull_credential_id"] = cfg.ImagePullCredentialID
	}
	return p.add(c, input)
}

func mapGamePackage(pkg map[string]any, m AvatarManifest, artifactName string) error {
	pkg["version"] = m.Version
	switch text(pkg, "source") {
	case "image":
		if m.Image == nil {
			return fmt.Errorf("当前应用使用镜像，所选构建缺少镜像")
		}
	case "cfs":
		cfs := object(pkg, "cfs")
		sub := text(cfs, "sub_folder")
		if m.Package == nil || !strings.HasSuffix(m.Package.CFSPath, "/"+m.Branch+"/"+m.Version) ||
			text(cfs, "ip") == "" || text(pkg, "target") == "" || path.Base(sub) != m.Branch {
			return fmt.Errorf("CFS 构建目录与运行端挂载不匹配，请将组件挂载源配置为该分支目录")
		}
	case "bkrepo":
		src := maps.Clone(object(pkg, "bkrepo"))
		if m.Package == nil || text(src, "file_source_code") == "" || text(pkg, "target") == "" {
			return fmt.Errorf("BKRepo 发布需要业务包、JOB 文件源及落盘路径")
		}
		var selected string
		for _, a := range m.Package.Artifacts {
			if a.BkRepoPath == "" || artifactName != "" && a.Name != artifactName {
				continue
			}
			if selected != "" {
				return fmt.Errorf("构建包含多个业务包，请选择对应文件")
			}
			selected = a.BkRepoPath
		}
		if selected == "" {
			return fmt.Errorf("构建缺少所选 BKRepo 业务包")
		}
		src["path"] = selected
		pkg["bkrepo"] = src
	default:
		return fmt.Errorf("当前应用的包来源 %q 不支持 Avatar 发布", text(pkg, "source"))
	}
	return nil
}
