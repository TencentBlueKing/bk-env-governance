// Package environments provides CLI commands for environments and templates.
package environments

import (
	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

// Register mounts environment commands on the verb commands and root.
func Register(verbs *cmdutil.VerbCommands, rootCmd *cobra.Command) {
	verbs.Get.AddCommand(newGetCmd())
	verbs.Describe.AddCommand(newDescribeCmd())
	verbs.Create.AddCommand(newCreateCmd())
	verbs.Update.AddCommand(newUpdateCmd())
	verbs.Delete.AddCommand(newDeleteCmd())

	envCmd := &cobra.Command{
		Use:   "env",
		Short: "Manage environments",
	}
	rootCmd.AddCommand(envCmd)
	envCmd.AddCommand(newDeployCmd())
	envCmd.AddCommand(newExportCmd())
	envCmd.AddCommand(newImportCmd())
	envCmd.AddCommand(newStopCmd())
	envCmd.AddCommand(newRestartCmd())
	envCmd.AddCommand(newDestroyCmd())
	envCmd.AddCommand(newArchiveCmd())
}
