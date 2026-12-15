// Package printer provides output formatting utilities for the bkenv CLI,
// supporting table, JSON, YAML, wide, jsonpath, and describe output formats.
package printer

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"time"

	"github.com/olekukonko/tablewriter"
	"github.com/olekukonko/tablewriter/renderer"
	"github.com/olekukonko/tablewriter/tw"
	"gopkg.in/yaml.v3"

	"github.com/Tencent/bk-env-governance/pkg/redact"
)

// Output format constants used across the CLI.
const (
	FormatTable    = "table"
	FormatJSON     = "json"
	FormatYAML     = "yaml"
	FormatWide     = "wide"
	FormatJSONPath = "jsonpath"
)

// Column defines a single column in table output.
type Column struct {
	Field  string // JSON field path (e.g. "spaceId", "quota.maxEnvironments")
	Header string // Display header (e.g. "SPACE ID")
	Width  int    // Min width (0 = auto)
	Format string // Format type: "", "age", "status"
}

// Printer is the interface for rendering CLI output in various formats.
type Printer interface {
	// PrintList renders a list of resources extracted from data[listKey].
	PrintList(data interface{}, listKey string, columns []Column) error
	// PrintSingle renders a single resource as a one-row table.
	PrintSingle(data interface{}, columns []Column) error
}

// Option 配置 Printer 的可选行为。零值语义为「全部输出一律脱敏」，
// 即不传任何 Option 时行为与引入该机制之前完全一致。
type Option func(*printerOptions)

// printerOptions 汇总 Printer 的可选行为。字段一律非导出：
// 包外只能经 New 传入 Option 设置，无法通过结构体字面量绕过默认值。
type printerOptions struct {
	// plaintextSensitiveValues 仅对 json / yaml 输出生效：跳过 redactForOutput。
	plaintextSensitiveValues bool
}

// WithPlaintextSensitiveValues 显式声明本次输出直接打印敏感值原值。
//
// 该选项**仅对 json / yaml 输出生效**，且**仅供 `bkenv get env` 的聚合输出使用**
// （story 137024826 §9 已裁定的脱敏例外）。其他命令**禁止**传入，
// 也**禁止**扩大解释为「CLI 可以不脱敏」：
// table / wide / jsonpath / describe 等路径在实现层面不接受该选项，一律仍按 pkg/redact 脱敏。
func WithPlaintextSensitiveValues() Option {
	return func(o *printerOptions) { o.plaintextSensitiveValues = true }
}

// New creates a Printer for the given format.
// format: "table", "wide", "json", "yaml", "jsonpath=<expr>"
// customColumns: comma-separated field names from --columns flag (empty = use default columns).
// w: the writer to output to (typically cmd.OutOrStdout()).
// opts: optional behaviors; the zero value keeps every output path redacted.
func New(format string, customColumns string, w io.Writer, opts ...Option) Printer {
	if w == nil {
		w = os.Stdout
	}
	// 默认零值即脱敏，只有显式传入的 Option 才可能改变该默认。
	options := printerOptions{}
	for _, opt := range opts {
		opt(&options)
	}
	switch {
	case format == FormatJSON:
		return &JSONPrinter{Writer: w, plaintextSensitiveValues: options.plaintextSensitiveValues}
	case format == FormatYAML:
		return &YAMLPrinter{Writer: w, plaintextSensitiveValues: options.plaintextSensitiveValues}
	case strings.HasPrefix(format, FormatJSONPath+"="):
		// jsonpath 不接受任何脱敏相关 Option，输出一律脱敏。
		expr := strings.TrimPrefix(format, FormatJSONPath+"=")
		return &JSONPathPrinter{Writer: w, Expression: expr}
	case format == FormatWide:
		// Wide format uses the same TablePrinter; callers append extra columns
		// to the column slice before calling PrintList/PrintSingle.
		// table / wide 不接受任何脱敏相关 Option，输出一律脱敏。
		return &TablePrinter{Writer: w, CustomColumns: customColumns}
	default:
		return &TablePrinter{Writer: w, CustomColumns: customColumns}
	}
}

