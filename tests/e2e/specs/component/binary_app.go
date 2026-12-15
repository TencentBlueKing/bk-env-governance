package component

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const (
	binaryAppTemplateName = "binary-app"
	binaryAppCarrierName  = "cvmGroup"
	binaryAppName         = "gameSvr"
	binaryAppTaskTimeout  = 3 * time.Minute
	binaryAppCFSIP        = "10.0.8.8"
	binaryAppCFSTarget    = "/data/game-svr"
	binaryAppDistTarget   = "/data/game-svr/pkgs/game-app-{version}.tar.gz"
	binaryAppSandboxName  = "sbxGroup"
	binaryAppSandboxImage = "mirrors.tencent.com/tencentos/tencentos4-gnome:latest"
)

// binaryAppHostSeq 为预置主机分配不重复的 bk_host_id 与内网 IP。
var binaryAppHostSeq atomic.Int64

// binaryAppEnv 二进制应用用例的公共上下文：独立空间 / 环境、系统模板 ID 与本轮 Mock。
type binaryAppEnv struct {
	c             *client.Client
	ctx           context.Context
	spaceID       string
	envID         string
	cvmTemplateID string
	appTemplateID string
	job           *setup.MockExtAPIServer
	hcm           *setup.MockHCmServer
	// e2b / sandboxTemplateID 仅沙箱载体用例经 withSandbox 设置
	e2b               *setup.MockE2BServer
	sandboxTemplateID string
	// marker 写入脚本正文，供 Mock 失败规则按片段只命中本用例
	marker string
}

// binaryAppHost 预置在 Mock HCM 的导入 CVM 主机。
type binaryAppHost struct {
	cloudID string
	ip      string
	hostID  int64
}

// binaryAppStep 任务步骤的断言视图。
type binaryAppStep struct {
	name     string
	status   string
	errMsg   string
	targetID string
	sequence int
	input    map[string]interface{}
	output   map[string]interface{}
}

// waitSystemTemplateID 轮询系统模板 ID：套件启动只等待 platform-plugin 实例健康，
// 系统模板注册可能稍晚完成，首个用例紧随启动执行时需短暂等待。
func waitSystemTemplateID(find func() string) string {
	deadline := time.Now().Add(30 * time.Second)
	for {
		if id := find(); id != "" || time.Now().After(deadline) {
			return id
		}
		time.Sleep(time.Second)
	}
}

// newBinaryAppEnv 本地进程模式下 platform-plugin 已接入 Mock JOB / Mock HCM 与 binary-app 开关；
// 外部环境（E2E_BASE_URL）无法注入 Mock，跳过。
func newBinaryAppEnv(t testctx.T) *binaryAppEnv {
	if usesExternalE2EBaseURL() {
		t.Skip("binary-app E2E 依赖本地进程模式注入的 Mock JOB / Mock HCM")
	}
	job, hcm := setup.CurrentMockExtAPIServer(), setup.CurrentMockHCmServer()
	if job == nil || hcm == nil {
		t.Skip("当前 E2E 轮次未启动 Mock JOB / Mock HCM")
	}
	c := e2e.NewClient()
	ctx := context.Background()
	appTemplateID := waitSystemTemplateID(func() string {
		return importedFindTemplateID(t, c, ctx, binaryAppTemplateName)
	})
	require.NotEmpty(t, appTemplateID, "platform-plugin 应注册系统 binary-app 模板")
	cvmTemplateID := waitSystemTemplateID(func() string { return cvmFindTemplateID(t, c, ctx) })
	require.NotEmpty(t, cvmTemplateID, "platform-plugin 应注册系统 cvm 模板")
	spaceID, envID := importedCreateSpaceEnv(t, c, ctx)
	ensureStarterToken(t, job)
	suffix := fixtures.RandomSuffix()
	return &binaryAppEnv{
		c: c, ctx: ctx, spaceID: spaceID, envID: envID,
		cvmTemplateID: cvmTemplateID, appTemplateID: appTemplateID,
		job: job, hcm: hcm, marker: "bae2e" + suffix[len(suffix)-8:],
	}
}

// ensureStarterToken 发起人（E2E 管理员）以 Cookie 登录访问平台，等待 environment-server 经 auth_api mock
// 换取其 access_token；mock JOB 只接受该令牌。已有有效令牌时直接返回。
func ensureStarterToken(t testctx.T, mock *setup.MockExtAPIServer) {
	if mock.AuthAPIToken(e2e.E2EAdminUserID) != "" {
		return
	}
	cookie := e2e.NewCookieClient()
	deadline := time.Now().Add(30 * time.Second)
	for mock.AuthAPIToken(e2e.E2EAdminUserID) == "" {
		if time.Now().After(deadline) {
			t.Fatalf("Cookie 登录后 environment-server 未换取 %s 的 access_token", e2e.E2EAdminUserID)
		}
		_, err := cookie.Space.List(context.Background(), 1, 1)
		require.NoError(t, err)
		time.Sleep(time.Second)
	}
	// auth_api mock 签发后 environment-server 才加密落库，留出写库时间。
	time.Sleep(500 * time.Millisecond)
}

// seedHosts 在 Mock HCM 预置 n 台运行中的主机（带 bk_host_id，供 JOB 按主机 ID 寻址）。
func (e *binaryAppEnv) seedHosts(n int) []binaryAppHost {
	hosts := make([]binaryAppHost, 0, n)
	for i := 0; i < n; i++ {
		seq := binaryAppHostSeq.Add(1)
		h := binaryAppHost{
			cloudID: fmt.Sprintf("ins-%s%02d", e.marker, i),
			ip:      fmt.Sprintf("10.77.%d.%d", seq/250%250, seq%250+1),
			hostID:  700000 + seq,
		}
		e.hcm.SeedCVMInstance(setup.MockCVMInstance{
			ID: "cvm-hcm-" + h.cloudID, CloudID: h.cloudID, Name: "ba-" + h.cloudID,
			Region: "ap-shanghai", Zone: "ap-shanghai-2", Status: "RUNNING",
			AccountID: importedAccountID, PrivateIPv4: h.ip, BkHostID: h.hostID,
		})
		hosts = append(hosts, h)
	}
	return hosts
}

// carrierSpec 以导入方式纳管预置主机的 cvm 载体。
func (e *binaryAppEnv) carrierSpec(hosts []binaryAppHost) map[string]interface{} {
	ids := make([]string, 0, len(hosts))
	for _, h := range hosts {
		ids = append(ids, h.cloudID)
	}
	return importedCanvasSpec(e.cvmTemplateID, binaryAppCarrierName, binaryAppCarrierName, map[string]interface{}{
		"bk_biz_id": importedBkBizID, "region": "ap-shanghai", "instance_ids": strings.Join(ids, ";"),
	})
}

// appSpec binary-app 画布组件规格。
func (e *binaryAppEnv) appSpec(input map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"templateId": e.appTemplateID, "name": binaryAppName, "displayName": binaryAppName,
		"componentRef": binaryAppName, "provider": "system", "instanceType": "managed", "inputConfig": input,
	}
}

// inputConfig 以夹具脚本与序列构造部署在 cvm 载体上的配置。
func (e *binaryAppEnv) inputConfig(pkg map[string]interface{}) map[string]interface{} {
	return fixtures.NewBinaryAppInputConfig("cvm", binaryAppCarrierName, e.marker, pkg)
}

func (e *binaryAppEnv) saveCanvas(specs ...map[string]interface{}) error {
	_, err := e.c.Environment.SaveCanvas(e.ctx, e.spaceID, e.envID, fixtures.NewSaveCanvasPayload(specs))
	return err
}

