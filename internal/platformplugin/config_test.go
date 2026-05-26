// Package platformplugin provides package functionality.
package platformplugin

import (
	"os"
	"path/filepath"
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

func TestLoadConfig_Success(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.yaml")
	content := "\n" +
		"bcs:\n" +
		`  gateway_host: "https://bcs.example.com"` + "\n" +
		`  api_url: "https://bcs-api.example.com"` + "\n" +
		`  token: "test-token"` + "\n" +
		"server:\n" +
		"  grpc:\n" +
		`    address: "0.0.0.0"` + "\n" +
		"    port: 9090\n"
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
}

func TestLoadConfig_ComponentSwitches(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "plugin.yaml")
	content := "\n" +
		"bcs:\n" +
		`  gateway_host: "https://bcs.example.com"` + "\n" +
		`  api_url: "https://bcs-api.example.com"` + "\n" +
		`  token: "test-token"` + "\n" +
		"components:\n" +
		"  system:\n" +
		"    mysql:\n" +
		"      enabled: true\n" +
		"    namespace:\n" +
		"      enabled: false\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := LoadConfig(path)
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.True(t, cfg.IsComponentEnabled("system", "mysql"))
	assert.False(t, cfg.IsComponentEnabled("system", "namespace"))
	assert.False(t, cfg.IsComponentEnabled("dbm", "mysql"))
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
