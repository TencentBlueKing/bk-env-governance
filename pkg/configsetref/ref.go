// Package configsetref 实现配置集引用 {{ configSetFile "<配置集名>/<文件名>" }} 的解析、文件约束校验、
// 按版本展开、configset_refs 生成与组件配置中的引用收集。
//
// 本包通过调用方传入的 Source 接口读取配置集，自身不访问数据库；平台插件不感知配置集，
// 运行时模板引擎也不注册 configSetFile 函数，未展开的引用会在渲染时报错。
package configsetref

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// FuncName 引用函数名。
const FuncName = "configSetFile"

var (
	// exactPattern 字段值去除首尾空白后须恰好是一个引用表达式。
	exactPattern = regexp.MustCompile(`^\{\{-?\s*configSetFile\s+"([^"]*)"\s*-?\}\}$`)
	// mentionPattern 判断字符串是否以模板动作调用了 configSetFile（含管道等写法）。
	mentionPattern = regexp.MustCompile(`\{\{[^}]*\bconfigSetFile\b`)

	// ConfigSetNamePattern 配置集名称：kebab-case，小写字母或数字开头结尾，最长 128 个字符。
	ConfigSetNamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,126}[a-z0-9])?$`)
	// FileNamePattern 配置集文件名。
	FileNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
)

// Ref 指向配置集中的一个文件。
type Ref struct {
	ConfigSet string
	File      string
}

// String 返回 <配置集名>/<文件名>。
func (r Ref) String() string {
	return r.ConfigSet + "/" + r.File
}

// Expression 返回引用表达式。
func (r Ref) Expression() string {
	return fmt.Sprintf(`{{ %s %q }}`, FuncName, r.String())
}

// Mentions 判断字符串是否包含 configSetFile 模板调用。
func Mentions(s string) bool {
	return strings.Contains(s, FuncName) && mentionPattern.MatchString(s)
}

// Parse 解析字段值：不含引用返回 ok=false；去除首尾空白后恰好是一个合法引用返回 ok=true；
// 字段中混有其他文本或路径不合法时返回错误。
func Parse(s string) (Ref, bool, error) {
	if !Mentions(s) {
		return Ref{}, false, nil
	}
	m := exactPattern.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Ref{}, false, fmt.Errorf(
			`%s 引用须独占整个字段并写为 {{ %s "<配置集名>/<文件名>" }}，不能与其他文本混写`,
			FuncName, FuncName)
	}
	configset, file, found := strings.Cut(m[1], "/")
	if !found {
		return Ref{}, false, fmt.Errorf("%s 引用路径 %q 须为 <配置集名>/<文件名>", FuncName, m[1])
	}
	if !ConfigSetNamePattern.MatchString(configset) {
		return Ref{}, false, fmt.Errorf("%s 引用的配置集名 %q 不合法（须为 kebab-case）", FuncName, configset)
	}
	if !FileNamePattern.MatchString(file) {
		return Ref{}, false, fmt.Errorf("%s 引用的文件名 %q 不合法", FuncName, file)
	}
	return Ref{ConfigSet: configset, File: file}, true, nil
}

// Collect 递归收集值中所有合法引用（去重、按配置集名与文件名排序），不合法的引用忽略。
// 用于引用关系扫描：与展开不同，扫描覆盖 policies 与 hooks，以保守地保护被提及的配置集。
func Collect(v any) []Ref {
	seen := map[Ref]struct{}{}
	walkStrings(v, func(s string) {
		if ref, ok, err := Parse(s); err == nil && ok {
			seen[ref] = struct{}{}
		}
	})
	refs := make([]Ref, 0, len(seen))
	for ref := range seen {
		refs = append(refs, ref)
	}
	sortRefs(refs)
	return refs
}

// Contains 判断值中任意层级的字符串是否含有 configSetFile 调用（含不合法写法）。
func Contains(v any) bool {
	found := false
	walkStrings(v, func(s string) {
		if !found && Mentions(s) {
			found = true
		}
	})
	return found
}

func walkStrings(v any, fn func(string)) {
	switch t := v.(type) {
	case string:
		fn(t)
	case map[string]any:
		for _, item := range t {
			walkStrings(item, fn)
		}
	case []any:
		for _, item := range t {
			walkStrings(item, fn)
		}
	}
}

func sortRefs(refs []Ref) {
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].ConfigSet != refs[j].ConfigSet {
			return refs[i].ConfigSet < refs[j].ConfigSet
		}
		return refs[i].File < refs[j].File
	})
}
