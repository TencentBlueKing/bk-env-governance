package binaryapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	app "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp/spec"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

func baseBinaryAppConfig() map[string]any {
	return map[string]any{
		keyOperator:      "alice",
		keySpaceID:       "space-1",
		keyEnvironmentID: "env-1",
		keyComponentID:   "cmp-app",
		keyComponentName: "game_svr",
		"carrier": map[string]any{
			"type": "cvm",
			"name": "cvm_group",
		},
		"package": map[string]any{
			"source":  "bkrepo",
			"version": "2.1.0",
			"target":  "/data/game-svr/app-{version}.tar.gz",
			"bkrepo": map[string]any{
				"file_source_code": "game-repo",
				"path":             "pkg/app-{version}.tar.gz",
			},
		},
		pkgplugin.ConfigKeyAppliedOutput: map[string]any{
			"package_version": "2.0.0",
		},
		pkgplugin.ConfigKeyCarrier: map[string]any{
			"type":      "cvm",
			"name":      "cvm_group",
			"bk_biz_id": float64(100148),
			"hosts": []any{
				map[string]any{"bk_host_id": float64(11), "bk_cloud_id": float64(0), "ip": "10.0.0.1", "ready": true},
				map[string]any{"bk_host_id": float64(12), "bk_cloud_id": float64(0), "ip": "10.0.0.2", "ready": true},
			},
		},
	}
}

func TestBinaryApp_ExecuteCustomAction_SuccessAndSubsetHosts(t *testing.T) {
	f := newFakeJOB()
	f.logs["10.0.0.2"] = "reload ok\npassword=secret-val"
	cfg := testConfig()
	cfg.JOB.WebURLTmpl = "https://job.example.com/biz/{bk_biz_id}/task/{job_instance_id}"
	p := newPlugin(cfg, nil, WithJOB(f))
	p.now = func() time.Time { return time.Unix(1_700_000_000, 0).UTC() }
	p.sleep = newFakeClock().sleep

	action := &pkgplugin.CustomActionContext{
		Name:   customActionRunScript,
		TaskID: "wf-100",
		Params: map[string]any{
			"configset":       "game-ops",
			"file":            "ops/reload.sh",
			"args":            []any{"--zone", "it's $(id)"},
			"env":             map[string]any{"DRY_RUN": "true", "CUSTOM_TAG": "s1"},
			"target_ips":      []any{"10.0.0.2"},
			"timeout_seconds": 120,
			"_resolved_script": map[string]any{
				"configset": "game-ops",
				"version":   5,
				"file":      "ops/reload.sh",
				"sha256":    "abc123",
				"content":   `echo "$1|$2|$DRY_RUN|$BKENV_APP_NAME|$BKENV_ACTION|$BKENV_CONFIGSET"`,
			},
		},
	}

	outAny, err := p.ExecuteCustomAction(context.Background(), action, baseBinaryAppConfig())
	require.NoError(t, err)
	out, ok := outAny.(map[string]any)
	require.True(t, ok)

	// 校验 JOB 请求参数与防注入
	require.Len(t, f.scripts, 1)
	jobReq := f.scripts[0]
	assert.Equal(t, "bkenv-wf-100-op-ops-reload.sh", jobReq.TaskName)
	assert.Equal(t, 120, jobReq.Timeout)
	assert.Len(t, jobReq.Hosts, 1)
	assert.Equal(t, "10.0.0.2", jobReq.Hosts[0].IP)
	assert.Contains(t, jobReq.Script, "export BKENV_APP_NAME='game_svr'")
	assert.Contains(t, jobReq.Script, "export BKENV_ACTION='custom_action'")
	assert.Contains(t, jobReq.Script, "export BKENV_CONFIGSET='game-ops'")
	assert.Contains(t, jobReq.Script, "export BKENV_OPERATOR='alice'")
	assert.Contains(t, jobReq.Script, "export DRY_RUN='true'")
	assert.Contains(t, jobReq.Script, `set -- '--zone' 'it'\''s $(id)'`)

	// 校验输出结构：status.ready=true + last_custom_action + _step_result（脱敏日志）
	statusMap := out["status"].(map[string]any)
	assert.Equal(t, true, statusMap["ready"])
	assert.Equal(t, "ready", statusMap["phase"])

	summary := out["last_custom_action"].(map[string]any)
	assert.Equal(t, "run_script", summary["action"])
	assert.Equal(t, "game-ops", summary["configset"])
	assert.Equal(t, 5, summary["configset_version"])
	assert.Equal(t, []string{"10.0.0.2"}, summary["hosts"])
	assert.Equal(t, "https://job.example.com/biz/100148/task/101", summary["job_link"])

	stepRes := out[pkgplugin.OutputKeyStepResult].(map[string]any)
	hostLogs := stepRes["hosts"].([]map[string]any)
	require.Len(t, hostLogs, 1)
	assert.Equal(t, "10.0.0.2", hostLogs[0]["ip"])
	assert.Contains(t, hostLogs[0]["log_tail"], "reload ok")
	assert.NotContains(t, hostLogs[0]["log_tail"], "secret-val")
}

