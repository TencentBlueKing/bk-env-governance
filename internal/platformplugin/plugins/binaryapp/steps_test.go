package binaryapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/job"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

type stepFixture struct {
	p    *binaryAppPlugin
	job  *fakeJOB
	exec *fakeExecutor
}

func newStepFixture() *stepFixture {
	f := &stepFixture{job: newFakeJOB(), exec: &fakeExecutor{}}
	clock := newFakeClock()
	f.p = newPlugin(testConfig(), nil, WithJOB(f.job))
	f.p.now, f.p.sleep = clock.now, clock.sleep
	f.p.executorFor = func(context.Context, carrierContext, string, string, externalJobScope) (HostExecutor, error) {
		return f.exec, nil
	}
	return f
}

func cvmCarrier() map[string]any {
	return map[string]any{
		"type": "cvm", "name": "cvm_group", "bk_biz_id": float64(2), "bk_cloud_id": float64(0), "image": "",
		"hosts": []any{
			map[string]any{"bk_host_id": float64(11), "bk_cloud_id": float64(0), "ip": "10.0.0.1", "cloud_inst_id": "ins-1"},
			map[string]any{"bk_host_id": float64(12), "bk_cloud_id": float64(0), "ip": "10.0.0.2", "cloud_inst_id": "ins-2"},
		},
	}
}

func sandboxCarrier(ready bool) map[string]any {
	return map[string]any{
		"type": "sandbox", "name": "sbx_game", "bk_biz_id": float64(0), "image": "img:1",
		"hosts": []any{
			map[string]any{"ip": "10.200.0.1", "name": "sbx-1", "ready": true},
			map[string]any{"ip": "10.200.0.2", "name": "sbx-2", "ready": ready},
		},
	}
}

func appConfig(carrierType string, pkg map[string]any, carrier map[string]any) map[string]any {
	return map[string]any{
		"carrier": map[string]any{"type": carrierType, "name": carrier["name"]},
		"package": pkg,
		"config_templates": []any{
			map[string]any{"path": "/data/app/conf/app.yaml", "content": "password: s3cret"},
			map[string]any{"path": "/data/app/zone.json", "content": "{}", "mode": "0600"},
		},
		"deploy": map[string]any{
			"scripts": []any{
				map[string]any{"name": "deploy", "content": "tar -xzf \"$BKENV_PACKAGE_PATH\"", "timeout_seconds": float64(120)},
				map[string]any{"name": "stop", "content": "stop.sh || true"},
			},
			"sequences": map[string]any{"create": []any{"deploy"}, "update": []any{"stop", "deploy"}, "delete": []any{"stop"}},
		},
		pkgplugin.ConfigKeyCarrier: carrier,
		keyOperator:                "alice",
		keyComponentID:             "comp-1",
		keyComponentName:           "game_svr",
	}
}

func bkrepoPackage() map[string]any {
	return map[string]any{
		"source": "bkrepo", "version": "2.3.1", "target": "/data/app/pkgs/app-{version}.tgz",
		"bkrepo": map[string]any{"file_source_code": "repo", "path": "generic/app-{version}.tgz"},
	}
}

func cfsPackage() map[string]any {
	return map[string]any{
		"source": "cfs", "version": "2.3.1", "target": "/data/game",
		"cfs": map[string]any{"ip": "10.0.0.8", "sub_folder": "/game"},
	}
}

func step(name, action string) *pkgplugin.ReleaseStepContext {
	return &pkgplugin.ReleaseStepContext{Step: name, Action: action, TaskID: "t1"}
}

