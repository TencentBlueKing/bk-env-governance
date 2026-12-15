package component

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
)

// mockHCmServerInstance holds the mock HCM server for the test run.
var mockHCmServerInstance *setup.MockHCmServer

// mockHCmPlatformPluginContainer is the name of the temp container we start.
const mockHCmPlatformPluginContainer = "bk-env-governance-platform-plugin-mock-hcm"

// startMockHCmForDocker starts a mock HCM HTTP server and re-wires the
// platform-plugin Docker container to point to it (similar to startMockDBMForDocker).
func startMockHCmForDocker(t testctx.T) {
	t.Helper()

	if mockHCmServerInstance != nil {
		return // already started
	}

	// 1. start mock HCM server on 0.0.0.0 so Docker can reach it
	mockHCmServerInstance = setup.NewMockHCmServer()
	if !mockHCmServerInstance.DockerReachable() {
		mockHCmServerInstance.Close()
		mockHCmServerInstance = nil
		t.Skip("mock HCM server could not bind to 0.0.0.0; docker-based HCM E2E cannot reach it")
	}
	mockURL := mockHCmServerInstance.URL()
	_, port, _ := net.SplitHostPort(mockURL[len("http://"):])
	dockerMockURL := fmt.Sprintf("http://host.docker.internal:%s", port)
	t.Logf("Mock HCM server started at %s (docker: %s)", mockURL, dockerMockURL)

	// 2. find original config and patch hcm.api_url
	origConfigPath := findPlatformPluginConfig()
	if origConfigPath == "" {
		mockHCmServerInstance.Close()
		mockHCmServerInstance = nil
		t.Skip("platform-plugin config not found; cannot re-wire for Mock HCM")
	}
	t.Logf("Found platform-plugin config: %s", origConfigPath)
	data, err := os.ReadFile(origConfigPath)
	if err != nil {
		mockHCmServerInstance.Close()
		mockHCmServerInstance = nil
		t.Skipf("cannot read platform-plugin config: %v", err)
	}
	patched := patchHCmConfig(string(data), dockerMockURL)

	// write temp config in project tree (Docker can access project dir)
	absConfig, _ := filepath.Abs(origConfigPath)
	projectRoot := filepath.Dir(filepath.Dir(filepath.Dir(absConfig))) // 4 dirs up
	tmpDir, err := os.MkdirTemp(projectRoot, ".e2e-hcm-mock-*")
	if err != nil {
		os.RemoveAll(tmpDir)
		mockHCmServerInstance.Close()
		mockHCmServerInstance = nil
		t.Skipf("cannot create temp dir for Mock HCM re-wire: %v", err)
	}
	tmpConfig := filepath.Join(tmpDir, "platform-plugin.yaml")
	if err := os.WriteFile(tmpConfig, []byte(patched), 0644); err != nil {
		os.RemoveAll(tmpDir)
		mockHCmServerInstance.Close()
		mockHCmServerInstance = nil
		t.Skipf("cannot write temp platform-plugin config: %v", err)
	}
	t.Logf("Temp HCM config written to %s", tmpConfig)
	// Debug: write patched config to /tmp/ for inspection
	_ = os.WriteFile("/tmp/hcm_patched_config.yaml", []byte(patched), 0644)

	// 3. get image name from the original container
	image := dockerInspectField("bk-env-governance-platform-plugin", "{{.Config.Image}}")
	if image == "" {
		os.RemoveAll(tmpDir)
		mockHCmServerInstance.Close()
		mockHCmServerInstance = nil
		t.Skip("cannot detect platform-plugin image; skipping Mock HCM re-wire")
	}

	// 4. stop original container, clean up any leftover mock container
	dockerCmd("docker", "rm", "-f", mockHCmPlatformPluginContainer)
	dockerCmd("docker", "stop", "bk-env-governance-platform-plugin")

	// 5. re-start plugin-server first so it's ready to accept registrations
	dockerCmd("docker", "restart", "bk-env-governance-plugin-server")
	t.Log("Waiting for plugin-server to become ready...")
	time.Sleep(10 * time.Second)

	// 6. start mock container AFTER plugin-server is ready
	runArgs := []string{
		"run", "-d",
		"--name", mockHCmPlatformPluginContainer,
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
		mockHCmServerInstance.Close()
		mockHCmServerInstance = nil
		t.Skipf("docker run failed while re-wiring Mock HCM: %v\noutput: %s", runErr, string(out))
	}
	t.Logf("Mock HCM container started: %s", strings.TrimSpace(string(out)))

	// 7. register cleanup
	t.Cleanup(func() {
		dockerCmd("docker", "rm", "-f", mockHCmPlatformPluginContainer)
		dockerCmd("docker", "start", "bk-env-governance-platform-plugin")
		os.RemoveAll(tmpDir)
		if mockHCmServerInstance != nil {
			mockHCmServerInstance.Close()
			mockHCmServerInstance = nil
		}
	})

	// 8. wait for mock platform-plugin to register and stabilize
	t.Log("Waiting for mock platform-plugin (HCM) to register and stabilize...")
	time.Sleep(20 * time.Second)

	// 9. dump platform-plugin logs for debugging
	logOut, _ := exec.Command("docker", "logs", mockHCmPlatformPluginContainer).CombinedOutput()
	t.Logf("Mock platform-plugin logs:\n%s", string(logOut))
}

