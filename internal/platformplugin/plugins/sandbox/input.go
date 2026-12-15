package sandbox

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/api/resource"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// 由 EnrichConfig 注入的隐藏字段：仅在单次调用内有效，不落库、不出现在表单。
const (
	keySpaceID       = "bkenv_space_id"
	keyEnvironmentID = "bkenv_environment_id"
	keyComponentID   = "bkenv_component_id"
	keyComponentName = "bkenv_component_name"
	keyOperator      = "bkenv_operator"
	keyBizID         = "bkenv_biz_id"
)

const (
	// maxVolumeNameLen 卷名 / 数据盘名长度上限，保证派生的 PVC 名称不超过 63 字符。
	maxVolumeNameLen = 20
	// minDiskBytes 磁盘最小 1Gi。
	minDiskBytes = 1 << 30
)

// reservedVolumeNames 渲染时插件内部使用的卷名，用户不可占用。
var reservedVolumeNames = []string{volumeState, "rootdisk"}

var dnsLabelPattern = regexp.MustCompile(`^[a-z]([-a-z0-9]*[a-z0-9])?$`)

// resourceSpec 实例规格。
type resourceSpec struct {
	CPU    int64  `json:"cpu"`
	Memory string `json:"memory"`
}

// 镜像更新策略：keep 仅原地重启保留根盘；reset 逐台重建实例并用新镜像重置根盘。
const (
	imagePolicyKeep  = "keep"
	imagePolicyReset = "reset"
)

// rootDiskSpec 根盘配置。
type rootDiskSpec struct {
	Size           string `json:"size"`
	RetainOnDelete bool   `json:"retain_on_delete"`
}

// dataDiskSpec ext4 数据盘配置。
type dataDiskSpec struct {
	Name      string `json:"name"`
	MountPath string `json:"mount_path"`
	Size      string `json:"size"`
}

// volumeSpec 共享包存储（NFS / CFS）挂载配置。
type volumeSpec struct {
	Name      string `json:"name"`
	NFS       string `json:"nfs"`
	MountPath string `json:"mount_path"`
	ReadOnly  bool   `json:"read_only"`
}

// managedConfig managed 实例的基础配置（inputConfig）。
//
// 不含集群、命名空间、节点选择器等底层字段：集群层面信息完全在平台内部管理，不对用户暴露。
type managedConfig struct {
	Replicas              int          `json:"replicas"`
	Runtime               string       `json:"runtime"`
	Spec                  resourceSpec `json:"spec"`
	Image                 string       `json:"image"`
	ImagePullCredentialID string       `json:"image_pull_credential_id"`
	// ImageUpdatePolicy 修改 image 时的生效方式（keep / reset），影响实例重建、IP 与资产，属实例级策略。
	ImageUpdatePolicy string         `json:"image_update_policy"`
	RootDisk          rootDiskSpec   `json:"root_disk"`
	DataDisks         []dataDiskSpec `json:"data_disks"`
	Volumes           []volumeSpec   `json:"volumes"`
}

// nfsTarget 解析后的 NFS 地址。
type nfsTarget struct {
	Server string
	Path   string
}

