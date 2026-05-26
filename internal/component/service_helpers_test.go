// Package component provides package functionality.
package component

import (
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/pkg/depgraph"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
)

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

func TestGenerateComponentRef(t *testing.T) {
	if got := generateComponentRef("", "", nil); got != "component" {
		t.Errorf("empty base: %s", got)
	}
	if got := generateComponentRef("", "PROV_A", nil); got != "prov-a" {
		t.Errorf("provider base: %s", got)
	}
	if got := generateComponentRef("My_Type", "", nil); got != "my-type" {
		t.Errorf("type base: %s", got)
	}
	if got := generateComponentRef("svc", "", []string{"svc"}); got != "svc-1" {
		t.Errorf("suffix: %s", got)
	}
	if got := generateComponentRef("svc", "", []string{"svc", "svc-1"}); got != "svc-2" {
		t.Errorf("suffix2: %s", got)
	}
}

func TestToGRPCError(t *testing.T) {
	if err := toGRPCError(nil); err != nil {
		t.Fatalf("nil: %v", err)
	}
	cases := []struct {
		in   error
		code codes.Code
	}{
		{ErrTemplateNotFound, codes.NotFound},
		{ErrTemplateNameExists, codes.AlreadyExists},
		{ErrTemplateHasInstances, codes.FailedPrecondition},
		{ErrTemplateNameRequired, codes.InvalidArgument},
		{errors.New("other"), codes.Internal},
	}
	for _, tc := range cases {
		st, ok := status.FromError(toGRPCError(tc.in))
		if !ok || st.Code() != tc.code {
			t.Errorf("%v -> %v want %v", tc.in, st.Code(), tc.code)
		}
	}
}

func TestService_convertValidationErrors(t *testing.T) {
	s := NewService()
	err := s.convertValidationErrors(nil)
	if err != nil {
		t.Fatalf("empty: %v", err)
	}
	err = s.convertValidationErrors([]*depgraph.ValidationError{})
	if err != nil {
		t.Fatalf("empty slice: %v", err)
	}
	codesWant := []codes.Code{
		codes.FailedPrecondition, // cyclic
		codes.NotFound,           // required dep
		codes.FailedPrecondition, // dependents
		codes.InvalidArgument,    // ref syntax
		codes.InvalidArgument,    // ref node
		codes.Internal,           // default
	}
	graphErrs := []*depgraph.ValidationError{
		{Code: depgraph.ErrCodeCyclicDependency, Message: "c"},
		{Code: depgraph.ErrCodeRequiredDepNotFound, Message: "r"},
		{Code: depgraph.ErrCodeHasDependents, Message: "h"},
		{Code: depgraph.ErrCodeRefSyntaxError, Message: "s"},
		{Code: depgraph.ErrCodeRefNodeNotFound, Message: "n"},
		{Code: "UNKNOWN", Message: "x"},
	}
	for i, ge := range graphErrs {
		err := s.convertValidationErrors([]*depgraph.ValidationError{ge})
		st, _ := status.FromError(err)
		if st.Code() != codesWant[i] {
			t.Errorf("case %d: got %v want %v", i, st.Code(), codesWant[i])
		}
	}
}
