// Package components provides CLI commands for component instances and templates.
package components

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	compapi "github.com/Tencent/bk-env-governance/internal/apiclient/component"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "component <id>",
		Aliases: []string{"components", "comp", "comps"},
		Short:   "Delete a component",
		Example: `# Delete with confirmation
bkenv delete component comp-123

# Delete without confirmation
bkenv delete component comp-123 -y

# Delete and skip resource cleanup
bkenv delete component comp-123 -y --skip-cleanup
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "components")
			if err != nil {
				return err
			}
			// space is resolved but not directly used in the delete API call
			_ = space

			if !cmdutil.ConfirmDelete(cmd, "component", args[0]) {
				return nil
			}

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}

			var delParams *compapi.ComponentServiceDeleteInstanceParams
			if skip, _ := cmd.Flags().GetBool("skip-cleanup"); skip {
				t := true
				delParams = &compapi.ComponentServiceDeleteInstanceParams{SkipCleanup: &t}
			}

			resp, err := cc.ComponentServiceDeleteInstance(cmd.Context(), args[0], delParams)
			if err != nil {
				return fmt.Errorf("deleting component: %w", err)
			}

			if _, err := apiclient.ParseResponseRaw(resp); err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "component %q deleted.\n", args[0])
			return nil
		},
	}

	cmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")

	cmd.Flags().Bool("skip-cleanup", false, "Skip resource cleanup on delete")

	return cmd
}
