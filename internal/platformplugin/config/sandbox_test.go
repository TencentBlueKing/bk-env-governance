package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pkgconfig "github.com/Tencent/bk-env-governance/pkg/config"
)

const minimalPluginYAML = `
bcs:
  gateway_host: "https://bcs.example.com"
  api_url: "https://bcs-api.example.com"
  token: "test-token"
udns:
  api_url: "https://udns.example.com"
  app_name: "test-app"
  app_token: "test-token"
gslb:
  api_url: "https://gslb.example.com"
  sys_id: 1
  zones:
    - name: "default"
      id: 1
      base_domain: "example.com"
environment_server:
  address: "env:9001"
extapi:
  bk_apigw:
    url_tmpl: "https://{{ apiName }}.example.com/prod"
    app_code: test
    app_secret: test
  txcmdb:
    base_url: "https://cmdb.example.com"
    app_id: test
    app_key: test
`

func writePluginYAML(t *testing.T, extra string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "plugin.yaml")
	require.NoError(t, os.WriteFile(path, []byte(minimalPluginYAML+extra), 0o600))
	return path
}

// TestLoadConfig_Sandbox 覆盖：登记集群与顶层交付配置并补齐默认值。
// 历史配置里的 allowed_images 被忽略，不再作为镜像白名单。
func TestLoadConfig_Sandbox(t *testing.T) {
	path := writePluginYAML(t, `
sandbox:
  clusters:
    - name: gz-pvm-01
      cluster_id: BCS-K8S-42222
      namespace: bkenv-sandbox
      default: true
      allowed_images:
        - mirrors.tencent.com/
  delivery:
    business_level3_id: 307206041
    maintenance_department_id: 3
    initial_password: test-initial-password
    os_name: Ubuntu
    os_kernel_version: "6.6"
`)
	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	require.Len(t, cfg.Sandbox.Clusters, 1)
	cluster := cfg.Sandbox.Clusters[0]
	assert.Equal(t, "gz-pvm-01", cluster.Name)
	assert.Equal(t, "BCS-K8S-42222", cluster.ClusterID)
	assert.Equal(t, "bkenv-sandbox", cluster.Namespace)
	assert.True(t, cluster.Default)
	assert.Equal(t, "80337", cfg.Sandbox.Delivery.TemplateID)
	assert.Equal(t, "5001454", cfg.Sandbox.Delivery.TemplateScopeID)
	assert.False(t, cluster.E2B.Enabled(), "未配置 e2b 时视为未接入")
}

const sandboxDeliveryYAML = `
  delivery:
    business_level3_id: 307206041
    maintenance_department_id: 3
    initial_password: test-initial-password
    os_name: Ubuntu
    os_kernel_version: "6.6"
`

func TestLoadConfig_SandboxE2B(t *testing.T) {
	cfg, err := LoadConfig(writePluginYAML(t, `
sandbox:
  clusters:
    - name: gz-pvm-01
      cluster_id: BCS-K8S-42222
      namespace: bkenv-sandbox
      e2b:
        api_url: " http://e2b-gateway.bcs-system.svc.cluster.local:8080 "
        sandbox_url: http://e2b-sandbox-gateway.bcs-system.svc.cluster.local
        api_key: e2b_key
`+sandboxDeliveryYAML))
	require.NoError(t, err)
	got := cfg.Sandbox.Clusters[0].E2B
	assert.Equal(t, SandboxE2BConfig{
		APIURL:     "http://e2b-gateway.bcs-system.svc.cluster.local:8080",
		SandboxURL: "http://e2b-sandbox-gateway.bcs-system.svc.cluster.local",
		APIKey:     "e2b_key",
	}, got)
	assert.True(t, got.Enabled())

	_, err = LoadConfig(writePluginYAML(t, `
sandbox:
  clusters:
    - name: gz-pvm-01
      cluster_id: BCS-K8S-42222
      namespace: bkenv-sandbox
      e2b:
        api_url: http://e2b-gateway
`+sandboxDeliveryYAML))
	require.ErrorContains(t, err, "sandbox.clusters[0].e2b")
}

func TestLoadConfig_SandboxInvalid(t *testing.T) {
	_, err := LoadConfig(writePluginYAML(t, `
sandbox:
  clusters:
    - name: a
`))
	require.ErrorContains(t, err, "cluster_id is required")
}

