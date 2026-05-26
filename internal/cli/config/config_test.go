// Package config provides package functionality.
package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestConfig_LoadFrom_NonExistent_ShouldReturnEmpty verifies that loading from
// a non-existent file returns an empty Config with no error.
func TestConfig_LoadFrom_NonExistent_ShouldReturnEmpty(t *testing.T) {
	// 测试场景：从不存在的文件加载配置应返回空配置且无错误
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "does-not-exist", "config.yaml")

	cfg, err := LoadFrom(path)

	require.NoError(t, err)
	assert.NotNil(t, cfg)
	assert.Empty(t, cfg.Server)
	assert.Empty(t, cfg.Token)
	assert.Empty(t, cfg.DefaultSpace)
	assert.Empty(t, cfg.OutputFormat)
}

// TestConfig_LoadFrom_InvalidYAML_ShouldReturnError verifies that loading
// a file with invalid YAML content returns an error.
func TestConfig_LoadFrom_InvalidYAML_ShouldReturnError(t *testing.T) {
	// 测试场景：加载包含无效 YAML 的文件应返回解析错误
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(":::invalid yaml\n\t[[["), 0600))

	cfg, err := LoadFrom(path)

	assert.Error(t, err)
	assert.Nil(t, cfg)
	assert.Contains(t, err.Error(), "parse config file")
}

// TestConfig_SaveAndLoad_Roundtrip verifies that saving a Config and loading
// it back preserves all field values.
func TestConfig_SaveAndLoad_Roundtrip(t *testing.T) {
	// 测试场景：保存配置后重新加载，所有字段值应保持一致
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, ".bkenv", "config.yaml")

	original := &Config{
		Server:       "https://api.example.com",
		Token:        "my-secret-token",
		DefaultSpace: "space-123",
		OutputFormat: "json",
	}

	err := SaveTo(original, path)
	require.NoError(t, err)

	loaded, err := LoadFrom(path)
	require.NoError(t, err)

	assert.Equal(t, original.Server, loaded.Server)
	assert.Equal(t, original.Token, loaded.Token)
	assert.Equal(t, original.DefaultSpace, loaded.DefaultSpace)
	assert.Equal(t, original.OutputFormat, loaded.OutputFormat)
}

// TestConfig_SaveTo_CreatesDirectory verifies that SaveTo creates parent
// directories with correct permissions.
func TestConfig_SaveTo_CreatesDirectory(t *testing.T) {
	// 测试场景：SaveTo 应自动创建不存在的父目录
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "nested", "deep", "config.yaml")

	err := SaveTo(&Config{Server: "test"}, path)
	require.NoError(t, err)

	info, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

// TestConfig_SaveTo_FilePermissions verifies the config file is written
// with restricted permissions (0600).
func TestConfig_SaveTo_FilePermissions(t *testing.T) {
	// 测试场景：配置文件应以 0600 权限写入
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.yaml")

	err := SaveTo(&Config{Token: "secret"}, path)
	require.NoError(t, err)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
}

// TestConfig_SetValue_AllKeys verifies that SetValue correctly updates each
// supported key and persists it to the config file.
func TestConfig_SetValue_AllKeys(t *testing.T) {
	// 测试场景：SetValue 应正确保存每个支持的配置键
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	tests := []struct {
		name    string
		key     string
		value   string
		checkFn func(*Config) string
	}{
		{
			name:    "server",
			key:     "server",
			value:   "https://new-server.com",
			checkFn: func(c *Config) string { return c.Server },
		},
		{
			name:    "token",
			key:     "token",
			value:   "new-token-abc",
			checkFn: func(c *Config) string { return c.Token },
		},
		{
			name:    "defaultSpace",
			key:     "defaultSpace",
			value:   "my-space",
			checkFn: func(c *Config) string { return c.DefaultSpace },
		},
		{
			name:    "outputFormat",
			key:     "outputFormat",
			value:   "table",
			checkFn: func(c *Config) string { return c.OutputFormat },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := SetValue(tt.key, tt.value)
			require.NoError(t, err)

			cfg, err := Load()
			require.NoError(t, err)
			assert.Equal(t, tt.value, tt.checkFn(cfg))
		})
	}
}

