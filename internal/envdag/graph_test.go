package envdag_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/envdag"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestBuild_ReferencesAndCarrier(t *testing.T) {
	// AC-001：app_svr 引用 mysql_main，clb_main 规则引用 app_svr 运行端点 → mysql_main → app_svr → clb_main
	g := envdag.Build([]envdag.Node{
		{Name: "clb_main", Config: map[string]any{
			"region": "gz",
			"policies": map[string]any{"rules": []any{
				map[string]any{"listener": "HTTP-80", "backends": "{{ .app_svr.instance_ids }}"},
			}},
		}},
		{Name: "app_svr", Config: map[string]any{
			"carrier": map[string]any{"type": "cvm", "name": "cvm_group"},
			"db_host": "{{ .mysql_main.host }}:{{ .mysql_main.port }}",
			"hooks":   []any{map[string]any{"inputConfig": map[string]any{"url": "{{ .clb_main.vip }}"}}},
		}},
		{Name: "mysql_main", Config: map[string]any{"name": "{{ .unknown.x }}"}},
		{Name: "cvm_group", Config: map[string]any{}},
	})
	assert.Equal(t, []string{"app_svr"}, g.Upstreams("clb_main"))
	assert.ElementsMatch(t, []string{"cvm_group", "mysql_main"}, g.Upstreams("app_svr"))
	assert.Empty(t, g.Upstreams("mysql_main"))

	levels, err := g.Levels()
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"cvm_group", "mysql_main"}, {"app_svr"}, {"clb_main"}}, levels)
}

func TestBuild_CycleRejected(t *testing.T) {
	// AC-002：app_web 引用 clb_main，clb_main 规则引用 app_web → 成环
	g := envdag.Build([]envdag.Node{
		{Name: "app_web", Config: map[string]any{"values": "lb: {{ .clb_main.load_balancer_id }}"}},
		{Name: "clb_main", Config: map[string]any{"policies": map[string]any{"rules": []any{
			map[string]any{"backends": "{{ .app_web.service_endpoints }}"},
		}}}},
	})
	err := g.Validate()
	var cycle *envdag.CycleError
	require.True(t, errors.As(err, &cycle))
	assert.Len(t, cycle.Path, 3)
	assert.Equal(t, cycle.Path[0], cycle.Path[2])
	assert.ElementsMatch(t, []string{"app_web", "clb_main"}, cycle.Path[:2])
	assert.Contains(t, err.Error(), "→")

	_, err = g.Levels()
	require.Error(t, err)
}

func TestBuild_ExplicitAndReferenceCycle(t *testing.T) {
	// app 显式依赖 clb，clb 规则引用 app：单看任一类边都无环，合并后成环
	g := envdag.Build([]envdag.Node{
		{Name: "app", Dependencies: []string{"clb"}},
		{Name: "clb", Config: map[string]any{"policies": map[string]any{"rules": []any{
			map[string]any{"backends": "{{ .app.instance_ids }}"},
		}}}},
	})
	var cycle *envdag.CycleError
	require.True(t, errors.As(g.Validate(), &cycle))
	assert.ElementsMatch(t, []string{"app", "clb"}, cycle.Path[:2])

	// 配置引用自身不产生边，显式依赖自身视为成环
	g = envdag.Build([]envdag.Node{{Name: "a", Config: map[string]any{"x": "{{ .a.y }}"}}})
	require.NoError(t, g.Validate())
	g = envdag.Build([]envdag.Node{{Name: "a", Dependencies: []string{"a"}}})
	require.True(t, errors.As(g.Validate(), &cycle))
	assert.Equal(t, []string{"a", "a"}, cycle.Path)
}

func TestFromInstances_DependenciesAndPendingRemove(t *testing.T) {
	instances := []*model.ComponentInstance{
		{ComponentID: "c-a", Name: "a", InputConfig: model.JSON(`{"x":"{{ .b.y }}"}`),
			Dependencies: model.JSON(`[{"component_id":"c-c"},{"component_ref":"b"},{"component_id":"c-space","component_ref":"shared"}]`)},
		{ComponentID: "c-b", Name: "b", InputConfig: model.JSON(`{}`)},
		{ComponentID: "c-c", Name: "c", DesiredConfig: model.JSON(`{"w":"{{ .gone.v }}"}`)},
		{ComponentID: "c-gone", Name: "gone", HasPendingChanges: true, PendingChangeType: model.PendingChangeTypeRemove},
	}
	g := envdag.FromInstances(instances)
	require.NoError(t, g.Validate())
	assert.Equal(t, []string{"c", "b"}, g.Upstreams("a"))
	assert.Empty(t, g.Upstreams("c"))
	assert.NotContains(t, g.Names(), "gone")
	assert.True(t, envdag.HasUpstreams(instances[0]))
	assert.False(t, envdag.HasUpstreams(instances[1]))
}

func TestBuild_Performance(t *testing.T) {
	// AC-005：100 个节点、300 条引用时 DAG 构建与环检测 < 10ms
	nodes := make([]envdag.Node, 100)
	for i := range nodes {
		config := map[string]any{}
		for j := 1; j <= 3; j++ {
			if up := i - j; up >= 0 {
				config[fmt.Sprintf("ref%d", j)] = fmt.Sprintf("{{ .node%d.output }}", up)
			} else {
				config[fmt.Sprintf("ref%d", j)] = fmt.Sprintf("{{ .node%d.output }}", 99-j)
			}
		}
		nodes[i] = envdag.Node{Name: fmt.Sprintf("node%d", i), Config: config}
	}
	// 去掉回指，保持无环
	for j := 1; j <= 3; j++ {
		for i := 0; i < j; i++ {
			nodes[i].Config[fmt.Sprintf("ref%d", j)] = "static"
		}
	}

	var elapsed time.Duration
	const rounds = 20
	for r := 0; r < rounds; r++ {
		start := time.Now()
		g := envdag.Build(nodes)
		_, err := g.Levels()
		elapsed += time.Since(start)
		require.NoError(t, err)
	}
	avg := elapsed / rounds
	assert.Less(t, avg, 10*time.Millisecond, "average build+cycle detection took %s", avg)
}
