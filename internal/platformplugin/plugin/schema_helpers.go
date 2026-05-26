// Package plugin provides package functionality.
package plugin

// HiddenBkBizIDField 返回通过 $context.bkBizId 自动注入的隐藏业务字段定义。
func HiddenBkBizIDField(title, description string) map[string]interface{} {
	return map[string]interface{}{
		"type":        "integer",
		"title":       title,
		"description": description,
		"ui:component": map[string]interface{}{
			"disabled": true,
		},
		"ui:props": map[string]interface{}{
			"visible": false,
		},
		"ui:reactions": []map[string]interface{}{
			{
				"lifetime": "init",
				"then": map[string]interface{}{
					"state": map[string]interface{}{
						"value": "{{ $context.bkBizId }}",
					},
				},
			},
		},
	}
}
