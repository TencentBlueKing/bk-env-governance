package spaces

import (
	"bytes"
	"encoding/json"
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
	"github.com/Tencent/bk-env-governance/internal/cli/printer"
)

func newNumberingCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "numbering",
		Short: "Manage space environment numbering config and ranges",
	}
	cmd.AddCommand(
		newNumberingGetCmd(),
		newNumberingSetCmd(),
		newNumberingAddRangeCmd(),
		newNumberingEnableRangeCmd(true),
		newNumberingEnableRangeCmd(false),
	)
	return cmd
}

func newNumberingGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get <space-id>",
		Short:   "Get environment numbering configuration and ranges for a space",
		Example: "bkenv space numbering get space-abc123\n",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}
			sc, err := apiClient.SpaceClient()
			if err != nil {
				return fmt.Errorf("creating typed space client: %w", err)
			}
			resp, err := sc.SpaceServiceGetSpaceNumbering(cmd.Context(), args[0])
			if err != nil {
				return fmt.Errorf("getting space numbering: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}

			outFmt, _ := cmd.Flags().GetString("output")
			if outFmt == printer.FormatJSON || outFmt == printer.FormatYAML {
				p := cmdutil.PrinterFromCmd(cmd)
				return p.PrintSingle(data, nil)
			}

			printSpaceNumberingSummary(cmd, data)
			return nil
		},
	}
}

func printSpaceNumberingSummary(cmd *cobra.Command, data map[string]interface{}) {
	w := cmd.OutOrStdout()
	cfg, _ := data["config"].(map[string]interface{})
	summary, _ := data["summary"].(map[string]interface{})
	ranges, _ := data["ranges"].([]interface{})

	fmt.Fprintf(w, "Space ID:               %v\n", cfg["space_id"])
	fmt.Fprintf(w, "Enabled:                %v\n", cfg["enabled"])
	fmt.Fprintf(w, "Max Count / Env:        %v\n", cfg["max_count"])
	fmt.Fprintf(w, "Cooldown (sec):         %v\n", cfg["cooldown_seconds"])
	if scope, _ := cfg["external_scope"].(string); scope != "" {
		fmt.Fprintf(w, "External Scope:         %s\n", scope)
	}
	fmt.Fprintf(
		w,
		"Capacity (Rem/Total):   %v / %v (Allocated: %v, Cooling: %v, Max Contiguous: %v)\n",
		summary["remaining_count"],
		summary["total_count"],
		summary["allocated_count"],
		summary["cooling_count"],
		summary["max_contiguous_available"],
	)
	if len(ranges) == 0 {
		fmt.Fprintln(w, "\nNo number ranges configured.")
		return
	}
	fmt.Fprintln(w)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "RANGE ID\tRANGE\tMAX CONTIGUOUS\tCOOLING\tSTATUS\tREMAINING/TOTAL\tNOTE")
	for _, item := range ranges {
		r, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		statusText := "disabled"
		if enabled, _ := r["enabled"].(bool); enabled {
			statusText = "enabled"
		}
		fmt.Fprintf(
			tw,
			"%v\t%v~%v\t%v\t%v\t%s\t%v/%v\t%v\n",
			r["range_id"],
			r["start_number"],
			r["end_number"],
			r["max_contiguous_available"],
			r["cooling_count"],
			statusText,
			r["remaining_count"],
			r["total_count"],
			r["verification_note"],
		)
	}
	_ = tw.Flush()
}

