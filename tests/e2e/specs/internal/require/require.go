// Package require provides fail-fast assertions for E2E specs.
package require

import (
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/matchutil"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
	"github.com/onsi/gomega"
)

// NoError fails the test when err is non-nil.
func NoError(t testctx.T, err error, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireNotMatch(t, err, gomega.HaveOccurred(), msgAndArgs...)
}

// Error fails the test when err is nil.
func Error(t testctx.T, err error, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireMatch(t, err, gomega.HaveOccurred(), msgAndArgs...)
}

// Equal fails the test when actual does not equal expected.
func Equal(t testctx.T, expected, actual interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireMatch(t, actual, gomega.Equal(expected), msgAndArgs...)
}

// EqualValues fails the test when actual is not equivalent to expected.
func EqualValues(t testctx.T, expected, actual interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireMatch(t, actual, gomega.BeEquivalentTo(expected), msgAndArgs...)
}

// NotEqual fails the test when actual equals expected.
func NotEqual(t testctx.T, expected, actual interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireNotMatch(t, actual, gomega.Equal(expected), msgAndArgs...)
}

// NotEqualf fails the test when actual equals expected and formats the message.
func NotEqualf(t testctx.T, expected, actual interface{}, format string, args ...interface{}) {
	t.Helper()
	msgAndArgs := append([]interface{}{format}, args...)
	matchutil.RequireNotMatch(t, actual, gomega.Equal(expected), msgAndArgs...)
}

// Nil fails the test when actual is not nil.
func Nil(t testctx.T, actual interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireMatch(t, actual, gomega.BeNil(), msgAndArgs...)
}

// NotNil fails the test when actual is nil.
func NotNil(t testctx.T, actual interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireNotMatch(t, actual, gomega.BeNil(), msgAndArgs...)
}

// True fails the test when value is false.
func True(t testctx.T, value bool, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireMatch(t, value, gomega.BeTrue(), msgAndArgs...)
}

// False fails the test when value is true.
func False(t testctx.T, value bool, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireMatch(t, value, gomega.BeFalse(), msgAndArgs...)
}

// Empty fails the test when actual is not empty.
func Empty(t testctx.T, actual interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireMatch(t, actual, gomega.BeEmpty(), msgAndArgs...)
}

// NotEmpty fails the test when actual is empty.
func NotEmpty(t testctx.T, actual interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireNotMatch(t, actual, gomega.BeEmpty(), msgAndArgs...)
}

// Len fails the test when actual does not have the expected length.
func Len(t testctx.T, actual interface{}, length int, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireMatch(t, actual, gomega.HaveLen(length), msgAndArgs...)
}

// Contains fails the test when s does not contain contains.
func Contains(t testctx.T, s, contains interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireMatch(t, s, matchutil.ContainsMatcher(s, contains), msgAndArgs...)
}

// NotContains 在 s 包含 contains 时使测试失败。
func NotContains(t testctx.T, s, contains interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.RequireNotMatch(t, s, matchutil.ContainsMatcher(s, contains), msgAndArgs...)
}

// GreaterOrEqual fails the test when actual is less than expected.
func GreaterOrEqual(t testctx.T, actual, expected interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	if actualString, ok := actual.(string); ok {
		expectedString, ok := expected.(string)
		if !ok {
			matchutil.Fail(t, true, "expected both values to be strings for lexical comparison", msgAndArgs...)
			return
		}
		if actualString >= expectedString {
			return
		}
		matchutil.Failf(t, true, "Expected lexical order", "%q to be >= %q", actualString, expectedString)
		return
	}
	matchutil.RequireMatch(t, actual, gomega.BeNumerically(">=", expected), msgAndArgs...)
}

// LessOrEqual fails the test when actual is greater than expected.
func LessOrEqual(t testctx.T, actual, expected interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	if actualString, ok := actual.(string); ok {
		expectedString, ok := expected.(string)
		if !ok {
			matchutil.Fail(t, true, "expected both values to be strings for lexical comparison", msgAndArgs...)
			return
		}
		if actualString <= expectedString {
			return
		}
		matchutil.Failf(t, true, "Expected lexical order", "%q to be <= %q", actualString, expectedString)
		return
	}
	matchutil.RequireMatch(t, actual, gomega.BeNumerically("<=", expected), msgAndArgs...)
}

// Less fails the test when actual is not less than expected.
func Less(t testctx.T, actual, expected interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	if actualString, ok := actual.(string); ok {
		expectedString, ok := expected.(string)
		if !ok {
			matchutil.Fail(t, true, "expected both values to be strings for lexical comparison", msgAndArgs...)
			return
		}
		if actualString < expectedString {
			return
		}
		matchutil.Failf(t, true, "Expected lexical order", "%q to be < %q", actualString, expectedString)
		return
	}
	matchutil.RequireMatch(t, actual, gomega.BeNumerically("<", expected), msgAndArgs...)
}

// Fail fails the test with failureMessage.
func Fail(t testctx.T, failureMessage string, msgAndArgs ...interface{}) {
	t.Helper()
	matchutil.Fail(t, true, failureMessage, msgAndArgs...)
}

// Failf fails the test with a formatted message.
func Failf(t testctx.T, failureMessage, format string, args ...interface{}) {
	t.Helper()
	matchutil.Failf(t, true, failureMessage, format, args...)
}

// FailNowf fails the test immediately with a formatted message.
func FailNowf(t testctx.T, failureMessage, format string, args ...interface{}) {
	t.Helper()
	matchutil.Failf(t, true, failureMessage, format, args...)
}