// deploy 发布环境并等待同步任务结束，结果须与 wantSuccess 一致；返回任务 ID。
func (e *binaryAppEnv) deploy(t testctx.T, wantSuccess bool) string {
	resp, err := e.c.Environment.Deploy(e.ctx, e.spaceID, e.envID)
	require.NoError(t, err)
	taskID := cvmExtractTaskID(resp.JSON)
	require.NotEmpty(t, taskID, "发布须返回任务 ID")
	e.requireTaskResult(t, taskID, wantSuccess)
	return taskID
}

func (e *binaryAppEnv) requireTaskResult(t testctx.T, taskID string, wantSuccess bool) {
	status := e.waitTask(t, taskID)
	if succeeded := status == "success"; succeeded != wantSuccess {
		cvmLogTaskDiagnostics(t, e.c, e.ctx, taskID)
		t.Fatalf("任务 %s 结束状态为 %s，期望成功=%v", taskID, status, wantSuccess)
	}
}

func (e *binaryAppEnv) waitTask(t testctx.T, taskID string) string {
	deadline := time.Now().Add(binaryAppTaskTimeout)
	for time.Now().Before(deadline) {
		resp, err := e.c.Task.Get(e.ctx, taskID)
		if err == nil {
			switch status := cvmTaskStatus(resp.JSON); status {
			case "success", "succeeded", "completed":
				return "success"
			case "failed", "error", "cancelled":
				return status
			}
		}
		time.Sleep(time.Second)
	}
	cvmLogTaskDiagnostics(t, e.c, e.ctx, taskID)
	t.Fatalf("任务 %s 未在 %v 内结束", taskID, binaryAppTaskTimeout)
	return ""
}

func (e *binaryAppEnv) componentID(t testctx.T, name string) string {
	return importedFindComponentID(t, e.c, e.ctx, e.spaceID, e.envID, name)
}

// deleteAndDeploy 标记组件待删除后发布环境；force 时不校验其他组件对它的依赖。
// 发布先启动删除任务，成功后由回调拉起剩余组件的同步任务；返回删除任务 ID。
func (e *binaryAppEnv) deleteAndDeploy(t testctx.T, componentID string, force, wantSuccess bool) string {
	_, err := e.c.Component.DeleteInstanceWithForce(e.ctx, componentID, force)
	require.NoError(t, err)
	resp, err := e.c.Environment.Deploy(e.ctx, e.spaceID, e.envID)
	require.NoError(t, err)
	deleteTaskID := cvmGetStringOptional(resp.JSON, "deleteTaskId")
	require.NotEmpty(t, deleteTaskID, "发布须返回删除任务 ID")
	e.requireTaskResult(t, deleteTaskID, wantSuccess)
	if syncTaskID := cvmExtractTaskID(resp.JSON); wantSuccess && syncTaskID != "" {
		e.requireTaskResult(t, syncTaskID, true)
	}
	return deleteTaskID
}

// jobs 返回本任务提交到 Mock JOB 的作业（作业名 bkenv-{task_id}-{step}[-suffix]）。
func (e *binaryAppEnv) jobs(taskID string) []setup.MockJOBInstance {
	return e.job.JOBInstancesByPrefix("bkenv-" + taskID + "-")
}

// requireJOB 取指定步骤（含后缀）的唯一作业。
func requireJOB(t testctx.T, jobs []setup.MockJOBInstance, taskID, step string) setup.MockJOBInstance {
	name := "bkenv-" + taskID + "-" + step
	var found []setup.MockJOBInstance
	for _, j := range jobs {
		if j.Name == name {
			found = append(found, j)
		}
	}
	require.Len(t, found, 1, "作业 %s 应提交且仅提交一次", name)
	return found[0]
}

// scriptJobSteps 按提交顺序返回本任务用户脚本作业对应的步骤名。
func scriptJobSteps(jobs []setup.MockJOBInstance, taskID string) []string {
	var steps []string
	for _, j := range jobs {
		step := strings.TrimPrefix(j.Name, "bkenv-"+taskID+"-")
		for _, name := range fixtures.BinaryAppScriptNames {
			if step == name && j.Kind == setup.MockJOBScript {
				steps = append(steps, step)
			}
		}
	}
	return steps
}

// taskSteps 按顺序号返回任务全部步骤。
func (e *binaryAppEnv) taskSteps(t testctx.T, taskID string) []binaryAppStep {
	resp, err := e.c.Task.GetWithSteps(e.ctx, taskID)
	require.NoError(t, err)
	var steps []binaryAppStep
	for _, raw := range cvmGetSlice(resp.JSON, "steps") {
		m, ok := raw.(map[string]interface{})
		if !ok {
			continue
		}
		seq, _ := m["sequence"].(float64)
		steps = append(steps, binaryAppStep{
			name:     cvmGetStringOptional(m, "name"),
			status:   cvmGetStringOptional(m, "status"),
			errMsg:   cvmGetStringOptional(cvmGetMap(m, "error"), "message"),
			targetID: cvmGetStringOptional(cvmGetMap(m, "target"), "id"),
			sequence: int(seq),
			input:    cvmGetMap(m, "inputParams"),
			output:   cvmGetMap(m, "outputResult"),
		})
	}
	sort.SliceStable(steps, func(i, j int) bool { return steps[i].sequence < steps[j].sequence })
	return steps
}

// requireReleaseSteps 断言应用的发布步骤名与顺序等于 want，且宿主步骤排在全部发布步骤之后；
// 返回按步骤名索引的发布步骤。
func (e *binaryAppEnv) requireReleaseSteps(
	t testctx.T, taskID, componentID string, want []string,
) map[string]binaryAppStep {
	prefix := binaryAppName + "-release-"
	var names []string
	byName := map[string]binaryAppStep{}
	lastRelease, hostSeq := -1, -1
	for _, s := range e.taskSteps(t, taskID) {
		if s.targetID != componentID {
			continue
		}
		if name, ok := strings.CutPrefix(s.name, prefix); ok {
			names = append(names, name)
			byName[name] = s
			lastRelease = s.sequence
		} else {
			hostSeq = s.sequence
		}
	}
	require.Equal(t, want, names, "发布步骤须与平台步骤 + sequences 一一对应")
	require.Less(t, lastRelease, hostSeq, "宿主步骤应排在全部发布步骤之后")
	return byName
}

func (e *binaryAppEnv) output(t testctx.T, componentID string) map[string]interface{} {
	out := importedGetOutputValues(t, e.c, e.ctx, componentID)
	if nested := cvmGetMap(out, "outputValues"); nested != nil {
		return nested
	}
	return out
}

