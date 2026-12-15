package spec

import (
	"fmt"
	"net"
	"path"
	"regexp"
	"slices"
	"strings"
)

// CarrierInfo 载体组件信息：Config 为载体当前配置（草稿优先），为 nil 时跳过依赖载体配置的校验。
type CarrierInfo struct {
	Type   string
	Config map[string]any
}

const (
	minScriptTimeoutSeconds = 30
	maxScriptTimeoutSeconds = 7200
)

var (
	scriptNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	fileModePattern   = regexp.MustCompile(`^0[0-7]{3}$`)
	validSources      = []string{SourceImage, SourceBkRepo, SourceHost, SourceCFS}
	validSequences    = []string{ActionCreate, ActionUpdate, ActionDelete, ActionStop, ActionStart}
	// systemDirs 系统目录：包路径与配置文件路径不能是其本身或直接子路径
	systemDirs = []string{"/", "/etc", "/usr", "/bin", "/sbin", "/lib", "/boot", "/proc", "/sys", "/dev", "/root"}
)

// Validate 对 binary-app 配置做 JSON Schema 之外的语义校验；
// applied 为当前生效配置（未部署时为 nil），carrier 为载体组件信息。
func Validate(desired, applied *Config, carrier CarrierInfo) error {
	if err := validatePackage(&desired.Package); err != nil {
		return err
	}
	if err := validateCarrierMatch(desired, carrier); err != nil {
		return err
	}
	if err := validateSourceSwitch(desired, applied); err != nil {
		return err
	}
	if err := validateConfigTemplates(desired); err != nil {
		return err
	}
	return validateDeploy(&desired.Deploy)
}

func validatePackage(pkg *Package) error {
	if !slices.Contains(validSources, pkg.Source) {
		return fmt.Errorf("package.source 取值 %q 非法，可选 %v", pkg.Source, validSources)
	}
	if err := validateVersion(pkg.Version); err != nil {
		return err
	}
	if err := validateSourceFields(pkg); err != nil {
		return err
	}
	if pkg.Source == SourceImage {
		return nil
	}
	if strings.TrimSpace(pkg.Target) == "" {
		return fmt.Errorf("package.target 不能为空")
	}
	if err := validateFilePath("package.target", pkg.Target); err != nil {
		return err
	}
	switch pkg.Source {
	case SourceBkRepo:
		if strings.TrimSpace(pkg.BkRepo.FileSourceCode) == "" {
			return fmt.Errorf("package.bkrepo.file_source_code 不能为空")
		}
		if strings.TrimSpace(pkg.BkRepo.Path) == "" {
			return fmt.Errorf("package.bkrepo.path 不能为空")
		}
	case SourceHost:
		if ip := net.ParseIP(strings.TrimSpace(pkg.Host.IP)); ip == nil || ip.To4() == nil {
			return fmt.Errorf("package.host.ip %q 不是合法的 IPv4 地址", pkg.Host.IP)
		}
		if err := validateAbsPath("package.host.path", pkg.Host.Path); err != nil {
			return err
		}
	case SourceCFS:
		if strings.Contains(pkg.Target, VersionPlaceholder) {
			return fmt.Errorf("package.target 为 CFS 挂载目录，不能包含 %s", VersionPlaceholder)
		}
		if ip := net.ParseIP(strings.TrimSpace(pkg.CFS.IP)); ip == nil || ip.To4() == nil {
			return fmt.Errorf("package.cfs.ip %q 不是合法的 IPv4 地址", pkg.CFS.IP)
		}
		sub := pkg.CFS.SubFolder
		if sub == "" {
			sub = DefaultCFSSubFolder
		}
		if !strings.HasPrefix(sub, "/") || strings.Contains(sub, "..") {
			return fmt.Errorf("package.cfs.sub_folder %q 须为以 / 开头且不含 .. 的路径", sub)
		}
	}
	return nil
}

func validateVersion(version string) error {
	if strings.TrimSpace(version) == "" {
		return fmt.Errorf("package.version 不能为空")
	}
	if hasTemplateRef(version) {
		return nil
	}
	if !ValidVersion(version) {
		return fmt.Errorf("package.version %q 格式非法，仅允许字母、数字与 . _ -", version)
	}
	return nil
}

