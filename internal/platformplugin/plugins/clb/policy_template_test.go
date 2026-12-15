package clb

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestTemplate_DeclaresListenerAndRulePolicies(t *testing.T) {
	tmpl := New(nil, zap.NewNop()).Template()
	assert.Equal(t, "component", tmpl.Layer)
	assert.Equal(t, "v2.3.3", tmpl.Version)

	parents := map[string][]string{}
	for _, st := range tmpl.SubResourceTypes {
		parents[st.Name] = st.ParentTypes
	}
	assert.Equal(t, map[string][]string{
		"listener":     nil,
		"rule":         {"listener"},
		"target_group": {"rule", "listener"},
		"rs":           {"target_group"},
	}, parents)

	require.Len(t, tmpl.PolicyContracts, 2)
	listeners, rules := tmpl.PolicyContracts[0], tmpl.PolicyContracts[1]
	assert.Equal(t, []string{"name", "protocol", "port"}, listeners.UniqueBy)
	assert.Equal(t, "listener/{name}|listener/{protocol}-{port}", listeners.KeyFormat)
	assert.Equal(t, []string{"listener"}, listeners.SubResourceTypes)
	assert.Contains(t, listeners.OutputSchema["properties"], "port", "监听器输出实际端口")
	assert.Equal(t, []string{"listener", "domain", "path"}, rules.UniqueBy)
	assert.Equal(t, "{listener}/{domain}{path}", rules.KeyFormat)
	assert.Equal(t, []string{"rule", "target_group", "rs"}, rules.SubResourceTypes)

	for _, it := range []types.InstanceType{types.InstanceTypeManaged, types.InstanceTypeImported} {
		def := tmpl.InstanceTypes[it]
		require.NotNil(t, def.Lifecycle.Update, it)
		for name, raw := range def.SpecSchema["properties"].(map[string]any) {
			want := "immutable"
			if name == "default_port_range" {
				want = "in_place"
			}
			assert.Equal(t, want, raw.(map[string]any)["x-update"], "%s.%s", it, name)
		}
	}
	managed := tmpl.InstanceTypes[types.InstanceTypeManaged].SpecSchema["properties"].(map[string]any)
	assert.Contains(t, managed, "default_port_range", "托管 CLB 可配置默认端口池")

	update := tmpl.InstanceTypes[types.InstanceTypeManaged].Lifecycle.Update.InputSchema
	assert.Equal(t, []string{"default_port_range"}, mapKeys(update["properties"].(map[string]any)),
		"已部署托管 CLB 只能编辑默认端口池")
	assert.Empty(t, update["required"], "申请单 ID 由任务层从输出合并，编辑时不要求提交")
}

func mapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}
