// Package model provides package functionality.
package model

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComponentInstance_CreateCommittedHelpers(t *testing.T) {
	inst := &ComponentInstance{}
	assert.False(t, inst.GetCreateCommitted())

	inst.SetCreateCommitted(true)
	assert.True(t, inst.GetCreateCommitted())

	var metadata map[string]any
	require.NoError(t, json.Unmarshal(inst.Metadata, &metadata))
	retryControl, ok := metadata["retry_control"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, true, retryControl["create_committed"])

	inst.SetCreateCommitted(false)
	assert.False(t, inst.GetCreateCommitted())
	require.NoError(t, json.Unmarshal(inst.Metadata, &metadata))
	retryControl, ok = metadata["retry_control"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, false, retryControl["create_committed"])
}

func TestComponentInstance_GetCreateCommitted_InvalidMetadataReturnsFalse(t *testing.T) {
	cases := []JSON{
		nil,
		JSON(`{}`),
		JSON(`{"retry_control":{}}`),
		JSON(`{"retry_control":{"create_committed":"true"}}`),
		JSON(`{"retry_control":"invalid"}`),
		JSON(`{"retry_control":{"create_committed":1}}`),
		JSON(`{"retry_control":{"create_committed":null}}`),
	}

	for _, metadata := range cases {
		inst := &ComponentInstance{Metadata: metadata}
		assert.False(t, inst.GetCreateCommitted())
	}
}
