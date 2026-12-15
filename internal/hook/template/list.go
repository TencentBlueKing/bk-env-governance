package template

import (
	"sort"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ListForComponent returns hook templates visible for a host component type, optionally filtered by hook event.
// Global templates (ComponentType == "") are always included; component-specific templates from the matching
// bucket override global entries with the same name.
func (r *Registry) ListForComponent(componentType, hookEvent string) []model.HookTemplate {
	r.mu.RLock()
	defer r.mu.RUnlock()

	byName := make(map[string]model.HookTemplate, len(r.global)+4)
	for n, t := range r.global {
		byName[n] = t
	}
	if componentType != "" {
		if comp, ok := r.component[componentType]; ok {
			for n, t := range comp {
				byName[n] = t
			}
		}
	}

	out := make([]model.HookTemplate, 0, len(byName))
	for _, tpl := range byName {
		if tpl.ComponentType != "" && componentType != "" && tpl.ComponentType != componentType {
			continue
		}
		if hookEvent != "" && !supportsEvent(tpl, hookEvent) {
			continue
		}
		out = append(out, tpl)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
