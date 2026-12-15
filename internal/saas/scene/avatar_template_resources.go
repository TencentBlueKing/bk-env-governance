package scene

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Tencent/bk-env-governance/pkg/naming"
)

const avatarSchemaVersionVar = "avatar_tcaplus_schema_version"

var (
	avatarDiskName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,18}[a-z0-9])?$`)
	avatarVersion  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)
	avatarArtifact = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,255}$`)
)

func validateAvatarMetadata(b AvatarTemplateBlueprint) error {
	if err := naming.ValidateTemplateName(b.Name); err != nil {
		return fmt.Errorf("模板标识须使用 2～63 位小写字母、数字或中划线，以字母开头且不能以中划线结尾")
	}
	if strings.TrimSpace(b.DisplayName) == "" || utf8.RuneCountInString(b.DisplayName) > 256 {
		return fmt.Errorf("模板名称不能为空且最多 256 个字符")
	}
	if strings.TrimSpace(b.Version) == "" || utf8.RuneCountInString(b.Version) > 32 {
		return fmt.Errorf("模板版本不能为空且最多 32 个字符")
	}
	return nil
}

func buildAvatarSandbox(name string, b AvatarSandbox) (avatarObject, error) {
	if b.Replicas < 1 || b.Replicas > 20 {
		return nil, fmt.Errorf("实例数量须在 1～20 之间")
	}
	if b.CPU < 1 || !avatarPositiveGi(b.Memory) || !avatarPositiveGi(b.RootDiskSize) || strings.TrimSpace(b.Image) == "" {
		return nil, fmt.Errorf("请填写完整的实例规格（CPU、内存、根盘）与基础镜像")
	}
	if b.ImageUpdatePolicy != "keep" && b.ImageUpdatePolicy != avatarImageReset {
		return nil, fmt.Errorf("镜像更新策略无效")
	}
	input := avatarObject{
		"replicas":            b.Replicas,
		"spec":                avatarObject{"cpu": b.CPU, "memory": avatarGi(b.Memory)},
		"image":               b.Image,
		"root_disk":           avatarObject{"size": avatarGi(b.RootDiskSize)},
		"image_update_policy": b.ImageUpdatePolicy,
	}
	avatarAddText(input, "image_pull_credential_id", b.ImagePullCredentialID)
	if len(b.DataDisks) > 0 {
		disks := make([]any, 0, len(b.DataDisks))
		names, paths := make(map[string]bool), make(map[string]bool)
		for i, disk := range b.DataDisks {
			diskName, mountPath := avatarDiskIdentity(disk, i)
			if !avatarPositiveGi(disk.Size) || !avatarDiskName.MatchString(diskName) || diskName == "state" ||
				diskName == "rootdisk" || !avatarAbsolutePath(mountPath) || names[diskName] || paths[mountPath] {
				return nil, fmt.Errorf("第 %d 块数据盘的名称、路径或容量无效（名称和路径不得重复）", i+1)
			}
			names[diskName], paths[mountPath] = true, true
			disks = append(disks, avatarObject{"name": diskName, "mount_path": mountPath, "size": avatarGi(disk.Size)})
		}
		input["data_disks"] = disks
	}
	return avatarComponent(name, avatarSandboxRef, "managed", input), nil
}

func projectAvatarSandbox(raw avatarObject) AvatarSandbox {
	in := avatarMap(raw["inputConfig"])
	spec, root := avatarMap(in["spec"]), avatarMap(in["root_disk"])
	out := AvatarSandbox{
		Replicas:              avatarInt(in, "replicas"),
		CPU:                   avatarInt(spec, "cpu"),
		Memory:                avatarReadGi(spec, "memory"),
		RootDiskSize:          avatarReadGi(root, "size"),
		Image:                 avatarText(in, "image"),
		ImageUpdatePolicy:     avatarText(in, "image_update_policy"),
		ImagePullCredentialID: avatarText(in, "image_pull_credential_id"),
	}
	for i, item := range avatarList(in["data_disks"]) {
		m := avatarMap(item)
		disk := AvatarDataDisk{
			Size:      avatarReadGi(m, "size"),
			Name:      avatarText(m, "name"),
			MountPath: avatarText(m, "mount_path"),
		}
		defaultName, _ := avatarDiskIdentity(AvatarDataDisk{}, i)
		_, defaultPath := avatarDiskIdentity(AvatarDataDisk{Name: disk.Name}, i)
		if disk.Name == defaultName {
			disk.Name = ""
		}
		if disk.MountPath == defaultPath {
			disk.MountPath = ""
		}
		out.DataDisks = append(out.DataDisks, disk)
	}
	return out
}

