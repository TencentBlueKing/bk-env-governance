// Package printer provides package functionality.
package printer

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mattn/go-runewidth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- New factory tests ---

func TestNew_TableFormat(t *testing.T) {
	p := New("table", "", nil)
	_, ok := p.(*TablePrinter)
	assert.True(t, ok, "expected TablePrinter for format 'table'")
}

func TestNew_JSONFormat(t *testing.T) {
	p := New("json", "", nil)
	_, ok := p.(*JSONPrinter)
	assert.True(t, ok, "expected JSONPrinter for format 'json'")
}

func TestNew_YAMLFormat(t *testing.T) {
	p := New("yaml", "", nil)
	_, ok := p.(*YAMLPrinter)
	assert.True(t, ok, "expected YAMLPrinter for format 'yaml'")
}

func TestNew_WideFormat(t *testing.T) {
	p := New("wide", "", nil)
	_, ok := p.(*TablePrinter)
	assert.True(t, ok, "expected TablePrinter for format 'wide'")
}

func TestNew_JSONPathFormat(t *testing.T) {
	p := New("jsonpath={.name}", "", nil)
	jp, ok := p.(*JSONPathPrinter)
	require.True(t, ok, "expected JSONPathPrinter for format 'jsonpath=...'")
	assert.Equal(t, "{.name}", jp.Expression)
}

func TestNew_DefaultFallback(t *testing.T) {
	p := New("unknown-format", "", nil)
	_, ok := p.(*TablePrinter)
	assert.True(t, ok, "expected TablePrinter as default fallback")
}

// --- TablePrinter tests ---

func TestTablePrinter_PrintList(t *testing.T) {
	var buf bytes.Buffer
	p := &TablePrinter{Writer: &buf}

	data := map[string]interface{}{
		"spaces": []interface{}{
			map[string]interface{}{"name": "dev", "status": "active"},
			map[string]interface{}{"name": "staging", "status": "inactive"},
		},
	}
	columns := []Column{
		{Field: "name", Header: "Name"},
		{Field: "status", Header: "Status"},
	}

	err := p.PrintList(data, "spaces", columns)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "NAME")
	assert.Contains(t, output, "STATUS")
	assert.Contains(t, output, "dev")
	assert.Contains(t, output, "staging")
	assert.Contains(t, output, "active")
	assert.Contains(t, output, "inactive")

	// Verify header is the first line
	lines := strings.Split(strings.TrimSpace(output), "\n")
	require.GreaterOrEqual(t, len(lines), 3, "expected header + 2 data rows")
	assert.Contains(t, lines[0], "NAME")
}

func TestTablePrinter_PrintList_Empty(t *testing.T) {
	var buf bytes.Buffer
	p := &TablePrinter{Writer: &buf}

	data := map[string]interface{}{
		"spaces": []interface{}{},
	}
	columns := []Column{
		{Field: "name", Header: "Name"},
	}

	err := p.PrintList(data, "spaces", columns)
	require.NoError(t, err)
	assert.Equal(t, "No resources found.\n", buf.String())
}

func TestTablePrinter_PrintList_MissingKey(t *testing.T) {
	var buf bytes.Buffer
	p := &TablePrinter{Writer: &buf}

	data := map[string]interface{}{}
	columns := []Column{
		{Field: "name", Header: "Name"},
	}

	err := p.PrintList(data, "spaces", columns)
	require.NoError(t, err)
	assert.Equal(t, "No resources found.\n", buf.String())
}

func TestTablePrinter_PrintList_InvalidData(t *testing.T) {
	var buf bytes.Buffer
	p := &TablePrinter{Writer: &buf}

	// Pass a non-map data type
	err := p.PrintList("not-a-map", "spaces", []Column{{Field: "name", Header: "Name"}})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "extracting list key")
}

func TestTablePrinter_PrintSingle(t *testing.T) {
	var buf bytes.Buffer
	p := &TablePrinter{Writer: &buf}

	data := map[string]interface{}{
		"name":   "production",
		"status": "active",
	}
	columns := []Column{
		{Field: "name", Header: "Name"},
		{Field: "status", Header: "Status"},
	}

	err := p.PrintSingle(data, columns)
	require.NoError(t, err)

	output := buf.String()
	lines := strings.Split(strings.TrimSpace(output), "\n")
	require.Equal(t, 2, len(lines), "expected header + 1 data row")
	assert.Contains(t, lines[0], "NAME")
	assert.Contains(t, lines[0], "STATUS")
	assert.Contains(t, lines[1], "production")
	assert.Contains(t, lines[1], "active")
}

// --- JSONPrinter tests ---

