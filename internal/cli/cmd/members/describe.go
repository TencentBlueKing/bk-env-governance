// Package members provides CLI commands for space members.
package members

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newDescribeCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "member <user-id>",
		Aliases: []string{"members"},
		Short:   "Show detailed information about a member",
		Example: `# Describe a member
bkenv describe member user-abc123 --space space-abc123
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

			memberClient, err := apiClient.MemberClient()
			if err != nil {
				return fmt.Errorf("creating typed member client: %w", err)
			}

			resp, err := memberClient.MemberServiceGetMember(cmd.Context(), space, args[0])
			if err != nil {
				return fmt.Errorf("getting member: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			sections := memberDescribeSections()
			return printer.PrintDescribe(cmd.OutOrStdout(), data, sections)
		},
	}
}
