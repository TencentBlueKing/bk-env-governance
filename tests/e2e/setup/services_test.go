package setup

import (
	"io"
	"net/http"
	"testing"
	"time"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/stretchr/testify/require"
)

func TestBKSopsMockInjectedBeforePluginStart(t *testing.T) {
	mock := newMockBKSopsServer()
	t.Cleanup(mock.Close)
	pluginCfg := &config.PluginServerConfig{}
	var startupOrder []string

	applyBKSopsE2EConfig(pluginCfg, mock.URL)
	startupOrder = append(startupOrder, "bksops-configured")
	simulatePluginStart := func() {
		require.NotEmpty(t, pluginCfg.BKSops.APIURL)
		require.NotEmpty(t, pluginCfg.BKSops.AppCode)
		require.NotEmpty(t, pluginCfg.BKSops.AppSecret)
		startupOrder = append(startupOrder, "plugin-started")
	}
	simulatePluginStart()

	require.Equal(t, []string{"bksops-configured", "plugin-started"}, startupOrder)
	resp, err := http.Post(mock.URL+"/create_task/200/100/", "application/json", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.JSONEq(t, `{"result":true,"data":{"task_id":1,"task_url":"http://bksops-e2e/task/1"}}`, string(body))
}

func TestEnvironmentServerConfigMapContainsExtAPI(t *testing.T) {
	cfg := &config.EnvironmentServerConfig{}
	cfg.Edition = config.EditionTE
	cfg.Encrypt = config.EncryptConfig{Algorithm: "SM4", Key: "0123456789abcdef"}
	cfg.ExtAPI.BkAPIGW.URLTmpl = "http://127.0.0.1:9/api/{{ apiName }}/{{ stage }}"
	cfg.ExtAPI.BkAPIGW.AppCode = "bk-env-governance"
	cfg.ExtAPI.BkAPIGW.AppSecret = "secret"
	cfg.ExtAPI.IAM.SystemID = "bk-env"
	cfg.ExtAPI.IAM.BCSSystemID = "bcs"

	mapped := structToMap(cfg)

	require.Equal(t, config.EditionTE, mapped["edition"])
	require.Equal(t, map[string]any{
		"algorithm": "SM4",
		"key":       "0123456789abcdef",
	}, mapped["encrypt"])
	extapi, ok := mapped["extapi"].(map[string]any)
	require.True(t, ok)
	bkAPIGW, ok := extapi["bk_apigw"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "http://127.0.0.1:9/api/{{ apiName }}/{{ stage }}", bkAPIGW["url_tmpl"])
	require.Equal(t, "bk-env-governance", bkAPIGW["app_code"])
	require.Equal(t, "secret", bkAPIGW["app_secret"])
	iamCfg, ok := extapi["iam"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "bk-env", iamCfg["system_id"])
	require.Equal(t, "bcs", iamCfg["bcs_system_id"])
}

func TestEnvironmentServerConfigMapContainsUserToken(t *testing.T) {
	cfg := &config.EnvironmentServerConfig{}
	cfg.UserToken = config.UserTokenConfig{
		Enabled: true, AuthAPIURL: "http://127.0.0.1:9/auth_api", EnvName: "prod",
		ObserveThrottle: time.Second, RefreshInterval: time.Hour, RefreshBefore: 168 * time.Hour,
		IdleTTL: 2160 * time.Hour, MaxRefreshFailures: 3, Lease: 2 * time.Minute,
	}

	userToken, ok := structToMap(cfg)["user_token"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, true, userToken["enabled"])
	require.Equal(t, "http://127.0.0.1:9/auth_api", userToken["auth_api_url"])
	require.Equal(t, "1s", userToken["observe_throttle"])
	require.Equal(t, false, userToken["refresh_enabled"])
}

func TestPluginServerConfigMapContainsBKSopsDependency(t *testing.T) {
	cfg := &config.PluginServerConfig{}
	applyBKSopsE2EConfig(cfg, "http://127.0.0.1:12345")

	mapped := structToMap(cfg)

	require.Equal(t, map[string]any{
		"api_url":         "http://127.0.0.1:12345",
		"app_code":        "e2e-bksops",
		"app_secret":      "e2e-bksops-secret",
		"timeout":         "30s",
		"create_task_qps": float64(50),
	}, mapped["bksops"])
}

func TestPlatformPluginConfigWiresBinaryAppMocks(t *testing.T) {
	path, err := writePlatformPluginConfig(t.TempDir(), 1, 2, &portAllocator{}, platformPluginMockURLs{
		DBM:           "http://127.0.0.1:7",
		BCS:           "http://127.0.0.1:8",
		Rainbow:       "http://127.0.0.1:9",
		UDNS:          "http://127.0.0.1:10",
		GSLB:          "http://127.0.0.1:11",
		ExtAPIURLTmpl: "http://127.0.0.1:3/api/{{ apiName }}/{{ stage }}",
		TxCMDB:        "http://127.0.0.1:4",
		E2B:           "http://127.0.0.1:5",
		HCM:           "http://127.0.0.1:6",
	})
	require.NoError(t, err)

	t.Setenv("BCS_TOKEN", "e2e-dummy-token")
	t.Setenv("UDNS_APP_TOKEN", "e2e-dummy-token")
	cfg, err := pluginconfig.LoadConfig(path)
	require.NoError(t, err)

	require.Equal(t, "http://127.0.0.1:8", cfg.BCS.GatewayHost)
	require.Equal(t, "http://127.0.0.1:4", cfg.ExtAPI.TxCMDB.BaseURL)
	require.Equal(t, "http://127.0.0.1:6", cfg.HCM.APIURL)
	require.True(t, cfg.IsComponentEnabled("system", "binary_app"))
	require.True(t, cfg.IsComponentEnabled("system", "cvm"))
	require.Equal(t, time.Second, cfg.BinaryApp.JOB.PollInterval)
	require.Equal(t, time.Second, cfg.BinaryApp.E2B.PollInterval)
	require.True(t, cfg.BinaryApp.JOB.UserToken)

	cluster, err := cfg.Sandbox.FindCluster("")
	require.NoError(t, err)
	require.Equal(t, sandboxE2EClusterID, cluster.ClusterID)
	require.True(t, cluster.E2B.Enabled())
	require.Equal(t, "http://127.0.0.1:5", cluster.E2B.APIURL)
	require.Equal(t, "http://127.0.0.1:5", cluster.E2B.SandboxURL)
	require.Equal(t, E2EE2BAPIKey, cluster.E2B.APIKey)
}
