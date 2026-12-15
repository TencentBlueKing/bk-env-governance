package binaryapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cast"

	app "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp/spec"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

var _ pkgplugin.CustomActionExecutor = (*binaryAppPlugin)(nil)

const (
	customActionRunScript            = "run_script"
	minCustomScriptTimeoutSeconds    = 30
	maxCustomScriptTimeoutSeconds    = 3600
	minLifecycleActionTimeoutSeconds = 30
	maxLifecycleActionTimeoutSeconds = 7200
	maxCustomScriptArgs              = 64
	maxCustomScriptEnvVars           = 32
	maxCustomStepNameLen             = 48
	appRuntimeStateStopped           = "stopped"
	appRuntimeStateRunning           = "running"
)

var (
	customEnvKeyPattern  = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,63}$`)
	reservedCustomEnvKey = map[string]struct{}{
		"PATH":            {},
		"HOME":            {},
		"USER":            {},
		"SHELL":           {},
		"PWD":             {},
		"IFS":             {},
		"TERM":            {},
		"LD_PRELOAD":      {},
		"LD_LIBRARY_PATH": {},
		"BASH_ENV":        {},
		"ENV":             {},
		"CDPATH":          {},
	}
)

type runScriptParams struct {
	ConfigSet      string            `json:"configset"`
	File           string            `json:"file"`
	Args           []string          `json:"args"`
	Env            map[string]string `json:"env"`
	TargetIPs      []string          `json:"target_ips"`
	TimeoutSeconds int               `json:"timeout_seconds"`
	ResolvedScript *resolvedScript   `json:"_resolved_script"`
}

type resolvedScript struct {
	ConfigSet string `json:"configset"`
	Version   int    `json:"version"`
	File      string `json:"file"`
	SHA256    string `json:"sha256"`
	Content   string `json:"content"`
}

type lifecycleActionParams struct {
	TargetIPs      []string `json:"target_ips"`
	TimeoutSeconds int      `json:"timeout_seconds"`
}

// ExecuteCustomAction 执行二进制应用自定义动作（run_script / stop / start）。
func (p *binaryAppPlugin) ExecuteCustomAction(
	ctx context.Context,
	action *pkgplugin.CustomActionContext,
	rawConfig map[string]any,
) (any, error) {
	if action == nil {
		return nil, types.ErrValidation("action", `unsupported binary-app custom action ""`)
	}
	operator := strings.TrimSpace(cast.ToString(rawConfig[keyOperator]))
	var (
		out any
		err error
	)
	switch action.Name {
	case customActionRunScript:
		out, err = p.executeRunScript(ctx, action, rawConfig, operator)
	case app.ActionStop, app.ActionStart:
		out, err = p.executeLifecycleAction(ctx, action, rawConfig, operator)
	default:
		return nil, types.ErrValidation("action", fmt.Sprintf("unsupported binary-app custom action %q", action.Name))
	}
	if err != nil {
		return nil, p.handleJOBAuthError(ctx, operator, err)
	}
	return out, nil
}

// executeLifecycleAction 执行 stop / start 运维动作：
// 按 deploy.sequences.{stop|start} 或回退同名脚本依次执行，遵循总超时预算分配，任一脚本失败立即返回。
func (p *binaryAppPlugin) executeLifecycleAction(
	ctx context.Context,
	action *pkgplugin.CustomActionContext,
	rawConfig map[string]any,
	operator string,
) (any, error) {
	if strings.TrimSpace(action.TaskID) == "" {
		return nil, types.ErrValidation("task_id", fmt.Sprintf("动作 %s 缺少 task_id", action.Name))
	}
	cfg, err := app.Parse(rawConfig)
	if err != nil {
		return nil, types.ErrValidation("config", err.Error())
	}
	carrier, err := parseCarrier(rawConfig[pkgplugin.ConfigKeyCarrier])
	if err != nil {
		return nil, types.ErrValidation(pkgplugin.ConfigKeyCarrier, err.Error())
	}
	if carrier.Type != cfg.Carrier.Type {
		return nil, types.ErrValidation(pkgplugin.ConfigKeyCarrier,
			fmt.Sprintf("载体类型 %q 与配置 carrier.type %q 不符", carrier.Type, cfg.Carrier.Type))
	}
	if len(carrier.Hosts) == 0 {
		return nil, types.ErrPrerequisiteNotMet(fmt.Sprintf("载体 %s 没有可用主机", carrier.Name))
	}

	params, err := parseLifecycleActionParams(action.Params)
	if err != nil {
		return nil, err
	}
	targetHosts, err := selectTargetHosts(carrier.Hosts, params.TargetIPs)
	if err != nil {
		return nil, err
	}
	scripts, err := cfg.OperationScripts(action.Name)
	if err != nil {
		return nil, types.ErrPrerequisiteNotMet(err.Error())
	}

	scope := newExternalJobScope("op", action.StepKey, action.LegacyJobNames)
	exec, err := p.executorFor(ctx, carrier, action.TaskID, operator, scope)
	if err != nil {
		return nil, err
	}

	var deadline time.Time
	if params.TimeoutSeconds > 0 {
		deadline = p.now().Add(time.Duration(params.TimeoutSeconds) * time.Second)
	}

	scriptResults := make([]map[string]any, 0, len(scripts))
	executedNames := make([]string, 0, len(scripts))
	for _, script := range scripts {
		timeout := time.Duration(script.TimeoutSeconds) * time.Second
		if timeout <= 0 {
			timeout = time.Duration(app.DefaultScriptTimeoutSeconds) * time.Second
		}
		if !deadline.IsZero() {
			remaining := deadline.Sub(p.now())
			if remaining <= 0 {
				return nil, fmt.Errorf("执行 %s 动作脚本 %s 失败: 已超出动作总超时预算（%ds）",
					action.Name, script.Name, params.TimeoutSeconds)
			}
			if remaining < timeout {
				timeout = remaining
			}
		}

		req := ScriptRequest{
			Step:         fmt.Sprintf("op-%s-%s", action.Name, script.Name),
			Body:         script.Content,
			Timeout:      timeout,
			Hosts:        targetHosts,
			Env:          buildLifecycleActionEnv(rawConfig, cfg, action.Name, script.Name, operator),
			CollectLogs:  true,
			LogTailLines: defaultCollectLogTailLines,
		}
		detail, runErr := runScriptWithDetail(ctx, exec, req)
		if runErr != nil {
			var fe *HostFailureError
			if errors.As(runErr, &fe) {
				return nil, runErr
			}
			return nil, fmt.Errorf("执行 %s 动作脚本 %s 失败: %w", action.Name, script.Name, runErr)
		}
		executedNames = append(executedNames, script.Name)
		scriptResults = append(scriptResults, map[string]any{
			"script":   script.Name,
			"job_link": detail.JobLink,
			"hosts":    formatHostResults(detail.Hosts),
		})
	}

	out := buildLifecycleActionOutput(p.now(), action.Name, executedNames, targetHosts, scriptResults, operator)
	if len(params.TargetIPs) == 0 {
		runtimeState := appRuntimeStateRunning
		if action.Name == app.ActionStop {
			runtimeState = appRuntimeStateStopped
		}
		out["app_runtime_state"] = runtimeState
	}
	return out, nil
}

func parseLifecycleActionParams(raw map[string]any) (*lifecycleActionParams, error) {
	if len(raw) == 0 {
		return &lifecycleActionParams{}, nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, types.ErrValidation("params", fmt.Sprintf("参数序列化失败: %v", err))
	}
	var p lifecycleActionParams
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, types.ErrValidation("params", fmt.Sprintf("参数格式非法: %v", err))
	}
	if p.TimeoutSeconds != 0 &&
		(p.TimeoutSeconds < minLifecycleActionTimeoutSeconds || p.TimeoutSeconds > maxLifecycleActionTimeoutSeconds) {
		return nil, types.ErrValidation("timeout_seconds",
			fmt.Sprintf("timeout_seconds 须在 %d ~ %d 之间", minLifecycleActionTimeoutSeconds, maxLifecycleActionTimeoutSeconds))
	}
	return &p, nil
}

func buildLifecycleActionEnv(
	rawConfig map[string]any,
	cfg *app.Config,
	actionName string,
	scriptName string,
	operator string,
) []EnvVar {
	var prevVersion string
	if applied, ok := rawConfig[pkgplugin.ConfigKeyAppliedOutput].(map[string]any); ok {
		prevVersion = cast.ToString(applied["package_version"])
	}
	return []EnvVar{
		{Name: "BKENV_APP_NAME", Value: cast.ToString(rawConfig[keyComponentName])},
		{Name: "BKENV_ACTION", Value: actionName},
		{Name: "BKENV_SCRIPT", Value: scriptName},
		{Name: "BKENV_PACKAGE_SOURCE", Value: cfg.Package.Source},
		{Name: "BKENV_PACKAGE_VERSION", Value: cfg.Package.Version},
		{Name: "BKENV_PREV_PACKAGE_VERSION", Value: prevVersion},
		{Name: "BKENV_PACKAGE_PATH", Value: packagePath(cfg)},
		{Name: "BKENV_OPERATOR", Value: operator},
	}
}

func formatHostResults(hosts []HostResult) []map[string]any {
	hostResults := make([]map[string]any, 0, len(hosts))
	for _, h := range hosts {
		entry := map[string]any{
			"ip":        h.IP,
			"exit_code": h.ExitCode,
			"log_tail":  h.Tail,
		}
		if h.Name != "" {
			entry["name"] = h.Name
		}
		hostResults = append(hostResults, entry)
	}
	return hostResults
}

func buildLifecycleActionOutput(
	now time.Time,
	actionName string,
	scripts []string,
	hosts []Host,
	scriptResults []map[string]any,
	operator string,
) map[string]any {
	targetIPs := make([]string, 0, len(hosts))
	for _, h := range hosts {
		targetIPs = append(targetIPs, h.IP)
	}
	return map[string]any{
		"status": map[string]any{
			"ready":   true,
			"phase":   "ready",
			"message": fmt.Sprintf("binary-app %s succeeded (%s)", actionName, strings.Join(scripts, " -> ")),
		},
		"last_custom_action": map[string]any{
			"action":      actionName,
			"scripts":     scripts,
			"hosts":       targetIPs,
			"operator":    operator,
			"executed_at": now.UTC().Format(time.RFC3339),
			"result":      "success",
		},
		pkgplugin.OutputKeyStepResult: map[string]any{
			"action":  actionName,
			"scripts": scriptResults,
			"hosts":   targetIPs,
		},
	}
}

func (p *binaryAppPlugin) executeRunScript(
	ctx context.Context,
	action *pkgplugin.CustomActionContext,
	rawConfig map[string]any,
	operator string,
) (any, error) {
	if strings.TrimSpace(action.TaskID) == "" {
		return nil, types.ErrValidation("task_id", "自定义脚本操作缺少 task_id")
	}
	cfg, err := app.Parse(rawConfig)
	if err != nil {
		return nil, types.ErrValidation("config", err.Error())
	}
	carrier, err := parseCarrier(rawConfig[pkgplugin.ConfigKeyCarrier])
	if err != nil {
		return nil, types.ErrValidation(pkgplugin.ConfigKeyCarrier, err.Error())
	}
	if carrier.Type != cfg.Carrier.Type {
		return nil, types.ErrValidation(pkgplugin.ConfigKeyCarrier,
			fmt.Sprintf("载体类型 %q 与配置 carrier.type %q 不符", carrier.Type, cfg.Carrier.Type))
	}
	if len(carrier.Hosts) == 0 {
		return nil, types.ErrPrerequisiteNotMet(fmt.Sprintf("载体 %s 没有可用主机", carrier.Name))
	}

	params, err := parseRunScriptParams(action.Params)
	if err != nil {
		return nil, err
	}
	targetHosts, err := selectTargetHosts(carrier.Hosts, params.TargetIPs)
	if err != nil {
		return nil, err
	}
	userEnv, err := buildSafeUserEnv(params.Env)
	if err != nil {
		return nil, err
	}
	timeoutSec := params.TimeoutSeconds
	if timeoutSec == 0 {
		timeoutSec = app.DefaultScriptTimeoutSeconds
	}
	if timeoutSec < minCustomScriptTimeoutSeconds || timeoutSec > maxCustomScriptTimeoutSeconds {
		return nil, types.ErrValidation("timeout_seconds",
			fmt.Sprintf("timeout_seconds 须在 %d ~ %d 之间", minCustomScriptTimeoutSeconds, maxCustomScriptTimeoutSeconds))
	}

	scope := newExternalJobScope("op", action.StepKey, action.LegacyJobNames)
	exec, err := p.executorFor(ctx, carrier, action.TaskID, operator, scope)
	if err != nil {
		return nil, err
	}
	stepName := sanitizeCustomStepName(params.ResolvedScript.File)
	envVars := buildCustomScriptEnv(rawConfig, cfg, params.ResolvedScript, operator, userEnv)
	req := ScriptRequest{
		Step:         stepName,
		Body:         params.ResolvedScript.Content,
		Timeout:      time.Duration(timeoutSec) * time.Second,
		Hosts:        targetHosts,
		Env:          envVars,
		Args:         params.Args,
		CollectLogs:  true,
		LogTailLines: defaultCollectLogTailLines,
	}

	detail, err := runScriptWithDetail(ctx, exec, req)
	if err != nil {
		return nil, err
	}
	return buildCustomScriptOutput(p.now(), params.ResolvedScript, targetHosts, detail, operator), nil
}

func parseRunScriptParams(raw map[string]any) (*runScriptParams, error) {
	if len(raw) == 0 {
		return nil, types.ErrValidation("params", "run_script 缺少输入参数")
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, types.ErrValidation("params", fmt.Sprintf("参数序列化失败: %v", err))
	}
	var p runScriptParams
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, types.ErrValidation("params", fmt.Sprintf("参数格式非法: %v", err))
	}
	if strings.TrimSpace(p.ConfigSet) == "" || strings.TrimSpace(p.File) == "" {
		return nil, types.ErrValidation("params", "configset 与 file 均为必填")
	}
	if len(p.Args) > maxCustomScriptArgs {
		return nil, types.ErrValidation("args", fmt.Sprintf("脚本参数个数不能超过 %d", maxCustomScriptArgs))
	}
	if len(p.Env) > maxCustomScriptEnvVars {
		return nil, types.ErrValidation("env", fmt.Sprintf("环境变量个数不能超过 %d", maxCustomScriptEnvVars))
	}
	if p.ResolvedScript == nil || strings.TrimSpace(p.ResolvedScript.Content) == "" {
		return nil, types.ErrPrerequisiteNotMet("缺少已解析的配置集脚本正文")
	}
	if p.ResolvedScript.ConfigSet == "" {
		p.ResolvedScript.ConfigSet = p.ConfigSet
	}
	if p.ResolvedScript.File == "" {
		p.ResolvedScript.File = p.File
	}
	return &p, nil
}

func selectTargetHosts(carrierHosts []Host, targetIPs []string) ([]Host, error) {
	if len(targetIPs) == 0 {
		return carrierHosts, nil
	}
	byIP := make(map[string]Host, len(carrierHosts))
	for _, h := range carrierHosts {
		byIP[h.IP] = h
	}
	seen := make(map[string]struct{}, len(targetIPs))
	selected := make([]Host, 0, len(targetIPs))
	for _, rawIP := range targetIPs {
		ip := strings.TrimSpace(rawIP)
		if ip == "" {
			return nil, types.ErrValidation("target_ips", "target_ips 不能包含空地址")
		}
		if _, dup := seen[ip]; dup {
			continue
		}
		h, ok := byIP[ip]
		if !ok {
			return nil, types.ErrValidation("target_ips", fmt.Sprintf("主机 %s 不属于当前应用部署载体", ip))
		}
		seen[ip] = struct{}{}
		selected = append(selected, h)
	}
	return selected, nil
}

func buildSafeUserEnv(envMap map[string]string) ([]EnvVar, error) {
	if len(envMap) == 0 {
		return nil, nil
	}
	keys := make([]string, 0, len(envMap))
	for k := range envMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]EnvVar, 0, len(keys))
	for _, k := range keys {
		if !customEnvKeyPattern.MatchString(k) {
			return nil, types.ErrValidation("env", fmt.Sprintf("环境变量名 %q 格式非法（须匹配 %s）", k, customEnvKeyPattern))
		}
		if strings.HasPrefix(k, "BKENV_") {
			return nil, types.ErrValidation("env", fmt.Sprintf("环境变量 %q 不允许使用 BKENV_ 保留前缀", k))
		}
		if _, reserved := reservedCustomEnvKey[k]; reserved {
			return nil, types.ErrValidation("env", fmt.Sprintf("环境变量 %q 为系统保留变量，禁止覆盖", k))
		}
		out = append(out, EnvVar{Name: k, Value: envMap[k]})
	}
	return out, nil
}

func buildCustomScriptEnv(
	rawConfig map[string]any,
	cfg *app.Config,
	rs *resolvedScript,
	operator string,
	userEnv []EnvVar,
) []EnvVar {
	var prevVersion string
	if applied, ok := rawConfig[pkgplugin.ConfigKeyAppliedOutput].(map[string]any); ok {
		prevVersion = cast.ToString(applied["package_version"])
	}
	envVars := []EnvVar{
		{Name: "BKENV_APP_NAME", Value: cast.ToString(rawConfig[keyComponentName])},
		{Name: "BKENV_ACTION", Value: "custom_action"},
		{Name: "BKENV_SCRIPT", Value: rs.File},
		{Name: "BKENV_CONFIGSET", Value: rs.ConfigSet},
		{Name: "BKENV_PACKAGE_SOURCE", Value: cfg.Package.Source},
		{Name: "BKENV_PACKAGE_VERSION", Value: cfg.Package.Version},
		{Name: "BKENV_PREV_PACKAGE_VERSION", Value: prevVersion},
		{Name: "BKENV_PACKAGE_PATH", Value: packagePath(cfg)},
		{Name: "BKENV_OPERATOR", Value: operator},
	}
	return append(envVars, userEnv...)
}

func sanitizeCustomStepName(file string) string {
	var b strings.Builder
	b.WriteString("op-")
	for _, r := range file {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
		if b.Len() >= maxCustomStepNameLen {
			break
		}
	}
	if b.Len() == 3 {
		b.WriteString("script")
	}
	return b.String()
}

func runScriptWithDetail(ctx context.Context, exec HostExecutor, req ScriptRequest) (ScriptExecutionResult, error) {
	if det, ok := exec.(DetailedScriptExecutor); ok {
		return det.RunScriptDetailed(ctx, req)
	}
	hosts, err := exec.RunScript(ctx, req)
	return ScriptExecutionResult{Hosts: hosts}, err
}

func buildCustomScriptOutput(
	now time.Time,
	rs *resolvedScript,
	hosts []Host,
	detail ScriptExecutionResult,
	operator string,
) map[string]any {
	targetIPs := make([]string, 0, len(hosts))
	for _, h := range hosts {
		targetIPs = append(targetIPs, h.IP)
	}
	hostResults := make([]map[string]any, 0, len(detail.Hosts))
	for _, h := range detail.Hosts {
		entry := map[string]any{
			"ip":        h.IP,
			"exit_code": h.ExitCode,
			"log_tail":  h.Tail,
		}
		if h.Name != "" {
			entry["name"] = h.Name
		}
		hostResults = append(hostResults, entry)
	}
	return map[string]any{
		"status": map[string]any{
			"ready":   true,
			"phase":   "ready",
			"message": fmt.Sprintf("custom script %s/%s succeeded", rs.ConfigSet, rs.File),
		},
		"last_custom_action": map[string]any{
			"action":            customActionRunScript,
			"configset":         rs.ConfigSet,
			"configset_version": rs.Version,
			"file":              rs.File,
			"sha256":            rs.SHA256,
			"hosts":             targetIPs,
			"job_link":          detail.JobLink,
			"operator":          operator,
			"executed_at":       now.UTC().Format(time.RFC3339),
			"result":            "success",
		},
		pkgplugin.OutputKeyStepResult: map[string]any{
			"configset":         rs.ConfigSet,
			"configset_version": rs.Version,
			"file":              rs.File,
			"job_link":          detail.JobLink,
			"hosts":             hostResults,
		},
	}
}