func TestJSONPrinter_PrintList(t *testing.T) {
	var buf bytes.Buffer
	p := &JSONPrinter{Writer: &buf}

	data := map[string]interface{}{
		"spaces": []interface{}{
			map[string]interface{}{"name": "dev"},
		},
	}

	err := p.PrintList(data, "spaces", nil)
	require.NoError(t, err)

	// Verify it is valid indented JSON
	output := buf.String()
	assert.Contains(t, output, "\"spaces\"")
	assert.Contains(t, output, "\"name\"")
	assert.Contains(t, output, "\"dev\"")

	// Verify indentation (two spaces)
	assert.Contains(t, output, "  ")

	// Verify it's valid JSON
	var parsed interface{}
	err = json.Unmarshal([]byte(output), &parsed)
	assert.NoError(t, err)
}

func TestJSONPrinter_PrintSingle(t *testing.T) {
	var buf bytes.Buffer
	p := &JSONPrinter{Writer: &buf}

	data := map[string]interface{}{
		"name":   "dev",
		"status": "active",
	}

	err := p.PrintSingle(data, nil)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(buf.Bytes(), &parsed)
	require.NoError(t, err)
	assert.Equal(t, "dev", parsed["name"])
	assert.Equal(t, "active", parsed["status"])
}

// --- YAMLPrinter tests ---

func TestYAMLPrinter_PrintList(t *testing.T) {
	var buf bytes.Buffer
	p := &YAMLPrinter{Writer: &buf}

	data := map[string]interface{}{
		"spaces": []interface{}{
			map[string]interface{}{"name": "dev"},
		},
	}

	err := p.PrintList(data, "spaces", nil)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "spaces:")
	assert.Contains(t, output, "name: dev")
}

func TestYAMLPrinter_PrintSingle(t *testing.T) {
	var buf bytes.Buffer
	p := &YAMLPrinter{Writer: &buf}

	data := map[string]interface{}{
		"name":   "prod",
		"status": "active",
	}

	err := p.PrintSingle(data, nil)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "name: prod")
	assert.Contains(t, output, "status: active")
}

// --- extractField tests ---

func TestExtractField_DottedPath(t *testing.T) {
	data := map[string]interface{}{
		"quota": map[string]interface{}{
			"maxEnvironments": float64(10),
		},
	}

	val := extractField(data, "quota.maxEnvironments")
	assert.Equal(t, float64(10), val)
}

func TestExtractField_TopLevelField(t *testing.T) {
	data := map[string]interface{}{
		"name": "my-space",
	}

	val := extractField(data, "name")
	assert.Equal(t, "my-space", val)
}

func TestExtractField_MissingPath(t *testing.T) {
	data := map[string]interface{}{
		"name": "my-space",
	}

	val := extractField(data, "nonexistent.path")
	assert.Nil(t, val)
}

func TestExtractField_MissingIntermediateKey(t *testing.T) {
	data := map[string]interface{}{
		"quota": map[string]interface{}{
			"maxEnvironments": float64(10),
		},
	}

	val := extractField(data, "quota.nonexistent")
	assert.Nil(t, val)
}

func TestExtractField_EmptyPath(t *testing.T) {
	data := map[string]interface{}{"name": "test"}
	val := extractField(data, "")
	assert.Equal(t, data, val)
}

func TestExtractField_NonMapData(t *testing.T) {
	val := extractField("just-a-string", "name")
	assert.Nil(t, val)
}

func TestExtractField_DeepNested(t *testing.T) {
	data := map[string]interface{}{
		"a": map[string]interface{}{
			"b": map[string]interface{}{
				"c": "deep-value",
			},
		},
	}

	val := extractField(data, "a.b.c")
	assert.Equal(t, "deep-value", val)
}

// --- formatAge tests ---

func TestFormatAge_LessThanOneMinute(t *testing.T) {
	ts := time.Now().Add(-30 * time.Second).Format(time.RFC3339)
	result := formatAge(ts)
	assert.Equal(t, "<1m", result)
}

func TestFormatAge_Minutes(t *testing.T) {
	ts := time.Now().Add(-5 * time.Minute).Format(time.RFC3339)
	result := formatAge(ts)
	assert.Equal(t, "5m", result)
}

func TestFormatAge_Hours(t *testing.T) {
	ts := time.Now().Add(-3 * time.Hour).Format(time.RFC3339)
	result := formatAge(ts)
	assert.Equal(t, "3h", result)
}

func TestFormatAge_Days(t *testing.T) {
	ts := time.Now().Add(-48 * time.Hour).Format(time.RFC3339)
	result := formatAge(ts)
	assert.Equal(t, "2d", result)
}

