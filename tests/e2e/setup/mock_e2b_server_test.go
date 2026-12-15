package setup

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	binaryappplugin "github.com/Tencent/bk-env-governance/internal/platformplugin/plugins/binaryapp"
	"github.com/Tencent/bk-env-governance/pkg/extapi/e2b"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// staticSandboxes 固定的沙箱实例表。
type staticSandboxes map[string]string

func (s staticSandboxes) SandboxIP(name string) (string, bool) {
	ip, ok := s[name]
	return ip, ok
}

func newMockE2BClient(t *testing.T, srv *MockE2BServer, apiKey string) *e2b.Client {
	t.Helper()
	client, err := e2b.New(e2b.Config{APIURL: srv.URL(), SandboxURL: srv.URL(), APIKey: apiKey})
	require.NoError(t, err)
	return client
}

func TestMockE2B_ConnectAuthAndNotFound(t *testing.T) {
	// 测试场景：控制面校验 API Key；connect 不存在的 sandboxID 返回 404
	// 预期结果：错误 Key 返回 401；未知实例返回 ErrSandboxNotFound；已知实例返回 envd 令牌且计数 +1
	ctx := context.Background()
	srv := NewMockE2BServer(staticSandboxes{"sbx-0": "10.200.0.1"})
	t.Cleanup(srv.Close)

	_, err := newMockE2BClient(t, srv, "wrong").ConnectSandbox(ctx, "sbx-0")
	var httpErr *e2b.HTTPError
	require.True(t, errors.As(err, &httpErr), "err=%v", err)
	assert.Equal(t, 401, httpErr.StatusCode)

	client := newMockE2BClient(t, srv, E2EE2BAPIKey)
	_, err = client.ConnectSandbox(ctx, "sbx-missing")
	require.ErrorIs(t, err, e2b.ErrSandboxNotFound)

	session, err := client.ConnectSandbox(ctx, "sbx-0")
	require.NoError(t, err)
	assert.Equal(t, e2bEnvdVersion, session.EnvdVersion())
	assert.Equal(t, 1, srv.ConnectCount("sbx-0"))

	res, err := session.Run(ctx, "echo hello", time.Second)
	require.NoError(t, err)
	assert.Equal(t, 0, res.ExitCode)
	require.NoError(t, session.WriteFile(ctx, "/tmp/a.txt", []byte("abc")))
	assert.Equal(t, "abc", srv.Files("sbx-0")["/tmp/a.txt"])
}

// binaryAppOnMockE2B 构造经 Mock E2B 执行的 binary-app 插件（显式 sandbox_executor=e2b）。
func binaryAppOnMockE2B(t *testing.T, srv *MockE2BServer) pkgplugin.ReleaseStepExecutor {
	t.Helper()
	cfg := pluginconfig.BinaryAppConfig{SandboxExecutor: pluginconfig.SandboxExecutorE2B}
	cfg.Normalize()
	cfg.E2B.PollInterval = 10 * time.Millisecond
	p := binaryappplugin.New(cfg, zap.NewNop(), binaryappplugin.WithE2B(newMockE2BClient(t, srv, E2EE2BAPIKey)))
	exec, ok := p.(pkgplugin.ReleaseStepExecutor)
	require.True(t, ok)
	return exec
}

func sandboxAppConfig(p pkgplugin.ReleaseStepExecutor) map[string]any {
	config := map[string]any{
		"carrier": map[string]any{"type": "sandbox", "name": "sbx_game"},
		"package": map[string]any{
			"source": "cfs", "version": "2.3.1", "target": "/data/game",
			"cfs": map[string]any{"ip": "10.0.0.8", "sub_folder": "/game"},
		},
		"config_templates": []any{
			map[string]any{"path": "/data/conf/app.yaml", "content": "password: rendered-s3cret"},
		},
		"deploy": map[string]any{
			"scripts": []any{
				map[string]any{"name": "start", "content": "./start.sh", "timeout_seconds": float64(60)},
			},
			"sequences": map[string]any{"create": []any{"start"}},
		},
		pkgplugin.ConfigKeyCarrier: map[string]any{
			"type": "sandbox", "name": "sbx_game",
			"hosts": []any{
				map[string]any{"name": "sbx-0", "ip": "10.200.0.1", "ready": true},
				map[string]any{"name": "sbx-1", "ip": "10.200.0.2", "ready": true},
			},
		},
	}
	p.(plugin.ConfigEnricher).EnrichConfig("create", config, plugin.ActionContext{
		Operator: "alice", ComponentID: "cmp-app01",
		RequestContext: map[string]string{"space_id": "space-1", "component_name": "game_svr"},
	})
	return config
}

