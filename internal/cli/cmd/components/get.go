// Package components provides CLI commands for component instances and templates.
package components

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
		Use:     "components [id]",
		Aliases: []string{"component", "comp", "comps"},
		Short:   "List or get components",
		Long: `List all components or get a specific one by ID.

When called without arguments, lists all components.
When called with an ID argument, shows the specified component.`,
		Example: `# List components in a space
bkenv get components --space space-abc123

# Filter by environment
bkenv get components --space space-abc123 --env env-123

# Filter by status
bkenv get components --space space-abc123 --status running

# Filter by category
bkenv get components --space space-abc123 --category database

# Get a specific component
bkenv get components comp-123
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

			outputFormat, _ := cmd.Flags().GetString("output")
			p := cmdutil.PrinterFromCmd(cmd)

			columns := componentTableColumns()
			if outputFormat == printer.FormatWide {
				columns = append(columns, componentWideColumns()...)
			}

			if len(args) > 0 {
				return getComponentsSingle(cmd.Context(), apiClient, p, columns, args[0])
			}
			return getComponentsList(cmd, apiClient, p, columns, space)
		},
	}
	cmd.Flags().String("env", "", "Filter by environment ID")
	cmd.Flags().String("status", "", "Filter by status")
	cmd.Flags().String("category", "", "Filter by category")
	cmd.Flags().Bool("shared", false, "Filter shared components")
	cmd.Flags().Bool("derived", false, "Filter derived components")

	cmdutil.AddPaginationFlags(cmd)

	return cmd
}

func getComponentsSingle(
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

	resp, err := cc.ComponentServiceGetInstance(ctx, id)
	if err != nil {
		return fmt.Errorf("getting component: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	return p.PrintSingle(unwrapComponentResource(data), columns)
}

func unwrapComponentResource(data map[string]interface{}) interface{} {
	if data == nil {
		return nil
	}
	if instance, ok := data["instance"]; ok {
		return instance
	}
	return data
}

func getComponentsList(
	cmd *cobra.Command,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	space string,
) error {
	envID, _ := cmd.Flags().GetString("env")
	if envID == "" {
		return fmt.Errorf("--env is required when listing components")
	}

	cc, err := apiClient.ComponentClient()
	if err != nil {
		return fmt.Errorf("creating typed component client: %w", err)
	}

	params := &compapi.ComponentServiceListInstancesParams{}
	if v, _ := cmd.Flags().GetString("status"); v != "" {
		params.Status = &v
	}
	if v, _ := cmd.Flags().GetString("category"); v != "" {
		params.Category = &v
	}
	if cmd.Flags().Changed("shared") {
		if shared, _ := cmd.Flags().GetBool("shared"); shared {
			t := true
			params.SharedOnly = &t
		}
	}
	if cmd.Flags().Changed("derived") {
		if derived, _ := cmd.Flags().GetBool("derived"); derived {
			it := "derived"
			params.InstanceType = &it
		}
	}
	pg := cmdutil.GetPagination(cmd)
	params.Page = pg.Page
	params.PageSize = pg.PageSize

	resp, err := cc.ComponentServiceListInstances(cmd.Context(), space, envID, params)
	if err != nil {
		return fmt.Errorf("listing components: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	return p.PrintList(data, "instances", columns)
}