func TestPreparePackage_BkRepo(t *testing.T) {
	f := newStepFixture()
	out, err := f.p.ExecuteReleaseStep(context.Background(), step("prepare_package", "create"),
		appConfig("cvm", bkrepoPackage(), cvmCarrier()))
	require.NoError(t, err)

	require.Len(t, f.job.transfers, 1)
	tr := f.job.transfers[0]
	assert.Equal(t, "alice", f.job.operator)
	assert.Equal(t, int64(2), tr.BizID)
	assert.Equal(t, "bkenv-t1-prepare_package-transfer", tr.TaskName)
	assert.Equal(t, "/data/app/pkgs/.bkenv-tmp/t1", tr.TargetPath)
	assert.Equal(t, job.FileSource{FileSourceCode: "repo", Path: "generic/app-2.3.1.tgz"}, tr.Source)
	assert.Equal(t, []job.Host{{HostID: 11, IP: "10.0.0.1"}, {HostID: 12, IP: "10.0.0.2"}}, tr.Hosts)

	require.Len(t, f.exec.scripts, 1)
	assert.Equal(t, "prepare_package-mv", f.exec.scripts[0].Step)
	assert.Contains(t, f.exec.scripts[0].Body, "STAGE='/data/app/pkgs/.bkenv-tmp/t1'")
	assert.Contains(t, f.exec.scripts[0].Body, `NAME='app-2.3.1.tgz'`)
	assert.Contains(t, f.exec.scripts[0].Body, "TARGET='/data/app/pkgs/app-2.3.1.tgz'")

	assert.Equal(t, "bkrepo", out["package_source"])
	assert.Equal(t, "2.3.1", out["package_version"])
	assert.Equal(t, "/data/app/pkgs/app-2.3.1.tgz", out["package_path"])
	assert.Equal(t, []any{
		map[string]any{"bk_host_id": int64(11), "bk_cloud_id": int64(0), "ip": "10.0.0.1", "cloud_inst_id": "ins-1", "version": "2.3.1"},
		map[string]any{"bk_host_id": int64(12), "bk_cloud_id": int64(0), "ip": "10.0.0.2", "cloud_inst_id": "ins-2", "version": "2.3.1"},
	}, out["instances"])
	assert.NotContains(t, out, "package_fingerprint")
}

func TestPreparePackage_HostSource(t *testing.T) {
	f := newStepFixture()
	pkg := map[string]any{
		"source": "host", "version": "1.0", "target": "/data/app/app.tgz",
		"host": map[string]any{"bk_cloud_id": float64(1), "ip": "10.0.0.8", "path": "/release/app-{version}.tgz"},
	}
	_, err := f.p.ExecuteReleaseStep(context.Background(), step("prepare_package", "update"), appConfig("cvm", pkg, cvmCarrier()))
	require.NoError(t, err)
	assert.Equal(t, job.FileSource{
		Server: &job.Host{CloudID: 1, IP: "10.0.0.8"}, Account: "root", Path: "/release/app-1.0.tgz",
	}, f.job.transfers[0].Source)
	assert.Contains(t, f.exec.scripts[0].Body, `NAME='app-1.0.tgz'`)
}

func TestPreparePackage_TransferFailure(t *testing.T) {
	f := newStepFixture()
	f.job.submitErr = errors.New("file source not found")
	_, err := f.p.ExecuteReleaseStep(context.Background(), step("prepare_package", "create"),
		appConfig("cvm", bkrepoPackage(), cvmCarrier()))
	require.Error(t, err)
	assert.Empty(t, f.exec.scripts, "分发失败不执行落位")
}

func TestPreparePackage_CFS(t *testing.T) {
	f := newStepFixture()
	out, err := f.p.ExecuteReleaseStep(context.Background(), step("prepare_package", "create"), appConfig("cvm", cfsPackage(), cvmCarrier()))
	require.NoError(t, err)
	assert.Empty(t, f.job.transfers)
	require.Len(t, f.exec.scripts, 1)
	body := f.exec.scripts[0].Body
	assert.Contains(t, body, "MARK='# bkenv:comp-1'")
	assert.Contains(t, body, "SRC='10.0.0.8:/game'")
	assert.Contains(t, body, `VERSION_DIR="$TARGET"/'2.3.1'`)
	assert.Equal(t, "/data/game/2.3.1", out["package_path"])

	cfg := appConfig("cvm", cfsPackage(), cvmCarrier())
	delete(cfg, keyComponentID)
	_, err = newStepFixture().p.ExecuteReleaseStep(context.Background(), step("prepare_package", "create"), cfg)
	assert.ErrorContains(t, err, "组件 ID")
}