func sortedStrings(values ...string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

// jobHostIDs 作业目标中按主机 ID 寻址的主机（按 IP 寻址的记为 ip:{ip}）。
func jobHostIDs(j setup.MockJOBInstance) []string {
	ids := make([]string, 0, len(j.Hosts))
	for _, h := range j.Hosts {
		if h.HostID > 0 {
			ids = append(ids, fmt.Sprint(h.HostID))
		} else {
			ids = append(ids, "ip:"+h.IP)
		}
	}
	return sortedStrings(ids...)
}

func bkrepoPackage(version string) map[string]interface{} {
	return map[string]interface{}{
		"source": "bkrepo", "version": version, "target": binaryAppDistTarget,
		"bkrepo": map[string]interface{}{"file_source_code": "bkrepo-e2e", "path": "generic/game-app-{version}.tar.gz"},
	}
}

func cfsPackage(version, subFolder string) map[string]interface{} {
	return map[string]interface{}{
		"source": "cfs", "version": version, "target": binaryAppCFSTarget,
		"cfs": map[string]interface{}{"ip": binaryAppCFSIP, "sub_folder": subFolder},
	}
}

// withSandbox 沙箱载体用例依赖 Mock 沙箱交付链路（sandbox 插件真实链路）与 Mock E2B；任一缺失时跳过。
func (e *binaryAppEnv) withSandbox(t testctx.T) *setup.MockE2BServer {
	e.e2b = setup.CurrentMockE2BServer()
	if e.e2b == nil || setup.CurrentMockSandboxServer() == nil {
		t.Skip("当前 E2E 轮次未启动 Mock 沙箱 / Mock E2B")
	}
	e.sandboxTemplateID = importedFindTemplateID(t, e.c, e.ctx, sandboxComponentType)
	require.NotEmpty(t, e.sandboxTemplateID, "platform-plugin 应注册系统 sandbox 模板")
	t.Cleanup(func() { e.e2b.SetRunningPolls(0) })
	return e.e2b
}

// sandboxSpec 托管沙箱载体；Mock 沙箱链路完成交付后实例就绪。
func (e *binaryAppEnv) sandboxSpec(replicas int) map[string]interface{} {
	return map[string]interface{}{
		"templateId": e.sandboxTemplateID, "name": binaryAppSandboxName, "displayName": binaryAppSandboxName,
		"componentRef": binaryAppSandboxName, "provider": "system", "instanceType": "managed",
		"inputConfig": map[string]interface{}{
			"replicas": replicas, "image": binaryAppSandboxImage,
			"spec":      map[string]interface{}{"cpu": 2, "memory": "4Gi"},
			"root_disk": map[string]interface{}{"size": "30Gi"},
		},
	}
}

// sandboxHosts 沙箱载体输出的实例：name 即 sandboxID（Mock E2B 按它寻址）。
func (e *binaryAppEnv) sandboxHosts(t testctx.T) []binaryAppHost {
	var hosts []binaryAppHost
	for _, raw := range cvmGetSlice(e.output(t, e.componentID(t, binaryAppSandboxName)), "hosts") {
		if m, ok := raw.(map[string]interface{}); ok {
			hosts = append(hosts, binaryAppHost{cloudID: cvmGetStringOptional(m, "name"), ip: cvmGetStringOptional(m, "ip")})
		}
	}
	return hosts
}

// jobsByStep 本任务指定步骤（含后缀）提交的作业数。
func jobsByStep(jobs []setup.MockJOBInstance, taskID, step string) int {
	count := 0
	for _, j := range jobs {
		if j.Name == "bkenv-"+taskID+"-"+step {
			count++
		}
	}
	return count
}

// retryTask 在同一任务上重试失败步骤，并等待任务成功。
// 重试接口返回后任务状态可能仍短暂停在 failed，先等它离开 failed 再等终态。
func (e *binaryAppEnv) retryTask(t testctx.T, taskID string) {
	_, err := e.c.Task.Retry(e.ctx, taskID)
	require.NoError(t, err)
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		if resp, err := e.c.Task.Get(e.ctx, taskID); err == nil && cvmTaskStatus(resp.JSON) != "failed" {
			break
		}
	}
	e.requireTaskResult(t, taskID, true)
}

var (
	binaryAppCreateSteps = []string{"prepare_package", "push_config", "deploy", "release", "start"}
	binaryAppUpdateSteps = []string{"prepare_package", "push_config", "stop", "deploy", "start"}
)

// TestBinaryApp_DistributeLifecycle 覆盖 US-1：分发更新创建 → 升版 → 仅改配置仍全量分发 → bkrepo 切换为源主机。
func TestBinaryApp_DistributeLifecycle(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(2)
	input := e.inputConfig(bkrepoPackage("2.3.1"))
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(input)))

	taskID := e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)
	e.requireReleaseSteps(t, taskID, componentID, binaryAppCreateSteps)

	jobs := e.jobs(taskID)
	transfer := requireJOB(t, jobs, taskID, "prepare_package-transfer")
	require.Equal(t, setup.MockJOBTransfer, transfer.Kind)
	require.Equal(t, "/data/game-svr/pkgs/.bkenv-tmp/"+taskID, transfer.TargetPath, "制品先分发到同盘暂存目录")
	require.Equal(t, fmt.Sprint(importedBkBizID), transfer.BizID)
	require.Equal(t, sortedStrings(fmt.Sprint(hosts[0].hostID), fmt.Sprint(hosts[1].hostID)), jobHostIDs(transfer),
		"有 bk_host_id 的主机按主机 ID 寻址")
	place := requireJOB(t, jobs, taskID, "prepare_package-mv")
	require.Contains(t, place.Script, "/data/game-svr/pkgs/game-app-2.3.1.tar.gz", "暂存文件原子落位到包路径")
	push := requireJOB(t, jobs, taskID, "push_config-push-1")
	require.Equal(t, "/data/conf", push.TargetPath)
	require.Equal(t, "marker: "+e.marker, push.Files["app.yaml.bkenv.tmp"])
	requireJOB(t, jobs, taskID, "push_config-mv")
	require.Equal(t, []string{"deploy", "release", "start"}, scriptJobSteps(jobs, taskID))
	start := requireJOB(t, jobs, taskID, "start")
	require.Contains(t, start.Script, "echo "+e.marker+"-start")
	require.Contains(t, start.Script, "export BKENV_ACTION='create'")
	require.Contains(t, start.Script, fmt.Sprintf("export BKENV_HOST_IPS='%s %s'", hosts[0].ip, hosts[1].ip))
	require.Contains(t, start.Script, "export BKENV_PACKAGE_PATH='/data/game-svr/pkgs/game-app-2.3.1.tar.gz'")

	out := e.output(t, componentID)
	require.Len(t, cvmGetSlice(out, "instances"), 2)
	require.Equal(t, sortedStrings(hosts[0].cloudID, hosts[1].cloudID),
		sortedStrings(strings.Split(cvmGetStringOptional(out, "instance_ids"), ",")...))
	require.Equal(t, sortedStrings(hosts[0].ip, hosts[1].ip),
		sortedStrings(strings.Split(cvmGetStringOptional(out, "instance_ips"), ",")...))
	require.Equal(t, "2.3.1", cvmGetStringOptional(out, "package_version"))

	// 升版：执行 update 序列并重新分发，脚本可取得上次成功的版本
	input["package"] = bkrepoPackage("2.3.2")
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(input)))
	taskID = e.deploy(t, true)
	e.requireReleaseSteps(t, taskID, componentID, binaryAppUpdateSteps)
	jobs = e.jobs(taskID)
	requireJOB(t, jobs, taskID, "prepare_package-transfer")
	require.Equal(t, []string{"stop", "deploy", "start"}, scriptJobSteps(jobs, taskID))
	start = requireJOB(t, jobs, taskID, "start")
	require.Contains(t, start.Script, "export BKENV_ACTION='update'")
	require.Contains(t, start.Script, "export BKENV_PREV_PACKAGE_VERSION='2.3.1'")
	require.Equal(t, "2.3.2", cvmGetStringOptional(e.output(t, componentID), "package_version"))

	// 仅改配置：仍全量分发制品（不做跳过分发），配置文件为新内容
	input["config_templates"] = []interface{}{
		map[string]interface{}{"path": "/data/conf/app.yaml", "content": "marker: " + e.marker + "-v2", "mode": "0644"},
	}
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(input)))
	taskID = e.deploy(t, true)
	e.requireReleaseSteps(t, taskID, componentID, binaryAppUpdateSteps)
	jobs = e.jobs(taskID)
	requireJOB(t, jobs, taskID, "prepare_package-transfer")
	pushed := requireJOB(t, jobs, taskID, "push_config-push-1")
	require.Equal(t, "marker: "+e.marker+"-v2", pushed.Files["app.yaml.bkenv.tmp"])

	// bkrepo → 源主机：创建后允许在两种分发来源间切换
	input["package"] = map[string]interface{}{
		"source": "host", "version": "2.3.2", "target": binaryAppDistTarget,
		"host": map[string]interface{}{
			"bk_cloud_id": 0, "ip": "198.51.100.28", "path": "/data/release/game-app-{version}.tar.gz",
		},
	}
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(input)))
	taskID = e.deploy(t, true)
	transfer = requireJOB(t, e.jobs(taskID), taskID, "prepare_package-transfer")
	require.Contains(t, fmt.Sprint(transfer.Source), "198.51.100.28", "制品从源主机分发")
	require.Contains(t, fmt.Sprint(transfer.Source), "/data/release/game-app-2.3.2.tar.gz")
	require.Equal(t, "host", cvmGetStringOptional(e.output(t, componentID), "package_source"))
}

