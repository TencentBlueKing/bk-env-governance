// Package component provides package functionality.
package component

import (
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Tencent/bk-env-governance/pkg/depgraph"
)

func TestErrorCode(t *testing.T) {
	if ErrorCode(nil) != "" {
		t.Errorf("nil -> %q", ErrorCode(nil))
	}
	// ErrorCode 仅当 msg[3]、msg[7] 均为 '-' 时截取前 11 位；CMP-NF-001 不满足，走默认分支
	if got := ErrorCode(ErrTemplateNotFound); got != "CMP-INT-001" {
		t.Errorf("NF sentinel: %q", got)
	}
	if got := ErrorCode(ErrTemplateNameRequired); got != "CMP-VAL-001" {
		t.Errorf("VAL sentinel: %q", got)
	}
	if got := ErrorCode(errors.New("CMP-VAL-001: x")); got != "CMP-VAL-001" {
		t.Errorf("wrapped style: %q", got)
	}
	if got := ErrorCode(errors.New("short")); got != "CMP-INT-001" {
		t.Errorf("fallback: %q", got)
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
		{ErrInstanceNameExists, codes.AlreadyExists},
		{ErrSpaceScopedNameExists, codes.AlreadyExists},
		{ErrTemplateHasInstances, codes.FailedPrecondition},
		{ErrTemplateNameRequired, codes.InvalidArgument},
		{ErrDependencyComponentIDRequired, codes.InvalidArgument},
		{ErrInputConfigInvalid, codes.InvalidArgument},
		{fmt.Errorf("%w: missing required property 'host'", ErrInputConfigInvalid), codes.InvalidArgument},
		{ErrInputSchemaInvalid, codes.InvalidArgument},
		{fmt.Errorf("%w: invalid character", ErrInputSchemaInvalid), codes.InvalidArgument},
		// ErrCustomAttributesInvalid：sentinel 本身及 %w 包装均映射到 InvalidArgument
		{ErrCustomAttributesInvalid, codes.InvalidArgument},
		{fmt.Errorf("%w: 条数超过 20", ErrCustomAttributesInvalid), codes.InvalidArgument},
		{errors.New("other"), codes.Internal},
	}
	for _, tc := range cases {
		st, ok := status.FromError(toGRPCError(tc.in))
		if !ok || st.Code() != tc.code {
			t.Errorf("%v -> %v want %v", tc.in, st.Code(), tc.code)
		}
	}
}

func TestConvertValidationErrors(t *testing.T) {
	err := convertValidationErrors(nil)
	if err != nil {
		t.Fatalf("empty: %v", err)
	}
	err = convertValidationErrors([]*depgraph.ValidationError{})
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
		err := convertValidationErrors([]*depgraph.ValidationError{ge})
		st, _ := status.FromError(err)
		if st.Code() != codesWant[i] {
			t.Errorf("case %d: got %v want %v", i, st.Code(), codesWant[i])
		}
	}
}