func newNumberingSetCmd() *cobra.Command {
	var (
		enabled         bool
		maxCount        int32
		cooldownSeconds int32
		externalScope   string
	)
	cmd := &cobra.Command{
		Use:   "set <space-id>",
		Short: "Update space environment numbering settings (platform admin only)",
		Example: "bkenv space numbering set space-abc123 --enabled --max-count 32 " +
			"--cooldown-seconds 600 --external-scope \"Tcaplus App A\"\n",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}
			sc, err := apiClient.SpaceClient()
			if err != nil {
				return fmt.Errorf("creating typed space client: %w", err)
			}
			payload := map[string]any{
				"enabled":        enabled,
				"max_count":      maxCount,
				"external_scope": externalScope,
			}
			if cmd.Flags().Changed("cooldown-seconds") {
				payload["cooldown_seconds"] = cooldownSeconds
			}
			bodyBytes, err := json.Marshal(payload)
			if err != nil {
				return err
			}
			resp, err := sc.SpaceServiceUpdateSpaceNumberingWithBody(
				cmd.Context(),
				args[0],
				"application/json",
				bytes.NewReader(bodyBytes),
			)
			if err != nil {
				return fmt.Errorf("updating space numbering: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}
			return cmdutil.PrintResult(cmd, data, "space numbering", args[0], "update")
		},
	}
	cmd.Flags().BoolVar(&enabled, "enabled", false, "Enable or disable environment numbering for the space")
	cmd.Flags().Int32Var(&maxCount, "max-count", 32, "Maximum numbers allowed per environment (1-32)")
	cmd.Flags().Int32Var(
		&cooldownSeconds,
		"cooldown-seconds",
		600,
		"Cooldown seconds before recycled numbers become allocatable again (0 for immediate reuse)",
	)
	cmd.Flags().StringVar(&externalScope, "external-scope", "", "External system isolation scope note")
	return cmd
}

func newNumberingAddRangeCmd() *cobra.Command {
	var (
		startNumber      int32
		endNumber        int32
		verificationNote string
	)
	cmd := &cobra.Command{
		Use:   "add-range <space-id>",
		Short: "Add a dedicated number range to a space (platform admin only)",
		Example: `bkenv space numbering add-range space-abc123 --start 10000 --end 10499 --note "Avatar excluded"
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}
			sc, err := apiClient.SpaceClient()
			if err != nil {
				return fmt.Errorf("creating typed space client: %w", err)
			}
			bodyBytes, err := json.Marshal(map[string]any{
				"start_number":      startNumber,
				"end_number":        endNumber,
				"verification_note": verificationNote,
			})
			if err != nil {
				return err
			}
			resp, err := sc.SpaceServiceCreateSpaceNumberRangeWithBody(
				cmd.Context(),
				args[0],
				"application/json",
				bytes.NewReader(bodyBytes),
			)
			if err != nil {
				return fmt.Errorf("creating number range: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}
			return cmdutil.PrintResult(cmd, data, "number range", args[0], "create")
		},
	}
	cmd.Flags().Int32Var(&startNumber, "start", 0, "Inclusive start number (>= 1)")
	cmd.Flags().Int32Var(&endNumber, "end", 0, "Inclusive end number (<= 2147483647)")
	cmd.Flags().StringVar(&verificationNote, "note", "", "Verification note for Avatar & external systems")
	_ = cmd.MarkFlagRequired("start")
	_ = cmd.MarkFlagRequired("end")
	return cmd
}

func newNumberingEnableRangeCmd(enable bool) *cobra.Command {
	verb := "disable-range"
	short := "Pause a number range in a space (platform admin only)"
	action := "disable"
	if enable {
		verb = "enable-range"
		short = "Resume a paused number range in a space (platform admin only)"
		action = "enable"
	}
	return &cobra.Command{
		Use:     fmt.Sprintf("%s <space-id> <range-id>", verb),
		Short:   short,
		Example: fmt.Sprintf("bkenv space numbering %s space-abc123 nrange-xyz12345\n", verb),
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, apiClient, err := cmdutil.ClientFromCmd(cmd)
			if err != nil {
				return err
			}
			sc, err := apiClient.SpaceClient()
			if err != nil {
				return fmt.Errorf("creating typed space client: %w", err)
			}
			bodyBytes, err := json.Marshal(map[string]any{
				"enabled": enable,
			})
			if err != nil {
				return err
			}
			resp, err := sc.SpaceServiceUpdateSpaceNumberRangeWithBody(
				cmd.Context(),
				args[0],
				args[1],
				"application/json",
				bytes.NewReader(bodyBytes),
			)
			if err != nil {
				return fmt.Errorf("updating number range: %w", err)
			}
			data, err := apiclient.ParseResponseRaw(resp)
			if err != nil {
				return err
			}
			return cmdutil.PrintResult(cmd, data, "number range", args[1], action)
		},
	}
}