// TestConfig_SetValue_UnknownKey_ShouldReturnError verifies that SetValue
// returns an error for an unsupported key.
func TestConfig_SetValue_UnknownKey_ShouldReturnError(t *testing.T) {
	// 测试场景：设置未知的配置键应返回错误
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	err := SetValue("unknownKey", "value")

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unknown config key")
}

// TestConfig_GetValue_FromFile_ShouldReturnFileSource verifies that GetValue
// returns the file value and "config file" source when the value is set in file
// and no env var overrides it.
func TestConfig_GetValue_FromFile_ShouldReturnFileSource(t *testing.T) {
	// 测试场景：从配置文件获取值时应返回 "config file" 来源
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	cfg := &Config{Server: "https://from-file.com"}
	err := Save(cfg)
	require.NoError(t, err)

	val, source := GetValue("server")

	assert.Equal(t, "https://from-file.com", val)
	assert.Equal(t, SourceFile, source)
}

// TestConfig_GetValue_FromEnv_ShouldReturnEnvSource verifies that GetValue
// returns the environment variable value with higher precedence than file.
func TestConfig_GetValue_FromEnv_ShouldReturnEnvSource(t *testing.T) {
	// 测试场景：环境变量应覆盖配置文件值，来源应包含 "environment variable"
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("BKENV_SERVER", "https://from-env.com")

	// Save a file value too, to prove env takes precedence.
	cfg := &Config{Server: "https://from-file.com"}
	require.NoError(t, Save(cfg))

	val, source := GetValue("server")

	assert.Equal(t, "https://from-env.com", val)
	assert.Contains(t, source, SourceEnv)
	assert.Contains(t, source, "BKENV_SERVER")
}

// TestConfig_GetValue_NotSet_ShouldReturnDefault verifies that GetValue
// returns empty string and "default" source when nothing is configured.
func TestConfig_GetValue_NotSet_ShouldReturnDefault(t *testing.T) {
	// 测试场景：未设置任何值时应返回空字符串和 "default" 来源
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	val, source := GetValue("server")

	assert.Empty(t, val)
	assert.Equal(t, SourceDefault, source)
}

// TestConfig_GetValue_UnknownKey_ShouldReturnDefault verifies that GetValue
// returns empty and "default" for an unsupported key.
func TestConfig_GetValue_UnknownKey_ShouldReturnDefault(t *testing.T) {
	// 测试场景：查询未知的配置键应返回默认来源
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	val, source := GetValue("nonexistent")

	assert.Empty(t, val)
	assert.Equal(t, SourceDefault, source)
}

// TestConfig_GetValue_TokenFromEnv verifies that the token key respects
// the BKENV_TOKEN env var.
func TestConfig_GetValue_TokenFromEnv(t *testing.T) {
	// 测试场景：token 配置应优先使用 BKENV_TOKEN 环境变量
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("BKENV_TOKEN", "env-token-value")

	val, source := GetValue("token")

	assert.Equal(t, "env-token-value", val)
	assert.Contains(t, source, "BKENV_TOKEN")
}

// TestConfig_GetValue_DefaultSpaceFromEnv verifies that the defaultSpace key
// respects the BKENV_SPACE env var.
func TestConfig_GetValue_DefaultSpaceFromEnv(t *testing.T) {
	// 测试场景：defaultSpace 配置应优先使用 BKENV_SPACE 环境变量
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("BKENV_SPACE", "env-space")

	val, source := GetValue("defaultSpace")

	assert.Equal(t, "env-space", val)
	assert.Contains(t, source, "BKENV_SPACE")
}

