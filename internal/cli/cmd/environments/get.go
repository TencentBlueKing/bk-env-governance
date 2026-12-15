// Package environments provides CLI commands for environments and templates.
package environments

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	envapi "github.com/Tencent/bk-env-governance/internal/apiclient/environment"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "environments [id]",
		Aliases: []string{"env", "envs"},
		Short:   "List or get environments",
		Long: `List all environments or get a specific one by ID.

When called without arguments, lists all environments.
When called with an ID argument, shows the specified env.

With -o json or -o yaml, a single environment also carries a "components"
array holding the inputConfig and outputValues of every component in it.
Use --with-components to expand each environment of a list the same way.

Warnings:
  - Components report the deployed, effective configuration; the output does
    not include draft changes that have not been deployed yet.
  - Expanding components reads every component page of every environment, so
    the command may take a while on large environments.
  - json and yaml output prints secret values (passwords, tokens) as
    plaintext; never redirect it into shared logs or CI artifacts.`,
		Example: `# List all environments in a space
bkenv get environments --space space-abc123

# Filter by status
bkenv get environments --space space-abc123 --status running

# Filter by type
bkenv get environments --space space-abc123 --type development

# Get a specific environment
bkenv get environments env-abc123 --space space-abc123

# Output as JSON
bkenv get environments --space space-abc123 -o json

# Get one environment with its components (json/yaml only, plaintext secrets)
bkenv get environments env-abc123 --space space-abc123 -o json

# Expand every listed environment with its components
bkenv get environments --space space-abc123 --with-components -o json
`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}

			space, err := cmdutil.RequireSpace(cmd, cfg, "environments")
			if err != nil {
				return err
			}

			outputFormat, _ := cmd.Flags().GetString("output")
			aggregate := shouldAggregateComponents(outputFormat)

			// 判定优先级固化：先看是否单条路径与输出格式（aggregate），只有「列表 + json / yaml」
			// 才读取 --with-components。单条路径的聚合只由输出格式决定（FR-002）；
			// table / wide / jsonpath 一律不读该 flag，因此它在这些格式下被静默忽略
			// （FR-008 / EDGE-9），禁止后人在此新增组合校验或 warning 分支。
			isSingle := len(args) > 0
			expandList := false
			if aggregate && !isSingle {
				expandList, _ = cmd.Flags().GetBool("with-components")
			}

			// 脱敏例外的授予条件与「本次输出是否真的展开组件」对齐：story 137024826 §9 裁定
			// 本命令展开组件时直接给出 inputConfig / outputValues 原值。
			// waiver 边界（spec §9.4）仅覆盖两条展开路径 —— 单条查询、列表 + --with-components；
			// 「列表 + json / yaml 但未展开」按 spec §5.2 现状不变，必须仍经 pkg/redact 脱敏，
			// 因此该组合不得拿到不脱敏的 Printer。禁止把授予条件退回成只看输出格式。
			// 同样禁止无条件传入，也禁止扩大解释为「CLI 可以不脱敏」——
			// table / wide / jsonpath / describe 与其他命令一律仍按 pkg/redact 脱敏。
			var printerOpts []printer.Option
			if aggregate && (isSingle || expandList) {
				printerOpts = append(printerOpts, printer.WithPlaintextSensitiveValues())
			}
			p := cmdutil.PrinterFromCmdWithOptions(cmd, printerOpts...)

			columns := envTableColumns()
			if outputFormat == printer.FormatWide {
				columns = append(columns, envWideColumns()...)
			}

			if isSingle {
				return getEnvironmentsSingle(cmd.Context(), apiClient, p, columns, space, args[0], aggregate)
			}
			return getEnvironmentsList(cmd, apiClient, p, columns, space, expandList)
		},
	}
	cmd.Flags().String("status", "", "Filter by status")
	cmd.Flags().String("type", "", "Filter by environment type")
	cmd.Flags().Bool(
		"with-components", false,
		"Expand each environment with its deployed components (json/yaml only; "+
			"prints secret values as plaintext and may be slow on large environments)",
	)

	cmdutil.AddPaginationFlags(cmd)

	return cmd
}

// shouldAggregateComponents 判定是否进入组件聚合：仅 json / yaml 两种机器可读输出。
// wide 与 jsonpath=<expr> 一律不聚合：wide 沿用 table 渲染，输出必须逐字节不变（FR-003）；
// jsonpath 只取单个字段，聚合无意义且会引入额外请求（EDGE-9）。
func shouldAggregateComponents(outputFormat string) bool {
	return outputFormat == printer.FormatJSON || outputFormat == printer.FormatYAML
}

