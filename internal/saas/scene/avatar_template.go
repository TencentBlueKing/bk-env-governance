package scene

import (
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"

	"gopkg.in/yaml.v3"
)

// StandardAvatarTemplate 是 SaaS 翻译层读取和写入的平台环境模板字段。
type StandardAvatarTemplate struct {
	Name, DisplayName, Version, Description, ManifestYaml string
	Enabled                                               bool
	Variables                                             []map[string]any
}

// AvatarTemplateBlueprint 是 Avatar 场景表单与平台标准环境模板之间的精简契约。
type AvatarTemplateBlueprint struct {
	Name             string          `json:"name"`
	DisplayName      string          `json:"displayName"`
	Version          string          `json:"version"`
	Description      string          `json:"description"`
	Enabled          bool            `json:"enabled"`
	Sandbox          AvatarSandbox   `json:"sandbox"`
	Tcaplus          AvatarTcaplus   `json:"tcaplus"`
	CLB              AvatarCLB       `json:"clb"`
	BinaryApp        AvatarBinaryApp `json:"binaryApp"`
	ExtraComponents  []string        `json:"extraComponents,omitempty"`
	UnmappedWarnings []string        `json:"unmappedWarnings,omitempty"`
}

// AvatarSandbox 描述沙箱实例规格，容量字段使用 GiB。
type AvatarSandbox struct {
	Replicas              int              `json:"replicas"`
	CPU                   int              `json:"cpu"`
	Memory                int              `json:"memory"`
	RootDiskSize          int              `json:"rootDiskSize"`
	DataDisks             []AvatarDataDisk `json:"dataDisks"`
	Image                 string           `json:"image"`
	ImageUpdatePolicy     string           `json:"imageUpdatePolicy"`
	ImagePullCredentialID string           `json:"imagePullCredentialId"`
}

// AvatarDataDisk 描述数据盘容量及可选挂载信息。
type AvatarDataDisk struct {
	Size      int    `json:"size"`
	Name      string `json:"name,omitempty"`
	MountPath string `json:"mountPath,omitempty"`
}

// AvatarTcaplus 描述托管区的分配与表结构来源。
type AvatarTcaplus struct {
	Enabled         bool   `json:"enabled"`
	ZoneCount       int    `json:"zoneCount"`
	CreateMode      string `json:"createMode"`
	BkBizID         string `json:"bkBizId"`
	AppID           string `json:"appId"`
	SetID           string `json:"setId"`
	OMSCredentialID string `json:"omsCredentialId"`
	SchemaBranch    string `json:"schemaBranch"`
	SchemaVersion   string `json:"schemaVersion"`
	SchemaArtifact  string `json:"schemaArtifact"`
}

// AvatarCLB 描述空间公共 CLB 的引用与环境级端口规则。
type AvatarCLB struct {
	Enabled         bool            `json:"enabled"`
	SourceComponent string          `json:"sourceComponent"`
	Rules           []AvatarCLBRule `json:"rules"`
}

// AvatarCLBRule 描述一组固定的监听端口和后端端口。
type AvatarCLBRule struct {
	Protocol     string `json:"protocol"`
	ListenerPort int    `json:"listenerPort"`
	TargetPort   int    `json:"targetPort"`
}

// AvatarBinaryApp 描述游戏应用的制品、配置文件及部署脚本。
type AvatarBinaryApp struct {
	PackageSource        string             `json:"packageSource"`
	PackageVersion       string             `json:"packageVersion"`
	BKRepoFileSourceCode string             `json:"bkrepoFileSourceCode"`
	BKRepoPath           string             `json:"bkrepoPath"`
	CFSIP                string             `json:"cfsIp"`
	CFSSubFolder         string             `json:"cfsSubFolder"`
	TargetDir            string             `json:"targetDir"`
	ConfigFiles          []AvatarConfigFile `json:"configFiles"`
	Scripts              AvatarScripts      `json:"scripts"`
}

// AvatarConfigFile 描述下发到沙箱载体的单个配置文件（直接对应 binary_app.config_templates）。
type AvatarConfigFile struct {
	TargetPath string `json:"targetPath"`
	Content    string `json:"content,omitempty"`
}

// AvatarScripts 描述应用脚本正文或同一配置集内的文件名。
type AvatarScripts struct {
	Deploy       string `json:"deploy"`
	Start        string `json:"start"`
	Stop         string `json:"stop"`
	Reload       string `json:"reload"`
	ConfigSetRef string `json:"configSetRef,omitempty"`
}

type avatarObject = map[string]any

const (
	avatarSandboxRef  = "sandbox"
	avatarTcaplusRef  = "tcaplus"
	avatarCLBRef      = "clb"
	avatarAppRef      = "binary-app"
	avatarSourceImage = "image"
	avatarSourceCFS   = "cfs"
	avatarSourceRepo  = "bkrepo"
	avatarImageReset  = "reset"
)

var avatarSegments = []string{"resources", "components", "applications"}
var avatarKindSegment = map[string]string{
	avatarSandboxRef: "resources",
	avatarTcaplusRef: "components",
	avatarCLBRef:     "components",
	avatarAppRef:     "applications",
}

