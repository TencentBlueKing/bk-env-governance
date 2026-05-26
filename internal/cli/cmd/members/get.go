// Package members provides CLI commands for space members.
package members

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	memberapi "github.com/Tencent/bk-env-governance/internal/apiclient/member"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "members [user-id]",
		Aliases: []string{"member"},
		Short:   "List or get members",
		Long: `List all members or get a specific one by user ID.

When called without arguments, lists all members.
When called with a user ID argument, shows the specified member.`,
		Example: `# List all members in a space
bkenv get members --space space-abc123

# Filter by role
bkenv get members --space space-abc123 --role admin

# Filter by status
bkenv get members --space space-abc123 --status active

# Get a single member by user ID
bkenv get members user-abc123 --space space-abc123
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "members")
			if err != nil {
				return err
			}

			outputFormat, _ := cmd.Flags().GetString("output")
			p := cmdutil.PrinterFromCmd(cmd)

			columns := memberTableColumns()
			if outputFormat == printer.FormatWide {
				columns = append(columns, memberWideColumns()...)
			}

			if len(args) > 0 {
				return getMembersSingle(cmd.Context(), apiClient, p, columns, space, args[0])
			}
			return getMembersList(cmd, apiClient, p, columns, space)
		},
	}
	cmd.Flags().String("role", "", "Filter by role")
	cmd.Flags().String("status", "", "Filter by status")

	cmdutil.AddPaginationFlags(cmd)

	return cmd
}

func getMembersSingle(
	ctx context.Context,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	space string,
	userID string,
) error {
	memberClient, err := apiClient.MemberClient()
	if err != nil {
		return fmt.Errorf("creating typed member client: %w", err)
	}

	resp, err := memberClient.MemberServiceGetMember(ctx, space, userID)
	if err != nil {
		return fmt.Errorf("getting member: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	return p.PrintSingle(data, columns)
}

func getMembersList(
	cmd *cobra.Command,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	space string,
) error {
	memberClient, err := apiClient.MemberClient()
	if err != nil {
		return fmt.Errorf("creating typed member client: %w", err)
	}

	params := &memberapi.MemberServiceListMembersParams{}
	if v, _ := cmd.Flags().GetString("role"); v != "" {
		params.Role = &v
	}
	if v, _ := cmd.Flags().GetString("status"); v != "" {
		params.Status = &v
	}
	pg := cmdutil.GetPagination(cmd)
	params.Page = pg.Page
	params.PageSize = pg.PageSize

	resp, err := memberClient.MemberServiceListMembers(cmd.Context(), space, params)
	if err != nil {
		return fmt.Errorf("listing members: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	return p.PrintList(data, "members", columns)
}
