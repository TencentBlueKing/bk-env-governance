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

func newCreateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "env",
		Aliases: []string{"environments", "envs"},
		Short:   "Create a new env",
		Long: `Create a new env from flags or a YAML file.

You can specify fields using individual flags, or provide a YAML file with -f.
When using -f, field flags are not allowed (except global flags like --space).`,
		Example: `# Create via flags
bkenv create env --space space-abc123 --name dev --display-name "Development"

# Create via YAML file
bkenv create env --space space-abc123 -f env.yaml

# Create via stdin
cat <<EOF | bkenv create env --space space-abc123 -f -
name: dev
displayName: Development
description: Development environment
EOF
`,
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
				return collectEnvironmentsCreateFlags(cmd)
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

			resp, err := ec.EnvironmentServiceCreateEnvironmentWithBody(
				cmd.Context(),
				space,
				"application/json",
				bytes.NewReader(jsonBody),
			)
			if err != nil {
				return fmt.Errorf("creating environment: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			return cmdutil.PrintResult(cmd, data, "env", "", "created")
		},
	}

	cmd.Flags().StringP("file", "f", "", "path to YAML file (- for stdin)")
	cmd.Flags().String("name", "", "Environment name")
	cmd.Flags().String("display-name", "", "Display name")
	cmd.Flags().String("description", "", "Environment description")
	cmd.Flags().Int32(
		"number-count",
		0,
		"Request N contiguous positive environment numbers (space numbering must be enabled)",
	)

	return cmd
}

func collectEnvironmentsCreateFlags(cmd *cobra.Command) (map[string]interface{}, error) {
	body := make(map[string]interface{})
	if v, _ := cmd.Flags().GetString("name"); v != "" {
		body["name"] = v
	} else {
		return nil, fmt.Errorf("--name is required")
	}
	if v, _ := cmd.Flags().GetString("display-name"); v != "" {
		body["displayName"] = v
	} else {
		return nil, fmt.Errorf("--display-name is required")
	}
	if v, _ := cmd.Flags().GetString("description"); v != "" {
		body["description"] = v
	}
	if cmd.Flags().Changed("number-count") {
		count, _ := cmd.Flags().GetInt32("number-count")
		if count <= 0 {
			return nil, fmt.Errorf("--number-count must be a positive integer")
		}
		body["numbering"] = map[string]interface{}{"count": count}
	}
	return body, nil
}