func TestFormatAge_Years(t *testing.T) {
	ts := time.Now().Add(-400 * 24 * time.Hour).Format(time.RFC3339)
	result := formatAge(ts)
	assert.Equal(t, "1y", result)
}

func TestFormatAge_EmptyString(t *testing.T) {
	result := formatAge("")
	assert.Equal(t, "<unknown>", result)
}

func TestFormatAge_InvalidTimestamp(t *testing.T) {
	result := formatAge("not-a-timestamp")
	assert.Equal(t, "not-a-timestamp", result)
}

func TestFormatAge_FutureTimestamp(t *testing.T) {
	// formatAge takes absolute duration, so future timestamps should still work
	// Use a large enough offset to avoid rounding issues with math.Floor
	ts := time.Now().Add(3*time.Hour + 30*time.Minute).Format(time.RFC3339)
	result := formatAge(ts)
	assert.Equal(t, "3h", result)
}

func TestFormatAge_RFC3339Nano(t *testing.T) {
	ts := time.Now().Add(-10 * time.Minute).Format(time.RFC3339Nano)
	result := formatAge(ts)
	assert.Equal(t, "10m", result)
}

// --- Custom columns tests ---

func TestCustomColumns_TablePrinter(t *testing.T) {
	var buf bytes.Buffer
	p := &TablePrinter{Writer: &buf, CustomColumns: "name,status"}

	data := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{"name": "space-1", "status": "active", "id": "123"},
		},
	}

	// Default columns are ignored when custom columns are set
	defaultColumns := []Column{
		{Field: "id", Header: "ID"},
		{Field: "name", Header: "Name"},
	}

	err := p.PrintList(data, "items", defaultColumns)
	require.NoError(t, err)

	output := buf.String()
	// Custom columns should generate headers from field names
	assert.Contains(t, output, "NAME")
	assert.Contains(t, output, "STATUS")
	assert.Contains(t, output, "space-1")
	assert.Contains(t, output, "active")
}

func TestColumnsFromCustom(t *testing.T) {
	cols := columnsFromCustom("name,status,spaceId")
	require.Equal(t, 3, len(cols))

	assert.Equal(t, "name", cols[0].Field)
	assert.Equal(t, "NAME", cols[0].Header)

	assert.Equal(t, "status", cols[1].Field)
	assert.Equal(t, "STATUS", cols[1].Header)

	assert.Equal(t, "spaceId", cols[2].Field)
	assert.Equal(t, "SPACE ID", cols[2].Header)
}

func TestColumnsFromCustom_EmptyFields(t *testing.T) {
	cols := columnsFromCustom("name,,status, ,")
	require.Equal(t, 2, len(cols))
	assert.Equal(t, "name", cols[0].Field)
	assert.Equal(t, "status", cols[1].Field)
}

