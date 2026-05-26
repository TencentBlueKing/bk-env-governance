// Package config provides CLI configuration management for the bkenv tool.
//
// Configuration is loaded from ~/.bkenv/config.yaml by default, or a custom
// path specified by the --config flag or BKENV_CONFIG environment variable.
// Values can be overridden by environment variables (BKENV_SERVER, BKENV_TOKEN,
// BKENV_SPACE) and command-line flags.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// Config holds the CLI configuration values persisted in the config file.
type Config struct {
	Server       string `yaml:"server"`
	Token        string `yaml:"token"`
	DefaultSpace string `yaml:"defaultSpace"`
	OutputFormat string `yaml:"outputFormat"`
}

// DefaultConfigDir returns the default directory for bkenv configuration files.
func DefaultConfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".bkenv")
	}
	return filepath.Join(home, ".bkenv")
}

// DefaultConfigPath returns the default path to the bkenv config file.
func DefaultConfigPath() string {
	return filepath.Join(DefaultConfigDir(), "config.yaml")
}

// Load reads the config file from the default path and returns a Config.
// If the file does not exist, an empty Config is returned without error.
func Load() (*Config, error) {
	return LoadFrom(DefaultConfigPath())
}

// LoadFrom reads the config file at the given path and returns a Config.
// If the file does not exist, an empty Config is returned without error.
func LoadFrom(path string) (*Config, error) {
	cfg := &Config{}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, fmt.Errorf("read config file %s: %w", path, err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config file %s: %w", path, err)
	}

	return cfg, nil
}

// Save writes the given Config to the default config file path.
// The config directory is created with permissions 0700 if it does not exist.
// The config file is written with permissions 0600.
func Save(cfg *Config) error {
	return SaveTo(cfg, DefaultConfigPath())
}

// SaveTo writes the given Config to the specified file path.
// The parent directory is created with permissions 0700 if it does not exist.
// The file is written with permissions 0600.
func SaveTo(cfg *Config, path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("create config directory %s: %w", dir, err)
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("write config file %s: %w", path, err)
	}

	return nil
}

// ConfigPathFromCmd returns the config file path specified by the --config flag
// or the BKENV_CONFIG environment variable. Returns empty string if neither is set,
// which means the default path should be used.
func ConfigPathFromCmd(cmd *cobra.Command) string {
	if f := cmd.Flags().Lookup("config"); f != nil && f.Changed {
		return f.Value.String()
	}
	if envVal := os.Getenv("BKENV_CONFIG"); envVal != "" {
		return envVal
	}
	return ""
}

// ResolveConfigPath returns the effective config file path: the --config flag
// value if set, BKENV_CONFIG env var if set, or the default path.
func ResolveConfigPath(cmd *cobra.Command) string {
	if p := ConfigPathFromCmd(cmd); p != "" {
		return p
	}
	return DefaultConfigPath()
}

// LoadWithOverrides loads config from the file and applies overrides with the
// following precedence (highest to lowest):
//  1. Command-line flags
//  2. Environment variables (BKENV_SERVER, BKENV_TOKEN, BKENV_SPACE, BKENV_CONFIG)
//  3. Config file values
//
// If the --config flag or BKENV_CONFIG env var is set, that file is used
// instead of the default ~/.bkenv/config.yaml.
func LoadWithOverrides(cmd *cobra.Command) (*Config, error) {
	cfg, err := LoadFrom(ResolveConfigPath(cmd))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	// Apply environment variable overrides.
	applyEnvOverride(&cfg.Server, "BKENV_SERVER")
	applyEnvOverride(&cfg.Token, "BKENV_TOKEN")
	applyEnvOverride(&cfg.DefaultSpace, "BKENV_SPACE")

	// Apply flag overrides (only if explicitly set by the user).
	applyFlagOverride(cmd, "server", &cfg.Server)
	applyFlagOverride(cmd, "token", &cfg.Token)
	applyFlagOverride(cmd, "space", &cfg.DefaultSpace)
	applyFlagOverride(cmd, "output", &cfg.OutputFormat)

	return cfg, nil
}

// SetValue sets a single configuration key to the given value and saves the
// config file. Supported keys: server, token, defaultSpace, outputFormat.
// It uses the default config path.
func SetValue(key, value string) error {
	return SetValueTo(key, value, DefaultConfigPath())
}

// SetValueTo sets a single configuration key to the given value and saves to
// the specified config file path. Supported keys: server, token, defaultSpace,
// outputFormat.
func SetValueTo(key, value, configPath string) error {
	cfg, err := LoadFrom(configPath)
	if err != nil {
		return fmt.Errorf("load config for set: %w", err)
	}

	switch strings.ToLower(key) {
	case "server":
		cfg.Server = value
	case "token":
		cfg.Token = value
	case "defaultspace":
		cfg.DefaultSpace = value
	case "outputformat":
		cfg.OutputFormat = value
	default:
		return fmt.Errorf("unknown config key: %s", key)
	}

	if err := SaveTo(cfg, configPath); err != nil {
		return fmt.Errorf("save config after set: %w", err)
	}

	return nil
}

// ValueSource describes where a configuration value came from.
const (
	// SourceFile indicates the value came from the config file.
	SourceFile = "config file"
	// SourceEnv indicates the value came from an environment variable.
	SourceEnv = "environment variable"
	// SourceDefault indicates the value is the default (empty).
	SourceDefault = "default"
)

// GetValue returns the current value for the given config key and a string
// describing its source. Supported keys: server, token, defaultSpace, outputFormat.
func GetValue(key string) (string, string) {
	cfg, err := Load()
	if err != nil {
		return "", SourceDefault
	}

	type entry struct {
		fileVal string
		envVar  string
	}

	entries := map[string]entry{
		"server":       {fileVal: cfg.Server, envVar: "BKENV_SERVER"},
		"token":        {fileVal: cfg.Token, envVar: "BKENV_TOKEN"},
		"defaultspace": {fileVal: cfg.DefaultSpace, envVar: "BKENV_SPACE"},
		"outputformat": {fileVal: cfg.OutputFormat, envVar: ""},
	}

	e, ok := entries[strings.ToLower(key)]
	if !ok {
		return "", SourceDefault
	}

	// Check environment variable first (higher precedence than file).
	if e.envVar != "" {
		if envVal := os.Getenv(e.envVar); envVal != "" {
			return envVal, SourceEnv + " " + e.envVar
		}
	}

	if e.fileVal != "" {
		return e.fileVal, SourceFile
	}

	return "", SourceDefault
}

// applyEnvOverride sets target to the environment variable value if set and
// target is currently empty or being overridden.
func applyEnvOverride(target *string, envVar string) {
	if val := os.Getenv(envVar); val != "" {
		*target = val
	}
}

// applyFlagOverride sets target to the flag value if the flag was explicitly
// set by the user on the command line.
func applyFlagOverride(cmd *cobra.Command, flagName string, target *string) {
	f := cmd.Flags().Lookup(flagName)
	if f == nil {
		// Try persistent flags from parent commands.
		f = cmd.InheritedFlags().Lookup(flagName)
	}
	if f != nil && f.Changed {
		*target = f.Value.String()
	}
}
