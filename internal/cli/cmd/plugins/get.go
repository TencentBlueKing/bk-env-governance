// Package plugins provides CLI commands for plugin management.
package plugins

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	pluginapi "github.com/Tencent/bk-env-governance/internal/apiclient/plugin"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "plugins [id]",
		Aliases: []string{"plugin"},
		Short:   "List or get plugins",
		Long: `List all plugins or get a specific one by ID.

When called without arguments, lists all plugins.
When called with an ID argument, shows the specified plugin.`,
		Example: `# List all plugins
bkenv get plugins

# Filter by status
bkenv get plugins --status active

# Get a specific plugin
bkenv get plugins plugin-abc123

# List in JSON format
bkenv get plugins -o json
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			outputFormat, _ := cmd.Flags().GetString("output")
			p := cmdutil.PrinterFromCmd(cmd)

			columns := pluginTableColumns()
			if outputFormat == printer.FormatWide {
				columns = append(columns, pluginWideColumns()...)
			}

			if len(args) > 0 {
				return getPluginsSingle(cmd.Context(), apiClient, p, columns, args[0])
			}
			return getPluginsList(cmd, apiClient, p, columns)
		},
	}
	cmd.Flags().String("status", "", "Filter by plugin status")

	cmdutil.AddPaginationFlags(cmd)

	return cmd
}

func getPluginsSingle(
	ctx context.Context,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	id string,
) error {
	pc, err := apiClient.PluginClient()
	if err != nil {
		return fmt.Errorf("plugin client: %w", err)
	}
	resp, err := pc.PluginManagerServiceGetPlugin(ctx, id, nil)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}
	return p.PrintSingle(data, columns)
}

func getPluginsList(
	cmd *cobra.Command,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
) error {
	pc, err := apiClient.PluginClient()
	if err != nil {
		return fmt.Errorf("plugin client: %w", err)
	}
	params := &pluginapi.PluginManagerServiceListPluginsParams{}
	if v, _ := cmd.Flags().GetString("status"); v != "" {
		params.Status = &v
	}
	pg := cmdutil.GetPagination(cmd)
	params.Page = pg.Page
	params.PageSize = pg.PageSize
	resp, err := pc.PluginManagerServiceListPlugins(cmd.Context(), params)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}
	return p.PrintList(data, "plugins", columns)
}
