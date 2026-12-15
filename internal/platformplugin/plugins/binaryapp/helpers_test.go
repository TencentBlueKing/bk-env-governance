package binaryapp

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	"github.com/Tencent/bk-env-governance/pkg/extapi/e2b"
	"github.com/Tencent/bk-env-governance/pkg/extapi/job"
)

// fakeClock 由 sleep 推进的虚拟时钟。
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock { return &fakeClock{t: time.Unix(1_700_000_000, 0)} }

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) sleep(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
	return nil
}

func testConfig() pluginconfig.BinaryAppConfig {
	cfg := pluginconfig.BinaryAppConfig{}
	cfg.Normalize()
	return cfg
}

// ==================== fake JOB ====================

type fakeJob struct {
	id     int64
	name   string
	script string
	hosts  []job.Host
	polls  int
}

// fakeJOB 内存版 JOB：作业提交后前 runningPolls 次查询为运行中，之后结束；
// 脚本含 failScript 时全部主机以退出码 failExit 失败（主机状态 failStatus，未设置时为 4）。
type fakeJOB struct {
	mu           sync.Mutex
	operator     string
	userAuth     auth.UserAuth
	nextID       int64
	jobs         map[int64]*fakeJob
	existing     []job.JobInstance
	statuses     map[int64]*job.InstanceStatus
	runningPolls int
	failScript   string
	failExit     int
	failStatus   int
	logs         map[string]string
	logErr       error
	submitErr    error

	scripts   []*job.ScriptRequest
	transfers []*job.TransferRequest
	pushes    []*job.PushConfigRequest
	logReqs   [][]job.Host
}

func newFakeJOB() *fakeJOB {
	return &fakeJOB{nextID: 100, jobs: map[int64]*fakeJob{}, statuses: map[int64]*job.InstanceStatus{}, logs: map[string]string{}}
}

func (f *fakeJOB) WithOperator(operator string) job.Client {
	return f.WithUserAuth(auth.UserAuth{Username: operator})
}

func (f *fakeJOB) WithUserAuth(userAuth auth.UserAuth) job.Client {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.operator = userAuth.Username
	f.userAuth = userAuth
	return f
}

func (f *fakeJOB) add(name, script string, hosts []job.Host) (*job.JobInstance, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.submitErr != nil {
		return nil, f.submitErr
	}
	f.nextID++
	f.jobs[f.nextID] = &fakeJob{id: f.nextID, name: name, script: script, hosts: hosts}
	return &job.JobInstance{JobInstanceID: f.nextID, Name: name, StepInstanceID: f.nextID * 10}, nil
}

func (f *fakeJOB) FastExecuteScript(_ context.Context, req *job.ScriptRequest) (*job.JobInstance, error) {
	f.mu.Lock()
	f.scripts = append(f.scripts, req)
	f.mu.Unlock()
	return f.add(req.TaskName, req.Script, req.Hosts)
}

func (f *fakeJOB) FastTransferFile(_ context.Context, req *job.TransferRequest) (*job.JobInstance, error) {
	f.mu.Lock()
	f.transfers = append(f.transfers, req)
	f.mu.Unlock()
	return f.add(req.TaskName, "", req.Hosts)
}

func (f *fakeJOB) PushConfigFile(_ context.Context, req *job.PushConfigRequest) (*job.JobInstance, error) {
	f.mu.Lock()
	f.pushes = append(f.pushes, req)
	f.mu.Unlock()
	return f.add(req.TaskName, "", req.Hosts)
}

func (f *fakeJOB) GetJobInstanceStatus(_ context.Context, _, id int64) (*job.InstanceStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if s, ok := f.statuses[id]; ok {
		return s, nil
	}
	j, ok := f.jobs[id]
	if !ok {
		return nil, fmt.Errorf("job %d not found", id)
	}
	j.polls++
	if j.polls <= f.runningPolls {
		return &job.InstanceStatus{Status: job.StatusRunning}, nil
	}
	failed := f.failScript != "" && strings.Contains(j.script, f.failScript)
	step := job.StepStatus{StepInstanceID: id * 10, Status: job.StatusSuccess}
	for _, h := range j.hosts {
		r := job.HostResult{HostID: h.HostID, CloudID: h.CloudID, IP: h.IP, Status: job.HostStatusSuccess}
		if failed {
			r.Status, r.ExitCode = 4, f.failExit
			if f.failStatus != 0 {
				r.Status = f.failStatus
			}
		}
		step.Hosts = append(step.Hosts, r)
	}
	st := &job.InstanceStatus{Finished: true, Status: job.StatusSuccess, Steps: []job.StepStatus{step}}
	if failed {
		st.Status = job.StatusFailed
		st.Steps[0].Status = job.StatusFailed
	}
	return st, nil
}

func (f *fakeJOB) BatchGetExecuteObjectLog(
	_ context.Context, _, _, _ int64, hosts []job.Host,
) ([]job.HostLog, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.logReqs = append(f.logReqs, hosts)
	if f.logErr != nil {
		return nil, f.logErr
	}
	var out []job.HostLog
	for _, h := range hosts {
		if c, ok := f.logs[h.IP]; ok {
			out = append(out, job.HostLog{HostID: h.HostID, IP: h.IP, Content: c})
		}
	}
	return out, nil
}

func (f *fakeJOB) GetJobInstanceList(_ context.Context, req *job.ListRequest) ([]job.JobInstance, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []job.JobInstance
	for _, j := range f.existing {
		if j.Name == req.Name {
			out = append(out, j)
		}
	}
	return out, nil
}

