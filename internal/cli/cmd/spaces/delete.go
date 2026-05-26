// Package spaces provides CLI commands for spaces.
package spaces

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "space <id>",
		Aliases: []string{"spaces", "sp"},
		Short:   "Delete a space",
		Example: `# Delete with confirmation prompt
bkenv delete space space-abc123

# Delete without confirmation
bkenv delete space space-abc123 -y
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			if !cmdutil.ConfirmDelete(cmd, "space", args[0]) {
				return nil
			}

			spaceClient, err := apiClient.SpaceClient()
			if err != nil {
				return fmt.Errorf("creating typed space client: %w", err)
			}

			resp, err := spaceClient.SpaceServiceDeleteSpace(cmd.Context(), args[0], nil)
			if err != nil {
				return fmt.Errorf("deleting space: %w", err)
			}

			if _, err := apiclient.ParseResponseRaw(resp); err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "space %q deleted.\n", args[0])
			return nil
		},
	}

	cmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")

	return cmd
}
