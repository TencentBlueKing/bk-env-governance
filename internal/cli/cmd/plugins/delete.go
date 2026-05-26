// Package plugins provides CLI commands for plugin management.
package plugins

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "plugin <id>",
		Aliases: []string{"plugins"},
		Short:   "Delete a plugin",
		Example: `# Delete with confirmation prompt
bkenv delete plugin plugin-abc123

# Delete without confirmation
bkenv delete plugin plugin-abc123 -y
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			if !cmdutil.ConfirmDelete(cmd, "plugin", args[0]) {
				return nil
			}

			pc, err := apiClient.PluginClient()
			if err != nil {
				return fmt.Errorf("plugin client: %w", err)
			}
			resp, err := pc.PluginManagerServiceDeregisterPlugin(cmd.Context(), args[0], nil)
			if err != nil {
				return fmt.Errorf("request: %w", err)
			}
			if _, err := apiclient.ParseResponseRaw(resp); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "plugin %q deleted.\n", args[0])
			return nil
		},
	}

	cmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")

	return cmd
}
