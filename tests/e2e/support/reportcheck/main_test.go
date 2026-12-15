package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestReportCheckParsesJSONAndJUnitWithoutCountingSkippedAsPassed(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "report.json")
	junitPath := filepath.Join(dir, "report.xml")
	require.NoError(t, os.WriteFile(jsonPath, []byte(`[
  {
    "SuiteDescription": "hook suite",
    "SpecReports": [
      {"LeafNodeType":"It","LeafNodeText":"pass","State":"passed"},
      {"LeafNodeType":"It","LeafNodeText":"fail","State":"failed"},
      {"LeafNodeType":"It","LeafNodeText":"skip","State":"skipped"},
      {"LeafNodeType":"BeforeEach","LeafNodeText":"setup","State":"passed"}
    ]
  }
]`), 0o600))
	require.NoError(t, os.WriteFile(junitPath, []byte(`<?xml version="1.0"?>
<testsuites tests="3" failures="1" skipped="1">
  <testsuite name="hook suite" tests="3" failures="1" skipped="1">
    <testcase name="pass"/>
    <testcase name="fail"><failure message="business assertion"/></testcase>
    <testcase name="skip"><skipped message="dependency unavailable"/></testcase>
  </testsuite>
</testsuites>`), 0o600))

	result, err := run(context.Background(), Params{
		JSONPath:  jsonPath,
		JUnitPath: junitPath,
	})

	require.NoError(t, err)
	require.Equal(t, Result{
		Registered: 3,
		Executed:   2,
		Passed:     1,
		Failed:     1,
		Skipped:    1,
	}, result)
}

func TestReportCheckThresholds(t *testing.T) {
	result := Result{Registered: 10, Executed: 10, Passed: 9, Failed: 1}
	minTen := 10
	maxZero := 0
	exactTen := 10

	err := checkThresholds(result, Params{
		MinRegistered:   &minTen,
		MinExecuted:     &minTen,
		MinPassed:       &minTen,
		ExactRegistered: &exactTen,
		ExactExecuted:   &exactTen,
		ExactPassed:     &exactTen,
		MaxFailed:       &maxZero,
		MaxSkipped:      &maxZero,
	})

	require.Error(t, err)
	require.Contains(t, err.Error(), "passed: got 9, require minimum 10")
	require.Contains(t, err.Error(), "failed: got 1, require maximum 0")
	require.NotContains(t, err.Error(), "registered")
	require.NotContains(t, err.Error(), "executed")
}

func TestReportCheckRejectsJSONJUnitCounterDrift(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "report.json")
	junitPath := filepath.Join(dir, "report.xml")
	require.NoError(t, os.WriteFile(jsonPath, []byte(`[
  {"SpecReports":[{"LeafNodeType":"It","State":"passed"}]}
]`), 0o600))
	require.NoError(t, os.WriteFile(junitPath, []byte(
		`<testsuites tests="1" failures="1"><testsuite tests="1" failures="1"><testcase><failure/></testcase></testsuite></testsuites>`,
	), 0o600))

	_, err := run(context.Background(), Params{JSONPath: jsonPath, JUnitPath: junitPath})

	require.Error(t, err)
	require.Contains(t, err.Error(), "JSON/JUnit counters differ")
}

func TestReportCheckRejectsRegisteredAndSkippedDrift(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "report.json")
	junitPath := filepath.Join(dir, "report.xml")
	require.NoError(t, os.WriteFile(jsonPath, []byte(`[
  {"PreRunStats":{"SpecsThatWillRun":2},"SpecReports":[
    {"LeafNodeType":"It","State":"passed"},
    {"LeafNodeType":"It","State":"skipped"}
  ]}
]`), 0o600))
	require.NoError(t, os.WriteFile(junitPath, []byte(
		`<testsuites tests="3" skipped="2"><testsuite tests="3" skipped="2">`+
			`<testcase name="pass"/><testcase name="skip-1"><skipped/></testcase>`+
			`<testcase name="skip-2"><skipped/></testcase></testsuite></testsuites>`,
	), 0o600))

	_, err := run(context.Background(), Params{JSONPath: jsonPath, JUnitPath: junitPath})

	require.Error(t, err)
	require.Contains(t, err.Error(), "JSON/JUnit counters differ")
	require.Contains(t, err.Error(), "Registered")
	require.Contains(t, err.Error(), "Skipped")
}

func TestReportCheckExcludesLabelFilteredJUnitCases(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "report.json")
	junitPath := filepath.Join(dir, "report.xml")
	require.NoError(t, os.WriteFile(jsonPath, []byte(`[
  {"PreRunStats":{"SpecsThatWillRun":2},"SpecReports":[
    {"LeafNodeType":"It","State":"passed"},
    {"LeafNodeType":"It","State":"skipped"}
  ]}
]`), 0o600))
	require.NoError(t, os.WriteFile(junitPath, []byte(
		`<testsuites tests="5" skipped="3"><testsuite tests="5" skipped="3">`+
			`<properties><property name="LabelFilter" value="story:test"/></properties>`+
			`<testcase name="[BeforeSuite]"/><testcase name="selected-pass [story:test]"/>`+
			`<testcase name="selected-runtime-skip [story:test]"><skipped/></testcase>`+
			`<testcase name="filtered-1 [story:other]"><skipped/></testcase>`+
			`<testcase name="filtered-2 [story:other]"><skipped/></testcase></testsuite></testsuites>`,
	), 0o600))

	result, err := run(context.Background(), Params{JSONPath: jsonPath, JUnitPath: junitPath})

	require.NoError(t, err)
	require.Equal(t, Result{Registered: 2, Executed: 1, Passed: 1, Skipped: 1}, result)
}

func TestReportCheckRequiresAtLeastOneReport(t *testing.T) {
	_, err := run(context.Background(), Params{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "report path is required")
}

func TestReportCheckCommandReturnsNonZeroForThresholdFailure(t *testing.T) {
	report := filepath.Join(t.TempDir(), "report.json")
	require.NoError(t, os.WriteFile(report, []byte(`[
  {
    "PreRunStats":{"TotalSpecs":1,"SpecsThatWillRun":1},
    "SpecReports":[{"LeafNodeType":"It","State":"failed"}]
  }
]`), 0o600))
	cmd := exec.Command("go", "run", ".", "--json", report, "--exact-passed", "1", "--max-failed", "0")
	output, err := cmd.CombinedOutput()

	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	require.Equal(t, 1, exitErr.ExitCode())
	require.Contains(t, string(output), `"registered":1`)
	require.Contains(t, string(output), "require exactly 1")
}
