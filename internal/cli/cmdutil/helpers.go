// Package cmdutil provides package functionality.
package cmdutil

import "strings"

// IsYes returns true if the answer is affirmative.
func IsYes(answer string) bool {
	a := strings.ToLower(strings.TrimSpace(answer))
	return a == "y" || a == "yes"
}
