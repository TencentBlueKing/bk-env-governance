package executor

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/extapi/bksops"
)

const (
	// bksopsDefaultTimeout 单个 bksops Hook 的默认等待上限（未显式配置 timeout 时）。
	bksopsDefaultTimeout = 30 * time.Minute
	// bksopsPollInterval 轮询任务状态的间隔。一次发布可能并行几十个 Hook 各自轮询，
	// 间隔过短会在整个任务周期内持续给 bksops 施压，而建库建表类流程按分钟计，
	// 不需要秒级精度。
	bksopsPollInterval = 15 * time.Second
)

// BuiltinBKSops implements the "builtin-bksops" lifecycle hook.
// 它按 create → start → 轮询 get_task_status 的方式驱动一个标准运维(bksops)任务直至完成。
type BuiltinBKSops struct {
	client bksops.Client
}

// NewBuiltinBKSops 创建 bksops Hook 实现。
func NewBuiltinBKSops(client bksops.Client) *BuiltinBKSops {
	return &BuiltinBKSops{client: client}
}

// Name returns the hook implementation identifier.
func (b *BuiltinBKSops) Name() string { return "builtin-bksops" }

// ComponentType returns an empty string because this is a global hook implementation.
func (b *BuiltinBKSops) ComponentType() string { return "" }

// Execute 读取以下 input 字段并驱动标准运维任务：
//   - bk_biz_id       (string, 必填) 业务 ID
//   - template_id     (string, 必填) 流程模板 ID
//   - template_source (string, 可选) business(默认)/common
//   - task_name       (string, 可选) 任务名称，默认由组件与 Hook 事件生成
//   - operator        (string, 可选) 显式指定操作人；缺省取宿主任务的部署发起人(ctx.Operator)
//   - constants       (map 或 bfArray 行) 任务全局参数键值
//   - timeout         (int, 可选, 秒) 轮询等待上限，缺省 30 分钟
//
// 任务成功(FINISHED)→返回 {task_id, task_url, state}；FAILED/REVOKED/超时→返回 error。
func (b *BuiltinBKSops) Execute(ctx HookCtx, input map[string]any) (map[string]any, error) {
	if b.client == nil {
		return nil, fmt.Errorf("builtin-bksops: client not configured")
	}

	bizID := strings.TrimSpace(stringFromInput(input, "bk_biz_id"))
	if bizID == "" {
		return nil, fmt.Errorf("builtin-bksops: input.bk_biz_id is required")
	}
	templateID := strings.TrimSpace(stringFromInput(input, "template_id"))
	if templateID == "" {
		return nil, fmt.Errorf("builtin-bksops: input.template_id is required")
	}

	// 操作人优先取宿主任务的部署发起人，其次允许 input 显式覆盖；两者皆空则报错，
	// 不再回退到任何配置的默认用户。
	operator := strings.TrimSpace(ctx.Operator)
	if v := strings.TrimSpace(stringFromInput(input, "operator")); v != "" {
		operator = v
	}
	if operator == "" {
		return nil, fmt.Errorf(
			"builtin-bksops: operator is required (no deploy operator in context and input.operator is empty)")
	}
	templateSource := strings.TrimSpace(stringFromInput(input, "template_source"))
	taskName := strings.TrimSpace(stringFromInput(input, "task_name"))
	if taskName == "" {
		taskName = defaultBKSopsTaskName(ctx)
	}
	constants := constantsToStringMap(input["constants"])

	// 计算轮询等待上限，并据此收紧上下文。
	baseCtx := ctx.Ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	timeout := bksopsDefaultTimeout
	if secs := toFloat64(input["timeout"]); secs > 0 {
		timeout = time.Duration(secs) * time.Second
	}
	runCtx, cancel := context.WithTimeout(baseCtx, timeout)
	defer cancel()

	// 1. 续跑或创建任务
	taskID, taskURL, needStart, err := b.resumeTask(runCtx, ctx, bizID, operator)
	if err != nil {
		return nil, err
	}
	if taskID == "" {
		createResp, err := b.client.CreateTask(runCtx,
			&bksops.CreateTaskPathParas{
				BkBizID:    bizID,
				TemplateID: templateID,
				Operator:   operator,
			},
			&bksops.CreateTaskRequest{
				TaskName:       taskName,
				TemplateSource: templateSource,
				Constants:      constants,
			},
		)
		if err != nil {
			return nil, fmt.Errorf("builtin-bksops: create task: %w", err)
		}
		if createResp.Data == nil {
			return nil, fmt.Errorf("builtin-bksops: create task returned empty data")
		}
		taskID = fmt.Sprintf("%d", createResp.Data.TaskID)
		taskURL = createResp.Data.TaskURL
	}

	// 每次执行都把当前任务号写入本次日志。续跑也必须落盘，否则再次超时时，下一次重入
	// 只能看到一条没有任务号的新日志，进而重复创建 SOPS 任务。
	if ctx.RecordOutput != nil {
		ctx.RecordOutput(map[string]any{"task_id": taskID, "task_url": taskURL})
	}

	taskParas := &bksops.TaskPathParas{
		BkBizID:  bizID,
		TaskID:   taskID,
		Operator: operator,
	}

	// 2. 启动任务
	if needStart {
		if _, err := b.client.StartTask(runCtx, taskParas, &bksops.StartTaskRequest{}); err != nil {
			return nil, fmt.Errorf("builtin-bksops: start task %s: %w", taskID, err)
		}
	}

	// 3. 轮询任务状态直至终态
	state, err := b.pollUntilDone(runCtx, taskParas)
	out := map[string]any{
		"task_id":  taskID,
		"task_url": taskURL,
		"state":    state,
	}
	if err != nil {
		return nil, fmt.Errorf("builtin-bksops: task %s (url=%s): %w", taskID, taskURL, err)
	}
	return out, nil
}

