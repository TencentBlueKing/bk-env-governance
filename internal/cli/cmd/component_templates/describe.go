// Package component_templates provides CLI commands for component templates.
package component_templates

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	envapi "github.com/Tencent/bk-env-governance/internal/apiclient/environment"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

const (
	hookTemplatesStatusKnown   = "known"
	hookTemplatesStatusUnknown = "unknown"
)

func newDescribeCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "component-template <id>",
		Aliases: []string{"component-templates", "ct"},
		Short:   "Show detailed information about a component-template",
		Example: `# Describe a component template
bkenv describe component-template tpl-abc123

# Structured output with lifecycle hook templates
bkenv describe ct tpl-abc123 -o json --space space-abc123
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			cc, err := apiClient.ComponentClient()
			if err != nil {
				return fmt.Errorf("creating typed component client: %w", err)
			}

			resp, err := cc.ComponentServiceGetTemplate(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("getting component template: %w", err)
			}

			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			inner := data
			if t, ok := data["template"].(map[string]interface{}); ok {
				inner = t
			}

			space := ""
			if cfg != nil {
				space = cfg.DefaultSpace
			}
			if flagSpace, _ := cmd.Flags().GetString("space"); flagSpace != "" {
				space = flagSpace
			}

			hookStatus := hookTemplatesStatusKnown
			var templates []interface{}
			componentType, _ := inner["componentType"].(string)
			if space != "" && componentType != "" {
				ec, envErr := apiClient.EnvironmentClient()
				if envErr != nil {
					hookStatus = hookTemplatesStatusUnknown
					cmdutil.PrintWarning(cmd, "failed to load lifecycle hook templates: %v", envErr)
				} else {
					params := &envapi.EnvironmentServiceListLifecycleHookTemplatesParams{
						ComponentType: &componentType,
					}
					hookResp, listErr := ec.EnvironmentServiceListLifecycleHookTemplates(cmd.Context(), space, params)
					if listErr != nil {
						hookStatus = hookTemplatesStatusUnknown
						cmdutil.PrintWarning(cmd, "failed to load lifecycle hook templates: %v", listErr)
					} else {
						hookData, parseErr := apiclient.ParseResponseRaw(hookResp)
						if parseErr != nil {
							hookStatus = hookTemplatesStatusUnknown
							cmdutil.PrintWarning(cmd, "failed to load lifecycle hook templates: %v", parseErr)
						} else if hookData != nil {
							if list, ok := hookData["templates"].([]interface{}); ok {
								templates = list
							} else if list, ok := hookData["lifecycleHookTemplates"].([]interface{}); ok {
								templates = list
							}
						}
					}
				}
			} else if componentType == "" {
				hookStatus = hookTemplatesStatusUnknown
			}

			inner["lifecycleHookTemplates"] = templates
			inner["lifecycleHookTemplatesStatus"] = hookStatus

			outputFormat, _ := cmd.Flags().GetString("output")
			if outputFormat == printer.FormatJSON || outputFormat == printer.FormatYAML {
				safe, redactErr := redact.CopyAndRedact(inner, redact.Options{Scope: redact.ScopeDefault})
				if redactErr != nil {
					return cmdutil.PrinterFromCmd(cmd).PrintSingle(inner, nil)
				}
				return cmdutil.PrinterFromCmd(cmd).PrintSingle(safe, nil)
			}

			sections := componentTemplateDescribeSections()
			w := cmd.OutOrStdout()
			if err := printer.PrintDescribe(w, inner, sections); err != nil {
				return err
			}
			fmt.Fprintln(w)
			fmt.Fprintln(w, "Available Lifecycle Hook Templates:")
			fmt.Fprintln(w, formatHookTemplatesSection(templates, hookStatus))
			return nil
		},
	}
}

func formatHookTemplatesSection(templates []interface{}, status string) string {
	if status == hookTemplatesStatusUnknown {
		return "<unknown>"
	}
	if len(templates) == 0 {
		return "<none>"
	}
	var out string
	for _, item := range templates {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		events := m["supportedEvents"]
		out += fmt.Sprintf("  - %s  events=%v\n", name, events)
		if schema, ok := m["inputSchema"]; ok && schema != nil {
			out += "    inputSchema: present\n"
		}
	}
	if out == "" {
		return "<none>"
	}
	return out[:len(out)-1]
}
