// Package environments provides CLI commands for environments and templates.
package environments

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newDescribeCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "env <id>",
		Aliases: []string{"environments", "envs"},
		Short:   "Show detailed information about a env",
		Example: `# Show detailed info about an environment
bkenv describe env env-abc123 --space space-abc123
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

			resp, err := ec.EnvironmentServiceGetEnvironment(cmd.Context(), space, args[0], nil)
			if err != nil {
				return fmt.Errorf("getting environment: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			envResource := unwrapEnvironmentResource(data)
			sections := envDescribeSections()
			if envMap, ok := envResource.(map[string]interface{}); ok {
				if num, exists := envMap["numbering"]; exists && num != nil {
					sections = append(sections, envNumberingDescribeSection())
				}
			}
			return printer.PrintDescribe(cmd.OutOrStdout(), envResource, sections)
		},
	}
}
