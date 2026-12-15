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

// mockUDNSServerInstance / mockGSLBServerInstance 为 DNS E2E 共用 mock。
var (
	mockUDNSServerInstance *setup.MockUDNSServer
	mockGSLBServerInstance *setup.MockGSLBServer
)

// mockDNSPlatformPluginContainer 为同时指向 UDNS+GSLB mock 的临时 platform-plugin 容器。
const mockDNSPlatformPluginContainer = "bk-env-governance-platform-plugin-mock-dns"

// startMockDNSForDocker 启动 Mock UDNS 与 Mock GSLB。
// - 本地进程模式：复用 StartServices 已注入的 Current mock（不重建容器）
// - Docker 外部模式：**共用一次** platform-plugin 容器重建，同时 patch 两 api_url（TR-003 / D-006）
func startMockDNSForDocker(t testctx.T) {
	t.Helper()

	if mockUDNSServerInstance != nil && mockGSLBServerInstance != nil {
		return
	}

	if !usesExternalE2EBaseURL() {
		t.Log("Local-process E2E mode detected; StartServices already provisions Mock UDNS/GSLB, skipping Docker re-wire")
		mockUDNSServerInstance = setup.CurrentMockUDNSServer()
		mockGSLBServerInstance = setup.CurrentMockGSLBServer()
		if mockUDNSServerInstance == nil || mockGSLBServerInstance == nil {
			t.Skip("mock UDNS/GSLB server is not available in the current E2E mode")
		}
		return
	}

	mockUDNSServerInstance = setup.NewMockUDNSServer()
	if !mockUDNSServerInstance.DockerReachable() {
		mockUDNSServerInstance.Close()
		mockUDNSServerInstance = nil
		t.Skip("mock UDNS server could not bind to 0.0.0.0; docker-based DNS E2E cannot reach it")
	}

	mockGSLBServerInstance = setup.NewMockGSLBServer()
	if !mockGSLBServerInstance.DockerReachable() {
		mockUDNSServerInstance.Close()
		mockUDNSServerInstance = nil
		mockGSLBServerInstance.Close()
		mockGSLBServerInstance = nil
		t.Skip("mock GSLB server could not bind to 0.0.0.0; docker-based DNS E2E cannot reach it")
	}

	udnsURL := mockUDNSServerInstance.URL()
	_, udnsPort, _ := net.SplitHostPort(udnsURL[len("http://"):])
	dockerUDNSURL := fmt.Sprintf("http://host.docker.internal:%s", udnsPort)

	gslbURL := mockGSLBServerInstance.URL()
	_, gslbPort, _ := net.SplitHostPort(gslbURL[len("http://"):])
	dockerGSLBURL := fmt.Sprintf("http://host.docker.internal:%s", gslbPort)

	t.Logf("Mock UDNS at %s (docker: %s); Mock GSLB at %s (docker: %s)",
		udnsURL, dockerUDNSURL, gslbURL, dockerGSLBURL)

	origConfigPath := findPlatformPluginConfig()
	if origConfigPath == "" {
		closeDNSMocks()
		t.Skip("platform-plugin config not found; cannot re-wire for Mock DNS")
	}
	t.Logf("Found platform-plugin config: %s", origConfigPath)

	data, err := os.ReadFile(origConfigPath)
	if err != nil {
		closeDNSMocks()
		t.Skipf("cannot read platform-plugin config: %v", err)
	}
	patched := patchDNSConfig(string(data), dockerUDNSURL, dockerGSLBURL)

	absConfig, _ := filepath.Abs(origConfigPath)
	projectRoot := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(absConfig))))
	tmpDir, err := os.MkdirTemp(projectRoot, ".e2e-dns-mock-*")
	if err != nil {
		tmpDir, err = os.MkdirTemp("", "e2e-dns-mock-*")
		if err != nil {
			closeDNSMocks()
			t.Skipf("cannot create temp dir for Mock DNS re-wire: %v", err)
		}
	}
	tmpConfig := filepath.Join(tmpDir, "platform-plugin.yaml")
	if err := os.WriteFile(tmpConfig, []byte(patched), 0644); err != nil {
		os.RemoveAll(tmpDir)
		closeDNSMocks()
		t.Skipf("cannot write temp platform-plugin config: %v", err)
	}
	t.Logf("Temp DNS config written to %s", tmpConfig)
	_ = os.WriteFile("/tmp/dns_patched_config.yaml", []byte(patched), 0644)

	image := dockerInspectField("bk-env-governance-platform-plugin", "{{.Config.Image}}")
	if image == "" {
		os.RemoveAll(tmpDir)
		closeDNSMocks()
		t.Skip("cannot detect platform-plugin image; skipping Mock DNS re-wire")
	}

	dockerCmd("docker", "rm", "-f", mockDNSPlatformPluginContainer)
	dockerCmd("docker", "stop", "bk-env-governance-platform-plugin")

	dockerCmd("docker", "restart", "bk-env-governance-plugin")
	t.Log("Waiting for plugin-server to become ready...")
	time.Sleep(10 * time.Second)

	runArgs := []string{
		"run", "-d",
		"--name", mockDNSPlatformPluginContainer,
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
		closeDNSMocks()
		t.Skipf("docker run failed while re-wiring Mock DNS: %v\noutput: %s", runErr, string(out))
	}
	t.Logf("Mock DNS platform-plugin started: %s", strings.TrimSpace(string(out)))

	t.Cleanup(func() {
		dockerCmd("docker", "rm", "-f", mockDNSPlatformPluginContainer)
		dockerCmd("docker", "start", "bk-env-governance-platform-plugin")
		os.RemoveAll(tmpDir)
		closeDNSMocks()
	})

	t.Log("Waiting for mock platform-plugin (DNS) to register and stabilize...")
	time.Sleep(20 * time.Second)

	logOut, _ := exec.Command("docker", "logs", mockDNSPlatformPluginContainer).CombinedOutput()
	t.Logf("Mock platform-plugin (DNS) logs:\n%s", string(logOut))
}

