// Package tasks provides CLI commands for tasks.
package tasks

import (
	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

// Register mounts task commands on verb commands and root.
func Register(verbs *cmdutil.VerbCommands, rootCmd *cobra.Command) {
	verbs.Get.AddCommand(newGetCmd())
	verbs.Describe.AddCommand(newDescribeCmd())

	taskCmd := &cobra.Command{
		Use:   "task",
		Short: "Manage tasks",
	}
	rootCmd.AddCommand(taskCmd)
	taskCmd.AddCommand(newCancelCmd())
	taskCmd.AddCommand(newPauseCmd())
	taskCmd.AddCommand(newResumeCmd())
	taskCmd.AddCommand(newRetryCmd())
}
