package binaryapp

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/extapi/e2b"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

// shortCommandTimeout E2B 内部短命令（读状态、拉起、mkdir、chmod / mv）的单次超时。
const shortCommandTimeout = 30 * time.Second

// E2BClient E2B 控制面客户端（*e2b.Client 实现）。
type E2BClient interface {
	ConnectSandbox(ctx context.Context, sandboxID string) (*e2b.Session, error)
}

// sandboxSession envd 数据面会话。
type sandboxSession interface {
	Run(ctx context.Context, cmd string, timeout time.Duration) (*e2b.RunResult, error)
	WriteFile(ctx context.Context, path string, data []byte) error
}

type sandboxConnector interface {
	connect(ctx context.Context, sandboxID string) (sandboxSession, error)
}

type e2bConnector struct{ client E2BClient }

func (c e2bConnector) connect(ctx context.Context, sandboxID string) (sandboxSession, error) {
	s, err := c.client.ConnectSandbox(ctx, sandboxID)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// e2bExecutor 经 E2B envd 在 sandbox 载体实例上执行：按 hosts[].name（sandboxID）寻址，按主机并发，
// 同一步骤内复用会话。脚本在后台运行并轮询状态文件，步骤重入时按状态文件续跑。
type e2bExecutor struct {
	connector    sandboxConnector
	taskID       string
	scope        externalJobScope
	concurrency  int
	pollInterval time.Duration
	now          func() time.Time
	sleep        func(ctx context.Context, d time.Duration) error

	mu       sync.Mutex
	sessions map[string]sandboxSession
}

func newE2BExecutor(
	connector sandboxConnector, taskID string, concurrency int, pollInterval time.Duration,
	now func() time.Time, sleep func(ctx context.Context, d time.Duration) error,
) *e2bExecutor {
	if concurrency < 1 {
		concurrency = 1
	}
	return &e2bExecutor{
		connector: connector, taskID: taskID, concurrency: concurrency, pollInterval: pollInterval,
		now: now, sleep: sleep, sessions: map[string]sandboxSession{},
	}
}

// hostOutcome 单台主机的执行结果或错误。
type hostOutcome struct {
	result HostResult
	err    error
}

// forEachHost 按并发上限对每台主机执行 fn，结果按主机顺序返回。
func (e *e2bExecutor) forEachHost(
	ctx context.Context, hosts []Host, fn func(ctx context.Context, h Host) (HostResult, error),
) []hostOutcome {
	out := make([]hostOutcome, len(hosts))
	sem := make(chan struct{}, e.concurrency)
	var wg sync.WaitGroup
	for i, h := range hosts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				out[i] = hostOutcome{result: HostResult{IP: h.IP, Name: h.Name}, err: ctx.Err()}
				return
			}
			defer func() { <-sem }()
			r, err := fn(ctx, h)
			r.IP, r.Name = h.IP, h.Name
			out[i] = hostOutcome{result: r, err: err}
		}()
	}
	wg.Wait()
	return out
}

// collect 汇总各主机结果：连接 / 协议错误、异常退出与非 0 退出码均计入 HostFailureError。
func collect(step string, outcomes []hostOutcome) ([]HostResult, error) {
	results := make([]HostResult, 0, len(outcomes))
	fe := &HostFailureError{Step: step}
	for _, o := range outcomes {
		if o.err != nil {
			fe.Hosts = append(fe.Hosts, HostResult{
				IP: o.result.IP, Name: o.result.Name, Reason: "E2B 通道执行失败", Tail: redact.RedactText(o.err.Error()),
			})
			continue
		}
		if o.result.Reason != "" || o.result.ExitCode != 0 {
			fe.Hosts = append(fe.Hosts, o.result)
			continue
		}
		results = append(results, o.result)
	}
	if len(fe.Hosts) > 0 {
		return nil, fe
	}
	return results, nil
}

