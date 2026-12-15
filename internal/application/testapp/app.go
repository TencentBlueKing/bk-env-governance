// Package testapp 提供验证应用层链路的示例应用：部署在 cvm 载体上，按 render → job_push → run_flow
// 三个发布步骤推进，run_flow 步骤基于载体主机导出 instances[] 运行端点。仅用于测试与框架验证，不注册到 platform-plugin。
package testapp

import (
	"context"
	"encoding/json"
	"fmt"

	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/pkg/plugin"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// ComponentType 示例应用的组件类型。
const ComponentType = "demo_app"

// CarrierType 示例应用允许的载体类型。
const CarrierType = "cvm"

// Steps 示例应用的发布步骤。
var Steps = []string{"render", "job_push", "run_flow"}

// App 是示例应用插件；FailStep 非空时该步骤返回失败，Executed 记录已执行的步骤。
type App struct {
	FailStep string
	Executed []string
}

var _ plugin.ReleaseStepExecutor = (*App)(nil)

// ExecuteReleaseStep 执行一个发布步骤。
func (a *App) ExecuteReleaseStep(
	_ context.Context, step *plugin.ReleaseStepContext, config map[string]any,
) (map[string]any, error) {
	a.Executed = append(a.Executed, step.Step)
	if step.Step == a.FailStep {
		return nil, fmt.Errorf("步骤 %s 模拟失败", step.Step)
	}
	switch step.Step {
	case "render":
		return map[string]any{"rendered_version": config["version"]}, nil
	case "job_push":
		return map[string]any{"job_instance_id": "job-1"}, nil
	case "run_flow":
		hosts, _ := config["hosts"].([]any)
		instances := make([]any, 0, len(hosts))
		for _, h := range hosts {
			host, _ := h.(map[string]any)
			instances = append(instances, map[string]any{
				"ip": host["ip"], "cloud_inst_id": host["cloud_id"], "version": step.Previous["render"]["rendered_version"],
			})
		}
		return map[string]any{"instances": instances}, nil
	}
	return nil, fmt.Errorf("未知发布步骤 %s", step.Step)
}

// Template 返回示例应用模板（layer=application）。
func Template() *model.ComponentTemplate {
	steps := make([]*componentpb.ReleaseStepDefinition, 0, len(Steps))
	for _, s := range Steps {
		steps = append(steps, &componentpb.ReleaseStepDefinition{Name: s})
	}
	def := &componentpb.ApplicationDefinition{
		Flow: "binary", CarrierTypes: []string{CarrierType}, EndpointKind: "instances", ReleaseSteps: steps,
	}
	data, err := json.Marshal(def)
	if err != nil {
		panic(err)
	}
	return &model.ComponentTemplate{
		TemplateID: "tpl-demo-app", Name: "demo-app", Version: "1.0.0", Provider: "system",
		ComponentType: ComponentType, Layer: "application", Application: data,
		Status: model.StatusPublished, Enabled: true,
	}
}
