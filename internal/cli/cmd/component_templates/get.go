// Package component_templates provides CLI commands for component templates.
package component_templates

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	compapi "github.com/Tencent/bk-env-governance/internal/apiclient/component"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "component-templates [id]",
		Aliases: []string{"component-template", "ct"},
		Short:   "List or get component-templates",
		Long: `List all component-templates or get a specific one by ID.

When called without arguments, lists all component-templates.
When called with an ID argument, shows the specified component-template.`,
		Example: `# List all component templates
bkenv get component-templates

# Filter by category and provider
bkenv get component-templates --category middleware --provider official

# Filter by status
bkenv get component-templates --status active

# List component templates scoped to a space
bkenv get component-templates --space space-abc123

# Get a single component template by ID
bkenv get component-templates tpl-abc123

# Output as JSON
bkenv get component-templates -o json

# Output in wide format (includes version and description)
bkenv get component-templates -o wide
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			outputFormat, _ := cmd.Flags().GetString("output")
			p := cmdutil.PrinterFromCmd(cmd)

			columns := componentTemplateTableColumns()
			if outputFormat == printer.FormatWide {
				columns = append(columns, componentTemplateWideColumns()...)
			}

			if len(args) > 0 {
				return getComponentTemplatesSingle(cmd.Context(), apiClient, p, columns, args[0])
			}

			space := cmdutil.OptionalSpace(cmd, cfg)
			if space == "" {
				space = "-"
			}
			return getComponentTemplatesList(cmd, apiClient, p, columns, space)
		},
	}
	cmd.Flags().String("category", "", "Filter by category")
	cmd.Flags().String("provider", "", "Filter by provider")
	cmd.Flags().String("status", "", "Filter by status")

	cmdutil.AddPaginationFlags(cmd)

	return cmd
}

func getComponentTemplatesSingle(
	ctx context.Context,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	id string,
) error {
	cc, err := apiClient.ComponentClient()
	if err != nil {
		return fmt.Errorf("creating typed component client: %w", err)
	}

	resp, err := cc.ComponentServiceGetTemplate(ctx, id)
	if err != nil {
		return fmt.Errorf("getting component template: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	if inner, ok := data["template"].(map[string]interface{}); ok {
		return p.PrintSingle(inner, columns)
	}
	return p.PrintSingle(data, columns)
}

func getComponentTemplatesList(
	cmd *cobra.Command,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	space string,
) error {
	cc, err := apiClient.ComponentClient()
	if err != nil {
		return fmt.Errorf("creating typed component client: %w", err)
	}

	params := &compapi.ComponentServiceListTemplatesParams{}
	if v, _ := cmd.Flags().GetString("category"); v != "" {
		params.Category = &v
	}
	if v, _ := cmd.Flags().GetString("provider"); v != "" {
		params.Provider = &v
	}
	if v, _ := cmd.Flags().GetString("status"); v != "" {
		params.Status = &v
	}
	pg := cmdutil.GetPagination(cmd)
	params.Page = pg.Page
	params.PageSize = pg.PageSize

	resp, err := cc.ComponentServiceListTemplates(cmd.Context(), space, params)
	if err != nil {
		return fmt.Errorf("listing component templates: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	return p.PrintList(data, "templates", columns)
}
