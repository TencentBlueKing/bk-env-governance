package binaryapp

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/extapi/job"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

// jobLookback 重入时查找同名作业的时间窗口。
const jobLookback = 24 * time.Hour

// jobExecutor 经蓝鲸 JOB 在 cvm 载体主机上执行：单作业覆盖全部主机，作业名按任务 + 步骤确定以支持续跑。
type jobExecutor struct {
	client       job.Client
	bizID        int64
	taskID       string
	scope        externalJobScope
	account      string
	pollInterval time.Duration
	webURLTmpl   string
	now          func() time.Time
	sleep        func(ctx context.Context, d time.Duration) error
}

func (e *jobExecutor) jobName(step string) string {
	return e.scope.jobName(e.taskID, step)
}

func toJOBHosts(hosts []Host) []job.Host {
	out := make([]job.Host, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, job.Host{HostID: h.BkHostID, CloudID: h.BkCloudID, IP: h.IP})
	}
	return out
}

func hostIPs(hosts []Host) []string {
	ips := make([]string, 0, len(hosts))
	for _, h := range hosts {
		ips = append(ips, h.IP)
	}
	return ips
}

// RunScript 以单个 fast_execute_script 作业在全部主机执行脚本，作业超时等于脚本超时。
func (e *jobExecutor) RunScript(ctx context.Context, req ScriptRequest) ([]HostResult, error) {
	out, err := e.RunScriptDetailed(ctx, req)
	return out.Hosts, err
}

// RunScriptDetailed 执行脚本并返回包含作业链接及可选脱敏日志的执行详情。
func (e *jobExecutor) RunScriptDetailed(ctx context.Context, req ScriptRequest) (ScriptExecutionResult, error) {
	script := jobScriptWithArgs(req.Env, hostIPs(req.Hosts), req.Args, req.Body)
	submit := func() (*job.JobInstance, error) {
		return e.client.FastExecuteScript(ctx, &job.ScriptRequest{
			BizID: e.bizID, TaskName: e.jobName(req.Step), Script: script,
			Timeout: int(req.Timeout.Seconds()), Account: e.account, Hosts: toJOBHosts(req.Hosts),
		})
	}
	jobID, status, err := e.runJobWithStatus(ctx, req.Step, submit)
	if err != nil {
		return ScriptExecutionResult{}, err
	}
	results := hostResults(status, req.Hosts)
	if status.Succeeded() {
		if req.CollectLogs {
			tailN := req.LogTailLines
			if tailN <= 0 {
				tailN = defaultCollectLogTailLines
			}
			e.attachSuccessLogs(ctx, jobID, status, req.Hosts, results, tailN)
		}
		return ScriptExecutionResult{Hosts: results, JobLink: e.jobLink(jobID)}, nil
	}
	return ScriptExecutionResult{}, e.failure(ctx, req.Step, jobID, status, req.Hosts)
}

// WriteFiles 按父目录分组 push_config_file 下发临时文件，再以一次 fast_execute_script 完成 chmod + mv。
func (e *jobExecutor) WriteFiles(ctx context.Context, step string, hosts []Host, files []FileSpec) error {
	if len(files) == 0 {
		return nil
	}
	dirs, groups := groupByDir(files)
	for i, dir := range dirs {
		cfgFiles := make([]job.ConfigFile, 0, len(groups[dir]))
		for _, f := range groups[dir] {
			cfgFiles = append(cfgFiles, job.ConfigFile{Name: path.Base(f.Path) + tmpFileSuffix, Content: f.Content})
		}
		name := fmt.Sprintf("%s-push-%d", step, i+1)
		submit := func() (*job.JobInstance, error) {
			return e.client.PushConfigFile(ctx, &job.PushConfigRequest{
				BizID: e.bizID, TaskName: e.jobName(name), Account: e.account,
				TargetPath: dir, Files: cfgFiles, Hosts: toJOBHosts(hosts),
			})
		}
		if _, err := e.runJob(ctx, name, hosts, submit); err != nil {
			return err
		}
	}
	_, err := e.RunScript(ctx, ScriptRequest{
		Step: step + "-mv", Body: placeFilesScript(files), Timeout: shortJobTimeout, Hosts: hosts,
	})
	return err
}

// shortJobTimeout 平台内置短作业（落位、chmod / mv）的超时。
const shortJobTimeout = 300 * time.Second

// TransferFile 以 fast_transfer_file 将制品包分发到全部主机的 targetDir。
func (e *jobExecutor) TransferFile(
	ctx context.Context, step string, hosts []Host, source job.FileSource, targetDir string, timeout time.Duration,
) error {
	name := step + "-transfer"
	submit := func() (*job.JobInstance, error) {
		return e.client.FastTransferFile(ctx, &job.TransferRequest{
			BizID: e.bizID, TaskName: e.jobName(name), Timeout: int(timeout.Seconds()), Account: e.account,
			TargetPath: targetDir, Source: source, Hosts: toJOBHosts(hosts),
		})
	}
	_, err := e.runJob(ctx, name, hosts, submit)
	return err
}