// TestBinaryApp_CFSLifecycle 覆盖 US-2：CFS 挂载 → 源变更重挂 → 版本目录缺失失败 → 挂载点被占用失败。
func TestBinaryApp_CFSLifecycle(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(2)
	input := e.inputConfig(cfsPackage("2.3.1", "/game-svr"))
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(input)))

	taskID := e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)
	e.requireReleaseSteps(t, taskID, componentID, binaryAppCreateSteps)
	jobs := e.jobs(taskID)
	mount := requireJOB(t, jobs, taskID, "prepare_package")
	mark := "MARK='# bkenv:" + componentID + "'"
	require.Contains(t, mount.Script, mark, "fstab 行以本组件标记识别")
	require.Contains(t, mount.Script, "SRC='"+binaryAppCFSIP+":/game-svr'")
	require.Contains(t, mount.Script, "vers=4.0,ro,noresvport,_netdev,nofail")
	for _, j := range jobs {
		require.NotEqual(t, setup.MockJOBTransfer, j.Kind, "CFS 来源不分发制品")
	}
	require.Contains(t, requireJOB(t, jobs, taskID, "start").Script, "export BKENV_PACKAGE_PATH='/data/game-svr/2.3.1'")

	// 源变更：挂载脚本携带新源，按标记识别旧挂载后重挂
	input["package"] = cfsPackage("2.3.1", "/game-svr-v2")
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(input)))
	taskID = e.deploy(t, true)
	mount = requireJOB(t, e.jobs(taskID), taskID, "prepare_package")
	require.Contains(t, mount.Script, "SRC='"+binaryAppCFSIP+":/game-svr-v2'")
	require.Contains(t, mount.Script, mark)

	cases := []struct {
		name     string
		exitCode int
		hint     string
		log      string
	}{
		{name: "版本目录缺失", exitCode: 98, hint: "CFS 版本目录不存在", log: "bkenv: 版本目录 /data/game-svr/2.3.9 不存在"},
		{name: "挂载点被占用", exitCode: 96, hint: "挂载点已被其他源占用", log: "bkenv: 挂载点 /data/game-svr 已被 10.0.9.9:/other 占用"},
	}
	input["package"] = cfsPackage("2.3.9", "/game-svr-v2")
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(input)))
	for _, tc := range cases {
		e.job.JOBAddRule(setup.MockJOBRule{
			Fragment: mark, HostID: hosts[1].hostID, ExitCode: tc.exitCode, Log: tc.log, Times: 1,
		})
		taskID = e.deploy(t, false)
		steps := e.requireReleaseSteps(t, taskID, componentID, binaryAppUpdateSteps)
		prepare := steps["prepare_package"]
		require.Equal(t, "failed", prepare.status, tc.name)
		require.Contains(t, prepare.errMsg, fmt.Sprintf("[%s] 退出码 %d（%s）", hosts[1].ip, tc.exitCode, tc.hint), tc.name)
		require.Contains(t, prepare.errMsg, "步骤 prepare_package（挂载 CFS 包目录）", tc.name)
		require.Contains(t, prepare.errMsg, tc.log, tc.name)
		for _, name := range binaryAppUpdateSteps[1:] {
			require.NotEqual(t, "success", steps[name].status, "%s：后续步骤 %s 不应执行", tc.name, name)
		}
		require.Empty(t, scriptJobSteps(e.jobs(taskID), taskID), tc.name)
		require.Equal(t, "2.3.1", cvmGetStringOptional(e.output(t, componentID), "package_version"),
			"%s：输出保持上次成功值", tc.name)
	}
}

// TestBinaryApp_SaveRejected 覆盖 US-4：违反语义规则的配置在环境画布与组件服务保存时均被拒绝。
func TestBinaryApp_SaveRejected(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(1)
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts)))

	cases := []struct {
		name   string
		mutate func(input map[string]interface{})
		want   string
	}{
		{
			name: "image 来源用于 cvm 载体",
			mutate: func(in map[string]interface{}) {
				in["package"] = map[string]interface{}{"source": "image", "version": "1.0.0"}
			},
			want: "package.source=image 仅支持 sandbox 载体",
		},
		{
			name: "配置文件写入系统目录",
			mutate: func(in map[string]interface{}) {
				in["config_templates"] = []interface{}{map[string]interface{}{"path": "/etc/app.yaml", "content": "a: 1"}}
			},
			want: "不能为系统目录或其直接子路径",
		},
		{
			name: "序列引用未定义脚本",
			mutate: func(in map[string]interface{}) {
				sequences := cvmGetMap(cvmGetMap(in, "deploy"), "sequences")
				sequences["create"] = []interface{}{"deploy", "migrate"}
			},
			want: "migrate",
		},
		{
			name: "脚本使用平台保留名",
			mutate: func(in map[string]interface{}) {
				deploy := cvmGetMap(in, "deploy")
				deploy["scripts"] = append(cvmGetSlice(deploy, "scripts"),
					map[string]interface{}{"name": "cleanup", "content": "echo cleanup"})
			},
			want: "为平台保留步骤名",
		},
		{
			name: "CFS 挂载目录含版本占位符",
			mutate: func(in map[string]interface{}) {
				pkg := cfsPackage("1.0.0", "/game-svr")
				pkg["target"] = "/data/game-svr/{version}"
				in["package"] = pkg
			},
			want: "不能包含 {version}",
		},
	}
	for _, tc := range cases {
		input := e.inputConfig(bkrepoPackage("1.0.0"))
		tc.mutate(input)

		err := e.saveCanvas(e.carrierSpec(hosts), e.appSpec(input))
		require.Error(t, err, "画布：%s", tc.name)
		require.Contains(t, err.Error(), tc.want, "画布：%s", tc.name)

		payload := fixtures.NewComponentInstancePayload(e.appTemplateID)
		payload["inputConfig"] = input
		_, err = e.c.Component.CreateInstance(e.ctx, e.spaceID, e.envID, payload)
		require.Error(t, err, "组件服务：%s", tc.name)
		require.Contains(t, err.Error(), tc.want, "组件服务：%s", tc.name)
	}
	require.Empty(t, e.componentID(t, binaryAppName), "被拒绝的配置不应落库")
}

// TestBinaryApp_DeleteSequenceAndCleanup 覆盖 US-5：删除执行 delete 序列后按标记卸载 CFS，组件记录清理。
func TestBinaryApp_DeleteSequenceAndCleanup(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(2)
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(e.inputConfig(cfsPackage("2.3.1", "/game-svr")))))
	e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)

	taskID := e.deleteAndDeploy(t, componentID, false, true)
	e.requireReleaseSteps(t, taskID, componentID, []string{"stop", "cleanup"})
	jobs := e.jobs(taskID)
	require.Equal(t, []string{"stop"}, scriptJobSteps(jobs, taskID))
	require.Contains(t, requireJOB(t, jobs, taskID, "stop").Script, "export BKENV_ACTION='delete'")
	cleanup := requireJOB(t, jobs, taskID, "cleanup")
	require.Contains(t, cleanup.Script, "MARK='# bkenv:"+componentID+"'")
	require.Contains(t, cleanup.Script, "umount -l")
	require.Empty(t, e.componentID(t, binaryAppName), "删除成功后组件记录应清理")
}

