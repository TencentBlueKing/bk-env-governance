package support

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMakefileE2EReportPipeline(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	data, err := os.ReadFile(filepath.Join(root, "Makefile"))
	require.NoError(t, err)
	makefile := string(data)

	require.Contains(t, makefile,
		"E2E_SUPPORT_PKGS := ./tests/e2e ./tests/e2e/setup ./tests/e2e/fixtures ./tests/e2e/support/...")
	require.Contains(t, makefile, "E2E_REPORT_PROFILE ?= $(SERVICE)")
	require.Contains(t, makefile, "E2E_REPORT_DIR := ./build/e2e/$(E2E_REPORT_PROFILE)")
	require.Contains(t, makefile, "--output-dir=$(E2E_REPORT_DIR)")
	require.Contains(t, makefile, "--json-report=report.json")
	require.Contains(t, makefile, "--junit-report=report.xml")

	supportAt := strings.Index(makefile, "$(GO) test -v $(E2E_SUPPORT_PKGS)")
	ginkgoAt := strings.Index(makefile, "--json-report=report.json")
	reportcheckAt := strings.Index(makefile, "$(GO) run ./tests/e2e/support/reportcheck")
	require.GreaterOrEqual(t, supportAt, 0)
	require.Greater(t, ginkgoAt, supportAt)
	require.Greater(t, reportcheckAt, ginkgoAt)

	assertProfile := func(profile, label, thresholds string) {
		t.Helper()
		require.Contains(t, makefile, profile+"|"+label+"|"+thresholds)
	}
	assertProfile(
		"component-hooks",
		"service:component && story:136765505-cli-hooks",
		"--exact-registered 10 --exact-executed 10 --exact-passed 10 --max-failed 0 --max-skipped 0",
	)
	assertProfile(
		"environment-hooks",
		"service:environment && story:136765505-existing-hooks",
		"--exact-registered 16 --exact-executed 16 --exact-passed 16 --max-failed 0 --max-skipped 0",
	)
	assertProfile(
		"production-readonly",
		"service:component && story:136765505-production-readonly",
		"--exact-registered 6 --exact-executed 6 --exact-passed 6 --max-failed 0 --max-skipped 0",
	)
	assertProfile(
		"old-stack-readonly",
		"service:component && story:136765505-production-readonly",
		"--exact-registered 6 --exact-executed 6 --exact-passed 6 --max-failed 0 --max-skipped 0",
	)
	assertProfile(
		"shadow-write",
		"service:component && story:136765505-shadow-write",
		"--exact-registered 12 --exact-executed 12 --exact-passed 12 --max-failed 0 --max-skipped 0",
	)

	require.Contains(t, makefile, `if [ -z "$(E2E_LABEL_FILTER)" ]; then echo "Error: E2E_LABEL_FILTER is required"`)
	require.Contains(t, makefile,
		`if [ -n "$$PROFILE_LABEL" ] && [ "$(E2E_LABEL_FILTER)" != "$$PROFILE_LABEL" ]`)
	require.NotContains(t, makefile, `LABEL_FILTER="$$PROFILE_LABEL"`)
	require.NotContains(t, makefile, `LABEL_FILTER="service:$(SERVICE)"`)
	require.Contains(t, makefile, `--label-filter="$(E2E_LABEL_FILTER)"`)
	require.Contains(t, makefile, `./scripts/go-cgo-env.sh $(GO) test -v $(E2E_SUPPORT_PKGS)`)
	require.Contains(t, makefile, `./scripts/go-cgo-env.sh $(GO) run github.com/onsi/ginkgo/v2/ginkgo`)
	require.Contains(t, makefile, `./scripts/go-cgo-env.sh $(GOLINT_BIN) run $(LINT_DIRS)`)
}

