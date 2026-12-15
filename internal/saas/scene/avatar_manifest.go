package scene

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// ErrInvalidAvatarManifest 表示版本索引内容不完整或与用户选中的坐标不一致。
var ErrInvalidAvatarManifest = errors.New("版本索引无效")

var avatarSegmentRegexp = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// AvatarManifest 是 avatar2 归档到 BKRepo 的版本索引，各交付方式可组合。
type AvatarManifest struct {
	BkBizID    int          `json:"bk_biz_id"`
	Branch     string       `json:"branch"`
	Version    string       `json:"version"`
	Remark     string       `json:"remark"`
	GitCommit  string       `json:"git_commit"`
	PipelineID string       `json:"pipeline_id"`
	BuildID    string       `json:"build_id"`
	BuildNum   string       `json:"build_num"`
	CreatedAt  string       `json:"created_at"`
	Tcaplus    *TcaplusInfo `json:"tcaplus,omitempty"`
	Package    *PackageInfo `json:"package,omitempty"`
	Image      *ImageInfo   `json:"image,omitempty"`
}

// TcaplusInfo 描述业务仓库中的表结构包。
type TcaplusInfo struct {
	Artifact   string `json:"artifact"`
	SHA256     string `json:"sha256"`
	TableCount int    `json:"table_count"`
	BkRepoPath string `json:"bkrepo_path"`
}

// PackageInfo 包含业务包文件和可选的 CFS 版本目录。
type PackageInfo struct {
	PackMode  string            `json:"pack_mode"`
	Artifacts []PackageArtifact `json:"artifacts"`
	CFSPath   string            `json:"cfs_path"`
}

// PackageArtifact 描述单个业务包文件。
type PackageArtifact struct {
	Name       string `json:"name"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
	BkRepoPath string `json:"bkrepo_path"`
}

// ImageInfo 描述业务镜像及其构建来源。
type ImageInfo struct {
	URL       string `json:"url"`
	BaseImage string `json:"base_image,omitempty"`
	Digest    string `json:"digest,omitempty"`
	TargetDir string `json:"target_dir,omitempty"`
}

// ValidateAvatarSegment 校验 avatar2 分支名或版本号路径段是否合法。
func ValidateAvatarSegment(name, value string) error {
	if value == "" || value == "." || value == ".." || !avatarSegmentRegexp.MatchString(value) ||
		strings.ContainsAny(value, "/\\\x00") {
		return fmt.Errorf("%w: %s 格式无效", ErrInvalidAvatarManifest, name)
	}
	return nil
}

// ParseAndValidateAvatarManifest 解析 manifest.json 原文并核对其坐标与交付路径归属。
func ParseAndValidateAvatarManifest(raw []byte, biz int, branch, version string) (*AvatarManifest, error) {
	if biz <= 0 {
		return nil, fmt.Errorf("%w: 业务 ID 无效", ErrInvalidAvatarManifest)
	}
	if err := ValidateAvatarSegment("branch", branch); err != nil {
		return nil, err
	}
	if err := ValidateAvatarSegment("version", version); err != nil {
		return nil, err
	}
	var m AvatarManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("%w: JSON 格式错误", ErrInvalidAvatarManifest)
	}
	if m.BkBizID != biz || m.Branch != branch || m.Version != version {
		return nil, fmt.Errorf("%w: 业务、分支或版本与所选构建不一致", ErrInvalidAvatarManifest)
	}
	versionDir := path.Join(strconv.Itoa(biz), branch, version)
	if err := validateAvatarDeliveryPaths(&m, versionDir); err != nil {
		return nil, err
	}
	return &m, nil
}

func validateAvatarDeliveryPaths(m *AvatarManifest, versionDir string) error {
	if t := m.Tcaplus; t != nil {
		if !validAvatarFileName(t.Artifact) || t.BkRepoPath != path.Join("/tcaplus", versionDir, t.Artifact) {
			return fmt.Errorf("%w: 表结构包不属于所选构建", ErrInvalidAvatarManifest)
		}
	}
	if p := m.Package; p != nil {
		for _, artifact := range p.Artifacts {
			expected := path.Join("/packages", versionDir, artifact.Name)
			if !validAvatarFileName(artifact.Name) || (artifact.BkRepoPath != "" && artifact.BkRepoPath != expected) {
				return fmt.Errorf("%w: 业务包不属于所选构建", ErrInvalidAvatarManifest)
			}
		}
		if p.CFSPath != "" && (!path.IsAbs(p.CFSPath) || path.Clean(p.CFSPath) != p.CFSPath ||
			!strings.HasSuffix(p.CFSPath, "/"+m.Branch+"/"+m.Version)) {
			return fmt.Errorf("%w: CFS 路径与构建不匹配", ErrInvalidAvatarManifest)
		}
	}
	return nil
}

func validAvatarFileName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00")
}
