package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pkgconfig "github.com/Tencent/bk-env-governance/pkg/config"
)

func TestConfig_GetGRPCAddress(t *testing.T) {
	cfg := &Config{
		Server: pkgconfig.ServerConfig{
			GRPC: pkgconfig.GRPCConfig{
				Address: "127.0.0.1",
				Port:    9090,
			},
		},
	}
	assert.Equal(t, "127.0.0.1:9090", cfg.GetGRPCAddress())
}

func TestConfig_EnvironmentServerGRPCAddress_PrefersEnvironmentServer(t *testing.T) {
	cfg := &Config{
		EnvironmentServer: EnvironmentServerConfig{Address: "env:9001"},
		ComponentService:  ComponentServiceConfig{Address: "legacy:8081"},
	}
	assert.Equal(t, "env:9001", cfg.EnvironmentServerGRPCAddress())
}

func TestConfig_EnvironmentServerGRPCAddress_FallsBackToComponentService(t *testing.T) {
	cfg := &Config{
		ComponentService: ComponentServiceConfig{Address: "legacy:8081"},
	}
	assert.Equal(t, "legacy:8081", cfg.EnvironmentServerGRPCAddress())
}

func TestLoadConfig_Success(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.yaml")
	content := "\n" +
		"bcs:\n" +
		`  gateway_host: "https://bcs.example.com"` + "\n" +
		`  api_url: "https://bcs-api.example.com"` + "\n" +
		`  token: "test-token"` + "\n" +
		"udns:\n" +
		`  api_url: "https://udns.example.com"` + "\n" +
		`  app_name: "test-app"` + "\n" +
		`  app_token: "test-token"` + "\n" +
		"gslb:\n" +
		`  api_url: "https://gslb.example.com"` + "\n" +
		"  sys_id: 1\n" +
		"  zones:\n" +
		`    - name: "default"` + "\n" +
		"      id: 1\n" +
		`      base_domain: "example.com"` + "\n" +
		"server:\n" +
		"  grpc:\n" +
		`    address: "0.0.0.0"` + "\n" +
		"    port: 9090\n" +
		"environment_server:\n" +
		`  address: "env:9001"` + "\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Equal(t, "https://bcs.example.com", cfg.BCS.GatewayHost)
	assert.Equal(t, "https://bcs-api.example.com", cfg.BCS.APIURL)
	assert.Equal(t, "test-token", cfg.BCS.Token)
	assert.Equal(t, 30*time.Second, cfg.BCS.Timeout)
	assert.False(t, cfg.IsComponentEnabled("system", "mysql"))
	assert.False(t, cfg.IsComponentEnabled("dbm", "redis"))
	assert.Empty(t, cfg.BCS.AllowSharedClusterIDs)
}

func TestLoadConfig_BCSAllowSharedClusterIDs(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.yaml")
	content := "\n" +
		"bcs:\n" +
		`  gateway_host: "https://bcs.example.com"` + "\n" +
		`  api_url: "https://bcs-api.example.com"` + "\n" +
		`  token: "test-token"` + "\n" +
		"  allow_shared_cluster_ids:\n" +
		`    - "BCS-K8S-00001"` + "\n" +
		`    - "BCS-K8S-00002"` + "\n" +
		"udns:\n" +
		`  api_url: "https://udns.example.com"` + "\n" +
		`  app_name: "test-app"` + "\n" +
		`  app_token: "test-token"` + "\n" +
		"gslb:\n" +
		`  api_url: "https://gslb.example.com"` + "\n" +
		"  sys_id: 1\n" +
		"  zones:\n" +
		`    - name: "default"` + "\n" +
		"      id: 1\n" +
		`      base_domain: "example.com"` + "\n" +
		"environment_server:\n" +
		`  address: "env:9001"` + "\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Equal(t, []string{"BCS-K8S-00001", "BCS-K8S-00002"}, cfg.BCS.AllowSharedClusterIDs)
}