func TestFieldToHeader(t *testing.T) {
	tests := []struct {
		field    string
		expected string
	}{
		{"name", "NAME"},
		{"spaceId", "SPACE ID"},
		{"quota.maxEnvironments", "QUOTA MAX ENVIRONMENTS"},
		{"createdAt", "CREATED AT"},
		{"id", "ID"},
	}

	for _, tt := range tests {
		t.Run(tt.field, func(t *testing.T) {
			result := fieldToHeader(tt.field)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// --- PrintDescribe tests ---

func TestPrintDescribe(t *testing.T) {
	var buf bytes.Buffer

	data := map[string]interface{}{
		"name":      "my-space",
		"spaceId":   "12345",
		"status":    "active",
		"createdAt": time.Now().Add(-2 * time.Hour).Format(time.RFC3339),
	}

	sections := []DescribeSection{
		{
			Title: "Metadata",
			Fields: []DescribeField{
				{Label: "Name", Field: "name"},
				{Label: "Space ID", Field: "spaceId"},
			},
		},
		{
			Title: "Status",
			Fields: []DescribeField{
				{Label: "Status", Field: "status", Format: "status"},
				{Label: "Age", Field: "createdAt", Format: "age"},
			},
		},
	}

	err := PrintDescribe(&buf, data, sections)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "Metadata:")
	assert.Contains(t, output, "Name:")
	assert.Contains(t, output, "my-space")
	assert.Contains(t, output, "Space ID:")
	assert.Contains(t, output, "12345")
	assert.Contains(t, output, "Status:")
	assert.Contains(t, output, "active")
	assert.Contains(t, output, "Age:")
	assert.Contains(t, output, "2h")

	// Verify indentation for sections with titles
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.Contains(line, "Name:") && !strings.HasPrefix(line, "Metadata") {
			assert.True(t, strings.HasPrefix(line, "  "), "expected indentation for fields under titled section")
		}
	}
}

func TestPrintDescribe_NoTitle(t *testing.T) {
	var buf bytes.Buffer

	data := map[string]interface{}{
		"name": "test",
	}

	sections := []DescribeSection{
		{
			Title: "",
			Fields: []DescribeField{
				{Label: "Name", Field: "name"},
			},
		},
	}

	err := PrintDescribe(&buf, data, sections)
	require.NoError(t, err)

	output := buf.String()
	// Without a title, there should be no indentation
	assert.Contains(t, output, "Name:")
	assert.Contains(t, output, "test")
	assert.False(t, strings.HasPrefix(output, "  "), "expected no indentation without section title")
}

func TestPrintDescribe_MissingField(t *testing.T) {
	var buf bytes.Buffer

	data := map[string]interface{}{
		"name": "test",
	}

	sections := []DescribeSection{
		{
			Fields: []DescribeField{
				{Label: "Name", Field: "name"},
				{Label: "Missing", Field: "nonexistent"},
			},
		},
	}

	err := PrintDescribe(&buf, data, sections)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "test")
	assert.Contains(t, output, "<none>")
}

func TestPrintDescribe_NilWriter(t *testing.T) {
	// When writer is nil, PrintDescribe should fall back to os.Stdout
	// We just verify it doesn't panic
	data := map[string]interface{}{"name": "test"}
	sections := []DescribeSection{
		{Fields: []DescribeField{{Label: "Name", Field: "name"}}},
	}
	err := PrintDescribe(nil, data, sections)
	assert.NoError(t, err)
}

// --- formatValue tests ---

func TestFormatValue(t *testing.T) {
	assert.Equal(t, "<none>", formatValue(nil))
	assert.Equal(t, "<none>", formatValue(""))
	assert.Equal(t, "hello", formatValue("hello"))
	assert.Equal(t, "42", formatValue(float64(42)))
	assert.Equal(t, "3.14", formatValue(float64(3.14)))
	assert.Equal(t, "true", formatValue(true))
	assert.Equal(t, "false", formatValue(false))
}

// --- JSONPathPrinter tests ---

func TestJSONPathPrinter_PrintSingle(t *testing.T) {
	var buf bytes.Buffer
	p := &JSONPathPrinter{Writer: &buf, Expression: "{.name}"}

	data := map[string]interface{}{
		"name": "my-space",
	}

	err := p.PrintSingle(data, nil)
	require.NoError(t, err)
	assert.Equal(t, "my-space\n", buf.String())
}

func TestJSONPathPrinter_DottedExpression(t *testing.T) {
	var buf bytes.Buffer
	p := &JSONPathPrinter{Writer: &buf, Expression: "{.quota.maxEnvironments}"}

	data := map[string]interface{}{
		"quota": map[string]interface{}{
			"maxEnvironments": float64(10),
		},
	}

	err := p.PrintSingle(data, nil)
	require.NoError(t, err)
	assert.Equal(t, "10\n", buf.String())
}

// --- Table output alignment test ---

func TestTablePrinter_ColumnAlignment(t *testing.T) {
	var buf bytes.Buffer
	p := &TablePrinter{Writer: &buf}

	data := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{"name": "short", "description": "a"},
			map[string]interface{}{"name": "a-very-long-name", "description": "b"},
		},
	}
	columns := []Column{
		{Field: "name", Header: "Name"},
		{Field: "description", Header: "Desc"},
	}

	err := p.PrintList(data, "items", columns)
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Equal(t, 3, len(lines))

	// All lines should have the same column start position for the second column
	// Find position of "DESC" in header
	descPos := strings.Index(lines[0], "DESC")
	require.Greater(t, descPos, 0)

	// Second column should start at the same position in data rows
	for _, line := range lines[1:] {
		// The second column value should be at or near the same position
		assert.True(t, len(line) > descPos, "line too short for column alignment")
	}
}

func TestTablePrinter_ColumnAlignment_WithWideCharacters(t *testing.T) {
	var buf bytes.Buffer
	p := &TablePrinter{Writer: &buf}

	data := map[string]interface{}{
		"items": []interface{}{
			map[string]interface{}{"name": "dev-space", "displayName": "Development Space", "status": "active"},
			map[string]interface{}{"name": "dbm-mysql-test", "displayName": "DBM MySQL 测试空间", "status": "active"},
		},
	}
	columns := []Column{
		{Field: "name", Header: "Name"},
		{Field: "displayName", Header: "Display Name"},
		{Field: "status", Header: "Status"},
	}

	err := p.PrintList(data, "items", columns)
	require.NoError(t, err)

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	require.Equal(t, 3, len(lines))

	statusPos := visibleColumnStart(t, lines[0], "STATUS")
	assert.Equal(t, statusPos, visibleColumnStart(t, lines[1], "active"))
	assert.Equal(t, statusPos, visibleColumnStart(t, lines[2], "active"))
}

