// Package cmdutil provides shared types and utilities for bkenv CLI commands.
package cmdutil

import "github.com/spf13/cobra"

// VerbCommands holds the top-level verb commands (get, create, delete, update, describe).
// Each resource package registers its subcommands onto these verb commands.
type VerbCommands struct {
	Get      *cobra.Command
	Create   *cobra.Command
	Delete   *cobra.Command
	Update   *cobra.Command
	Describe *cobra.Command
}