// TestConfig_GetValue_OutputFormatNoEnvVar verifies that outputFormat has
// no environment variable override (only file or default).
func TestConfig_GetValue_OutputFormatNoEnvVar(t *testing.T) {
	// 测试场景：outputFormat 没有对应的环境变量，只能从文件获取
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	cfg := &Config{OutputFormat: "yaml"}
	require.NoError(t, Save(cfg))

	val, source := GetValue("outputFormat")

	assert.Equal(t, "yaml", val)
	assert.Equal(t, SourceFile, source)
}

// newTestCmd creates a cobra.Command with the standard persistent flags
// used by LoadWithOverrides.
func newTestCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "test"}
	cmd.Flags().String("config", "", "config file path")
	cmd.Flags().String("server", "", "server address")
	cmd.Flags().String("token", "", "auth token")
	cmd.Flags().String("space", "", "default space")
	cmd.Flags().String("output", "", "output format")
	return cmd
}

// TestConfig_LoadWithOverrides_FileOnly verifies that config file values are
// used when no env vars or flags are set.
func TestConfig_LoadWithOverrides_FileOnly(t *testing.T) {
	// 测试场景：仅设置配置文件时，LoadWithOverrides 应返回文件值
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	fileCfg := &Config{
		Server:       "https://file-server.com",
		Token:        "file-token",
		DefaultSpace: "file-space",
		OutputFormat: "json",
	}
	require.NoError(t, Save(fileCfg))

	cmd := newTestCmd()
	cfg, err := LoadWithOverrides(cmd)

	require.NoError(t, err)
	assert.Equal(t, "https://file-server.com", cfg.Server)
	assert.Equal(t, "file-token", cfg.Token)
	assert.Equal(t, "file-space", cfg.DefaultSpace)
	assert.Equal(t, "json", cfg.OutputFormat)
}

// TestConfig_LoadWithOverrides_EnvOverridesFile verifies that environment
// variables override config file values.
func TestConfig_LoadWithOverrides_EnvOverridesFile(t *testing.T) {
	// 测试场景：环境变量应覆盖配置文件中的值
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("BKENV_SERVER", "https://env-server.com")
	t.Setenv("BKENV_TOKEN", "env-token")

	fileCfg := &Config{
		Server: "https://file-server.com",
		Token:  "file-token",
	}
	require.NoError(t, Save(fileCfg))

	cmd := newTestCmd()
	cfg, err := LoadWithOverrides(cmd)

	require.NoError(t, err)
	assert.Equal(t, "https://env-server.com", cfg.Server)
	assert.Equal(t, "env-token", cfg.Token)
}

// TestConfig_LoadWithOverrides_FlagOverridesEnv verifies that explicitly set
// flags override both env vars and config file values.
func TestConfig_LoadWithOverrides_FlagOverridesEnv(t *testing.T) {
	// 测试场景：命令行标志应覆盖环境变量和配置文件的值
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("BKENV_SERVER", "https://env-server.com")

	fileCfg := &Config{Server: "https://file-server.com"}
	require.NoError(t, Save(fileCfg))

	cmd := newTestCmd()
	// Simulate: bkenv --server https://flag-server.com
	require.NoError(t, cmd.Flags().Set("server", "https://flag-server.com"))

	cfg, err := LoadWithOverrides(cmd)

	require.NoError(t, err)
	assert.Equal(t, "https://flag-server.com", cfg.Server)
}

// TestConfig_LoadWithOverrides_FlagOverridesAll verifies complete precedence:
// flag > env > file for all supported keys.
func TestConfig_LoadWithOverrides_FlagOverridesAll(t *testing.T) {
	// 测试场景：完整优先级验证 - flag > env > file
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("BKENV_SERVER", "env-server")
	t.Setenv("BKENV_TOKEN", "env-token")
	t.Setenv("BKENV_SPACE", "env-space")

	fileCfg := &Config{
		Server:       "file-server",
		Token:        "file-token",
		DefaultSpace: "file-space",
		OutputFormat: "file-format",
	}
	require.NoError(t, Save(fileCfg))

	cmd := newTestCmd()
	require.NoError(t, cmd.Flags().Set("server", "flag-server"))
	require.NoError(t, cmd.Flags().Set("token", "flag-token"))
	require.NoError(t, cmd.Flags().Set("space", "flag-space"))
	require.NoError(t, cmd.Flags().Set("output", "flag-format"))

	cfg, err := LoadWithOverrides(cmd)

	require.NoError(t, err)
	assert.Equal(t, "flag-server", cfg.Server)
	assert.Equal(t, "flag-token", cfg.Token)
	assert.Equal(t, "flag-space", cfg.DefaultSpace)
	assert.Equal(t, "flag-format", cfg.OutputFormat)
}

