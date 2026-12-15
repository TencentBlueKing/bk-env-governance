package configsetref

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// 配置集文件与展开大小限制，来自 gRPC 单消息 4 MiB 的默认上限。
const (
	MaxFiles          = 64
	MaxFileBytes      = 512 * 1024
	MaxConfigSetBytes = 2 * 1024 * 1024
	MaxExpandedBytes  = 2 * 1024 * 1024
	maxDescriptionLen = 512
	maxGroupLen       = 64
)

// Digest 返回正文 SHA256（十六进制小写）。
func Digest(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

// NormalizeFiles 校验配置集文件约束并计算摘要，返回填好 SHA256 的文件列表与总字节数。
// 平台不改写正文。
func NormalizeFiles(files []model.ConfigSetFile) (model.ConfigSetFiles, int, error) {
	if len(files) == 0 {
		return nil, 0, fmt.Errorf("配置集至少包含一个文件")
	}
	if len(files) > MaxFiles {
		return nil, 0, fmt.Errorf("配置集最多包含 %d 个文件，当前 %d 个", MaxFiles, len(files))
	}
	out := make(model.ConfigSetFiles, 0, len(files))
	seen := make(map[string]struct{}, len(files))
	total := 0
	for _, f := range files {
		if !FileNamePattern.MatchString(f.Name) {
			return nil, 0, fmt.Errorf("文件名 %q 不合法：须匹配 %s", f.Name, FileNamePattern.String())
		}
		if _, dup := seen[f.Name]; dup {
			return nil, 0, fmt.Errorf("文件名 %q 重复", f.Name)
		}
		seen[f.Name] = struct{}{}
		if !utf8.ValidString(f.Content) || strings.ContainsRune(f.Content, 0) {
			return nil, 0, fmt.Errorf("文件 %s 须为合法 UTF-8 纯文本且不能包含空字节", f.Name)
		}
		if len(f.Content) > MaxFileBytes {
			return nil, 0, fmt.Errorf("文件 %s 大小 %d 字节，超过单文件上限 %d 字节", f.Name, len(f.Content), MaxFileBytes)
		}
		if Mentions(f.Content) {
			return nil, 0, fmt.Errorf("文件 %s 正文不能使用 %s（不支持嵌套引用）", f.Name, FuncName)
		}
		if len([]rune(f.Description)) > maxDescriptionLen {
			return nil, 0, fmt.Errorf("文件 %s 描述超过 %d 个字符", f.Name, maxDescriptionLen)
		}
		group := strings.TrimSpace(f.Group)
		if len([]rune(group)) > maxGroupLen {
			return nil, 0, fmt.Errorf("文件 %s 分组名称超过 %d 个字符", f.Name, maxGroupLen)
		}
		total += len(f.Content)
		out = append(out, model.ConfigSetFile{
			Name: f.Name, Content: f.Content, SHA256: Digest(f.Content), Description: f.Description, Group: group,
		})
	}
	if total > MaxConfigSetBytes {
		return nil, 0, fmt.Errorf("配置集总大小 %d 字节，超过上限 %d 字节", total, MaxConfigSetBytes)
	}
	return out, total, nil
}

// FileChange 两个版本间单个文件的变化。Op 为 added / modified / removed。
type FileChange struct {
	Op         string `json:"op"`
	Name       string `json:"name"`
	FromSHA256 string `json:"from_sha256,omitempty"`
	ToSHA256   string `json:"to_sha256,omitempty"`
}

// 文件变化类型。
const (
	FileAdded    = "added"
	FileModified = "modified"
	FileRemoved  = "removed"
)

// DiffFiles 比较两个版本的文件（按文件名与摘要），返回按文件名排序的变化列表。
// 只改文件描述不计为正文变化。
func DiffFiles(from, to model.ConfigSetFiles) []FileChange {
	prev := make(map[string]model.ConfigSetFile, len(from))
	for _, f := range from {
		prev[f.Name] = f
	}
	var changes []FileChange
	next := make(map[string]struct{}, len(to))
	for _, f := range to {
		next[f.Name] = struct{}{}
		old, ok := prev[f.Name]
		switch {
		case !ok:
			changes = append(changes, FileChange{Op: FileAdded, Name: f.Name, ToSHA256: f.SHA256})
		case old.SHA256 != f.SHA256:
			changes = append(changes, FileChange{
				Op: FileModified, Name: f.Name, FromSHA256: old.SHA256, ToSHA256: f.SHA256,
			})
		}
	}
	for _, f := range from {
		if _, ok := next[f.Name]; !ok {
			changes = append(changes, FileChange{Op: FileRemoved, Name: f.Name, FromSHA256: f.SHA256})
		}
	}
	sortChanges(changes)
	return changes
}

// SameFiles 判断两组文件的文件名、正文、描述、分组与顺序是否完全一致。
func SameFiles(a, b model.ConfigSetFiles) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].SHA256 != b[i].SHA256 ||
			a[i].Description != b[i].Description || a[i].Group != b[i].Group {
			return false
		}
	}
	return true
}

func sortChanges(changes []FileChange) {
	for i := 1; i < len(changes); i++ {
		for j := i; j > 0 && changes[j].Name < changes[j-1].Name; j-- {
			changes[j], changes[j-1] = changes[j-1], changes[j]
		}
	}
}
