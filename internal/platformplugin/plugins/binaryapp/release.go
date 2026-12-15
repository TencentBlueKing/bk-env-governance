package binaryapp

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/spf13/cast"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	app "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp/spec"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

var _ pkgplugin.ReleaseStepExecutor = (*binaryAppPlugin)(nil)

// 删除边界下跳过主机操作的原因（写入步骤产物 skipped）。
const (
	skippedCarrierNotFound = "carrier_not_found"
	skippedNoHosts         = "no_hosts"
)

// carrierContext 任务层注入的 _carrier。
type carrierContext struct {
	Type    string
	Name    string
	BkBizID int64
	Image   string
	Hosts   []Host
	Missing bool
}

func parseCarrier(raw any) (carrierContext, error) {
	m, ok := raw.(map[string]any)
	if !ok {
		return carrierContext{}, fmt.Errorf("缺少载体上下文 %s", pkgplugin.ConfigKeyCarrier)
	}
	c := carrierContext{
		Type:    cast.ToString(m["type"]),
		Name:    cast.ToString(m["name"]),
		BkBizID: cast.ToInt64(m["bk_biz_id"]),
		Image:   cast.ToString(m["image"]),
		Missing: cast.ToBool(m["missing"]),
	}
	list, _ := m["hosts"].([]any)
	for _, item := range list {
		h, ok := item.(map[string]any)
		if !ok {
			continue
		}
		c.Hosts = append(c.Hosts, Host{
			BkHostID:    cast.ToInt64(h["bk_host_id"]),
			BkCloudID:   cast.ToInt64(h["bk_cloud_id"]),
			IP:          strings.TrimSpace(cast.ToString(h["ip"])),
			CloudInstID: cast.ToString(h["cloud_inst_id"]),
			Name:        cast.ToString(h["name"]),
			Ready:       cast.ToBool(h["ready"]),
		})
	}
	return c, nil
}

// stepRun 单次发布步骤的执行上下文。
type stepRun struct {
	p       *binaryAppPlugin
	step    *pkgplugin.ReleaseStepContext
	scope   externalJobScope
	cfg     *app.Config
	config  map[string]any
	carrier carrierContext
	exec    HostExecutor
}

// ExecuteReleaseStep 执行一个动态发布步骤：prepare_package / push_config / cleanup 或用户脚本。
func (p *binaryAppPlugin) ExecuteReleaseStep(
	ctx context.Context, step *pkgplugin.ReleaseStepContext, config map[string]any,
) (map[string]any, error) {
	out, err := p.executeReleaseStep(ctx, step, config)
	if err != nil {
		return nil, p.handleJOBAuthError(ctx, cast.ToString(config[keyOperator]), err)
	}
	return out, nil
}

func (p *binaryAppPlugin) executeReleaseStep(
	ctx context.Context, step *pkgplugin.ReleaseStepContext, config map[string]any,
) (map[string]any, error) {
	cfg, err := app.Parse(config)
	if err != nil {
		return nil, types.ErrValidation("config", err.Error())
	}
	if step.Action != app.ActionDelete {
		if err := app.ValidateRendered(cfg); err != nil {
			return nil, types.ErrValidation("config", err.Error())
		}
	}
	carrier, err := parseCarrier(config[pkgplugin.ConfigKeyCarrier])
	if err != nil {
		return nil, types.ErrValidation(pkgplugin.ConfigKeyCarrier, err.Error())
	}
	if carrier.Type != cfg.Carrier.Type {
		return nil, types.ErrValidation(pkgplugin.ConfigKeyCarrier,
			fmt.Sprintf("载体类型 %q 与配置 carrier.type %q 不符", carrier.Type, cfg.Carrier.Type))
	}
	if step.Action == app.ActionDelete {
		if carrier.Missing {
			return map[string]any{"skipped": skippedCarrierNotFound}, nil
		}
		if len(carrier.Hosts) == 0 {
			return map[string]any{"skipped": skippedNoHosts}, nil
		}
	} else if len(carrier.Hosts) == 0 {
		return nil, fmt.Errorf("载体 %s 没有可用主机", carrier.Name)
	}
	scope := newExternalJobScope("rel", step.StepKey, step.LegacyJobNames)
	exec, err := p.executorFor(ctx, carrier, step.TaskID, cast.ToString(config[keyOperator]), scope)
	if err != nil {
		return nil, err
	}
	r := &stepRun{p: p, step: step, scope: scope, cfg: cfg, config: config, carrier: carrier, exec: exec}
	switch step.Step {
	case app.StepPreparePackage:
		return r.preparePackage(ctx)
	case app.StepPushConfig:
		return r.pushConfig(ctx)
	case app.StepCleanup:
		return r.cleanup(ctx)
	}
	script, ok := cfg.Script(step.Step)
	if !ok {
		return nil, types.ErrValidation(pkgplugin.ConfigKeyReleaseStep, fmt.Sprintf("未知发布步骤 %q", step.Step))
	}
	return r.runScript(ctx, script)
}

