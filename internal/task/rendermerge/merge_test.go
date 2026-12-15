package rendermerge

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMergeDependencyValue_nilShare(t *testing.T) {
	snap := map[string]any{"cluster_id": "BCS-1"}
	assert.Equal(t, snap, MergeDependencyValue(snap, nil))
}

func TestMergeDependencyValue_shareReplacesNonMapSnapshot(t *testing.T) {
	out := MergeDependencyValue("old", map[string]any{"a": 1})
	require.IsType(t, map[string]any{}, out)
	assert.Equal(t, 1, out.(map[string]any)["a"])
}

func TestMergeDependencyValue_preservesSnapshotKeysWhenShareIsThinner(t *testing.T) {
	snapshot := map[string]any{
		"cluster_id": "BCS-K8S-15965",
		"provider":   "system",
	}
	share := map[string]any{
		"message":     "ok",
		"received_at": "2026-01-01",
	}
	merged := MergeDependencyValue(snapshot, share).(map[string]any)
	assert.Equal(t, "BCS-K8S-15965", merged["cluster_id"])
	assert.Equal(t, "system", merged["provider"])
	assert.Equal(t, "ok", merged["message"])
	assert.Equal(t, "2026-01-01", merged["received_at"])
}

func TestMergeDependencyValue_shareOverwritesOverlappingLeaves(t *testing.T) {
	snapshot := map[string]any{"message": "old"}
	share := map[string]any{"message": "new"}
	merged := MergeDependencyValue(snapshot, share).(map[string]any)
	assert.Equal(t, "new", merged["message"])
}

func TestMergeDependencyValue_nestedMerge(t *testing.T) {
	snapshot := map[string]any{
		"meta": map[string]any{"a": 1, "b": 2},
	}
	share := map[string]any{
		"meta": map[string]any{"b": 3, "c": 4},
	}
	merged := MergeDependencyValue(snapshot, share).(map[string]any)
	meta := merged["meta"].(map[string]any)
	assert.Equal(t, 1, meta["a"])
	assert.Equal(t, 3, meta["b"])
	assert.Equal(t, 4, meta["c"])
}

func TestMergeDependencyValue_nilSnapshot(t *testing.T) {
	share := map[string]any{"x": 1}
	merged := MergeDependencyValue(nil, share)
	assert.Equal(t, share, merged)
}