// TablePrinter renders resources as aligned text tables.
type TablePrinter struct {
	Writer        io.Writer
	CustomColumns string
}

// PrintList renders a list of resources as a table.
// It extracts the list from data[listKey]. If the list is empty, it prints
// "No resources found." to the writer.
func (p *TablePrinter) PrintList(data interface{}, listKey string, columns []Column) error {
	cols := p.resolveColumns(columns)
	items, err := extractList(data, listKey)
	if err != nil {
		return fmt.Errorf("extracting list key %q: %w", listKey, err)
	}
	if len(items) == 0 {
		_, err := fmt.Fprintln(p.Writer, "No resources found.")
		return err
	}
	if err := printTable(p.Writer, items, cols); err != nil {
		return err
	}
	printPaginationSummary(p.Writer, data, listKey, len(items))
	return nil
}

// PrintSingle renders a single resource as a one-row table.
func (p *TablePrinter) PrintSingle(data interface{}, columns []Column) error {
	cols := p.resolveColumns(columns)
	items := []interface{}{data}
	return printTable(p.Writer, items, cols)
}

func (p *TablePrinter) resolveColumns(defaults []Column) []Column {
	if p.CustomColumns == "" {
		return defaults
	}
	return columnsFromCustom(p.CustomColumns)
}

// JSONPrinter renders resources as indented JSON.
type JSONPrinter struct {
	Writer io.Writer
	// plaintextSensitiveValues 非导出且零值为 false：直接构造的 JSONPrinter 仍脱敏，
	// 只有 New 收到 WithPlaintextSensitiveValues() 时才置为 true。
	plaintextSensitiveValues bool
}

// PrintList marshals data as indented JSON to the writer.
func (p *JSONPrinter) PrintList(data interface{}, _ string, _ []Column) error {
	return writeJSON(p.Writer, data, p.plaintextSensitiveValues)
}

// PrintSingle marshals data as indented JSON to the writer.
func (p *JSONPrinter) PrintSingle(data interface{}, _ []Column) error {
	return writeJSON(p.Writer, data, p.plaintextSensitiveValues)
}

// YAMLPrinter renders resources as YAML.
type YAMLPrinter struct {
	Writer io.Writer
	// plaintextSensitiveValues 非导出且零值为 false：直接构造的 YAMLPrinter 仍脱敏，
	// 只有 New 收到 WithPlaintextSensitiveValues() 时才置为 true。
	plaintextSensitiveValues bool
}

// PrintList marshals data as YAML to the writer.
func (p *YAMLPrinter) PrintList(data interface{}, _ string, _ []Column) error {
	return writeYAML(p.Writer, data, p.plaintextSensitiveValues)
}

// PrintSingle marshals data as YAML to the writer.
func (p *YAMLPrinter) PrintSingle(data interface{}, _ []Column) error {
	return writeYAML(p.Writer, data, p.plaintextSensitiveValues)
}

// JSONPathPrinter renders resources using a simple JSONPath-like expression.
// Currently it supports basic dot-notation field extraction (e.g. ".items[*].name").
type JSONPathPrinter struct {
	Writer     io.Writer
	Expression string
}

// PrintList renders list data using the JSONPath expression.
func (p *JSONPathPrinter) PrintList(data interface{}, _ string, _ []Column) error {
	return p.print(data)
}

// PrintSingle renders single data using the JSONPath expression.
func (p *JSONPathPrinter) PrintSingle(data interface{}, _ []Column) error {
	return p.print(data)
}

func (p *JSONPathPrinter) print(data interface{}) error {
	data = redactForOutput(data)
	// Simple implementation: strip leading "{" and "}" if present, then extract field.
	expr := strings.TrimSpace(p.Expression)
	expr = strings.TrimPrefix(expr, "{")
	expr = strings.TrimSuffix(expr, "}")
	expr = strings.TrimPrefix(expr, ".")

	val := extractField(data, expr)
	_, err := fmt.Fprintln(p.Writer, formatValue(val))
	return err
}

// DescribeSection defines a titled group of fields for describe output.
type DescribeSection struct {
	Title  string
	Fields []DescribeField
}

