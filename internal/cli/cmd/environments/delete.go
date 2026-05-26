// Package environments provides CLI commands for environments and templates.
package environments

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "env <id>",
		Aliases: []string{"environments", "envs"},
		Short:   "Delete a env",
		Example: `# Delete with confirmation prompt
bkenv delete env env-abc123 --space space-abc123

# Delete without confirmation
bkenv delete env env-abc123 --space space-abc123 -y
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "environments")
			if err != nil {
				return err
			}

			if !cmdutil.ConfirmDelete(cmd, "env", args[0]) {
				return nil
			}

			ec, err := apiClient.EnvironmentClient()
			if err != nil {
				return fmt.Errorf("creating typed environment client: %w", err)
			}

			resp, err := ec.EnvironmentServiceDeleteEnvironment(cmd.Context(), space, args[0], nil)
			if err != nil {
				return fmt.Errorf("deleting environment: %w", err)
			}

			if _, err := apiclient.ParseResponseRaw(resp); err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "env %q deleted.\n", args[0])
			return nil
		},
	}

	cmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")

	return cmd
}