// TestBinaryApp_DeleteFailureKeepsRecord 覆盖 US-5：delete 序列脚本失败时删除任务失败，组件记录保留。
func TestBinaryApp_DeleteFailureKeepsRecord(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(1)
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(e.inputConfig(bkrepoPackage("2.3.1")))))
	e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)

	e.job.JOBAddRule(setup.MockJOBRule{Fragment: "echo " + e.marker + "-stop", ExitCode: 3, Log: "stop failed", Times: 1})
	taskID := e.deleteAndDeploy(t, componentID, false, false)
	steps := e.requireReleaseSteps(t, taskID, componentID, []string{"stop", "cleanup"})
	require.Equal(t, "failed", steps["stop"].status)
	require.Contains(t, steps["stop"].errMsg, fmt.Sprintf("[%s] 退出码 3", hosts[0].ip))
	require.Contains(t, steps["stop"].errMsg, "stop failed")
	require.NotEqual(t, "success", steps["cleanup"].status)
	require.Equal(t, componentID, e.componentID(t, binaryAppName), "删除失败时组件记录保留")
}

// TestBinaryApp_DeleteAfterCarrierForceDeleted 覆盖 US-5：载体已被 force 删除时，发布步骤跳过主机操作，应用删除成功。
func TestBinaryApp_DeleteAfterCarrierForceDeleted(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(1)
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(e.inputConfig(cfsPackage("2.3.1", "/game-svr")))))
	e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	carrierID := e.componentID(t, binaryAppCarrierName)
	require.NotEmpty(t, componentID)
	require.NotEmpty(t, carrierID)

	// 导入的载体在发布时直接清理记录，不生成删除任务
	_, err := e.c.Component.DeleteInstanceWithForce(e.ctx, carrierID, true)
	require.NoError(t, err)
	e.deploy(t, true)
	require.Empty(t, e.componentID(t, binaryAppCarrierName), "载体应已删除")

	taskID := e.deleteAndDeploy(t, componentID, false, true)
	steps := e.requireReleaseSteps(t, taskID, componentID, []string{"stop", "cleanup"})
	for _, name := range []string{"stop", "cleanup"} {
		require.Equal(t, "carrier_not_found", cvmGetStringOptional(steps[name].output, "skipped"), name)
	}
	require.Empty(t, e.jobs(taskID), "载体不存在时不应提交 JOB 作业")
	require.Empty(t, e.componentID(t, binaryAppName), "应用删除成功")
}

// TestBinaryApp_SandboxCarrierViaJOB 覆盖 US-3：沙箱载体经 Mock 沙箱链路走真实 sandbox 插件就绪，
// 默认 binary_app.sandbox_executor=job 下二进制应用经 Mock JOB 执行（业务取沙箱输出 bk_biz_id，主机按 IP 寻址），
// 不调用 E2B；分发更新（bkrepo）无需载体额外配置；单台沙箱失败后同一任务重试成功，已成功的步骤不重新提交。
func TestBinaryApp_SandboxCarrierViaJOB(t testctx.T) {
	e := newBinaryAppEnv(t)
	e2b := e.withSandbox(t)
	input := fixtures.NewBinaryAppInputConfig("sandbox", binaryAppSandboxName, e.marker, bkrepoPackage("2.3.1"))
	require.NoError(t, e.saveCanvas(e.sandboxSpec(2), e.appSpec(input)))

	taskID := e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)
	e.requireReleaseSteps(t, taskID, componentID, binaryAppCreateSteps)

	boxes := e.sandboxHosts(t)
	require.Len(t, boxes, 2, "沙箱载体应输出 2 个就绪实例")
	sbxOut := e.output(t, e.componentID(t, binaryAppSandboxName))
	bizID, _ := sbxOut["bk_biz_id"].(float64)
	require.True(t, bizID > 0, "沙箱输出应携带交付业务 bk_biz_id")
	wantHosts := sortedStrings("ip:"+boxes[0].ip, "ip:"+boxes[1].ip)

	jobs := e.jobs(taskID)
	require.NotEmpty(t, jobs, "沙箱载体经 JOB 执行")
	for _, j := range jobs {
		require.Equal(t, fmt.Sprint(int64(bizID)), j.BizID, "作业 %s 所属业务取沙箱输出 bk_biz_id", j.Name)
		require.Equal(t, wantHosts, jobHostIDs(j), "沙箱主机无 bk_host_id，按 IP 寻址")
	}
	requireJOB(t, jobs, taskID, "prepare_package-transfer")
	require.Equal(t, "marker: "+e.marker, requireJOB(t, jobs, taskID, "push_config-push-1").Files["app.yaml.bkenv.tmp"])
	require.Equal(t, []string{"deploy", "release", "start"}, scriptJobSteps(jobs, taskID))
	for _, b := range boxes {
		require.Equal(t, 0, e2b.ConnectCount(b.cloudID), "%s 不应经 E2B 执行", b.cloudID)
	}
	out := e.output(t, componentID)
	require.Len(t, cvmGetSlice(out, "instances"), 2)

	// 升版时第二台沙箱的 start 失败一次：任务失败并报告该实例；重试后只重新提交失败的步骤
	e.job.JOBAddRule(setup.MockJOBRule{
		Fragment: "echo " + e.marker + "-start", HostIP: boxes[1].ip, ExitCode: 3, Log: "start failed", Times: 1,
	})
	input["package"] = bkrepoPackage("2.3.2")
	require.NoError(t, e.saveCanvas(e.sandboxSpec(2), e.appSpec(input)))
	taskID = e.deploy(t, false)
	steps := e.requireReleaseSteps(t, taskID, componentID, binaryAppUpdateSteps)
	require.Equal(t, "failed", steps["start"].status)
	require.Contains(t, steps["start"].errMsg, fmt.Sprintf("[%s (%s)] 退出码 3", boxes[1].ip, boxes[1].cloudID),
		"沙箱实例以 IP (sandboxID) 标识")
	require.Contains(t, steps["start"].errMsg, "start failed")
	require.NotContains(t, steps["start"].errMsg, boxes[0].ip, "只报告失败的实例")

	e.retryTask(t, taskID)
	jobs = e.jobs(taskID)
	require.Equal(t, 2, jobsByStep(jobs, taskID, "start"), "失败的 start 重新提交一次")
	require.Equal(t, 1, jobsByStep(jobs, taskID, "deploy"), "重试不重跑已成功的步骤")
	require.Equal(t, "2.3.2", cvmGetStringOptional(e.output(t, componentID), "package_version"))
}

// TestBinaryApp_RetryAfterSingleHostFailure 覆盖重试：cvm 载体单台主机脚本失败后，同一任务重试成功；
// 已成功的步骤复用同名作业不重新提交，失败步骤重新提交一次。
func TestBinaryApp_RetryAfterSingleHostFailure(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(2)
	e.job.JOBAddRule(setup.MockJOBRule{
		Fragment: "echo " + e.marker + "-start", HostID: hosts[1].hostID, ExitCode: 3, Log: "start failed", Times: 1,
	})
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(e.inputConfig(bkrepoPackage("2.3.1")))))

	taskID := e.deploy(t, false)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)
	steps := e.requireReleaseSteps(t, taskID, componentID, binaryAppCreateSteps)
	require.Equal(t, "failed", steps["start"].status)
	require.Contains(t, steps["start"].errMsg, fmt.Sprintf("[%s] 退出码 3", hosts[1].ip))
	require.Contains(t, steps["start"].errMsg, "start failed")

	e.retryTask(t, taskID)
	jobs := e.jobs(taskID)
	require.Equal(t, 2, jobsByStep(jobs, taskID, "start"), "失败的 start 重新提交一次")
	for _, step := range []string{"prepare_package-transfer", "push_config-push-1", "deploy", "release"} {
		require.Equal(t, 1, jobsByStep(jobs, taskID, step), "已成功的 %s 不重新提交", step)
	}
	out := e.output(t, componentID)
	require.Len(t, cvmGetSlice(out, "instances"), 2)
	require.Equal(t, "2.3.1", cvmGetStringOptional(out, "package_version"))
}

