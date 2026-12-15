// Package spec 实现二进制应用（binary-app）配置模型、语义校验与发布步骤展开等纯逻辑，
// 仅由 binary-app 插件使用：平台服务经保留动作 _release_plan / _validate_config 调用插件，
// 不得直接依赖本包。仅依赖标准库。
package spec

import (
	"encoding/json"
	"fmt"
)

// 载体类型。
const (
	CarrierCVM     = "cvm"
	CarrierSandbox = "sandbox"
)

// 包来源：image 镜像更新；bkrepo / host 分发更新；cfs 轻量化更新。
const (
	SourceImage  = "image"
	SourceBkRepo = "bkrepo"
	SourceHost   = "host"
	SourceCFS    = "cfs"
)

// 部署与运维操作。
const (
	ActionCreate = "create"
	ActionUpdate = "update"
	ActionDelete = "delete"
	ActionStop   = "stop"
	ActionStart  = "start"
)

// MaxOperationActionTimeoutSeconds 为 stop / start 自定义动作整步超时上限（含脚本余量）。
const MaxOperationActionTimeoutSeconds = 7200 + ScriptStepTimeoutSlack

// Config binary-app 的 inputConfig。
type Config struct {
	Carrier         Carrier          `json:"carrier"`
	Package         Package          `json:"package"`
	ConfigTemplates []ConfigTemplate `json:"config_templates"`
	Deploy          Deploy           `json:"deploy"`
}

// Carrier 部署载体引用。
type Carrier struct {
	Type string `json:"type"`
	Name string `json:"name"`
}

// Package 制品包。
type Package struct {
	Source string `json:"source"`
	// Version 包版本，可为 {{ }} 引用，发布时为渲染后的值
	Version string `json:"version"`
	// Target bkrepo / host 为包落盘文件路径（可含 {version}）；cfs 为挂载目录；image 不填
	Target string     `json:"target,omitempty"`
	BkRepo *BkRepoSrc `json:"bkrepo,omitempty"`
	Host   *HostSrc   `json:"host,omitempty"`
	CFS    *CFSSrc    `json:"cfs,omitempty"`
}

// BkRepoSrc JOB 文件源（bkrepo）。
type BkRepoSrc struct {
	FileSourceCode string `json:"file_source_code"`
	// Path 文件源内路径，可含 {version}
	Path string `json:"path"`
}

// HostSrc 源主机。
type HostSrc struct {
	BkCloudID int64  `json:"bk_cloud_id"`
	IP        string `json:"ip"`
	// Path 源文件路径，可含 {version}
	Path string `json:"path"`
}

// CFSSrc CFS 挂载源。
type CFSSrc struct {
	IP        string `json:"ip"`
	SubFolder string `json:"sub_folder"`
}

// ConfigTemplate 配置文件模板。
type ConfigTemplate struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Mode    string `json:"mode,omitempty"`
}

// Script 具名部署脚本。
type Script struct {
	Name           string `json:"name"`
	Content        string `json:"content"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

// Deploy 部署脚本与按操作的执行顺序。
type Deploy struct {
	Scripts   []Script            `json:"scripts"`
	Sequences map[string][]string `json:"sequences"`
}

// 默认值。
const (
	DefaultScriptTimeoutSeconds = 600
	DefaultFileMode             = "0644"
	DefaultCFSSubFolder         = "/"
)

// Parse 解析 inputConfig 并补齐默认值（脚本超时、文件权限、CFS 子目录）；忽略未声明的字段。
func Parse(config map[string]any) (*Config, error) {
	data, err := json.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("序列化应用配置失败: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("应用配置结构非法: %w", err)
	}
	for i := range cfg.Deploy.Scripts {
		if cfg.Deploy.Scripts[i].TimeoutSeconds == 0 {
			cfg.Deploy.Scripts[i].TimeoutSeconds = DefaultScriptTimeoutSeconds
		}
	}
	for i := range cfg.ConfigTemplates {
		if cfg.ConfigTemplates[i].Mode == "" {
			cfg.ConfigTemplates[i].Mode = DefaultFileMode
		}
	}
	pruneInactiveEmptyPackageSources(&cfg.Package)
	if cfg.Package.CFS != nil && cfg.Package.CFS.SubFolder == "" {
		cfg.Package.CFS.SubFolder = DefaultCFSSubFolder
	}
	return &cfg, nil
}

// pruneInactiveEmptyPackageSources 清理表单框架为隐藏子对象自动填充的空对象/默认值，
// 仅在非当前 source 且用户未填写任何有效业务字段时置 nil；显式误填的非空子对象仍保留以便校验报错。
func pruneInactiveEmptyPackageSources(pkg *Package) {
	if pkg.Source != SourceBkRepo && pkg.BkRepo != nil &&
		pkg.BkRepo.FileSourceCode == "" && pkg.BkRepo.Path == "" {
		pkg.BkRepo = nil
	}
	if pkg.Source != SourceHost && pkg.Host != nil &&
		pkg.Host.BkCloudID == 0 && pkg.Host.IP == "" && pkg.Host.Path == "" {
		pkg.Host = nil
	}
	if pkg.Source != SourceCFS && pkg.CFS != nil &&
		pkg.CFS.IP == "" && (pkg.CFS.SubFolder == "" || pkg.CFS.SubFolder == DefaultCFSSubFolder) {
		pkg.CFS = nil
	}
}

// Script 按名称查找脚本。
func (c *Config) Script(name string) (Script, bool) {
	for _, s := range c.Deploy.Scripts {
		if s.Name == name {
			return s, true
		}
	}
	return Script{}, false
}

// OperationScripts 返回 stop / start 等运维动作对应的有序脚本列表：
// 优先按 deploy.sequences[action] 展开；未配置时回退查找同名脚本 c.Script(action)；均不存在返回明确错误。
func (c *Config) OperationScripts(action string) ([]Script, error) {
	if seq := c.Deploy.Sequences[action]; len(seq) > 0 {
		scripts := make([]Script, 0, len(seq))
		for _, name := range seq {
			s, ok := c.Script(name)
			if !ok {
				return nil, fmt.Errorf("deploy.sequences.%s 引用的脚本 %q 未定义", action, name)
			}
			if s.TimeoutSeconds == 0 {
				s.TimeoutSeconds = DefaultScriptTimeoutSeconds
			}
			scripts = append(scripts, s)
		}
		return scripts, nil
	}
	if s, ok := c.Script(action); ok {
		if s.TimeoutSeconds == 0 {
			s.TimeoutSeconds = DefaultScriptTimeoutSeconds
		}
		return []Script{s}, nil
	}
	return nil, fmt.Errorf("未配置 deploy.sequences.%s 序列，且 deploy.scripts 中不存在同名脚本 %q", action, action)
}