func TestPreparePackage_Image(t *testing.T) {
	pkg := map[string]any{"source": "image", "version": "1.2"}
	f := newStepFixture()
	out, err := f.p.ExecuteReleaseStep(context.Background(), step("prepare_package", "create"), appConfig("sandbox", pkg, sandboxCarrier(true)))
	require.NoError(t, err)
	assert.Empty(t, f.exec.scripts)
	assert.Equal(t, "", out["package_path"])
	inst := out["instances"].([]any)[0].(map[string]any)
	assert.NotContains(t, inst, "bk_host_id", "沙箱实例无 bk_host_id")

	_, err = newStepFixture().p.ExecuteReleaseStep(context.Background(), step("prepare_package", "create"), appConfig("sandbox", pkg, sandboxCarrier(false)))
	assert.ErrorContains(t, err, "10.200.0.2")
}

func TestPreparePackage_RenderedTargetBlacklisted(t *testing.T) {
	pkg := bkrepoPackage()
	pkg["version"] = "x"
	pkg["target"] = "/data/../etc/a"
	_, err := newStepFixture().p.ExecuteReleaseStep(context.Background(), step("prepare_package", "create"), appConfig("cvm", pkg, cvmCarrier()))
	assert.Error(t, err)

	pkg = bkrepoPackage()
	pkg["version"] = "{{ .VERSION }}"
	_, err = newStepFixture().p.ExecuteReleaseStep(context.Background(), step("prepare_package", "create"), appConfig("cvm", pkg, cvmCarrier()))
	assert.ErrorContains(t, err, "package.version", "执行时 version 应已渲染")
}

func TestPushConfig(t *testing.T) {
	f := newStepFixture()
	out, err := f.p.ExecuteReleaseStep(context.Background(), step("push_config", "create"), appConfig("cvm", bkrepoPackage(), cvmCarrier()))
	require.NoError(t, err)
	require.Len(t, f.exec.writes, 1)
	assert.Equal(t, []FileSpec{
		{Path: "/data/app/conf/app.yaml", Mode: "0644", Content: []byte("password: s3cret")},
		{Path: "/data/app/zone.json", Mode: "0600", Content: []byte("{}")},
	}, f.exec.writes[0])
	sum := sha256.Sum256([]byte("password: s3cret"))
	files := out["files"].([]any)
	assert.Equal(t, map[string]any{"path": "/data/app/conf/app.yaml", "mode": "0644", "sha256": hex.EncodeToString(sum[:])}, files[0])
	assert.NotContains(t, files[0], "content")

	cfg := appConfig("cvm", bkrepoPackage(), cvmCarrier())
	delete(cfg, "config_templates")
	f = newStepFixture()
	out, err = f.p.ExecuteReleaseStep(context.Background(), step("push_config", "create"), cfg)
	require.NoError(t, err)
	assert.Equal(t, []any{}, out["files"])
	assert.Equal(t, "running", out["app_runtime_state"])
}

func TestScriptStep_DeleteDoesNotSetRuntimeStateRunning(t *testing.T) {
	f := newStepFixture()
	out, err := f.p.ExecuteReleaseStep(context.Background(), step("stop", "delete"), appConfig("cvm", bkrepoPackage(), cvmCarrier()))
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"script": "stop", "hosts": 2}, out)
	assert.NotContains(t, out, "app_runtime_state")
}

func envMap(env []EnvVar) map[string]string {
	m := map[string]string{}
	for _, e := range env {
		m[e.Name] = e.Value
	}
	return m
}

func TestScriptStep_Env(t *testing.T) {
	f := newStepFixture()
	cfg := appConfig("cvm", bkrepoPackage(), cvmCarrier())
	cfg[pkgplugin.ConfigKeyAppliedOutput] = map[string]any{"package_version": "2.3.0"}
	st := step("deploy", "update")
	st.Previous = map[string]map[string]any{"prepare_package": {"package_path": "/data/app/pkgs/app-2.3.1.tgz"}}

	out, err := f.p.ExecuteReleaseStep(context.Background(), st, cfg)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"script":            "deploy",
		"hosts":             2,
		"app_runtime_state": "running",
	}, out)
	require.Len(t, f.exec.scripts, 1)
	req := f.exec.scripts[0]
	assert.Equal(t, "deploy", req.Step)
	assert.Equal(t, 120*time.Second, req.Timeout)
	assert.Equal(t, `tar -xzf "$BKENV_PACKAGE_PATH"`, req.Body)
	assert.Equal(t, map[string]string{
		"BKENV_APP_NAME":             "game_svr",
		"BKENV_ACTION":               "update",
		"BKENV_SCRIPT":               "deploy",
		"BKENV_PACKAGE_SOURCE":       "bkrepo",
		"BKENV_PACKAGE_VERSION":      "2.3.1",
		"BKENV_PREV_PACKAGE_VERSION": "2.3.0",
		"BKENV_PACKAGE_PATH":         "/data/app/pkgs/app-2.3.1.tgz",
	}, envMap(req.Env))

	f = newStepFixture()
	_, err = f.p.ExecuteReleaseStep(context.Background(), step("deploy", "create"), cfg)
	require.NoError(t, err)
	env := envMap(f.exec.scripts[0].Env)
	assert.Equal(t, "", env["BKENV_PREV_PACKAGE_VERSION"], "create 时为空")
	assert.Equal(t, "/data/app/pkgs/app-2.3.1.tgz", env["BKENV_PACKAGE_PATH"], "无前序产物时按配置计算")
}

