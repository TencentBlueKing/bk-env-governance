// Package main provides the E2E report threshold checker command.
package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/onsi/ginkgo/v2/types"
)

var errReportPathRequired = errors.New("at least one report path is required")

type Params struct {
	JSONPath        string
	JUnitPath       string
	MinRegistered   *int
	MinExecuted     *int
	MinPassed       *int
	ExactRegistered *int
	ExactExecuted   *int
	ExactPassed     *int
	MaxFailed       *int
	MaxSkipped      *int
}

type Result struct {
	Registered int `json:"registered"`
	Executed   int `json:"executed"`
	Passed     int `json:"passed"`
	Failed     int `json:"failed"`
	Skipped    int `json:"skipped"`
}

type ginkgoReport struct {
	PreRunStats struct {
		SpecsThatWillRun int `json:"SpecsThatWillRun"`
	} `json:"PreRunStats"`
	SpecReports []ginkgoSpecReport `json:"SpecReports"`
}

type ginkgoSpecReport struct {
	LeafNodeType string `json:"LeafNodeType"`
	State        string `json:"State"`
}

type junitSuites struct {
	Tests    int          `xml:"tests,attr"`
	Failures int          `xml:"failures,attr"`
	Skipped  int          `xml:"skipped,attr"`
	Suites   []junitSuite `xml:"testsuite"`
}

type junitSuite struct {
	Tests      int             `xml:"tests,attr"`
	Failures   int             `xml:"failures,attr"`
	Errors     int             `xml:"errors,attr"`
	Skipped    int             `xml:"skipped,attr"`
	TestCases  []junitTestCase `xml:"testcase"`
	Properties struct {
		Items []junitProperty `xml:"property"`
	} `xml:"properties"`
}

type junitProperty struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type junitTestCase struct {
	Name    string    `xml:"name,attr"`
	Failure *struct{} `xml:"failure"`
	Error   *struct{} `xml:"error"`
	Skipped *struct{} `xml:"skipped"`
}

func run(ctx context.Context, params Params) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if params.JSONPath == "" && params.JUnitPath == "" {
		return Result{}, errReportPathRequired
	}

	var (
		result     Result
		haveResult bool
	)
	if params.JSONPath != "" {
		parsed, err := parseGinkgoJSON(params.JSONPath)
		if err != nil {
			return Result{}, err
		}
		result = parsed
		haveResult = true
	}
	if params.JUnitPath != "" {
		parsed, err := parseJUnit(params.JUnitPath)
		if err != nil {
			return Result{}, err
		}
		if haveResult && result != parsed {
			return Result{}, fmt.Errorf("JSON/JUnit counters differ: json=%+v junit=%+v", result, parsed)
		}
		if !haveResult {
			result = parsed
		}
	}
	if err := checkThresholds(result, params); err != nil {
		return result, err
	}
	return result, nil
}

func parseGinkgoJSON(path string) (Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{}, fmt.Errorf("read Ginkgo JSON report: %w", err)
	}
	var reports []ginkgoReport
	if err := json.Unmarshal(data, &reports); err != nil {
		return Result{}, fmt.Errorf("parse Ginkgo JSON report: %w", err)
	}

	var result Result
	for _, report := range reports {
		result.Registered += report.PreRunStats.SpecsThatWillRun
		for _, spec := range report.SpecReports {
			if !strings.EqualFold(spec.LeafNodeType, "It") {
				continue
			}
			if report.PreRunStats.SpecsThatWillRun == 0 {
				result.Registered++
			}
			switch strings.ToLower(spec.State) {
			case "passed":
				result.Passed++
				result.Executed++
			case "skipped", "pending":
			case "failed", "panicked", "timedout", "interrupted", "aborted":
				result.Failed++
				result.Executed++
			default:
				return Result{}, fmt.Errorf("unsupported Ginkgo spec state %q", spec.State)
			}
		}
	}
	result.Skipped = result.Registered - result.Executed
	if result.Skipped < 0 {
		return Result{}, errors.New("invalid Ginkgo counters: executed exceeds registered")
	}
	return result, nil
}