func avatarDiskIdentity(d AvatarDataDisk, i int) (string, string) {
	name, mount := d.Name, d.MountPath
	if name == "" {
		name = fmt.Sprintf("data-%d", i+1)
	}
	if mount == "" {
		mount = "/" + name
	}
	return name, mount
}

func avatarGi(size int) string {
	return fmt.Sprintf("%dGi", size)
}

func avatarReadGi(raw avatarObject, field string) int {
	value, ok := strings.CutSuffix(avatarText(raw, field), "Gi")
	if !ok {
		return 0
	}
	n, err := strconv.Atoi(value)
	if err != nil || !avatarPositiveGi(n) {
		return 0
	}
	return n
}

func avatarPositiveGi(size int) bool {
	return size > 0 && int64(size) <= 1<<33-1
}

func avatarAbsolutePath(value string) bool {
	return value != "/" && strings.HasPrefix(value, "/") && path.Clean(value) == value &&
		!strings.ContainsAny(value, "\x00\r\n") && !strings.Contains(value, "..")
}

type avatarTcaplusDefaults struct {
	min, max int
	bizID    int
	appID    int
	setID    int
	repo     avatarObject
}

func (s *avatarManifestState) tcaplusDefaults(cfg SpaceSceneConfig) avatarTcaplusDefaults {
	var out avatarTcaplusDefaults
	if cfg.BKRepo != nil {
		out.bizID = cfg.BKRepo.BkBizID
		out.repo = avatarObject{
			"credential_id": cfg.BKRepo.CredentialID,
			"project":       cfg.BKRepo.Project,
			"repo":          cfg.BKRepo.Repo,
		}
	}
	if cfg.TcaplusTemplate != nil {
		out.min, out.max = cfg.TcaplusTemplate.Min, cfg.TcaplusTemplate.Max
		out.appID, out.setID = int(cfg.TcaplusTemplate.AppID), int(cfg.TcaplusTemplate.SetID)
	}
	if s != nil {
		if group := s.nodes[avatarTcaplusRef]; len(group) > 0 {
			input := avatarMap(group[0]["inputConfig"])
			if zr := avatarMap(input["zone_range"]); zr != nil {
				out.min, out.max = avatarInt(zr, "min"), avatarInt(zr, "max")
			}
			if src := avatarMap(input["schema_source"]); src != nil {
				out.repo = avatarObject{}
				for _, k := range []string{"credential_id", "project", "repo"} {
					if value, ok := src[k].(string); ok {
						out.repo[k] = value
					}
				}
			}
		}
	}
	return out
}