// parseManagedConfig 解析并校验 managed 配置，补齐默认值。基础镜像不做仓库白名单限制。
func parseManagedConfig(raw map[string]any) (*managedConfig, error) {
	var cfg managedConfig
	if err := types.ParseConfig(raw, &cfg); err != nil {
		return nil, err
	}
	cfg.Image = strings.TrimSpace(cfg.Image)
	cfg.ImagePullCredentialID = strings.TrimSpace(cfg.ImagePullCredentialID)
	cfg.Runtime = strings.TrimSpace(cfg.Runtime)
	if cfg.Runtime == "" {
		cfg.Runtime = pluginconfig.SandboxRuntime
	}
	cfg.ImageUpdatePolicy = strings.TrimSpace(cfg.ImageUpdatePolicy)
	if cfg.ImageUpdatePolicy == "" {
		cfg.ImageUpdatePolicy = imagePolicyKeep
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (c *managedConfig) validate() error {
	if c.Replicas < 1 || c.Replicas > pluginconfig.SandboxMaxReplicas {
		return types.ErrValidation("replicas", fmt.Sprintf("实例数量须在 1～%d 之间", pluginconfig.SandboxMaxReplicas))
	}
	if c.Runtime != pluginconfig.SandboxRuntime {
		return types.ErrValidation("runtime", fmt.Sprintf("仅支持运行时 [%s]", pluginconfig.SandboxRuntime))
	}
	if c.Spec.CPU < 1 {
		return types.ErrValidation("spec.cpu", "CPU 核数须为正整数")
	}
	if _, err := positiveQuantity(c.Spec.Memory, 1); err != nil {
		return types.ErrValidation("spec.memory", err.Error())
	}
	if c.Image == "" {
		return types.ErrValidation("image", "基础镜像不能为空")
	}
	if p := c.ImageUpdatePolicy; p != imagePolicyKeep && p != imagePolicyReset {
		return types.ErrValidation("image_update_policy",
			fmt.Sprintf("仅支持 %s 或 %s（当前 %q）", imagePolicyKeep, imagePolicyReset, p))
	}
	if _, err := positiveQuantity(c.RootDisk.Size, minDiskBytes); err != nil {
		return types.ErrValidation("root_disk.size", err.Error())
	}
	return c.validateMounts()
}

// validateMounts 校验数据盘与包存储卷：名称合法且互不冲突，挂载路径为绝对路径且互不重复。
func (c *managedConfig) validateMounts() error {
	names := make(map[string]struct{}, len(c.DataDisks)+len(c.Volumes))
	mountPaths := make(map[string]struct{}, len(c.DataDisks)+len(c.Volumes))
	checkCommon := func(field, name, mountPath string) error {
		if err := validateVolumeName(name); err != nil {
			return types.ErrValidation(field+".name", err.Error())
		}
		if _, dup := names[name]; dup {
			return types.ErrValidation(field+".name", fmt.Sprintf("名称 %q 重复", name))
		}
		names[name] = struct{}{}
		cleaned := path.Clean(strings.TrimSpace(mountPath))
		if !strings.HasPrefix(cleaned, "/") || cleaned == "/" {
			return types.ErrValidation(field+".mount_path", "挂载路径须为根目录以外的绝对路径")
		}
		if _, dup := mountPaths[cleaned]; dup {
			return types.ErrValidation(field+".mount_path", fmt.Sprintf("挂载路径 %q 重复", cleaned))
		}
		mountPaths[cleaned] = struct{}{}
		return nil
	}

	for i, disk := range c.DataDisks {
		field := fmt.Sprintf("data_disks[%d]", i)
		if err := checkCommon(field, disk.Name, disk.MountPath); err != nil {
			return err
		}
		if _, err := positiveQuantity(disk.Size, minDiskBytes); err != nil {
			return types.ErrValidation(field+".size", err.Error())
		}
	}
	for i, vol := range c.Volumes {
		field := fmt.Sprintf("volumes[%d]", i)
		if err := checkCommon(field, vol.Name, vol.MountPath); err != nil {
			return err
		}
		if _, err := parseNFS(vol.NFS); err != nil {
			return types.ErrValidation(field+".nfs", err.Error())
		}
	}
	return nil
}

func validateVolumeName(name string) error {
	if len(name) == 0 || len(name) > maxVolumeNameLen || !dnsLabelPattern.MatchString(name) {
		return fmt.Errorf("须为 1～%d 位小写字母、数字或中划线，且以字母开头", maxVolumeNameLen)
	}
	if slices.Contains(reservedVolumeNames, name) {
		return fmt.Errorf("%q 为平台保留名称", name)
	}
	return nil
}

// positiveQuantity 解析 K8s 资源量并要求不小于 minBytes。
func positiveQuantity(value string, minBytes int64) (resource.Quantity, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return resource.Quantity{}, fmt.Errorf("不能为空")
	}
	q, err := resource.ParseQuantity(value)
	if err != nil {
		return resource.Quantity{}, fmt.Errorf("格式非法（示例：64Gi）")
	}
	if q.Value() < minBytes {
		return resource.Quantity{}, fmt.Errorf("不能小于 %s", resource.NewQuantity(minBytes, resource.BinarySI).String())
	}
	return q, nil
}

// parseNFS 解析 "server:/path" 形式的 NFS 地址。
func parseNFS(value string) (nfsTarget, error) {
	value = strings.TrimSpace(value)
	server, exportPath, ok := strings.Cut(value, ":")
	server = strings.TrimSpace(server)
	exportPath = strings.TrimSpace(exportPath)
	if !ok || server == "" || !strings.HasPrefix(exportPath, "/") {
		return nfsTarget{}, fmt.Errorf("NFS 地址须为 server:/path 形式")
	}
	if strings.ContainsAny(server, " /") {
		return nfsTarget{}, fmt.Errorf("NFS 服务地址非法")
	}
	return nfsTarget{Server: server, Path: exportPath}, nil
}

// stringValue 读取字符串配置值（去除首尾空白）。
func stringValue(config map[string]any, key string) string {
	if config == nil {
		return ""
	}
	s, _ := config[key].(string)
	return strings.TrimSpace(s)
}

// sanitizeName 将业务 ID 规整为 DNS-1123 label 片段：小写，非法字符替换为中划线，去除首尾中划线。
func sanitizeName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
			continue
		}
		b.WriteRune('-')
	}
	return strings.Trim(b.String(), "-")
}
