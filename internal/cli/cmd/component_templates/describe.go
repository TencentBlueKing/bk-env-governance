// Package component_templates provides CLI commands for component templates.
package component_templates

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newDescribeCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "component-template <id>",
		Aliases: []string{"component-templates", "ct"},
		Short:   "Show detailed information about a component-template",
		Example: `# Describe a component template
bkenv describe component-template tpl-abc123
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}

			resp, err := cc.ComponentServiceGetTemplate(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("getting component template: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			inner := data
			if t, ok := data["template"].(map[string]interface{}); ok {
				inner = t
			}

			sections := componentTemplateDescribeSections()
			return printer.PrintDescribe(cmd.OutOrStdout(), inner, sections)
		},
	}
}
