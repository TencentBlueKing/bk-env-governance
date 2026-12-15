// Package rendermerge merges frozen render_data snapshots with runtime ShareData
// for template rendering, without dropping snapshot-only keys (e.g. cluster_id
// from desired config when the step output JSON is thinner).
package rendermerge

// MergeDependencyValue merges a frozen snapshot branch with a runtime share branch
// for one dependency key (e.g. "cluster").
//
// Rules:
//   - If share is nil, snapshot is returned unchanged.
//   - If both snapshot and share decode as object maps, keys are merged recursively;
//     for the same key, nested merge applies; new keys from share are added;
//     keys only present in snapshot are preserved.
//   - If share is not an object map, share replaces the branch entirely (matches
//     previous "runtime wins" behavior for scalar / non-JSON outputs).
func MergeDependencyValue(snapshot any, share any) any {
	if share == nil {
		return snapshot
	}
	shareMap, okShare := asStringAnyMap(share)
	snapMap, okSnap := asStringAnyMap(snapshot)
	if okShare && okSnap {
		out := make(map[string]any, len(snapMap)+len(shareMap))
		for k, v := range snapMap {
			out[k] = v
		}
		for k, v := range shareMap {
			if bv, ok := out[k]; ok {
				out[k] = MergeDependencyValue(bv, v)
			} else {
				out[k] = v
			}
		}
		return out
	}
	return share
}

func asStringAnyMap(v any) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	return m, ok
}
