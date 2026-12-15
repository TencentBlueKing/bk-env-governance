// Package cmd provides Cobra command definitions for the bkenv CLI tool.
package cmd

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/component_templates"
	"github.com/Tencent/bk-env-governance/internal/cli/cmd/components"
	"github.com/Tencent/bk-env-governance/internal/cli/cmd/configsets"
	"github.com/Tencent/bk-env-governance/internal/cli/cmd/environments"
	"github.com/Tencent/bk-env-governance/internal/cli/cmd/members"
	"github.com/Tencent/bk-env-governance/internal/cli/cmd/plugins"
	"github.com/Tencent/bk-env-governance/internal/cli/cmd/spaces"
	"github.com/Tencent/bk-env-governance/internal/cli/cmd/tasks"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/config"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
	"github.com/Tencent/bk-env-governance/pkg/redact"
)

var (
	// Version is set at build time via -ldflags.
	Version = "dev"
	// BuildTime is set at build time via -ldflags.
	BuildTime = "unknown"
	// GitHash is set at build time via -ldflags.
	GitHash = "unknown"
)

// rootCmd is the base command when called without any subcommands.
var rootCmd = &cobra.Command{
	Use:   "bkenv",
	Short: "BlueKing Environment Governance CLI",
	Long: `bkenv is a command-line tool for managing spaces, environments,
components, and other resources in the BlueKing Environment Governance Platform.

Configuration priority (highest to lowest):
1. Command-line flags (--server, --token, --space)
2. Environment variables (BKENV_SERVER, BKENV_TOKEN, BKENV_SPACE)
3. Config file (~/.bkenv/config.yaml, or path set by --config / BKENV_CONFIG)`,
	Example: `# First-time setup
bkenv config set-server https://bkenv-api.example.com
bkenv login --token <your-token>
bkenv config set-space space-abc123

# Use a custom config file
bkenv --config /path/to/config.yaml get spaces

# List resources
bkenv get spaces
bkenv get environments --space space-abc123
bkenv get components --space space-abc123 -o wide

# Create a resource
bkenv create space --name demo-space --display-name "Demo Space" --bk-biz-id 2001
bkenv create env --space space-abc123 -f env.yaml

# Manage environments
bkenv env deploy env-abc123 --space space-abc123
bkenv env stop env-abc123 --space space-abc123`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	// Global persistent flags available to all subcommands.
	pflags := rootCmd.PersistentFlags()
	pflags.String("config", "", "config file path (default is ~/.bkenv/config.yaml, overrides BKENV_CONFIG)")
	pflags.String("space", "", "target space ID (overrides config file and BKENV_SPACE)")
	pflags.StringP("output", "o", "table", "output format: table, json, yaml, wide")
	pflags.String("columns", "", "comma-separated list of columns to display")
	pflags.String("server", "", "API server address (overrides config file and BKENV_SERVER)")
	pflags.String("token", "", "authentication token (overrides config file and BKENV_TOKEN)")

	// Register subcommands.
	rootCmd.AddCommand(newVersionCmd())
	rootCmd.AddCommand(newConfigCmd())
	rootCmd.AddCommand(newLoginCmd())
	rootCmd.AddCommand(newApplyCmd())

	// Create top-level verb commands.
	verbs := &cmdutil.VerbCommands{
		Get:      newVerbCmd("get", "Display one or many resources"),
		Create:   newVerbCmd("create", "Create a resource"),
		Delete:   newVerbCmd("delete", "Delete a resource"),
		Update:   newVerbCmd("update", "Update a resource"),
		Describe: newVerbCmd("describe", "Show detailed information about a resource"),
	}
	rootCmd.AddCommand(verbs.Get, verbs.Create, verbs.Delete, verbs.Update, verbs.Describe)
	configureDeleteFileMode(verbs.Delete)

	// Register resource commands.
	spaces.Register(verbs, rootCmd)
	environments.Register(verbs, rootCmd)
	components.Register(verbs, rootCmd)
	component_templates.Register(verbs, rootCmd)
	members.Register(verbs, rootCmd)
	tasks.Register(verbs, rootCmd)
	plugins.Register(verbs, rootCmd)
	configsets.Register(verbs, rootCmd)
}

