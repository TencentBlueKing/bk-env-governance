package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfig_BinaryAppDefaults(t *testing.T) {
	cfg, err := LoadConfig(writePluginYAML(t, ""))
	require.NoError(t, err)
	assert.Equal(t, BinaryAppConfig{
		SandboxExecutor: SandboxExecutorJOB,
		JOB:             BinaryAppJOBConfig{Account: "root", PollInterval: 3 * time.Second},
		E2B:             BinaryAppE2BConfig{Concurrency: 20, PollInterval: 3 * time.Second},
	}, cfg.BinaryApp)
}

func TestLoadConfig_BinaryAppOverride(t *testing.T) {
	cfg, err := LoadConfig(writePluginYAML(t, `
binary_app:
  sandbox_executor: e2b
  job:
    account: deploy
    poll_interval: 5s
    web_url_tmpl: "https://job.example.com/biz/{bk_biz_id}/execute/task/{job_instance_id}"
  e2b:
    concurrency: 50
    poll_interval: 2s
`))
	require.NoError(t, err)
	assert.Equal(t, SandboxExecutorE2B, cfg.BinaryApp.SandboxExecutor)
	assert.Equal(t, "deploy", cfg.BinaryApp.JOB.Account)
	assert.Equal(t, 5*time.Second, cfg.BinaryApp.JOB.PollInterval)
	assert.Contains(t, cfg.BinaryApp.JOB.WebURLTmpl, "{job_instance_id}")
	assert.Equal(t, 50, cfg.BinaryApp.E2B.Concurrency)
	assert.Equal(t, 2*time.Second, cfg.BinaryApp.E2B.PollInterval)
}

func TestLoadConfig_BinaryAppInvalid(t *testing.T) {
	_, err := LoadConfig(writePluginYAML(t, `
binary_app:
  e2b:
    concurrency: -1
`))
	require.ErrorContains(t, err, "binary_app.e2b.concurrency")
}

func TestBinaryAppConfig_Validate(t *testing.T) {
	cases := map[string]struct {
		mutate func(*BinaryAppConfig)
		errMsg string
	}{
		"JOB 轮询间隔过小": {func(c *BinaryAppConfig) { c.JOB.PollInterval = 100 * time.Millisecond }, "binary_app.job.poll_interval"},
		"JOB 轮询间隔为负": {func(c *BinaryAppConfig) { c.JOB.PollInterval = -time.Second }, "binary_app.job.poll_interval"},
		"E2B 轮询间隔过小": {func(c *BinaryAppConfig) { c.E2B.PollInterval = time.Millisecond }, "binary_app.e2b.poll_interval"},
		"E2B 并发为负":   {func(c *BinaryAppConfig) { c.E2B.Concurrency = -1 }, "binary_app.e2b.concurrency"},
		"E2B 并发超过上限": {func(c *BinaryAppConfig) { c.E2B.Concurrency = 1000 }, "binary_app.e2b.concurrency"},
		"沙箱执行通道非法":   {func(c *BinaryAppConfig) { c.SandboxExecutor = "ssh" }, "binary_app.sandbox_executor"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var cfg BinaryAppConfig
			tc.mutate(&cfg)
			cfg.Normalize()
			require.ErrorContains(t, cfg.Validate(), tc.errMsg)
		})
	}

	var cfg BinaryAppConfig
	cfg.Normalize()
	require.NoError(t, cfg.Validate())
	assert.Equal(t, "root", cfg.JOB.Account)
	assert.Equal(t, SandboxExecutorJOB, cfg.SandboxExecutor)
}

// TestLoadConfig_JOBGatewayOverride JOB 复用 extapi.bk_apigw，可经 extapi.job 单独覆盖 stage。
func TestLoadConfig_JOBGatewayOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plugin.yaml")
	content := strings.Replace(minimalPluginYAML, "extapi:\n", "extapi:\n  job:\n    stage: jobstage\n", 1)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	base := cfg.ExtAPI.BkAPIGW
	gw := base.WithGateway(cfg.ExtAPI.JOB)
	assert.Equal(t, "jobstage", gw.Stage)
	assert.Equal(t, base.URLTmpl, gw.URLTmpl)
	assert.Equal(t, base.AppCode, gw.AppCode)
}