func TestSandboxConfig_Validate(t *testing.T) {
	valid := func() SandboxConfig {
		return SandboxConfig{
			Clusters: []SandboxClusterConfig{{Name: "a", ClusterID: "BCS-K8S-1", Namespace: "bkenv-sandbox"}},
			Delivery: SandboxDeliveryConfig{
				BusinessLevel3ID: 307206041, MaintenanceDepartmentID: 3,
				InitialPassword: "test", OSName: "test", OSKernelVersion: "6.6",
			},
		}
	}
	cases := map[string]struct {
		mutate func(*SandboxConfig)
		errMsg string
	}{
		"名称为空": {func(c *SandboxConfig) { c.Clusters[0].Name = "" }, "name is required"},
		"名称重复": {func(c *SandboxConfig) { c.Clusters = append(c.Clusters, c.Clusters[0]) }, "重复"},
		"多个默认集群": {func(c *SandboxConfig) {
			c.Clusters[0].Default = true
			c.Clusters = append(c.Clusters, SandboxClusterConfig{
				Name: "b", ClusterID: "BCS-K8S-2", Namespace: "bkenv-sandbox", Default: true,
			})
		}, "default"},
		"多集群未设默认": {func(c *SandboxConfig) {
			c.Clusters = append(c.Clusters, SandboxClusterConfig{
				Name: "b", ClusterID: "BCS-K8S-2", Namespace: "bkenv-sandbox",
			})
		}, "必须将其中一个设为 default"},
		"缺少交付配置": {func(c *SandboxConfig) { c.Delivery = SandboxDeliveryConfig{} }, "delivery"},
		"E2B 缺 api_key": {func(c *SandboxConfig) {
			c.Clusters[0].E2B = SandboxE2BConfig{APIURL: "http://a", SandboxURL: "http://s"}
		}, "同时配置或同时留空"},
		"E2B 仅 api_key": {func(c *SandboxConfig) { c.Clusters[0].E2B = SandboxE2BConfig{APIKey: "k"} }, "e2b"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := valid()
			tc.mutate(&cfg)
			cfg.Normalize()
			require.ErrorContains(t, cfg.Validate(), tc.errMsg)
		})
	}

	cfg := valid()
	cfg.Normalize()
	require.NoError(t, cfg.Validate())
	for _, ignored := range []string{"", "Bad_NS"} {
		cfg.Clusters[0].Namespace = ignored
		cfg.Normalize()
		require.NoError(t, cfg.Validate(), "旧 namespace 配置不再参与资源定位")
	}
}

func TestSandboxConfig_FindCluster(t *testing.T) {
	empty := SandboxConfig{}
	_, err := empty.FindCluster("")
	require.Error(t, err)

	single := SandboxConfig{Clusters: []SandboxClusterConfig{{Name: "a", ClusterID: "1", Namespace: "ns"}}}
	got, err := single.FindCluster("")
	require.NoError(t, err)
	assert.Equal(t, "a", got.Name)

	multi := SandboxConfig{Clusters: []SandboxClusterConfig{
		{Name: "a", ClusterID: "1", Namespace: "ns"}, {Name: "b", ClusterID: "2", Namespace: "ns"},
	}}
	_, err = multi.FindCluster("")
	require.ErrorContains(t, err, "未设置默认集群")
	multi.Clusters[1].Default = true
	got, err = multi.FindCluster("")
	require.NoError(t, err)
	assert.Equal(t, "b", got.Name)
	got, err = multi.FindCluster("a")
	require.NoError(t, err)
	assert.Equal(t, "1", got.ClusterID)
	_, err = multi.FindCluster("c")
	require.Error(t, err)
}