func TestTablePrinter_PrintList_PaginationSummary(t *testing.T) {
	var buf bytes.Buffer
	p := &TablePrinter{Writer: &buf}

	data := map[string]interface{}{
		"spaces": []interface{}{
			map[string]interface{}{"name": "sp-a", "status": "active"},
			map[string]interface{}{"name": "sp-b", "status": "disabled"},
		},
		"page":     2,
		"pageSize": 2,
		"total":    5,
	}
	columns := []Column{
		{Field: "name", Header: "Name"},
		{Field: "status", Header: "Status"},
	}

	err := p.PrintList(data, "spaces", columns)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "Showing 3-4 of 5 spaces (page 2/3)")
}

func visibleColumnStart(t *testing.T, line, token string) int {
	t.Helper()

	idx := strings.Index(line, token)
	require.GreaterOrEqual(t, idx, 0, "token %q not found in line %q", token, line)
	return runewidth.StringWidth(line[:idx])
}

// --- Additional coverage: JSONPathPrinter missing path ---

func TestJSONPathPrinter_MissingPath(t *testing.T) {
	var buf bytes.Buffer
	p := &JSONPathPrinter{Writer: &buf, Expression: "{.nonexistent}"}

	data := map[string]interface{}{"name": "test"}

	err := p.PrintSingle(data, nil)
	require.NoError(t, err)
	assert.Equal(t, "<none>\n", buf.String())
}

// --- Additional coverage: formatValue with json.Number ---

func TestFormatValue_JSONNumber(t *testing.T) {
	assert.Equal(t, "42", formatValue(json.Number("42")))
	assert.Equal(t, "3.14", formatValue(json.Number("3.14")))
}

// --- Additional coverage: extractList non-slice value ---

func TestExtractList_NonSliceValue(t *testing.T) {
	data := map[string]interface{}{
		"spaces": "not-a-slice",
	}
	items, err := extractList(data, "spaces")
	assert.Error(t, err)
	assert.Nil(t, items)
	assert.Contains(t, err.Error(), "is not a slice")
}

// --- Additional coverage: toStringMap with struct via JSON round-trip ---

func TestToStringMap_Struct(t *testing.T) {
	type sample struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	s := sample{Name: "test", Status: "active"}
	m, ok := toStringMap(s)
	assert.True(t, ok)
	assert.Equal(t, "test", m["name"])
	assert.Equal(t, "active", m["status"])
}

func TestToStringMap_NonMarshallable(t *testing.T) {
	// func type cannot be JSON marshaled
	m, ok := toStringMap(func() {})
	assert.False(t, ok)
	assert.Nil(t, m)
}

// --- Additional coverage: PrintDescribe multiple untitled sections ---

func TestPrintDescribeMap_RendersOutputValues(t *testing.T) {
	var buf bytes.Buffer

	data := map[string]interface{}{
		"name": "test-component",
		"outputValues": map[string]interface{}{
			"cluster_id": "mysql-abc123",
			"domain":     "mysql-abc123.dbm.local",
			"port":       float64(3306),
			"ticket_id":  "6201",
			"ticket_url": "https://dbm.example.com/ticket/6201",
		},
	}

	err := PrintDescribeMap(&buf, "Output Values", data, "outputValues")
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "Output Values:")
	assert.Contains(t, output, "cluster_id:")
	assert.Contains(t, output, "mysql-abc123")
	assert.Contains(t, output, "ticket_url:")
	assert.Contains(t, output, "https://dbm.example.com/ticket/6201")
	assert.Contains(t, output, "port:")
	assert.Contains(t, output, "3306")
}

func TestPrintDescribeMap_SkipsEmptyMap(t *testing.T) {
	var buf bytes.Buffer

	data := map[string]interface{}{
		"name":         "test-component",
		"outputValues": map[string]interface{}{},
	}

	err := PrintDescribeMap(&buf, "Output Values", data, "outputValues")
	require.NoError(t, err)
	assert.Empty(t, buf.String())
}

func TestPrintDescribeMap_SkipsMissingField(t *testing.T) {
	var buf bytes.Buffer

	data := map[string]interface{}{
		"name": "test-component",
	}

	err := PrintDescribeMap(&buf, "Output Values", data, "outputValues")
	require.NoError(t, err)
	assert.Empty(t, buf.String())
}

