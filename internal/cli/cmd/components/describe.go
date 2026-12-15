// Package components provides CLI commands for component instances and templates.
package components

import (
	"fmt"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newDescribeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "component <id>",
		Aliases: []string{"components", "comp", "comps"},
		Short:   "Show detailed information about a component",
		Example: `bkenv describe component comp-123

# Describe a space-scoped component
bkenv describe component comp-123 --space space-abc123 --space-scoped

# Structured output
bkenv describe component comp-123 -o json
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "components")
			if err != nil {
				return err
			}

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}

			spaceScoped, _ := cmd.Flags().GetBool("space-scoped")
			var resp *http.Response
			if spaceScoped {
				resp, err = cc.ComponentServiceGetSpaceScopedComponent(cmd.Context(), space, args[0])
				if err != nil {
					return fmt.Errorf("getting space-scoped component: %w", err)
				}
			} else {
				resp, err = cc.ComponentServiceGetInstance(cmd.Context(), args[0])
				if err != nil {
					return fmt.Errorf("getting component: %w", err)
				}
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			raw := unwrapComponentResource(data)
			comp, _ := raw.(map[string]interface{})
			if comp == nil {
				comp = data
			}

			outputFormat, _ := cmd.Flags().GetString("output")
			if outputFormat == printer.FormatJSON || outputFormat == printer.FormatYAML {
				return cmdutil.PrinterFromCmd(cmd).PrintSingle(comp, nil)
			}

			sections := componentDescribeSections()
			w := cmd.OutOrStdout()
			if err := printer.PrintDescribe(w, comp, sections); err != nil {
				return err
			}
			if err := printer.PrintDescribeMap(w, "Output Values", comp, "outputValues"); err != nil {
				return err
			}
			fmt.Fprintln(w)
			fmt.Fprintln(w, "Lifecycle Hooks:")
			fmt.Fprintln(w, formatLifecycleHooksSection(comp))
			return nil
		},
	}
	cmd.Flags().Bool("space-scoped", false, "Describe a space-scoped component via dedicated Get route")
	return cmd
}
