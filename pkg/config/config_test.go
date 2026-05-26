// Package config provides package functionality.
package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadEnvironmentServerConfig_SpaceAuthBypassFromYAML(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte("\n" +
		"service:\n" +
		"  name: test-env\n" +
		"  version: v1\n" +
		"server:\n" +
		"  grpc:\n" +
		"    address: 127.0.0.1\n" +
		"    port: 8081\n" +
		"  http:\n" +
		"    address: 127.0.0.1\n" +
		"    port: 8080\n" +
		"database:\n" +
		"  driver: mysql\n" +
		"  host: localhost\n" +
		"  port: 3306\n" +
		"  username: root\n" +
		"  password: root\n" +
		"  database: test\n" +
		"space_auth:\n" +
		"  bypass_business_role_check: true\n" +
		"  global_admin_user_ids:\n" +
		"    - admin-1\n" +
		"    - admin-2\n")
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	cfg, err := LoadEnvironmentServerConfig(configPath)
	require.NoError(t, err)
	require.True(t, cfg.SpaceAuth.BypassBusinessRoleCheck)
	require.Equal(t, []string{"admin-1", "admin-2"}, cfg.SpaceAuth.GlobalAdminUserIDs)
}

func TestLoadEnvironmentServerConfig_SpaceAuthBypassFromEnv(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "environment-server.yaml")
	content := []byte("\n" +
		"service:\n" +
		"  name: test-env\n" +
		"  version: v1\n" +
		"server:\n" +
		"  grpc:\n" +
		"    address: 127.0.0.1\n" +
		"    port: 8081\n" +
		"  http:\n" +
		"    address: 127.0.0.1\n" +
		"    port: 8080\n" +
		"database:\n" +
		"  driver: mysql\n" +
		"  host: localhost\n" +
		"  port: 3306\n" +
		"  username: root\n" +
		"  password: root\n" +
		"  database: test\n")
	require.NoError(t, os.WriteFile(configPath, content, 0o600))

	t.Setenv("SPACE_AUTH_BYPASS_BUSINESS_ROLE_CHECK", "true")
	t.Setenv("SPACE_AUTH_GLOBAL_ADMIN_USER_IDS", "root-1,root-2")

	cfg, err := LoadEnvironmentServerConfig(configPath)
	require.NoError(t, err)
	require.True(t, cfg.SpaceAuth.BypassBusinessRoleCheck)
	require.Equal(t, []string{"root-1", "root-2"}, cfg.SpaceAuth.GlobalAdminUserIDs)
}
