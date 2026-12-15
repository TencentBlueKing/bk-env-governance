// Package spaces provides CLI commands for spaces.
package spaces

import (
	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

// Register mounts all spaces-related commands on the verb commands and root.
func Register(verbs *cmdutil.VerbCommands, rootCmd *cobra.Command) {
	verbs.Get.AddCommand(newGetCmd())
	verbs.Describe.AddCommand(newDescribeCmd())
	verbs.Create.AddCommand(newCreateCmd())
	verbs.Delete.AddCommand(newDeleteCmd())

	spaceCmd := &cobra.Command{
		Use:   "space",
		Short: "Manage spaces",
	}
	rootCmd.AddCommand(spaceCmd)
	spaceCmd.AddCommand(newEnableCmd())
	spaceCmd.AddCommand(newDisableCmd())
	spaceCmd.AddCommand(newNumberingCmd())
}
