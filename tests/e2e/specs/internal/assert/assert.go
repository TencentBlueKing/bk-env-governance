// Package assert provides lightweight Gomega-backed assertions for E2E specs.
package assert

import (
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/matchutil"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
	"github.com/onsi/gomega"
)

// Equal asserts that actual equals expected.
func Equal(t testctx.T, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	t.Helper()
	return matchutil.AssertMatch(t, actual, gomega.Equal(expected), msgAndArgs...)
}

// NotEqual asserts that actual does not equal expected.
func NotEqual(t testctx.T, expected, actual interface{}, msgAndArgs ...interface{}) bool {
	t.Helper()
	return matchutil.AssertNotMatch(t, actual, gomega.Equal(expected), msgAndArgs...)
}

// True asserts that value is true.
func True(t testctx.T, value bool, msgAndArgs ...interface{}) bool {
	t.Helper()
	return matchutil.AssertMatch(t, value, gomega.BeTrue(), msgAndArgs...)
}

// False asserts that value is false.
func False(t testctx.T, value bool, msgAndArgs ...interface{}) bool {
	t.Helper()
	return matchutil.AssertMatch(t, value, gomega.BeFalse(), msgAndArgs...)
}

// Empty asserts that actual is empty.
func Empty(t testctx.T, actual interface{}, msgAndArgs ...interface{}) bool {
	t.Helper()
	return matchutil.AssertMatch(t, actual, gomega.BeEmpty(), msgAndArgs...)
}

// NotEmpty asserts that actual is not empty.
func NotEmpty(t testctx.T, actual interface{}, msgAndArgs ...interface{}) bool {
	t.Helper()
	return matchutil.AssertNotMatch(t, actual, gomega.BeEmpty(), msgAndArgs...)
}

// Contains asserts that s contains contains.
func Contains(t testctx.T, s, contains interface{}, msgAndArgs ...interface{}) bool {
	t.Helper()
	return matchutil.AssertMatch(t, s, matchutil.ContainsMatcher(s, contains), msgAndArgs...)
}

// Len asserts that actual has the expected length.
func Len(t testctx.T, actual interface{}, length int, msgAndArgs ...interface{}) bool {
	t.Helper()
	return matchutil.AssertMatch(t, actual, gomega.HaveLen(length), msgAndArgs...)
}

// Greater asserts that actual is numerically greater than expected.
func Greater(t testctx.T, actual, expected interface{}, msgAndArgs ...interface{}) bool {
	t.Helper()
	return matchutil.AssertMatch(t, actual, gomega.BeNumerically(">", expected), msgAndArgs...)
}

// NotNil asserts that actual is not nil.
func NotNil(t testctx.T, actual interface{}, msgAndArgs ...interface{}) bool {
	t.Helper()
	return matchutil.AssertNotMatch(t, actual, gomega.BeNil(), msgAndArgs...)
}