func TestMockE2B_BinaryAppRoundTrip(t *testing.T) {
	// 测试场景：真实 binary-app 插件经真实 E2B 客户端在 Mock E2B 上执行 cfs 挂载、配置下发与用户脚本
	// 预期结果：Mock 识别平台生成的启动 / 状态命令；「前 N 次仍在运行」不重复启动；收到渲染后的配置内容
	ctx := context.Background()
	srv := NewMockE2BServer(staticSandboxes{"sbx-0": "10.200.0.1", "sbx-1": "10.200.0.2"})
	t.Cleanup(srv.Close)
	p := binaryAppOnMockE2B(t, srv)
	step := func(name string) *pkgplugin.ReleaseStepContext {
		return &pkgplugin.ReleaseStepContext{Step: name, Action: "create", TaskID: "task-e2e01"}
	}

	srv.SetRunningPolls(2)
	out, err := p.ExecuteReleaseStep(ctx, step("prepare_package"), sandboxAppConfig(p))
	require.NoError(t, err)
	assert.Equal(t, "/data/game/2.3.1", out["package_path"])

	_, err = p.ExecuteReleaseStep(ctx, step("push_config"), sandboxAppConfig(p))
	require.NoError(t, err)

	out, err = p.ExecuteReleaseStep(ctx, step("start"), sandboxAppConfig(p))
	require.NoError(t, err)
	assert.NotEmpty(t, out)

	for _, id := range []string{"sbx-0", "sbx-1"} {
		assert.Equal(t, 1, srv.StartCount(id, "prepare_package"), "%s 运行中轮询不应重复启动", id)
		assert.Equal(t, 1, srv.StartCount(id, "start"))
		assert.Equal(t, []string{"prepare_package", "start"}, srv.StartedSteps(id))
		files := srv.Files(id)
		assert.Equal(t, "password: rendered-s3cret", files["/data/conf/app.yaml.bkenv.tmp"])
		assert.Contains(t, files["/var/tmp/bkenv/task-e2e01/start/script.sh"], "./start.sh")
	}
	assert.Equal(t, []string{"sbx-0", "sbx-1"}, srv.Sandboxes())

	// 同一任务重入：已有 exit=0 时直接复用结果，不重新启动
	_, err = p.ExecuteReleaseStep(ctx, step("start"), sandboxAppConfig(p))
	require.NoError(t, err)
	assert.Equal(t, 1, srv.StartCount("sbx-0", "start"))
}

func TestMockE2B_RuleFailsSingleSandboxThenRetrySucceeds(t *testing.T) {
	// 测试场景：按脚本片段配置单台沙箱失败一次，同一任务重试
	// 预期结果：首次失败并带退出码与日志；重试时重新启动且成功
	ctx := context.Background()
	srv := NewMockE2BServer(staticSandboxes{"sbx-0": "10.200.0.1", "sbx-1": "10.200.0.2"})
	t.Cleanup(srv.Close)
	p := binaryAppOnMockE2B(t, srv)
	srv.AddRule(MockE2BRule{SandboxID: "sbx-1", Fragment: "./start.sh", ExitCode: 3, Log: "boom", Times: 1})

	step := &pkgplugin.ReleaseStepContext{Step: "start", Action: "create", TaskID: "task-e2e02"}
	_, err := p.ExecuteReleaseStep(ctx, step, sandboxAppConfig(p))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "10.200.0.2")
	assert.Contains(t, err.Error(), "boom")

	_, err = p.ExecuteReleaseStep(ctx, step, sandboxAppConfig(p))
	require.NoError(t, err)
	assert.Equal(t, 1, srv.StartCount("sbx-0", "start"), "已成功的沙箱不重新启动")
	assert.Equal(t, 2, srv.StartCount("sbx-1", "start"), "失败的沙箱重新启动")
}

