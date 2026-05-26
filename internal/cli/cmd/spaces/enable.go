// Package spaces provides CLI commands for spaces.
package spaces

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newEnableCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "enable <id>",
		Short: "Enable a space",
		Example: `bkenv space enable space-abc123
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

			resp, err := spaceClient.SpaceServiceEnableSpace(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("enabling space: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			return cmdutil.PrintResult(cmd, data, "space", args[0], "enable")
		},
	}

	return cmd
}