// TestConfig_LoadWithOverrides_UnsetFlagDoesNotOverride verifies that flags
// not explicitly set by the user do not override env or file values.
func TestConfig_LoadWithOverrides_UnsetFlagDoesNotOverride(t *testing.T) {
	// 测试场景：未显式设置的标志不应覆盖环境变量或文件值
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("BKENV_SERVER", "env-server")

	cmd := newTestCmd()
	// Do NOT set the --server flag.

	cfg, err := LoadWithOverrides(cmd)

	require.NoError(t, err)
	assert.Equal(t, "env-server", cfg.Server)
}

// TestConfig_DefaultConfigDir_ReturnsExpectedPath verifies that DefaultConfigDir
// returns a path ending with .bkenv under the user's home directory.
func TestConfig_DefaultConfigDir_ReturnsExpectedPath(t *testing.T) {
	// 测试场景：DefaultConfigDir 应返回以 .bkenv 结尾的路径
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	dir := DefaultConfigDir()

	assert.Equal(t, filepath.Join(tmpDir, ".bkenv"), dir)
}

// TestConfig_DefaultConfigPath_ReturnsExpectedPath verifies that DefaultConfigPath
// returns a path ending with .bkenv/config.yaml under the user's home directory.
func TestConfig_DefaultConfigPath_ReturnsExpectedPath(t *testing.T) {
	// 测试场景：DefaultConfigPath 应返回 .bkenv/config.yaml 路径
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	path := DefaultConfigPath()

	assert.Equal(t, filepath.Join(tmpDir, ".bkenv", "config.yaml"), path)
}

// TestConfig_SaveAndLoad_EmptyConfig verifies that saving and loading an
// empty Config works correctly.
func TestConfig_SaveAndLoad_EmptyConfig(t *testing.T) {
	// 测试场景：保存空配置后加载应返回空配置
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.yaml")

	err := SaveTo(&Config{}, path)
	require.NoError(t, err)

	cfg, err := LoadFrom(path)
	require.NoError(t, err)

	assert.Empty(t, cfg.Server)
	assert.Empty(t, cfg.Token)
	assert.Empty(t, cfg.DefaultSpace)
	assert.Empty(t, cfg.OutputFormat)
}

// TestConfig_LoadFrom_ReadError verifies that LoadFrom returns an
// error when the target path cannot be read as a file.
func TestConfig_LoadFrom_ReadError(t *testing.T) {
	// 测试场景：当目标路径是目录而不是文件时，应返回读取错误。
	// 这里避免依赖 0000 权限，因为在 root 用户环境下该场景不稳定。
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.yaml")
	require.NoError(t, os.Mkdir(path, 0700))

	cfg, err := LoadFrom(path)

	require.Error(t, err)
	assert.Nil(t, cfg)
	assert.Contains(t, err.Error(), "read config file")
}

// TestConfig_ConfigPathFromCmd_FlagSet verifies that ConfigPathFromCmd returns
// the --config flag value when explicitly set.
func TestConfig_ConfigPathFromCmd_FlagSet(t *testing.T) {
	cmd := newTestCmd()
	require.NoError(t, cmd.Flags().Set("config", "/custom/path/config.yaml"))

	got := ConfigPathFromCmd(cmd)

	assert.Equal(t, "/custom/path/config.yaml", got)
}

