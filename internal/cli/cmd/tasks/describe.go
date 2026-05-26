// Package tasks provides CLI commands for tasks.
package tasks

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	taskapi "github.com/Tencent/bk-env-governance/internal/apiclient/task"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newDescribeCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "task <id>",
		Aliases: []string{"tasks"},
		Short:   "Show detailed information about a task",
		Example: `# Show detailed info about a task
bkenv describe task task-abc123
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
			inc := true
			resp, err := tc.TaskServiceGetTask(cmd.Context(), args[0], &taskapi.TaskServiceGetTaskParams{IncludeSteps: &inc})
			if err != nil {
				return fmt.Errorf("request: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}
			task := unwrapTaskResource(data)
			sections := filterDescribeSections(taskDescribeSections(), task)
			w := cmd.OutOrStdout()
			if err := printer.PrintDescribe(w, task, sections); err != nil {
				return err
			}
			steps := extractSteps(data)
			fmt.Fprintf(w, "\nSteps:\n%s", formatStepsBlock(steps))
			return nil
		},
	}
}
