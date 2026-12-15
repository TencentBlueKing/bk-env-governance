// Package component provides package functionality.
package component

import (
	"errors"
	"strings"
	"testing"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

func TestBuildDesiredConfig_InvalidInputSchema(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{"host": "db.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	tpl := &model.ComponentTemplate{
		InputSchema: model.JSON(`not-a-json-schema`),
	}

	_, err = buildDesiredConfig(tpl, input)
	if err == nil {
		t.Fatal("expected error when InputSchema is invalid JSON")
	}
	if !errors.Is(err, ErrInputSchemaInvalid) {
		t.Fatalf("expected ErrInputSchemaInvalid, got: %v", err)
	}
}

func TestBuildDesiredConfig_ValidSchemaAppliesDefaultsAndValidates(t *testing.T) {
	input, err := structpb.NewStruct(map[string]any{"host": "db.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	tpl := &model.ComponentTemplate{
		InputSchema: model.JSON(`{
			"type":"object",
			"properties":{
				"host":{"type":"string"},
				"port":{"type":"integer","default":3306}
			},
			"required":["host"]
		}`),
	}

	got, err := buildDesiredConfig(tpl, input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(string(got), `"port":3306`) {
		t.Fatalf("expected default port applied, got: %s", got)
	}
}

func TestHasConfigChanged(t *testing.T) {
	if hasConfigChanged(nil, nil) {
		t.Error("both nil")
	}
	if !hasConfigChanged(nil, model.JSON(`{}`)) {
		t.Error("nil vs non-nil")
	}
	if !hasConfigChanged(model.JSON(`{}`), nil) {
		t.Error("non-nil vs nil")
	}
	if hasConfigChanged(model.JSON(`{"a":1}`), model.JSON(`{"a":1}`)) {
		t.Error("equal json")
	}
	if !hasConfigChanged(model.JSON(`{"a":1}`), model.JSON(`{"a":2}`)) {
		t.Error("different json")
	}
}

func TestHasConfigChanged_EquivalentJSON(t *testing.T) {
	if hasConfigChanged(
		model.JSON(`{"port":3306,"host":"db.example.com"}`),
		model.JSON(`{"host":"db.example.com","port":3306}`),
	) {
		t.Error("equivalent json should not be treated as changed")
	}
}