func TestPrintDescribeMap_KeysSortedAlphabetically(t *testing.T) {
	var buf bytes.Buffer

	data := map[string]interface{}{
		"outputValues": map[string]interface{}{
			"zebra": "z",
			"alpha": "a",
			"mike":  "m",
		},
	}

	err := PrintDescribeMap(&buf, "Output", data, "outputValues")
	require.NoError(t, err)

	output := buf.String()
	alphaIdx := strings.Index(output, "alpha:")
	mikeIdx := strings.Index(output, "mike:")
	zebraIdx := strings.Index(output, "zebra:")
	assert.True(t, alphaIdx < mikeIdx, "alpha should come before mike")
	assert.True(t, mikeIdx < zebraIdx, "mike should come before zebra")
}

func TestPrintDescribe_MultipleUntitledSections(t *testing.T) {
	var buf bytes.Buffer

	data := map[string]interface{}{
		"name":   "test",
		"status": "active",
		"owner":  "admin",
	}

	sections := []DescribeSection{
		{
			Title: "",
			Fields: []DescribeField{
				{Label: "Name", Field: "name"},
			},
		},
		{
			Title: "",
			Fields: []DescribeField{
				{Label: "Status", Field: "status"},
				{Label: "Owner", Field: "owner"},
			},
		},
	}

	err := PrintDescribe(&buf, data, sections)
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "test")
	assert.Contains(t, output, "active")
	assert.Contains(t, output, "admin")
	// No indentation for untitled sections
	for _, line := range strings.Split(output, "\n") {
		if line == "" {
			continue
		}
		assert.False(t, strings.HasPrefix(line, "  "), "untitled section should not be indented: %q", line)
	}
}

// --- Story 137024826：既有脱敏调用点回归护栏（T002） ---

// redactionBaselineData 构造含 password / token / apiKey 三类敏感键的公共数据。
func redactionBaselineData() map[string]interface{} {
	return map[string]interface{}{
		"name":     "demo",
		"password": "P@ssw0rd",
		"token":    "tk-123456",
		"apiKey":   "ak-abcdef",
	}
}

// TestPrinter_ExistingRedactionCallsites_Baseline 固化 printer 既有 4 处脱敏调用点的行为。
func TestPrinter_ExistingRedactionCallsites_Baseline(t *testing.T) {
	// 测试场景：PrintDescribe / PrintDescribeMap / TablePrinter.PrintSingle / JSONPathPrinter.PrintSingle
	//           四条打印路径对敏感键一律输出 ******。
	// 前置条件：同一份含 password / token / apiKey 的数据。
	// 预期结果：四条路径输出均为 ******，且不含任何明文敏感值（本 story 不得改变该行为）。
	sensitiveValues := []string{"P@ssw0rd", "tk-123456", "ak-abcdef"}

	t.Run("PrintDescribe", func(t *testing.T) {
		var buf bytes.Buffer
		sections := []DescribeSection{
			{
				Title: "Credentials",
				Fields: []DescribeField{
					{Label: "Password", Field: "password"},
					{Label: "Token", Field: "token"},
					{Label: "Api Key", Field: "apiKey"},
				},
			},
		}

		require.NoError(t, PrintDescribe(&buf, redactionBaselineData(), sections))

		output := buf.String()
		assert.Equal(t, 3, strings.Count(output, "******"))
		for _, v := range sensitiveValues {
			assert.NotContains(t, output, v)
		}
	})

	t.Run("PrintDescribeMap", func(t *testing.T) {
		var buf bytes.Buffer
		data := map[string]interface{}{"outputValues": redactionBaselineData()}

		require.NoError(t, PrintDescribeMap(&buf, "Output Values", data, "outputValues"))

		output := buf.String()
		assert.Equal(t, 3, strings.Count(output, "******"))
		for _, v := range sensitiveValues {
			assert.NotContains(t, output, v)
		}
	})

	t.Run("TablePrinter.PrintSingle", func(t *testing.T) {
		var buf bytes.Buffer
		p := &TablePrinter{Writer: &buf}
		columns := []Column{
			{Field: "password", Header: "PASSWORD"},
			{Field: "token", Header: "TOKEN"},
			{Field: "apiKey", Header: "API KEY"},
		}

		require.NoError(t, p.PrintSingle(redactionBaselineData(), columns))

		output := buf.String()
		assert.Equal(t, 3, strings.Count(output, "******"))
		for _, v := range sensitiveValues {
			assert.NotContains(t, output, v)
		}
	})

	t.Run("JSONPathPrinter.PrintSingle", func(t *testing.T) {
		var buf bytes.Buffer
		p := &JSONPathPrinter{Writer: &buf, Expression: "password"}

		require.NoError(t, p.PrintSingle(redactionBaselineData(), nil))

		assert.Equal(t, "******\n", buf.String())
	})
}

// --- Story 137024826：脱敏例外的双向断言（T019） ---

