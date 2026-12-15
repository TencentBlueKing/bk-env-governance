package scene

import (
	"fmt"
	"net"
	"path"
	"slices"
	"strings"

	"github.com/Tencent/bk-env-governance/pkg/configsetref"
)

func buildAvatarApp(
	name, sandboxName, version string, zones []string, b AvatarBinaryApp,
) (avatarObject, error) {
	pkg, err := buildAvatarPackage(b, version)
	if err != nil {
		return nil, err
	}
	files, err := buildAvatarFiles(b, pkg)
	if err != nil {
		return nil, err
	}
	deploy, err := buildAvatarDeploy(b.Scripts)
	if err != nil {
		return nil, err
	}
	in := avatarObject{"carrier": avatarObject{"type": "sandbox", "name": sandboxName}, "package": pkg}
	if len(files) > 0 {
		in["config_templates"] = files
	}
	if len(deploy) > 0 {
		in["deploy"] = deploy
	}
	node := avatarComponent(name, avatarAppRef, "managed", in)
	node["dependencies"] = avatarDeps(append([]string{sandboxName}, zones...)...)
	return node, nil
}

func buildAvatarPackage(b AvatarBinaryApp, version string) (avatarObject, error) {
	if b.PackageVersion != "" {
		version = b.PackageVersion
	}
	if !avatarVersion.MatchString(version) || strings.Contains(version, "..") {
		return nil, fmt.Errorf("应用制品版本仅支持以字母或数字开头的字母、数字、点、中划线和下划线")
	}
	pkg := avatarObject{"source": b.PackageSource, "version": version}
	switch b.PackageSource {
	case avatarSourceImage:
		if b.TargetDir != "" {
			return nil, fmt.Errorf("镜像交付已打包在沙箱内，无需指定制品目标路径")
		}
	case avatarSourceRepo:
		if !avatarWritePath(b.TargetDir) || strings.TrimSpace(b.BKRepoFileSourceCode) == "" ||
			strings.TrimSpace(b.BKRepoPath) == "" || strings.Contains(b.BKRepoPath, "..") {
			return nil, fmt.Errorf("BKRepo 制品须填写 JOB 文件源编码、制品文件路径和落盘目标路径")
		}
		pkg["target"] = b.TargetDir
		pkg["bkrepo"] = avatarObject{"file_source_code": b.BKRepoFileSourceCode, "path": b.BKRepoPath}
	case avatarSourceCFS:
		ip := net.ParseIP(b.CFSIP)
		if !avatarWritePath(b.TargetDir) || strings.Contains(b.TargetDir, "{version}") || ip == nil || ip.To4() == nil ||
			(b.CFSSubFolder != "" && b.CFSSubFolder != "/" && !avatarAbsolutePath(b.CFSSubFolder)) {
			return nil, fmt.Errorf("CFS 制品须填写有效的 IPv4 地址、导出子目录和挂载目标目录")
		}
		subFolder := b.CFSSubFolder
		if subFolder == "" {
			subFolder = "/"
		}
		pkg["target"] = b.TargetDir
		pkg["cfs"] = avatarObject{"ip": b.CFSIP, "sub_folder": subFolder}
	default:
		return nil, fmt.Errorf("制品来源仅支持 image、bkrepo 或 cfs")
	}
	return pkg, nil
}

func avatarWritePath(p string) bool {
	if !avatarAbsolutePath(p) || strings.Contains(p, "{{") {
		return false
	}
	restricted := []string{"/", "/etc", "/usr", "/bin", "/sbin", "/lib", "/boot", "/proc", "/sys", "/dev", "/root"}
	return !slices.Contains(restricted, p) && !slices.Contains(restricted, path.Dir(p))
}

func buildAvatarFiles(b AvatarBinaryApp, pkg avatarObject) ([]any, error) {
	seen := make(map[string]bool)
	var files []any
	target := avatarText(pkg, "target")
	for i, file := range b.ConfigFiles {
		if !avatarWritePath(file.TargetPath) || seen[file.TargetPath] {
			return nil, fmt.Errorf("第 %d 个配置文件的目标路径无效或重复", i+1)
		}
		inCFS := file.TargetPath == target || strings.HasPrefix(file.TargetPath, target+"/")
		if (b.PackageSource == avatarSourceCFS && inCFS) ||
			(b.PackageSource == avatarSourceRepo && (file.TargetPath == target ||
				file.TargetPath == strings.ReplaceAll(target, "{version}", avatarText(pkg, "version")))) {
			return nil, fmt.Errorf("第 %d 个配置文件与制品路径冲突或位于只读挂载目录内", i+1)
		}
		seen[file.TargetPath] = true
		files = append(files, avatarObject{"path": file.TargetPath, "content": file.Content})
	}
	return files, nil
}

