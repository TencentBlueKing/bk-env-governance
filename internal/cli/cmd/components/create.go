// Package components provides CLI commands for component instances and templates.
package components

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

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

# Create a space-scoped component (--space-scoped is mutually exclusive with --env)
bkenv create component --space space-abc123 --space-scoped -f rainbow-app.yaml

# Create via stdin
cat <<EOF | bkenv create component --space space-abc123 -f -
templateId: tpl-123
name: my-redis
displayName: My Redis
environmentId: env-123
description: Redis cache instance
hooks:
  - name: notify-after-create
    hookEvent: afterCreate
    templateRef: http-hook
    inputConfig:
      url: https://example.com/callback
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

			spaceScoped, _ := cmd.Flags().GetBool("space-scoped")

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

			if spaceScoped && envID != "" {
				return fmt.Errorf("--space-scoped cannot be used together with --env or environmentId in file")
			}
			if !spaceScoped && envID == "" {
				return fmt.Errorf("environment id is required (--env or environmentId in file)")
			}

			// Basic required fields only — no Hook schema/template validation in CLI.
			if templateID, _ := body["templateId"].(string); strings.TrimSpace(templateID) == "" {
				return fmt.Errorf("templateId is required")
			}
			if name, _ := body["name"].(string); strings.TrimSpace(name) == "" {
				return fmt.Errorf("name is required")
			}
			if err := normalizeHooksPayload(body); err != nil {
				return err
			}

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}

			jsonBody, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("marshaling request body: %w", err)
			}

			var resp *http.Response
			if spaceScoped {
				resp, err = cc.ComponentServiceCreateSpaceScopedComponentWithBody(
					cmd.Context(),
					space,
					"application/json",
					bytes.NewReader(jsonBody),
				)
			} else {
				resp, err = cc.ComponentServiceCreateInstanceWithBody(
					cmd.Context(),
					space,
					envID,
					"application/json",
					bytes.NewReader(jsonBody),
				)
			}
			if err != nil {
				return fmt.Errorf("creating component: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			return printCreateResult(cmd, data, space, envID, spaceScoped)
		},
	}

	cmd.Flags().StringP("file", "f", "", "path to YAML file (- for stdin)")
	cmd.Flags().String("template-id", "", "Component template ID")
	cmd.Flags().String("name", "", "Component instance name")
	cmd.Flags().String("env", "", "Environment ID")
	cmd.Flags().Bool("space-scoped", false, "Create a space-scoped component (mutually exclusive with --env)")
	cmd.Flags().String("display-name", "", "Display name")
	cmd.Flags().String("description", "", "Component description")

	return cmd
}

// printCreateResult prints the create response. For JSON/YAML output it
// preserves the full response unchanged; for table output it additionally
// echoes the new componentId and a next-step deploy hint.
func printCreateResult(cmd *cobra.Command, data map[string]interface{}, space, envID string, spaceScoped bool) error {
	outputFormat, _ := cmd.Flags().GetString("output")
	if outputFormat != "" && outputFormat != "table" {
		return cmdutil.PrintResult(cmd, data, "component", "", "created")
	}

	instance, _ := data["instance"].(map[string]interface{})
	name, _ := instance["name"].(string)
	componentID, _ := instance["componentId"].(string)

	out := cmd.OutOrStdout()
	subject := "component"
	if name != "" {
		subject = fmt.Sprintf("component %q", name)
	}
	if componentID == "" {
		fmt.Fprintf(out, "%s created.\n", subject)
		return nil
	}

	fmt.Fprintf(out, "%s created, component ID: %s\n", subject, componentID)
	if spaceScoped {
		fmt.Fprintf(out, "Next: bkenv component deploy %s --space %s --wait\n", componentID, space)
	} else {
		fmt.Fprintf(out, "Next: bkenv env deploy %s --space %s\n", envID, space)
	}
	return nil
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
