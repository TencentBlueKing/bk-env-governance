// Package environments provides CLI commands for environments and templates.
package environments

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	envapi "github.com/Tencent/bk-env-governance/internal/apiclient/environment"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "environments [id]",
		Aliases: []string{"env", "envs"},
		Short:   "List or get environments",
		Long: `List all environments or get a specific one by ID.

When called without arguments, lists all environments.
When called with an ID argument, shows the specified env.`,
		Example: `# List all environments in a space
bkenv get environments --space space-abc123

# Filter by status
bkenv get environments --space space-abc123 --status running

# Filter by type
bkenv get environments --space space-abc123 --type development

# Get a specific environment
bkenv get environments env-abc123 --space space-abc123

# Output as JSON
bkenv get environments --space space-abc123 -o json
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "environments")
			if err != nil {
				return err
			}

			outputFormat, _ := cmd.Flags().GetString("output")
			p := cmdutil.PrinterFromCmd(cmd)

			columns := envTableColumns()
			if outputFormat == printer.FormatWide {
				columns = append(columns, envWideColumns()...)
			}

			if len(args) > 0 {
				return getEnvironmentsSingle(cmd.Context(), apiClient, p, columns, space, args[0])
			}
			return getEnvironmentsList(cmd, apiClient, p, columns, space)
		},
	}
	cmd.Flags().String("status", "", "Filter by status")
	cmd.Flags().String("type", "", "Filter by environment type")

	cmdutil.AddPaginationFlags(cmd)

	return cmd
}

func getEnvironmentsSingle(
	ctx context.Context,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	space string,
	id string,
) error {
	ec, err := apiClient.EnvironmentClient()
	if err != nil {
		return fmt.Errorf("creating typed environment client: %w", err)
	}

	resp, err := ec.EnvironmentServiceGetEnvironment(ctx, space, id, nil)
	if err != nil {
		return fmt.Errorf("getting environment: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	env := unwrapEnvironmentResource(data)
	if envMap, ok := env.(map[string]interface{}); ok && needsEnvironmentTableDecoration(p) {
		env = decorateEnvironmentTableData(envMap)
	}

	return p.PrintSingle(env, columns)
}

func unwrapEnvironmentResource(data map[string]interface{}) interface{} {
	if data == nil {
		return nil
	}
	if env, ok := data["environment"]; ok {
		return env
	}
	return data
}

func getEnvironmentsList(
	cmd *cobra.Command,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	space string,
) error {
	ec, err := apiClient.EnvironmentClient()
	if err != nil {
		return fmt.Errorf("creating typed environment client: %w", err)
	}

	params := &envapi.EnvironmentServiceListEnvironmentsParams{}
	if v, _ := cmd.Flags().GetString("status"); v != "" {
		params.Status = &v
	}
	if v, _ := cmd.Flags().GetString("type"); v != "" {
		params.Type = &v
	}
	pg := cmdutil.GetPagination(cmd)
	params.Page = pg.Page
	params.PageSize = pg.PageSize

	resp, err := ec.EnvironmentServiceListEnvironments(cmd.Context(), space, params)
	if err != nil {
		return fmt.Errorf("listing environments: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	if needsEnvironmentTableDecoration(p) {
		data = decorateEnvironmentsTableData(data)
	}

	return p.PrintList(data, "environments", columns)
}

func needsEnvironmentTableDecoration(p printer.Printer) bool {
	_, ok := p.(*printer.TablePrinter)
	return ok
}

func decorateEnvironmentsTableData(data map[string]interface{}) map[string]interface{} {
	if data == nil {
		return nil
	}

	items, ok := data["environments"].([]interface{})
	if !ok {
		return data
	}

	for i, item := range items {
		env, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		items[i] = decorateEnvironmentTableData(env)
	}

	return data
}

func decorateEnvironmentTableData(data map[string]interface{}) map[string]interface{} {
	if data == nil {
		return nil
	}

	data["componentSummary"] = formatEnvironmentComponentSummary(data)
	return data
}

func formatEnvironmentComponentSummary(data map[string]interface{}) string {
	stats, ok := data["statistics"].(map[string]interface{})
	if !ok {
		return "<none>"
	}

	running, ok := countString(stats["runningComponents"])
	if !ok {
		return "<none>"
	}

	total, ok := countString(stats["totalComponents"])
	if !ok {
		return "<none>"
	}

	return running + "/" + total
}

func countString(v interface{}) (string, bool) {
	switch n := v.(type) {
	case float64:
		return fmt.Sprintf("%v", n), true
	case int:
		return fmt.Sprintf("%d", n), true
	case int32:
		return fmt.Sprintf("%d", n), true
	case int64:
		return fmt.Sprintf("%d", n), true
	default:
		return "", false
	}
}