const binaryAppDBName = "appDB"

// dbAccountSpec 以带账号策略 policies.accounts[] 的 DBM MySQL 作为携带密码的上游，返回其画布规格与账号名。
// 画布不编辑策略且保存时不加密策略密码，因此先经组件服务创建（密码加密落库），画布按 componentId 沿用。
func (e *binaryAppEnv) dbAccountSpec(t testctx.T, password string) (map[string]interface{}, string) {
	startMockDBMForDocker(t)
	dbmCurrentMockServer(t)
	account := "u_" + e.marker
	payload := fixtures.NewDBMMySQLManagedPayload(dbmFindTemplateID(t), "e2e-bin-"+e.marker)
	payload["name"], payload["displayName"], payload["componentRef"] = binaryAppDBName, binaryAppDBName, binaryAppDBName
	payload["policies"] = map[string]interface{}{"accounts": []interface{}{map[string]interface{}{
		"name": account, "password": password,
		"grants": []interface{}{map[string]interface{}{"access_db": "app_db", "dml": []string{"select"}}},
	}}}
	resp, err := e.c.Component.CreateInstance(e.ctx, e.spaceID, e.envID, payload)
	require.NoError(t, err)
	inst := dbmGetMap(t, resp.JSON, "instance")
	return map[string]interface{}{
		"componentId": dbmExtractComponentID(resp.JSON), "templateId": payload["templateId"],
		"name": binaryAppDBName, "displayName": binaryAppDBName, "componentRef": binaryAppDBName,
		"provider": dbmGetStringOptional(inst, "provider"), "instanceType": dbmGetStringOptional(inst, "instanceType"),
		"inputConfig": payload["inputConfig"],
	}, account
}

// requireNoSecret 断言任意结构序列化后不含密码明文。
func requireNoSecret(t testctx.T, v interface{}, secret, what string) {
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	require.NotContains(t, string(raw), secret, "%s 不应出现密码明文", what)
}

// TestBinaryApp_SecretOnlyReachesHosts 覆盖 SC-02（插件出口）：配置模板以 {{ }} 引用上游密码，
// 主机收到渲染后内容；发布步骤的 config、步骤产物、失败信息与组件输出均无明文。
// 任务详情的 render_data 与上游组件自身 config 仍含明文，属既有限制，不在此断言。
func TestBinaryApp_SecretOnlyReachesHosts(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(1)
	secret := "Bk_" + e.marker + "_9#"
	db, account := e.dbAccountSpec(t, secret)
	input := e.inputConfig(bkrepoPackage("2.3.1"))
	input["config_templates"] = []interface{}{map[string]interface{}{
		"path": "/data/conf/app.yaml", "mode": "0600",
		"content": "marker: " + e.marker +
			"\npassword: {{ ." + binaryAppDBName + ".__policies.accounts." + account + ".password }}",
	}}
	e.job.JOBAddRule(setup.MockJOBRule{
		Fragment: "echo " + e.marker + "-start", ExitCode: 3, Log: "db connect failed password=" + secret, Times: 1,
	})
	app := e.appSpec(input)
	app["dependencies"] = []interface{}{map[string]interface{}{
		"componentId": db["componentId"], "componentRef": binaryAppDBName, "isRequired": true,
	}}
	require.NoError(t, e.saveCanvas(db, e.carrierSpec(hosts), app))

	taskID := e.deploy(t, false)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)
	steps := e.requireReleaseSteps(t, taskID, componentID, binaryAppCreateSteps)
	require.Equal(t, "failed", steps["start"].status)
	require.Contains(t, steps["start"].errMsg, "password=******", "失败输出经脱敏")
	requireNoSecret(t, steps["start"].errMsg, secret, "失败信息")

	e.retryTask(t, taskID)
	rendered := "marker: " + e.marker + "\npassword: " + secret
	jobs := e.jobs(taskID)
	require.Equal(t, rendered, requireJOB(t, jobs, taskID, "push_config-push-1").Files["app.yaml.bkenv.tmp"],
		"主机收到渲染后的配置")
	for _, j := range jobs {
		if j.Name != "bkenv-"+taskID+"-push_config-push-1" {
			requireNoSecret(t, j, secret, "作业 "+j.Name)
		}
	}

	for _, s := range e.taskSteps(t, taskID) {
		if s.targetID != componentID {
			continue
		}
		requireNoSecret(t, s.input["config"], secret, "步骤 "+s.name+" 的 config")
		requireNoSecret(t, s.output, secret, "步骤 "+s.name+" 的产物")
		requireNoSecret(t, s.errMsg, secret, "步骤 "+s.name+" 的失败信息")
	}
	pushConfig, err := json.Marshal(steps["push_config"].input["config"])
	require.NoError(t, err)
	require.Contains(t, string(pushConfig), "{{ ."+binaryAppDBName, "步骤 config 存模板原文")

	out := e.output(t, componentID)
	requireNoSecret(t, out, secret, "组件输出")
	files := cvmGetSlice(out, "files")
	require.Len(t, files, 1)
	sum := sha256.Sum256([]byte(rendered))
	require.Equal(t, hex.EncodeToString(sum[:]), cvmGetStringOptional(files[0].(map[string]interface{}), "sha256"),
		"产物只记渲染后内容的 sha256")
}

// TestBinaryApp_StarterTokenRejectedThenRelogin 发起人令牌被 JOB 拒绝：作废令牌并提示网页登录；
// 未登录前重试仍提示登录；Cookie 登录换取新令牌后同一任务重试成功。
func TestBinaryApp_StarterTokenRejectedThenRelogin(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(1)
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(e.inputConfig(bkrepoPackage("2.3.1")))))
	before := e.job.AuthAPIExchangeCount(e2e.E2EAdminUserID)
	e.job.AuthAPIRevoke(e2e.E2EAdminUserID)

	taskID := e.deploy(t, false)
	componentID := e.componentID(t, binaryAppName)
	steps := e.requireReleaseSteps(t, taskID, componentID, binaryAppCreateSteps)
	notLoggedIn := fmt.Sprintf("用户 %s 尚未在平台网页登录", e2e.E2EAdminUserID)
	require.Equal(t, "failed", steps["prepare_package"].status)
	require.Contains(t, steps["prepare_package"].errMsg, notLoggedIn)
	require.Empty(t, e.jobs(taskID), "被拒绝的令牌不应产生作业")

	_, err := e.c.Task.Retry(e.ctx, taskID)
	require.NoError(t, err)
	require.NotEqual(t, "success", e.waitTask(t, taskID), "登录前重试仍应失败")
	steps = e.requireReleaseSteps(t, taskID, componentID, binaryAppCreateSteps)
	require.Contains(t, steps["prepare_package"].errMsg, notLoggedIn)

	time.Sleep(1100 * time.Millisecond) // 越过 E2E 观察节流
	ensureStarterToken(t, e.job)
	require.True(t, e.job.AuthAPIExchangeCount(e2e.E2EAdminUserID) > before, "重新登录应重新换取令牌")
	e.retryTask(t, taskID)
	require.Equal(t, 1, jobsByStep(e.jobs(taskID), taskID, "start"))
}

