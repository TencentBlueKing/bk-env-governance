package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const userTokenBaseYAML = `
service:
  name: test-env
database:
  driver: mysql
  host: localhost
  database: test
`

func writeEnvServerConfig(t *testing.T, extra string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "environment-server.yaml")
	require.NoError(t, os.WriteFile(path, []byte(userTokenBaseYAML+extra), 0o600))
	return path
}

func TestLoadEnvironmentServerConfig_UserTokenDefaults(t *testing.T) {
	cfg, err := LoadEnvironmentServerConfig(writeEnvServerConfig(t, ""))
	require.NoError(t, err)
	require.Equal(t, UserTokenConfig{
		Enabled:            false,
		AuthAPIURL:         "http://apigw.example.com/auth_api",
		EnvName:            "prod",
		ObserveThrottle:    5 * time.Minute,
		RefreshEnabled:     true,
		RefreshInterval:    time.Hour,
		RefreshBefore:      168 * time.Hour,
		IdleTTL:            2160 * time.Hour,
		MaxRefreshFailures: 3,
		Lease:              2 * time.Minute,
	}, cfg.UserToken)
}

func TestLoadEnvironmentServerConfig_UserTokenEnabledRequiresAppCredentials(t *testing.T) {
	_, err := LoadEnvironmentServerConfig(writeEnvServerConfig(t, `
user_token:
  enabled: true
`))
	require.ErrorContains(t, err, "user_token")

	_, err = LoadEnvironmentServerConfig(writeEnvServerConfig(t, `
extapi:
  bk_apigw:
    app_code: bk-env
    app_secret: s
user_token:
  enabled: true
  auth_api_url: ""
`))
	require.ErrorContains(t, err, "user_token.auth_api_url")

	cfg, err := LoadEnvironmentServerConfig(writeEnvServerConfig(t, `
extapi:
  bk_apigw:
    app_code: bk-env
    app_secret: s
user_token:
  enabled: true
`))
	require.NoError(t, err)
	require.True(t, cfg.UserToken.Enabled)
}