// TestConfig_ConfigPathFromCmd_FlagNotSet verifies that ConfigPathFromCmd returns
// empty when --config is not set and no env var.
func TestConfig_ConfigPathFromCmd_FlagNotSet(t *testing.T) {
	t.Setenv("BKENV_CONFIG", "")

	cmd := newTestCmd()

	got := ConfigPathFromCmd(cmd)

	assert.Empty(t, got)
}

// TestConfig_ConfigPathFromCmd_EnvVar verifies that ConfigPathFromCmd returns
// the BKENV_CONFIG env var value when --config flag is not set.
func TestConfig_ConfigPathFromCmd_EnvVar(t *testing.T) {
	t.Setenv("BKENV_CONFIG", "/env/path/config.yaml")

	cmd := newTestCmd()

	got := ConfigPathFromCmd(cmd)

	assert.Equal(t, "/env/path/config.yaml", got)
}

// TestConfig_ConfigPathFromCmd_FlagOverridesEnv verifies that --config flag
// takes precedence over BKENV_CONFIG env var.
func TestConfig_ConfigPathFromCmd_FlagOverridesEnv(t *testing.T) {
	t.Setenv("BKENV_CONFIG", "/env/path/config.yaml")

	cmd := newTestCmd()
	require.NoError(t, cmd.Flags().Set("config", "/flag/path/config.yaml"))

	got := ConfigPathFromCmd(cmd)

	assert.Equal(t, "/flag/path/config.yaml", got)
}

// TestConfig_ResolveConfigPath_Default verifies that ResolveConfigPath returns
// the default path when neither --config nor BKENV_CONFIG is set.
func TestConfig_ResolveConfigPath_Default(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	t.Setenv("BKENV_CONFIG", "")

	cmd := newTestCmd()

	got := ResolveConfigPath(cmd)

	assert.Equal(t, filepath.Join(tmpDir, ".bkenv", "config.yaml"), got)
}

// TestConfig_ResolveConfigPath_FromFlag verifies that ResolveConfigPath returns
// the --config flag value.
func TestConfig_ResolveConfigPath_FromFlag(t *testing.T) {
	cmd := newTestCmd()
	require.NoError(t, cmd.Flags().Set("config", "/flag/config.yaml"))

	got := ResolveConfigPath(cmd)

	assert.Equal(t, "/flag/config.yaml", got)
}

// TestConfig_ResolveConfigPath_FromEnv verifies that ResolveConfigPath returns
// the BKENV_CONFIG env var value when --config is not set.
func TestConfig_ResolveConfigPath_FromEnv(t *testing.T) {
	t.Setenv("BKENV_CONFIG", "/env/config.yaml")

	cmd := newTestCmd()

	got := ResolveConfigPath(cmd)

	assert.Equal(t, "/env/config.yaml", got)
}

// TestConfig_SetValueTo_WritesToCustomPath verifies that SetValueTo writes
// the value to the specified config file path.
func TestConfig_SetValueTo_WritesToCustomPath(t *testing.T) {
	tmpDir := t.TempDir()
	customPath := filepath.Join(tmpDir, "custom-config.yaml")

	err := SetValueTo("server", "https://custom-server.com", customPath)
	require.NoError(t, err)

	cfg, err := LoadFrom(customPath)
	require.NoError(t, err)
	assert.Equal(t, "https://custom-server.com", cfg.Server)
}

// TestConfig_SetValueTo_PreservesExistingValues verifies that SetValueTo does
// not overwrite other fields in the target config file.
func TestConfig_SetValueTo_PreservesExistingValues(t *testing.T) {
	tmpDir := t.TempDir()
	customPath := filepath.Join(tmpDir, "custom-config.yaml")

	// Write initial config with multiple values.
	require.NoError(t, SaveTo(&Config{
		Server:       "https://original.com",
		Token:        "original-token",
		DefaultSpace: "original-space",
	}, customPath))

	err := SetValueTo("server", "https://new-server.com", customPath)
	require.NoError(t, err)

	cfg, err := LoadFrom(customPath)
	require.NoError(t, err)
	assert.Equal(t, "https://new-server.com", cfg.Server)
	assert.Equal(t, "original-token", cfg.Token)
	assert.Equal(t, "original-space", cfg.DefaultSpace)
}

