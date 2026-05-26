// Package spaces provides CLI commands for spaces.
package spaces

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newDescribeCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "space <id>",
		Aliases: []string{"spaces", "sp"},
		Short:   "Show detailed information about a space",
		Example: `# Show detailed info about a space
bkenv describe space space-abc123
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			spaceClient, err := apiClient.SpaceClient()
			if err != nil {
				return fmt.Errorf("creating typed space client: %w", err)
			}

			resp, err := spaceClient.SpaceServiceGetSpace(cmd.Context(), args[0], nil)
			if err != nil {
				return fmt.Errorf("describing space: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			sections := spaceDescribeSections()
			return printer.PrintDescribe(cmd.OutOrStdout(), unwrapSpaceResource(data), sections)
		},
	}
}
