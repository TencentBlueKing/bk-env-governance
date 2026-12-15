package binaryapp

import (
	"context"
	"fmt"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp/spec"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

var (
	_ pkgplugin.ReleasePlanner             = (*binaryAppPlugin)(nil)
	_ pkgplugin.ApplicationConfigValidator = (*binaryAppPlugin)(nil)
)

// PlanReleaseSteps 按实例配置展开本次操作的发布步骤（平台经 _release_plan 调用）：
// create / update 为 prepare_package → push_config → sequences[action]，delete 为 sequences.delete → cleanup。
func (p *binaryAppPlugin) PlanReleaseSteps(
	_ context.Context, action string, config map[string]any,
) ([]pkgplugin.ReleaseStepPlan, error) {
	cfg, err := spec.Parse(config)
	if err != nil {
		return nil, invalid(err.Error())
	}
	steps, err := spec.Steps(cfg, action)
	if err != nil {
		return nil, invalid(err.Error())
	}
	out := make([]pkgplugin.ReleaseStepPlan, 0, len(steps))
	for _, s := range steps {
		out = append(out, pkgplugin.ReleaseStepPlan{Name: s.Name, TimeoutSeconds: s.TimeoutSeconds})
	}
	return out, nil
}

// ValidateApplicationConfig 校验 JSON Schema 之外的流程语义（平台保存时经 _validate_config 调用）：
// 包来源与载体匹配、来源切换、配置文件与脚本序列等；applied 为生效配置，carrier 为载体当前配置。
func (p *binaryAppPlugin) ValidateApplicationConfig(
	_ context.Context, config, applied map[string]any, carrier *pkgplugin.CarrierRef,
) error {
	cfg, err := spec.Parse(config)
	if err != nil {
		return invalid(err.Error())
	}
	var prev *spec.Config
	if len(applied) > 0 {
		if prev, err = spec.Parse(applied); err != nil {
			return invalid(fmt.Sprintf("解析生效配置失败: %v", err))
		}
	}
	var info spec.CarrierInfo
	if carrier != nil {
		info = spec.CarrierInfo{Type: carrier.Type, Config: carrier.Config}
	}
	if err := spec.Validate(cfg, prev, info); err != nil {
		return invalid(err.Error())
	}
	return nil
}

// invalid 配置不合法：以校验错误码返回，消息即原因本身（直接展示给保存配置的用户）。
func invalid(msg string) error {
	return types.NewPluginError(types.ErrCodeValidationError, msg, false)
}
