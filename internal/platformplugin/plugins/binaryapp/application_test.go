package binaryapp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

func planConfig(source string) map[string]any {
	pkg := map[string]any{"source": source, "version": "1.0.0"}
	switch source {
	case "cfs":
		pkg["target"] = "/data/game"
		pkg["cfs"] = map[string]any{"ip": "10.0.0.8"}
	case "bkrepo":
		pkg["target"] = "/data/pkg/game.tgz"
		pkg["bkrepo"] = map[string]any{"file_source_code": "fs", "path": "/game.tgz"}
	}
	return map[string]any{
		"carrier": map[string]any{"type": "cvm", "name": "cvm_group"},
		"package": pkg,
		"deploy": map[string]any{
			"scripts":   []any{map[string]any{"name": "start", "content": "echo", "timeout_seconds": float64(100)}},
			"sequences": map[string]any{"create": []any{"start"}, "delete": []any{"start"}},
		},
	}
}

func TestPlanReleaseSteps(t *testing.T) {
	p := newPlugin(testConfig(), nil)
	steps, err := p.PlanReleaseSteps(context.Background(), "create", planConfig("cfs"))
	require.NoError(t, err)
	assert.Equal(t, []pkgplugin.ReleaseStepPlan{
		{Name: "prepare_package", TimeoutSeconds: 1800}, {Name: "push_config", TimeoutSeconds: 600},
		{Name: "start", TimeoutSeconds: 160},
	}, steps)

	steps, err = p.PlanReleaseSteps(context.Background(), "delete", planConfig("cfs"))
	require.NoError(t, err)
	assert.Equal(t, []pkgplugin.ReleaseStepPlan{{Name: "start", TimeoutSeconds: 160}, {Name: "cleanup", TimeoutSeconds: 600}}, steps)

	bad := planConfig("cfs")
	bad["deploy"] = map[string]any{"sequences": map[string]any{"create": []any{"missing"}}}
	_, err = p.PlanReleaseSteps(context.Background(), "create", bad)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err), "配置错误为校验错误")
	assert.ErrorContains(t, err, "missing")

	_, err = p.PlanReleaseSteps(context.Background(), "restart", planConfig("cfs"))
	assert.ErrorContains(t, err, "不支持的部署操作")
}

func TestValidateApplicationConfig(t *testing.T) {
	p := newPlugin(testConfig(), nil)
	ctx := context.Background()
	cvm := &pkgplugin.CarrierRef{Type: "cvm", Config: map[string]any{}}
	require.NoError(t, p.ValidateApplicationConfig(ctx, planConfig("cfs"), nil, cvm))

	err := p.ValidateApplicationConfig(ctx, planConfig("image"), nil, cvm)
	assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	assert.ErrorContains(t, err, "仅支持 sandbox")

	// 来源切换参考生效配置
	assert.ErrorContains(t, p.ValidateApplicationConfig(ctx, planConfig("bkrepo"), planConfig("cfs"), cvm), "不可从 cfs 切换")

	// 载体配置未知时跳过依赖载体配置的校验；载体类型回退到 carrier.type
	assert.ErrorContains(t, p.ValidateApplicationConfig(ctx, planConfig("image"), nil, nil), "仅支持 sandbox")

	// 沙箱镜像更新要求载体开启根盘重置
	img := planConfig("image")
	img["carrier"] = map[string]any{"type": "sandbox", "name": "sbx"}
	sbx := func(policy string) *pkgplugin.CarrierRef {
		return &pkgplugin.CarrierRef{Type: "sandbox", Config: map[string]any{"image_update_policy": policy}}
	}
	require.NoError(t, p.ValidateApplicationConfig(ctx, img, nil, sbx("reset")))
	assert.ErrorContains(t, p.ValidateApplicationConfig(ctx, img, nil, sbx("keep")), "image_update_policy: reset")
	legacy := &pkgplugin.CarrierRef{Type: "sandbox", Config: map[string]any{
		"root_disk": map[string]any{"image_update_policy": "reset"}}}
	assert.ErrorContains(t, p.ValidateApplicationConfig(ctx, img, nil, legacy), "image_update_policy: reset",
		"策略须配置在载体顶层，root_disk 下不生效")
}
