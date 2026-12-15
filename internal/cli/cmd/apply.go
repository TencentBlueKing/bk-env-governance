// Package cmd provides Cobra command definitions for the bkenv CLI tool.
package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	environmentapi "github.com/Tencent/bk-env-governance/internal/apiclient/environment"
	"github.com/Tencent/bk-env-governance/internal/cli/cmd/configsets"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/config"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

const maxApplyYAMLBytes = 4 * 1024 * 1024

func newApplyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Apply a declarative environment or configset manifest",
		Long: `Apply a declarative manifest.

kind: Environment (default) saves the environment canvas; kind: ConfigSet creates or updates a space configset,
where each file can be inlined with content or read from a local path with file (relative to the manifest).`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			filePath, _ := cmd.Flags().GetString("file")
			if strings.TrimSpace(filePath) == "" {
				return fmt.Errorf("--file is required")
			}
			yamlContent, err := readApplyYAML(cmd.InOrStdin(), filePath)
			if err != nil {
				return err
			}
			kind := configsets.ManifestKind(yamlContent)
			if kind != "" && kind != configsets.KindConfigSet && kind != "Environment" {
				return fmt.Errorf("unsupported manifest kind %q", kind)
			}
			cfg, client, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}
			if kind == configsets.KindConfigSet {
				return applyConfigSet(cmd, cfg, client, yamlContent, filePath)
			}
			spaceID, err := cmdutil.RequireSpace(cmd, cfg, "environments")
			if err != nil {
				return err
			}
			dryRun, _ := cmd.Flags().GetBool("dry-run")
			deploy, _ := cmd.Flags().GetBool("deploy")
			if dryRun {
				deploy = false
			}
			environmentClient, err := client.EnvironmentClient()
			if err != nil {
				return fmt.Errorf("creating typed environment client: %w", err)
			}
			response, err := environmentClient.EnvironmentServiceApplyEnvironment(
				cmd.Context(),
				spaceID,
				environmentapi.ApplyEnvironmentRequest{
					YamlContent: &yamlContent,
					DryRun:      &dryRun,
					Deploy:      &deploy,
				},
			)
			if err != nil {
				return fmt.Errorf("applying environment: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(response)
			if err != nil {
				return fmt.Errorf("applying environment: %w", err)
			}
			return renderApplyResult(cmd.OutOrStdout(), data)
		},
	}
	cmd.Flags().StringP("file", "f", "", "path to YAML manifest file (- for stdin)")
	cmd.Flags().Bool("dry-run", false, "preview deployment drift without saving")
	cmd.Flags().Bool("deploy", false, "deploy pending changes after saving")
	return cmd
}

func applyConfigSet(
	cmd *cobra.Command, cfg *config.Config, client *apiclient.Client, content, filePath string,
) error {
	spaceID, err := cmdutil.RequireSpace(cmd, cfg, "configsets")
	if err != nil {
		return err
	}
	if dryRun, _ := cmd.Flags().GetBool("dry-run"); dryRun {
		return fmt.Errorf("--dry-run is not supported for kind: ConfigSet")
	}
	baseDir := "."
	if filePath != "-" {
		baseDir = filepath.Dir(filePath)
	}
	manifest, files, err := configsets.ParseManifest(content, baseDir)
	if err != nil {
		return err
	}
	result, err := configsets.Apply(cmd.Context(), client, spaceID, manifest, files)
	if err != nil {
		return fmt.Errorf("applying configset: %w", err)
	}
	return configsets.RenderApplyResult(cmd.OutOrStdout(), result)
}

func readApplyYAML(stdin io.Reader, path string) (string, error) {
	var reader io.Reader
	var file *os.File
	if path == "-" {
		reader = stdin
	} else {
		opened, err := os.Open(path)
		if err != nil {
			return "", fmt.Errorf("reading YAML file %s: %w", path, err)
		}
		file = opened
		defer func() { _ = file.Close() }()
		reader = file
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxApplyYAMLBytes+1))
	if err != nil {
		return "", fmt.Errorf("reading YAML: %w", err)
	}
	if len(data) > maxApplyYAMLBytes {
		return "", fmt.Errorf("YAML exceeds the 4 MiB limit")
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", fmt.Errorf("empty YAML content")
	}
	return string(data), nil
}

func renderApplyResult(writer io.Writer, data map[string]any) error {
	var output strings.Builder
	name := applyString(data, "environmentName")
	environmentID := applyString(data, "environmentId")
	if environmentID == "" {
		fmt.Fprintf(&output, "Environment: %s (will create)\n", name)
	} else {
		fmt.Fprintf(&output, "Environment: %s (%s)\n", name, environmentID)
	}
	if applyBool(data, "environmentMetadataWillUpdate") {
		fmt.Fprintln(&output, "Environment metadata will update")
	}
	fmt.Fprintln(&output)

	diff, _ := data["diff"].(map[string]any)
	renderApplyDiffGroup(&output, diff, "create", "+ CREATE")
	renderApplyDiffGroup(&output, diff, "update", "~ UPDATE")
	renderApplyDiffGroup(&output, diff, "delete", "- DELETE")
	renderApplyDiffGroup(&output, diff, "unchanged", "= UNCHANGED")

	summary, _ := data["summary"].(map[string]any)
	fmt.Fprintf(
		&output,
		"\nSummary: %d to create, %d to update, %d to delete, %d unchanged\n",
		applyInt(summary, "create"),
		applyInt(summary, "update"),
		applyInt(summary, "delete"),
		applyInt(summary, "unchanged"),
	)
	if deleteTaskID := applyString(data, "deleteTaskId"); deleteTaskID != "" {
		fmt.Fprintf(&output, "Delete task created: %s\n", deleteTaskID)
		fmt.Fprintf(&output, "Run 'bkenv describe task %s' to track deletion.\n", deleteTaskID)
	}
	if taskID := applyString(data, "taskId"); taskID != "" {
		fmt.Fprintf(&output, "Sync task created: %s\n", taskID)
		fmt.Fprintf(&output, "Run 'bkenv describe task %s' to track deployment.\n", taskID)
	}
	_, err := io.WriteString(writer, redact.RedactText(output.String()))
	return err
}

func renderApplyDiffGroup(output *strings.Builder, diff map[string]any, key, label string) {
	items, _ := diff[key].([]any)
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		pending := ""
		if applyBool(item, "pending") {
			pending = "  pending"
		}
		fmt.Fprintf(output, "%-12s %s%s\n", label, applyString(item, "name"), pending)
		blocks, _ := item["changedBlocks"].([]any)
		names := make([]string, 0, len(blocks))
		for _, block := range blocks {
			if value, ok := block.(string); ok {
				names = append(names, value)
			}
		}
		if len(names) > 0 {
			fmt.Fprintf(output, "    changed: %s\n", strings.Join(names, ", "))
		}
	}
}

func applyString(data map[string]any, key string) string {
	value, _ := data[key].(string)
	return terminalSafeApplyString(value)
}

func terminalSafeApplyString(value string) string {
	// Quote（而非 QuoteToASCII）：转义控制/不可打印字符，保留可读中文等 UTF-8。
	quoted := strconv.Quote(value)
	if len(quoted) < 2 {
		return ""
	}
	return quoted[1 : len(quoted)-1]
}

func applyBool(data map[string]any, key string) bool {
	value, _ := data[key].(bool)
	return value
}

func applyInt(data map[string]any, key string) int {
	switch value := data[key].(type) {
	case float64:
		return int(value)
	case int:
		return value
	case int32:
		return int(value)
	default:
		return 0
	}
}
