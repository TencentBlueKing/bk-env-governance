// Package plugin provides package functionality.
package plugin

import (
	"encoding/json"
	"fmt"
)

const hiddenBkBizIDFieldSchemaJSON = `{
  "type": "integer",
  "title": "",
  "description": "",
  "ui:component": { "disabled": true },
  "ui:props": { "visible": false },
  "ui:reactions": [
    {
      "lifetime": "init",
      "then": {
        "state": {
          "value": "{{ $context.bkBizId }}"
        }
      }
    }
  ]
}`

const hiddenStringFieldSchemaJSON = `{
  "type": "string",
  "title": "",
  "description": "",
  "ui:component": { "disabled": true },
  "ui:props": { "visible": false }
}`

// MustSchema parses a JSON Schema document from raw JSON.
// It panics if the input is invalid, so schema literals fail at init/test time.
func MustSchema(raw string) map[string]any {
	var schema map[string]any
	if err := json.Unmarshal([]byte(raw), &schema); err != nil {
		panic(fmt.Sprintf("invalid schema JSON: %v", err))
	}
	return schema
}

func withTitleDescription(raw, title, description string) map[string]any {
	schema := MustSchema(raw)
	schema["title"] = title
	schema["description"] = description
	return schema
}

// HiddenBkBizIDField 返回通过 $context.bkBizId 自动注入的隐藏业务字段定义。
func HiddenBkBizIDField(title, description string) map[string]any {
	return withTitleDescription(hiddenBkBizIDFieldSchemaJSON, title, description)
}

// HiddenStringField 返回隐藏的字符串字段定义，适合承接前序组件输出的内部标识。
func HiddenStringField(title, description string) map[string]any {
	return withTitleDescription(hiddenStringFieldSchemaJSON, title, description)
}
