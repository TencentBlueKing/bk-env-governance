// Package fastflowdev provides package functionality.
package fastflowdev

import (
	"context"
	"testing"

	"github.com/shiningrush/fastflow/pkg/entity"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnsureShareDataDict(t *testing.T) {
	ins := &entity.DagInstance{}
	ensureShareDataDict(ins)
	require.NotNil(t, ins.ShareData)
	require.NotNil(t, ins.ShareData.Dict)

	ins2 := &entity.DagInstance{ShareData: &entity.ShareData{}}
	ensureShareDataDict(ins2)
	require.NotNil(t, ins2.ShareData.Dict)
}

func TestSetShareDataAny(t *testing.T) {
	ins := &entity.DagInstance{}
	require.NoError(t, setShareDataAny(ins, "k", map[string]any{"a": 1}))
	ensureShareDataDict(ins)
	raw, ok := ins.ShareData.Get("k")
	require.True(t, ok)
	assert.Contains(t, raw, `"a"`)
}

func TestLegacyShareDataAdapter_SetTypes(t *testing.T) {
	sd := &entity.ShareData{Dict: map[string]string{}}
	ad := newLegacyShareDataAdapter(sd).(*legacyShareDataAdapter)
	ctx := context.Background()

	require.NoError(t, ad.Set(ctx, "s", "hello"))
	v, ok := ad.GetString("s")
	require.True(t, ok)
	assert.Equal(t, "hello", v)

	require.NoError(t, ad.Set(ctx, "b", []byte("bytes")))
	v2, ok := ad.GetString("b")
	require.True(t, ok)
	assert.Equal(t, "bytes", v2)

	require.NoError(t, ad.Set(ctx, "n", 7))
	n, ok := ad.GetInt("n")
	require.True(t, ok)
	assert.Equal(t, 7, n)

	require.NoError(t, ad.BatchSet(ctx, map[string]interface{}{"x": 1, "y": "z"}))
	xs, _ := ad.GetString("y")
	assert.Equal(t, "z", xs)
}

func TestLegacyShareDataAdapter_NilOperator(t *testing.T) {
	ad := newLegacyShareDataAdapter(nil).(*legacyShareDataAdapter)
	_, ok := ad.Get("k")
	assert.False(t, ok)
	err := ad.Set(context.Background(), "k", "v")
	require.Error(t, err)
}

func TestEnsureShareDataOperator(t *testing.T) {
	sd := &entity.ShareData{}
	ensureShareDataOperator(sd)
	require.NotNil(t, sd.Dict)
}