// patchHCmConfig patches the YAML config string for Mock HCM:
//  1. replaces hcm.api_url so platform-plugin calls our mock
//  2. ensures components: has system: cvm: enabled: true so the
//     CVM template is auto-registered on plugin start.
func patchHCmConfig(config, mockURL string) string {
	lines := strings.Split(config, "\n")

	// --- pass 1: replace hcm. api_url ---
	inHCmSection := false
	var result strings.Builder

	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")

		if trimmed == "hcm:" || strings.HasPrefix(trimmed, "hcm:") {
			inHCmSection = true
		} else if len(trimmed) > 0 && trimmed[0] != '#' &&
			!strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "\t") &&
			!strings.HasPrefix(trimmed, "hcm:") {
			inHCmSection = false
		}

		if inHCmSection && strings.HasPrefix(trimmed, "api_url:") {
			indent := line[:len(line)-len(trimmed)]
			result.WriteString(indent + "api_url: " + mockURL + "\n")
			continue
		}

		result.WriteString(line + "\n")
	}

	// --- pass 2: ensure components: has an indented system: cvm: subsection ---
	patched := result.String()
	patchedLines := strings.Split(patched, "\n")

	inComponents := false
	inSystemSubSection := false
	compBaseIndent := ""
	hasCVMEnabled := false

	for _, line := range patchedLines {
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "components:" || strings.HasPrefix(trimmed, "components:") {
			inComponents = true
			inSystemSubSection = false
			compBaseIndent = line[:len(line)-len(trimmed)]
			continue
		}
		if !inComponents {
			continue
		}
		// line at same/less indent as "components:" ends the block
		if len(line) > 0 &&
			!strings.HasPrefix(line, compBaseIndent+"  ") &&
			!strings.HasPrefix(line, compBaseIndent+"\t") {
			break
		}
		if len(line) <= len(trimmed) {
			continue
		}
		if strings.HasPrefix(trimmed, "system:") {
			inSystemSubSection = true
			continue
		}
		if inSystemSubSection &&
			strings.HasPrefix(line, compBaseIndent+"  ") &&
			!strings.HasPrefix(line, compBaseIndent+"    ") {
			inSystemSubSection = false
		}
		if inSystemSubSection && strings.HasPrefix(trimmed, "cvm:") {
			hasCVMEnabled = true
			break
		}
	}

	if hasCVMEnabled {
		return patched
	}

	// --- pass 3: insert cvm under an existing system block when possible ---
	systemInsertIdx := -1
	lastCompLineIdx := -1
	inComponents = false
	inSystemSubSection = false

	for i, line := range patchedLines {
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "components:" || strings.HasPrefix(trimmed, "components:") {
			inComponents = true
			inSystemSubSection = false
			compBaseIndent = line[:len(line)-len(trimmed)]
			lastCompLineIdx = i
			continue
		}
		if !inComponents {
			continue
		}
		if len(line) > 0 &&
			!strings.HasPrefix(line, compBaseIndent+"  ") &&
			!strings.HasPrefix(line, compBaseIndent+"\t") {
			break
		}
		if strings.HasPrefix(trimmed, "system:") {
			inSystemSubSection = true
			systemInsertIdx = i
			lastCompLineIdx = i
			continue
		}
		if inSystemSubSection &&
			strings.HasPrefix(line, compBaseIndent+"  ") &&
			!strings.HasPrefix(line, compBaseIndent+"    ") {
			inSystemSubSection = false
		}
		if inSystemSubSection {
			systemInsertIdx = i
		}
		lastCompLineIdx = i
	}

	if systemInsertIdx >= 0 {
		insert := "\n" + compBaseIndent + "    cvm:\n" +
			compBaseIndent + "      enabled: true"
		var out strings.Builder
		for i, line := range patchedLines {
			out.WriteString(line)
			if i == systemInsertIdx {
				out.WriteString(insert)
			}
			if i < len(patchedLines)-1 {
				out.WriteString("\n")
			}
		}
		return out.String()
	}

	if lastCompLineIdx >= 0 {
		insert := "\n" + compBaseIndent + "  system:\n" +
			compBaseIndent + "    cvm:\n" +
			compBaseIndent + "      enabled: true"
		var out strings.Builder
		for i, line := range patchedLines {
			out.WriteString(line)
			if i == lastCompLineIdx {
				out.WriteString(insert)
			}
			if i < len(patchedLines)-1 {
				out.WriteString("\n")
			}
		}
		return out.String()
	}

	// fallback: append at end of file
	return patched + "\ncomponents:\n  system:\n    cvm:\n      enabled: true\n"
}
