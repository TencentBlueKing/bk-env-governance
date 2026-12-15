package spec

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSteps(t *testing.T) {
	cfg := baseConfig()
	cfg.Deploy.Scripts = append(cfg.Deploy.Scripts, Script{Name: "reload", Content: "x"})
	cfg.Deploy.Sequences[ActionUpdate] = []string{"stop", "start", "reload"}

	steps, err := Steps(cfg, ActionCreate)
	require.NoError(t, err)
	assert.Equal(t, []Step{
		{Name: StepPreparePackage, TimeoutSeconds: 1800},
		{Name: StepPushConfig, TimeoutSeconds: 600},
		{Name: "start", TimeoutSeconds: 360},
	}, steps)

	steps, err = Steps(cfg, ActionUpdate)
	require.NoError(t, err)
	assert.Equal(t, []Step{
		{Name: StepPreparePackage, TimeoutSeconds: 1800},
		{Name: StepPushConfig, TimeoutSeconds: 600},
		{Name: "stop", TimeoutSeconds: 660},
		{Name: "start", TimeoutSeconds: 360},
		{Name: "reload", TimeoutSeconds: 660},
	}, steps)

	steps, err = Steps(cfg, ActionDelete)
	require.NoError(t, err)
	assert.Equal(t, []Step{
		{Name: "stop", TimeoutSeconds: 660},
		{Name: StepCleanup, TimeoutSeconds: 600},
	}, steps)

	// 未配置删除序列时仅有 cleanup
	cfg.Deploy.Sequences = nil
	steps, err = Steps(cfg, ActionDelete)
	require.NoError(t, err)
	assert.Equal(t, []Step{{Name: StepCleanup, TimeoutSeconds: 600}}, steps)

	_, err = Steps(cfg, "restart")
	assert.ErrorContains(t, err, "不支持")

	cfg.Deploy.Sequences = map[string][]string{ActionCreate: {"missing"}}
	_, err = Steps(cfg, ActionCreate)
	assert.ErrorContains(t, err, "未定义")
}

func TestParse_Defaults(t *testing.T) {
	cfg, err := Parse(map[string]any{
		"carrier": map[string]any{"type": "cvm", "name": "cvm_group"},
		"package": map[string]any{"source": "cfs", "version": "1.0", "target": "/data/game",
			"cfs": map[string]any{"ip": "10.0.0.8"}},
		"config_templates": []any{map[string]any{"path": "/data/conf/a", "content": "x"}},
		"deploy": map[string]any{
			"scripts":   []any{map[string]any{"name": "start", "content": "x"}},
			"sequences": map[string]any{"create": []any{"start"}},
		},
		"_carrier": map[string]any{"hosts": []any{}},
	})
	require.NoError(t, err)
	assert.Equal(t, Carrier{Type: "cvm", Name: "cvm_group"}, cfg.Carrier)
	assert.Equal(t, "/", cfg.Package.CFS.SubFolder)
	assert.Equal(t, "0644", cfg.ConfigTemplates[0].Mode)
	assert.Equal(t, 600, cfg.Deploy.Scripts[0].TimeoutSeconds)

	_, err = Parse(map[string]any{"package": "bad"})
	assert.ErrorContains(t, err, "结构非法")
}

func TestRenderVersion(t *testing.T) {
	assert.Equal(t, "/data/game-2.3.1/game-2.3.1.tgz", RenderVersion("/data/game-{version}/game-{version}.tgz", "2.3.1"))
	assert.Equal(t, "/data/game.tgz", RenderVersion("/data/game.tgz", "2.3.1"))
	assert.True(t, ValidVersion("v2.3.1-rc_1"))
	assert.False(t, ValidVersion(""))
	assert.False(t, ValidVersion("2.3.1;rm"))
}
