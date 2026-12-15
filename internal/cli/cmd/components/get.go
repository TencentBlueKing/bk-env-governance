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
		Example: `# List components in an environment
bkenv get components --space space-abc123 --env env-123

# List space-scoped components
bkenv get components --space space-abc123 --space-scoped

# Filter space-scoped components by status
bkenv get components --space space-abc123 --space-scoped --status running

# Filter by status
bkenv get components --space space-abc123 --env env-123 --status running

# Filter by category
bkenv get components --space space-abc123 --env env-123 --category database

# Filter by exact name and component type (name is an exact match, not a search)
bkenv get components --space space-abc123 --space-scoped --name rainbow-app-demo --type rainbow_app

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
	cmd.Flags().String("name", "", "Filter by exact component name (exact match, not a search)")
	cmd.Flags().String("type", "", "Filter by component type")
	cmd.Flags().Bool("space-scoped", false, "List space-scoped components only")
	cmd.Flags().Bool("shared", false, "Deprecated alias for --space-scoped")
	_ = cmd.Flags().MarkDeprecated("shared", "use --space-scoped instead")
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

func wantSpaceScopedOnly(cmd *cobra.Command) bool {
	spaceScoped, _ := cmd.Flags().GetBool("space-scoped")
	shared, _ := cmd.Flags().GetBool("shared")
	return spaceScoped || shared
}

func getComponentsList(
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

	if wantSpaceScopedOnly(cmd) {
		return listSpaceScopedComponents(cmd, cc, p, columns, space)
	}

	envID, _ := cmd.Flags().GetString("env")
	if envID == "" {
		return fmt.Errorf("--env is required when listing components (or use --space-scoped)")
	}

	params := &compapi.ComponentServiceListInstancesParams{}
	params.Status = cmdutil.OptionalStringFlag(cmd, "status")
	params.Category = cmdutil.OptionalStringFlag(cmd, "category")
	params.Keyword = cmdutil.OptionalStringFlag(cmd, "name")
	params.ComponentType = cmdutil.OptionalStringFlag(cmd, "type")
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
	normalizeHookCount(data)

	return p.PrintList(data, "instances", columns)
}

func normalizeHookCount(data map[string]interface{}) {
	if data == nil {
		return
	}
	raw, ok := data["instances"]
	if !ok {
		return
	}
	items, ok := raw.([]interface{})
	if !ok {
		return
	}
	for _, item := range items {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if _, exists := m["hookCount"]; !exists {
			m["hookCount"] = 0
		}
	}
}

func listSpaceScopedComponents(
	cmd *cobra.Command,
	cc *compapi.Client,
	p printer.Printer,
	columns []printer.Column,
	space string,
) error {
	params := &compapi.ComponentServiceListSpaceScopedComponentsParams{}
	pg := cmdutil.GetPagination(cmd)
	params.Page = pg.Page
	params.PageSize = pg.PageSize
	params.Status = cmdutil.OptionalStringFlag(cmd, "status")
	params.Keyword = cmdutil.OptionalStringFlag(cmd, "name")
	params.ComponentType = cmdutil.OptionalStringFlag(cmd, "type")

	resp, err := cc.ComponentServiceListSpaceScopedComponents(cmd.Context(), space, params)
	if err != nil {
		return fmt.Errorf("listing space-scoped components: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}
	normalizeHookCount(data)

	return p.PrintList(data, "instances", columns)
}