type avatarManifestState struct {
	root      avatarObject
	blueprint AvatarTemplateBlueprint
	nodes     map[string][]avatarObject
	variables []map[string]any
}

// BuildStandardTemplateFromAvatar 将 Avatar 场景蓝图翻译为标准平台 Environment v2 模板。
// 若更新已有模板且其中包含非场景托管组件或无法无损映射的高级配置，则拒绝保存并引导切回标准编辑。
func BuildStandardTemplateFromAvatar(
	b AvatarTemplateBlueprint, cfg SpaceSceneConfig, previous *StandardAvatarTemplate,
) (StandardAvatarTemplate, error) {
	var out StandardAvatarTemplate
	if err := validateAvatarMetadata(b); err != nil {
		return out, err
	}

	var prevState *avatarManifestState
	if previous != nil {
		var err error
		prevState, err = readAvatarManifest(*previous)
		if err != nil {
			return out, err
		}
		if len(prevState.blueprint.ExtraComponents) > 0 || len(prevState.blueprint.UnmappedWarnings) > 0 {
			return out, fmt.Errorf("该模板包含场景表单无法编辑的高级配置或其他组件，请切换为标准编辑")
		}
	}

	sandboxName := prevState.existingName(avatarSandboxRef, "sandbox")
	tcaplusName := prevState.existingName(avatarTcaplusRef, "tcaplus")
	clbName := prevState.existingName(avatarCLBRef, "clb")
	appName := prevState.existingName(avatarAppRef, "binary_app")

	sb := b.Sandbox
	if sb.ImagePullCredentialID == "" {
		sb.ImagePullCredentialID = cfg.ImagePullCredentialID
	}
	if sb.ImageUpdatePolicy == "" {
		sb.ImageUpdatePolicy = "keep"
		if b.BinaryApp.PackageSource == avatarSourceImage {
			sb.ImageUpdatePolicy = avatarImageReset
		}
	}
	if b.BinaryApp.PackageSource == avatarSourceImage && sb.ImageUpdatePolicy != avatarImageReset {
		return out, fmt.Errorf("镜像制品要求沙箱镜像更新策略为重置根盘")
	}

	sandboxNode, err := buildAvatarSandbox(sandboxName, sb)
	if err != nil {
		return out, err
	}
	tcaplusNodes, variables, err := buildAvatarTcaplus(tcaplusName, b.Tcaplus, prevState.tcaplusDefaults(cfg))
	if err != nil {
		return out, err
	}
	var clbNodes []avatarObject
	if b.CLB.Enabled {
		clbNode, clbErr := buildAvatarCLB(clbName, sandboxName, b.CLB)
		if clbErr != nil {
			return out, clbErr
		}
		clbNodes = []avatarObject{clbNode}
	}
	zoneNames := make([]string, 0, len(tcaplusNodes))
	for _, z := range tcaplusNodes {
		zoneNames = append(zoneNames, avatarText(z, "name"))
	}
	appNode, err := buildAvatarApp(appName, sandboxName, b.Version, zoneNames, b.BinaryApp)
	if err != nil {
		return out, err
	}

	root := avatarObject{
		"version":      "2",
		"kind":         "Environment",
		"metadata":     avatarObject{},
		"resources":    []any{sandboxNode},
		"applications": []any{appNode},
	}
	components := make([]any, 0, len(tcaplusNodes)+len(clbNodes))
	for _, n := range tcaplusNodes {
		components = append(components, n)
	}
	for _, n := range clbNodes {
		components = append(components, n)
	}
	if len(components) > 0 {
		root["components"] = components
	}

	content, err := yaml.Marshal(root)
	if err != nil {
		return out, fmt.Errorf("序列化环境模板失败: %w", err)
	}
	if len(content) > 4<<20 {
		return out, fmt.Errorf("环境模板不能超过 4 MiB")
	}
	return StandardAvatarTemplate{
		Name:         b.Name,
		DisplayName:  b.DisplayName,
		Version:      b.Version,
		Description:  b.Description,
		Enabled:      b.Enabled,
		ManifestYaml: string(content),
		Variables:    variables,
	}, nil
}

// ParseStandardTemplateToAvatar 将平台标准 Environment v2 模板反向解析为 Avatar 场景蓝图。
func ParseStandardTemplateToAvatar(template StandardAvatarTemplate) (AvatarTemplateBlueprint, error) {
	state, err := readAvatarManifest(template)
	if err != nil {
		return AvatarTemplateBlueprint{}, err
	}
	return state.blueprint, nil
}