// DescribeField defines a single label-value pair in describe output.
type DescribeField struct {
	Label  string // Display label
	Field  string // JSON field path
	Format string // "age", "status", ""
}

// PrintDescribe renders Key-Value block output for a resource.
// The output uses aligned labels with two-space indentation for sub-sections.
func PrintDescribe(w io.Writer, data interface{}, sections []DescribeSection) error {
	if w == nil {
		w = os.Stdout
	}
	data = redactForOutput(data)

	// Find the maximum label width across all sections for alignment.
	maxLabelWidth := 0
	for _, sec := range sections {
		for _, f := range sec.Fields {
			if len(f.Label) > maxLabelWidth {
				maxLabelWidth = len(f.Label)
			}
		}
	}

	for i, sec := range sections {
		if sec.Title != "" {
			if i > 0 {
				if _, err := fmt.Fprintln(w); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintf(w, "%s:\n", sec.Title); err != nil {
				return err
			}
		}

		indent := ""
		if sec.Title != "" {
			indent = "  "
		}

		for _, f := range sec.Fields {
			val := extractField(data, f.Field)
			formatted := formatFieldValue(val, f.Format)
			padding := maxLabelWidth - len(f.Label) + 4
			if padding < 1 {
				padding = 1
			}
			if _, err := fmt.Fprintf(w, "%s%s:%s%s\n", indent, f.Label, strings.Repeat(" ", padding), formatted); err != nil {
				return err
			}
		}
	}

	return nil
}

// PrintDescribeMap renders a titled section with dynamic key-value pairs from a map.
// Keys are sorted alphabetically and values are formatted as strings.
// If the map is nil or empty, the section is skipped.
func PrintDescribeMap(w io.Writer, title string, data interface{}, mapField string) error {
	if w == nil {
		w = os.Stdout
	}
	data = redactForOutput(data)

	raw := extractField(data, mapField)
	m, ok := toStringMap(raw)
	if !ok || len(m) == 0 {
		return nil
	}

	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sortStrings(keys)

	maxKeyWidth := 0
	for _, k := range keys {
		if len(k) > maxKeyWidth {
			maxKeyWidth = len(k)
		}
	}

	if _, err := fmt.Fprintf(w, "\n%s:\n", title); err != nil {
		return err
	}
	for _, k := range keys {
		padding := maxKeyWidth - len(k) + 4
		if padding < 1 {
			padding = 1
		}
		if _, err := fmt.Fprintf(w, "  %s:%s%s\n", k, strings.Repeat(" ", padding), formatValue(m[k])); err != nil {
			return err
		}
	}
	return nil
}

// sortStrings sorts a string slice in place (simple insertion sort to avoid import).
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// extractField extracts a value from a map by dotted path.
// e.g. extractField(data, "quota.maxEnvironments") navigates into nested maps.
// Returns nil if the path does not exist.
func extractField(data interface{}, path string) interface{} {
	if path == "" {
		return data
	}

	parts := strings.Split(path, ".")
	current := data

	for _, part := range parts {
		m, ok := toStringMap(current)
		if !ok {
			return nil
		}
		val, exists := m[part]
		if !exists {
			return nil
		}
		current = val
	}

	return current
}

// formatAge converts an RFC3339 timestamp string to a relative time string.
// Examples: "2d", "3h", "5m", "<1m".
// If the timestamp cannot be parsed, it is returned as-is.
func formatAge(timestamp string) string {
	if timestamp == "" {
		return "<unknown>"
	}

	t, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		// Try RFC3339Nano as fallback.
		t, err = time.Parse(time.RFC3339Nano, timestamp)
		if err != nil {
			return timestamp
		}
	}

	dur := time.Since(t)
	if dur < 0 {
		dur = -dur
	}

	switch {
	case dur.Hours() >= 24*365:
		years := int(math.Floor(dur.Hours() / (24 * 365)))
		return fmt.Sprintf("%dy", years)
	case dur.Hours() >= 24:
		days := int(math.Floor(dur.Hours() / 24))
		return fmt.Sprintf("%dd", days)
	case dur.Hours() >= 1:
		hours := int(math.Floor(dur.Hours()))
		return fmt.Sprintf("%dh", hours)
	case dur.Minutes() >= 1:
		minutes := int(math.Floor(dur.Minutes()))
		return fmt.Sprintf("%dm", minutes)
	default:
		return "<1m"
	}
}