func buildAvatarTcaplus(
	name string, b AvatarTcaplus, defaults avatarTcaplusDefaults,
) ([]avatarObject, []map[string]any, error) {
	if !b.Enabled {
		return nil, nil, nil
	}
	createTables := b.CreateMode == "schema"
	if !createTables && b.CreateMode != "" && b.CreateMode != "none" {
		return nil, nil, fmt.Errorf("无效的建表方式")
	}
	if defaults.min < 1 || defaults.max > 99999 || defaults.max < defaults.min {
		return nil, nil, fmt.Errorf("请先在空间设置中配置有效的 Tcaplus Zone ID 范围")
	}
	if b.ZoneCount < 1 || b.ZoneCount > min(20, defaults.max-defaults.min+1) {
		return nil, nil, fmt.Errorf("游戏区数量须在 1～20 之间，且不超过空间 Zone ID 范围")
	}
	bizID, bizOK := avatarID(b.BkBizID, defaults.bizID)
	appID, appOK := avatarID(b.AppID, defaults.appID)
	setID, setOK := avatarID(b.SetID, defaults.setID)
	if !bizOK || !appOK || !setOK || strings.TrimSpace(b.OMSCredentialID) == "" {
		return nil, nil, fmt.Errorf("请填写有效的业务 ID、App ID、Set ID 并选择 OMS 凭证")
	}
	in := avatarObject{
		"bk_biz_id":         bizID,
		"app_id":            appID,
		"set_id":            setID,
		"oms_credential_id": b.OMSCredentialID,
		"zone_range":        avatarObject{"min": defaults.min, "max": defaults.max},
		"create_tables":     createTables,
	}
	var variables []map[string]any
	if createTables {
		schema, def, err := buildAvatarSchemaSource(b, defaults.repo)
		if err != nil {
			return nil, nil, err
		}
		in["schema_source"], in["keep_data"] = schema, true
		variables = append(variables, def)
	}
	nodes := make([]avatarObject, 0, b.ZoneCount)
	for i := range b.ZoneCount {
		zone := avatarZoneName(name, i)
		if err := naming.ValidateComponentInstanceName(zone); err != nil {
			return nil, nil, fmt.Errorf("无效的 Tcaplus 实例名 %q", zone)
		}
		nodes = append(nodes, avatarComponent(zone, avatarTcaplusRef, "managed", in))
	}
	return nodes, variables, nil
}

func buildAvatarSchemaSource(b AvatarTcaplus, repo avatarObject) (avatarObject, avatarObject, error) {
	if !avatarVersion.MatchString(b.SchemaBranch) || !avatarVersion.MatchString(b.SchemaVersion) ||
		!avatarArtifact.MatchString(b.SchemaArtifact) || strings.Contains(b.SchemaArtifact, "..") {
		return nil, nil, fmt.Errorf("请填写有效的表结构包分支、版本和文件名")
	}
	source := avatarObject{
		"type":     avatarSourceRepo,
		"branch":   b.SchemaBranch,
		"artifact": b.SchemaArtifact,
		"version":  avatarTemplateVar(avatarSchemaVersionVar),
	}
	if len(repo) > 0 {
		for _, k := range []string{"credential_id", "project", "repo"} {
			if strings.TrimSpace(avatarText(repo, k)) == "" {
				return nil, nil, fmt.Errorf("空间 BKRepo 绑定须同时配置凭证、项目和仓库")
			}
			source[k] = repo[k]
		}
	}
	return source, avatarStringVar(avatarSchemaVersionVar, "Tcaplus 表结构包版本", b.SchemaVersion), nil
}

func avatarID(raw string, fallback int) (int, bool) {
	n := fallback
	if raw != "" {
		var err error
		n, err = strconv.Atoi(raw)
		if err != nil {
			return 0, false
		}
	}
	return n, n > 0 && int64(n) <= 1<<53-1
}

func avatarIDString(value int) string {
	if value <= 0 {
		return ""
	}
	return strconv.Itoa(value)
}

func avatarZoneName(name string, i int) string {
	if i == 0 {
		return name
	}
	return fmt.Sprintf("%s_%d", name, i+1)
}

func (s *avatarManifestState) projectTcaplus(group []avatarObject) AvatarTcaplus {
	in := avatarMap(group[0]["inputConfig"])
	out := AvatarTcaplus{
		Enabled:         true,
		ZoneCount:       len(group),
		CreateMode:      "none",
		OMSCredentialID: avatarText(in, "oms_credential_id"),
		BkBizID:         avatarIDString(avatarInt(in, "bk_biz_id")),
		AppID:           avatarIDString(avatarInt(in, "app_id")),
		SetID:           avatarIDString(avatarInt(in, "set_id")),
	}
	if avatarBool(in, "create_tables") {
		src := avatarMap(in["schema_source"])
		out.CreateMode = "schema"
		out.SchemaBranch = avatarText(src, "branch")
		out.SchemaArtifact = avatarText(src, "artifact")
		out.SchemaVersion = avatarText(src, "version")
		if out.SchemaVersion == avatarTemplateVar(avatarSchemaVersionVar) {
			if def := s.variable(avatarSchemaVersionVar); def != nil {
				out.SchemaVersion = avatarText(def, "defaultValue")
			}
		}
	}
	return out
}