// TestBinaryApp_RunScriptLifecycle 覆盖 binary-app 自定义动作 run_script：
// 配置集最新版冻结、参数校验、位置参数安全转义、目标主机子集、_step_result 日志采集（不污染 instances[]），
// 以及失败后保留运行态并释放单实例互斥锁。
func TestBinaryApp_RunScriptLifecycle(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(2)
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(e.inputConfig(bkrepoPackage("2.3.1")))))
	e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)

	// 1. 验证模板已声明 run_script 自定义动作及 inputSchema
	instResp, err := e.c.Component.GetInstance(e.ctx, componentID)
	require.NoError(t, err)
	tplID := instResp.JSON["instance"].(map[string]interface{})["templateId"].(string)
	tplResp, err := e.c.Component.GetTemplate(e.ctx, tplID)
	require.NoError(t, err)
	managed := tplResp.JSON["template"].(map[string]interface{})["instanceTypes"].(map[string]interface{})["managed"]
	actions := managed.(map[string]interface{})["lifecycle"].(map[string]interface{})["customActions"].([]interface{})
	actionNames := make([]string, 0, len(actions))
	for _, a := range actions {
		actionNames = append(actionNames, a.(map[string]interface{})["name"].(string))
	}
	require.Contains(t, actionNames, "run_script")
	require.Contains(t, actionNames, "stop")
	require.Contains(t, actionNames, "start")

	// 2. 创建空间配置集并更新到 v2，确认执行时按最新版本冻结脚本内容
	opsName := "ops-" + e.marker
	createConfigSet(t, e.c, e.ctx, e.spaceID, opsName, "reload.sh", "echo "+e.marker+"-v1")
	t.Cleanup(func() { _, _ = e.c.ConfigSet.Delete(e.ctx, e.spaceID, opsName) })
	updateConfigSet(t, e.c, e.ctx, e.spaceID, opsName, 1,
		"reload.sh", "echo "+e.marker+"-v2\necho \"$1\"\necho \"$DRY_RUN\"")

	// 3. 参数/配置集预检拒绝
	badResp, err := e.c.Component.ExecuteAction(e.ctx, e.spaceID, componentID, "run_script", map[string]interface{}{
		"configset": opsName,
	})
	requireHTTPStatus(t, badResp, err, http.StatusBadRequest, "缺少必填 file 应返回 400")
	missingResp, err := e.c.Component.ExecuteAction(e.ctx, e.spaceID, componentID, "run_script", map[string]interface{}{
		"configset": opsName, "file": "missing.sh",
	})
	requireHTTPStatus(t, missingResp, err, http.StatusBadRequest, "配置集文件不存在应返回 400")

	// 4. 在第 2 台主机子集执行脚本（含空白与特殊字符参数及环境变量）
	resp, err := e.c.Component.ExecuteAction(e.ctx, e.spaceID, componentID, "run_script", map[string]interface{}{
		"configset":       opsName,
		"file":            "reload.sh",
		"args":            []interface{}{"arg with space", "$(id)"},
		"env":             map[string]interface{}{"DRY_RUN": "true"},
		"target_ips":      []interface{}{hosts[1].ip},
		"timeout_seconds": 120,
	})
	require.NoError(t, err)
	taskID := cvmGetStringOptional(resp.JSON, "taskId")
	require.NotEmpty(t, taskID)
	e.requireTaskResult(t, taskID, true)

	jobs := e.jobs(taskID)
	require.Len(t, jobs, 1, "只应在指定单台主机提交 1 个作业")
	job := jobs[0]
	require.Equal(t, []string{fmt.Sprint(hosts[1].hostID)}, jobHostIDs(job))
	require.Contains(t, job.Script, "echo "+e.marker+"-v2")
	require.Contains(t, job.Script, "set -- 'arg with space' '$(id)'")
	require.Contains(t, job.Script, "export DRY_RUN='true'")

	steps := e.taskSteps(t, taskID)
	require.Len(t, steps, 1)
	stepRes := cvmGetMap(steps[0].output, "_step_result")
	require.NotNil(t, stepRes, "步骤产出应携带 _step_result")
	require.Equal(t, opsName, cvmGetStringOptional(stepRes, "configset"))
	require.Equal(t, "reload.sh", cvmGetStringOptional(stepRes, "file"))
	require.Len(t, cvmGetSlice(stepRes, "hosts"), 1)

	out := e.output(t, componentID)
	require.Nil(t, out["_step_result"], "_step_result 不应污染组件持久化输出")
	require.Len(t, cvmGetSlice(out, "instances"), 2, "原 instances[] 应完整保留")
	lastAction := cvmGetMap(out, "last_custom_action")
	require.NotNil(t, lastAction)
	require.Equal(t, "run_script", cvmGetStringOptional(lastAction, "action"))
	require.Equal(t, "success", cvmGetStringOptional(lastAction, "status"))

	// 5. 脚本失败：脱敏错误、组件保持 running、释放互斥锁以便再次触发
	secret := "Ops_" + e.marker + "_Pw#"
	e.job.JOBAddRule(setup.MockJOBRule{
		Fragment: e.marker + "-v2", ExitCode: 5, Log: "password=" + secret + " failed", Times: 1,
	})
	failResp, err := e.c.Component.ExecuteAction(e.ctx, e.spaceID, componentID, "run_script", map[string]interface{}{
		"configset":  opsName,
		"file":       "reload.sh",
		"target_ips": []interface{}{hosts[0].ip},
	})
	require.NoError(t, err)
	failTaskID := cvmGetStringOptional(failResp.JSON, "taskId")
	require.NotEmpty(t, failTaskID)
	e.requireTaskResult(t, failTaskID, false)

	failSteps := e.taskSteps(t, failTaskID)
	require.Len(t, failSteps, 1)
	requireNoSecret(t, failSteps[0].errMsg, secret, "自定义脚本失败信息")
	require.Contains(t, failSteps[0].errMsg, "password=******")

	afterFailInst, err := e.c.Component.GetInstance(e.ctx, componentID)
	require.NoError(t, err)
	require.Equal(t, "running", cvmGetStringOptional(afterFailInst.JSON["instance"].(map[string]interface{}), "status"),
		"自定义脚本失败不应将运行中组件置为 failed")

	// 再次触发应正常受理，验证 _active_action 与互斥锁已释放
	retryResp, err := e.c.Component.ExecuteAction(e.ctx, e.spaceID, componentID, "run_script", map[string]interface{}{
		"configset":  opsName,
		"file":       "reload.sh",
		"target_ips": []interface{}{hosts[0].ip},
	})
	require.NoError(t, err)
	e.requireTaskResult(t, cvmGetStringOptional(retryResp.JSON, "taskId"), true)
}

