package template

// InputPropertySchemas extracts per-field JSON Schema fragments from a hook template InputSchema.
// Supports:
//   - Standard JSON Schema object: { "type": "object", "properties": { ... }, "required": [...] }
//   - Legacy flat map: { "fieldName": { "type": "string", "required": true }, ... }
func InputPropertySchemas(inputSchema map[string]any) map[string]map[string]any {
	if inputSchema == nil {
		return nil
	}
	if t, _ := inputSchema["type"].(string); t == "object" {
		if props, ok := inputSchema["properties"].(map[string]any); ok {
			out := make(map[string]map[string]any, len(props))
			for k, v := range props {
				if sm, ok := v.(map[string]any); ok {
					out[k] = sm
				}
			}
			return out
		}
	}
	out := make(map[string]map[string]any)
	for k, v := range inputSchema {
		if k == "type" || k == "properties" || k == "required" || k == "title" || k == "description" {
			continue
		}
		if sm, ok := v.(map[string]any); ok {
			out[k] = sm
		}
	}
	return out
}

// InputRequiredKeys returns the set of required input property names.
// Prefers JSON Schema root "required" array; otherwise uses legacy per-field "required": true.
func InputRequiredKeys(inputSchema map[string]any, fieldSchemas map[string]map[string]any) map[string]bool {
	out := make(map[string]bool)
	if inputSchema != nil {
		if arr, ok := inputSchema["required"].([]any); ok {
			for _, x := range arr {
				if s, ok := x.(string); ok {
					out[s] = true
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	for field, schema := range fieldSchemas {
		if r, ok := schema["required"].(bool); ok && r {
			out[field] = true
		}
	}
	return out
}
