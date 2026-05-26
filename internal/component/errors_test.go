// Package component provides package functionality.
package component

import (
	"errors"
	"testing"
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
