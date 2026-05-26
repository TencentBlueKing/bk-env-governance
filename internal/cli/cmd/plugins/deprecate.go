// Package plugins provides CLI commands for plugin management.
package plugins

import (
	"bytes"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

func newDeprecateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "deprecate <id>",
		Short: "Deprecate a plugin",
		Example: `bkenv plugin deprecate plugin-abc123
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
			resp, err := pc.PluginManagerServiceDeprecatePluginWithBody(
				cmd.Context(),
				args[0],
				"application/json",
				bytes.NewReader([]byte("{}")),
			)
			if err != nil {
				return fmt.Errorf("request: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}
			return cmdutil.PrintResult(cmd, data, "plugin", args[0], "deprecate")
		},
	}

	return cmd
}
