// Package plugins provides CLI commands for plugin management.
package plugins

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
		Use:     "plugin",
		Aliases: []string{"plugins"},
		Short:   "Create a new plugin",
		Long: `Create a new plugin from flags or a YAML file.

You can specify fields using individual flags, or provide a YAML file with -f.
When using -f, field flags are not allowed (except global flags like --space).`,
		Example: `# Create via flags
bkenv create plugin --name my-plugin

# Create via YAML file
bkenv create plugin -f plugin.yaml

# Create via stdin
cat <<EOF | bkenv create plugin -f -
name: my-plugin
EOF
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			body, err := resource.ReadFileOrFlags(cmd, func() (map[string]interface{}, error) {
				return collectCreateFlags(cmd)
			})
			if err != nil {
				return err
			}

			jsonBody, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("marshaling request body: %w", err)
			}

			pc, err := apiClient.PluginClient()
			if err != nil {
				return fmt.Errorf("plugin client: %w", err)
			}
			resp, err := pc.PluginManagerServiceRegisterPluginWithBody(
				cmd.Context(),
				"application/json",
				bytes.NewReader(jsonBody),
			)
			if err != nil {
				return fmt.Errorf("request: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}
			if data != nil {
				return cmdutil.SimplePrinter(cmd).PrintSingle(data, nil)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "plugin created successfully.\n")
			return nil
		},
	}

	cmd.Flags().StringP("file", "f", "", "path to YAML file (- for stdin)")
	cmd.Flags().String("name", "", "Plugin name")

	return cmd
}

func collectCreateFlags(cmd *cobra.Command) (map[string]interface{}, error) {
	body := make(map[string]interface{})
	if v, _ := cmd.Flags().GetString("name"); v != "" {
		body["name"] = v
	} else {
		return nil, fmt.Errorf("--name is required")
	}
	return body, nil
}
