// Package components provides CLI commands for component instances and templates.
package components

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
		Use:     "component",
		Aliases: []string{"components", "comp", "comps"},
		Short:   "Create a new component",
		Long: `Create a new component from flags or a YAML file.

You can specify fields using individual flags, or provide a YAML file with -f.
When using -f, field flags are not allowed (except global flags like --space).`,
		Example: `# Create via flags
bkenv create component --space space-abc123 --template-id tpl-123 --name my-redis -e env-123

# Create via YAML file
bkenv create component --space space-abc123 -f component.yaml

# Create via stdin
cat <<EOF | bkenv create component --space space-abc123 -f -
templateId: tpl-123
name: my-redis
displayName: My Redis
environmentId: env-123
description: Redis cache instance
EOF
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "components")
			if err != nil {
				return err
			}

			body, err := resource.ReadFileOrFlags(cmd, func() (map[string]interface{}, error) {
				return collectCreateFlags(cmd)
			})
			if err != nil {
				return err
			}

			if v, _ := cmd.Flags().GetString("env"); v != "" {
				body["environmentId"] = v
			}
			envID, _ := body["environmentId"].(string)
			if envID == "" {
				return fmt.Errorf("environment id is required (--env or environmentId in file)")
			}

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}

			jsonBody, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("marshaling request body: %w", err)
			}

			resp, err := cc.ComponentServiceCreateInstanceWithBody(
				cmd.Context(),
				space,
				envID,
				"application/json",
				bytes.NewReader(jsonBody),
			)
			if err != nil {
				return fmt.Errorf("creating component: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			return cmdutil.PrintResult(cmd, data, "component", "", "created")
		},
	}

	cmd.Flags().StringP("file", "f", "", "path to YAML file (- for stdin)")
	cmd.Flags().String("template-id", "", "Component template ID")
	cmd.Flags().String("name", "", "Component instance name")
	cmd.Flags().String("env", "", "Environment ID")
	cmd.Flags().String("display-name", "", "Display name")
	cmd.Flags().String("description", "", "Component description")

	return cmd
}

func collectCreateFlags(cmd *cobra.Command) (map[string]interface{}, error) {
	body := make(map[string]interface{})
	if v, _ := cmd.Flags().GetString("template-id"); v != "" {
		body["templateId"] = v
	} else {
		return nil, fmt.Errorf("--template-id is required")
	}
	if v, _ := cmd.Flags().GetString("name"); v != "" {
		body["name"] = v
	} else {
		return nil, fmt.Errorf("--name is required")
	}
	if v, _ := cmd.Flags().GetString("env"); v != "" {
		body["environmentId"] = v
	}
	if v, _ := cmd.Flags().GetString("display-name"); v != "" {
		body["displayName"] = v
	}
	if v, _ := cmd.Flags().GetString("description"); v != "" {
		body["description"] = v
	}
	return body, nil
}
