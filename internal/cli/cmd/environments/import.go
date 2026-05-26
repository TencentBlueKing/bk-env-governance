// Package environments provides CLI commands for environments and templates.
package environments

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newImportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "import",
		Short: "Import an environment from YAML",
		Long: `Import a YAML manifest and create an environment in the target space.

Use -f to load YAML from file/stdin, or use --yaml-content for inline YAML.`,
		Example: `# Import from YAML file
bkenv env import --space space-abc123 -f env.yaml

# Import from stdin
cat env.yaml | bkenv env import --space space-abc123 -f -

# Import with inline YAML and override names
bkenv env import --space space-abc123 --yaml-content "kind: Environment" --name dev --display-name "Development"
`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "environments")
			if err != nil {
				return err
			}

			yamlContent, err := readImportYAMLContent(cmd)
			if err != nil {
				return err
			}

			body := map[string]interface{}{
				"yamlContent": yamlContent,
			}
			if v, _ := cmd.Flags().GetString("name"); v != "" {
				body["name"] = v
			}
			if v, _ := cmd.Flags().GetString("display-name"); v != "" {
				body["displayName"] = v
			}

			ec, err := apiClient.EnvironmentClient()
			if err != nil {
				return fmt.Errorf("creating typed environment client: %w", err)
			}

			jsonBody, err := json.Marshal(body)
			if err != nil {
				return fmt.Errorf("marshaling request body: %w", err)
			}

			resp, err := ec.EnvironmentServiceImportEnvironmentWithBody(
				cmd.Context(),
				space,
				"application/json",
				bytes.NewReader(jsonBody),
			)
			if err != nil {
				return fmt.Errorf("importing environment: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			return cmdutil.PrintResult(cmd, data, "env", "", "imported")
		},
	}

	cmd.Flags().StringP("file", "f", "", "path to YAML manifest file (- for stdin)")
	cmd.Flags().String("yaml-content", "", "inline YAML manifest content")
	cmd.Flags().String("name", "", "override environment name")
	cmd.Flags().String("display-name", "", "override environment display name")
	return cmd
}

func readImportYAMLContent(cmd *cobra.Command) (string, error) {
	filePath, _ := cmd.Flags().GetString("file")
	inlineYAML, _ := cmd.Flags().GetString("yaml-content")

	if filePath != "" && inlineYAML != "" {
		return "", fmt.Errorf("cannot use --yaml-content with --file")
	}

	if filePath != "" {
		content, err := readImportYAMLFromFile(cmd, filePath)
		if err != nil {
			return "", err
		}
		return content, nil
	}

	if inlineYAML != "" {
		return inlineYAML, nil
	}

	return "", fmt.Errorf("either --file or --yaml-content is required")
}

func readImportYAMLFromFile(cmd *cobra.Command, path string) (string, error) {
	var data []byte
	var err error

	if path == "-" {
		data, err = io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return "", fmt.Errorf("reading YAML from stdin: %w", err)
		}
	} else {
		data, err = os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("reading YAML file %s: %w", path, err)
		}
	}

	if strings.TrimSpace(string(data)) == "" {
		return "", fmt.Errorf("empty YAML content")
	}
	return string(data), nil
}
