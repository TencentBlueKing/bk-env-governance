// Package redact provides deep-copy redaction for CLI output and executor audit.
package redact

import (
	"fmt"
	"net/http"
	"strings"
)

// Masked 为脱敏占位值。
const Masked = "******"

// Scope selects which sensitive-key rules apply.
type Scope int

const (
	// ScopeDefault 为默认作用域：自动识别 hooks[].inputConfig 路径进入 HookInput。
	ScopeDefault Scope = iota
	// ScopeHookInput applies Hook inputConfig / InputSnapshot rules including operator.
	ScopeHookInput
)

// Options configures a redaction call.
type Options struct {
	Scope         Scope
	ExplicitPaths []string
}

// defaultSensitiveKeys is the canonicalized global sensitive key set (no operator).
var defaultSensitiveKeys = map[string]struct{}{
	"password":        {},
	"passwd":          {},
	"pwd":             {},
	"secret":          {},
	"token":           {},
	"accesstoken":     {},
	"refreshtoken":    {},
	"authorization":   {},
	"cookie":          {},
	"apikey":          {},
	"privatekey":      {},
	"clientsecret":    {},
	"setcookie":       {},
	"xapikey":         {},
	"accountpassword": {},
	"secretid":        {},
	"secretkey":       {},
	"appsecret":       {},
	"bkappsecret":     {},
	// 内部任务快照可含尚未展开的声明配置，不输出到日志。
	"ordereddeploysnapshot": {},
}

// CopyAndRedact returns a deep copy of v with sensitive values replaced by ******.
// The original value is never mutated.
func CopyAndRedact(v any, opts Options) (any, error) {
	explicit := make(map[string]struct{}, len(opts.ExplicitPaths))
	for _, p := range opts.ExplicitPaths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		explicit[canonicalizePath(p)] = struct{}{}
	}
	return copyAndRedact(v, opts.Scope, "", explicit), nil
}

// RedactText redacts sensitive key=value / JSON-ish fragments in free-form text.
// Used for stderr/APIError/warning boundaries that cannot be structured.
func RedactText(s string) string {
	if s == "" {
		return s
	}
	// Best-effort free-text masking: Bearer tokens then sensitive key=value fragments.
	out := maskBearer(s)
	return maskKVPatterns(out)
}

func maskBearer(s string) string {
	const needle = "bearer"
	var out strings.Builder
	search := 0
	for search < len(s) {
		idx := strings.Index(strings.ToLower(s[search:]), needle)
		if idx < 0 {
			out.WriteString(s[search:])
			break
		}
		idx += search
		schemeEnd := idx + len(needle)
		if idx > 0 && isOAuthBearerTokenByte(s[idx-1]) ||
			schemeEnd >= len(s) || s[schemeEnd] != ' ' {
			out.WriteString(s[search:schemeEnd])
			search = schemeEnd
			continue
		}
		start := schemeEnd
		for start < len(s) && s[start] == ' ' {
			start++
		}
		end := oauthBearerTokenEnd(s, start)
		out.WriteString(s[search:start])
		if end == start {
			search = start
			continue
		}
		out.WriteString(Masked)
		search = end
	}
	return out.String()
}

func oauthBearerTokenEnd(s string, start int) int {
	end := start
	for end < len(s) && isOAuthBearerTokenByte(s[end]) {
		end++
	}
	for end < len(s) && s[end] == '=' {
		end++
	}
	// Period is valid inside an OAuth bearer token (and JWT), but trailing periods
	// in free text are sentence punctuation and should remain visible.
	for end > start && s[end-1] == '.' {
		end--
	}
	return end
}

func isOAuthBearerTokenByte(b byte) bool {
	return b >= 'a' && b <= 'z' ||
		b >= 'A' && b <= 'Z' ||
		b >= '0' && b <= '9' ||
		b == '-' || b == '.' || b == '_' || b == '~' || b == '+' || b == '/'
}