func TestScriptStep_DefaultTimeoutAndFailure(t *testing.T) {
	f := newStepFixture()
	f.exec.err = &HostFailureError{Step: "stop", Hosts: []HostResult{{IP: "10.0.0.1", ExitCode: 1}}}
	_, err := f.p.ExecuteReleaseStep(context.Background(), step("stop", "update"), appConfig("cvm", bkrepoPackage(), cvmCarrier()))
	var fe *HostFailureError
	require.ErrorAs(t, err, &fe)
	assert.Equal(t, 600*time.Second, f.exec.scripts[0].Timeout)
}

func TestUnknownStep(t *testing.T) {
	_, err := newStepFixture().p.ExecuteReleaseStep(context.Background(), step("restart", "update"), appConfig("cvm", bkrepoPackage(), cvmCarrier()))
	assert.ErrorContains(t, err, "restart")
}

func TestCleanup(t *testing.T) {
	f := newStepFixture()
	out, err := f.p.ExecuteReleaseStep(context.Background(), step("cleanup", "delete"), appConfig("cvm", cfsPackage(), cvmCarrier()))
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"cleanup": "cfs"}, out)
	require.Len(t, f.exec.scripts, 1)
	assert.Contains(t, f.exec.scripts[0].Body, "MARK='# bkenv:comp-1'")

	f = newStepFixture()
	out, err = f.p.ExecuteReleaseStep(context.Background(), step("cleanup", "delete"), appConfig("cvm", bkrepoPackage(), cvmCarrier()))
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"cleanup": "none"}, out)
	assert.Empty(t, f.exec.scripts)
}

func TestDeleteBoundaries(t *testing.T) {
	missing := map[string]any{"type": "cvm", "name": "cvm_group", "hosts": []any{}, "missing": true}
	noHosts := map[string]any{"type": "cvm", "name": "cvm_group", "hosts": []any{}}
	for _, stepName := range []string{"stop", "cleanup"} {
		f := newStepFixture()
		out, err := f.p.ExecuteReleaseStep(context.Background(), step(stepName, "delete"), appConfig("cvm", cfsPackage(), missing))
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"skipped": "carrier_not_found"}, out)

		out, err = f.p.ExecuteReleaseStep(context.Background(), step(stepName, "delete"), appConfig("cvm", cfsPackage(), noHosts))
		require.NoError(t, err)
		assert.Equal(t, map[string]any{"skipped": "no_hosts"}, out)
		assert.Empty(t, f.exec.scripts)
	}

	_, err := newStepFixture().p.ExecuteReleaseStep(context.Background(), step("deploy", "create"), appConfig("cvm", cfsPackage(), noHosts))
	assert.ErrorContains(t, err, "没有可用主机")
}

func TestCarrierValidation(t *testing.T) {
	cfg := appConfig("cvm", cfsPackage(), sandboxCarrier(true))
	_, err := newStepFixture().p.ExecuteReleaseStep(context.Background(), step("deploy", "create"), cfg)
	assert.ErrorContains(t, err, "不符")

	cfg = appConfig("cvm", cfsPackage(), cvmCarrier())
	delete(cfg, pkgplugin.ConfigKeyCarrier)
	_, err = newStepFixture().p.ExecuteReleaseStep(context.Background(), step("deploy", "create"), cfg)
	assert.ErrorContains(t, err, pkgplugin.ConfigKeyCarrier)
}

