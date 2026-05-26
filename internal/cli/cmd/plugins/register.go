// Package plugins provides CLI commands for plugin management.
package plugins

import (
	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

// Register mounts plugin commands on verb commands and root.
func Register(verbs *cmdutil.VerbCommands, rootCmd *cobra.Command) {
	verbs.Get.AddCommand(newGetCmd())
	verbs.Describe.AddCommand(newDescribeCmd())
	verbs.Create.AddCommand(newCreateCmd())
	verbs.Delete.AddCommand(newDeleteCmd())

	pluginCmd := &cobra.Command{
		Use:   "plugin",
		Short: "Manage plugins",
	}
	rootCmd.AddCommand(pluginCmd)
	pluginCmd.AddCommand(newEnableCmd())
	pluginCmd.AddCommand(newDisableCmd())
	pluginCmd.AddCommand(newDeprecateCmd())
}