func buildAvatarCLB(name, sandboxName string, b AvatarCLB) (avatarObject, error) {
	if naming.ValidateComponentInstanceName(b.SourceComponent) != nil || len(b.Rules) == 0 {
		return nil, fmt.Errorf("启用端口暴露须选择空间公共 CLB 并至少配置一条转发规则")
	}
	node := avatarComponent(name, avatarCLBRef, "reference", avatarObject{"source_component": b.SourceComponent})
	node["dependencies"] = avatarDeps(sandboxName)
	listeners, rules := make([]any, 0, len(b.Rules)), make([]any, 0, len(b.Rules))
	seen := make(map[string]bool)
	for i, r := range b.Rules {
		if r.Protocol != "TCP" && r.Protocol != "UDP" {
			return nil, fmt.Errorf("第 %d 条转发规则仅支持 TCP 或 UDP", i+1)
		}
		if r.ListenerPort < 1 || r.ListenerPort > 65535 || r.TargetPort < 1 || r.TargetPort > 65535 {
			return nil, fmt.Errorf("第 %d 条转发规则的监听端口和目标端口须在 1～65535 之间", i+1)
		}
		key := fmt.Sprintf("%s-%d", r.Protocol, r.ListenerPort)
		if seen[key] {
			return nil, fmt.Errorf("监听端口 %s 重复", key)
		}
		seen[key] = true
		listeners = append(listeners, avatarObject{"protocol": r.Protocol, "port": r.ListenerPort})
		rules = append(rules, avatarObject{
			"listener":     key,
			"backend_type": "IP",
			"backend_port": r.TargetPort,
			"backends":     fmt.Sprintf(`{{ join "," .%s.ips }}`, sandboxName),
		})
	}
	node["policies"] = avatarObject{"listeners": listeners, "rules": rules}
	return node, nil
}

func projectAvatarCLB(raw avatarObject) (AvatarCLB, string) {
	input, policies := avatarMap(raw["inputConfig"]), avatarMap(raw["policies"])
	out := AvatarCLB{Enabled: true, SourceComponent: avatarText(input, "source_component")}
	for _, entry := range avatarList(policies["listeners"]) {
		listener := avatarMap(entry)
		protocol, port := avatarText(listener, "protocol"), avatarInt(listener, "port")
		key := avatarText(listener, "name")
		if key == "" {
			key = fmt.Sprintf("%s-%d", protocol, port)
		}
		for _, rEntry := range avatarList(policies["rules"]) {
			rule := avatarMap(rEntry)
			if avatarText(rule, "listener") == key {
				out.Rules = append(out.Rules, AvatarCLBRule{
					Protocol:     protocol,
					ListenerPort: port,
					TargetPort:   avatarInt(rule, "backend_port"),
				})
			}
		}
	}
	if hasUnsupportedKeys(
		raw, "name", "componentRef", "provider", "instanceType", "inputConfig", "dependencies", "policies",
	) {
		return out, "CLB 包含场景表单未覆盖的高级字段"
	}
	return out, ""
}

func (s *avatarManifestState) variable(name string) avatarObject {
	for _, v := range s.variables {
		if avatarText(v, "name") == name {
			return v
		}
	}
	return nil
}

func avatarStringVar(name, description, value string) avatarObject {
	return avatarObject{"name": name, "description": description, "type": "string", "defaultValue": value}
}

func avatarTemplateVar(name string) string {
	return fmt.Sprintf(`{{ templateVar %q }}`, name)
}
