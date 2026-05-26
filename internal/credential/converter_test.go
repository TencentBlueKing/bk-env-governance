// Package credential provides package functionality.
package credential

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestConvertModelToProto_Nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, ConvertModelToProto(nil))
}

func TestConvertModelToProto_WithOptionalTimestamps(t *testing.T) {
	t.Parallel()
	exp := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	used := time.Date(2025, 2, 3, 4, 5, 6, 0, time.UTC)
	m := &model.Credential{
		SpaceID: "s1",
		Name:    "n",
		Scope:   model.CredentialScope{Type: "space"},
	}
	m.ID = 10
	m.ExpiresAt = &exp
	m.LastUsedAt = &used
	out := ConvertModelToProto(m)
	require.NotNil(t, out)
	assert.NotNil(t, out.ExpiresAt)
	assert.NotNil(t, out.LastUsedAt)
}

func TestConvertScopeToProto_Nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, ConvertScopeToProto(nil))
}

func TestConvertScopeFromProto_Nil(t *testing.T) {
	t.Parallel()
	s := ConvertScopeFromProto(nil)
	assert.Equal(t, "space", s.Type)
}

func TestConvertRotationToProto_Nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, ConvertRotationToProto(nil))
}

func TestConvertRotationToProto_AndFromProto_RoundTrip(t *testing.T) {
	t.Parallel()
	last := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	next := time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)
	m := &model.CredentialRotation{
		Enabled:          true,
		IntervalDays:     7,
		NotifyBeforeDays: 2,
		LastRotatedAt:    &last,
		NextRotationAt:   &next,
	}
	p := ConvertRotationToProto(m)
	require.NotNil(t, p)
	assert.NotNil(t, p.LastRotatedAt)
	assert.NotNil(t, p.NextRotationAt)
	back := ConvertRotationFromProto(p)
	assert.True(t, back.Enabled)
	assert.Equal(t, 7, back.IntervalDays)
	require.NotNil(t, back.LastRotatedAt)
	require.NotNil(t, back.NextRotationAt)
}

func TestConvertRotationFromProto_Nil(t *testing.T) {
	t.Parallel()
	r := ConvertRotationFromProto(nil)
	assert.False(t, r.Enabled)
}

func TestConvertCredentialTypeToProto_Nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, ConvertCredentialTypeToProto(nil))
}

func TestConvertCredentialTypeToProto_InvalidSchemaJSON(t *testing.T) {
	t.Parallel()
	ct := &model.CredentialType{Code: "c", Name: "n", Schema: []byte(`not-json`)}
	ct.ID = 1
	out := ConvertCredentialTypeToProto(ct)
	require.NotNil(t, out)
	assert.Nil(t, out.Schema)
}

func TestConvertCredentialTypeToProto_ValidSchema(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(map[string]interface{}{"type": "object"})
	require.NoError(t, err)
	ct := &model.CredentialType{Code: "c", Name: "n", Schema: raw}
	ct.ID = 2
	out := ConvertCredentialTypeToProto(ct)
	require.NotNil(t, out)
	assert.NotNil(t, out.Schema)
}

func TestConvertUsageLogToProto_Nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, ConvertUsageLogToProto(nil))
}

func TestConvertReferenceToProto(t *testing.T) {
	t.Parallel()
	ref := ConvertReferenceToProto("component", "rid", "rname", "eid", "ename")
	require.NotNil(t, ref)
	assert.Equal(t, "component", ref.ResourceType)
	assert.Equal(t, "rid", ref.ResourceId)
	assert.Equal(t, "rname", ref.ResourceName)
	assert.Equal(t, "eid", ref.EnvironmentId)
	assert.Equal(t, "ename", ref.EnvironmentName)
}

func TestParseID_Invalid(t *testing.T) {
	t.Parallel()
	_, err := ParseID("abc")
	assert.Error(t, err)
	_, err = ParseID("0")
	assert.Error(t, err)
}

func TestParseID_Valid(t *testing.T) {
	t.Parallel()
	id, err := ParseID("42")
	require.NoError(t, err)
	assert.Equal(t, uint64(42), id)
}

func TestStructToMap_Nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, StructToMap(nil))
}

func TestMapToStruct_Nil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, MapToStruct(nil))
}

func TestMapToStruct_InvalidValueReturnsNil(t *testing.T) {
	t.Parallel()
	// structpb.NewStruct rejects e.g. []interface{} with invalid element types in some cases;
	// use a channel value which is not supported.
	s := MapToStruct(map[string]interface{}{"ch": make(chan int)})
	assert.Nil(t, s)
}

func TestStructToMap_RoundTrip(t *testing.T) {
	t.Parallel()
	st, err := structpb.NewStruct(map[string]interface{}{"k": "v"})
	require.NoError(t, err)
	m := StructToMap(st)
	assert.Equal(t, "v", m["k"])
}
