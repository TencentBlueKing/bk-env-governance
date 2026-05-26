// Package matchutil provides reusable Gomega matcher helpers for E2E specs.
package matchutil

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
	"github.com/onsi/gomega"
	"github.com/onsi/gomega/types"
)

// AssertMatch reports whether actual satisfies matcher.
func AssertMatch(t testctx.T, actual interface{}, matcher types.GomegaMatcher, msgAndArgs ...interface{}) bool {
	t.Helper()
	return evaluate(t, actual, matcher, false, msgAndArgs...)
}

// RequireMatch fails the test immediately when actual does not satisfy matcher.
func RequireMatch(t testctx.T, actual interface{}, matcher types.GomegaMatcher, msgAndArgs ...interface{}) {
	t.Helper()
	_ = evaluate(t, actual, matcher, true, msgAndArgs...)
}

// AssertNotMatch reports whether actual does not satisfy matcher.
func AssertNotMatch(t testctx.T, actual interface{}, matcher types.GomegaMatcher, msgAndArgs ...interface{}) bool {
	t.Helper()
	return evaluate(t, actual, gomega.Not(matcher), false, msgAndArgs...)
}

// RequireNotMatch fails the test immediately when actual satisfies matcher.
func RequireNotMatch(t testctx.T, actual interface{}, matcher types.GomegaMatcher, msgAndArgs ...interface{}) {
	t.Helper()
	_ = evaluate(t, actual, gomega.Not(matcher), true, msgAndArgs...)
}

// ContainsMatcher builds a matcher that works for strings, maps, and slices.
func ContainsMatcher(actual interface{}, contains interface{}) types.GomegaMatcher {
	if _, ok := actual.(string); ok {
		return gomega.ContainSubstring(fmt.Sprint(contains))
	}

	rv := reflect.ValueOf(actual)
	if !rv.IsValid() {
		return gomega.ContainElement(contains)
	}

	switch rv.Kind() {
	case reflect.Map:
		return gomega.HaveKey(contains)
	default:
		return gomega.ContainElement(contains)
	}
}

// Fail reports a formatted matcher failure.
func Fail(t testctx.T, fatal bool, failureMessage string, msgAndArgs ...interface{}) {
	t.Helper()
	message := failureMessage
	if extra := FormatMessage(msgAndArgs...); extra != "" {
		if message == "" {
			message = extra
		} else {
			message = message + ": " + extra
		}
	}
	if fatal {
		t.Fatalf("%s", message)
	}
	t.Errorf("%s", message)
}

// Failf reports a formatted matcher failure using printf-style formatting.
func Failf(t testctx.T, fatal bool, failureMessage, format string, args ...interface{}) {
	t.Helper()
	message := failureMessage
	if format != "" {
		formatted := fmt.Sprintf(format, args...)
		if message == "" {
			message = formatted
		} else {
			message = message + ": " + formatted
		}
	}
	if fatal {
		t.Fatalf("%s", message)
	}
	t.Errorf("%s", message)
}

// FormatMessage formats optional assertion message arguments.
func FormatMessage(msgAndArgs ...interface{}) string {
	if len(msgAndArgs) == 0 {
		return ""
	}
	if format, ok := msgAndArgs[0].(string); ok {
		if len(msgAndArgs) == 1 {
			return format
		}
		return fmt.Sprintf(format, msgAndArgs[1:]...)
	}
	parts := make([]string, 0, len(msgAndArgs))
	for _, arg := range msgAndArgs {
		parts = append(parts, fmt.Sprint(arg))
	}
	return strings.Join(parts, " ")
}

func evaluate(
	t testctx.T,
	actual interface{},
	matcher types.GomegaMatcher,
	fatal bool,
	msgAndArgs ...interface{},
) bool {
	t.Helper()

	success, err := matcher.Match(actual)
	if err != nil {
		report(t, fatal, "matcher error: %v", err)
		return false
	}
	if success {
		return true
	}

	message := matcher.FailureMessage(actual)
	if extra := FormatMessage(msgAndArgs...); extra != "" {
		message = extra + ": " + message
	}
	report(t, fatal, "%s", message)
	return false
}

func report(t testctx.T, fatal bool, format string, args ...interface{}) {
	t.Helper()
	if fatal {
		t.Fatalf(format, args...)
		return
	}
	t.Errorf(format, args...)
}
