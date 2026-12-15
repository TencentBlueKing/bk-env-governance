package component

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
)

// mockDBMServerInstance holds the mock DBM server for the test run.
var mockDBMServerInstance *setup.MockDBMServer

// mockPlatformPluginContainer is the name of the temporary container we start.
const mockPlatformPluginContainer = "bk-env-governance-platform-plugin-mock"

// startMockDBMForDocker starts a mock DBM HTTP server and replaces the docker
// platform-plugin container with one that points to it.
//
// It does NOT modify any existing config files. Instead it:
//  1. Copies the original config to a temp file
//  2. Patches dbm.api_url in the temp copy
//  3. Stops the original container
//  4. Starts a new container with the same image/network but mounting the temp config
//  5. On cleanup: stops the mock container, restarts the original, removes temp file
func startMockDBMForDocker(t testctx.T) {
	t.Helper()

	if !usesExternalE2EBaseURL() {
		t.Log("Local-process E2E mode detected; StartServices already provisions Mock DBM, skipping Docker re-wire")
		return
	}

	if mockDBMServerInstance != nil {
		return // already started
	}

	// 1. Start mock server on 0.0.0.0 so docker can reach it
	mockDBMServerInstance = setup.NewCurrentMockDBMServer()
	if !mockDBMServerInstance.DockerReachable() {
		mockDBMServerInstance.Close()
		mockDBMServerInstance = nil
		t.Skip("mock DBM server could not bind to 0.0.0.0; docker-based DBM E2E cannot reach it on this host")
	}
	mockURL := mockDBMServerInstance.URL()
	_, port, _ := net.SplitHostPort(mockURL[len("http://"):])
	dockerMockURL := fmt.Sprintf("http://host.docker.internal:%s", port)
	t.Logf("Mock DBM server started at %s (docker: %s)", mockURL, dockerMockURL)

	// 2. Find original config and create a temp copy with patched dbm.api_url
	origConfigPath := findPlatformPluginConfig()
	if origConfigPath == "" {
		mockDBMServerInstance.Close()
		mockDBMServerInstance = nil
		t.Skip("platform-plugin config not found; cannot re-wire docker platform-plugin to Mock DBM")
	}
	t.Logf("Found platform-plugin config: %s", origConfigPath)
	data, err := os.ReadFile(origConfigPath)
	if err != nil {
		mockDBMServerInstance.Close()
		mockDBMServerInstance = nil
		t.Skipf("cannot read platform-plugin config for Mock DBM re-wire: %v", err)
	}
	patched := patchDBMConfig(string(data), dockerMockURL)

	// Create temp config in the project tree (Docker can access project dir but
	// not arbitrary /tmp paths on macOS with Colima/Lima).
	absConfig, _ := filepath.Abs(origConfigPath)
	// origConfigPath = <root>/deploy/docker/configs/platform-plugin.yaml → root is 4 dirs up
	projectRoot := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(absConfig))))
	tmpDir, err := os.MkdirTemp(projectRoot, ".e2e-dbm-mock-*")
	if err != nil {
		// Fallback to system temp if project root is not writable
		tmpDir, err = os.MkdirTemp("", "e2e-dbm-mock-*")
		if err != nil {
			mockDBMServerInstance.Close()
			mockDBMServerInstance = nil
			t.Skipf("cannot create temp dir for Mock DBM re-wire: %v", err)
		}
	}
	tmpConfig := filepath.Join(tmpDir, "platform-plugin.yaml")
	if err := os.WriteFile(tmpConfig, []byte(patched), 0644); err != nil {
		os.RemoveAll(tmpDir)
		mockDBMServerInstance.Close()
		mockDBMServerInstance = nil
		t.Skipf("cannot write temp platform-plugin config for Mock DBM re-wire: %v", err)
	}
	t.Logf("Temp config written to %s", tmpConfig)

	// 3. Get image name from the original container
	image := dockerInspectField("bk-env-governance-platform-plugin", "{{.Config.Image}}")
	if image == "" {
		os.RemoveAll(tmpDir)
		mockDBMServerInstance.Close()
		mockDBMServerInstance = nil
		t.Skip("cannot detect platform-plugin image; skipping Mock DBM re-wire")
	}

	// 4. Stop original container, clean up any leftover mock container
	dockerCmd("docker", "rm", "-f", mockPlatformPluginContainer)
	dockerCmd("docker", "stop", "bk-env-governance-platform-plugin")

	// 5. Restart plugin-server FIRST so it's ready to accept registrations.
	dockerCmd("docker", "restart", "bk-env-governance-plugin")
	t.Log("Waiting for plugin-server to become ready...")
	time.Sleep(10 * time.Second)

	// 6. Start mock container AFTER plugin-server is ready, so registration succeeds.
	runArgs := []string{
		"run", "-d",
		"--name", mockPlatformPluginContainer,
		"--network", "docker_default",
		"--network-alias", "platform-plugin",
		"-v", tmpDir + ":/app/configs:ro",
		"-e", "BCS_TOKEN=e2e-dummy",
		"-e", "UDNS_APP_TOKEN=e2e-dummy",
		image,
		"-config", "/app/configs/platform-plugin.yaml",
	}
	out, runErr := exec.Command("docker", runArgs...).CombinedOutput()
	if runErr != nil {
		dockerCmd("docker", "start", "bk-env-governance-platform-plugin")
		os.RemoveAll(tmpDir)
		mockDBMServerInstance.Close()
		mockDBMServerInstance = nil
		t.Skipf("docker run failed while re-wiring Mock DBM: %v\noutput: %s", runErr, string(out))
	}
	t.Logf("Mock container started: %s", strings.TrimSpace(string(out)))

	// 7. Register cleanup: stop mock container, restart original, clean temp
	t.Cleanup(func() {
		dockerCmd("docker", "rm", "-f", mockPlatformPluginContainer)
		dockerCmd("docker", "start", "bk-env-governance-platform-plugin")
		os.RemoveAll(tmpDir)
		if mockDBMServerInstance != nil {
			mockDBMServerInstance.Close()
			mockDBMServerInstance = nil
		}
	})

	// 8. Wait for mock platform-plugin to register and stabilize
	t.Log("Waiting for mock platform-plugin to register and stabilize...")
	time.Sleep(20 * time.Second)
}

