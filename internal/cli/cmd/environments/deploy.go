// Package environments provides CLI commands for environments and templates.
package environments

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newDeployCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deploy <id>",
		Short: "Deploy an environment",
		Example: `bkenv env deploy env-abc123 --space space-abc123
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

			ec, err := apiClient.EnvironmentClient()
			if err != nil {
				return fmt.Errorf("creating typed environment client: %w", err)
			}

			jsonBody, err := json.Marshal(struct{}{})
			if err != nil {
				return fmt.Errorf("marshaling request body: %w", err)
			}

			resp, err := ec.EnvironmentServiceDeployEnvironmentWithBody(
				cmd.Context(),
				space,
				args[0],
				"application/json",
				bytes.NewReader(jsonBody),
			)
			if err != nil {
				return fmt.Errorf("deploying environment: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			if err := cmdutil.PrintTaskResult(cmd, data, "env", args[0], "deploy"); err != nil {
				return err
			}

			outputFormat, _ := cmd.Flags().GetString("output")
			if outputFormat == "" || outputFormat == "table" {
				if taskID, ok := data["taskId"].(string); ok && taskID != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "Track progress: bkenv describe task %s\n", taskID)
				}
			}
			return nil
		},
	}

	return cmd
}
