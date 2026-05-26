// Package component_templates provides CLI commands for component templates.
package component_templates

import (
	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

// Register mounts all component-templates-related commands on the verb commands.
func Register(verbs *cmdutil.VerbCommands, _ *cobra.Command) {
	verbs.Get.AddCommand(newGetCmd())
	verbs.Describe.AddCommand(newDescribeCmd())
}
