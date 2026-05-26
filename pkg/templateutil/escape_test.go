// Package templateutil provides package functionality.
package templateutil

import "testing"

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
