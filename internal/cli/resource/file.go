// Package resource provides resource file parsing for the bkenv CLI -f flag.
package resource

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"
)

// allowedWithFile lists flags that are always permitted alongside -f.
// These control routing or output, not the resource body itself.
//
// WARNING（中文）：该白名单是全局的，仅按 flag 名匹配，不区分命令；而 -f 分支下
// ReadFileOrFlags 不会调用 flagCollector，因此某个真正参与请求体构造、且恰好与
// 白名单同名的 flag 会被静默丢弃，而不是报出 "cannot use --x with -f flag"。
// 任何命令若定义了与本白名单同名的路由 flag（如 --space-scoped），MUST 在 -f 分支
// 后自行显式读取该 flag（参考 components create 对 --env 的处理），不得依赖
// flagCollector 收集。
var allowedWithFile = map[string]struct{}{
	"space":        {},
	"env":          {},
	"space-scoped": {},
	"output":       {},
	"token":        {},
	"server":       {},
	"columns":      {},
	"force":        {},
	"file":         {},
	"config":       {},
}

// ReadFile reads a resource definition from a YAML file or stdin.
// If path is "-", reads from stdin.
// Returns the parsed content as a map suitable for JSON marshaling to an API body.
func ReadFile(path string) (map[string]interface{}, error) {
	var data []byte
	var err error

	if path == "-" {
		data, err = io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("reading stdin: %w", err)
		}
	} else {
		data, err = os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading file %s: %w", path, err)
		}
	}

	if len(data) == 0 {
		return nil, fmt.Errorf("empty input from %s", sourceLabel(path))
	}

	var result map[string]interface{}
	if err := yaml.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("parsing YAML from %s: %w", sourceLabel(path), err)
	}

	if result == nil {
		return nil, fmt.Errorf("empty document from %s", sourceLabel(path))
	}

	return result, nil
}

// ValidateNoFieldFlags checks that no field-level flags were set when -f is used.
// Path flags (--space, --env, --space-scoped, --output, --token, --server, --columns, --force)
// are allowed alongside -f. Returns an error if any field flag conflicts with -f.
func ValidateNoFieldFlags(cmd *cobra.Command) error {
	if !HasFileFlag(cmd) {
		return nil
	}

	var conflict string
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if conflict != "" {
			return
		}
		if _, ok := allowedWithFile[f.Name]; !ok {
			conflict = f.Name
		}
	})

	if conflict != "" {
		return fmt.Errorf("cannot use --%s with -f flag", conflict)
	}

	return nil
}

// HasFileFlag returns true if the -f flag was provided and non-empty.
func HasFileFlag(cmd *cobra.Command) bool {
	f := cmd.Flags().Lookup("file")
	if f == nil {
		return false
	}
	return f.Changed
}

// ReadFileOrFlags returns the request body either from the -f file or by
// collecting values from individual flags. flagCollector is called only
// when -f is not used.
func ReadFileOrFlags(
	cmd *cobra.Command,
	flagCollector func() (map[string]interface{}, error),
) (map[string]interface{}, error) {
	if HasFileFlag(cmd) {
		if err := ValidateNoFieldFlags(cmd); err != nil {
			return nil, err
		}
		path, err := cmd.Flags().GetString("file")
		if err != nil {
			return nil, fmt.Errorf("reading file flag: %w", err)
		}
		return ReadFile(path)
	}

	return flagCollector()
}

// sourceLabel returns a human-readable label for the input source.
func sourceLabel(path string) string {
	if path == "-" {
		return "stdin"
	}
	return path
}
