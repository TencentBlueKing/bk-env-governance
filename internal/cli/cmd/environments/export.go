// Package environments provides CLI commands for environments and templates.
package environments

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newExportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "export <id>",
		Short: "Export an environment as YAML",
		Example: `# Export YAML to stdout
bkenv env export env-abc123 --space space-abc123

# Export YAML to file
bkenv env export env-abc123 --space space-abc123 -f env.yaml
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

			resp, err := ec.EnvironmentServiceExportEnvironment(cmd.Context(), space, args[0])
			if err != nil {
				return fmt.Errorf("exporting environment: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			yamlContent := extractStringFromData(data, "yamlContent")
			if yamlContent == "" {
				return fmt.Errorf("empty yamlContent in export response")
			}

			outPath, _ := cmd.Flags().GetString("file")
			if outPath == "" {
				if !strings.HasSuffix(yamlContent, "\n") {
					yamlContent += "\n"
				}
				_, err = fmt.Fprint(cmd.OutOrStdout(), yamlContent)
				if err != nil {
					return fmt.Errorf("writing exported yaml: %w", err)
				}
				return nil
			}

			if err := os.WriteFile(outPath, []byte(yamlContent), 0o644); err != nil {
				return fmt.Errorf("writing exported yaml file: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "environment %q exported to %s\n", args[0], outPath)
			return nil
		},
	}

	cmd.Flags().StringP("file", "f", "", "path to output YAML file")
	return cmd
}

func extractStringFromData(data map[string]interface{}, key string) string {
	if data == nil {
		return ""
	}
	v, ok := data[key]
	if !ok {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}
