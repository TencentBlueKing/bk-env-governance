package spec

import (
	"regexp"
	"strings"
)

// VersionPlaceholder 路径中的版本占位符，发布时替换为 package.version。
const VersionPlaceholder = "{version}"

var versionPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// RenderVersion 将 s 中的 {version} 替换为 version。
func RenderVersion(s, version string) string {
	return strings.ReplaceAll(s, VersionPlaceholder, version)
}

// ValidVersion 判断已渲染的包版本是否合法：仅字母、数字与 . _ -。
func ValidVersion(version string) bool {
	return versionPattern.MatchString(version)
}

func hasTemplateRef(s string) bool {
	return strings.Contains(s, "{{")
}
