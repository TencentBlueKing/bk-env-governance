// Package tasks provides CLI commands for tasks.
package tasks

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	taskapi "github.com/Tencent/bk-env-governance/internal/apiclient/task"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "tasks [id]",
		Aliases: []string{"task"},
		Short:   "List or get tasks",
		Long: `List all tasks or get a specific one by ID.

When called without arguments, lists tasks in the selected space.
When called with an ID argument, shows the specified task.`,
		Example: `# List tasks in a space
bkenv get tasks --space <space-id>

# Filter by status
bkenv get tasks --status running

# Filter by type
bkenv get tasks --type deploy

# Get a specific task
bkenv get tasks task-abc123

# List in wide format
bkenv get tasks -o wide
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			outputFormat, _ := cmd.Flags().GetString("output")
			p := cmdutil.PrinterFromCmd(cmd)

			columns := taskTableColumns()
			if outputFormat == printer.FormatWide {
				columns = append(columns, taskWideColumns()...)
			}

			if len(args) > 0 {
				return getTasksSingle(cmd.Context(), apiClient, p, columns, args[0])
			}

			spaceID, err := cmdutil.RequireSpace(cmd, cfg, "tasks")
			if err != nil {
				return err
			}
			return getTasksList(cmd, apiClient, p, columns, spaceID)
		},
	}
	cmd.Flags().String("status", "", "Filter by task status")
	cmd.Flags().String("type", "", "Filter by task type")

	cmdutil.AddPaginationFlags(cmd)

	return cmd
}

func getTasksSingle(
	ctx context.Context,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	id string,
) error {
	tc, err := apiClient.TaskClient()
	if err != nil {
		return fmt.Errorf("task client: %w", err)
	}
	resp, err := tc.TaskServiceGetTask(ctx, id, nil)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}
	return p.PrintSingle(unwrapTaskResource(data), columns)
}

func getTasksList(cmd *cobra.Command, apiClient *apiclient.Client, p printer.Printer,
	columns []printer.Column, spaceID string) error {
	tc, err := apiClient.TaskClient()
	if err != nil {
		return fmt.Errorf("task client: %w", err)
	}
	params := &taskapi.TaskServiceListTasksParams{}
	params.SpaceId = &spaceID
	params.Status = cmdutil.OptionalStringFlag(cmd, "status")
	params.Type = cmdutil.OptionalStringFlag(cmd, "type")
	pg := cmdutil.GetPagination(cmd)
	params.Page = pg.Page
	params.PageSize = pg.PageSize
	resp, err := tc.TaskServiceListTasks(cmd.Context(), params)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}
	backfillTaskList(data, "tasks")
	return p.PrintList(data, "tasks", columns)
}