// assertPlaintextSensitiveValues 断言输出含敏感值原值且不含掩码。
func assertPlaintextSensitiveValues(t *testing.T, output string) {
	t.Helper()

	assert.Contains(t, output, "P@ssw0rd")
	assert.Contains(t, output, "tk-123456")
	assert.NotContains(t, output, "******")
}

// assertRedactedSensitiveValues 断言输出为掩码且不含任何敏感值原值。
func assertRedactedSensitiveValues(t *testing.T, output string) {
	t.Helper()

	assert.Contains(t, output, "******")
	assert.NotContains(t, output, "P@ssw0rd")
	assert.NotContains(t, output, "tk-123456")
	assert.NotContains(t, output, "ak-abcdef")
}

// TestPrinter_PlaintextSensitiveValuesOption 验证 json / yaml 在显式声明后输出敏感值原值。
func TestPrinter_PlaintextSensitiveValuesOption(t *testing.T) {
	// 测试场景：以 WithPlaintextSensitiveValues() 构造 json / yaml Printer。
	// 前置条件：同一份含 password / token / apiKey 的数据。
	// 预期结果：两种格式均输出敏感值原值，输出中不含 ****** 掩码。
	formats := []string{FormatJSON, FormatYAML}

	for _, format := range formats {
		t.Run(format, func(t *testing.T) {
			t.Run("PrintSingle", func(t *testing.T) {
				var buf bytes.Buffer
				p := New(format, "", &buf, WithPlaintextSensitiveValues())

				require.NoError(t, p.PrintSingle(redactionBaselineData(), nil))
				assertPlaintextSensitiveValues(t, buf.String())
			})

			t.Run("PrintList", func(t *testing.T) {
				var buf bytes.Buffer
				p := New(format, "", &buf, WithPlaintextSensitiveValues())
				data := map[string]interface{}{
					"items": []interface{}{redactionBaselineData()},
				}

				require.NoError(t, p.PrintList(data, "items", nil))
				assertPlaintextSensitiveValues(t, buf.String())
			})
		})
	}
}

// TestPrinter_DefaultAndOtherPathsStillRedact 验证默认构造与其他打印路径一律仍脱敏。
func TestPrinter_DefaultAndOtherPathsStillRedact(t *testing.T) {
	// 测试场景：默认构造的 json / yaml、零值直接构造、table 与 jsonpath（即使传入 Option）、describe 入口。
	// 前置条件：同一份含 password / token / apiKey 的数据。
	// 预期结果：全部路径输出 ****** 且不含任何敏感值原值（SEC-2 / SEC-3 / SEC-5）。
	t.Run("New 默认构造仍脱敏", func(t *testing.T) {
		for _, format := range []string{FormatJSON, FormatYAML} {
			t.Run(format, func(t *testing.T) {
				var buf bytes.Buffer
				p := New(format, "", &buf)

				require.NoError(t, p.PrintSingle(redactionBaselineData(), nil))
				assertRedactedSensitiveValues(t, buf.String())
			})
		}
	})

	t.Run("零值直接构造仍脱敏", func(t *testing.T) {
		var jsonBuf bytes.Buffer
		require.NoError(t, (&JSONPrinter{Writer: &jsonBuf}).PrintSingle(redactionBaselineData(), nil))
		assertRedactedSensitiveValues(t, jsonBuf.String())

		var yamlBuf bytes.Buffer
		require.NoError(t, (&YAMLPrinter{Writer: &yamlBuf}).PrintSingle(redactionBaselineData(), nil))
		assertRedactedSensitiveValues(t, yamlBuf.String())
	})

	t.Run("table 不接受该 Option", func(t *testing.T) {
		var buf bytes.Buffer
		p := New(FormatTable, "", &buf, WithPlaintextSensitiveValues())
		columns := []Column{
			{Field: "password", Header: "PASSWORD"},
			{Field: "token", Header: "TOKEN"},
		}

		require.NoError(t, p.PrintSingle(redactionBaselineData(), columns))
		assertRedactedSensitiveValues(t, buf.String())
	})

	t.Run("jsonpath 不接受该 Option", func(t *testing.T) {
		var buf bytes.Buffer
		p := New("jsonpath=password", "", &buf, WithPlaintextSensitiveValues())

		require.NoError(t, p.PrintSingle(redactionBaselineData(), nil))
		assert.Equal(t, "******\n", buf.String())
	})

	t.Run("describe 入口仍脱敏", func(t *testing.T) {
		var buf bytes.Buffer
		sections := []DescribeSection{
			{
				Title: "Credentials",
				Fields: []DescribeField{
					{Label: "Password", Field: "password"},
					{Label: "Token", Field: "token"},
				},
			},
		}

		require.NoError(t, PrintDescribe(&buf, redactionBaselineData(), sections))
		assertRedactedSensitiveValues(t, buf.String())

		var mapBuf bytes.Buffer
		data := map[string]interface{}{"outputValues": redactionBaselineData()}
		require.NoError(t, PrintDescribeMap(&mapBuf, "Output Values", data, "outputValues"))
		assertRedactedSensitiveValues(t, mapBuf.String())
	})
}

