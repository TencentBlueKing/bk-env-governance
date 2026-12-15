// Package cmdutil provides package functionality.
package cmdutil

import (
	"fmt"
	"reflect"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/printer"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

// PrinterFromCmd creates a Printer from the --output and --columns flags.
// Use for get/list/describe commands that support custom column selection.
func PrinterFromCmd(cmd *cobra.Command) printer.Printer {
	return PrinterFromCmdWithOptions(cmd)
}

// PrinterFromCmdWithOptions creates a Printer from the --output and --columns flags,
// applying the given printer options.
// 不传 opts 时与 PrinterFromCmd 行为完全一致（默认脱敏）。
//
// 传入 printer.WithPlaintextSensitiveValues() 的**唯一**授权调用方是
// `bkenv get env` 的组件展开路径（单条查询，或列表 + --with-components），
// 见 story 137024826 §9 的脱敏例外与 §9.4 的 waiver 边界。
// **其他任何调用方一律禁止传入该 Option**，也禁止把它当作「CLI 可以不脱敏」的先例：
// 扩大使用范围必须先重新走安全评审，并同步修订 spec §9.4 与 internal/cli/AGENTS.md 的边界表述。
// 该约束由常驻守卫用例 TestPrinter_PlaintextSensitiveValuesCallSitesAreConfined
// （internal/cli/printer/printer_test.go）扫描全部调用点强制执行 ——
// 新增调用点会让该用例变红，不得通过往其允许清单里加文件来绕过。
func PrinterFromCmdWithOptions(cmd *cobra.Command, opts ...printer.Option) printer.Printer {
	outputFormat, _ := cmd.Flags().GetString("output")
	customCols, _ := cmd.Flags().GetString("columns")
	return printer.New(outputFormat, customCols, cmd.OutOrStdout(), opts...)
}

// SimplePrinter creates a Printer using only the --output flag.
// Use for create/update/action commands that don't support --columns.
func SimplePrinter(cmd *cobra.Command) printer.Printer {
	outputFormat, _ := cmd.Flags().GetString("output")
	return printer.New(outputFormat, "", cmd.OutOrStdout())
}

// PrintResult handles the standard post-action output pattern.
// If data is non-nil (and not a nil-typed map/slice), it prints using --output.
// Otherwise it prints: "{resource} {name} {verb} successful."
func PrintResult(cmd *cobra.Command, data interface{}, resource, name, verb string) error {
	if data != nil && !isNilValue(data) {
		safe := data
		copied, err := redact.CopyAndRedact(data, redact.Options{Scope: redact.ScopeDefault})
		if err == nil && copied != nil {
			safe = copied
		}
		return SimplePrinter(cmd).PrintSingle(safe, nil)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "%s %q %s successful.\n", resource, name, verb)
	return nil
}

// PrintWarning writes a redacted warning line to stderr without failing the command.
func PrintWarning(cmd *cobra.Command, format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(cmd.ErrOrStderr(), "Warning: %s\n", redact.RedactText(msg))
}

// PrintSafeError formats an error for stderr display with sensitive values masked.
func PrintSafeError(err error) string {
	return redact.SafeErrorMessage(err)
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
