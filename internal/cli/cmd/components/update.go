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

func newUpdateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "component [id]",
		Aliases: []string{"components", "comp", "comps"},
		Short:   "Update a component",
		Long: `Update an existing component from flags or a YAML file.

The component ID can be provided as a positional argument or via the
"componentId" field in the YAML file. When using -f, field flags are
not allowed (except global flags like --space).
After update, run "bkenv env deploy <env-id>" to apply changes.`,
		Example: `# Update with component ID as argument
bkenv update component cmp-abc123 --space space-abc123 -f component-update.yaml

# Update with component ID in YAML (no positional arg needed)
bkenv update component --space space-abc123 -f component-update.yaml
# where component-update.yaml contains:
#   componentId: cmp-abc123
#   inputConfig:
#     image: "nginx:1.25"

# Update via stdin
cat <<EOF | bkenv update component cmp-abc123 --space space-abc123 -f -
inputConfig:
	image: "nginx:1.25"
	replicas: 3
EOF
`,
		Args: cobra.RangeArgs(0, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			_, err = cmdutil.RequireSpace(cmd, cfg, "components")
			if err != nil {
				return err
			}

			body, err := resource.ReadFileOrFlags(cmd, func() (map[string]interface{}, error) {
				return collectComponentUpdateFlags(cmd)
			})
			if err != nil {
				return err
			}

			compID := resolveComponentID(args, body)
			if compID == "" {
				return fmt.Errorf("component id is required (as argument or componentId in file)")
			}
			body = filterUpdateFields(body)

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}

			jsonBody, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("marshaling request body: %w", err)
			}

			resp, err := cc.ComponentServiceUpdateInstanceWithBody(
				cmd.Context(),
				compID,
				"application/json",
				bytes.NewReader(jsonBody),
			)
			if err != nil {
				return fmt.Errorf("updating component: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			return cmdutil.PrintResult(cmd, data, "component", compID, "updated")
		},
	}

	cmd.Flags().StringP("file", "f", "", "path to YAML file (- for stdin)")
	cmd.Flags().String("display-name", "", "Display name")
	cmd.Flags().String("description", "", "Component description")

	return cmd
}

// updateAllowedFields are the only fields accepted by the UpdateInstance API.
var updateAllowedFields = map[string]bool{
	"inputConfig":              true,
	"displayName":              true,
	"description":              true,
	"dependencies":             true,
	"componentRef":             true,
	"autoGenerateComponentRef": true,
}

// filterUpdateFields strips fields that are not part of UpdateInstanceRequest,
// so that a create-style YAML can be reused for update without API errors.
func filterUpdateFields(body map[string]interface{}) map[string]interface{} {
	filtered := make(map[string]interface{}, len(body))
	for k, v := range body {
		if updateAllowedFields[k] {
			filtered[k] = v
		}
	}
	return filtered
}

// resolveComponentID extracts the component ID from the positional arg or YAML body.
// Positional arg takes precedence.
func resolveComponentID(args []string, body map[string]interface{}) string {
	if len(args) > 0 && args[0] != "" {
		return args[0]
	}
	if id, ok := body["componentId"].(string); ok && id != "" {
		return id
	}
	return ""
}

func collectComponentUpdateFlags(cmd *cobra.Command) (map[string]interface{}, error) {
	body := make(map[string]interface{})
	hasField := false
	if v, _ := cmd.Flags().GetString("display-name"); v != "" {
		body["displayName"] = v
		hasField = true
	}
	if v, _ := cmd.Flags().GetString("description"); v != "" {
		body["description"] = v
		hasField = true
	}
	if !hasField {
		return nil, fmt.Errorf("at least one field flag is required for update")
	}
	return body, nil
}