// getEnvironmentsSingle 按 ID 查询单个环境。
// 形参**故意不含** *cobra.Command：单条路径的聚合只由输出格式（aggregate）决定，
// 与任何 flag 无关（FR-002 / FR-008）。该签名使「单条路径读取 flag」在类型层面不可能，
// 禁止后人为传入 --with-components 等 flag 而把 *cobra.Command 加回形参。
func getEnvironmentsSingle(
	ctx context.Context,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	space string,
	id string,
	aggregate bool,
) error {
	ec, err := apiClient.EnvironmentClient()
	if err != nil {
		return fmt.Errorf("creating typed environment client: %w", err)
	}

	resp, err := ec.EnvironmentServiceGetEnvironment(ctx, space, id, nil)
	if err != nil {
		return fmt.Errorf("getting environment: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	env := unwrapEnvironmentResource(data)
	if envMap, ok := env.(map[string]interface{}); ok && needsEnvironmentTableDecoration(p) {
		env = decorateEnvironmentTableData(envMap)
	}

	if aggregate {
		envMap, ok := env.(map[string]interface{})
		// 网关返回异常形状（非对象）时不聚合、不报错，保持既有打印行为不变。
		if ok {
			components, aggErr := aggregateEnvironmentComponents(ctx, apiClient, space, id)
			if aggErr != nil {
				// fail-fast：此前未向 stdout 写入任何字节。
				return aggErr
			}
			envMap["components"] = components
			env = envMap
		}
	}

	return p.PrintSingle(env, columns)
}

func unwrapEnvironmentResource(data map[string]interface{}) interface{} {
	if data == nil {
		return nil
	}
	if env, ok := data["environment"]; ok {
		return env
	}
	return data
}

// getEnvironmentsList 列出环境。
// expandComponents 由 RunE 统一判定（输出格式 + --with-components）后下传：
// 本函数**禁止**再自行读取 flag，否则「是否展开」与「是否授予脱敏例外」会再次脱钩（validate-fix H-1）。
func getEnvironmentsList(
	cmd *cobra.Command,
	apiClient *apiclient.Client,
	p printer.Printer,
	columns []printer.Column,
	space string,
	expandComponents bool,
) error {
	ec, err := apiClient.EnvironmentClient()
	if err != nil {
		return fmt.Errorf("creating typed environment client: %w", err)
	}

	params := &envapi.EnvironmentServiceListEnvironmentsParams{}
	params.Status = cmdutil.OptionalStringFlag(cmd, "status")
	params.Type = cmdutil.OptionalStringFlag(cmd, "type")
	pg := cmdutil.GetPagination(cmd)
	params.Page = pg.Page
	params.PageSize = pg.PageSize

	resp, err := ec.EnvironmentServiceListEnvironments(cmd.Context(), space, params)
	if err != nil {
		return fmt.Errorf("listing environments: %w", err)
	}

	data, err := apiclient.ParseResponseRaw(resp)
	if err != nil {
		return err
	}

	if needsEnvironmentTableDecoration(p) {
		data = decorateEnvironmentsTableData(data)
	}

	if expandComponents {
		if err := expandListedEnvironmentComponents(cmd.Context(), apiClient, data, space); err != nil {
			// fail-fast：此前未向 stdout 写入任何字节。
			return err
		}
	}

	return p.PrintList(data, "environments", columns)
}

// expandListedEnvironmentComponents 为列表中的每个环境挂载其组件集合。
// 原地替换切片元素（沿用 decorateEnvironmentsTableData 的写法），避免结构复制丢数据；
// 任一环境聚合失败立即返回，此时尚未向 stdout 写入任何字节（FR-014 fail-fast）。
func expandListedEnvironmentComponents(
	ctx context.Context,
	apiClient *apiclient.Client,
	data map[string]interface{},
	space string,
) error {
	if data == nil {
		return nil
	}

	// 环境列表为空或形状异常时遍历零次，输出结构保持不变（EDGE-8）。
	items, ok := data["environments"].([]interface{})
	if !ok {
		return nil
	}

	for i, item := range items {
		env, ok := item.(map[string]interface{})
		if !ok {
			continue
		}

		envID := stringField(env, "environmentId")
		if envID == "" {
			continue
		}

		components, err := aggregateEnvironmentComponents(ctx, apiClient, space, envID)
		if err != nil {
			return err
		}

		env["components"] = components
		items[i] = env
	}

	return nil
}

func needsEnvironmentTableDecoration(p printer.Printer) bool {
	_, ok := p.(*printer.TablePrinter)
	return ok
}

func decorateEnvironmentsTableData(data map[string]interface{}) map[string]interface{} {
	if data == nil {
		return nil
	}

	items, ok := data["environments"].([]interface{})
	if !ok {
		return data
	}

	for i, item := range items {
		env, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		items[i] = decorateEnvironmentTableData(env)
	}

	return data
}

func decorateEnvironmentTableData(data map[string]interface{}) map[string]interface{} {
	if data == nil {
		return nil
	}

	data["componentSummary"] = formatEnvironmentComponentSummary(data)
	return data
}

func formatEnvironmentComponentSummary(data map[string]interface{}) string {
	stats, ok := data["statistics"].(map[string]interface{})
	if !ok {
		return "<none>"
	}

	running, ok := countString(stats["runningComponents"])
	if !ok {
		return "<none>"
	}

	total, ok := countString(stats["totalComponents"])
	if !ok {
		return "<none>"
	}

	return running + "/" + total
}

func countString(v interface{}) (string, bool) {
	switch n := v.(type) {
	case float64:
		return fmt.Sprintf("%v", n), true
	case int:
		return fmt.Sprintf("%d", n), true
	case int32:
		return fmt.Sprintf("%d", n), true
	case int64:
		return fmt.Sprintf("%d", n), true
	default:
		return "", false
	}
}
