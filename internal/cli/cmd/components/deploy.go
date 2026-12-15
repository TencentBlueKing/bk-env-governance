// Package components provides CLI commands for component instances and templates.
package components

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	compapi "github.com/Tencent/bk-env-governance/internal/apiclient/component"
	taskapi "github.com/Tencent/bk-env-governance/internal/apiclient/task"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

const deployTimeout = 5 * time.Minute

// deployPollInterval is a var (not const) so tests can shrink it to avoid
// slow, real-time polling loops.
var deployPollInterval = 3 * time.Second

func newDeployCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deploy <id>",
		Short: "Deploy a space-scoped component",
		Long: `Deploy a space-scoped component (e.g. rainbow_app).

Space-scoped components are not attached to any environment and are not
orchestrated by "bkenv env deploy"; this command is their only deploy entry
point. For environment-scoped components, use "bkenv env deploy <environment-id>"
instead.`,
		Example: `# Submit a deploy and return immediately
bkenv component deploy comp-abc123 --space space-abc123

# Wait for the component to become ready and print its Output Values
bkenv component deploy comp-abc123 --space space-abc123 --wait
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

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}

			resp, err := cc.ComponentServiceDeploySpaceScopedComponentWithBody(
				cmd.Context(),
				space,
				args[0],
				"application/json",
				strings.NewReader("{}"),
			)
			if err != nil {
				return fmt.Errorf("deploying component: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			if err := cmdutil.PrintTaskResult(cmd, data, "component", args[0], "deploy"); err != nil {
				return err
			}

			taskID, _ := data["taskId"].(string)
			outputFormat, _ := cmd.Flags().GetString("output")
			if outputFormat == "" || outputFormat == "table" {
				if taskID != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "Track progress: bkenv describe task %s\n", taskID)
				}
			}

			wait, _ := cmd.Flags().GetBool("wait")
			if !wait {
				return nil
			}
			if taskID == "" {
				return fmt.Errorf(
					"deploy response carried no task ID to wait on; "+
						"use `bkenv describe component %s` to check status",
					args[0],
				)
			}

			tc, err := apiClient.TaskClient()
			if err != nil {
				return fmt.Errorf("creating typed task client: %w", err)
			}

			timeout, _ := cmd.Flags().GetDuration("timeout")
			return waitForDeployTask(cmd, cc, tc, args[0], taskID, timeout)
		},
	}

	cmd.Flags().Bool("wait", false, "Wait for the component to become ready before returning")
	cmd.Flags().Duration("timeout", deployTimeout, "Maximum time to wait with --wait")

	return cmd
}

// waitForDeployTask polls the deploy task at a fixed interval until it reaches a
// terminal state, then prints the component on success.
//
// The task — not the component's own status — is the authoritative progress
// signal: the deploy endpoint only creates and starts the task, and the status
// on the component is rewritten later by the task worker. Polling the component
// instead would report an immediate success when re-deploying a component that
// is still "running" from its previous deploy.
func waitForDeployTask(
	cmd *cobra.Command,
	cc *compapi.Client,
	tc *taskapi.Client,
	componentID, taskID string,
	timeout time.Duration,
) error {
	status, task, err := pollTaskUntilTerminal(cmd, tc, taskID, timeout)
	if errors.Is(err, errTaskWaitTimeout) {
		return fmt.Errorf(
			"timed out waiting for component %s to become ready "+
				"(deployment may still be running in the background); "+
				"use `bkenv describe component %s` to check status",
			componentID, componentID,
		)
	}
	if err != nil {
		return fmt.Errorf("getting deploy task: %w", err)
	}
	switch status {
	case taskStatusSuccess:
		return printComponentDetail(cmd, cc, componentID)
	case taskStatusFailed:
		return fmt.Errorf("component %s deployment failed%s", componentID, taskFailureReason(task))
	default:
		return fmt.Errorf("component %s deployment was canceled", componentID)
	}
}

const (
	taskStatusSuccess = "success"
	taskStatusFailed  = "failed"
)

// errTaskWaitTimeout 表示等待任务终态超时，调用方据此输出各自的提示。
var errTaskWaitTimeout = errors.New("timed out waiting for task")

// pollTaskUntilTerminal 按固定间隔轮询任务，直到 success / failed / canceled 终态或超时，返回终态与任务详情。
func pollTaskUntilTerminal(
	cmd *cobra.Command, tc *taskapi.Client, taskID string, timeout time.Duration,
) (string, map[string]interface{}, error) {
	ctx := cmd.Context()
	deadline := time.Now().Add(timeout)

	for {
		resp, err := tc.TaskServiceGetTask(ctx, taskID, &taskapi.TaskServiceGetTaskParams{})
		if err != nil {
			return "", nil, err
		}
		data, err := apiclient.ParseResponseRaw(resp)
		if err != nil {
			return "", nil, err
		}
		task, _ := data["task"].(map[string]interface{})
		status, _ := task["status"].(string)

		switch status {
		case taskStatusSuccess, taskStatusFailed, "cancelled", "canceled":
			return status, task, nil
		}

		if time.Now().After(deadline) {
			return "", nil, errTaskWaitTimeout
		}

		select {
		case <-ctx.Done():
			return "", nil, ctx.Err()
		case <-time.After(deployPollInterval):
		}
	}
}

// taskFailureReason renders the task error message as an error suffix, or an
// empty string when the task carries no message.
func taskFailureReason(task map[string]interface{}) string {
	taskErr, _ := task["error"].(map[string]interface{})
	message, _ := taskErr["message"].(string)
	if message == "" {
		return ""
	}
	return ": " + message
}

// printComponentDetail prints the component details and its Output Values, where
// deploy results such as rainbow_app's app_id become visible.
func printComponentDetail(cmd *cobra.Command, cc *compapi.Client, componentID string) error {
	resp, err := cc.ComponentServiceGetInstance(cmd.Context(), componentID)
	if err != nil {
		return fmt.Errorf("getting component: %w", err)
	}
	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}
	comp, _ := unwrapComponentResource(data).(map[string]interface{})

	w := cmd.OutOrStdout()
	if err := printer.PrintDescribe(w, comp, componentDescribeSections()); err != nil {
		return err
	}
	return printer.PrintDescribeMap(w, "Output Values", comp, "outputValues")
}