// validateSourceFields 来源参数互斥：仅允许且必须填写与 source 对应的子对象；image 不填 target。
func validateSourceFields(pkg *Package) error {
	present := map[string]bool{
		SourceBkRepo: pkg.BkRepo != nil,
		SourceHost:   pkg.Host != nil,
		SourceCFS:    pkg.CFS != nil,
	}
	for _, src := range []string{SourceBkRepo, SourceHost, SourceCFS} {
		if src == pkg.Source && !present[src] {
			return fmt.Errorf("package.%s 不能为空（source=%s）", src, src)
		}
		if src != pkg.Source && present[src] {
			return fmt.Errorf("package.%s 仅 source=%s 时可填写", src, src)
		}
	}
	if pkg.Source == SourceImage && strings.TrimSpace(pkg.Target) != "" {
		return fmt.Errorf("package.target 在 source=image 时不可填写")
	}
	return nil
}

// validateCarrierMatch 包来源与载体匹配：image 仅用于配置了根盘重置的沙箱。
// 沙箱交付即经标准运维安装 GSE Agent，分发更新（bkrepo / host）不再要求载体额外配置。
// 载体配置未知时跳过依赖载体配置的校验。
func validateCarrierMatch(desired *Config, carrier CarrierInfo) error {
	carrierType := carrier.Type
	if carrierType == "" {
		carrierType = desired.Carrier.Type
	}
	source := desired.Package.Source
	if source == SourceImage && carrierType != CarrierSandbox {
		return fmt.Errorf("package.source=image 仅支持 sandbox 载体")
	}
	if carrierType != CarrierSandbox || carrier.Config == nil {
		return nil
	}
	if source == SourceImage && nestedString(carrier.Config, "image_update_policy") != "reset" {
		return fmt.Errorf("package.source=image 要求沙箱载体 %q 配置 image_update_policy: reset",
			desired.Carrier.Name)
	}
	return nil
}

func nested(m map[string]any, keys ...string) any {
	var cur any = m
	for _, k := range keys {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = obj[k]
	}
	return cur
}

func nestedString(m map[string]any, keys ...string) string {
	s, _ := nested(m, keys...).(string)
	return s
}

// validateSourceSwitch 创建后仅允许 bkrepo ↔ host 互转。
func validateSourceSwitch(desired, applied *Config) error {
	if applied == nil || applied.Package.Source == "" || applied.Package.Source == desired.Package.Source {
		return nil
	}
	distribute := []string{SourceBkRepo, SourceHost}
	if slices.Contains(distribute, applied.Package.Source) && slices.Contains(distribute, desired.Package.Source) {
		return nil
	}
	return fmt.Errorf("package.source 创建后不可从 %s 切换为 %s（仅支持 bkrepo 与 host 互转），请删除应用后重建",
		applied.Package.Source, desired.Package.Source)
}

func validateConfigTemplates(cfg *Config) error {
	pkg := cfg.Package
	seen := make(map[string]struct{}, len(cfg.ConfigTemplates))
	for i, tpl := range cfg.ConfigTemplates {
		field := fmt.Sprintf("config_templates[%d].path", i)
		if err := validateFilePath(field, tpl.Path); err != nil {
			return err
		}
		p := path.Clean(tpl.Path)
		if _, dup := seen[p]; dup {
			return fmt.Errorf("%s %q 重复", field, tpl.Path)
		}
		seen[p] = struct{}{}
		if tpl.Mode != "" && !fileModePattern.MatchString(tpl.Mode) {
			return fmt.Errorf("config_templates[%d].mode %q 格式非法，如 0644", i, tpl.Mode)
		}
		switch pkg.Source {
		case SourceCFS:
			if target := path.Clean(pkg.Target); p == target || strings.HasPrefix(p, target+"/") {
				return fmt.Errorf("%s %q 位于 CFS 只读挂载目录 %s 内", field, tpl.Path, pkg.Target)
			}
		case SourceBkRepo, SourceHost:
			if p == path.Clean(pkg.Target) || p == path.Clean(RenderVersion(pkg.Target, pkg.Version)) {
				return fmt.Errorf("%s %q 与包路径 %s 相同", field, tpl.Path, pkg.Target)
			}
		}
	}
	return nil
}