func TestMakefileBuildTargetsUseGoCGOEnv(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	content, err := os.ReadFile(filepath.Join(root, "Makefile"))
	require.NoError(t, err)
	makefile := string(content)

	// environment-server 依赖 crypto-golang-sdk，make build / run / 迁移入口须经 go-cgo-env.sh 注入 OpenSSL 链接参数
	require.Contains(t, makefile, "$(SERVICES):\n\t@echo \"==> Building $@...\"\n\t@mkdir -p $(BUILD_DIR)\n"+
		"\t./scripts/go-cgo-env.sh $(GO) build ")
	require.Contains(t, makefile, `GOOS=linux GOARCH=amd64 ./scripts/go-cgo-env.sh $(GO) build`)
	require.Contains(t, makefile, `./scripts/go-cgo-env.sh $(GO) run $(CMD_DIR)/environment-server/main.go`)
	require.Contains(t, makefile, `./scripts/go-cgo-env.sh $(GO) run $(CMD_DIR)/migrate -config`)
}

func TestGoCGOEnvInjectsLinuxAndDarwinOpenSSL(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	wrapper := filepath.Join(root, "scripts", "go-cgo-env.sh")
	probe := `printf '%s|%s|%s' "${CGO_ENABLED:-}" "${CGO_CFLAGS:-}" "${CGO_LDFLAGS:-}"`
	run := func(env ...string) string {
		cmd := exec.Command(wrapper, "sh", "-c", probe)
		cmd.Env = append(filterEnv(os.Environ(), "CGO_ENABLED", "CGO_CFLAGS", "CGO_LDFLAGS", "GOOS"), env...)
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, string(output))
		return string(output)
	}

	// Linux：缺失时追加 -lssl -lcrypto，保留已有参数
	require.Equal(t, "1|keep-cflags|keep-ldflags -lssl -lcrypto",
		run("GO_CGO_TEST_UNAME=Linux", "CGO_CFLAGS=keep-cflags", "CGO_LDFLAGS=keep-ldflags"))
	require.Equal(t, "1||-lssl -lcrypto", run("GO_CGO_TEST_UNAME=Linux"))
	// Linux：CI 已 export 时不重复追加
	require.Equal(t, "|keep-cflags|-lssl -lcrypto",
		run("GO_CGO_TEST_UNAME=Linux", "CGO_CFLAGS=keep-cflags", "CGO_LDFLAGS=-lssl -lcrypto"))
	// 显式禁用 CGO 或交叉编译时原样透传
	require.Equal(t, "0||keep-ldflags", run("GO_CGO_TEST_UNAME=Linux", "CGO_ENABLED=0", "CGO_LDFLAGS=keep-ldflags"))
	require.Equal(t, "||keep-ldflags", run("GO_CGO_TEST_UNAME=Darwin", "GOOS=linux", "CGO_LDFLAGS=keep-ldflags"))
	require.Equal(t, "1||-lssl -lcrypto", run("GO_CGO_TEST_UNAME=Linux", "GOOS=linux"))

	opensslRoot := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(opensslRoot, "include", "openssl"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(opensslRoot, "lib"), 0o755))
	output := run(
		"GO_CGO_TEST_UNAME=Darwin",
		"OPENSSL_ROOT_DIR="+opensslRoot,
		"CGO_CFLAGS=existing-cflags",
		"CGO_LDFLAGS=existing-ldflags",
	)
	require.Contains(t, output, "existing-cflags -I"+filepath.Join(opensslRoot, "include"))
	require.Contains(t, output, "existing-ldflags -L"+filepath.Join(opensslRoot, "lib"))
}

func filterEnv(env []string, keys ...string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		drop := false
		for _, k := range keys {
			if strings.HasPrefix(kv, k+"=") {
				drop = true
				break
			}
		}
		if !drop {
			out = append(out, kv)
		}
	}
	return out
}

func TestE2EGoEnvCompatWrapperDelegatesToGoCGOEnv(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	wrapper := filepath.Join(root, "scripts", "e2e-go-env.sh")

	opensslRoot := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(opensslRoot, "include", "openssl"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(opensslRoot, "lib"), 0o755))
	cmd := exec.Command(wrapper, "sh", "-c", `printf '%s' "$CGO_CFLAGS"`)
	cmd.Env = append(os.Environ(),
		"E2E_TEST_UNAME=Darwin",
		"OPENSSL_ROOT_DIR="+opensslRoot,
	)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
	require.Contains(t, string(output), "-I"+filepath.Join(opensslRoot, "include"))
}
