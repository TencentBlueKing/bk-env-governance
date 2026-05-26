// Package environments provides CLI commands for environments and templates.
package environments

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/resource"
)

func newUpdateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "env <id>",
		Aliases: []string{"environments", "envs"},
		Short:   "Update a env",
		Long: `Update an existing env from flags or a YAML file.

You can specify fields using individual flags, or provide a YAML file with -f.
At least one field must be specified for update.`,
		Example: `# Update via YAML file
bkenv update env env-abc123 --space space-abc123 -f env-update.yaml

# YAML file format:
#   displayName: Updated Name
#   description: Updated description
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

			body, err := resource.ReadFileOrFlags(cmd, func() (map[string]interface{}, error) {
				return collectEnvironmentsUpdateFlags(cmd)
			})
			if err != nil {
				return err
			}

			ec, err := apiClient.EnvironmentClient()
			if err != nil {
				return fmt.Errorf("creating typed environment client: %w", err)
			}

			jsonBody, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("marshaling request body: %w", err)
			}

			resp, err := ec.EnvironmentServiceUpdateEnvironmentWithBody(
				cmd.Context(),
				space,
				args[0],
				"application/json",
				bytes.NewReader(jsonBody),
			)
			if err != nil {
				return fmt.Errorf("updating environment: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			return cmdutil.PrintResult(cmd, data, "env", args[0], "updated")
		},
	}

	cmd.Flags().StringP("file", "f", "", "path to YAML file (- for stdin)")

	return cmd
}

func collectEnvironmentsUpdateFlags(cmd *cobra.Command) (map[string]interface{}, error) {
	body := make(map[string]interface{})
	hasField := false
	if !hasField {
		return nil, fmt.Errorf("at least one field flag is required for update")
	}
	return body, nil
}
