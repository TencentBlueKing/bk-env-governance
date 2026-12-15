package contracts

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMakefileTestIntegrationContract(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	makefilePath := filepath.Join(repoRoot, "Makefile")
	contentBytes, err := os.ReadFile(makefilePath)
	require.NoError(t, err)
	content := string(contentBytes)

	require.Regexp(t, regexp.MustCompile(`(?s)^\.PHONY:.*?\btest-integration\b`), content)
	require.Regexp(t, regexp.MustCompile(`(?m)^test-integration:\s+docker-host-detect\s*$`), content)
	integrationTarget := regexp.MustCompile(
		`(?ms)^test-integration:\s+docker-host-detect\s*\n(.*?)(?:^\S[^:\n]*:|\z)`,
	).FindStringSubmatch(content)
	require.Len(t, integrationTarget, 2)
	require.Contains(t, integrationTarget[1],
		`if [ -n "$$INTEGRATION_RUN" ]; then set -- -run "$$INTEGRATION_RUN"; fi;`)
	require.Contains(t, integrationTarget[1], `DOCKER_HOST="$$DOCKER_HOST" TESTCONTAINERS_RYUK_DISABLED=true`)
	require.Contains(t, integrationTarget[1], `$(GO) test -tags=integration ./tests/integration/... "$$@"`)
	require.NotContains(t, integrationTarget[1], "$(INTEGRATION_RUN)")

	excludeLine := regexp.MustCompile(`(?m)^TEST_PKG_EXCLUDE_REGEX\s*:=\s*(.+)$`).FindStringSubmatch(content)
	require.Len(t, excludeLine, 2)
	require.Contains(t, excludeLine[1], "/tests/integration")

	testTarget := regexp.MustCompile(`(?ms)^test:\s*\n(.*?)(?:^\S[^:\n]*:|\z)`).FindStringSubmatch(content)
	require.Len(t, testTarget, 2)
	require.NotContains(t, testTarget[1], "test-integration")
	require.NotContains(t, testTarget[1], "docker-host-detect")
	require.NotContains(t, testTarget[1], "tests/integration")

	integrationRoot := filepath.Join(repoRoot, "tests", "integration")
	err = filepath.WalkDir(integrationRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) && path == integrationRoot {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		testContent, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		firstLine, _, _ := strings.Cut(string(testContent), "\n")
		require.Equalf(t, "//go:build integration", firstLine, "%s 首行必须声明 integration build tag", path)
		return nil
	})
	require.NoError(t, err)
}

func TestMakeIntegrationParametersArePassedLiterally(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	tempDir := t.TempDir()
	fakeGo := writeRecorder(t, tempDir, "go")
	argsPath := filepath.Join(tempDir, "go-args")
	envPath := filepath.Join(tempDir, "go-env")
	markerPath := filepath.Join(tempDir, "integration-injected")
	runPattern := "^(TestA|TestB)$"

	cmd := exec.Command(
		"make",
		"test-integration",
		"GO="+fakeGo,
		"DOCKER_HOST=unix:///safe.sock",
	)
	cmd.Dir = repoRoot
	cmd.Env = append(
		os.Environ(),
		"INTEGRATION_RUN="+runPattern,
		"RECORDER_ARGS="+argsPath,
		"RECORDER_ENV="+envPath,
	)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, "合法正则应原样传递，输出=%s", output)
	require.Equal(t,
		[]string{"test", "-tags=integration", "./tests/integration/...", "-run", runPattern},
		readLines(t, argsPath),
	)

	for _, injection := range []string{
		"`touch " + markerPath + "`",
		"'; touch " + markerPath + "; #",
	} {
		cmd = exec.Command(
			"make",
			"test-integration",
			"GO="+fakeGo,
			"DOCKER_HOST=unix:///safe.sock",
		)
		cmd.Dir = repoRoot
		cmd.Env = append(
			os.Environ(),
			"INTEGRATION_RUN="+injection,
			"RECORDER_ARGS="+argsPath,
			"RECORDER_ENV="+envPath,
		)
		output, err = cmd.CombinedOutput()
		require.NoError(t, err, "注入文本应作为普通参数，输出=%s", output)
		require.NoFileExists(t, markerPath)
		require.Equal(t, injection, readLines(t, argsPath)[4])
	}
}

func writeRecorder(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	content := `#!/bin/sh
printf '%s\n' "$@" > "$RECORDER_ARGS"
printf 'DOCKER_HOST=%s\nINTEGRATION_RUN=%s\n' \
  "$DOCKER_HOST" "$INTEGRATION_RUN" > "$RECORDER_ENV"
`
	require.NoError(t, os.WriteFile(path, []byte(content), 0o755))
	return path
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	content, err := os.ReadFile(path)
	require.NoError(t, err)
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}
