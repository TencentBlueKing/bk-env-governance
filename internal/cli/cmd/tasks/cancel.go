// Package tasks provides CLI commands for tasks.
package tasks

import (
	"bytes"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newCancelCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cancel <id>",
		Short: "Cancel a running task",
		Example: `bkenv task cancel task-abc123
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			tc, err := apiClient.TaskClient()
			if err != nil {
				return fmt.Errorf("task client: %w", err)
			}
			resp, err := tc.TaskServiceCancelTaskWithBody(
				cmd.Context(),
				args[0],
				"application/json",
				bytes.NewReader([]byte("{}")),
			)
			if err != nil {
				return fmt.Errorf("request: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}
			return cmdutil.PrintResult(cmd, data, "task", args[0], "cancel")
		},
	}

	return cmd
}