// newVersionCmd returns the version subcommand.
func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the bkenv version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Fprintf(cmd.OutOrStdout(), "bkenv version %s (built %s, git %s)\n", Version, BuildTime, GitHash)
		},
	}
}

// newConfigCmd returns the config subcommand group for managing CLI configuration.
func newConfigCmd() *cobra.Command {
	configCmd := &cobra.Command{
		Use:   "config",
		Short: "Manage bkenv CLI configuration",
		Long: `View and modify the bkenv CLI configuration stored in ~/.bkenv/config.yaml.

Available subcommands:
view          Show current configuration (tokens are masked)
set-server    Set the API server URL
set-token     Set the authentication token
set-space     Set the default space ID
set-output    Set the default output format`,
		Example: `# View current config
bkenv config view

# Set API server
bkenv config set-server https://bkenv-api.example.com

# Set default space ID (avoids --space on every command)
bkenv config set-space space-abc123

# Set default output format
bkenv config set-output json`,
	}

	configCmd.AddCommand(newConfigViewCmd())
	configCmd.AddCommand(newConfigSetServerCmd())
	configCmd.AddCommand(newConfigSetTokenCmd())
	configCmd.AddCommand(newConfigSetSpaceCmd())
	configCmd.AddCommand(newConfigSetOutputCmd())

	return configCmd
}

// newConfigViewCmd returns the "config view" subcommand that displays all
// configuration values with token masking.
func newConfigViewCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "view",
		Short: "Show current configuration",
		Long:  `Display all bkenv CLI configuration values. Tokens are masked for security.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadWithOverrides(cmd)
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Config file: %s\n\n", config.ResolveConfigPath(cmd))
			fmt.Fprintf(out, "server:       %s\n", valueOrEmpty(cfg.Server))
			fmt.Fprintf(out, "token:        %s\n", maskToken(cfg.Token))
			fmt.Fprintf(out, "defaultSpace: %s\n", valueOrEmpty(cfg.DefaultSpace))
			fmt.Fprintf(out, "outputFormat: %s\n", valueOrEmpty(cfg.OutputFormat))

			return nil
		},
	}
}

// newConfigSetServerCmd returns the "config set-server" subcommand.
func newConfigSetServerCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "set-server <url>",
		Short:   "Set the API server URL",
		Example: `  bkenv config set-server https://bkenv-api.example.com`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath := config.ResolveConfigPath(cmd)
			if err := config.SetValueTo("server", args[0], configPath); err != nil {
				return fmt.Errorf("set server: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Server set to: %s\n", args[0])
			return nil
		},
	}
}

// newConfigSetTokenCmd returns the "config set-token" subcommand.
func newConfigSetTokenCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "set-token <token>",
		Short:   "Set the authentication token",
		Example: `  bkenv config set-token abc123xyz...`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath := config.ResolveConfigPath(cmd)
			if err := config.SetValueTo("token", args[0], configPath); err != nil {
				return fmt.Errorf("set token: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Token saved.\n")
			return nil
		},
	}
}

// newConfigSetSpaceCmd returns the "config set-space" subcommand.
func newConfigSetSpaceCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "set-space <id>",
		Short:   "Set the default space ID",
		Long:    `Set the default space ID so you don't need to pass --space on every command.`,
		Example: `  bkenv config set-space space-abc123`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath := config.ResolveConfigPath(cmd)
			if err := config.SetValueTo("defaultSpace", args[0], configPath); err != nil {
				return fmt.Errorf("set space: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Default space set to: %s\n", args[0])
			return nil
		},
	}
}

// newConfigSetOutputCmd returns the "config set-output" subcommand.
func newConfigSetOutputCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "set-output <format>",
		Short:   "Set the default output format (table, json, yaml, wide)",
		Example: `  bkenv config set-output json`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			format := strings.ToLower(args[0])
			valid := map[string]bool{
				printer.FormatTable: true,
				printer.FormatJSON:  true,
				printer.FormatYAML:  true,
				printer.FormatWide:  true,
			}
			if !valid[format] {
				return fmt.Errorf("invalid output format %q: must be one of table, json, yaml, wide", format)
			}
			configPath := config.ResolveConfigPath(cmd)
			if err := config.SetValueTo("outputFormat", format, configPath); err != nil {
				return fmt.Errorf("set output format: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Output format set to: %s\n", format)
			return nil
		},
	}
}

