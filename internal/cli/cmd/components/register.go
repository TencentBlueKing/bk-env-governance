// Package components provides CLI commands for component instances and templates.
package components

import (
	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

// Register mounts all components-related commands on the verb commands.
func Register(verbs *cmdutil.VerbCommands, rootCmd *cobra.Command) {
	verbs.Get.AddCommand(newGetCmd())
	verbs.Describe.AddCommand(newDescribeCmd())
	verbs.Create.AddCommand(newCreateCmd())
	verbs.Update.AddCommand(newUpdateCmd())
	verbs.Delete.AddCommand(newDeleteCmd())
}
