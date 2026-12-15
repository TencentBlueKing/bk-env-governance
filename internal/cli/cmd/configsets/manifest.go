// Package configsets provides CLI commands for space configsets (配置集).
package configsets

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// KindConfigSet 配置集声明的 kind。
const KindConfigSet = "ConfigSet"

// Manifest 配置集声明文件：
//
//	kind: ConfigSet
//	metadata:
//	  name: kingswar-game
//	  displayName: 轻舟D-游戏服脚本
//	  description: ...
//	memo: 变更说明
//	files:
//	  - name: start.sh
//	    file: ./scripts/start.sh   # 相对声明文件所在目录
//	  - name: avatar.env
//	    content: |
//	      ...
type Manifest struct {
	Kind     string           `yaml:"kind"`
	Metadata ManifestMetadata `yaml:"metadata"`
	Memo     string           `yaml:"memo"`
	Files    []ManifestFile   `yaml:"files"`
}

// ManifestMetadata 配置集元数据。
type ManifestMetadata struct {
	Name        string `yaml:"name"`
	DisplayName string `yaml:"displayName"`
	Description string `yaml:"description"`
}

// ManifestFile 配置集文件：content 与 file 二选一。
type ManifestFile struct {
	Name        string  `yaml:"name"`
	Content     *string `yaml:"content"`
	File        string  `yaml:"file"`
	Description string  `yaml:"description"`
}

// ResolvedFile 已读取正文的文件。
type ResolvedFile struct {
	Name        string
	Content     string
	Description string
}

// ManifestKind 读取 YAML 文档的 kind，用于 apply 选择资源入口。
func ManifestKind(content string) string {
	var head struct {
		Kind string `yaml:"kind"`
	}
	if err := yaml.Unmarshal([]byte(content), &head); err != nil {
		return ""
	}
	return head.Kind
}

// ParseManifest 解析配置集声明并读取本地文件正文；baseDir 为声明文件所在目录（stdin 时为当前目录）。
func ParseManifest(content, baseDir string) (*Manifest, []ResolvedFile, error) {
	var m Manifest
	dec := yaml.NewDecoder(strings.NewReader(content))
	dec.KnownFields(true)
	if err := dec.Decode(&m); err != nil {
		return nil, nil, fmt.Errorf("parsing configset manifest: %w", err)
	}
	if m.Kind != KindConfigSet {
		return nil, nil, fmt.Errorf("manifest kind must be %q, got %q", KindConfigSet, m.Kind)
	}
	if strings.TrimSpace(m.Metadata.Name) == "" {
		return nil, nil, fmt.Errorf("metadata.name is required")
	}
	if len(m.Files) == 0 {
		return nil, nil, fmt.Errorf("files must not be empty")
	}
	files := make([]ResolvedFile, 0, len(m.Files))
	for i, f := range m.Files {
		if strings.TrimSpace(f.Name) == "" {
			return nil, nil, fmt.Errorf("files[%d].name is required", i)
		}
		if (f.Content == nil) == (f.File == "") {
			return nil, nil, fmt.Errorf("files[%d] (%s): exactly one of content or file must be set", i, f.Name)
		}
		body := ""
		if f.Content != nil {
			body = *f.Content
		} else {
			path := f.File
			if !filepath.IsAbs(path) {
				path = filepath.Join(baseDir, path)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, nil, fmt.Errorf("files[%d] (%s): reading %s: %w", i, f.Name, f.File, err)
			}
			body = string(data)
		}
		files = append(files, ResolvedFile{Name: f.Name, Content: body, Description: f.Description})
	}
	return &m, files, nil
}