func groupByDir(files []FileSpec) ([]string, map[string][]FileSpec) {
	var dirs []string
	groups := map[string][]FileSpec{}
	for _, f := range files {
		d := path.Dir(f.Path)
		if _, ok := groups[d]; !ok {
			dirs = append(dirs, d)
		}
		groups[d] = append(groups[d], f)
	}
	return dirs, groups
}

// runJob 续跑或提交作业并等待结束：同名作业运行中则继续轮询，已成功则复用结果，
// 已失败或不存在则重新提交（任务重试时不重复报告旧失败）。
func (e *jobExecutor) runJob(
	ctx context.Context, step string, hosts []Host, submit func() (*job.JobInstance, error),
) ([]HostResult, error) {
	jobID, status, err := e.runJobWithStatus(ctx, step, submit)
	if err != nil {
		return nil, err
	}
	results := hostResults(status, hosts)
	if status.Succeeded() {
		return results, nil
	}
	return nil, e.failure(ctx, step, jobID, status, hosts)
}

func (e *jobExecutor) runJobWithStatus(
	ctx context.Context, step string, submit func() (*job.JobInstance, error),
) (int64, *job.InstanceStatus, error) {
	jobID, status, err := e.resume(ctx, step)
	if err != nil {
		return 0, nil, err
	}
	if jobID == 0 {
		inst, err := submit()
		if err != nil {
			return 0, nil, fmt.Errorf("提交 JOB 作业 %s 失败: %w", e.jobName(step), err)
		}
		jobID = inst.JobInstanceID
	}
	for status == nil || !status.Finished {
		if status != nil {
			if err := e.sleep(ctx, e.pollInterval); err != nil {
				return 0, nil, err
			}
		}
		if status, err = e.client.GetJobInstanceStatus(ctx, e.bizID, jobID); err != nil {
			return 0, nil, fmt.Errorf("查询 JOB 作业 %d 状态失败: %w", jobID, err)
		}
	}
	return jobID, status, nil
}

func (e *jobExecutor) attachSuccessLogs(
	ctx context.Context, jobID int64, status *job.InstanceStatus,
	hosts []Host, results []HostResult, tailN int,
) {
	if len(status.Steps) == 0 || len(results) == 0 {
		return
	}
	last := status.Steps[len(status.Steps)-1]
	targets := make([]job.Host, 0, len(last.Hosts))
	for _, h := range last.Hosts {
		targets = append(targets, job.Host{HostID: h.HostID, CloudID: h.CloudID, IP: h.IP})
	}
	logs, err := e.failedHostLogs(ctx, jobID, last.StepInstanceID, targets)
	if err != nil {
		for i := range results {
			results[i].Tail = "拉取主机日志失败（可在作业详情查看）: " + err.Error()
		}
		return
	}
	nameByIP := make(map[string]string, len(hosts))
	for _, h := range hosts {
		nameByIP[h.IP] = h.Name
	}
	for i := range results {
		var content string
		if i < len(last.Hosts) {
			h := last.Hosts[i]
			var ok bool
			content, ok = logs["id:"+strconv.FormatInt(h.HostID, 10)]
			if !ok {
				content = logs["ip:"+results[i].IP]
			}
		} else {
			content = logs["ip:"+results[i].IP]
		}
		results[i].Name = nameByIP[results[i].IP]
		results[i].Tail = redact.RedactText(tailLines(content, tailN))
	}
}

// resume 查找近 24h 内的同名作业；返回 0 表示需要重新提交。
func (e *jobExecutor) resume(ctx context.Context, step string) (int64, *job.InstanceStatus, error) {
	now := e.now()
	list, err := e.client.GetJobInstanceList(ctx, &job.ListRequest{
		BizID: e.bizID, Name: e.jobName(step),
		StartTime: now.Add(-jobLookback).UnixMilli(), EndTime: now.UnixMilli(),
	})
	if err != nil {
		return 0, nil, fmt.Errorf("查询同名 JOB 作业失败: %w", err)
	}
	var latest *job.JobInstance
	for i := range list {
		if list[i].Name != e.jobName(step) {
			continue
		}
		if latest == nil || list[i].CreateTime > latest.CreateTime {
			latest = &list[i]
		}
	}
	if latest == nil {
		return 0, nil, nil
	}
	status, err := e.client.GetJobInstanceStatus(ctx, e.bizID, latest.JobInstanceID)
	if err != nil {
		return 0, nil, fmt.Errorf("查询 JOB 作业 %d 状态失败: %w", latest.JobInstanceID, err)
	}
	if status.Finished && !status.Succeeded() {
		return 0, nil, nil
	}
	return latest.JobInstanceID, status, nil
}

