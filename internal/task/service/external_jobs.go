package service

import "github.com/Tencent/bk-env-governance/pkg/plugin"

func externalJobComponentType(step *StepSpec) (string, bool) {
	if step == nil || step.Target == nil {
		return "", false
	}
	releaseStep, _ := step.Params["release_step"].(string)
	if step.Action != plugin.ActionCustomAction && releaseStep == "" {
		return "", false
	}
	return step.Target.ComponentType, true
}

// countExternalJobUnits 统计外部作业执行单元：一个自定义动作或一条应用发布链各算一个。
// 同组件类型有多个单元才启用隔离，即使插件服务别名不同；历史任务与普通单单元任务继续用原来的作业名。
func countExternalJobUnits(steps []*StepSpec) map[string]int {
	releaseChains := make(map[string]struct{})
	counts := make(map[string]int)
	for _, step := range steps {
		componentType, ok := externalJobComponentType(step)
		if !ok {
			continue
		}
		if step.Action != plugin.ActionCustomAction {
			// 发布链内各步骤共用按顺序排列的 ID 列表，首步 ID 即该链标识。
			keys := stringSliceFromWorkflowParam(step.Params["release_steps"])
			if len(keys) > 0 {
				if _, exists := releaseChains[keys[0]]; exists {
					continue
				}
				releaseChains[keys[0]] = struct{}{}
			}
		}
		counts[componentType]++
	}
	return counts
}
