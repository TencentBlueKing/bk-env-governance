package configsets

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	environmentapi "github.com/Tencent/bk-env-governance/internal/apiclient/environment"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

const resourceName = "configsets"

// Register mounts configset commands on the verb commands.
func Register(verbs *cmdutil.VerbCommands, _ *cobra.Command) {
	verbs.Get.AddCommand(newGetCmd())
	verbs.Describe.AddCommand(newDescribeCmd())
	verbs.Delete.AddCommand(newDeleteCmd())
}

func newGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "configsets [name]",
		Aliases: []string{"configset", "cs"},
		Short:   "List or get configsets",
		Long: `List configsets in a space, or get a configset by name.

With a name argument, -o json / -o yaml prints file contents.`,
		Example: `# List configsets in a space
bkenv get configsets --space space-abc123

# Get a configset with file contents
bkenv get configset kingswar-game --space space-abc123 -o yaml
`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}
			space, err := cmdutil.RequireSpace(cmd, cfg, resourceName)
			if err != nil {
				return err
			}
			envClient, err := client.EnvironmentClient()
			if err != nil {
				return fmt.Errorf("creating typed environment client: %w", err)
			}
			p := cmdutil.PrinterFromCmd(cmd)
			output, _ := cmd.Flags().GetString("output")
			columns := tableColumns()
			if output == printer.FormatWide {
				columns = append(columns, wideColumns()...)
			}
			if len(args) == 1 {
				data, err := getConfigSet(cmd.Context(), envClient, space, args[0])
				if err != nil {
					return err
				}
				if output == printer.FormatJSON || output == printer.FormatYAML {
					return p.PrintSingle(data, columns)
				}
				configset, _ := data["configSet"].(map[string]any)
				return p.PrintSingle(configset, columns)
			}
			params := &environmentapi.ConfigSetServiceListConfigSetsParams{Keyword: cmdutil.OptionalStringFlag(cmd, "keyword")}
			pg := cmdutil.GetPagination(cmd)
			params.Page, params.PageSize = pg.Page, pg.PageSize
			resp, err := envClient.ConfigSetServiceListConfigSets(cmd.Context(), space, params)
			if err != nil {
				return fmt.Errorf("listing configsets: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}
			return p.PrintList(data, "configSets", columns)
		},
	}
	cmd.Flags().String("keyword", "", "Filter by name or display name")
	cmdutil.AddPaginationFlags(cmd)
	return cmd
}

func getConfigSet(ctx context.Context, envClient *environmentapi.Client, space, name string) (map[string]any, error) {
	resp, err := envClient.ConfigSetServiceGetConfigSet(ctx, space, name)
	if err != nil {
		return nil, fmt.Errorf("getting configset: %w", err)
	}
	return apiclient.ParseResponseRaw(resp)
}

func newDescribeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "configset <name>",
		Aliases: []string{"configsets", "cs"},
		Short:   "Show detailed information about a configset",
		Example: `# Describe a configset, including files and references
bkenv describe configset kingswar-game --space space-abc123
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}
			space, err := cmdutil.RequireSpace(cmd, cfg, resourceName)
			if err != nil {
				return err
			}
			envClient, err := client.EnvironmentClient()
			if err != nil {
				return fmt.Errorf("creating typed environment client: %w", err)
			}
			data, err := getConfigSet(cmd.Context(), envClient, space, args[0])
			if err != nil {
				return err
			}
			refResp, err := envClient.ConfigSetServiceListConfigSetReferences(cmd.Context(), space, args[0])
			if err != nil {
				return fmt.Errorf("listing configset references: %w", err)
			}
			refs, err := apiclient.ParseResponseRaw(refResp)
			if err != nil {
				return err
			}
			view, _ := data["configSet"].(map[string]any)
			if view == nil {
				view = map[string]any{}
			}
			view["fileNames"] = fileNames(view)
			view["references"] = describeRefs(refs)
			view["referenceCount"] = len(view["references"].([]string))
			return printer.PrintDescribe(cmd.OutOrStdout(), view, describeSections())
		},
	}
	return cmd
}

func fileNames(configset map[string]any) []string {
	files, _ := configset["files"].([]any)
	out := make([]string, 0, len(files))
	for _, f := range files {
		if m, ok := f.(map[string]any); ok {
			name, _ := m["name"].(string)
			out = append(out, name)
		}
	}
	return out
}

func describeRefs(refs map[string]any) []string {
	items, _ := refs["references"].([]any)
	out := make([]string, 0, len(items))
	for _, raw := range items {
		r, _ := raw.(map[string]any)
		env, _ := r["environmentName"].(string)
		comp, _ := r["componentName"].(string)
		if env == "" {
			out = append(out, comp)
			continue
		}
		out = append(out, env+"/"+comp)
	}
	return out
}

func newDeleteCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "configset <name>",
		Aliases: []string{"configsets", "cs"},
		Short:   "Delete a configset",
		Long: `Delete a configset.

Deletion is rejected while any component references it.`,
		Example: `# Delete a configset without confirmation prompt
bkenv delete configset kingswar-game --space space-abc123 -y
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, client, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}
			space, err := cmdutil.RequireSpace(cmd, cfg, resourceName)
			if err != nil {
				return err
			}
			if !cmdutil.ConfirmDelete(cmd, "configset", args[0]) {
				return nil
			}
			envClient, err := client.EnvironmentClient()
			if err != nil {
				return fmt.Errorf("creating typed environment client: %w", err)
			}
			resp, err := envClient.ConfigSetServiceDeleteConfigSet(cmd.Context(), space, args[0])
			if err != nil {
				return fmt.Errorf("deleting configset: %w", err)
			}
			if _, err := apiclient.ParseResponseRaw(resp); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "configset %q deleted.\n", args[0])
			return nil
		},
	}
	cmd.Flags().BoolP("yes", "y", false, "skip confirmation prompt")
	return cmd
}
