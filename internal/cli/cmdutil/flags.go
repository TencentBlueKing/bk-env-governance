// Package cmdutil provides package functionality.
package cmdutil

import (
	"fmt"

	"github.com/spf13/cobra"
)

// AddPaginationFlags registers --page and --page-size flags on cmd.
func AddPaginationFlags(cmd *cobra.Command) {
	cmd.Flags().Int("page", 1, "page number")
	cmd.Flags().Int("page-size", 20, "items per page")
}

// OptionalStringFlag returns a pointer to the flag value when non-empty, otherwise nil.
func OptionalStringFlag(cmd *cobra.Command, name string) *string {
	v, _ := cmd.Flags().GetString(name)
	if v == "" {
		return nil
	}
	return &v
}

// Pagination holds page and page-size values extracted from flags.
// Nil pointers indicate the flag was not explicitly set.
type Pagination struct {
	Page     *int32
	PageSize *int32
}

// GetPagination extracts pagination values from the --page and --page-size flags.
func GetPagination(cmd *cobra.Command) Pagination {
	var p Pagination
	if cmd.Flags().Changed("page") {
		page, _ := cmd.Flags().GetInt("page")
		if page > 0 {
			pg := int32(page)
			p.Page = &pg
		}
	}
	if cmd.Flags().Changed("page-size") {
		pageSize, _ := cmd.Flags().GetInt("page-size")
		if pageSize > 0 {
			ps := int32(pageSize)
			p.PageSize = &ps
		}
	}
	return p
}

// ConfirmDelete prompts the user for confirmation unless --yes/-y is set.
// Returns true if the operation should proceed, false if aborted.
func ConfirmDelete(cmd *cobra.Command, resource, name string) bool {
	yes, _ := cmd.Flags().GetBool("yes")
	if yes {
		return true
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Are you sure you want to delete %s %q? [y/N]: ", resource, name)
	var answer string
	if _, err := fmt.Fscan(cmd.InOrStdin(), &answer); err != nil || !IsYes(answer) {
		fmt.Fprintln(cmd.OutOrStdout(), "Aborted.")
		return false
	}
	return true
}