// --- internal helpers ---

// printTable renders aligned columns for a list of items.
func printTable(w io.Writer, items []interface{}, columns []Column) error {
	if len(columns) == 0 {
		return nil
	}
	redacted := redactForOutput(items)
	if cast, ok := redacted.([]interface{}); ok {
		items = cast
	}

	headers := make([]string, len(columns))
	for i, col := range columns {
		headers[i] = strings.ToUpper(col.Header)
	}

	rows := make([][]string, len(items))
	for i, item := range items {
		row := make([]string, len(columns))
		for j, col := range columns {
			val := extractField(item, col.Field)
			row[j] = formatFieldValue(val, col.Format)
		}
		rows[i] = row
	}

	table := tablewriter.NewTable(
		w,
		tablewriter.WithPadding(tw.Padding{Left: tw.Empty, Right: "  ", Overwrite: true}),
		tablewriter.WithHeaderAlignment(tw.AlignLeft),
		tablewriter.WithRowAlignment(tw.AlignLeft),
		tablewriter.WithHeaderAutoFormat(tw.Off),
		tablewriter.WithRowAutoFormat(tw.Off),
		tablewriter.WithRenderer(renderer.NewBlueprint(tw.Rendition{
			Borders: tw.BorderNone,
			Symbols: tw.NewSymbols(tw.StyleNone),
			Settings: tw.Settings{
				Lines:      tw.LinesNone,
				Separators: tw.SeparatorsNone,
			},
		})),
		tablewriter.WithHeader(headers),
	)
	if err := table.Bulk(rows); err != nil {
		return err
	}
	if err := table.Render(); err != nil {
		return err
	}

	return nil
}

// extractList extracts a slice from data[listKey].
func extractList(data interface{}, listKey string) ([]interface{}, error) {
	m, ok := toStringMap(data)
	if !ok {
		return nil, fmt.Errorf("data is not a map, got %T", data)
	}

	val, exists := m[listKey]
	if !exists {
		return nil, nil
	}

	switch v := val.(type) {
	case []interface{}:
		return v, nil
	case []map[string]interface{}:
		result := make([]interface{}, len(v))
		for i, item := range v {
			result[i] = item
		}
		return result, nil
	default:
		return nil, fmt.Errorf("list key %q is not a slice, got %T", listKey, val)
	}
}

// toStringMap attempts to convert data to map[string]interface{}.
func toStringMap(data interface{}) (map[string]interface{}, bool) {
	switch v := data.(type) {
	case map[string]interface{}:
		return v, true
	default:
		// Try JSON round-trip for typed structs.
		b, err := json.Marshal(data)
		if err != nil {
			return nil, false
		}
		var m map[string]interface{}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, false
		}
		return m, true
	}
}

// formatFieldValue formats a raw value according to the format type.
func formatFieldValue(val interface{}, format string) string {
	switch format {
	case "age":
		s := formatValue(val)
		return formatAge(s)
	case "status":
		return formatValue(val)
	default:
		return formatValue(val)
	}
}

// formatValue converts an arbitrary value to its string representation.
func formatValue(val interface{}) string {
	if val == nil {
		return "<none>"
	}
	switch v := val.(type) {
	case string:
		if v == "" {
			return "<none>"
		}
		return v
	case float64:
		if v == math.Trunc(v) {
			return fmt.Sprintf("%d", int64(v))
		}
		return fmt.Sprintf("%g", v)
	case bool:
		if v {
			return "true"
		}
		return "false"
	case json.Number:
		return v.String()
	default:
		return fmt.Sprintf("%v", v)
	}
}