func parseJUnit(path string) (Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{}, fmt.Errorf("read JUnit report: %w", err)
	}
	var suites junitSuites
	if err := xml.Unmarshal(data, &suites); err != nil {
		return Result{}, fmt.Errorf("parse JUnit report: %w", err)
	}

	result := Result{}
	for _, suite := range suites.Suites {
		tests := suite.Tests
		failed := suite.Failures + suite.Errors
		skipped := suite.Skipped
		labelFilter, err := junitLabelFilter(suite)
		if err != nil {
			return Result{}, err
		}
		if len(suite.TestCases) > 0 {
			tests, failed, skipped = 0, 0, 0
			for _, testCase := range suite.TestCases {
				if strings.HasPrefix(testCase.Name, "[BeforeSuite]") ||
					strings.HasPrefix(testCase.Name, "[AfterSuite]") ||
					strings.HasPrefix(testCase.Name, "[ReportAfterSuite]") {
					continue
				}
				if labelFilter != nil && !labelFilter(junitLabels(testCase.Name)) {
					continue
				}
				tests++
				switch {
				case testCase.Skipped != nil:
					skipped++
				case testCase.Failure != nil || testCase.Error != nil:
					failed++
				}
			}
		}
		result.Registered += tests
		result.Failed += failed
		result.Skipped += skipped
		result.Passed += tests - failed - skipped
	}
	if len(suites.Suites) == 0 {
		result.Registered = suites.Tests
		result.Failed = suites.Failures
		result.Skipped = suites.Skipped
		result.Passed = suites.Tests - suites.Failures - suites.Skipped
	}
	if result.Registered < 0 || result.Passed < 0 || result.Skipped < 0 {
		return Result{}, errors.New("invalid JUnit counters")
	}
	result.Executed = result.Passed + result.Failed
	return result, nil
}

var junitLabelsPattern = regexp.MustCompile(`\[([^\[\]]*)\]\s*$`)

func junitLabelFilter(suite junitSuite) (types.LabelFilter, error) {
	for _, property := range suite.Properties.Items {
		if property.Name != "LabelFilter" || property.Value == "" {
			continue
		}
		filter, err := types.ParseLabelFilter(property.Value)
		if err != nil {
			return nil, fmt.Errorf("parse JUnit LabelFilter: %w", err)
		}
		return filter, nil
	}
	return nil, nil
}

func junitLabels(name string) []string {
	match := junitLabelsPattern.FindStringSubmatch(name)
	if len(match) != 2 || strings.TrimSpace(match[1]) == "" {
		return nil
	}
	raw := strings.Split(match[1], ",")
	labels := make([]string, 0, len(raw))
	for _, label := range raw {
		labels = append(labels, strings.TrimSpace(label))
	}
	return labels
}

func checkThresholds(result Result, params Params) error {
	var violations []string
	checkMin := func(name string, got int, want *int) {
		if want != nil && got < *want {
			violations = append(violations, fmt.Sprintf("%s: got %d, require minimum %d", name, got, *want))
		}
	}
	checkExact := func(name string, got int, want *int) {
		if want != nil && got != *want {
			violations = append(violations, fmt.Sprintf("%s: got %d, require exactly %d", name, got, *want))
		}
	}
	checkMax := func(name string, got int, want *int) {
		if want != nil && got > *want {
			violations = append(violations, fmt.Sprintf("%s: got %d, require maximum %d", name, got, *want))
		}
	}

	checkMin("registered", result.Registered, params.MinRegistered)
	checkMin("executed", result.Executed, params.MinExecuted)
	checkMin("passed", result.Passed, params.MinPassed)
	checkExact("registered", result.Registered, params.ExactRegistered)
	checkExact("executed", result.Executed, params.ExactExecuted)
	checkExact("passed", result.Passed, params.ExactPassed)
	checkMax("failed", result.Failed, params.MaxFailed)
	checkMax("skipped", result.Skipped, params.MaxSkipped)
	if len(violations) > 0 {
		return errors.New(strings.Join(violations, "; "))
	}
	return nil
}

func main() {
	var params Params
	flags := flag.NewFlagSet("reportcheck", flag.ExitOnError)
	flags.StringVar(&params.JSONPath, "json", "", "Ginkgo JSON report path")
	flags.StringVar(&params.JUnitPath, "junit", "", "Ginkgo JUnit report path")
	flags.Var(intValue{target: &params.MinRegistered}, "min-registered", "minimum registered specs")
	flags.Var(intValue{target: &params.MinExecuted}, "min-executed", "minimum executed specs")
	flags.Var(intValue{target: &params.MinPassed}, "min-passed", "minimum passed specs")
	flags.Var(intValue{target: &params.ExactRegistered}, "exact-registered", "exact registered specs")
	flags.Var(intValue{target: &params.ExactExecuted}, "exact-executed", "exact executed specs")
	flags.Var(intValue{target: &params.ExactPassed}, "exact-passed", "exact passed specs")
	flags.Var(intValue{target: &params.MaxFailed}, "max-failed", "maximum failed specs")
	flags.Var(intValue{target: &params.MaxSkipped}, "max-skipped", "maximum skipped specs")
	_ = flags.Parse(os.Args[1:])

	result, err := run(context.Background(), params)
	encoded, _ := json.Marshal(result)
	fmt.Println(string(encoded))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type intValue struct {
	target **int
}

func (v intValue) String() string {
	if v.target == nil || *v.target == nil {
		return ""
	}
	return fmt.Sprint(**v.target)
}

func (v intValue) Set(raw string) error {
	var value int
	if _, err := fmt.Sscan(raw, &value); err != nil {
		return err
	}
	*v.target = &value
	return nil
}
