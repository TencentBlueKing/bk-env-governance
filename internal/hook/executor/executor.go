package executor

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	hooktemplate "github.com/Tencent/bk-env-governance/internal/hook/template"
	"github.com/Tencent/bk-env-governance/pkg/redact"
	"github.com/Tencent/bk-env-governance/pkg/store/hookexecution"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

// terminalLogWriteTimeout 终态日志写库的超时，独立于 Hook 执行上下文。
const terminalLogWriteTimeout = 5 * time.Second

// HookExecutor resolves and runs lifecycle hook implementations.
type HookExecutor struct {
	templates *hooktemplate.Registry
	impls     *Registry
}

// New creates a HookExecutor backed by the provided template and implementation registries.
func New(templates *hooktemplate.Registry, impls *Registry) *HookExecutor {
	return &HookExecutor{templates: templates, impls: impls}
}

// Execute runs the hook described by ctx.
//   - It resolves the template from the template registry.
//   - It resolves the implementation from the impl registry.
//   - It writes running / executed / failed log entries to ctx.LogStore.
//   - If Required=false and the implementation returns an error, the error is
//     logged but NOT propagated as error; instead a diagnostic map is returned
//     (bk_hook_failed / bk_hook_error) so callers can surface outcome in task output.
//   - If IdempotentSkip=true and a prior log with status=executed exists, the
//     hook is skipped without re-running.
//   - If the prior log did not finish, its recorded output is passed to the
//     implementation as PreviousOutput so it can resume instead of re-creating
//     external resources.
func (e *HookExecutor) Execute(ctx HookCtx, input map[string]any) (map[string]any, error) {
	if ctx.Ctx == nil {
		ctx.Ctx = context.Background()
	}

	// 上一次执行记录决定本次行为：成功过则按幂等跳过；未走完则把已落盘的输出
	// 交给实现方续跑（如 bksops 已创建的任务号），避免重复创建外部资源。
	if prev := e.previousLog(ctx); prev != nil {
		if prev.Status == model.HookStatusExecuted {
			if ctx.IdempotentSkip {
				return nil, nil
			}
		} else {
			ctx.PreviousOutput = decodeJSONMap(prev.OutputValues)
		}
	}

	// Resolve template.
	tpl, err := e.templates.Resolve(ctx.TemplateRef, ctx.ComponentType, ctx.HookEvent)
	if err != nil {
		return nil, fmt.Errorf("hook template %q: %w", ctx.TemplateRef, err)
	}

	// Resolve implementation.
	impl := e.impls.Resolve(tpl.Implementation, ctx.ComponentType)
	if impl == nil {
		// Write failed log before returning.
		msg := fmt.Sprintf("hook implementation %q not registered", tpl.Implementation)
		_ = e.writeLog(ctx.Ctx, ctx, model.HookStatusFailed, msg, input, nil)
		return nil, fmt.Errorf("%s", msg)
	}

	// Create running log.
	logID, writeErr := e.writeRunningLog(ctx, input)
	if writeErr == nil {
		ctx.RecordOutput = func(out map[string]any) {
			_ = ctx.LogStore.UpdateStatus(ctx.Ctx, logID, hookexecution.StatusUpdate{
				Status:       model.HookStatusRunning,
				OutputValues: marshalOutput(out),
			})
		}
	}

	// Execute.
	out, execErr := impl.Execute(ctx, input)

	// 终态日志必须脱离 ctx 的取消：Hook 超时时 ctx 已经失效，沿用它会连同错误文案与
	// 已记录的外部任务号一起丢失，日志永远停在 running。
	logCtx, cancelLog := context.WithTimeout(context.WithoutCancel(ctx.Ctx), terminalLogWriteTimeout)
	defer cancelLog()

	now := time.Now()
	if execErr != nil {
		msg := safeStatusMessage(execErr)
		if writeErr == nil {
			_ = ctx.LogStore.UpdateStatus(logCtx, logID, hookexecution.StatusUpdate{
				Status:        model.HookStatusFailed,
				StatusMessage: msg,
				EndedAt:       &now,
			})
		} else {
			_ = e.writeLog(logCtx, ctx, model.HookStatusFailed, msg, input, nil)
		}
		if !ctx.Required {
			return map[string]any{
				"bk_hook_failed":   true,
				"bk_hook_error":    msg,
				"bk_hook_required": false,
			}, nil
		}
		return nil, execErr
	}

	// Success.
	outputJSON := marshalOutput(out)
	if writeErr == nil {
		_ = ctx.LogStore.UpdateStatus(logCtx, logID, hookexecution.StatusUpdate{
			Status:       model.HookStatusExecuted,
			EndedAt:      &now,
			OutputValues: outputJSON,
		})
	} else {
		_ = e.writeLog(logCtx, ctx, model.HookStatusExecuted, "", input, outputJSON)
	}

	return out, nil
}