func closeDNSMocks() {
	if mockUDNSServerInstance != nil {
		mockUDNSServerInstance.Close()
		mockUDNSServerInstance = nil
	}
	if mockGSLBServerInstance != nil {
		mockGSLBServerInstance.Close()
		mockGSLBServerInstance = nil
	}
}

// patchDNSConfig 同时替换 udns.api_url 与 gslb.api_url，并保证组件开关与 gslb.zones。
func patchDNSConfig(config, udnsMockURL, gslbMockURL string) string {
	lines := strings.Split(config, "\n")
	var result strings.Builder
	inUDNS := false
	inGSLB := false

	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")

		if trimmed == "udns:" || strings.HasPrefix(trimmed, "udns:") {
			inUDNS = true
			inGSLB = false
		} else if trimmed == "gslb:" || strings.HasPrefix(trimmed, "gslb:") {
			inGSLB = true
			inUDNS = false
		} else if len(trimmed) > 0 && trimmed[0] != '#' &&
			!strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "\t") {
			inUDNS = false
			inGSLB = false
		}

		if (inUDNS || inGSLB) && strings.HasPrefix(trimmed, "api_url:") {
			indent := line[:len(line)-len(trimmed)]
			url := udnsMockURL
			if inGSLB {
				url = gslbMockURL
			}
			result.WriteString(indent + "api_url: " + url + "\n")
			continue
		}
		result.WriteString(line + "\n")
	}

	patched := result.String()
	patched = ensureDNSComponentEnabled(patched, "udns")
	patched = ensureDNSComponentEnabled(patched, "gslb")
	patched = ensureGSLBZones(patched)
	return patched
}

func ensureDNSComponentEnabled(config, componentType string) string {
	marker := componentType + ":"
	inComponents := false
	inSystem := false
	compBaseIndent := ""
	hasEnabled := false

	lines := strings.Split(config, "\n")
	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "components:" || strings.HasPrefix(trimmed, "components:") {
			inComponents = true
			inSystem = false
			compBaseIndent = line[:len(line)-len(trimmed)]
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
			inSystem = true
			continue
		}
		if inSystem && strings.HasPrefix(trimmed, marker) {
			hasEnabled = true
			break
		}
	}
	if hasEnabled {
		return config
	}

	// 在 system: 块末尾插入
	inComponents = false
	inSystem = false
	insertIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "components:" || strings.HasPrefix(trimmed, "components:") {
			inComponents = true
			inSystem = false
			compBaseIndent = line[:len(line)-len(trimmed)]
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
			inSystem = true
			insertIdx = i
			continue
		}
		if inSystem {
			if strings.HasPrefix(line, compBaseIndent+"  ") &&
				!strings.HasPrefix(line, compBaseIndent+"    ") {
				break
			}
			insertIdx = i
		}
	}
	if insertIdx < 0 {
		return config + "\ncomponents:\n  system:\n    " + componentType + ":\n      enabled: true\n"
	}
	insert := "\n" + compBaseIndent + "    " + componentType + ":\n" +
		compBaseIndent + "      enabled: true"
	var out strings.Builder
	for i, line := range lines {
		out.WriteString(line)
		if i == insertIdx {
			out.WriteString(insert)
		}
		if i < len(lines)-1 {
			out.WriteString("\n")
		}
	}
	return out.String()
}

func ensureGSLBZones(config string) string {
	if strings.Contains(config, "base_domain:") && strings.Contains(config, "zones:") {
		return config
	}
	// 若 gslb.zones 缺失则追加默认 zone（对齐 docker 配置）
	if !strings.Contains(config, "\ngslb:") && !strings.Contains(config, "\ngslb:\n") {
		return config + "\ngslb:\n  zones:\n" +
			"    - name: \"example.com\"\n" +
			"      id: 447\n" +
			"      base_domain: \"bk-env-governance.example.com\"\n"
	}
	lines := strings.Split(config, "\n")
	inGSLB := false
	insertIdx := -1
	hasZones := false
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == "gslb:" || strings.HasPrefix(trimmed, "gslb:") {
			inGSLB = true
			insertIdx = i
			continue
		}
		if !inGSLB {
			continue
		}
		if len(trimmed) > 0 && trimmed[0] != '#' &&
			!strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "\t") {
			break
		}
		if strings.HasPrefix(trimmed, "zones:") {
			hasZones = true
			break
		}
		insertIdx = i
	}
	if hasZones || insertIdx < 0 {
		return config
	}
	insert := "\n  zones:\n    - name: \"example.com\"\n      id: 447\n      base_domain: \"bk-env-governance.example.com\""
	var out strings.Builder
	for i, line := range lines {
		out.WriteString(line)
		if i == insertIdx {
			out.WriteString(insert)
		}
		if i < len(lines)-1 {
			out.WriteString("\n")
		}
	}
	return out.String()
}
