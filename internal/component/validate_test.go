// Package component provides package functionality.
package component

import (
	"errors"
	"strings"
	"testing"

	pb "github.com/Tencent/bk-env-governance/api/proto/component"
)

func TestValidateInstanceFieldsAcceptsUnderscoreName(t *testing.T) {
	if err := validateInstanceFields("rainbow_env_demo", "t", "s"); err != nil {
		t.Fatalf("underscore name rejected: %v", err)
	}
}

func TestValidateInstanceFieldsRejectsHyphenatedName(t *testing.T) {
	err := validateInstanceFields("rainbow-env-demo", "t", "s")
	if !errors.Is(err, ErrInstanceNameInvalid) {
		t.Fatalf("expect ErrInstanceNameInvalid for hyphenated name, got %v", err)
	}
}

func TestValidateInstanceFields_InvalidNameErrorIsActionable(t *testing.T) {
	err := validateInstanceFields("rainbow\n\x1b[31m", "t", "s")
	if !errors.Is(err, ErrInstanceNameInvalid) {
		t.Fatalf("expect ErrInstanceNameInvalid, got %v", err)
	}
	msg := err.Error()
	for _, want := range []string{
		"CMP-VAL-010",
		`"rainbow\n\x1b[31m"`,
		instanceNamePatternStr,
		"字母开头",
		"下划线",
		"不允许连字符",
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("error message missing %q: %s", want, msg)
		}
	}
}

func TestValidateProtoDependencies(t *testing.T) {
	if err := validateProtoDependencies(nil); err != nil {
		t.Fatalf("nil: %v", err)
	}
	if err := validateProtoDependencies([]*pb.ComponentDependency{}); err != nil {
		t.Fatalf("empty: %v", err)
	}
	if err := validateProtoDependencies([]*pb.ComponentDependency{
		{ComponentId: "c1", ComponentRef: "r1"},
	}); err != nil {
		t.Fatalf("valid: %v", err)
	}
	if err := validateProtoDependencies([]*pb.ComponentDependency{
		{ComponentId: "", ComponentRef: "r1"},
	}); err != ErrDependencyComponentIDRequired {
		t.Fatalf("empty id: got %v", err)
	}
	if err := validateProtoDependencies([]*pb.ComponentDependency{nil}); err != ErrDependencyComponentIDRequired {
		t.Fatalf("nil elem: got %v", err)
	}
}
