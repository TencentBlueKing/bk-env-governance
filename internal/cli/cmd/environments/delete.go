// Package environments provides CLI commands for environments and templates.
package environments

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	envapi "github.com/Tencent/bk-env-governance/internal/apiclient/environment"
	taskapi "github.com/Tencent/bk-env-governance/internal/apiclient/task"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

// DestroyWaitTimeout is the default --wait timeout for environment destroy/teardown.
const DestroyWaitTimeout = 30 * time.Minute

// destroyPollInterval is overridable in tests.
var destroyPollInterval = 3 * time.Second

func newDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "env <id>",
		Aliases: []string{"environments", "envs"},
		Short:   "Delete a env",
		Example: `# Delete empty environment (legacy)
bkenv delete env env-abc123 --space space-abc123 -y

# Full teardown of environment and its components
bkenv delete env env-abc123 --space space-abc123 --force -y

# Preview teardown
bkenv delete env env-abc123 --space space-abc123 --force --dry-run
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "environments")
			if err != nil {
				return err
			}

			force, _ := cmd.Flags().GetBool("force")
			dryRun, _ := cmd.Flags().GetBool("dry-run")
			yes, _ := cmd.Flags().GetBool("yes")
			wait, _ := cmd.Flags().GetBool("wait")
			timeout, _ := cmd.Flags().GetDuration("timeout")
			if dryRun {
				wait = false
			}

			ec, err := apiClient.EnvironmentClient()
			if err != nil {
				return fmt.Errorf("creating typed environment client: %w", err)
			}

			if force || dryRun {
				return RunDestroyEnvironment(
					cmd, ec, apiClient, space, args[0], args[0], dryRun, yes, wait, timeout,
				)
			}

			if !cmdutil.ConfirmDelete(cmd, "env", args[0]) {
				return nil
			}

			resp, err := ec.EnvironmentServiceDeleteEnvironment(cmd.Context(), space, args[0], nil)
			if err != nil {
				return fmt.Errorf("deleting environment: %w", err)
			}
			if _, err := apiclient.ParseResponseRaw(resp); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "env %q deleted.\n", args[0])
			return nil
		},
	}

	cmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")
	cmd.Flags().Bool("force", false, "fully destroy environment and its components")
	cmd.Flags().Bool("wait", false, "wait until environment is deleted or task fails")
	cmd.Flags().Bool("dry-run", false, "preview teardown without making changes")
	cmd.Flags().Duration("timeout", DestroyWaitTimeout, "maximum time to wait with --wait")

	return cmd
}

// RunDestroyEnvironment executes DestroyEnvironment and renders CLI output.
func RunDestroyEnvironment(
	cmd *cobra.Command,
	ec *envapi.Client,
	apiClient *apiclient.Client,
	spaceID, envID, envName string,
	dryRun, yes, wait bool,
	timeout time.Duration,
) error {
	if !dryRun && !yes {
		count := 0
		if getResp, err := ec.EnvironmentServiceGetEnvironment(
			cmd.Context(), spaceID, envID, &envapi.EnvironmentServiceGetEnvironmentParams{},
		); err == nil {
			if data, parseErr := apiclient.ParseResponseRaw(getResp); parseErr == nil {
				if env, _ := data["environment"].(map[string]interface{}); env != nil {
					if n, ok := env["name"].(string); ok && n != "" {
						envName = n
					}
					if c, ok := env["componentCount"].(float64); ok {
						count = int(c)
					}
				}
			}
		}
		fmt.Fprintf(cmd.OutOrStdout(),
			"About to destroy environment %q (%s) in space %s (%d in-environment component(s)).\n",
			envName, envID, spaceID, count)
		if !cmdutil.ConfirmDelete(cmd, "environment", envName) {
			return nil
		}
	}

	body := envapi.DestroyEnvironmentRequest{}
	if dryRun {
		t := true
		body.DryRun = &t
	}
	resp, err := ec.EnvironmentServiceDestroyEnvironment(cmd.Context(), spaceID, envID, body)
	if err != nil {
		return fmt.Errorf("destroying environment: %w", err)
	}
	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	if name, _ := data["environmentName"].(string); name != "" {
		envName = name
	}
	if id, _ := data["environmentId"].(string); id != "" {
		envID = id
	}

	if dryRun {
		return printDestroyDryRun(cmd, envName, envID, data)
	}

	deleted, _ := data["deleted"].(bool)
	taskID, _ := data["taskId"].(string)
	if deleted || taskID == "" {
		fmt.Fprintf(cmd.OutOrStdout(), "environment %q deleted.\n", envName)
		return nil
	}

	fmt.Fprintf(cmd.OutOrStdout(), "environment %q teardown started.\n", envName)
	fmt.Fprintf(cmd.OutOrStdout(), "deleteTaskId: %s\n", taskID)
	fmt.Fprintf(cmd.OutOrStdout(), "Track progress: bkenv describe task %s\n", taskID)

	if !wait {
		return nil
	}

	tc, err := apiClient.TaskClient()
	if err != nil {
		return fmt.Errorf("creating typed task client: %w", err)
	}
	return waitForDestroy(cmd, ec, tc, spaceID, envID, envName, taskID, timeout)
}

func printDestroyDryRun(cmd *cobra.Command, envName, envID string, data map[string]interface{}) error {
	fmt.Fprintf(cmd.OutOrStdout(), "Dry-run destroy for environment %q (%s)\n", envName, envID)
	fmt.Fprintln(cmd.OutOrStdout(), "In-environment components:")
	names := extractStringSlice(data["componentNames"])
	if len(names) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "  (none)")
		return nil
	}
	for _, name := range names {
		fmt.Fprintf(cmd.OutOrStdout(), "  - %s\n", redact.RedactText(name))
	}
	return nil
}

func extractStringSlice(v interface{}) []string {
	switch typed := v.(type) {
	case []string:
		return typed
	case []interface{}:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			s := strings.TrimSpace(fmt.Sprint(item))
			if s != "" && s != "<nil>" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func waitForDestroy(
	cmd *cobra.Command,
	ec *envapi.Client,
	tc *taskapi.Client,
	spaceID, envID, envName, taskID string,
	timeout time.Duration,
) error {
	ctx := cmd.Context()
	if timeout <= 0 {
		timeout = DestroyWaitTimeout
	}
	deadline := time.Now().Add(timeout)

	for {
		gone, err := envGone(ctx, ec, spaceID, envID)
		if err != nil {
			if isRetryableEnvProbeError(err) {
				// Transient probe failures must not be treated as deleted.
			} else {
				return fmt.Errorf("checking environment %q after teardown: %w", envName, err)
			}
		} else if gone {
			fmt.Fprintf(cmd.OutOrStdout(), "environment %q deleted.\n", envName)
			return nil
		}

		resp, err := tc.TaskServiceGetTask(ctx, taskID, &taskapi.TaskServiceGetTaskParams{})
		if err != nil {
			return fmt.Errorf("getting destroy task: %w", err)
		}
		data, err := apiclient.ParseResponseRaw(resp)
		if err != nil {
			return err
		}
		task, _ := data["task"].(map[string]interface{})
		status, _ := task["status"].(string)
		switch status {
		case "failed":
			return fmt.Errorf("environment %q teardown failed (deleteTaskId: %s)%s",
				envName, taskID, taskFailureSuffix(task))
		case "cancelled", "canceled":
			return fmt.Errorf("environment %q teardown was canceled (deleteTaskId: %s)", envName, taskID)
		case "success":
			// Task success may precede env delete visibility; re-check env.
			gone, err := envGone(ctx, ec, spaceID, envID)
			if err != nil {
				if !isRetryableEnvProbeError(err) {
					return fmt.Errorf("checking environment %q after teardown: %w", envName, err)
				}
			} else if gone {
				fmt.Fprintf(cmd.OutOrStdout(), "environment %q deleted.\n", envName)
				return nil
			}
		}

		if time.Now().After(deadline) {
			return fmt.Errorf(
				"timed out waiting for environment %q teardown (deleteTaskId: %s); task was not canceled",
				envName, taskID,
			)
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(destroyPollInterval):
		}
	}
}

// envGone reports whether GetEnvironment indicates the environment no longer exists.
// Only an explicit NotFound counts as gone; transport errors and other API failures
// are returned to the caller so --wait does not mis-report success.
func envGone(ctx context.Context, ec *envapi.Client, spaceID, envID string) (bool, error) {
	resp, err := ec.EnvironmentServiceGetEnvironment(
		ctx, spaceID, envID, &envapi.EnvironmentServiceGetEnvironmentParams{},
	)
	if err != nil {
		return false, err
	}
	_, err = apiclient.ParseResponseRaw(resp)
	if err == nil {
		return false, nil
	}
	var apiErr *apiclient.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
		return true, nil
	}
	return false, err
}

func isRetryableEnvProbeError(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *apiclient.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout,
			http.StatusInternalServerError, http.StatusTooManyRequests:
			return true
		default:
			return false
		}
	}
	// Non-API errors (dial/timeout/etc.) are treated as transient while waiting.
	return true
}

func taskFailureSuffix(task map[string]interface{}) string {
	taskErr, _ := task["error"].(map[string]interface{})
	message, _ := taskErr["message"].(string)
	if message == "" {
		return ""
	}
	return ": " + redact.RedactText(message)
}