// session 取主机会话；同一主机只由一个 goroutine 操作，锁仅保护 map，connect 在锁外进行。
func (e *e2bExecutor) session(ctx context.Context, h Host, renew bool) (sandboxSession, error) {
	if !renew {
		e.mu.Lock()
		s, ok := e.sessions[h.Name]
		e.mu.Unlock()
		if ok {
			return s, nil
		}
	}
	if strings.TrimSpace(h.Name) == "" {
		return nil, fmt.Errorf("沙箱实例 %s 缺少 name（sandboxID）", h.IP)
	}
	s, err := e.connector.connect(ctx, h.Name)
	if err != nil {
		return nil, fmt.Errorf("连接沙箱 %s 失败，%s: %w", h.Name, unreachableHint, err)
	}
	e.mu.Lock()
	e.sessions[h.Name] = s
	e.mu.Unlock()
	return s, nil
}

// withSession 执行数据面操作；令牌失效（401 / 403）时重新 connect 并重试一次。
func (e *e2bExecutor) withSession(ctx context.Context, h Host, fn func(s sandboxSession) error) error {
	s, err := e.session(ctx, h, false)
	if err != nil {
		return err
	}
	err = fn(s)
	if !errors.Is(err, e2b.ErrUnauthorized) {
		return err
	}
	if s, err = e.session(ctx, h, true); err != nil {
		return err
	}
	return fn(s)
}

func (e *e2bExecutor) run(ctx context.Context, h Host, cmd string) (*e2b.RunResult, error) {
	var res *e2b.RunResult
	err := e.withSession(ctx, h, func(s sandboxSession) error {
		var err error
		res, err = s.Run(ctx, cmd, shortCommandTimeout)
		return err
	})
	return res, err
}

// runChecked 执行内置短命令，非 0 退出码转为主机结果。
func (e *e2bExecutor) runChecked(ctx context.Context, h Host, cmd string) (HostResult, error) {
	res, err := e.run(ctx, h, cmd)
	if err != nil {
		return HostResult{}, err
	}
	if res.ExitCode != 0 {
		return HostResult{ExitCode: res.ExitCode, Tail: redact.RedactText(outputTail(res))}, nil
	}
	return HostResult{}, nil
}

func (e *e2bExecutor) status(ctx context.Context, h Host, dir string, tailLines int) (runState, error) {
	if tailLines <= 0 {
		tailLines = failureTailLines
	}
	res, err := e.run(ctx, h, statusCommand(dir, tailLines))
	if err != nil {
		return runState{}, err
	}
	if res.ExitCode != 0 {
		return runState{}, fmt.Errorf("读取脚本状态失败（退出码 %d）: %s", res.ExitCode, outputTail(res))
	}
	return parseStatus(res.Stdout)
}

// outputTail 内置命令合并 Stdout / Stderr 后的末尾若干行。
func outputTail(res *e2b.RunResult) string {
	return tailLines(res.Stdout+res.Stderr, failureTailLines)
}

// RunScript 在全部沙箱实例上后台执行脚本并轮询状态。
func (e *e2bExecutor) RunScript(ctx context.Context, req ScriptRequest) ([]HostResult, error) {
	out, err := e.RunScriptDetailed(ctx, req)
	return out.Hosts, err
}

// RunScriptDetailed 在全部沙箱实例上后台执行脚本并返回包含可选脱敏日志的结果。
func (e *e2bExecutor) RunScriptDetailed(ctx context.Context, req ScriptRequest) (ScriptExecutionResult, error) {
	dir := e.scope.stateDir(e.taskID, req.Step)
	tailN := failureTailLines
	if req.CollectLogs {
		tailN = req.LogTailLines
		if tailN <= 0 {
			tailN = defaultCollectLogTailLines
		}
	}
	outcomes := e.forEachHost(ctx, req.Hosts, func(ctx context.Context, h Host) (HostResult, error) {
		script := e2bScriptWithArgs(req.Env, h.IP, req.Args, req.Body)
		return e.runOnHost(ctx, h, dir, script, req.Timeout, req.CollectLogs, tailN)
	})
	hosts, err := collect(req.Step, outcomes)
	return ScriptExecutionResult{Hosts: hosts}, err
}