// writeRunningLog persists a "running" entry and returns the log's DB ID.
func (e *HookExecutor) writeRunningLog(ctx HookCtx, input map[string]any) (uint64, error) {
	if ctx.LogStore == nil {
		return 0, fmt.Errorf("no log store")
	}
	inputJSON, _ := json.Marshal(redactMap(input, redact.ScopeHookInput))
	now := time.Now()
	envID := ctx.EnvironmentID
	log := &model.HookExecutionLog{
		ComponentID:   ctx.ComponentID,
		ComponentName: ctx.ComponentName,
		ComponentType: ctx.ComponentType,
		EnvironmentID: &envID,
		HookName:      ctx.HookName,
		TaskID:        ctx.TaskID,
		StepKey:       ctx.StepKey,
		HookEvent:     ctx.HookEvent,
		TemplateRef:   ctx.TemplateRef,
		Status:        model.HookStatusRunning,
		StartedAt:     &now,
		InputSnapshot: model.JSON(inputJSON),
	}
	if err := ctx.LogStore.Create(ctx.Ctx, log); err != nil {
		return 0, err
	}
	return log.ID, nil
}

// writeLog creates a complete log entry in one shot (used when running-log creation failed).
// dbCtx 与 ctx.Ctx 分开传入，便于终态日志脱离已超时的执行上下文。
func (e *HookExecutor) writeLog(
	dbCtx context.Context, ctx HookCtx, status, msg string, input map[string]any, output model.JSON,
) error {
	if ctx.LogStore == nil {
		return nil
	}
	inputJSON, _ := json.Marshal(redactMap(input, redact.ScopeHookInput))
	now := time.Now()
	envID := ctx.EnvironmentID
	log := &model.HookExecutionLog{
		ComponentID:   ctx.ComponentID,
		ComponentName: ctx.ComponentName,
		ComponentType: ctx.ComponentType,
		EnvironmentID: &envID,
		HookName:      ctx.HookName,
		TaskID:        ctx.TaskID,
		StepKey:       ctx.StepKey,
		HookEvent:     ctx.HookEvent,
		TemplateRef:   ctx.TemplateRef,
		Status:        status,
		StatusMessage: redact.RedactText(msg),
		StartedAt:     &now,
		EndedAt:       &now,
		InputSnapshot: model.JSON(inputJSON),
		OutputValues:  output,
	}
	return ctx.LogStore.Create(dbCtx, log)
}

// previousLog 返回该组件上该 Hook 的最近一次执行记录，没有或查询失败时返回 nil。
func (e *HookExecutor) previousLog(ctx HookCtx) *model.HookExecutionLog {
	if ctx.LogStore == nil {
		return nil
	}
	logs, err := ctx.LogStore.LatestByHookNames(ctx.Ctx, ctx.ComponentID, []string{ctx.HookName})
	if err != nil {
		return nil
	}
	return logs[ctx.HookName]
}

// marshalOutput 脱敏并序列化 Hook 输出；空输出返回 nil，避免覆盖已落盘的内容。
func marshalOutput(out map[string]any) model.JSON {
	if len(out) == 0 {
		return nil
	}
	b, err := json.Marshal(redactMap(out, redact.ScopeDefault))
	if err != nil {
		return nil
	}
	return model.JSON(b)
}

// decodeJSONMap 将日志中的 JSON 输出解回 map，失败时返回 nil。
func decodeJSONMap(raw model.JSON) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}

func redactMap(in map[string]any, scope redact.Scope) map[string]any {
	if in == nil {
		return nil
	}
	copied, err := redact.CopyAndRedact(in, redact.Options{Scope: scope})
	if err != nil {
		return map[string]any{}
	}
	out, ok := copied.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return out
}

func safeStatusMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := redact.RedactText(err.Error())
	// Avoid persisting huge unstructured payloads; keep a bounded safe summary.
	if len(msg) > 512 {
		return msg[:512] + "...(truncated)"
	}
	return msg
}
