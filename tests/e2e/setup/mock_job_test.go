package setup

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	binaryappplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp"
	pkgconfig "github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/job"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// binaryAppOnMockJOB 构造经 Mock JOB 执行的 binary-app 插件。
func binaryAppOnMockJOB(t *testing.T, srv *MockExtAPIServer) pkgplugin.ReleaseStepExecutor {
	t.Helper()
	client, err := job.NewFromConfig(pkgconfig.BkAPIGWConfig{
		URLTmpl: srv.URLTmpl(), Stage: "prod", AppCode: "bk-env-governance", AppSecret: "secret",
	}, zap.NewNop())
	require.NoError(t, err)
	cfg := pluginconfig.BinaryAppConfig{}
	cfg.Normalize()
	cfg.JOB.PollInterval = 10 * time.Millisecond
	p := binaryappplugin.New(cfg, zap.NewNop(), binaryappplugin.WithJOB(client))
	exec, ok := p.(pkgplugin.ReleaseStepExecutor)
	require.True(t, ok)
	return exec
}

func cvmAppConfig(p pkgplugin.ReleaseStepExecutor) map[string]any {
	config := map[string]any{
		"carrier": map[string]any{"type": "cvm", "name": "cvm_group"},
		"package": map[string]any{
			"source": "bkrepo", "version": "2.3.1", "target": "/data/game/pkgs/game-{version}.tgz",
			"bkrepo": map[string]any{"file_source_code": "bkrepo-src", "path": "generic/game-{version}.tgz"},
		},
		"config_templates": []any{
			map[string]any{"path": "/data/game/conf/app.yaml", "content": "password: rendered-s3cret"},
		},
		"deploy": map[string]any{
			"scripts": []any{
				map[string]any{"name": "start", "content": "./start.sh", "timeout_seconds": float64(60)},
			},
			"sequences": map[string]any{"create": []any{"start"}},
		},
		pkgplugin.ConfigKeyCarrier: map[string]any{
			"type": "cvm", "name": "cvm_group", "bk_biz_id": float64(213),
			"hosts": []any{
				map[string]any{"bk_host_id": float64(11), "bk_cloud_id": float64(0), "ip": "10.0.0.11"},
				map[string]any{"bk_host_id": float64(0), "bk_cloud_id": float64(0), "ip": "10.0.0.12"},
			},
		},
	}
	p.(plugin.ConfigEnricher).EnrichConfig("create", config, plugin.ActionContext{
		Operator: "alice", ComponentID: "cmp-app01",
		RequestContext: map[string]string{"space_id": "space-1", "component_name": "game_svr"},
	})
	return config
}

func TestMockJOB_BinaryAppRoundTrip(t *testing.T) {
	// 测试场景：真实 binary-app 插件经真实 JOB 客户端在 Mock JOB 上完成分发、落位、配置下发与用户脚本
	// 预期结果：作业名按 bkenv-{task_id}-{step}；有 bk_host_id 的主机走 host_id_list，其余走 ip_list；
	// 「前 N 次仍在运行」时轮询等待；收到渲染后的配置内容
	ctx := context.Background()
	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	p := binaryAppOnMockJOB(t, srv)
	step := func(name string) *pkgplugin.ReleaseStepContext {
		return &pkgplugin.ReleaseStepContext{Step: name, Action: "create", TaskID: "task-e2e01"}
	}

	srv.JOBSetRunningPolls(2)
	out, err := p.ExecuteReleaseStep(ctx, step("prepare_package"), cvmAppConfig(p))
	require.NoError(t, err)
	assert.Equal(t, "/data/game/pkgs/game-2.3.1.tgz", out["package_path"])

	transfer := srv.JOBInstancesByPrefix("bkenv-task-e2e01-prepare_package-transfer")
	require.Len(t, transfer, 1)
	assert.Equal(t, MockJOBTransfer, transfer[0].Kind)
	assert.Equal(t, "/data/game/pkgs/.bkenv-tmp/task-e2e01", transfer[0].TargetPath)
	assert.Equal(t, "213", transfer[0].BizID)
	assert.ElementsMatch(t, []MockJOBHost{{HostID: 11}, {IP: "10.0.0.12"}}, transfer[0].Hosts)
	require.Len(t, srv.JOBInstancesByPrefix("bkenv-task-e2e01-prepare_package-mv"), 1)

	srv.JOBSetRunningPolls(0)
	_, err = p.ExecuteReleaseStep(ctx, step("push_config"), cvmAppConfig(p))
	require.NoError(t, err)
	push := srv.JOBInstancesByPrefix("bkenv-task-e2e01-push_config-push")
	require.Len(t, push, 1)
	assert.Equal(t, "/data/game/conf", push[0].TargetPath)
	assert.Equal(t, "password: rendered-s3cret", push[0].Files["app.yaml.bkenv.tmp"])

	_, err = p.ExecuteReleaseStep(ctx, step("start"), cvmAppConfig(p))
	require.NoError(t, err)
	scripts := srv.JOBInstancesByPrefix("bkenv-task-e2e01-start")
	require.Len(t, scripts, 1)
	assert.Contains(t, scripts[0].Script, "./start.sh")
	assert.Contains(t, scripts[0].Script, "export BKENV_HOST_IPS='10.0.0.11 10.0.0.12'")

	// 同一任务重入：同名作业已成功，不重复下发
	_, err = p.ExecuteReleaseStep(ctx, step("start"), cvmAppConfig(p))
	require.NoError(t, err)
	assert.Len(t, srv.JOBInstancesByPrefix("bkenv-task-e2e01-start"), 1)
}