// runOnHost 重入三分支：已成功结束则复用结果；仍在运行则继续轮询；未启动或上次失败则下发脚本并拉起。
func (e *e2bExecutor) runOnHost(
	ctx context.Context, h Host, dir, script string, timeout time.Duration, collectLogs bool, tailN int,
) (HostResult, error) {
	st, err := e.status(ctx, h, dir, tailN)
	if err != nil {
		return HostResult{}, err
	}
	if st.state == stateExited && st.exitCode == 0 {
		if collectLogs {
			return HostResult{Tail: redact.RedactText(tailLines(st.tail, tailN))}, nil
		}
		return HostResult{}, nil
	}
	if st.state != stateRunning {
		if err := e.start(ctx, h, dir, script); err != nil {
			return HostResult{}, err
		}
	}
	deadline := e.now().Add(timeout)
	for {
		if err := e.sleep(ctx, e.pollInterval); err != nil {
			return HostResult{}, err
		}
		if st, err = e.status(ctx, h, dir, tailN); err != nil {
			return HostResult{}, err
		}
		switch st.state {
		case stateExited:
			if st.exitCode == 0 {
				if collectLogs {
					return HostResult{Tail: redact.RedactText(tailLines(st.tail, tailN))}, nil
				}
				return HostResult{}, nil
			}
			return HostResult{ExitCode: st.exitCode, Tail: redact.RedactText(tailLines(st.tail, failureTailLines))}, nil
		case stateAbsent:
			return HostResult{
				Reason: fmt.Sprintf("后台脚本异常退出（状态目录 %s 无退出码），可能实例已重启", dir),
				Tail:   redact.RedactText(tailLines(st.tail, failureTailLines)),
			}, nil
		}
		if !e.now().Before(deadline) {
			res, err := e.run(ctx, h, killCommand(dir, failureTailLines))
			if err != nil {
				return HostResult{}, fmt.Errorf("脚本超时（%s）且终止失败: %w", timeout, err)
			}
			tail := fmt.Sprintf("脚本执行超时（%s），已终止", timeout)
			if log := tailLines(res.Stdout, failureTailLines); log != "" {
				tail += "\n" + log
			}
			return HostResult{ExitCode: exitKilled, Tail: redact.RedactText(tail)}, nil
		}
	}
}

// start 以 0700 文件下发脚本（正文不出现在命令行）并后台拉起。
func (e *e2bExecutor) start(ctx context.Context, h Host, dir, script string) error {
	if err := e.withSession(ctx, h, func(s sandboxSession) error {
		return s.WriteFile(ctx, path.Join(dir, "script.sh"), []byte(script))
	}); err != nil {
		return fmt.Errorf("下发脚本失败: %w", err)
	}
	res, err := e.run(ctx, h, startCommand(dir))
	if err != nil {
		return fmt.Errorf("启动脚本失败: %w", err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("启动脚本失败（退出码 %d）: %s", res.ExitCode, outputTail(res))
	}
	return nil
}

// WriteFiles mkdir 父目录 → 上传临时文件 → chmod + mv -f。
func (e *e2bExecutor) WriteFiles(ctx context.Context, step string, hosts []Host, files []FileSpec) error {
	if len(files) == 0 {
		return nil
	}
	outcomes := e.forEachHost(ctx, hosts, func(ctx context.Context, h Host) (HostResult, error) {
		if r, err := e.runChecked(ctx, h, mkdirScript(files)); err != nil || r.ExitCode != 0 {
			return r, err
		}
		for _, f := range files {
			if err := e.withSession(ctx, h, func(s sandboxSession) error {
				return s.WriteFile(ctx, f.Path+tmpFileSuffix, f.Content)
			}); err != nil {
				return HostResult{}, fmt.Errorf("上传 %s 失败: %w", f.Path, err)
			}
		}
		return e.runChecked(ctx, h, placeFilesScript(files))
	})
	_, err := collect(step, outcomes)
	return err
}
