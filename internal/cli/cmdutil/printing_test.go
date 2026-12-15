// Package cmdutil provides package functionality.
package cmdutil

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func TestPrintResult_WithData(t *testing.T) {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	cmd.Flags().String("output", "json", "")

	data := map[string]interface{}{"name": "test"}
	err := PrintResult(cmd, data, "space", "test", "created")
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "test")
}

func TestPrintResult_WithoutData(t *testing.T) {
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	cmd.Flags().String("output", "", "")

	err := PrintResult(cmd, nil, "space", "my-space", "enabled")
	require.NoError(t, err)
	assert.Equal(t, "space \"my-space\" enabled successful.\n", buf.String())
}

// --- Story 137024826：带 Option 的 Printer 构造入口（T021） ---

// printerTestCmd 构造带 --output / --columns 的命令，输出写入给定 buffer。
func printerTestCmd(output, columns string, buf *bytes.Buffer) *cobra.Command {
	cmd := &cobra.Command{}
	cmd.SetOut(buf)
	cmd.Flags().String("output", output, "")
	cmd.Flags().String("columns", columns, "")
	return cmd
}

// printerSensitiveData 构造含 password / token 的敏感数据。
func printerSensitiveData() map[string]interface{} {
	return map[string]interface{}{
		"name":     "demo",
		"password": "P@ssw0rd",
		"token":    "tk-123456",
	}
}

func TestPrinterFromCmdWithOptions(t *testing.T) {
	// 测试场景：PrinterFromCmdWithOptions 的三种用法。
	// 前置条件：同一份含 password / token 的数据。
	// 预期结果：不传 Option 与 PrinterFromCmd 行为一致；json + Option 输出原值；table + Option 仍脱敏。
	t.Run("不传 Option 与 PrinterFromCmd 行为一致", func(t *testing.T) {
		cases := []struct {
			name    string
			output  string
			columns string
		}{
			{name: "table + columns", output: "table", columns: "name,password"},
			{name: "json", output: "json", columns: ""},
			{name: "yaml", output: "yaml", columns: ""},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var legacyBuf bytes.Buffer
				legacy := PrinterFromCmd(printerTestCmd(tc.output, tc.columns, &legacyBuf))
				require.NoError(t, legacy.PrintSingle(printerSensitiveData(), nil))

				var optionBuf bytes.Buffer
				withOpts := PrinterFromCmdWithOptions(printerTestCmd(tc.output, tc.columns, &optionBuf))
				require.NoError(t, withOpts.PrintSingle(printerSensitiveData(), nil))

				require.Equal(t, legacyBuf.String(), optionBuf.String(), "两条入口输出必须逐字节相等")
				assert.Contains(t, optionBuf.String(), "******", "不传 Option 时必须仍脱敏")
			})
		}
	})

	t.Run("json + Option 输出敏感值原值", func(t *testing.T) {
		var buf bytes.Buffer
		p := PrinterFromCmdWithOptions(
			printerTestCmd("json", "", &buf),
			printer.WithPlaintextSensitiveValues(),
		)
		require.NoError(t, p.PrintSingle(printerSensitiveData(), nil))

		output := buf.String()
		assert.Contains(t, output, "P@ssw0rd")
		assert.Contains(t, output, "tk-123456")
		assert.NotContains(t, output, "******")
	})

	t.Run("table + Option 仍脱敏", func(t *testing.T) {
		var buf bytes.Buffer
		p := PrinterFromCmdWithOptions(
			printerTestCmd("table", "name,password,token", &buf),
			printer.WithPlaintextSensitiveValues(),
		)
		require.NoError(t, p.PrintSingle(printerSensitiveData(), nil))

		output := buf.String()
		assert.Contains(t, output, "******")
		assert.NotContains(t, output, "P@ssw0rd")
		assert.NotContains(t, output, "tk-123456")
	})
}

func TestPrintingRedaction(t *testing.T) {
	var buf bytes.Buffer
	var errBuf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)
	cmd.SetErr(&errBuf)
	cmd.Flags().String("output", "json", "")

	data := map[string]interface{}{
		"operator": "keep-alice",
		"hooks": []interface{}{
			map[string]interface{}{
				"inputConfig": map[string]interface{}{
					"operator": "print-op-canary",
					"token":    "print-token-canary",
				},
			},
		},
	}
	require.NoError(t, PrintResult(cmd, data, "component", "x", "updated"))
	out := buf.String()
	assert.Contains(t, out, "keep-alice")
	assert.NotContains(t, out, "print-op-canary")
	assert.NotContains(t, out, "print-token-canary")

	PrintWarning(cmd, "failed token=warn-token-canary authorization=Bearer warn-bearer")
	warn := errBuf.String()
	assert.NotContains(t, warn, "warn-token-canary")
	assert.NotContains(t, warn, "warn-bearer")
	assert.Contains(t, warn, "Warning:")
}
