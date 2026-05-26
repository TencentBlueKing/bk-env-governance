// Package members provides CLI commands for space members.
package members

import (
	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

// Register mounts all members-related commands on the verb commands.
func Register(verbs *cmdutil.VerbCommands, rootCmd *cobra.Command) {
	verbs.Get.AddCommand(newGetCmd())
	verbs.Describe.AddCommand(newDescribeCmd())
	verbs.Create.AddCommand(newCreateCmd())
	verbs.Delete.AddCommand(newDeleteCmd())
}
