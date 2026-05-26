// Package plugins provides CLI commands for plugin management.
package plugins

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newDescribeCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "plugin <id>",
		Aliases: []string{"plugins"},
		Short:   "Show detailed information about a plugin",
		Example: `# Show detailed info about a plugin
bkenv describe plugin plugin-abc123
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			pc, err := apiClient.PluginClient()
			if err != nil {
				return fmt.Errorf("plugin client: %w", err)
			}
			resp, err := pc.PluginManagerServiceGetPlugin(cmd.Context(), args[0], nil)
			if err != nil {
				return fmt.Errorf("request: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}
			sections := pluginDescribeSections()
			return printer.PrintDescribe(cmd.OutOrStdout(), data, sections)
		},
	}
}