// columnsFromCustom generates a Column list from a comma-separated field string.
// The header is generated as the UPPER SPACE-SEPARATED version of the field name.
func columnsFromCustom(custom string) []Column {
	fields := strings.Split(custom, ",")
	columns := make([]Column, 0, len(fields))
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		columns = append(columns, Column{
			Field:  f,
			Header: fieldToHeader(f),
		})
	}
	return columns
}

// fieldToHeader converts a camelCase or dotted field path to an upper space-separated header.
// e.g. "spaceId" -> "SPACE ID", "quota.maxEnvironments" -> "QUOTA MAX ENVIRONMENTS"
func fieldToHeader(field string) string {
	var b strings.Builder
	for i, r := range field {
		if r == '.' {
			b.WriteRune(' ')
			continue
		}
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				prev := rune(field[i-1])
				if prev != '.' {
					b.WriteRune(' ')
				}
			}
			b.WriteRune(r)
		} else {
			b.WriteRune(r)
		}
	}
	return strings.ToUpper(b.String())
}

// redactForOutput returns a deep-copied redacted view for CLI rendering.
func redactForOutput(data interface{}) interface{} {
	if data == nil {
		return nil
	}
	copied, err := redact.CopyAndRedact(data, redact.Options{Scope: redact.ScopeDefault})
	if err != nil || copied == nil {
		return data
	}
	return copied
}

// writeJSON marshals data as indented JSON and writes it to w.
// 默认脱敏；仅当调用方经 WithPlaintextSensitiveValues() 显式声明时才跳过（story 137024826 §9）。
func writeJSON(w io.Writer, data interface{}, plaintextSensitiveValues bool) error {
	if !plaintextSensitiveValues {
		data = redactForOutput(data)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		return fmt.Errorf("encoding JSON: %w", err)
	}
	return nil
}

// writeYAML marshals data as YAML and writes it to w.
// 默认脱敏；仅当调用方经 WithPlaintextSensitiveValues() 显式声明时才跳过（story 137024826 §9）。
func writeYAML(w io.Writer, data interface{}, plaintextSensitiveValues bool) error {
	if !plaintextSensitiveValues {
		data = redactForOutput(data)
	}
	out, err := yaml.Marshal(data)
	if err != nil {
		return fmt.Errorf("encoding YAML: %w", err)
	}
	if _, err := w.Write(out); err != nil {
		return fmt.Errorf("writing YAML: %w", err)
	}
	return nil
}

// PaginationInfo holds pagination metadata extracted from an API list response.
type PaginationInfo struct {
	Page     int
	PageSize int
	Total    int
}

// extractPagination extracts pagination fields from a data map.
// It handles both camelCase ("pageSize") and snake_case ("page_size") variants.
func extractPagination(data interface{}) *PaginationInfo {
	m, ok := toStringMap(data)
	if !ok {
		return nil
	}

	info := &PaginationInfo{}

	if v, ok := toInt(m["page"]); ok {
		info.Page = v
	}
	if v, ok := toInt(m["total"]); ok {
		info.Total = v
	}
	// Try pageSize (camelCase, from JSON) then page_size (snake_case)
	if v, ok := toInt(m["pageSize"]); ok {
		info.PageSize = v
	} else if v, ok := toInt(m["page_size"]); ok {
		info.PageSize = v
	}

	if info.Total == 0 && info.Page == 0 {
		return nil
	}
	return info
}

// printPaginationSummary prints a pagination summary line after a table.
// Only prints when there are more items than shown (total > itemCount on this page).
func printPaginationSummary(w io.Writer, data interface{}, listKey string, itemCount int) {
	info := extractPagination(data)
	if info == nil || info.Total <= itemCount {
		return
	}

	page := info.Page
	if page < 1 {
		page = 1
	}
	pageSize := info.PageSize
	if pageSize < 1 {
		pageSize = itemCount
	}

	totalPages := (info.Total + pageSize - 1) / pageSize
	start := (page-1)*pageSize + 1
	end := start + itemCount - 1

	fmt.Fprintf(w, "\nShowing %d-%d of %d %s (page %d/%d)\n", start, end, info.Total, listKey, page, totalPages)
}

// toInt converts a JSON-decoded number to int.
func toInt(v interface{}) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	}
	return 0, false
}