// hostResults 取作业最后一个步骤的主机结果；缺 IP 时按 bk_host_id 回填。
func hostResults(status *job.InstanceStatus, hosts []Host) []HostResult {
	if len(status.Steps) == 0 {
		return nil
	}
	ipByID := map[int64]string{}
	for _, h := range hosts {
		if h.BkHostID > 0 {
			ipByID[h.BkHostID] = h.IP
		}
	}
	step := status.Steps[len(status.Steps)-1]
	out := make([]HostResult, 0, len(step.Hosts))
	for _, h := range step.Hosts {
		ip := h.IP
		if ip == "" {
			ip = ipByID[h.HostID]
		}
		out = append(out, HostResult{IP: ip, ExitCode: h.ExitCode})
	}
	return out
}

// failure 汇总失败主机：退出码或主机异常状态 + 日志末尾 20 行（脱敏）+ 作业链接。
// 超时或未执行脚本（退出码 0）的主机展示 JOB 主机状态而非退出码；日志拉取失败时在主机详情中注明原因。
func (e *jobExecutor) failure(
	ctx context.Context, step string, jobID int64, status *job.InstanceStatus, hosts []Host,
) error {
	fe := &HostFailureError{Step: step, Link: e.jobLink(jobID)}
	if len(status.Steps) == 0 {
		fe.Hosts = []HostResult{{IP: "-", Reason: fmt.Sprintf("作业状态 %d，", status.Status) + unreachableHint}}
		return fe
	}
	last := status.Steps[len(status.Steps)-1]
	var failed []job.Host
	for _, h := range last.Hosts {
		if !h.Succeeded() {
			failed = append(failed, job.Host{HostID: h.HostID, CloudID: h.CloudID, IP: h.IP})
		}
	}
	logs, logErr := e.failedHostLogs(ctx, jobID, last.StepInstanceID, failed)
	byID, byIP := map[int64]Host{}, map[string]Host{}
	for _, h := range hosts {
		if h.BkHostID > 0 {
			byID[h.BkHostID] = h
		}
		byIP[h.IP] = h
	}
	for _, h := range last.Hosts {
		if h.Succeeded() {
			continue
		}
		carrierHost, ok := byID[h.HostID]
		ip := h.IP
		if ip == "" {
			ip = carrierHost.IP
		}
		if !ok {
			carrierHost = byIP[ip]
		}
		content, ok := logs["id:"+strconv.FormatInt(h.HostID, 10)]
		if !ok {
			content = logs["ip:"+ip]
		}
		content = tailLines(content, failureTailLines)
		r := HostResult{IP: ip, Name: carrierHost.Name, ExitCode: h.ExitCode}
		if h.TimedOut() || h.ExitCode == 0 {
			r.Reason = fmt.Sprintf("JOB 主机状态 %d（%s）", h.Status, job.HostStatusText(h.Status))
			if content == "" && logErr == nil && !h.TimedOut() {
				content = "Agent 异常或主机不可达，" + unreachableHint
			}
		}
		if logErr != nil {
			if content != "" {
				content += "\n"
			}
			content += "拉取主机日志失败（可在作业详情查看）: " + logErr.Error()
		}
		r.Tail = redact.RedactText(content)
		fe.Hosts = append(fe.Hosts, r)
	}
	if len(fe.Hosts) == 0 {
		fe.Hosts = []HostResult{{IP: "-", Reason: fmt.Sprintf("作业状态 %d", status.Status)}}
	}
	return fe
}

// failedHostLogs 拉取失败主机的脚本输出，按 id:<bk_host_id> / ip:<ip> 索引。
func (e *jobExecutor) failedHostLogs(
	ctx context.Context, jobID, stepInstanceID int64, failed []job.Host,
) (map[string]string, error) {
	logs := map[string]string{}
	if len(failed) == 0 {
		return logs, nil
	}
	entries, err := e.client.BatchGetExecuteObjectLog(ctx, e.bizID, jobID, stepInstanceID, failed)
	if err != nil {
		return logs, err
	}
	for _, l := range entries {
		if l.HostID > 0 {
			logs["id:"+strconv.FormatInt(l.HostID, 10)] = l.Content
		}
		if l.IP != "" {
			logs["ip:"+l.IP] = l.Content
		}
	}
	return logs, nil
}

func (e *jobExecutor) jobLink(jobID int64) string {
	if e.webURLTmpl == "" {
		return ""
	}
	return strings.NewReplacer(
		"{bk_biz_id}", strconv.FormatInt(e.bizID, 10),
		"{job_instance_id}", strconv.FormatInt(jobID, 10),
	).Replace(e.webURLTmpl)
}
