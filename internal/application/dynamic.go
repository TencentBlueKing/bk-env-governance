package application

import (
	"context"
	"fmt"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// IsDynamic 判断应用发布步骤是否由实例配置动态展开。
//
// 动态应用的流程规则归插件所有：平台不解析其配置，发布步骤经插件保留动作 _release_plan 规划，
// 保存时的流程语义校验经 _validate_config 交给插件（见 pkg/plugin/application.go）。
func IsDynamic(def *componentpb.ApplicationDefinition) bool {
	return def != nil && def.GetDynamicReleaseSteps()
}

// CarrierRefFor 按 desired.carrier.name 查找载体组件，转换为插件协议的载体信息；
// 未填写载体或载体不存在时返回 nil（载体合法性由 ValidateCarrier 负责）。
func CarrierRefFor(desired map[string]any, lookup CarrierLookup) *plugin.CarrierRef {
	if lookup == nil {
		return nil
	}
	carrier, err := CarrierOf(desired)
	if err != nil || carrier.Name == "" {
		return nil
	}
	info, ok := lookup(carrier.Name)
	if !ok {
		return nil
	}
	return &plugin.CarrierRef{Type: info.ComponentType, Config: info.Config}
}

// ConfigValidator 经插件校验动态应用配置的流程语义（由 plugin.ClientApplication 实现）。
type ConfigValidator interface {
	ValidateConfig(
		ctx context.Context, target plugin.ApplicationTarget, config, applied map[string]any, carrier *plugin.CarrierRef,
	) error
}

// validateConfigTimeoutSeconds 配置校验是纯计算，插件调用超时取较短值。
const validateConfigTimeoutSeconds = int32(30)

// TargetFor 按模板构造应用保留动作的插件路由目标。
func TargetFor(tpl *model.ComponentTemplate, componentID, instanceType string) plugin.ApplicationTarget {
	return plugin.ApplicationTarget{
		PluginService: tpl.PluginService(),
		Provider:      tpl.Provider,
		ComponentType: tpl.ComponentType,
		ComponentID:   componentID,
		InstanceType:  instanceType,
		Timeout:       validateConfigTimeoutSeconds,
	}
}

// ValidateConfig 校验应用实例配置：先校验部署载体（ValidateCarrier），动态应用再经插件校验流程语义。
// 非应用模板（def 为 nil）不校验。配置不合法返回 *plugin.ConfigInvalidError（消息以「部署载体校验失败」或
// 「应用配置校验失败」开头），
// 调用方据 plugin.IsConfigInvalid 作为用户输入错误返回；插件不可用等系统错误原样返回。
func ValidateConfig(
	ctx context.Context,
	validator ConfigValidator,
	target plugin.ApplicationTarget,
	def *componentpb.ApplicationDefinition,
	desired, applied map[string]any,
	lookup CarrierLookup,
) error {
	if err := ValidateCarrier(def, desired, applied, lookup); err != nil {
		return &plugin.ConfigInvalidError{Message: "部署载体校验失败: " + err.Error()}
	}
	if !IsDynamic(def) {
		return nil
	}
	if validator == nil {
		return fmt.Errorf("未配置插件客户端，无法校验应用配置")
	}
	err := validator.ValidateConfig(ctx, target, desired, applied, CarrierRefFor(desired, lookup))
	if plugin.IsConfigInvalid(err) {
		return &plugin.ConfigInvalidError{Message: "应用配置校验失败: " + err.Error()}
	}
	return err
}