func TestNewExecutor(t *testing.T) {
	p := newPlugin(testConfig(), nil)
	cvm, err := parseCarrier(cvmCarrier())
	require.NoError(t, err)
	sbx, err := parseCarrier(sandboxCarrier(true))
	require.NoError(t, err)

	_, err = p.newExecutor(context.Background(), cvm, "t1", "alice", "")
	assert.ErrorContains(t, err, "JOB")
	_, err = p.newExecutor(context.Background(), sbx, "t1", "alice", "")
	assert.ErrorContains(t, err, "JOB", "默认沙箱载体走 JOB")
	_, err = p.newExecutor(context.Background(), cvm, "", "alice", "")
	assert.ErrorContains(t, err, "task_id")

	// 默认 sandbox_executor=job：即使接入了 E2B，沙箱载体也走 JOB，且同样要求载体输出 bk_biz_id
	p = newPlugin(testConfig(), nil, WithJOB(newFakeJOB()), WithE2B(errClient{}))
	exec, err := p.newExecutor(context.Background(), cvm, "t1", "alice", "")
	require.NoError(t, err)
	assert.IsType(t, &jobExecutor{}, exec)
	_, err = p.newExecutor(context.Background(), sbx, "t1", "alice", "")
	assert.ErrorContains(t, err, "bk_biz_id")
	sbxWithBiz := sbx
	sbxWithBiz.BkBizID = 2
	exec, err = p.newExecutor(context.Background(), sbxWithBiz, "t1", "alice", "")
	require.NoError(t, err)
	assert.IsType(t, &jobExecutor{}, exec)

	// sandbox_executor=e2b：沙箱载体走 E2B，未接入时返回明确错误
	e2bCfg := testConfig()
	e2bCfg.SandboxExecutor = pluginconfig.SandboxExecutorE2B
	_, err = newPlugin(e2bCfg, nil, WithJOB(newFakeJOB())).newExecutor(context.Background(), sbx, "t1", "alice", "")
	assert.ErrorContains(t, err, "E2B")
	exec, err = newPlugin(e2bCfg, nil, WithJOB(newFakeJOB()), WithE2B(errClient{})).
		newExecutor(context.Background(), sbx, "t1", "alice", "")
	require.NoError(t, err)
	assert.IsType(t, &e2bExecutor{}, exec)

	cvm.BkBizID = 0
	_, err = p.newExecutor(context.Background(), cvm, "t1", "alice", "")
	assert.ErrorContains(t, err, "bk_biz_id")
	_, err = p.newExecutor(context.Background(), carrierContext{Type: "vm"}, "t1", "alice", "")
	assert.Error(t, err)
}

// TestSkeleton_CVMWithCFS M1 骨架：cvm 载体 + cfs 来源一次 create 的全部步骤经 JOB 执行，合并产物含运行端点。
func TestSkeleton_CVMWithCFS(t *testing.T) {
	jobs := newFakeJOB()
	p := newPlugin(testConfig(), nil, WithJOB(jobs))
	clock := newFakeClock()
	p.now, p.sleep = clock.now, clock.sleep
	cfg := appConfig("cvm", cfsPackage(), cvmCarrier())

	merged := map[string]any{}
	previous := map[string]map[string]any{}
	for _, name := range []string{"prepare_package", "push_config", "deploy"} {
		st := step(name, "create")
		st.Previous = previous
		out, err := p.ExecuteReleaseStep(context.Background(), st, cfg)
		require.NoError(t, err, name)
		previous[name] = out
		for k, v := range out {
			merged[k] = v
		}
	}
	var names []string
	for _, s := range jobs.scripts {
		names = append(names, s.TaskName)
	}
	assert.Equal(t, []string{"bkenv-t1-prepare_package", "bkenv-t1-push_config-mv", "bkenv-t1-deploy"}, names)
	assert.Len(t, jobs.pushes, 2)
	assert.Contains(t, jobs.scripts[2].Script, "export BKENV_PACKAGE_PATH='/data/game/2.3.1'")
	instances := merged["instances"].([]any)
	require.Len(t, instances, 2)
	assert.Equal(t, "10.0.0.1", instances[0].(map[string]any)["ip"])
	assert.Equal(t, "cfs", merged["package_source"])
}
