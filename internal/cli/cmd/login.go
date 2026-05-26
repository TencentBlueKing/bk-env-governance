// Package cmd provides Cobra command definitions for the bkenv CLI tool.
package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/config"
)

// newLoginCmd returns the login subcommand for authenticating with the platform.
func newLoginCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "login",
		Short: "Authenticate with the BlueKing Environment Governance Platform",
		Long: `Authenticate with the BlueKing Environment Governance Platform.

Use --token to store a personal access token for API authentication.
Without --token, interactive login via 蓝鲸统一登录 will be used (coming soon).`,
		Example: `# Login with a personal access token
bkenv login --token <your-token>`,
		RunE: func(cmd *cobra.Command, args []string) error {
			token, _ := cmd.Flags().GetString("token")

			if token == "" {
				fmt.Fprintln(cmd.OutOrStdout(), "蓝鲸统一登录 support coming soon, use --token for now.")
				fmt.Fprintln(cmd.OutOrStdout(), "")
				fmt.Fprintln(cmd.OutOrStdout(), "Usage:")
				fmt.Fprintln(cmd.OutOrStdout(), "  bkenv login --token <your-token>")
				return nil
			}

			configPath := config.ResolveConfigPath(cmd)
			if err := config.SetValueTo("token", token, configPath); err != nil {
				return fmt.Errorf("save token: %w", err)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Login successful. Token saved to %s.\n", configPath)
			return nil
		},
	}

	cmd.Flags().String("token", "", "personal access token for authentication")

	return cmd
}