func maskKVPatterns(s string) string {
	// Replace values for known sensitive keys in "key: value" / "key=value" fragments.
	keys := []string{
		"password", "passwd", "pwd", "secret", "token", "accesstoken", "refreshtoken",
		"authorization", "cookie", "apikey", "privatekey", "clientsecret",
		"set-cookie", "x-api-key",
		"account-password", "secret-id", "secret-key", "app-secret", "bk-app-secret",
		// stderr/APIError 自由文本中的 Hook operator=...；nonHookOperator 因边界检查不会命中。
		"operator",
	}
	out := s
	for _, k := range keys {
		out = replaceKV(out, k)
	}
	return out
}

func replaceKV(s, key string) string {
	lower := strings.ToLower(s)
	// Scan for key followed by : or =
	search := 0
	var b strings.Builder
	b.Grow(len(s))
	for {
		idx := indexCanonicalKey(lower, search, key)
		if idx < 0 {
			b.WriteString(s[search:])
			return b.String()
		}
		b.WriteString(s[search:idx])
		// find end of key token in original
		keyEnd := idx
		for keyEnd < len(s) && !isKVSep(s[keyEnd]) && s[keyEnd] != ' ' && s[keyEnd] != '\t' {
			keyEnd++
		}
		b.WriteString(s[idx:keyEnd])
		// skip spaces
		i := keyEnd
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			b.WriteByte(s[i])
			i++
		}
		if i >= len(s) || !isKVSep(s[i]) {
			search = i
			continue
		}
		b.WriteByte(s[i]) // : or =
		i++
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			b.WriteByte(s[i])
			i++
		}
		// optional quotes
		quote := byte(0)
		if i < len(s) && (s[i] == '"' || s[i] == '\'') {
			quote = s[i]
			b.WriteByte(quote)
			i++
		}
		b.WriteString(Masked)
		// skip original value
		for i < len(s) {
			if quote != 0 {
				if s[i] == quote {
					b.WriteByte(quote)
					i++
					break
				}
				i++
				continue
			}
			if s[i] == '\n' || s[i] == '\r' || s[i] == ';' {
				break
			}
			if (s[i] == ' ' || s[i] == '\t') && nextKVFragmentStarts(s, i) {
				break
			}
			i++
		}
		search = i
		lower = strings.ToLower(s) // unchanged
	}
}

func nextKVFragmentStarts(s string, whitespace int) bool {
	i := whitespace
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	start := i
	for i < len(s) && (isIdentByte(s[i]) || (s[i] >= 'A' && s[i] <= 'Z')) {
		i++
	}
	if i == start {
		return false
	}
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i < len(s) && isKVSep(s[i])
}

func isKVSep(b byte) bool {
	return b == ':' || b == '='
}

func indexCanonicalKey(lower string, start int, key string) int {
	ck := canonicalizeKey(key)
	for i := start; i < len(lower); i++ {
		// match ignoring _/-
		j := i
		k := 0
		for j < len(lower) && k < len(ck) {
			c := lower[j]
			if c == '_' || c == '-' {
				j++
				continue
			}
			if c != ck[k] {
				break
			}
			j++
			k++
		}
		if k == len(ck) {
			// boundary check
			if i > 0 && isIdentByte(lower[i-1]) {
				continue
			}
			if j < len(lower) && isIdentByte(lower[j]) {
				continue
			}
			return i
		}
	}
	return -1
}

func isIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

func copyAndRedact(v any, scope Scope, path string, explicit map[string]struct{}) any {
	switch x := v.(type) {
	case nil:
		return nil
	case map[string]any:
		return copyMap(x, scope, path, explicit)
	case map[string]string:
		m := make(map[string]any, len(x))
		for k, val := range x {
			m[k] = val
		}
		return copyMap(m, scope, path, explicit)
	case http.Header:
		return copyHeader(x, scope, path, explicit)
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			childPath := joinPath(path, fmt.Sprintf("%d", i))
			out[i] = copyAndRedact(item, scopeForIndex(scope, path), childPath, explicit)
		}
		return out
	case []map[string]any:
		out := make([]any, len(x))
		for i, item := range x {
			childPath := joinPath(path, fmt.Sprintf("%d", i))
			out[i] = copyAndRedact(item, scopeForIndex(scope, path), childPath, explicit)
		}
		return out
	default:
		return x
	}
}

