// Package cmdutil provides package functionality.
package cmdutil

import (
	"fmt"
	"reflect"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

// PrinterFromCmd creates a Printer from the --output and --columns flags.
// Use for get/list/describe commands that support custom column selection.
func PrinterFromCmd(cmd *cobra.Command) printer.Printer {
	outputFormat, _ := cmd.Flags().GetString("output")
	customCols, _ := cmd.Flags().GetString("columns")
	return printer.New(outputFormat, customCols, cmd.OutOrStdout())
}

// SimplePrinter creates a Printer using only the --output flag.
// Use for create/update/action commands that don't support --columns.
func SimplePrinter(cmd *cobra.Command) printer.Printer {
	outputFormat, _ := cmd.Flags().GetString("output")
	return printer.New(outputFormat, "", cmd.OutOrStdout())
}

// PrintResult handles the standard post-action output pattern.
// If data is non-nil (and not a nil-typed map/slice), it prints it using the --output format.
// Otherwise, it prints a success message: "{resource} {name} {verb} successful."
func PrintResult(cmd *cobra.Command, data interface{}, resource, name, verb string) error {
	if data != nil && !isNilValue(data) {
		return SimplePrinter(cmd).PrintSingle(data, nil)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s %q %s successful.\n", resource, name, verb)
	return nil
}

// PrintTaskResult handles the output pattern for async action commands
// (deploy, stop, restart, destroy) that return a taskId.
// For JSON/YAML: prints full response. For table: prints a human-readable message with task ID.
func PrintTaskResult(cmd *cobra.Command, data interface{}, resource, name, verb string) error {
	outputFormat, _ := cmd.Flags().GetString("output")
	if data != nil && !isNilValue(data) && outputFormat != "" && outputFormat != "table" {
		return SimplePrinter(cmd).PrintSingle(data, nil)
	}

	taskID := extractStringField(data, "taskId")
	if taskID == "" {
		fmt.Fprintf(cmd.OutOrStdout(), "%s %q %s submitted.\n", resource, name, verb)
		return nil
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s %q %s submitted, task ID: %s\n", resource, name, verb, taskID)
	return nil
}

func extractStringField(data interface{}, key string) string {
	if data == nil {
		return ""
	}
	m, ok := data.(map[string]interface{})
	if !ok {
		return ""
	}
	v, ok := m[key]
	if !ok {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}

// isNilValue checks whether an interface holds a nil pointer/map/slice.
func isNilValue(v interface{}) bool {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func, reflect.Interface:
		return rv.IsNil()
	}
	return false
}