func TestLoadConfig_ComponentSwitches(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.yaml")
	content := "\n" +
		"bcs:\n" +
		`  gateway_host: "https://bcs.example.com"` + "\n" +
		`  api_url: "https://bcs-api.example.com"` + "\n" +
		`  token: "test-token"` + "\n" +
		"udns:\n" +
		`  api_url: "https://udns.example.com"` + "\n" +
		`  app_name: "test-app"` + "\n" +
		`  app_token: "test-token"` + "\n" +
		"gslb:\n" +
		`  api_url: "https://gslb.example.com"` + "\n" +
		"  sys_id: 1\n" +
		"  zones:\n" +
		`    - name: "default"` + "\n" +
		"      id: 1\n" +
		`      base_domain: "example.com"` + "\n" +
		"components:\n" +
		"  system:\n" +
		"    mysql:\n" +
		"      enabled: true\n" +
		"    namespace:\n" +
		"      enabled: false\n" +
		"environment_server:\n" +
		`  address: "env:9001"` + "\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.True(t, cfg.IsComponentEnabled("system", "mysql"))
	assert.False(t, cfg.IsComponentEnabled("system", "namespace"))
	assert.False(t, cfg.IsComponentEnabled("dbm", "mysql"))
}

func TestLoadConfig_RedisSpecPresets(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.yaml")
	content := `
bcs:
  gateway_host: "https://bcs.example.com"
  api_url: "https://bcs-api.example.com"
  token: "test-token"
udns:
  api_url: "https://udns.example.com"
  app_name: "test-app"
  app_token: "test-udns-token"
gslb:
  api_url: "https://gslb.example.com"
  sys_id: 1
  zones:
    - name: "default"
      id: 1
      base_domain: "example.com"
dbm:
  redis:
    spec_presets:
      standard:
        master_slave:
          name: "通用主从模版"
          description: "1C2G50GB"
          backend_group:
            spec_id: 153
            count: 1
        cluster:
          name: "通用集群模版"
          description: "2C4G100GB"
          backend_group:
            spec_id: 154
            count: 2
          proxy:
            spec_id: 152
            count: 2
environment_server:
  address: "env:9001"
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	require.NotNil(t, cfg)

	preset := cfg.DBM.Redis.SpecPresets["standard"]
	assert.Equal(t, "通用主从模版", preset.MasterSlave.Name)
	assert.Equal(t, "1C2G50GB", preset.MasterSlave.Description)
	assert.Equal(t, map[string]any{"spec_id": 153, "count": 1}, preset.MasterSlave.BackendGroup)
	assert.Equal(t, "通用集群模版", preset.Cluster.Name)
	assert.Equal(t, "2C4G100GB", preset.Cluster.Description)
	assert.Equal(t, map[string]any{"spec_id": 154, "count": 2}, preset.Cluster.BackendGroup)
	assert.Equal(t, map[string]any{"spec_id": 152, "count": 2}, preset.Cluster.Proxy)
}

// TestLoadConfig_KafkaDefaultsAndNoSpecPresets 验证 Kafka 默认 ZK 节点数与规格预设已移除（Story 137005930）。
func TestLoadConfig_KafkaDefaultsAndNoSpecPresets(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.yaml")
	content := `
bcs:
  gateway_host: "https://bcs.example.com"
  api_url: "https://bcs-api.example.com"
  token: "test-token"
udns:
  api_url: "https://udns.example.com"
  app_name: "test-app"
  app_token: "test-udns-token"
gslb:
  api_url: "https://gslb.example.com"
  sys_id: 1
  zones:
    - name: "default"
      id: 1
      base_domain: "example.com"
dbm:
  kafka:
    defaults:
      port: 9200
environment_server:
  address: "env:9001"
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	require.NotNil(t, cfg)

	assert.Equal(t, 3, cfg.DBM.Kafka.Defaults.ZookeeperCount, "zookeeper_count 默认应为 3")
}

