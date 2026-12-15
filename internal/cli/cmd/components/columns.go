// Package components provides CLI commands for component instances and templates.
package components

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/Tencent/bk-env-governance/internal/cli/printer"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

func componentTableColumns() []printer.Column {
	return []printer.Column{
		{Field: "componentId", Header: "COMPONENT ID", Width: 0, Format: ""},
		{Field: "name", Header: "NAME", Width: 0, Format: ""},
		{Field: "displayName", Header: "DISPLAY NAME", Width: 0, Format: ""},
		{Field: "category", Header: "CATEGORY", Width: 0, Format: ""},
		{Field: "status", Header: "STATUS", Width: 0, Format: "status"},
		{Field: "hookCount", Header: "HOOKS", Width: 0, Format: ""},
		{Field: "healthStatus", Header: "HEALTH", Width: 0, Format: "status"},
		{Field: "componentType", Header: "TYPE", Width: 0, Format: ""},
	}
}

func componentWideColumns() []printer.Column {
	return []printer.Column{
		{Field: "templateId", Header: "TEMPLATE ID", Width: 0, Format: ""},
		{Field: "provider", Header: "PROVIDER", Width: 0, Format: ""},
		{Field: "instanceType", Header: "INSTANCE TYPE", Width: 0, Format: ""},
	}
}

func componentDescribeSections() []printer.DescribeSection {
	return []printer.DescribeSection{
		{
			Title: "Basic Info",
			Fields: []printer.DescribeField{
				{Label: "Component ID", Field: "componentId", Format: ""},
				{Label: "Name", Field: "name", Format: ""},
				{Label: "Display Name", Field: "displayName", Format: ""},
				{Label: "Category", Field: "category", Format: ""},
				{Label: "Component Type", Field: "componentType", Format: ""},
				{Label: "Provider", Field: "provider", Format: ""},
				{Label: "Instance Type", Field: "instanceType", Format: ""},
				{Label: "Status", Field: "status", Format: "status"},
				{Label: "Health Status", Field: "healthStatus", Format: "status"},
				{Label: "Created", Field: "createdAt", Format: "age"},
			},
		},
		{
			Title: "Config",
			Fields: []printer.DescribeField{
				{Label: "Template ID", Field: "templateId", Format: ""},
				{Label: "Template Version", Field: "templateVersion", Format: ""},
			},
		},
	}
}

// formatLifecycleHooksSection renders hooks grouped by hookEvent, ordered by orderIndex.
// FR-005: each item shows name/hookEvent/templateRef/required/timeoutSeconds/retryCount/inputConfig,
// plus templateVersion when non-empty. name 是稳定标识；不再输出 displayName。
// inputConfig is redacted via pkg/redact.
func formatLifecycleHooksSection(comp map[string]interface{}) string {
	raw, ok := comp["hooks"]
	if !ok || raw == nil {
		return "<none>"
	}
	hooks, ok := raw.([]interface{})
	if !ok || len(hooks) == 0 {
		return "<none>"
	}

	type hookRow struct {
		name            string
		event           string
		orderIndex      int
		templateRef     string
		templateVersion string
		required        bool
		timeoutSeconds  int
		retryCount      int
		inputConfig     map[string]any
	}
	rows := make([]hookRow, 0, len(hooks))
	for _, item := range hooks {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		event, _ := m["hookEvent"].(string)
		tpl, _ := m["templateRef"].(string)
		tplVer, _ := m["templateVersion"].(string)
		row := hookRow{
			name:            name,
			event:           event,
			orderIndex:      intField(m, "orderIndex"),
			templateRef:     tpl,
			templateVersion: tplVer,
			required:        boolField(m, "required"),
			timeoutSeconds:  intField(m, "timeoutSeconds"),
			retryCount:      intField(m, "retryCount"),
		}
		if ic, ok := m["inputConfig"].(map[string]interface{}); ok && ic != nil {
			safe, err := redact.CopyAndRedact(map[string]any{
				"hooks": []any{map[string]any{"inputConfig": ic}},
			}, redact.Options{Scope: redact.ScopeDefault})
			if err == nil {
				if sm, ok := safe.(map[string]any); ok {
					if hs, ok := sm["hooks"].([]any); ok && len(hs) > 0 {
						if hm, ok := hs[0].(map[string]any); ok {
							if redacted, ok := hm["inputConfig"].(map[string]any); ok {
								row.inputConfig = redacted
							}
						}
					}
				}
			}
			if row.inputConfig == nil {
				row.inputConfig = map[string]any{}
			}
		} else {
			row.inputConfig = map[string]any{}
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return "<none>"
	}

	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].event != rows[j].event {
			return rows[i].event < rows[j].event
		}
		return rows[i].orderIndex < rows[j].orderIndex
	})

	var b strings.Builder
	currentEvent := ""
	for _, row := range rows {
		if row.event != currentEvent {
			if currentEvent != "" {
				b.WriteByte('\n')
			}
			fmt.Fprintf(&b, "  %s:\n", row.event)
			currentEvent = row.event
		}
		fmt.Fprintf(&b, "    - name: %s\n", row.name)
		fmt.Fprintf(&b, "      orderIndex: %d\n", row.orderIndex)
		fmt.Fprintf(&b, "      templateRef: %s\n", row.templateRef)
		if row.templateVersion != "" {
			fmt.Fprintf(&b, "      templateVersion: %s\n", row.templateVersion)
		}
		fmt.Fprintf(&b, "      required: %t\n", row.required)
		fmt.Fprintf(&b, "      timeoutSeconds: %d\n", row.timeoutSeconds)
		fmt.Fprintf(&b, "      retryCount: %d\n", row.retryCount)
		fmt.Fprintf(&b, "      inputConfig:\n")
		icYAML, err := yaml.Marshal(row.inputConfig)
		if err != nil {
			fmt.Fprintf(&b, "        <unrenderable>\n")
			continue
		}
		for _, line := range strings.Split(strings.TrimRight(string(icYAML), "\n"), "\n") {
			b.WriteString("        ")
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func intField(m map[string]interface{}, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int32:
		return int(v)
	case int64:
		return int(v)
	default:
		return 0
	}
}

func boolField(m map[string]interface{}, key string) bool {
	v, _ := m[key].(bool)
	return v
}