func (p *binaryAppPlugin) newExecutor(
	ctx context.Context, carrier carrierContext, taskID, operator string, scope externalJobScope,
) (HostExecutor, error) {
	if strings.TrimSpace(taskID) == "" {
		return nil, fmt.Errorf("发布步骤缺少 task_id")
	}
	switch carrier.Type {
	case app.CarrierCVM:
		return p.jobExecutor(ctx, carrier, taskID, operator, scope)
	case app.CarrierSandbox:
		if p.cfg.SandboxExecutor != pluginconfig.SandboxExecutorE2B {
			return p.jobExecutor(ctx, carrier, taskID, operator, scope)
		}
		if p.e2b == nil {
			return nil, fmt.Errorf("沙箱集群未接入 E2B（sandbox.clusters[].e2b），无法在沙箱载体上执行")
		}
		exec := newE2BExecutor(p.e2b, taskID, p.cfg.E2B.Concurrency, p.cfg.E2B.PollInterval, p.now, p.sleep)
		exec.scope = scope
		return exec, nil
	}
	return nil, fmt.Errorf("不支持的载体类型 %q", carrier.Type)
}

func (p *binaryAppPlugin) jobExecutor(
	ctx context.Context, carrier carrierContext, taskID, operator string, scope externalJobScope,
) (*jobExecutor, error) {
	if p.job == nil {
		return nil, fmt.Errorf("未配置蓝鲸 JOB 客户端，无法在 %s 载体上执行", carrier.Type)
	}
	if carrier.BkBizID <= 0 {
		return nil, fmt.Errorf("载体 %s 输出缺少 bk_biz_id，无法经 JOB 执行", carrier.Name)
	}
	client, err := p.jobClient(ctx, operator)
	if err != nil {
		return nil, err
	}
	return &jobExecutor{
		client: client, bizID: carrier.BkBizID, taskID: taskID, scope: scope,
		account: p.cfg.JOB.Account, pollInterval: p.cfg.JOB.PollInterval, webURLTmpl: p.cfg.JOB.WebURLTmpl,
		now: p.now, sleep: p.sleep,
	}, nil
}

// packagePath 制品包在主机上的路径：image 为空；bkrepo / host 为渲染后的 target；cfs 为 {target}/{version}。
func packagePath(cfg *app.Config) string {
	switch cfg.Package.Source {
	case app.SourceBkRepo, app.SourceHost:
		return app.RenderVersion(cfg.Package.Target, cfg.Package.Version)
	case app.SourceCFS:
		return path.Join(cfg.Package.Target, cfg.Package.Version)
	}
	return ""
}

func (r *stepRun) componentID() (string, error) {
	id := strings.TrimSpace(cast.ToString(r.config[keyComponentID]))
	if id == "" {
		return "", fmt.Errorf("缺少组件 ID，无法生成挂载标记")
	}
	return id, nil
}

// scriptEnv 用户脚本的环境变量（方案 §2.4）；BKENV_HOST_IP 由执行器写入。
func (r *stepRun) scriptEnv(script string) []EnvVar {
	pkgPath := packagePath(r.cfg)
	if prev, ok := r.step.Previous[app.StepPreparePackage]; ok {
		if v, ok := prev["package_path"].(string); ok {
			pkgPath = v
		}
	}
	var prevVersion string
	applied, ok := r.config[pkgplugin.ConfigKeyAppliedOutput].(map[string]any)
	if ok && r.step.Action != app.ActionCreate {
		prevVersion = cast.ToString(applied["package_version"])
	}
	return []EnvVar{
		{Name: "BKENV_APP_NAME", Value: cast.ToString(r.config[keyComponentName])},
		{Name: "BKENV_ACTION", Value: r.step.Action},
		{Name: "BKENV_SCRIPT", Value: script},
		{Name: "BKENV_PACKAGE_SOURCE", Value: r.cfg.Package.Source},
		{Name: "BKENV_PACKAGE_VERSION", Value: r.cfg.Package.Version},
		{Name: "BKENV_PREV_PACKAGE_VERSION", Value: prevVersion},
		{Name: "BKENV_PACKAGE_PATH", Value: pkgPath},
	}
}

func (r *stepRun) runScript(ctx context.Context, script app.Script) (map[string]any, error) {
	timeout := script.TimeoutSeconds
	if timeout <= 0 {
		timeout = app.DefaultScriptTimeoutSeconds
	}
	if _, err := r.exec.RunScript(ctx, ScriptRequest{
		Step: r.step.Step, Body: script.Content, Timeout: time.Duration(timeout) * time.Second,
		Hosts: r.carrier.Hosts, Env: r.scriptEnv(script.Name),
	}); err != nil {
		return nil, err
	}
	out := map[string]any{"script": script.Name, "hosts": len(r.carrier.Hosts)}
	if r.step.Action != app.ActionDelete {
		out["app_runtime_state"] = appRuntimeStateRunning
	}
	return out, nil
}

// cleanup 仅 cfs 来源需要卸载本组件的挂载并删除 fstab 标记行，其余来源空操作。
func (r *stepRun) cleanup(ctx context.Context) (map[string]any, error) {
	if r.cfg.Package.Source != app.SourceCFS {
		return map[string]any{"cleanup": "none"}, nil
	}
	id, err := r.componentID()
	if err != nil {
		return nil, err
	}
	if _, err := r.exec.RunScript(ctx, ScriptRequest{
		Step: r.step.Step, Body: cleanupScript(id), Timeout: shortJobTimeout, Hosts: r.carrier.Hosts,
	}); err != nil {
		return nil, err
	}
	return map[string]any{"cleanup": app.SourceCFS}, nil
}