// --- Story 137024826：脱敏例外调用点的防退化守卫（validate-fix M-3） ---

// cliPackageRoot 为 internal/cli/ 相对本测试文件所在目录（internal/cli/printer/）的路径。
const cliPackageRoot = ".."

// plaintextOptionCallSites 扫描 root 下的全部 Go 源码，返回调用
// printer.WithPlaintextSensitiveValues() 的**文件**路径集合（相对 root，去重后排序）。
// 守卫关心的是「哪些文件可以使用该 Option」，同一文件内的调用次数不纳入断言。
//
// 采用 go/parser + AST 而非文本匹配：注释、文档与字符串里提到该函数名的地方不是调用点，
// 只有真实的 selector 调用表达式才计入。
func plaintextOptionCallSites(t *testing.T, root string) []string {
	t.Helper()

	fset := token.NewFileSet()
	files := make(map[string]struct{})

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}

		file, parseErr := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		require.NoError(t, parseErr, "解析 %s 失败", path)

		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != "printer" || sel.Sel.Name != "WithPlaintextSensitiveValues" {
				return true
			}

			rel, relErr := filepath.Rel(root, path)
			require.NoError(t, relErr)
			files[filepath.ToSlash(rel)] = struct{}{}
			return true
		})
		return nil
	})
	require.NoError(t, err)

	sites := make([]string, 0, len(files))
	for file := range files {
		sites = append(sites, file)
	}
	sort.Strings(sites)
	return sites
}

// TestPrinter_PlaintextSensitiveValuesCallSitesAreConfined 守卫脱敏例外的调用点集合。
func TestPrinter_PlaintextSensitiveValuesCallSitesAreConfined(t *testing.T) {
	// 测试场景：扫描 internal/cli/ 下全部 Go 源码中 printer.WithPlaintextSensitiveValues() 的调用点。
	// 前置条件：spec §9.4 的 waiver 边界只授权 `bkenv get env` 的组件展开路径使用该 Option。
	// 预期结果：调用点集合恰好等于下方允许清单。
	//
	// 本用例是**常驻回归守卫**：任何新增调用点都会让它变红，从而强制新增的使用重新走安全评审。
	// 若确有必要扩大使用范围，必须先完成安全评审并同步修订 spec §9.4、internal/cli/AGENTS.md
	// 的 waiver 边界，再更新本清单 —— 不得为了让测试变绿而直接往清单里加文件。
	want := []string{
		// 唯一被授权的生产调用点：get env 的组件展开路径（单条 / 列表 + --with-components）
		"cmd/environments/get.go",
		// waiver 证据用例：验证该 Option 只对 json / yaml 生效、table 仍脱敏
		"cmdutil/printing_test.go",
	}

	assert.Equal(t, want, plaintextOptionCallSites(t, cliPackageRoot),
		"printer.WithPlaintextSensitiveValues() 的调用点超出 waiver 授权范围")
}

// TestPlaintextOptionCallSites_DetectsNewCallSite 验证上述守卫确实能捕捉新增调用点。
func TestPlaintextOptionCallSites_DetectsNewCallSite(t *testing.T) {
	// 测试场景：在临时目录中构造一个新增调用点的源文件，再用同一扫描器扫描。
	// 前置条件：文件里既有真实调用，也有仅在注释中出现的同名函数（不应被计入）。
	// 预期结果：扫描器只报出真实调用所在文件，证明守卫具备检测能力而非空断言。
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "cmd", "widgets"), 0o750))

	source := `package widgets

import "github.com/Tencent/bk-env-governance/internal/cli/printer"

// 注释中提到 printer.WithPlaintextSensitiveValues() 不应被计入调用点。
func newPrinter(w io.Writer) printer.Printer {
	return printer.New("json", "", w, printer.WithPlaintextSensitiveValues())
}
`
	require.NoError(t, os.WriteFile(filepath.Join(root, "cmd", "widgets", "get.go"), []byte(source), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "clean.go"), []byte("package clean\n"), 0o600))

	assert.Equal(t, []string{"cmd/widgets/get.go"}, plaintextOptionCallSites(t, root),
		"守卫必须能捕捉新增的 printer.WithPlaintextSensitiveValues() 调用点")
}