func TestLoadConfig_TcaplusAndBkRepo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.yaml")
	content := `
bcs:
  gateway_host: "https://bcs.example.com"
  api_url: "https://bcs-api.example.com"
  token: "test-token"
udns:
  api_url: "https://udns.example.com"
  app_name: "test-app"
  app_token: "test-udns-token"
gslb:
  api_url: "https://gslb.example.com"
  sys_id: 1
  zones:
    - name: "default"
      id: 1
      base_domain: "example.com"
bkrepo:
  api_url: "https://bkrepo.example.com"
  username: "bk-env-governance"
  token: "repo-token"
  insecure_skip_verify: true
  timeout: 45s
tcaplus:
  oms:
    api_url: "https://tcaplus-oms.example.com"
    timeout: 20s
    poll:
      post_rebuild_wait: 150s
  schema_source:
    backend: bkrepo
    project: bkenv
    repo: custom
    top_prefix: tcaplus
    segment_pattern: "^[a-zA-Z0-9._-]{1,64}$"
    allowed_extensions: [".tgz", ".tar.gz", ".zip"]
    max_package_size: 52428800
    max_file_count: 1000
    max_single_file_size: 5242880
    download_timeout: 60s
    runtime_dir: /tmp/tcaplus-runtime
  defaults:
    keep_data: true
components:
  system:
    tcaplus:
      enabled: true
environment_server:
  address: "env:9001"
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := LoadConfig(path)
	require.NoError(t, err)

	assert.Equal(t, "https://bkrepo.example.com", cfg.BkRepo.APIURL)
	assert.Equal(t, "bk-env-governance", cfg.BkRepo.Username)
	assert.Equal(t, "repo-token", cfg.BkRepo.Token)
	assert.True(t, cfg.BkRepo.InsecureSkipVerify)
	assert.Equal(t, 45*time.Second, cfg.BkRepo.Timeout)
	assert.Equal(t, "https://tcaplus-oms.example.com", cfg.Tcaplus.OMS.APIURL)
	assert.Equal(t, 150*time.Second, cfg.Tcaplus.OMS.Poll.PostRebuildWait)
	assert.Equal(t, "/tmp/tcaplus-runtime", cfg.Tcaplus.SchemaSource.RuntimeDir)
	assert.Equal(t, []string{".tgz", ".tar.gz", ".zip"}, cfg.Tcaplus.SchemaSource.AllowedExtensions)
	assert.True(t, cfg.Tcaplus.Defaults.KeepData)
	assert.True(t, cfg.IsComponentEnabled("system", "tcaplus"))
}

func TestLoadConfig_ReadError(t *testing.T) {
	_, err := LoadConfig("/nonexistent/path/does-not-exist-12345.yaml")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to read config file")
}

func TestValidateConfig_MissingBCS(t *testing.T) {
	err := validateConfig(&Config{
		BCS: BCSConfig{APIURL: "x", Token: "t"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "gateway_host")
}

func TestValidateConfig_RequiresBCSAPIURL(t *testing.T) {
	err := validateConfig(&Config{
		BCS: BCSConfig{GatewayHost: "g", Token: "t"},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "api_url")
}

func validPlatformPluginConfig() *Config {
	return &Config{
		BCS: BCSConfig{
			GatewayHost: "https://bcs.example.com",
			APIURL:      "https://bcs-api.example.com",
			Token:       "token",
		},
		UDNS: UDNSServiceConfig{
			APIURL:   "https://udns.example.com",
			AppName:  "app",
			AppToken: "token",
		},
		GSLB: GSLBServiceConfig{
			APIURL: "https://gslb.example.com",
			SysId:  1,
			Zones: []ZoneConfig{{
				Name:       "default",
				ID:         1,
				BaseDomain: "example.com",
			}},
		},
		EnvironmentServer: EnvironmentServerConfig{Address: "env:9001"},
	}
}

func TestLoadConfig_GSLBCountryBlockSwitch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.yaml")
	content := "\n" +
		"bcs:\n" +
		`  gateway_host: "https://bcs.example.com"` + "\n" +
		`  api_url: "https://bcs-api.example.com"` + "\n" +
		`  token: "test-token"` + "\n" +
		"udns:\n" +
		`  api_url: "https://udns.example.com"` + "\n" +
		`  app_name: "test-app"` + "\n" +
		`  app_token: "test-token"` + "\n" +
		"gslb:\n" +
		`  api_url: "https://gslb.example.com"` + "\n" +
		"  sys_id: 1\n" +
		"  zones:\n" +
		`    - name: "default"` + "\n" +
		"      id: 1\n" +
		`      base_domain: "example.com"` + "\n" +
		"environment_server:\n" +
		`  address: "env:9001"` + "\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	assert.True(t, cfg.GSLB.EnableCountryBlock)

	content = strings.Replace(content, "  sys_id: 1\n", "  sys_id: 1\n  enable_country_block: false\n", 1)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err = LoadConfig(path)
	require.NoError(t, err)
	assert.False(t, cfg.GSLB.EnableCountryBlock)
}

func TestValidateRainbowConfig_SkipsWhenComponentNotEnabled(t *testing.T) {
	cfg := validPlatformPluginConfig()
	cfg.Rainbow = RainbowConfig{
		Endpoint: "http://rainbow.cn",
	}
	require.NoError(t, validateConfig(cfg))
}

func TestValidateRainbowConfig_RequiresDefaultCredentials(t *testing.T) {
	cfg := validPlatformPluginConfig()
	cfg.Components = ComponentSwitches{
		"system": {"rainbow": {Enabled: true}},
	}
	cfg.Rainbow = RainbowConfig{
		Endpoint: "http://rainbow.cn",
	}
	err := validateConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rainbow.credential.user_id")
}

func TestValidateRainbowConfig_RequiresEndpoint(t *testing.T) {
	cfg := validPlatformPluginConfig()
	cfg.Components = ComponentSwitches{
		"system": {"rainbow": {Enabled: true}},
	}
	cfg.Rainbow = RainbowConfig{
		Credential: RainbowDefaultCredential{UserID: "u", UserKey: "k"},
	}
	err := validateConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rainbow.endpoint")
}

func TestValidateConfig_RequiresEnvironmentServerAddress(t *testing.T) {
	cfg := validPlatformPluginConfig()
	cfg.EnvironmentServer = EnvironmentServerConfig{}
	err := validateConfig(cfg)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "environment_server.address")
}

func TestValidateConfig_AllowsLegacyComponentServiceAddress(t *testing.T) {
	cfg := validPlatformPluginConfig()
	cfg.EnvironmentServer = EnvironmentServerConfig{}
	cfg.ComponentService = ComponentServiceConfig{Address: "legacy:8081"}
	require.NoError(t, validateConfig(cfg))
}

func TestValidateRainbowConfig_AllowsWhenFullyConfigured(t *testing.T) {
	cfg := validPlatformPluginConfig()
	cfg.Components = ComponentSwitches{
		"system": {"rainbow": {Enabled: true}},
	}
	cfg.Rainbow = RainbowConfig{
		Credential: RainbowDefaultCredential{UserID: "u", UserKey: "k"},
		Endpoint:   "http://rainbow.cn",
	}
	require.NoError(t, validateConfig(cfg))
}

func TestIsRainbowComponentEnabled(t *testing.T) {
	cfg := &Config{
		Components: ComponentSwitches{
			"system": {"rainbow": {Enabled: true}},
		},
	}
	assert.True(t, cfg.IsRainbowComponentEnabled())

	cfg.Components["system"]["rainbow"] = ComponentSwitchConfig{Enabled: false}
	assert.False(t, cfg.IsRainbowComponentEnabled())
}