func buildAvatarDeploy(s AvatarScripts) (avatarObject, error) {
	if s.ConfigSetRef != "" && !configsetref.ConfigSetNamePattern.MatchString(s.ConfigSetRef) {
		return nil, fmt.Errorf("配置集名称无效")
	}
	scripts := []struct{ name, content string }{
		{"deploy", s.Deploy}, {"start", s.Start}, {"stop", s.Stop}, {"reload", s.Reload},
	}
	var entries []any
	active := make(map[string]bool)
	for _, entry := range scripts {
		content := entry.content
		if content == "" {
			continue
		}
		if strings.TrimSpace(content) == "" {
			return nil, fmt.Errorf("%s 脚本内容不能为空白", entry.name)
		}
		if s.ConfigSetRef != "" {
			if !configsetref.FileNamePattern.MatchString(content) || content == "." || content == ".." {
				return nil, fmt.Errorf("选择配置集时，%s 脚本须填写配置集内的文件名", entry.name)
			}
			content = configsetref.Ref{ConfigSet: s.ConfigSetRef, File: content}.Expression()
		} else if _, _, err := configsetref.Parse(content); err != nil {
			return nil, fmt.Errorf("%s 脚本的配置集引用语法无效", entry.name)
		}
		entries = append(entries, avatarObject{"name": entry.name, "content": content})
		active[entry.name] = true
	}
	if len(entries) == 0 {
		if s.ConfigSetRef != "" {
			return nil, fmt.Errorf("选择脚本配置集时请至少填写一个脚本文件名")
		}
		return nil, nil
	}
	sequences := avatarObject{}
	for action, order := range map[string][]string{
		"create": {"deploy", "start"}, "update": {"deploy", "reload", "start"}, "delete": {"stop"},
		"start": {"start"}, "stop": {"stop"},
	} {
		var seq []any
		for _, name := range order {
			if action == "update" && name == "start" && active["reload"] {
				continue
			}
			if active[name] {
				seq = append(seq, name)
			}
		}
		if len(seq) > 0 {
			sequences[action] = seq
		}
	}
	return avatarObject{"scripts": entries, "sequences": sequences}, nil
}

func projectAvatarApp(raw avatarObject) AvatarBinaryApp {
	in := avatarMap(raw["inputConfig"])
	pkg := avatarMap(in["package"])
	out := AvatarBinaryApp{
		PackageSource:  avatarText(pkg, "source"),
		PackageVersion: avatarText(pkg, "version"),
		TargetDir:      avatarText(pkg, "target"),
	}
	repo, cfs := avatarMap(pkg["bkrepo"]), avatarMap(pkg["cfs"])
	out.BKRepoFileSourceCode, out.BKRepoPath = avatarText(repo, "file_source_code"), avatarText(repo, "path")
	out.CFSIP, out.CFSSubFolder = avatarText(cfs, "ip"), avatarText(cfs, "sub_folder")
	for _, entry := range avatarList(in["config_templates"]) {
		m := avatarMap(entry)
		out.ConfigFiles = append(out.ConfigFiles, AvatarConfigFile{
			TargetPath: avatarText(m, "path"),
			Content:    avatarText(m, "content"),
		})
	}
	out.Scripts = projectAvatarScripts(avatarMap(in["deploy"]))
	return out
}

func projectAvatarScripts(deploy avatarObject) AvatarScripts {
	text, files := make(map[string]string), make(map[string]string)
	var configSet string
	allRef := true
	for _, entry := range avatarList(deploy["scripts"]) {
		script := avatarMap(entry)
		name, content := avatarText(script, "name"), avatarText(script, "content")
		text[name] = content
		ref, ok, err := configsetref.Parse(content)
		if err != nil || !ok || (configSet != "" && ref.ConfigSet != configSet) {
			allRef = false
			continue
		}
		configSet, files[name] = ref.ConfigSet, ref.File
	}
	if allRef {
		text = files
	} else {
		configSet = ""
	}
	return AvatarScripts{
		Deploy:       text["deploy"],
		Start:        text["start"],
		Stop:         text["stop"],
		Reload:       text["reload"],
		ConfigSetRef: configSet,
	}
}
