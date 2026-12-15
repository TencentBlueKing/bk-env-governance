// Package plugin provides package functionality.
package plugin

import (
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

// CheckCapability 检查指定 (instanceType, action) 组合是否被支持
// 如果不支持，返回标准的 ErrOperationNotSupported 错误
func CheckCapability(cap *Capabilities, instanceType, action string, componentType types.ComponentType) error {
	if !HasCapability(cap, instanceType, action) {
		return types.ErrOperationNotSupported(string(componentType), instanceType+"."+action)
	}
	return nil
}

// HasCapability 检查是否具有指定 (instanceType, action) 能力（不返回错误）
func HasCapability(cap *Capabilities, instanceType, action string) bool {
	if cap == nil {
		return false
	}
	actions, ok := cap.InstanceCapabilities[instanceType]
	if !ok {
		return false
	}
	for _, a := range actions {
		if a == action {
			return true
		}
	}
	return false
}

// CapabilitiesFromInstanceTypes 从 InstanceTypes 定义自动生成 Capabilities
// 确保 Template 定义与能力声明 100% 同步，避免手动维护不一致
func CapabilitiesFromInstanceTypes(instanceTypes map[types.InstanceType]*InstanceTypeDefinition) *Capabilities {
	cap := &Capabilities{
		SupportedInstanceTypes: make([]string, 0, len(instanceTypes)),
		InstanceCapabilities:   make(map[string][]string, len(instanceTypes)),
	}
	for it, def := range instanceTypes {
		key := string(it)
		cap.SupportedInstanceTypes = append(cap.SupportedInstanceTypes, key)
		actions := lifecycleToActions(def.Lifecycle)
		cap.InstanceCapabilities[key] = actions
	}
	return cap
}

// lifecycleToActions 从 UnifiedLifecycle 提取已定义的操作列表
func lifecycleToActions(lc *UnifiedLifecycle) []string {
	if lc == nil {
		return make([]string, 0)
	}
	actions := make([]string, 0, 5)
	if lc.Create != nil {
		actions = append(actions, string(types.ActionCreate))
	}
	if lc.Update != nil {
		actions = append(actions, string(types.ActionUpdate))
	}
	if lc.Delete != nil {
		actions = append(actions, string(types.ActionDelete))
	}
	if lc.Get != nil {
		actions = append(actions, string(types.ActionGet))
	}
	if lc.HealthCheck != nil {
		actions = append(actions, string(types.ActionHealthCheck))
	}
	return actions
}

// MustHaveCapability 检查能力并在不支持时 panic（用于初始化校验）
func MustHaveCapability(cap *Capabilities, instanceType, action string, componentType types.ComponentType) {
	if err := CheckCapability(cap, instanceType, action, componentType); err != nil {
		panic(err)
	}
}

// InstanceTypeOf 从 config 中提取 instance_type 字段（缺失或类型不符时返回空串）
func InstanceTypeOf(config map[string]any) string {
	if config == nil {
		return ""
	}
	value, ok := config["instance_type"]
	if !ok {
		return ""
	}
	instanceType, _ := value.(string)
	return instanceType
}

// IsImported 判断 config 是否声明为 imported 实例类型
func IsImported(config map[string]any) bool {
	return InstanceTypeOf(config) == string(types.InstanceTypeImported)
}

// IsReference 判断配置是否为环境引用实例（绑定空间级公共组件，不创建也不销毁共享资源）。
func IsReference(config map[string]any) bool {
	return InstanceTypeOf(config) == string(types.InstanceTypeReference)
}