func TestLoadConfig_SandboxWebConsole(t *testing.T) {
	t.Setenv("SANDBOX_WEBCONSOLE_APP_SECRET", "env-wc-secret")
	cfg, err := LoadConfig(writePluginYAML(t, `
sandbox:
  clusters:
    - name: gz-pvm-01
      cluster_id: BCS-K8S-42222
      project_id: bkenv-proj
      default: true
  webconsole:
    enabled: true
    api_url: " https://bcs-api-gateway.apigw.example.com/prod/ "
    app_code: bkenv-wc
    session_timeout_minutes: 8
    conn_idle_timeout_minutes: 45
    allowed_url_hosts:
      - " BCS.Example.com "
`+sandboxDeliveryYAML))
	require.NoError(t, err)
	assert.Equal(t, "bkenv-proj", cfg.Sandbox.Clusters[0].ProjectID)
	assert.True(t, cfg.Sandbox.WebConsole.Enabled)
	assert.Equal(t, "https://bcs-api-gateway.apigw.example.com/prod", cfg.Sandbox.WebConsole.APIURL)
	assert.Equal(t, "bkenv-wc", cfg.Sandbox.WebConsole.AppCode)
	assert.Equal(t, "env-wc-secret", cfg.Sandbox.WebConsole.AppSecret)
	assert.EqualValues(t, 8, cfg.Sandbox.WebConsole.SessionTimeoutMinutes)
	assert.EqualValues(t, 45, cfg.Sandbox.WebConsole.ConnIdleTimeoutMinutes)
	assert.Equal(t, []string{"bcs.example.com"}, cfg.Sandbox.WebConsole.AllowedURLHosts)
	assert.Empty(t, cfg.Sandbox.WebConsole.DefaultCommand)
}

func TestSandboxConfig_ValidateWebConsole(t *testing.T) {
	valid := func() SandboxConfig {
		return SandboxConfig{
			Clusters: []SandboxClusterConfig{{Name: "a", ClusterID: "BCS-K8S-1", ProjectID: "proj-1"}},
			Delivery: SandboxDeliveryConfig{
				BusinessLevel3ID: 307206041, MaintenanceDepartmentID: 3,
				InitialPassword: "test", OSName: "test", OSKernelVersion: "6.6",
			},
			WebConsole: SandboxWebConsoleConfig{Enabled: true},
		}
	}

	cfg := valid()
	cfg.Normalize()
	require.NoError(t, cfg.Validate())
	assert.Equal(t, DefaultWebConsoleSessionTimeoutMinutes, cfg.WebConsole.SessionTimeoutMinutes)
	assert.Equal(t, DefaultWebConsoleConnIdleTimeoutMinutes, cfg.WebConsole.ConnIdleTimeoutMinutes)

	cases := map[string]struct {
		mutate func(*SandboxConfig)
		errMsg string
	}{
		"启用但缺 project_id": {
			mutate: func(c *SandboxConfig) { c.Clusters[0].ProjectID = "" },
			errMsg: "project_id is required",
		},
		"app_code 未配对 app_secret": {
			mutate: func(c *SandboxConfig) { c.WebConsole.AppCode = "only-code" },
			errMsg: "成对配置",
		},
		"session_timeout 超上限": {
			mutate: func(c *SandboxConfig) { c.WebConsole.SessionTimeoutMinutes = 30 },
			errMsg: "session_timeout_minutes",
		},
		"conn_idle_timeout 超上限": {
			mutate: func(c *SandboxConfig) { c.WebConsole.ConnIdleTimeoutMinutes = 200 },
			errMsg: "conn_idle_timeout_minutes",
		},
		"非法 api_url": {
			mutate: func(c *SandboxConfig) { c.WebConsole.APIURL = "ftp://invalid" },
			errMsg: "api_url",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := valid()
			tc.mutate(&c)
			c.Normalize()
			require.ErrorContains(t, c.Validate(), tc.errMsg)
		})
	}
}

func TestSandboxWebConsoleGateway(t *testing.T) {
	base := pkgconfig.BkAPIGWConfig{URLTmpl: "https://gateway", Stage: "prod", AppCode: "base", AppSecret: "base-secret"}
	cfg := Config{ExtAPI: pkgconfig.ExtAPIConfig{BkAPIGW: base}}
	require.Equal(t, base, cfg.SandboxWebConsoleGateway())

	cfg.ExtAPI.BCS = pkgconfig.ExtAPIGatewayStage{Stage: "stag", AppCode: "bcs", AppSecret: "bcs-secret"}
	want := base
	want.Stage, want.AppCode, want.AppSecret = "stag", "bcs", "bcs-secret"
	cfg.Sandbox.WebConsole.APIURL = "https://console"
	want.URLTmpl = "https://console"
	require.Equal(t, want, cfg.SandboxWebConsoleGateway())

	cfg.Sandbox.WebConsole.Stage = "test"
	cfg.Sandbox.WebConsole.AppCode, cfg.Sandbox.WebConsole.AppSecret = "wc", "wc-secret"
	want.Stage, want.AppCode, want.AppSecret = "test", "wc", "wc-secret"
	require.Equal(t, want, cfg.SandboxWebConsoleGateway())
	require.Equal(t, base, cfg.ExtAPI.BkAPIGW)
}