func TestMockJOB_RuleFailsSingleHostThenRetrySucceeds(t *testing.T) {
	// 测试场景：规则使单台主机失败一次
	// 预期结果：首次失败信息含失败主机 IP、退出码与日志；重试重新提交作业并成功
	ctx := context.Background()
	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	p := binaryAppOnMockJOB(t, srv)
	srv.JOBAddRule(MockJOBRule{Fragment: "./start.sh", HostIP: "10.0.0.12", ExitCode: 3, Log: "boom", Times: 1})
	step := &pkgplugin.ReleaseStepContext{Step: "start", Action: "create", TaskID: "task-e2e02"}

	_, err := p.ExecuteReleaseStep(ctx, step, cvmAppConfig(p))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "10.0.0.12")
	assert.Contains(t, err.Error(), "boom")

	_, err = p.ExecuteReleaseStep(ctx, step, cvmAppConfig(p))
	require.NoError(t, err)
	assert.Len(t, srv.JOBInstancesByPrefix("bkenv-task-e2e02-start"), 2)
}

func TestMockJOB_RuleMatchesHostID(t *testing.T) {
	// 测试场景：规则按 bk_host_id 指定失败主机（该主机按主机 ID 寻址，作业目标中没有 IP）
	// 预期结果：仅该主机失败，失败信息以载体中的 IP 标识主机
	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	p := binaryAppOnMockJOB(t, srv)
	srv.JOBAddRule(MockJOBRule{Fragment: "./start.sh", HostID: 11, ExitCode: 4, Log: "bad host", Times: 1})
	step := &pkgplugin.ReleaseStepContext{Step: "start", Action: "create", TaskID: "task-e2e03"}

	_, err := p.ExecuteReleaseStep(context.Background(), step, cvmAppConfig(p))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[10.0.0.11] 退出码 4")
	assert.NotContains(t, err.Error(), "10.0.0.12]")
}

func TestMockJOB_ScriptTimeoutReportsStatusAndTailLog(t *testing.T) {
	// 测试场景：JOB 判定单台主机脚本执行超时（主机状态 102），超时前已有输出
	// 预期结果：错误行展示 JOB 主机状态与中文说明（不展示退出码），并附带脱敏后的末尾日志
	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	p := binaryAppOnMockJOB(t, srv)
	srv.JOBAddRule(MockJOBRule{
		Fragment: "./start.sh", HostIP: "10.0.0.12", HostStatus: job.HostStatusScriptTimeout,
		Log: "starting\nwaiting for db\npassword=s3cret-db", Times: 1,
	})
	step := &pkgplugin.ReleaseStepContext{Step: "start", Action: "create", TaskID: "task-e2e04"}

	_, err := p.ExecuteReleaseStep(context.Background(), step, cvmAppConfig(p))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[10.0.0.12] JOB 主机状态 102（脚本执行超时）:\nstarting\nwaiting for db")
	assert.NotContains(t, err.Error(), "s3cret-db")
	assert.NotContains(t, err.Error(), "退出码 0")
}

func TestMockJOB_LogQueryFailureIsReported(t *testing.T) {
	// 测试场景：脚本失败后，JOB 日志查询接口返回 5xx
	// 预期结果：失败主机详情注明日志拉取失败原因，而不是静默返回空日志
	srv := NewMockExtAPIServer()
	t.Cleanup(srv.Close)
	p := binaryAppOnMockJOB(t, srv)
	srv.JOBAddRule(MockJOBRule{Fragment: "./start.sh", HostIP: "10.0.0.12", ExitCode: 3, LogErr: true, Times: 1})
	step := &pkgplugin.ReleaseStepContext{Step: "start", Action: "create", TaskID: "task-e2e05"}

	_, err := p.ExecuteReleaseStep(context.Background(), step, cvmAppConfig(p))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[10.0.0.12] 退出码 3:\n拉取主机日志失败（可在作业详情查看）")
	assert.Contains(t, err.Error(), "mock log backend unavailable")
}