func TestBinaryApp_ExecuteCustomAction_Validations(t *testing.T) {
	f := newFakeJOB()
	p := newPlugin(testConfig(), nil, WithJOB(f))

	t.Run("unsupported action", func(t *testing.T) {
		_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{Name: "truncate"}, baseBinaryAppConfig())
		assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
	})

	t.Run("target_ips outside carrier rejected", func(t *testing.T) {
		_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: customActionRunScript, TaskID: "wf-1",
			Params: map[string]any{
				"configset": "g", "file": "ops.sh", "target_ips": []any{"10.9.9.9"},
				"_resolved_script": map[string]any{"content": "echo hi"},
			},
		}, baseBinaryAppConfig())
		assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err))
		assert.Contains(t, err.Error(), "不属于当前应用部署载体")
		assert.Empty(t, f.scripts)
	})

	t.Run("reserved env rejected", func(t *testing.T) {
		for _, badKey := range []string{"BKENV_OPERATOR", "PATH", "LD_PRELOAD", "bad-key"} {
			_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
				Name: customActionRunScript, TaskID: "wf-1",
				Params: map[string]any{
					"configset": "g", "file": "ops.sh", "env": map[string]any{badKey: "v"},
					"_resolved_script": map[string]any{"content": "echo hi"},
				},
			}, baseBinaryAppConfig())
			assert.Equal(t, types.ErrCodeValidationError, types.GetErrorCode(err), badKey)
		}
		assert.Empty(t, f.scripts)
	})

	t.Run("long filename sanitized and bounded", func(t *testing.T) {
		name := sanitizeCustomStepName(strings.Repeat("a/b", 30))
		assert.True(t, strings.HasPrefix(name, "op-"))
		assert.LessOrEqual(t, len(name), maxCustomStepNameLen)
		assert.NotContains(t, name, "/")
	})
}

func TestBinaryApp_ExecuteCustomAction_FailureReturnsErrorWithHostDetails(t *testing.T) {
	f := newFakeJOB()
	f.failScript = "boom"
	f.failExit = 2
	f.logs["10.0.0.1"] = "failed line"
	p := newPlugin(testConfig(), nil, WithJOB(f))
	p.sleep = newFakeClock().sleep

	_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
		Name: customActionRunScript, TaskID: "wf-fail",
		Params: map[string]any{
			"configset": "g", "file": "boom.sh",
			"_resolved_script": map[string]any{"content": "boom"},
		},
	}, baseBinaryAppConfig())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "退出码 2")
	assert.Contains(t, err.Error(), "failed line")
}