// ==================== fake E2B ====================

// fakeScript 单台沙箱上某个状态目录的后台脚本。
type fakeScript struct {
	started  bool
	running  int // 还需返回 running 的查询次数
	exitCode *int
	log      string
}

// fakeSandbox 内存版沙箱：识别平台生成的状态 / 启动 / kill 命令，其余命令返回退出码 0。
type fakeSandbox struct {
	id      string
	files   map[string][]byte
	scripts map[string]*fakeScript
	cmds    []string
}

type fakeE2B struct {
	mu        sync.Mutex
	sandboxes map[string]*fakeSandbox
	connects  map[string]int
	// runningPolls 新启动脚本在结束前返回 running 的次数
	runningPolls int
	// runningLog 新启动脚本运行中已产生的输出，kill 时作为日志末尾返回
	runningLog string
	// exitFor 按脚本内容决定退出码与日志；为 nil 时均为 0
	exitFor    func(sandboxID, script string) (int, string)
	connectErr error
	// unauthorized 每个沙箱前 N 次 Run 返回 ErrUnauthorized
	unauthorized int
	unauthLeft   map[string]int
	inFlight     int
	maxInFlight  int
	cmdHook      func(sandboxID, cmd string) (*e2b.RunResult, bool)
}

func newFakeE2B() *fakeE2B {
	return &fakeE2B{sandboxes: map[string]*fakeSandbox{}, connects: map[string]int{}, unauthLeft: map[string]int{}}
}

func (f *fakeE2B) box(id string) *fakeSandbox {
	b, ok := f.sandboxes[id]
	if !ok {
		b = &fakeSandbox{id: id, files: map[string][]byte{}, scripts: map[string]*fakeScript{}}
		f.sandboxes[id] = b
	}
	return b
}

func (f *fakeE2B) connect(_ context.Context, id string) (sandboxSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.connects[id]++
	if f.connectErr != nil {
		return nil, f.connectErr
	}
	if f.connects[id] == 1 {
		f.unauthLeft[id] = f.unauthorized
	}
	f.box(id)
	return &fakeSession{f: f, id: id}, nil
}

type fakeSession struct {
	f  *fakeE2B
	id string
}

func (s *fakeSession) WriteFile(_ context.Context, path string, data []byte) error {
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	s.f.box(s.id).files[path] = data
	return nil
}

// dirOf 提取平台命令首行 D='...' 中的状态目录。
func dirOf(cmd string) string {
	first, _, _ := strings.Cut(cmd, "\n")
	return strings.Trim(strings.TrimPrefix(first, "D="), "'")
}

func (s *fakeSession) Run(_ context.Context, cmd string, _ time.Duration) (*e2b.RunResult, error) {
	f := s.f
	f.mu.Lock()
	f.inFlight++
	if f.inFlight > f.maxInFlight {
		f.maxInFlight = f.inFlight
	}
	f.mu.Unlock()
	time.Sleep(time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inFlight--
	if f.unauthLeft[s.id] > 0 {
		f.unauthLeft[s.id]--
		return nil, e2b.ErrUnauthorized
	}
	b := f.box(s.id)
	b.cmds = append(b.cmds, cmd)
	if f.cmdHook != nil {
		if r, ok := f.cmdHook(s.id, cmd); ok {
			return r, nil
		}
	}
	dir := dirOf(cmd)
	switch {
	case strings.Contains(cmd, statusRunning):
		sc := b.scripts[dir]
		switch {
		case sc == nil || !sc.started && sc.exitCode == nil:
			return &e2b.RunResult{Stdout: statusAbsent + "\n"}, nil
		case sc.exitCode != nil:
			return &e2b.RunResult{Stdout: fmt.Sprintf("%s%d\n%s", statusExitPrefix, *sc.exitCode, sc.log)}, nil
		case sc.running > 0:
			sc.running--
			return &e2b.RunResult{Stdout: statusRunning + "\n"}, nil
		default:
			code, log := 0, ""
			if f.exitFor != nil {
				code, log = f.exitFor(s.id, string(b.files[dir+"/script.sh"]))
			}
			sc.exitCode, sc.log = &code, log
			return &e2b.RunResult{Stdout: fmt.Sprintf("%s%d\n%s", statusExitPrefix, code, log)}, nil
		}
	case strings.Contains(cmd, "setsid nohup"):
		b.scripts[dir] = &fakeScript{started: true, running: f.runningPolls, log: f.runningLog}
	case strings.Contains(cmd, "kill -9"):
		if sc := b.scripts[dir]; sc != nil {
			code := exitKilled
			sc.exitCode = &code
			return &e2b.RunResult{Stdout: sc.log}, nil
		}
	}
	return &e2b.RunResult{}, nil
}

// ==================== fake HostExecutor ====================

type fakeExecutor struct {
	scripts []ScriptRequest
	writes  [][]FileSpec
	err     error
}

func (f *fakeExecutor) RunScript(_ context.Context, req ScriptRequest) ([]HostResult, error) {
	f.scripts = append(f.scripts, req)
	if f.err != nil {
		return nil, f.err
	}
	out := make([]HostResult, 0, len(req.Hosts))
	for _, h := range req.Hosts {
		out = append(out, HostResult{IP: h.IP})
	}
	return out, nil
}

func (f *fakeExecutor) WriteFiles(_ context.Context, _ string, _ []Host, files []FileSpec) error {
	f.writes = append(f.writes, files)
	return f.err
}