// TestBinaryApp_StopStartLifecycle 覆盖 binary-app 的 stop / start 自定义动作及与 update 发布的状态联动：
// 1. 模板声明 stop / start 自定义动作；
// 2. 执行 stop 动作后 app_runtime_state 置为 stopped，JOB 收到 BKENV_ACTION=stop；
// 3. 执行 start 动作后 app_runtime_state 置为 running，JOB 收到 BKENV_ACTION=start；
// 4. 通过 DeployEnvironment 有序执行 stop → update，app_runtime_state 自动重置为 running。
func TestBinaryApp_StopStartLifecycle(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(1)
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(e.inputConfig(bkrepoPackage("2.3.1")))))
	e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)

	// 1. 执行 stop 自定义动作（回退同名脚本 stop）
	stopResp, err := e.c.Component.ExecuteAction(e.ctx, e.spaceID, componentID, "stop", map[string]interface{}{
		"timeout_seconds": 120,
	})
	require.NoError(t, err)
	stopTaskID := cvmGetStringOptional(stopResp.JSON, "taskId")
	require.NotEmpty(t, stopTaskID)
	e.requireTaskResult(t, stopTaskID, true)

	stopJobs := e.jobs(stopTaskID)
	require.Len(t, stopJobs, 1, "stop 动作应提交 1 个作业")
	require.Contains(t, stopJobs[0].Script, "BKENV_ACTION='stop'")

	outAfterStop := e.output(t, componentID)
	require.Equal(t, "stopped", cvmGetStringOptional(outAfterStop, "app_runtime_state"))
	lastStop := cvmGetMap(outAfterStop, "last_custom_action")
	require.NotNil(t, lastStop)
	require.Equal(t, "stop", cvmGetStringOptional(lastStop, "action"))
	require.Equal(t, "success", cvmGetStringOptional(lastStop, "result"))

	// 2. 执行 start 自定义动作（回退同名脚本 start）
	startResp, err := e.c.Component.ExecuteAction(e.ctx, e.spaceID, componentID, "start", map[string]interface{}{
		"timeout_seconds": 120,
	})
	require.NoError(t, err)
	startTaskID := cvmGetStringOptional(startResp.JSON, "taskId")
	require.NotEmpty(t, startTaskID)
	e.requireTaskResult(t, startTaskID, true)

	startJobs := e.jobs(startTaskID)
	require.Len(t, startJobs, 1, "start 动作应提交 1 个作业")
	require.Contains(t, startJobs[0].Script, "BKENV_ACTION='start'")

	outAfterStart := e.output(t, componentID)
	require.Equal(t, "running", cvmGetStringOptional(outAfterStart, "app_runtime_state"))

	// 3. 修改版本草稿后，通过 DeployEnvironment 编排 stop → update；载体不在计划中，复用其生效输出。
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(e.inputConfig(bkrepoPackage("2.3.2")))))
	instanceResp, err := e.c.Component.GetInstance(e.ctx, componentID)
	require.NoError(t, err)
	draftVersion := cvmGetStringOptional(cvmGetMap(instanceResp.JSON, "instance"), "specVersion")
	specVersion, err := strconv.ParseInt(draftVersion, 10, 64)
	require.NoError(t, err)
	require.Less(t, int64(0), specVersion, "保存草稿后应提供可用于并发断言的规格版本")
	options := map[string]interface{}{"expectedAction": "update", "expectedSpecVersion": specVersion + 1}
	orderedRequest := map[string]interface{}{
		"deployMessage": "e2e-binary-app-stop-then-update",
		"orderedSteps": []map[string]interface{}{
			{
				"componentId": componentID,
				"operation":   "stop",
			},
			{
				"componentId": componentID,
				"deploy":      options,
			},
		},
	}
	staleResp, err := e.c.Environment.DeployWithOptions(e.ctx, e.spaceID, e.envID, orderedRequest)
	require.Error(t, err, "草稿版本断言不匹配应拒绝")
	require.NotNil(t, staleResp)
	require.Contains(t, []int{
		http.StatusBadRequest, http.StatusConflict, http.StatusPreconditionFailed,
	}, staleResp.StatusCode)
	require.Contains(t, string(staleResp.Body), "草稿版本")

	options["expectedSpecVersion"] = specVersion
	deployResp, err := e.c.Environment.DeployWithOptions(e.ctx, e.spaceID, e.envID, orderedRequest)
	require.NoError(t, err)
	taskID := cvmExtractTaskID(deployResp.JSON)
	require.NotEmpty(t, taskID)
	e.requireTaskResult(t, taskID, true)
	jobs := e.jobs(taskID)
	require.GreaterOrEqual(t, len(jobs), 2)
	require.Contains(t, jobs[0].Script, "BKENV_ACTION='stop'", "更新发布前应先执行停服动作")
	require.Equal(t, []string{fmt.Sprint(hosts[0].hostID)}, jobHostIDs(jobs[0]), "停服应读取计划外载体的生效输出")
	for _, step := range e.taskSteps(t, taskID) {
		require.Equal(t, componentID, step.targetID, "有序发布不应为计划外载体自动追加步骤")
	}

	outAfterUpdate := e.output(t, componentID)
	require.Equal(t, "2.3.2", cvmGetStringOptional(outAfterUpdate, "package_version"))
	require.Equal(t, "running", cvmGetStringOptional(outAfterUpdate, "app_runtime_state"),
		"stop 后再执行 update 发布，app_runtime_state 应自动重置为 running")
}

// TestBinaryApp_RunScriptPostProcessLinkage 覆盖脚本执行后联动进程操作（run_script -> stop -> start）：
// 1. 脚本成功时按顺序串行执行 run_script -> stop -> start，且进程步骤仅携带 target_ips；
// 2. 脚本失败时自动中止后续 stop / start 步骤。
func TestBinaryApp_RunScriptPostProcessLinkage(t testctx.T) {
	e := newBinaryAppEnv(t)
	hosts := e.seedHosts(2)
	require.NoError(t, e.saveCanvas(e.carrierSpec(hosts), e.appSpec(e.inputConfig(bkrepoPackage("2.3.1")))))
	e.deploy(t, true)
	componentID := e.componentID(t, binaryAppName)
	require.NotEmpty(t, componentID)

	opsName := "ops-link-" + e.marker
	createConfigSet(t, e.c, e.ctx, e.spaceID, opsName, "patch.sh", "echo "+e.marker+"-patch")
	t.Cleanup(func() { _, _ = e.c.ConfigSet.Delete(e.ctx, e.spaceID, opsName) })

	// 1. 脚本 + 重启联动（run_script -> stop -> start）串行成功
	linkedReq := map[string]interface{}{
		"deployMessage": "e2e-script-then-restart",
		"orderedSteps": []map[string]interface{}{
			{
				"componentId": componentID,
				"operation":   "run_script",
				"actionParams": map[string]interface{}{
					"configset":  opsName,
					"file":       "patch.sh",
					"target_ips": []interface{}{hosts[0].ip},
				},
			},
			{
				"componentId":  componentID,
				"operation":    "stop",
				"actionParams": map[string]interface{}{"target_ips": []interface{}{hosts[0].ip}},
			},
			{
				"componentId":  componentID,
				"operation":    "start",
				"actionParams": map[string]interface{}{"target_ips": []interface{}{hosts[0].ip}},
			},
		},
	}
	deployResp, err := e.c.Environment.DeployWithOptions(e.ctx, e.spaceID, e.envID, linkedReq)
	require.NoError(t, err)
	okTaskID := cvmExtractTaskID(deployResp.JSON)
	require.NotEmpty(t, okTaskID)
	e.requireTaskResult(t, okTaskID, true)

	okJobs := e.jobs(okTaskID)
	require.Len(t, okJobs, 3, "联动重启应依次提交 run_script、stop、start 三个作业")
	require.Contains(t, okJobs[0].Script, "echo "+e.marker+"-patch")
	require.Contains(t, okJobs[1].Script, "BKENV_ACTION='stop'")
	require.Contains(t, okJobs[2].Script, "BKENV_ACTION='start'")
	for _, j := range okJobs {
		require.Equal(t, []string{fmt.Sprint(hosts[0].hostID)}, jobHostIDs(j))
	}

	// 2. 脚本失败时自动中止后续进程操作
	e.job.JOBAddRule(setup.MockJOBRule{
		Fragment: e.marker + "-patch", ExitCode: 7, Log: "script failed intentionally", Times: 1,
	})
	failDeployResp, err := e.c.Environment.DeployWithOptions(e.ctx, e.spaceID, e.envID, linkedReq)
	require.NoError(t, err)
	failTaskID := cvmExtractTaskID(failDeployResp.JSON)
	require.NotEmpty(t, failTaskID)
	e.requireTaskResult(t, failTaskID, false)

	failJobs := e.jobs(failTaskID)
	require.Len(t, failJobs, 1, "脚本失败时后续 stop / start 步骤必须中止，不得下发作业")
	require.Contains(t, failJobs[0].Script, "echo "+e.marker+"-patch")
}
