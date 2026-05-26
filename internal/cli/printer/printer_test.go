// Package printer provides package functionality.
package printer

import (
	"bytes"
	"encoding/json"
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
			"ticket_url": "https://tickets.example.com/ticket/6201",
		},
	}

	err := PrintDescribeMap(&buf, "Output Values", data, "outputValues")
	require.NoError(t, err)

	output := buf.String()
	assert.Contains(t, output, "Output Values:")
	assert.Contains(t, output, "cluster_id:")
	assert.Contains(t, output, "mysql-abc123")
	assert.Contains(t, output, "ticket_url:")
	assert.Contains(t, output, "https://tickets.example.com/ticket/6201")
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
