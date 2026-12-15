package template

import (
	"testing"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestInputPropertySchemas_ObjectForm(t *testing.T) {
	schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"url": map[string]any{"type": "string"},
		},
	}
	got := InputPropertySchemas(schema)
	if len(got) != 1 || got["url"] == nil {
		t.Fatalf("unexpected %v", got)
	}
	req := InputRequiredKeys(map[string]any{"required": []any{"url"}}, got)
	if !req["url"] {
		t.Fatal("expected url required")
	}
}

func TestListForComponent_EventFilter(t *testing.T) {
	r := NewRegistry()
	_ = r.Register(BuiltinHTTPTemplate())
	list := r.ListForComponent("mysql", model.HookEventAfterCreate)
	if len(list) != 1 || list[0].Name != "http-hook" {
		t.Fatalf("got %#v", list)
	}
	listNone := r.ListForComponent("mysql", "notAnEvent")
	if len(listNone) != 0 {
		t.Fatalf("expected empty, got %#v", listNone)
	}
}