// maskToken masks a token string for display, showing only the last 4
// characters preceded by "****...". Returns "(not set)" if the token is empty.
func maskToken(token string) string {
	if token == "" {
		return "(not set)"
	}
	if len(token) <= 4 {
		return "****"
	}
	return "****..." + token[len(token)-4:]
}

// valueOrEmpty returns the value or "(not set)" if empty.
func valueOrEmpty(val string) string {
	if val == "" {
		return "(not set)"
	}
	return val
}

// newVerbCmd creates a top-level verb command (get, create, delete, update, describe).
func newVerbCmd(verb, short string) *cobra.Command {
	cmd := &cobra.Command{
		Use:   verb,
		Short: short,
	}
	cmd.SetHelpFunc(renderVerbHelp)
	return cmd
}

func renderVerbHelp(cmd *cobra.Command, _ []string) {
	cmd.InitDefaultHelpFlag()

	out := cmd.OutOrStdout()
	if cmd.Long != "" {
		fmt.Fprintln(out, cmd.Long)
	} else {
		fmt.Fprintln(out, cmd.Short)
	}
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Usage:")
	fmt.Fprintf(out, "  %s [command]\n", cmd.CommandPath())

	available := availableSubcommands(cmd)
	if len(available) > 0 {
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Available Commands:")

		displayNames := make([]string, 0, len(available))
		width := 0
		for _, child := range available {
			displayName := commandDisplayName(child)
			displayNames = append(displayNames, displayName)
			if len(displayName) > width {
				width = len(displayName)
			}
		}

		for i, child := range available {
			fmt.Fprintf(out, "  %-*s %s\n", width+2, displayNames[i], child.Short)
		}
	}

	if cmd.LocalFlags().HasAvailableFlags() {
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Flags:")
		fmt.Fprint(out, cmd.LocalFlags().FlagUsagesWrapped(80))
	}

	if cmd.InheritedFlags().HasAvailableFlags() {
		fmt.Fprintln(out)
		fmt.Fprintln(out, "Global Flags:")
		fmt.Fprint(out, cmd.InheritedFlags().FlagUsagesWrapped(80))
	}

	fmt.Fprintln(out)
	fmt.Fprintf(out, "Use \"%s [command] --help\" for more information about a command.\n", cmd.CommandPath())
}

func availableSubcommands(cmd *cobra.Command) []*cobra.Command {
	children := make([]*cobra.Command, 0, len(cmd.Commands()))
	for _, child := range cmd.Commands() {
		if !child.IsAvailableCommand() || child.IsAdditionalHelpTopicCommand() {
			continue
		}
		children = append(children, child)
	}
	return children
}

func commandDisplayName(cmd *cobra.Command) string {
	if len(cmd.Aliases) == 0 {
		return cmd.Name()
	}
	return fmt.Sprintf("%s (aliases: %s)", cmd.Name(), strings.Join(cmd.Aliases, ", "))
}

// Execute runs the root command. It is the single entry point called by main.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %s\n", formatCLIError(err))
		os.Exit(1)
	}
}

// executeForTest runs rootCmd and returns the redacted error text that would be printed.
// It does not call os.Exit; used by diagnostics/redaction tests.
func executeForTest(args []string) (stdout, stderr string, err error) {
	var outBuf, errBuf strings.Builder
	rootCmd.SetOut(&outBuf)
	rootCmd.SetErr(&errBuf)
	rootCmd.SetArgs(args)
	err = rootCmd.Execute()
	if err != nil {
		fmt.Fprintf(&errBuf, "Error: %s\n", formatCLIError(err))
	}
	return outBuf.String(), errBuf.String(), err
}

func formatCLIError(err error) string {
	message := redact.SafeErrorMessage(err)
	// Quote（而非 QuoteToASCII）：转义控制/不可打印字符，保留可读中文等 UTF-8。
	quoted := strconv.Quote(message)
	if len(quoted) < 2 {
		return message
	}
	return quoted[1 : len(quoted)-1]
}
