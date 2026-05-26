// Package cmdutil provides shared types and utilities for bkenv CLI commands.
package cmdutil

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/config"
)

// ClientFromCmd loads config with overrides, validates the server is configured,
// and returns both the config and an API client ready for use.
func ClientFromCmd(cmd *cobra.Command) (*config.Config, *apiclient.Client, error) {
	cfg, err := config.LoadWithOverrides(cmd)
	if err != nil {
		return nil, nil, fmt.Errorf("loading config: %w", err)
	}
	if cfg.Server == "" {
		return nil, nil, fmt.Errorf("server not configured, run: bkenv config set-server <url>")
	}
	return cfg, apiclient.New(cfg.Server, cfg.Token), nil
}

// RequireSpace resolves the space from the --space flag, falling back to
// cfg.DefaultSpace. Returns an error naming the resource if neither is set.
func RequireSpace(cmd *cobra.Command, cfg *config.Config, resource string) (string, error) {
	space, _ := cmd.Flags().GetString("space")
	if space == "" {
		space = cfg.DefaultSpace
	}
	if space == "" {
		return "", fmt.Errorf("--space is required for %s", resource)
	}
	return space, nil
}

// OptionalSpace resolves the space from the --space flag, falling back to
// cfg.DefaultSpace. Returns empty string if neither is set.
func OptionalSpace(cmd *cobra.Command, cfg *config.Config) string {
	space, _ := cmd.Flags().GetString("space")
	if space == "" {
		space = cfg.DefaultSpace
	}
	return space
}
