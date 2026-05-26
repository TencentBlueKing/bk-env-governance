// Package spaces provides CLI commands for spaces.
package spaces

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	spaceapi "github.com/Tencent/bk-env-governance/internal/apiclient/space"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "spaces [id]",
		Aliases: []string{"space", "sp"},
		Short:   "List or get spaces",
		Long: `List all spaces or get a specific one by ID.

When called without arguments, lists all spaces.
When called with an ID argument, shows the specified space.`,
		Example: `# List all spaces
bkenv get spaces

# List spaces in JSON format
bkenv get spaces -o json

# Filter by status
bkenv get spaces --status active

# Get a specific space
bkenv get spaces space-abc123

# Show extra columns
bkenv get spaces -o wide
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			outputFormat, _ := cmd.Flags().GetString("output")
			p := cmdutil.PrinterFromCmd(cmd)

			columns := spaceTableColumns()
			if outputFormat == printer.FormatWide {
				columns = append(columns, spaceWideColumns()...)
			}

			if len(args) > 0 {
				return getSpacesSingle(cmd.Context(), apiClient, p, columns, args[0])
			}
			return getSpacesList(cmd, apiClient, p, columns)
		},
	}
	cmd.Flags().String("status", "", "Filter by status")

	cmdutil.AddPaginationFlags(cmd)

	return cmd
}

func getSpacesSingle(
	ctx context.Context,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	id string,
) error {
	spaceClient, err := apiClient.SpaceClient()
	if err != nil {
		return fmt.Errorf("creating typed space client: %w", err)
	}

	resp, err := spaceClient.SpaceServiceGetSpace(ctx, id, nil)
	if err != nil {
		return fmt.Errorf("getting space: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	return p.PrintSingle(unwrapSpaceResource(data), columns)
}

func getSpacesList(cmd *cobra.Command, apiClient *apiclient.Client, p printer.Printer, columns []printer.Column) error {
	spaceClient, err := apiClient.SpaceClient()
	if err != nil {
		return fmt.Errorf("creating typed space client: %w", err)
	}

	params := &spaceapi.SpaceServiceListSpacesParams{}
	if v, _ := cmd.Flags().GetString("status"); v != "" {
		params.Status = &v
	}
	pg := cmdutil.GetPagination(cmd)
	params.Page = pg.Page
	params.PageSize = pg.PageSize

	resp, err := spaceClient.SpaceServiceListSpaces(cmd.Context(), params)
	if err != nil {
		return fmt.Errorf("listing spaces: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	return p.PrintList(data, "spaces", columns)
}

func unwrapSpaceResource(data map[string]interface{}) interface{} {
	if data == nil {
		return nil
	}
	if space, ok := data["space"]; ok {
		return space
	}
	return data
}