// resumeTask 检查上一次执行是否已创建 SOPS 任务，并按该任务的实时状态决定本次动作：
//   - 无历史任务号，或历史任务已 FAILED/REVOKED：返回空 taskID，由调用方新建一单
//   - 历史任务 CREATED：接回该单，needStart=true 补一次 StartTask
//   - 其余状态(RUNNING/SUSPENDED/FINISHED)：接回该单直接轮询，
//     已完成的单在首次轮询即返回成功
//
// 状态一律现查 SOPS，不依赖落盘时的快照。查询失败时直接报错让本次 Hook 失败，
// 不回退到新建任务，避免网络抖动导致同一意图开出两张单。
func (b *BuiltinBKSops) resumeTask(
	runCtx context.Context, ctx HookCtx, bizID, operator string,
) (taskID, taskURL string, needStart bool, err error) {
	prevID := strings.TrimSpace(stringFromInput(ctx.PreviousOutput, "task_id"))
	if prevID == "" {
		return "", "", true, nil
	}

	paras := &bksops.TaskPathParas{BkBizID: bizID, TaskID: prevID, Operator: operator}
	resp, err := b.client.GetTaskStatus(runCtx, paras, &bksops.StartTaskRequest{})
	if err != nil {
		return "", "", false, fmt.Errorf("builtin-bksops: query previous task %s: %w", prevID, err)
	}
	state := ""
	if resp.Data != nil {
		state = resp.Data.State
	}

	switch bksops.TaskState(state) {
	case bksops.StateFailed, bksops.StateRevoked:
		// 上一单已在 SOPS 侧收敛为终态失败，重开一单是干净的。
		return "", "", true, nil
	default:
		return prevID, stringFromInput(ctx.PreviousOutput, "task_url"),
			bksops.TaskState(state) == bksops.StateCreated, nil
	}
}

// pollUntilDone 轮询任务状态，直到进入终态或上下文结束。
func (b *BuiltinBKSops) pollUntilDone(ctx context.Context, paras *bksops.TaskPathParas) (string, error) {
	ticker := time.NewTicker(bksopsPollInterval)
	defer ticker.Stop()

	check := func() (string, bool, error) {
		resp, err := b.client.GetTaskStatus(ctx, paras, &bksops.StartTaskRequest{})
		if err != nil {
			return "", false, err
		}
		state := ""
		if resp.Data != nil {
			state = resp.Data.State
		}
		switch bksops.TaskState(state) {
		case bksops.StateFinished:
			return state, true, nil
		case bksops.StateFailed:
			return state, true, fmt.Errorf("task state FAILED")
		case bksops.StateRevoked:
			return state, true, fmt.Errorf("task state REVOKED")
		default:
			return state, false, nil
		}
	}

	// 立即检查一次，避免固定等待一个间隔。
	if state, done, err := check(); done || err != nil {
		return state, err
	}

	for {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("polling stopped: %w", ctx.Err())
		case <-ticker.C:
			state, done, err := check()
			if done || err != nil {
				return state, err
			}
		}
	}
}

func defaultBKSopsTaskName(ctx HookCtx) string {
	name := ctx.ComponentName
	if name == "" {
		name = ctx.ComponentID
	}
	event := ctx.HookEvent
	if event == "" {
		event = "hook"
	}
	return fmt.Sprintf("bk-env-governance-%s-%s", name, event)
}

// stringFromInput 读取字符串字段（宽松处理非字符串标量）。
func stringFromInput(input map[string]any, key string) string {
	if input == nil {
		return ""
	}
	switch v := input[key].(type) {
	case nil:
		return ""
	case string:
		return v
	default:
		return fmt.Sprintf("%v", v)
	}
}

// constantsToStringMap 将 constants 归一为 map[string]string。
// input 源自 JSON 反序列化，因此只需支持两种形态：
//   - map[string]any：直接键值
//   - []any：bfArray 行对象 { "key"/"name", "value" }
func constantsToStringMap(raw any) map[string]string {
	out := map[string]string{}
	switch c := raw.(type) {
	case map[string]any:
		for k, v := range c {
			k = strings.TrimSpace(k)
			if k == "" {
				continue
			}
			out[k] = fmt.Sprintf("%v", v)
		}
	case []any:
		for _, row := range c {
			m, ok := row.(map[string]any)
			if !ok {
				continue
			}
			key := headerRowKey(m)
			if key == "" {
				continue
			}
			out[key] = fmt.Sprintf("%v", m["value"])
		}
	}
	return out
}
