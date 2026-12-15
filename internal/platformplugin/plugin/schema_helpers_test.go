package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMustSchema_ValidJSON_ReturnsSchema(t *testing.T) {
	schema := MustSchema(`{
		"type": "object",
		"required": ["name"],
		"properties": {
			"name": { "type": "string", "title": "名称" }
		}
	}`)

	assert.Equal(t, "object", schema["type"])
	required, ok := schema["required"].([]any)
	require.True(t, ok)
	assert.Equal(t, []any{"name"}, required)

	props, ok := schema["properties"].(map[string]any)
	require.True(t, ok)
	name, ok := props["name"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "string", name["type"])
	assert.Equal(t, "名称", name["title"])
}

func TestMustSchema_InvalidJSON_Panics(t *testing.T) {
	assert.Panics(t, func() {
		MustSchema(`{invalid`)
	})
}

func TestHiddenBkBizIDField_SetsTitleAndInjectReaction(t *testing.T) {
	field := HiddenBkBizIDField("业务ID", "蓝鲸业务 ID")

	assert.Equal(t, "integer", field["type"])
	assert.Equal(t, "业务ID", field["title"])
	assert.Equal(t, "蓝鲸业务 ID", field["description"])

	uiProps, ok := field["ui:props"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, uiProps["visible"])

	reactions, ok := field["ui:reactions"].([]any)
	require.True(t, ok)
	require.Len(t, reactions, 1)

	reaction, ok := reactions[0].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "init", reaction["lifetime"])

	then, ok := reaction["then"].(map[string]any)
	require.True(t, ok)
	state, ok := then["state"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "{{ $context.bkBizId }}", state["value"])
}

func TestHiddenStringField_SetsTitleAndHidesField(t *testing.T) {
	field := HiddenStringField("申请单 ID", "bk-hcm 申请单 ID")

	assert.Equal(t, "string", field["type"])
	assert.Equal(t, "申请单 ID", field["title"])
	assert.Equal(t, "bk-hcm 申请单 ID", field["description"])

	uiComponent, ok := field["ui:component"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, uiComponent["disabled"])

	uiProps, ok := field["ui:props"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, uiProps["visible"])
	assert.NotContains(t, field, "ui:reactions")
}
