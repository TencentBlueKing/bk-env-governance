package executor

import (
	"fmt"
	"net/http"
	"strings"
)

// applyRequestHeaders merges caller headers into req.
// Supported shapes:
//   - map[string]any: legacy key → value
//   - []any: slice of objects with "key"/"name" and "value" (bkui-form bfArray 行模型)
func applyRequestHeaders(req *http.Request, headers any) {
	if headers == nil {
		return
	}
	switch h := headers.(type) {
	case map[string]any:
		for k, v := range h {
			k = strings.TrimSpace(k)
			if k == "" {
				continue
			}
			req.Header.Set(k, fmt.Sprintf("%v", v))
		}
	case []any:
		for _, row := range h {
			m, ok := row.(map[string]any)
			if !ok {
				continue
			}
			key := headerRowKey(m)
			if key == "" {
				continue
			}
			req.Header.Set(key, fmt.Sprintf("%v", m["value"]))
		}
	}
}

func headerRowKey(m map[string]any) string {
	if k, ok := m["key"]; ok {
		if s := strings.TrimSpace(fmt.Sprint(k)); s != "" {
			return s
		}
	}
	if k, ok := m["name"]; ok {
		if s := strings.TrimSpace(fmt.Sprint(k)); s != "" {
			return s
		}
	}
	return ""
}
