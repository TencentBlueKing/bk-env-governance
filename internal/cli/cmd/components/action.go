package components

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	compapi "github.com/Tencent/bk-env-governance/internal/apiclient/component"
	taskapi "github.com/Tencent/bk-env-governance/internal/apiclient/task"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

// stdinIsTerminal 判断输入是否为交互终端；为变量以便测试替换。
var stdinIsTerminal = func(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func newActionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "action <id> <name>",
		Short: "Execute a custom action declared by the component template",
		Long: `Execute a custom action declared by the component template, e.g.:
  - Tcaplus: "truncate" (clear all table data) or "rebuild" (drop/recreate tables)
  - BinaryApp: "run_script" (execute a script from a space ConfigSet via JOB/E2B)

The action runs as a single-step task against the published configuration. It only
updates the component's Output Values; the component declaration, draft and status
are left unchanged. Actions may be destructive and require confirmation: answer the
prompt interactively, or pass --yes in scripts and non-interactive terminals.

Use "bkenv describe task <task-id>" to inspect the result afterwards.`,
		Example: `# Truncate all tables of a Tcaplus component (asks for confirmation)
bkenv component action comp-abc123 truncate --space space-abc123

# Rebuild tables without prompting and wait until the task finishes
bkenv component action comp-abc123 rebuild --space space-abc123 --yes --wait

# Run a ConfigSet script on a binary-app component with positional args
bkenv component action comp-app123 run_script --space space-abc123 \
  --params '{"configset":"game-ops","file":"reload.sh","args":["--zone","1001"]}' --yes --wait

# Read action parameters from a YAML or JSON file
bkenv component action comp-app123 run_script --space space-abc123 \
  --params-file ./run-script.yaml --yes --wait
`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			componentID, actionName := args[0], args[1]
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}
			space, err := cmdutil.RequireSpace(cmd, cfg, "components")
			if err != nil {
				return err
			}
			inputParams, err := readActionParams(cmd)
			if err != nil {
				return err
			}
			if err := confirmAction(cmd, componentID, actionName); err != nil {
				return err
			}

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}
			body := compapi.ComponentServiceExecuteActionJSONRequestBody{
				SpaceId:     &space,
				InputParams: inputParams,
			}
			resp, err := cc.ComponentServiceExecuteAction(cmd.Context(), componentID, actionName, body)
			if err != nil {
				return fmt.Errorf("executing component action: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}
			if err := cmdutil.PrintTaskResult(cmd, data, "component", componentID, "action "+actionName); err != nil {
				return err
			}

			taskID, _ := data["taskId"].(string)
			outputFormat, _ := cmd.Flags().GetString("output")
			if (outputFormat == "" || outputFormat == printer.FormatTable) && taskID != "" {
				fmt.Fprintf(cmd.OutOrStdout(), "Track progress: bkenv describe task %s\n", taskID)
			}

			if wait, _ := cmd.Flags().GetBool("wait"); !wait {
				return nil
			}
			if taskID == "" {
				return fmt.Errorf("action response carried no task ID to wait on")
			}
			tc, err := apiClient.TaskClient()
			if err != nil {
				return fmt.Errorf("creating typed task client: %w", err)
			}
			timeout, _ := cmd.Flags().GetDuration("timeout")
			return waitForActionTask(cmd, tc, componentID, actionName, taskID, timeout)
		},
	}

	cmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")
	cmd.Flags().Bool("wait", false, "Wait for the action task to finish before returning")
	cmd.Flags().Duration("timeout", actionTimeout, "Maximum time to wait with --wait")
	cmd.Flags().String("params", "", "JSON object of input parameters for the action")
	cmd.Flags().String("params-file", "", "Path to a JSON or YAML file containing input parameters")
	return cmd
}

func readActionParams(cmd *cobra.Command) (*map[string]interface{}, error) {
	rawJSON, _ := cmd.Flags().GetString("params")
	paramsFile, _ := cmd.Flags().GetString("params-file")
	rawJSON = strings.TrimSpace(rawJSON)
	paramsFile = strings.TrimSpace(paramsFile)

	if rawJSON != "" && paramsFile != "" {
		return nil, fmt.Errorf("--params and --params-file cannot be used together")
	}
	if rawJSON == "" && paramsFile == "" {
		return nil, nil
	}

	var parsed map[string]interface{}
	if rawJSON != "" {
		if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
			return nil, fmt.Errorf("parsing --params JSON: %w", err)
		}
		if parsed == nil {
			return nil, fmt.Errorf("--params must be a JSON object")
		}
		return &parsed, nil
	}

	content, err := os.ReadFile(paramsFile)
	if err != nil {
		return nil, fmt.Errorf("reading --params-file %s: %w", paramsFile, err)
	}
	if len(strings.TrimSpace(string(content))) == 0 {
		return nil, fmt.Errorf("--params-file %s is empty", paramsFile)
	}
	if err := yaml.Unmarshal(content, &parsed); err != nil {
		return nil, fmt.Errorf("parsing --params-file %s: %w", paramsFile, err)
	}
	if parsed == nil {
		return nil, fmt.Errorf("--params-file %s must contain an object", paramsFile)
	}
	return &parsed, nil
}

// actionTimeout 覆盖 Tcaplus 重建（1800s）与 binary-app 最长脚本（3600s + 60s）。
const actionTimeout = 65 * time.Minute

// confirmAction 在未传 --yes 时交互确认；非交互终端无法确认，直接报错以免脚本误触发破坏性动作。
func confirmAction(cmd *cobra.Command, componentID, actionName string) error {
	if yes, _ := cmd.Flags().GetBool("yes"); yes {
		return nil
	}
	if !stdinIsTerminal(cmd.InOrStdin()) {
		return fmt.Errorf("action %q on component %q requires confirmation; pass --yes in non-interactive mode",
			actionName, componentID)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Execute action %q on component %q? This may be destructive. [y/N]: ",
		actionName, componentID)
	var answer string
	if _, err := fmt.Fscan(cmd.InOrStdin(), &answer); err != nil || !cmdutil.IsYes(answer) {
		fmt.Fprintln(cmd.OutOrStdout(), "Aborted.")
		return errors.New("action aborted by user")
	}
	return nil
}

func waitForActionTask(
	cmd *cobra.Command, tc *taskapi.Client, componentID, actionName, taskID string, timeout time.Duration,
) error {
	status, task, err := pollTaskUntilTerminal(cmd, tc, taskID, timeout)
	if errors.Is(err, errTaskWaitTimeout) {
		return fmt.Errorf(
			"timed out waiting for action %s on component %s (task may still be running); "+
				"use `bkenv describe task %s` to check status", actionName, componentID, taskID)
	}
	if err != nil {
		return fmt.Errorf("getting action task: %w", err)
	}
	switch status {
	case taskStatusSuccess:
		if outputFormat, _ := cmd.Flags().GetString("output"); outputFormat == "" || outputFormat == printer.FormatTable {
			fmt.Fprintf(cmd.OutOrStdout(), "Action %s on component %s succeeded.\n", actionName, componentID)
		}
		return nil
	case taskStatusFailed:
		return fmt.Errorf("action %s on component %s failed%s", actionName, componentID, taskFailureReason(task))
	default:
		return fmt.Errorf("action %s on component %s was canceled", actionName, componentID)
	}
}