func validateDeploy(deploy *Deploy) error {
	scriptsByName := make(map[string]Script, len(deploy.Scripts))
	for i, s := range deploy.Scripts {
		if !scriptNamePattern.MatchString(s.Name) {
			return fmt.Errorf("deploy.scripts[%d].name %q 格式非法，须匹配 %s", i, s.Name, scriptNamePattern)
		}
		if slices.Contains(reservedStepNames, s.Name) {
			return fmt.Errorf("deploy.scripts[%d].name %q 为平台保留步骤名", i, s.Name)
		}
		if _, dup := scriptsByName[s.Name]; dup {
			return fmt.Errorf("deploy.scripts 中脚本 %q 重复", s.Name)
		}
		scriptsByName[s.Name] = s
		if strings.TrimSpace(s.Content) == "" {
			return fmt.Errorf("deploy.scripts[%d].content 不能为空", i)
		}
		if s.TimeoutSeconds != 0 &&
			(s.TimeoutSeconds < minScriptTimeoutSeconds || s.TimeoutSeconds > maxScriptTimeoutSeconds) {
			return fmt.Errorf("deploy.scripts[%d].timeout_seconds 须在 %d ~ %d 之间", i,
				minScriptTimeoutSeconds, maxScriptTimeoutSeconds)
		}
	}
	for action, seq := range deploy.Sequences {
		if !slices.Contains(validSequences, action) {
			return fmt.Errorf("deploy.sequences.%s 非法，仅支持 %v", action, validSequences)
		}
		used := make(map[string]struct{}, len(seq))
		totalTimeout := 0
		for _, name := range seq {
			script, ok := scriptsByName[name]
			if !ok {
				return fmt.Errorf("deploy.sequences.%s 引用的脚本 %q 未定义", action, name)
			}
			if _, dup := used[name]; dup {
				return fmt.Errorf("deploy.sequences.%s 中脚本 %q 重复", action, name)
			}
			used[name] = struct{}{}
			sec := script.TimeoutSeconds
			if sec == 0 {
				sec = DefaultScriptTimeoutSeconds
			}
			totalTimeout += sec + ScriptStepTimeoutSlack
		}
		if (action == ActionStop || action == ActionStart) && totalTimeout > MaxOperationActionTimeoutSeconds {
			return fmt.Errorf("deploy.sequences.%s 序列总超时（含余量）为 %ds，超过单动作上限 %ds",
				action, totalTimeout, MaxOperationActionTimeoutSeconds)
		}
	}
	return nil
}

// validateFilePath 校验主机上的写入路径：格式合法且不是系统目录或其直接子路径。
func validateFilePath(field, p string) error {
	if err := validateAbsPath(field, p); err != nil {
		return err
	}
	cleaned := path.Clean(p)
	if slices.Contains(systemDirs, cleaned) || slices.Contains(systemDirs, path.Dir(cleaned)) {
		return fmt.Errorf("%s %q 不能为系统目录或其直接子路径 %v", field, p, systemDirs)
	}
	return nil
}

func validateAbsPath(field, p string) error {
	switch {
	case !strings.HasPrefix(p, "/"):
		return fmt.Errorf("%s %q 须为绝对路径", field, p)
	case strings.Contains(p, ".."):
		return fmt.Errorf("%s %q 不能包含 .. 路径段", field, p)
	case strings.HasSuffix(p, "/"):
		return fmt.Errorf("%s %q 不能以 / 结尾", field, p)
	}
	return nil
}

// ValidateRendered 发布时复核已渲染的配置：版本须为合法字面值，
// 分发更新的包路径在替换 {version} 后仍须通过系统目录校验。载体配置相关的规则已在保存时校验。
func ValidateRendered(cfg *Config) error {
	if hasTemplateRef(cfg.Package.Version) || !ValidVersion(cfg.Package.Version) {
		return fmt.Errorf("package.version %q 格式非法，仅允许字母、数字与 . _ -", cfg.Package.Version)
	}
	if err := Validate(cfg, nil, CarrierInfo{Type: cfg.Carrier.Type}); err != nil {
		return err
	}
	switch cfg.Package.Source {
	case SourceBkRepo, SourceHost:
		return validateFilePath("package.target", RenderVersion(cfg.Package.Target, cfg.Package.Version))
	}
	return nil
}