func TestBinaryApp_ExecuteCustomAction_StopAndStartSequenceAndFallback(t *testing.T) {
	t.Run("指定主机的 stop 按序执行但不改应用整体状态", func(t *testing.T) {
		f := newFakeJOB()
		p := newPlugin(testConfig(), nil, WithJOB(f))
		p.now = func() time.Time { return time.Unix(1_700_000_000, 0).UTC() }
		p.sleep = newFakeClock().sleep

		raw := baseBinaryAppConfig()
		raw["deploy"] = map[string]any{
			"scripts": []any{
				map[string]any{"name": "drain", "content": "echo drain", "timeout_seconds": 90},
				map[string]any{"name": "kill_proc", "content": "echo kill", "timeout_seconds": 60},
			},
			"sequences": map[string]any{
				"stop": []any{"drain", "kill_proc"},
			},
		}

		outAny, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name:   app.ActionStop,
			TaskID: "wf-stop-1",
			Params: map[string]any{"target_ips": []any{"10.0.0.1"}},
		}, raw)
		require.NoError(t, err)
		out := outAny.(map[string]any)

		assert.NotContains(t, out, "app_runtime_state")
		assert.Equal(t, true, out["status"].(map[string]any)["ready"])
		last := out["last_custom_action"].(map[string]any)
		assert.Equal(t, "stop", last["action"])
		assert.Equal(t, []string{"drain", "kill_proc"}, last["scripts"])
		assert.Equal(t, []string{"10.0.0.1"}, last["hosts"])

		require.Len(t, f.scripts, 2)
		assert.Equal(t, "bkenv-wf-stop-1-op-stop-drain", f.scripts[0].TaskName)
		assert.Equal(t, 90, f.scripts[0].Timeout)
		assert.Contains(t, f.scripts[0].Script, "export BKENV_ACTION='stop'")
		assert.Contains(t, f.scripts[0].Script, "export BKENV_SCRIPT='drain'")
		assert.Equal(t, "bkenv-wf-stop-1-op-stop-kill_proc", f.scripts[1].TaskName)
		assert.Equal(t, 60, f.scripts[1].Timeout)

		full, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: app.ActionStop, TaskID: "wf-stop-all",
		}, raw)
		require.NoError(t, err)
		assert.Equal(t, "stopped", full.(map[string]any)["app_runtime_state"])
	})

	t.Run("start 未配序列时回退同名脚本 start 并输出 running", func(t *testing.T) {
		f := newFakeJOB()
		p := newPlugin(testConfig(), nil, WithJOB(f))
		p.now = func() time.Time { return time.Unix(1_700_000_000, 0).UTC() }
		p.sleep = newFakeClock().sleep

		raw := baseBinaryAppConfig()
		raw["deploy"] = map[string]any{
			"scripts": []any{
				map[string]any{"name": "start", "content": "echo start_ok", "timeout_seconds": 180},
			},
		}

		outAny, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name:   app.ActionStart,
			TaskID: "wf-start-1",
		}, raw)
		require.NoError(t, err)
		out := outAny.(map[string]any)

		assert.Equal(t, "running", out["app_runtime_state"])
		require.Len(t, f.scripts, 1)
		assert.Equal(t, "bkenv-wf-start-1-op-start-start", f.scripts[0].TaskName)
		assert.Contains(t, f.scripts[0].Script, "export BKENV_ACTION='start'")

		partial, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: app.ActionStart, TaskID: "wf-start-selected-all",
			Params: map[string]any{"target_ips": []any{"10.0.0.1", "10.0.0.2"}},
		}, raw)
		require.NoError(t, err)
		partialOutput := partial.(map[string]any)
		assert.NotContains(t, partialOutput, "app_runtime_state")
		assert.Equal(t, []string{"10.0.0.1", "10.0.0.2"}, partialOutput["last_custom_action"].(map[string]any)["hosts"])
	})

	t.Run("总超时预算按剩余时间截断单脚本超时", func(t *testing.T) {
		f := newFakeJOB()
		now := time.Unix(1_700_000_000, 0).UTC()
		p := newPlugin(testConfig(), nil, WithJOB(f))
		p.now = func() time.Time { return now }
		p.sleep = newFakeClock().sleep

		raw := baseBinaryAppConfig()
		raw["deploy"] = map[string]any{
			"scripts": []any{
				map[string]any{"name": "stop", "content": "echo stop", "timeout_seconds": 600},
			},
		}

		_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name:   app.ActionStop,
			TaskID: "wf-budget",
			Params: map[string]any{"timeout_seconds": 120},
		}, raw)
		require.NoError(t, err)
		require.Len(t, f.scripts, 1)
		assert.Equal(t, 120, f.scripts[0].Timeout, "单脚本超时应被总预算 120s 截断")
	})

	t.Run("通道错误包装脚本名，主机失败保留 HostFailureError", func(t *testing.T) {
		exec := &fakeExecutor{err: errors.New("network timeout")}
		p := newPlugin(testConfig(), nil)
		p.executorFor = func(context.Context, carrierContext, string, string, externalJobScope) (HostExecutor, error) {
			return exec, nil
		}
		p.now = func() time.Time { return time.Unix(1_700_000_000, 0).UTC() }

		raw := baseBinaryAppConfig()
		raw["deploy"] = map[string]any{
			"scripts": []any{
				map[string]any{"name": "stop", "content": "echo stop", "timeout_seconds": 60},
			},
		}

		_, err := p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: app.ActionStop, TaskID: "wf-net-err",
		}, raw)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "执行 stop 动作脚本 stop 失败")
		assert.Contains(t, err.Error(), "network timeout")

		exec.err = &HostFailureError{Step: "op-stop-stop", Hosts: []HostResult{{IP: "10.0.0.1", ExitCode: 1}}}
		_, err = p.ExecuteCustomAction(context.Background(), &pkgplugin.CustomActionContext{
			Name: app.ActionStop, TaskID: "wf-host-err",
		}, raw)
		var fe *HostFailureError
		require.ErrorAs(t, err, &fe)
	})
}