func readAvatarManifest(template StandardAvatarTemplate) (*avatarManifestState, error) {
	if len(template.ManifestYaml) > 4<<20 {
		return nil, fmt.Errorf("环境模板不能超过 4 MiB")
	}
	state := &avatarManifestState{
		blueprint: AvatarTemplateBlueprint{
			Name:        template.Name,
			DisplayName: template.DisplayName,
			Version:     template.Version,
			Description: template.Description,
			Enabled:     template.Enabled,
			Tcaplus:     AvatarTcaplus{CreateMode: "none"},
		},
		nodes:     make(map[string][]avatarObject),
		variables: template.Variables,
	}
	decoder := yaml.NewDecoder(strings.NewReader(template.ManifestYaml))
	if err := decoder.Decode(&state.root); err != nil {
		return nil, fmt.Errorf("无法读取环境模板，请切换为标准编辑检查 YAML")
	}
	var trailing yaml.Node
	version := state.root["version"]
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) ||
		(version != "2" && version != 2) || state.root["kind"] != "Environment" {
		return nil, fmt.Errorf("场景表单仅支持单文档 Environment v2 模板，请切换为标准编辑")
	}
	state.findComponents()
	state.projectComponents()
	return state, nil
}

func (s *avatarManifestState) existingName(kind, fallback string) string {
	if s != nil {
		if group := s.nodes[kind]; len(group) > 0 {
			if n := avatarText(group[0], "name"); n != "" {
				return n
			}
		}
	}
	return fallback
}

func (s *avatarManifestState) findComponents() {
	for _, segment := range avatarSegments {
		for _, raw := range avatarList(s.root[segment]) {
			item := avatarMap(raw)
			ref, name := avatarText(item, "componentRef"), avatarText(item, "name")
			group := s.nodes[ref]
			if avatarKindSegment[ref] == segment && (len(group) == 0 || isAvatarZoneReplica(ref, item, group)) {
				s.nodes[ref] = append(group, item)
				continue
			}
			s.blueprint.ExtraComponents = append(s.blueprint.ExtraComponents, name)
			if avatarKindSegment[ref] != "" {
				s.warn(ref + "：包含多个同类型组件或位于非标准分段")
			}
		}
	}
}

func (s *avatarManifestState) projectComponents() {
	if len(s.nodes[avatarSandboxRef]) == 0 {
		s.warn("缺少沙箱实例组件")
	} else {
		sb := s.nodes[avatarSandboxRef][0]
		s.blueprint.Sandbox = projectAvatarSandbox(sb)
		if hasUnsupportedKeys(sb, "name", "componentRef", "provider", "instanceType", "inputConfig") {
			s.warn("沙箱包含场景表单未覆盖的高级字段")
		}
	}
	if len(s.nodes[avatarAppRef]) == 0 {
		s.warn("缺少游戏应用组件")
	} else {
		app := s.nodes[avatarAppRef][0]
		s.blueprint.BinaryApp = projectAvatarApp(app)
		if hasUnsupportedKeys(app, "name", "componentRef", "provider", "instanceType", "inputConfig", "dependencies") {
			s.warn("游戏应用包含场景表单未覆盖的高级字段")
		}
	}
	if group := s.nodes[avatarTcaplusRef]; len(group) > 0 {
		s.blueprint.Tcaplus = s.projectTcaplus(group)
	}
	if group := s.nodes[avatarCLBRef]; len(group) > 0 {
		clb, warn := projectAvatarCLB(group[0])
		s.blueprint.CLB = clb
		if warn != "" {
			s.warn(warn)
		}
	}
	for _, v := range s.variables {
		if avatarText(v, "name") != avatarSchemaVersionVar {
			s.warn("包含自定义模板参数：" + avatarText(v, "name"))
		}
	}
}

func (s *avatarManifestState) warn(msg string) {
	s.blueprint.UnmappedWarnings = append(s.blueprint.UnmappedWarnings, msg)
}

func hasUnsupportedKeys(m avatarObject, allowed ...string) bool {
	set := make(map[string]bool, len(allowed))
	for _, k := range allowed {
		set[k] = true
	}
	for k := range m {
		if !set[k] {
			return true
		}
	}
	return false
}

func isAvatarZoneReplica(ref string, item avatarObject, group []avatarObject) bool {
	if ref != avatarTcaplusRef {
		return false
	}
	first := group[0]
	if avatarText(item, "name") != avatarZoneName(avatarText(first, "name"), len(group)) || len(item) != len(first) {
		return false
	}
	for k, value := range first {
		if got, ok := item[k]; !ok || (k != "name" && !reflect.DeepEqual(got, value)) {
			return false
		}
	}
	return true
}

func avatarMap(v any) avatarObject {
	out, _ := v.(map[string]any)
	return out
}

func avatarList(v any) []any {
	out, _ := v.([]any)
	return out
}

func avatarText(m avatarObject, field string) string {
	out, _ := m[field].(string)
	return out
}

func avatarInt(m avatarObject, field string) int {
	out, _ := m[field].(int)
	return out
}

func avatarBool(m avatarObject, field string) bool {
	out, _ := m[field].(bool)
	return out
}

func avatarComponent(name, ref, instance string, input avatarObject) avatarObject {
	return avatarObject{
		"name": name, "componentRef": ref, "provider": "system", "instanceType": instance, "inputConfig": input,
	}
}

func avatarDeps(names ...string) []any {
	deps := make([]any, 0, len(names))
	for _, name := range names {
		deps = append(deps, avatarObject{"componentRef": name, "isRequired": true})
	}
	return deps
}

func avatarAddText(m avatarObject, field, value string) {
	if value != "" {
		m[field] = value
	}
}