// TestConfig_SetValueTo_UnknownKey verifies that SetValueTo returns an error
// for an unknown config key.
func TestConfig_SetValueTo_UnknownKey(t *testing.T) {
	tmpDir := t.TempDir()
	customPath := filepath.Join(tmpDir, "custom-config.yaml")

	err := SetValueTo("unknownKey", "value", customPath)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unknown config key")
}

// TestConfig_LoadWithOverrides_CustomConfigPath verifies that LoadWithOverrides
// reads from the file specified by --config flag instead of the default path.
func TestConfig_LoadWithOverrides_CustomConfigPath(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	// Write a default config that should NOT be used.
	require.NoError(t, Save(&Config{Server: "https://default-server.com"}))

	// Write a custom config that SHOULD be used.
	customPath := filepath.Join(tmpDir, "prod-config.yaml")
	require.NoError(t, SaveTo(&Config{Server: "https://prod-server.com"}, customPath))

	cmd := newTestCmd()
	require.NoError(t, cmd.Flags().Set("config", customPath))

	cfg, err := LoadWithOverrides(cmd)

	require.NoError(t, err)
	assert.Equal(t, "https://prod-server.com", cfg.Server)
}

// TestConfig_LoadWithOverrides_ConfigEnvVar verifies that LoadWithOverrides
// reads from the file specified by BKENV_CONFIG env var.
func TestConfig_LoadWithOverrides_ConfigEnvVar(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	// Write a default config that should NOT be used.
	require.NoError(t, Save(&Config{Server: "https://default-server.com"}))

	// Write a custom config that SHOULD be used.
	customPath := filepath.Join(tmpDir, "staging-config.yaml")
	require.NoError(t, SaveTo(&Config{Server: "https://staging-server.com"}, customPath))

	t.Setenv("BKENV_CONFIG", customPath)

	cmd := newTestCmd()

	cfg, err := LoadWithOverrides(cmd)

	require.NoError(t, err)
	assert.Equal(t, "https://staging-server.com", cfg.Server)
}

// TestConfig_LoadWithOverrides_ConfigFlagOverridesEnv verifies that --config
// flag takes precedence over BKENV_CONFIG env var in LoadWithOverrides.
func TestConfig_LoadWithOverrides_ConfigFlagOverridesEnv(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	envPath := filepath.Join(tmpDir, "env-config.yaml")
	require.NoError(t, SaveTo(&Config{Server: "https://env-server.com"}, envPath))

	flagPath := filepath.Join(tmpDir, "flag-config.yaml")
	require.NoError(t, SaveTo(&Config{Server: "https://flag-server.com"}, flagPath))

	t.Setenv("BKENV_CONFIG", envPath)

	cmd := newTestCmd()
	require.NoError(t, cmd.Flags().Set("config", flagPath))

	cfg, err := LoadWithOverrides(cmd)

	require.NoError(t, err)
	assert.Equal(t, "https://flag-server.com", cfg.Server)
}

// TestConfig_LoadFrom_ReadPermissionError verifies that LoadFrom returns an
// error when a regular file cannot be read due to permissions.
func TestConfig_LoadFrom_ReadPermissionError(t *testing.T) {
	// 测试场景：普通用户读取 0000 文件应返回权限错误。
	// root 用户可绕过权限位，因此在 root 环境下跳过该用例。
	if os.Geteuid() == 0 {
		t.Skip("root 用户可读取 0000 文件，跳过权限错误测试")
	}

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("server: test"), 0600))
	require.NoError(t, os.Chmod(path, 0000))

	cfg, err := LoadFrom(path)

	require.Error(t, err)
	assert.Nil(t, cfg)
	assert.Contains(t, err.Error(), "read config file")
}
