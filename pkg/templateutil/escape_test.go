// Package templateutil provides package functionality.
package templateutil

import (
	"reflect"
	"testing"
)

func TestEscapeTemplateDelimiters_RecursesIntoSlices(t *testing.T) {
	input := map[string]any{
		"config": []any{
			map[string]any{
				"content": "{{ .bkenv_test_clb.private_ipv4_address }}",
				"route":   "0-0-0",
			},
		},
	}

	result := EscapeTemplateDelimiters(input)

	config, ok := result["config"].([]any)
	if !ok {
		t.Fatalf("expected config to remain a slice, got %T", result["config"])
	}

	record, ok := config[0].(map[string]any)
	if !ok {
		t.Fatalf("expected config[0] to be a map, got %T", config[0])
	}

	got, ok := record["content"].(string)
	if !ok {
		t.Fatalf("expected content to be a string, got %T", record["content"])
	}

	want := `\{\{ .bkenv_test_clb.private_ipv4_address \}\}`
	if got != want {
		t.Fatalf("expected escaped content %q, got %q", want, got)
	}
}

func TestUnescapeTemplateDelimiters_RecursesIntoSlices(t *testing.T) {
	input := map[string]any{
		"config": []any{
			map[string]any{
				"content": `\{\{ .bkenv_test_clb.private_ipv4_address \}\}`,
				"route":   "0-0-0",
			},
		},
	}

	result := UnescapeTemplateDelimiters(input)

	config, ok := result["config"].([]any)
	if !ok {
		t.Fatalf("expected config to remain a slice, got %T", result["config"])
	}

	record, ok := config[0].(map[string]any)
	if !ok {
		t.Fatalf("expected config[0] to be a map, got %T", config[0])
	}

	got, ok := record["content"].(string)
	if !ok {
		t.Fatalf("expected content to be a string, got %T", record["content"])
	}

	want := "{{ .bkenv_test_clb.private_ipv4_address }}"
	if got != want {
		t.Fatalf("expected unescaped content %q, got %q", want, got)
	}
}

// TestEscapeTemplateDelimiters_CoversStringMapsAndStringSlices 覆盖 params 中的
// map[string]string（context）与 []string：内存态不被编排引擎扫描，但经引擎
// 持久化 JSON 往返后会退化成 map[string]any / []any，必须同等转义。
func TestEscapeTemplateDelimiters_CoversStringMapsAndStringSlices(t *testing.T) {
	input := map[string]any{
		"context": map[string]string{
			"username":  "admin",
			"tpl_field": "{{ .mysql.host }}",
		},
		"refs": []string{"plain", "{{ .redis.port }}"},
	}

	result := EscapeTemplateDelimiters(input)

	gotContext, ok := result["context"].(map[string]string)
	if !ok {
		t.Fatalf("expected context to remain map[string]string, got %T", result["context"])
	}
	wantContext := map[string]string{
		"username":  "admin",
		"tpl_field": `\{\{ .mysql.host \}\}`,
	}
	if !reflect.DeepEqual(gotContext, wantContext) {
		t.Fatalf("expected escaped context %v, got %v", wantContext, gotContext)
	}

	gotRefs, ok := result["refs"].([]string)
	if !ok {
		t.Fatalf("expected refs to remain []string, got %T", result["refs"])
	}
	wantRefs := []string{"plain", `\{\{ .redis.port \}\}`}
	if !reflect.DeepEqual(gotRefs, wantRefs) {
		t.Fatalf("expected escaped refs %v, got %v", wantRefs, gotRefs)
	}
}