func TestMockE2B_ErrorDetailShowsInstanceAndExitHint(t *testing.T) {
	// 测试场景：CFS 挂载脚本在一台沙箱上以内置退出码 98 失败
	// 预期结果：错误行以「IP (实例名)」标识，退出码附带中文语义与脚本输出
	ctx := context.Background()
	srv := NewMockE2BServer(staticSandboxes{"sbx-0": "10.200.0.1", "sbx-1": "10.200.0.2"})
	t.Cleanup(srv.Close)
	p := binaryAppOnMockE2B(t, srv)
	srv.AddRule(MockE2BRule{
		SandboxID: "sbx-1", Fragment: "mount -t nfs", ExitCode: 98, Log: "bkenv: 版本目录 /data/game/2.3.1 不存在", Times: 1,
	})

	step := &pkgplugin.ReleaseStepContext{Step: "prepare_package", Action: "create", TaskID: "task-e2e03"}
	_, err := p.ExecuteReleaseStep(ctx, step, sandboxAppConfig(p))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "步骤 prepare_package（挂载 CFS 包目录）在 1 台主机执行失败")
	assert.Contains(t, err.Error(), "[10.200.0.2 (sbx-1)] 退出码 98（CFS 版本目录不存在）:\nbkenv: 版本目录 /data/game/2.3.1 不存在")
}

func TestMockE2B_VanishedScriptReportsTailLog(t *testing.T) {
	// 测试场景：脚本运行中实例重启，状态目录只剩日志、没有退出码
	// 预期结果：错误标注异常退出原因（不展示退出码），并附带脱敏后的脚本末尾日志
	ctx := context.Background()
	srv := NewMockE2BServer(staticSandboxes{"sbx-0": "10.200.0.1"})
	t.Cleanup(srv.Close)
	p := binaryAppOnMockE2B(t, srv)
	srv.AddRule(MockE2BRule{Fragment: "./start.sh", Vanish: true, Log: "loading conf\npassword=s3cret-db\n", Times: 1})
	config := sandboxAppConfig(p)
	carrier := config[pkgplugin.ConfigKeyCarrier].(map[string]any)
	carrier["hosts"] = carrier["hosts"].([]any)[:1]

	step := &pkgplugin.ReleaseStepContext{Step: "start", Action: "create", TaskID: "task-e2e04"}
	_, err := p.ExecuteReleaseStep(ctx, step, config)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[10.200.0.1 (sbx-0)] 后台脚本异常退出")
	assert.Contains(t, err.Error(), "loading conf")
	assert.NotContains(t, err.Error(), "s3cret-db")
	assert.NotContains(t, err.Error(), "] 退出码")
}

func TestMockE2B_ConnectFailureIsChannelError(t *testing.T) {
	// 测试场景：载体实例在 E2B 侧已不存在（connect 404）
	// 预期结果：错误标注为 E2B 通道执行失败并带恢复提示，不展示误导性的「退出码 -1」
	srv := NewMockE2BServer(staticSandboxes{})
	t.Cleanup(srv.Close)
	p := binaryAppOnMockE2B(t, srv)

	step := &pkgplugin.ReleaseStepContext{Step: "start", Action: "create", TaskID: "task-e2e05"}
	_, err := p.ExecuteReleaseStep(context.Background(), step, sandboxAppConfig(p))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "[10.200.0.1 (sbx-0)] E2B 通道执行失败:\n连接沙箱 sbx-0 失败")
	assert.NotContains(t, err.Error(), "退出码 -1")
}
