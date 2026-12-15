package executor

import (
	"net/http"
	"testing"
)

func TestApplyRequestHeaders_map(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	applyRequestHeaders(req, map[string]any{"X-A": "1", "X-B": 2})
	if req.Header.Get("X-A") != "1" || req.Header.Get("X-B") != "2" {
		t.Fatalf("headers: %#v", req.Header)
	}
}

func TestApplyRequestHeaders_arrayRows(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "http://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	applyRequestHeaders(req, []any{
		map[string]any{"key": "X-Token", "value": "abc"},
		map[string]any{"name": "Y", "value": "z"},
		map[string]any{"key": "", "value": "skip"},
	})
	if req.Header.Get("X-Token") != "abc" || req.Header.Get("Y") != "z" {
		t.Fatalf("headers: %#v", req.Header)
	}
}
