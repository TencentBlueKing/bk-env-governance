// Package components provides CLI commands for component instances and templates.
package components

import (
	"fmt"
	"net/http"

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
		Long: `Delete a component.

Environment components are marked for removal and deleted by the next environment deploy.
Space-scoped components (--space-scoped) are deleted through the space-scoped API: an undeployed
component is removed immediately; a deployed one starts a destroy task that removes cloud
resources first, then the record. Use --skip-cleanup to remove only the platform record.`,
		Example: `# Delete with confirmation
bkenv delete component comp-123

# Delete without confirmation
bkenv delete component comp-123 -y

# Delete and skip resource cleanup
bkenv delete component comp-123 -y --skip-cleanup

# Delete a space-scoped component (destroys its cloud resources)
bkenv delete component comp-123 --space space-abc123 --space-scoped -y`,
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

			spaceScoped, _ := cmd.Flags().GetBool("space-scoped")
			skipCleanup, _ := cmd.Flags().GetBool("skip-cleanup")
			force, _ := cmd.Flags().GetBool("force")
			if force && !spaceScoped {
				return fmt.Errorf("--force is only supported together with --space-scoped")
			}

			if !cmdutil.ConfirmDelete(cmd, "component", args[0]) {
				return nil
			}

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}

			var resp *http.Response
			if spaceScoped {
				params := &compapi.ComponentServiceDeleteSpaceScopedComponentParams{}
				if skipCleanup {
					params.SkipCleanup = &skipCleanup
				}
				if force {
					params.Force = &force
				}
				resp, err = cc.ComponentServiceDeleteSpaceScopedComponent(cmd.Context(), space, args[0], params)
			} else {
				var delParams *compapi.ComponentServiceDeleteInstanceParams
				if skipCleanup {
					delParams = &compapi.ComponentServiceDeleteInstanceParams{SkipCleanup: &skipCleanup}
				}
				resp, err = cc.ComponentServiceDeleteInstance(cmd.Context(), args[0], delParams)
			}
			if err != nil {
				return fmt.Errorf("deleting component: %w", err)
			}

			if _, err := apiclient.ParseResponseRaw(resp); err != nil {
				return err
			}

			if spaceScoped {
				fmt.Fprintf(cmd.OutOrStdout(),
					"space-scoped component %q deletion accepted (deployed components are removed after the destroy task succeeds).\n",
					args[0])
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "component %q deleted.\n", args[0])
			return nil
		},
	}

	cmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")
	cmd.Flags().Bool("skip-cleanup", false, "Skip resource cleanup on delete")
	cmd.Flags().Bool("space-scoped", false, "Delete a space-scoped component via the space-scoped API")
	cmd.Flags().Bool("force", false, "Force delete a space-scoped component (requires --space-scoped)")

	return cmd
}