func copyHeader(h http.Header, scope Scope, path string, explicit map[string]struct{}) http.Header {
	out := make(http.Header, len(h))
	for k, vals := range h {
		childPath := joinPath(path, k)
		if shouldRedactKey(k, scope, childPath, explicit) {
			cp := make([]string, len(vals))
			for i := range vals {
				cp[i] = Masked
			}
			out[k] = cp
			continue
		}
		cp := make([]string, len(vals))
		copy(cp, vals)
		out[k] = cp
	}
	return out
}

func copyMap(m map[string]any, scope Scope, path string, explicit map[string]struct{}) map[string]any {
	out := make(map[string]any, len(m))
	for k, val := range m {
		childPath := joinPath(path, k)
		childScope := scopeForKey(scope, path, k)

		// key-value row model: [{key:"Authorization", value:"..."}]
		if isKVRow(m) && canonicalizeKey(k) == "value" {
			if rowKey, ok := m["key"].(string); ok && shouldRedactKey(rowKey, childScope, joinPath(path, rowKey), explicit) {
				out[k] = Masked
				continue
			}
		}

		if shouldRedactKey(k, childScope, childPath, explicit) {
			out[k] = Masked
			continue
		}
		out[k] = copyAndRedact(val, childScope, childPath, explicit)
	}
	return out
}

func isKVRow(m map[string]any) bool {
	_, hasKey := m["key"]
	_, hasValue := m["value"]
	return hasKey && hasValue && len(m) <= 3
}

func scopeForKey(scope Scope, parentPath, key string) Scope {
	if scope == ScopeHookInput {
		return ScopeHookInput
	}
	ck := canonicalizeKey(key)
	pp := canonicalizePath(parentPath)
	// hooks[].inputConfig
	if ck == "inputconfig" && (strings.HasSuffix(pp, "hooks") || strings.Contains(pp, "hooks.")) {
		return ScopeHookInput
	}
	return scope
}

func scopeForIndex(scope Scope, parentPath string) Scope {
	return scope
}

func shouldRedactKey(key string, scope Scope, path string, explicit map[string]struct{}) bool {
	ck := canonicalizeKey(key)
	cp := canonicalizePath(path)
	if _, ok := explicit[cp]; ok {
		return true
	}
	// Explicit path may point at leaf key only via full path.
	for p := range explicit {
		if p == cp || strings.HasSuffix(cp, "."+p) || p == ck {
			// Only exact full path or trailing match for dotted explicit paths
			if p == cp {
				return true
			}
		}
	}
	if _, ok := defaultSensitiveKeys[ck]; ok {
		return true
	}
	if ck == "operator" && scope == ScopeHookInput {
		return true
	}
	return false
}

func canonicalizeKey(key string) string {
	var b strings.Builder
	b.Grow(len(key))
	for _, r := range strings.ToLower(key) {
		if r == '_' || r == '-' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func canonicalizePath(path string) string {
	if path == "" {
		return ""
	}
	parts := strings.Split(path, ".")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		// keep numeric indices as-is for path matching of ExplicitPaths which typically omit them
		if isAllDigits(p) {
			out = append(out, p)
			continue
		}
		out = append(out, canonicalizeKey(p))
	}
	return strings.Join(out, ".")
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func joinPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

// SafeErrorMessage returns a display-safe error string.
func SafeErrorMessage(err error) string {
	if err == nil {
		return ""
	}
	return RedactText(err.Error())
}
