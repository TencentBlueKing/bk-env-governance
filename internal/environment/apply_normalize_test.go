package environment

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestApplyChangedBlocksUsesStableSemanticOrder(t *testing.T) {
	t.Parallel()
	existing := &model.ComponentInstance{
		DisplayName: "old",
		Description: "old",
		InputConfig: model.JSON(`{"a":1,"nested":{"x":1},"hooks":[
			{"name":"b","hookEvent":"","orderIndex":2,"templateRef":""},
			{"name":"a","hookEvent":"","orderIndex":1,"templateRef":""}
		]}`),
		Dependencies: model.JSON(`[{"component_id":"cmp-b","component_ref":"b","is_required":true}]`),
	}
	manifest := ApplyManifestComponent{
		DisplayName: "new",
		Description: "new",
		InputConfig: map[string]any{
			"nested": map[string]any{"x": float64(1)},
			"a":      float64(2),
		},
		Hooks: []ManifestHook{
			{Name: "a", OrderIndex: 1},
			{Name: "b", OrderIndex: 2},
		},
	}
	desired, err := buildApplyDesiredConfig(manifest)
	require.NoError(t, err)
	deps := model.JSON(`[{"component_id":"cmp-c","component_ref":"c","is_required":true}]`)

	require.Equal(
		t,
		[]string{"metadata", "inputConfig", "dependencies"},
		applyChangedBlocks(existing, manifest, desired, deps),
	)
}

func TestBuildApplyDesiredConfigNormalizesEmptyMapAndHookOrder(t *testing.T) {
	t.Parallel()
	first, err := buildApplyDesiredConfig(ApplyManifestComponent{
		InputConfig: map[string]any{},
		Hooks: []ManifestHook{
			{Name: "second", OrderIndex: 2},
			{Name: "first", OrderIndex: 1},
		},
	})
	require.NoError(t, err)
	second, err := buildApplyDesiredConfig(ApplyManifestComponent{
		Hooks: []ManifestHook{
			{Name: "first", OrderIndex: 1},
			{Name: "second", OrderIndex: 2},
		},
	})
	require.NoError(t, err)
	require.JSONEq(t, string(first), string(second))
}

func TestApplyChangedBlocksIgnoresDependencyComponentIDChanges(t *testing.T) {
	t.Parallel()
	existing := &model.ComponentInstance{
		InputConfig:  model.JSON(`{}`),
		Dependencies: model.JSON(`[{"component_id":"old-id","component_ref":"database","is_required":true}]`),
	}
	desired := model.JSON(`[{"component_id":"new-id","component_ref":"database","is_required":true}]`)

	require.Empty(t, applyChangedBlocks(existing, ApplyManifestComponent{}, model.JSON(`{}`), desired))
}

func TestBuildApplyDesiredConfigRecursivelyDropsEmptyMapsButKeepsArrayOrder(t *testing.T) {
	t.Parallel()
	withEmptyMaps, err := buildApplyDesiredConfig(ApplyManifestComponent{
		InputConfig: map[string]any{
			"nested": map[string]any{
				"empty": map[string]any{},
				"value": "kept",
			},
			"onlyEmpty": map[string]any{"child": map[string]any{}},
			"ordered": []any{
				map[string]any{"position": "first", "empty": map[string]any{}},
				map[string]any{"position": "second"},
			},
		},
	})
	require.NoError(t, err)
	withoutEmptyMaps, err := buildApplyDesiredConfig(ApplyManifestComponent{
		InputConfig: map[string]any{
			"nested": map[string]any{"value": "kept"},
			"ordered": []any{
				map[string]any{"position": "first"},
				map[string]any{"position": "second"},
			},
		},
	})
	require.NoError(t, err)

	require.JSONEq(t, string(withoutEmptyMaps), string(withEmptyMaps))
	require.Contains(t, string(withEmptyMaps), `"position":"first"`)
	require.Less(t,
		strings.Index(string(withEmptyMaps), `"position":"first"`),
		strings.Index(string(withEmptyMaps), `"position":"second"`),
	)
}
