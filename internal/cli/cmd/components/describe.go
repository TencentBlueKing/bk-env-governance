// Package components provides CLI commands for component instances and templates.
package components

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newDescribeCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "component <id>",
		Aliases: []string{"components", "comp", "comps"},
		Short:   "Show detailed information about a component",
		Example: `bkenv describe component comp-123
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			_, err = cmdutil.RequireSpace(cmd, cfg, "components")
			if err != nil {
				return err
			}

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}

			resp, err := cc.ComponentServiceGetInstance(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("getting component: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			sections := componentDescribeSections()
			comp := unwrapComponentResource(data)
			w := cmd.OutOrStdout()
			if err := printer.PrintDescribe(w, comp, sections); err != nil {
				return err
			}
			return printer.PrintDescribeMap(w, "Output Values", comp, "outputValues")
		},
	}
}