func dbmCurrentMockServer(t testctx.T) *setup.MockDBMServer {
	t.Helper()

	if mockDBMServerInstance != nil {
		return mockDBMServerInstance
	}

	if current := setup.CurrentMockDBMServer(); current != nil {
		return current
	}

	t.Skip("mock DBM server is not available in the current E2E mode")
	return nil
}

func usesExternalE2EBaseURL() bool {
	if os.Getenv("E2E_BASE_URL") != "" {
		return true
	}
	return e2e.Config().BaseURL != ""
}

// findPlatformPluginConfig locates the original platform-plugin config (read-only).
func findPlatformPluginConfig() string {
	var candidates []string

	// Try runtime-based project root first (most reliable).
	// thisFile = <root>/tests/e2e/specs/component/dbm_mock_setup.go -> root is 5 levels up
	_, thisFile, _, ok := runtime.Caller(0)
	if ok {
		root := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(thisFile)))))
		candidates = append(candidates, filepath.Join(root, "deploy", "docker", "configs", "platform-plugin.yaml"))
	}

	// Fallback: relative paths from various potential CWDs
	candidates = append(candidates,
		"deploy/docker/configs/platform-plugin.yaml",
		"configs/platform-plugin.yaml",
		"../../../../deploy/docker/configs/platform-plugin.yaml",
	)

	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// patchDBMConfig replaces dbm.api_url and shortens poll intervals in a YAML config string.
// Does NOT modify the input file — works on a copy.
func patchDBMConfig(config, mockURL string) string {
	var result strings.Builder
	inDBM := false
	for _, line := range strings.Split(config, "\n") {
		trimmed := strings.TrimLeft(line, " \t")

		// Track entering/leaving the dbm: section
		if trimmed == "dbm:" || strings.HasPrefix(trimmed, "dbm:") {
			inDBM = true
		} else if len(trimmed) > 0 && trimmed[0] != '#' && !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			inDBM = false
		}

		if inDBM {
			indent := line[:len(line)-len(trimmed)]
			switch {
			case strings.HasPrefix(trimmed, "api_url:"):
				result.WriteString(indent + "api_url: " + mockURL + "\n")
				continue
			case strings.HasPrefix(trimmed, "app_code:"):
				result.WriteString(indent + "app_code: \"e2e-mock\"\n")
				continue
			case strings.HasPrefix(trimmed, "app_secret:"):
				result.WriteString(indent + "app_secret: \"e2e-mock-secret\"\n")
				continue
			case strings.HasPrefix(trimmed, "bk_username:"):
				result.WriteString(indent + "bk_username: \"e2e-user\"\n")
				continue
			case strings.HasPrefix(trimmed, "poll_interval:"):
				result.WriteString(indent + "poll_interval: 1s\n")
				continue
			case strings.HasPrefix(trimmed, "poll_timeout:"):
				result.WriteString(indent + "poll_timeout: 15s\n")
				continue
			}
		}
		result.WriteString(line + "\n")
	}
	return strings.TrimRight(result.String(), "\n") + "\n"
}

// dockerInspectField runs docker inspect --format on a container.
func dockerInspectField(container, format string) string {
	out, err := exec.Command("docker", "inspect", "--format", format, container).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// dockerCmd runs a docker command, ignoring errors (best-effort).
func dockerCmd(args ...string) {
	cmd := exec.Command(args[0], args[1:]...)
	_ = cmd.Run()
}
