// Package members provides CLI commands for space members.
package members

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "member <user-id>",
		Aliases: []string{"members"},
		Short:   "Delete a member",
		Example: `# Remove a member (will prompt for confirmation)
bkenv delete member user-abc123 --space space-abc123

# Remove a member without confirmation prompt
bkenv delete member user-abc123 --space space-abc123 -y
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "members")
			if err != nil {
				return err
			}

			if !cmdutil.ConfirmDelete(cmd, "member", args[0]) {
				return nil
			}

			memberClient, err := apiClient.MemberClient()
			if err != nil {
				return fmt.Errorf("creating typed member client: %w", err)
			}

			resp, err := memberClient.MemberServiceRemoveMember(cmd.Context(), space, args[0])
			if err != nil {
				return fmt.Errorf("removing member: %w", err)
			}

			if _, err := apiclient.ParseResponseRaw(resp); err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "member %q deleted.\n", args[0])
			return nil
		},
	}

	cmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")

	return cmd
}
