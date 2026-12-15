// Package setup provides package functionality.
package setup

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/viper"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
)

// projectRoot returns the root directory of the project.
func projectRoot() string {
	_, file, _, _ := runtime.Caller(0)
	// file is tests/e2e/setup/services.go, go up 4 levels to get project root
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

// serviceNameMap maps service binary names to their etcd registration names
var serviceNameMap = map[string]string{
	"environment-server": "bk-env-governance.environment",
	"task-server":        "bk-env-governance.task",
	"audit-server":       "bk-env-governance.audit",
	"plugin-server":      "bk-env-governance.plugin",
	"platform-plugin":    "bk-env-governance.platform-plugin",
	"gateway":            "bk-env-governance.gateway",
}

// Services holds running service processes and endpoints.
type Services struct {
	GatewayHTTPPort int
	EnvHTTPPort     int
	TaskHTTPPort    int
	AuditHTTPPort   int
	PluginHTTPPort  int

	// platformPluginEndpoint 是当前测试轮次中启动的 platform-plugin 的 gRPC 端点
	// 用于在 WaitForReady 中精确匹配实例，避免选到上轮遗留的旧实例
	platformPluginEndpoint string

	// mockExtAPIServer 模拟 BCS 项目 / 蓝盾 / IAM 网关
	mockExtAPIServer *MockExtAPIServer
	// mockDBMServer E2E 测试使用的 Mock DBM HTTP Server
	mockDBMServer *MockDBMServer
	// mockBCSServer E2E 测试使用的 Mock BCS HTTP Server
	mockBCSServer *MockBCSServer
	// mockRainbowServer E2E 测试使用的 Mock Rainbow Admin API Server
	mockRainbowServer *MockRainbowServer
	// mockUDNSServer E2E 测试使用的 Mock UDNS HTTP Server
	mockUDNSServer *MockUDNSServer
	// mockGSLBServer E2E 测试使用的 Mock GSLB HTTP Server
	mockGSLBServer *MockGSLBServer
	// mockE2BServer Mock E2B 控制面与数据面
	mockE2BServer *MockE2BServer
	// mockHCMServer Mock HCM（本地进程模式下的 CVM 等 HCM 组件）
	mockHCMServer *MockHCmServer
	// mockBKSopsServer 必须在 plugin-server 配置写入和进程启动前创建。
	mockBKSopsServer *httptest.Server
	// mockLoginServer 模拟蓝鲸登录，供 Cookie 登录拿用户态凭证。
	mockLoginServer *httptest.Server
	// gatewayToken 就绪探测用的平台 JWT（与 E2E 默认客户端同一套密钥）。
	gatewayToken string

	processes []*exec.Cmd
	logDir    string
}

func cleanupLogDir(logDir string) {
	if logDir == "" {
		return
	}
	if os.Getenv("E2E_KEEP_LOGS") == "1" {
		fmt.Printf("E2E logs preserved at %s\n", logDir)
		return
	}
	_ = os.RemoveAll(logDir)
}

func cleanupConfigDir(cfgDir string) {
	if cfgDir == "" {
		return
	}
	_ = os.RemoveAll(cfgDir)
}

// StartServices starts backend services using generated configs.
// production-readonly 外部只读模式禁止调用本函数（见 e2e.startEnv 对 ReadonlyExternal 的短路）。
func StartServices(ctx context.Context, containers *Containers) (*Services, error) {
	if containers == nil {
		return nil, fmt.Errorf("containers are required")
	}

	logDir, err := os.MkdirTemp("", "bk-env-e2e-logs-*")
	if err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}

	cfgDir, err := os.MkdirTemp("", "bk-env-e2e-config-*")
	if err != nil {
		cleanupLogDir(logDir)
		return nil, fmt.Errorf("create config dir: %w", err)
	}

	// 预先分配所有端口并持有监听器，避免 freePort() 的 TOCTOU 竞态：
	// freePort() 关闭 listener 后到服务真正 bind 之间存在时间窗口，
	// 其他进程可能抢占该端口。通过持有 listener 直到服务进程启动后再释放来消除竞态。
	portAlloc, err := allocatePorts()
	if err != nil {
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, fmt.Errorf("allocate ports: %w", err)
	}

	mockExtAPI := NewCurrentMockExtAPIServer()
	mockExtAPI.JOBRequireUserToken(true)
	envConfigPath, envHTTPPort, err := writeServerConfigWithPorts(
		cfgDir, "environment-server", containers, portAlloc, "", mockExtAPI.URLTmpl(),
	)
	if err != nil {
		mockExtAPI.Close()
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}
	taskConfigPath, taskHTTPPort, err := writeServerConfigWithPorts(cfgDir, "task-server", containers, portAlloc, "", "")
	if err != nil {
		mockExtAPI.Close()
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}
	auditConfigPath, auditHTTPPort, err := writeServerConfigWithPorts(
		cfgDir, "audit-server", containers, portAlloc, "", "",
	)
	if err != nil {
		mockExtAPI.Close()
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}
	mockBKSops := newMockBKSopsServer()
	pluginConfigPath, pluginHTTPPort, err := writeServerConfigWithPorts(
		cfgDir, "plugin-server", containers, portAlloc, mockBKSops.URL, "",
	)
	if err != nil {
		mockExtAPI.Close()
		mockBKSops.Close()
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}

	mockLogin := NewMockLoginServer()
	gatewayConfigPath, gatewayHTTPPort, gatewayToken, err := writeGatewayConfigWithPorts(
		cfgDir, containers, portAlloc, mockLogin.URL,
	)
	if err != nil {
		mockExtAPI.Close()
		mockBKSops.Close()
		mockLogin.Close()
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}

	// 读取 plugin-server 和 environment-server 的 gRPC 端口，供 platform-plugin 自注册使用
	pluginGRPCPort, err := readGRPCPortFromConfig(pluginConfigPath)
	if err != nil {
		mockBKSops.Close()
		mockLogin.Close()
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, fmt.Errorf("read plugin-server grpc port: %w", err)
	}
	envGRPCPort, err := readGRPCPortFromConfig(envConfigPath)
	if err != nil {
		mockBKSops.Close()
		mockLogin.Close()
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, fmt.Errorf("read environment-server grpc port: %w", err)
	}

	// 启动 Mock DBM HTTP Server（E2E 测试不依赖真实 DBM API）
	mockDBM := NewCurrentMockDBMServer()

	// 启动 Mock BCS HTTP Server（E2E 测试不依赖真实 BCS 集群）
	mockBCS := NewMockBCSServer()

	// 启动 Mock Rainbow Admin API Server
	mockRainbow := NewMockRainbowServer()

	// 启动 Mock UDNS / GSLB（本地进程模式注入 api_url；与 dns_mock_setup 共用）
	mockUDNS := NewCurrentMockUDNSServer()
	mockGSLB := NewCurrentMockGSLBServer()

	// 启动 Mock E2B / Mock HCM（沙箱载体与 CVM 载体上的二进制应用全链路）；沙箱实例由 Mock BCS 承载
	mockE2B := NewCurrentMockE2BServer(mockBCS.Sandbox)
	mockHCM := NewCurrentMockHCmServer()

	platformPluginConfigPath, err := writePlatformPluginConfig(
		cfgDir,
		pluginGRPCPort,
		envGRPCPort,
		portAlloc,
		platformPluginMockURLs{
			DBM:           mockDBM.URL(),
			BCS:           mockBCS.URL(),
			Rainbow:       mockRainbow.URL(),
			UDNS:          mockUDNS.URL(),
			GSLB:          mockGSLB.URL(),
			ExtAPIURLTmpl: mockExtAPI.URLTmpl(),
			TxCMDB:        mockExtAPI.URL(),
			E2B:           mockE2B.URL(),
			HCM:           mockHCM.URL(),
		},
	)
	if err != nil {
		mockBKSops.Close()
		mockLogin.Close()
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}

	platformPluginGRPCPort, err := readGRPCPortFromConfig(platformPluginConfigPath)
	if err != nil {
		mockBKSops.Close()
		mockLogin.Close()
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, fmt.Errorf("read platform-plugin grpc port: %w", err)
	}
	platformPluginEndpoint := fmt.Sprintf("127.0.0.1:%d", platformPluginGRPCPort)

	services := &Services{
		GatewayHTTPPort:        gatewayHTTPPort,
		EnvHTTPPort:            envHTTPPort,
		TaskHTTPPort:           taskHTTPPort,
		AuditHTTPPort:          auditHTTPPort,
		PluginHTTPPort:         pluginHTTPPort,
		platformPluginEndpoint: platformPluginEndpoint,
		mockExtAPIServer:       mockExtAPI,
		mockDBMServer:          mockDBM,
		mockBCSServer:          mockBCS,
		mockRainbowServer:      mockRainbow,
		mockUDNSServer:         mockUDNS,
		mockGSLBServer:         mockGSLB,
		mockE2BServer:          mockE2B,
		mockHCMServer:          mockHCM,
		mockBKSopsServer:       mockBKSops,
		mockLoginServer:        mockLogin,
		gatewayToken:           gatewayToken,
		logDir:                 logDir,
	}

	if err := runMigrations(ctx, envConfigPath, logDir); err != nil {
		portAlloc.closeAll()
		services.Stop()
		cleanupConfigDir(cfgDir)
		return nil, err
	}

	// 服务进程启动前释放所有持有的监听器，让服务进程能绑定这些端口。
	// 由于配置已写入且端口是我们分配的，这个窗口极短，竞态风险极低。
	portAlloc.closeAll()

	if err := services.startProcess(ctx, "environment-server", "./cmd/environment-server", envConfigPath); err != nil {
		services.Stop()
		cleanupConfigDir(cfgDir)
		return nil, err
	}
	if err := services.startProcess(ctx, "task-server", "./cmd/task-server", taskConfigPath); err != nil {
		services.Stop()
		cleanupConfigDir(cfgDir)
		return nil, err
	}
	if err := services.startProcess(ctx, "audit-server", "./cmd/audit-server", auditConfigPath); err != nil {
		services.Stop()
		cleanupConfigDir(cfgDir)
		return nil, err
	}
	if err := services.startProcess(ctx, "plugin-server", "./cmd/plugin-server", pluginConfigPath); err != nil {
		services.Stop()
		cleanupConfigDir(cfgDir)
		return nil, err
	}

	// platform-plugin 启动时向 plugin-server 注册插件、向 environment-server 注册系统模板。
	// 两个端口均就绪后再启动，避免首轮模板注册因连接拒绝而失败。
	pluginGRPCAddr := fmt.Sprintf("127.0.0.1:%d", pluginGRPCPort)
	if err := waitForTCPReady(ctx, pluginGRPCAddr, 30*time.Second); err != nil {
		services.Stop()
		cleanupConfigDir(cfgDir)
		return nil, fmt.Errorf("plugin-server gRPC not ready: %w", err)
	}
	envGRPCAddr := fmt.Sprintf("127.0.0.1:%d", envGRPCPort)
	if err := waitForTCPReady(ctx, envGRPCAddr, 30*time.Second); err != nil {
		services.Stop()
		cleanupConfigDir(cfgDir)
		return nil, fmt.Errorf("environment-server gRPC not ready: %w", err)
	}

	if err := services.startProcess(
		ctx,
		"platform-plugin",
		"./cmd/platform-plugin",
		platformPluginConfigPath,
	); err != nil {
		services.Stop()
		cleanupConfigDir(cfgDir)
		return nil, err
	}
	if err := services.startProcess(ctx, "gateway", "./cmd/gateway", gatewayConfigPath); err != nil {
		services.Stop()
		cleanupConfigDir(cfgDir)
		return nil, err
	}

	return services, nil
}

func (s *Services) attachGatewayAuth(req *http.Request) {
	if s == nil || s.gatewayToken == "" {
		return
	}
	req.Header.Set("Authorization", "Bearer "+s.gatewayToken)
}

// WaitForReady waits until gateway is ready to serve requests.
func (s *Services) WaitForReady(ctx context.Context) error {
	if s == nil {
		return fmt.Errorf("services not initialized")
	}
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", s.GatewayHTTPPort)
	// 只检查 spaces 接口，该接口即使数据库为空也能正常返回空列表
	// 注意：tasks/pending-approvals 是获取特定任务的接口，任务不存在会返回错误
	targetURLs := []string{
		fmt.Sprintf("%s/api/v1/spaces?page=1&pageSize=1", baseURL),
	}

	client := &http.Client{Timeout: 2 * time.Second}
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	timeout := time.NewTimer(60 * time.Second)
	defer timeout.Stop()

	var lastErr error
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			// Print service logs on timeout
			s.printLogs()
			return fmt.Errorf("timeout waiting for gateway readiness, last error: %v", lastErr)
		case <-ticker.C:
			ready := true
			for _, targetURL := range targetURLs {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
				if err != nil {
					lastErr = err
					ready = false
					break
				}
				s.attachGatewayAuth(req)
				resp, err := client.Do(req)
				if err != nil {
					lastErr = err
					ready = false
					break
				}
				body, _ := io.ReadAll(resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode >= 500 {
					lastErr = fmt.Errorf(
						"http status %d for %s body=%s",
						resp.StatusCode, targetURL, truncateForLog(string(body), 256),
					)
					ready = false
					break
				}
			}
			if ready {
				goto gatewayReady
			}
		}
	}

gatewayReady:
	// 等待 platform-plugin 实例通过心跳变为 healthy 状态
	// 实例注册后初始状态为 unknown，需要收到心跳后才变为 healthy
	if err := s.waitForPluginHealthy(ctx, baseURL, client, s.platformPluginEndpoint); err != nil {
		s.printLogs()
		return fmt.Errorf("timeout waiting for platform-plugin to become healthy: %w", err)
	}

	return nil
}

// waitForPluginHealthy 等待 platform-plugin 注册并至少有一个活跃实例且心跳成功。
// 找到 platform-plugin 的 ID 后，查询其实例列表，若存在与 expectedEndpoint 匹配的 healthy 实例即视为就绪。
// 就绪后会清理 DB 中所有不匹配 expectedEndpoint 的旧实例，防止 plugin-server 选到无法连接的旧实例。
func (s *Services) waitForPluginHealthy(
	ctx context.Context,
	baseURL string,
	client *http.Client,
	expectedEndpoint string,
) error {
	pluginListURL := fmt.Sprintf("%s/api/v1/plugins?page=1&pageSize=20", baseURL)

	timeout := time.NewTimer(60 * time.Second)
	defer timeout.Stop()
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout.C:
			return fmt.Errorf("platform-plugin instance did not become healthy within 60s")
		case <-ticker.C:
			pluginID, err := s.findPluginID(ctx, client, pluginListURL, "platform-plugin")
			if err != nil || pluginID == "" {
				continue
			}
			instanceListURL := fmt.Sprintf("%s/api/v1/plugins/%s/instances", baseURL, pluginID)
			if s.hasHealthyInstance(ctx, client, instanceListURL, expectedEndpoint) {
				// 验证 platform-plugin 端口实际可达
				if expectedEndpoint != "" {
					if err := verifyTCPReachable(expectedEndpoint, 3*time.Second); err != nil {
						fmt.Printf("[E2E] WARNING: platform-plugin endpoint %s not TCP-reachable: %v\n", expectedEndpoint, err)
						continue
					}
				}
				// 清理上轮测试遗留的旧实例，避免 plugin-server 负载均衡选到已失效的实例
				s.cleanupStaleInstances(ctx, client, baseURL, pluginID, expectedEndpoint)
				return nil
			}
		}
	}
}

// verifyTCPReachable 检查 TCP 端点是否可达
func verifyTCPReachable(endpoint string, timeout time.Duration) error {
	conn, err := net.DialTimeout("tcp", endpoint, timeout)
	if err != nil {
		return err
	}
	conn.Close()
	return nil
}

// waitForTCPReady 轮询等待 TCP 端点可达，直到超时
func waitForTCPReady(ctx context.Context, endpoint string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			conn, err := net.DialTimeout("tcp", endpoint, time.Second)
			if err == nil {
				conn.Close()
				return nil
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("timeout waiting for %s to be reachable: %w", endpoint, err)
			}
		}
	}
}

// cleanupStaleInstances 注销 DB 中所有不匹配 currentEndpoint 的旧 platform-plugin 实例
func (s *Services) cleanupStaleInstances(
	ctx context.Context,
	client *http.Client,
	baseURL, pluginID, currentEndpoint string,
) {
	instanceListURL := fmt.Sprintf("%s/api/v1/plugins/%s/instances", baseURL, pluginID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, instanceListURL, nil)
	if err != nil {
		return
	}
	s.attachGatewayAuth(req)
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return
	}
	if data, ok := payload["data"]; ok {
		if dataMap, ok := data.(map[string]interface{}); ok {
			payload = dataMap
		}
	}
	instances, _ := payload["instances"].([]interface{})
	for _, inst := range instances {
		instance, ok := inst.(map[string]interface{})
		if !ok {
			continue
		}
		endpoint, _ := instance["endpoint"].(string)
		if endpoint == currentEndpoint {
			continue
		}
		instanceID, _ := instance["instanceId"].(string)
		if instanceID == "" {
			instanceID, _ = instance["instance_id"].(string)
		}
		if instanceID == "" {
			continue
		}
		// 注销旧实例（忽略错误，尽力清理）
		deregURL := fmt.Sprintf("%s/api/v1/plugins/%s/instances/%s", baseURL, pluginID, instanceID)
		delReq, err := http.NewRequestWithContext(ctx, http.MethodDelete, deregURL, nil)
		if err != nil {
			continue
		}
		s.attachGatewayAuth(delReq)
		delResp, err := client.Do(delReq)
		if err == nil {
			_ = delResp.Body.Close()
		}
	}
}

// findPluginID 从插件列表中找到指定名称的插件 ID
func (s *Services) findPluginID(ctx context.Context, client *http.Client, pluginListURL, name string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pluginListURL, nil)
	if err != nil {
		return "", err
	}
	s.attachGatewayAuth(req)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", err
	}
	if data, ok := payload["data"]; ok {
		if dataMap, ok := data.(map[string]interface{}); ok {
			payload = dataMap
		}
	}
	plugins, _ := payload["plugins"].([]interface{})
	for _, p := range plugins {
		plugin, ok := p.(map[string]interface{})
		if !ok {
			continue
		}
		if n, _ := plugin["name"].(string); n == name {
			id, _ := plugin["id"].(string)
			return id, nil
		}
	}
	return "", nil
}

// hasHealthyInstance 检查给定实例列表 URL 中是否存在与 expectedEndpoint 匹配的 healthy 实例
// 同时验证实例最近心跳时间在 60 秒内，以排除上一轮测试遗留的过期 healthy 实例
func (s *Services) hasHealthyInstance(
	ctx context.Context,
	client *http.Client,
	instanceListURL, expectedEndpoint string,
) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, instanceListURL, nil)
	if err != nil {
		return false
	}
	s.attachGatewayAuth(req)
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	var payload map[string]interface{}
	if err := json.Unmarshal(body, &payload); err != nil {
		return false
	}
	if data, ok := payload["data"]; ok {
		if dataMap, ok := data.(map[string]interface{}); ok {
			payload = dataMap
		}
	}
	instances, _ := payload["instances"].([]interface{})
	for _, inst := range instances {
		instance, ok := inst.(map[string]interface{})
		if !ok {
			continue
		}
		// 检查 endpoint 是否与当前测试的 platform-plugin 匹配
		if expectedEndpoint != "" {
			endpoint, _ := instance["endpoint"].(string)
			if endpoint != expectedEndpoint {
				continue
			}
		}
		// 实例的健康状态在 health.status 嵌套字段中
		health, ok := instance["health"].(map[string]interface{})
		if !ok {
			continue
		}
		if status, _ := health["status"].(string); status != "healthy" {
			continue
		}
		// 检查最近心跳时间，排除上轮测试遗留的过期实例（心跳时间超过 60 秒）
		if lastHB, ok := health["lastHeartbeatAt"].(string); ok && lastHB != "" {
			t, err := time.Parse(time.RFC3339Nano, lastHB)
			if err == nil && time.Since(t) > 60*time.Second {
				continue
			}
		}
		return true
	}
	return false
}

func (s *Services) printLogs() {
	if s.logDir == "" {
		return
	}
	files, _ := os.ReadDir(s.logDir)
	for _, f := range files {
		content, err := os.ReadFile(filepath.Join(s.logDir, f.Name()))
		if err == nil && len(content) > 0 {
			// Only print last 100 lines to avoid overwhelming output
			lines := lastNLines(string(content), 100)
			fmt.Printf("\n=== %s (last 100 lines) ===\n%s\n", f.Name(), lines)
		}
	}
}

// lastNLines returns the last n lines of s.
func lastNLines(s string, n int) string {
	lines := make([]string, 0, n)
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[len(lines)-n:], "\n")
}

func truncateForLog(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// Stop stops all running service processes.
func (s *Services) Stop() {
	if s == nil {
		return
	}
	for _, cmd := range s.processes {
		if cmd.Process != nil {
			waitDone := make(chan error, 1)
			go func(c *exec.Cmd) {
				waitDone <- c.Wait()
			}(cmd)

			if err := signalProcessGroup(cmd.Process.Pid, syscall.SIGINT); err != nil {
				_ = cmd.Process.Signal(os.Interrupt)
			}
			select {
			case <-waitDone:
			case <-time.After(5 * time.Second):
				if err := signalProcessGroup(cmd.Process.Pid, syscall.SIGKILL); err != nil {
					_ = cmd.Process.Kill()
				}
				<-waitDone
			}
		}
	}
	if s.logDir != "" {
		cleanupLogDir(s.logDir)
	}
	if s.mockExtAPIServer != nil {
		s.mockExtAPIServer.Close()
	}
	if s.mockDBMServer != nil {
		s.mockDBMServer.Close()
	}
	if s.mockBCSServer != nil {
		s.mockBCSServer.Close()
	}
	if s.mockRainbowServer != nil {
		s.mockRainbowServer.Close()
	}
	if s.mockUDNSServer != nil {
		s.mockUDNSServer.Close()
	}
	if s.mockGSLBServer != nil {
		s.mockGSLBServer.Close()
	}
	if s.mockE2BServer != nil {
		s.mockE2BServer.Close()
	}
	if s.mockHCMServer != nil {
		s.mockHCMServer.Close()
	}
	if s.mockBKSopsServer != nil {
		s.mockBKSopsServer.Close()
	}
	if s.mockLoginServer != nil {
		s.mockLoginServer.Close()
	}
}

func (s *Services) startProcess(ctx context.Context, name, cmdPath, configPath string) error {
	logFile := filepath.Join(s.logDir, fmt.Sprintf("%s.log", name))
	file, err := os.Create(logFile)
	if err != nil {
		return fmt.Errorf("create log file for %s: %w", name, err)
	}

	root := projectRoot()
	// 使用 exec.Command 而不是 exec.CommandContext，避免 WaitForReady 完成后 ctx 取消时进程被意外 kill。
	// 进程生命周期由 Stop() 管理（发送 SIGINT/SIGKILL）。
	cmd := exec.Command("go", "run", cmdPath, "-config", configPath)
	setProcessGroup(cmd)
	cmd.Dir = root

	// Set SERVICE_NAME and SERVICE_VERSION via environment variables
	// to ensure viper's AutomaticEnv uses correct values
	serviceName := serviceNameMap[name]
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("SERVICE_NAME=%s", serviceName),
		"SERVICE_VERSION=v1.0.0",
		"TZ=UTC",
	)
	// environment-server / task-server link encryptv2 → crypto-golang-sdk (CGO/OpenSSL).
	// On Apple Silicon with only x86_64 Homebrew OpenSSL, force amd64 + CGO flags.
	if name == "environment-server" || name == "task-server" {
		cmd.Env = appendOpenSSLCGOEnv(cmd.Env)
	}

	cmd.Stdout = file
	cmd.Stderr = file

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", name, err)
	}
	s.processes = append(s.processes, cmd)
	return nil
}

// appendOpenSSLCGOEnv enables linking crypto-golang-sdk (SM4/AES-GCM via OpenSSL).
// Prefer OPENSSL_ROOT_DIR / Homebrew openssl@3; on darwin/arm64 with only x86_64
// OpenSSL bottles, force GOARCH=amd64 so the linker matches the library arch.
func appendOpenSSLCGOEnv(env []string) []string {
	opensslRoot := os.Getenv("OPENSSL_ROOT_DIR")
	if opensslRoot == "" {
		for _, candidate := range []string{
			"/opt/homebrew/opt/openssl@3",
			"/usr/local/opt/openssl@3",
			"/usr/local/opt/openssl",
		} {
			if _, err := os.Stat(filepath.Join(candidate, "lib")); err == nil {
				opensslRoot = candidate
				break
			}
		}
	}
	if opensslRoot == "" {
		return env
	}
	env = append(env,
		"CGO_ENABLED=1",
		"CGO_CFLAGS=-I"+filepath.Join(opensslRoot, "include"),
		"CGO_LDFLAGS=-L"+filepath.Join(opensslRoot, "lib")+" -lssl -lcrypto",
	)
	if runtime.GOARCH == "arm64" && strings.Contains(opensslRoot, "/usr/local/") {
		env = append(env, "GOARCH=amd64")
	}
	return env
}

func runMigrations(ctx context.Context, envConfigPath, logDir string) error {
	logFile := filepath.Join(logDir, "migrate.log")
	file, err := os.Create(logFile)
	if err != nil {
		return fmt.Errorf("create migration log file: %w", err)
	}
	root := projectRoot()
	cmd := exec.CommandContext(ctx, "go", "run", "./cmd/migrate", "-config", envConfigPath)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "TZ=UTC")
	cmd.Stdout = file
	cmd.Stderr = file
	if err := cmd.Run(); err != nil {
		// Read log file for details
		_ = file.Close()
		logContent, _ := os.ReadFile(logFile)
		return fmt.Errorf("run migrations: %w\nlog output:\n%s", err, string(logContent))
	}
	return nil
}

func writeServerConfigWithPorts(
	cfgDir, serviceName string,
	containers *Containers,
	alloc *portAllocator,
	bksopsURL, extAPIURLTmpl string,
) (string, int, error) {
	var (
		cfg any
		err error
	)

	root := projectRoot()
	switch serviceName {
	case "environment-server":
		cfg, err = config.LoadEnvironmentServerConfig(filepath.Join(root, "configs/environment-server.yaml"))
	case "task-server":
		cfg, err = config.LoadTaskServerConfig(filepath.Join(root, "configs/task-server.yaml"))
	case "audit-server":
		cfg, err = config.LoadAuditServerConfig(filepath.Join(root, "configs/audit-server.yaml"))
	case "plugin-server":
		cfg, err = config.LoadPluginServerConfig(filepath.Join(root, "configs/plugin-server.yaml"))
	default:
		return "", 0, fmt.Errorf("unknown service: %s", serviceName)
	}
	if err != nil {
		return "", 0, fmt.Errorf("load config for %s: %w", serviceName, err)
	}

	switch c := cfg.(type) {
	case *config.EnvironmentServerConfig:
		applyBaseOverridesWithAlloc(&c.BaseConfig, containers, alloc)
		c.Service.Name = serviceNameMap[serviceName]
		c.Service.Version = "v1.0.0"
		applyDatabaseOverrides(&c.Database, containers)
		// Bypass CMDB business role check in E2E — CMDB is not available in the test environment
		c.SpaceAuth.BypassBusinessRoleCheck = true
		if extAPIURLTmpl != "" {
			c.ExtAPI.BkAPIGW.URLTmpl = extAPIURLTmpl
			if c.ExtAPI.BkAPIGW.AppCode == "" {
				c.ExtAPI.BkAPIGW.AppCode = "bk-env-governance"
			}
			if c.ExtAPI.BkAPIGW.AppSecret == "" {
				c.ExtAPI.BkAPIGW.AppSecret = "secret"
			}
			c.Edition = config.EditionTE
		} else if c.ExtAPI.BkAPIGW.URLTmpl == "" {
			c.ExtAPI.BkAPIGW.URLTmpl = "http://127.0.0.1:1/api/{{ apiName }}/{{ stage }}"
		}
		// IAM 客户端构造期必填。E2E 不打真实权限中心，只保证装配能通过。
		if c.ExtAPI.IAM.SystemID == "" {
			c.ExtAPI.IAM.SystemID = "bk-env"
		}
		if c.ExtAPI.IAM.BCSSystemID == "" {
			c.ExtAPI.IAM.BCSSystemID = "bcs"
		}
		// Credential SM4 path: exercise encryptv2 end-to-end (create → get-data → verify).
		c.Encrypt = config.EncryptConfig{
			Algorithm: "SM4",
			Key:       "0123456789abcdef",
		}
		// 托管用户 access_token：Cookie 登录时经 auth_api mock 换取，供 binary-app 以发起人身份调 JOB。
		if mockExtAPI := CurrentMockExtAPIServer(); extAPIURLTmpl != "" && mockExtAPI != nil {
			c.UserToken.Enabled = true
			c.UserToken.AuthAPIURL = mockExtAPI.AuthAPIURL()
			c.UserToken.ObserveThrottle = time.Second
			c.UserToken.RefreshEnabled = false
		}
		return writeConfig(cfgDir, serviceName, c, int(c.Server.HTTP.Port))
	case *config.TaskServerConfig:
		applyBaseOverridesWithAlloc(&c.BaseConfig, containers, alloc)
		c.Service.Name = serviceNameMap[serviceName]
		c.Service.Version = "v1.0.0"
		applyDatabaseOverrides(&c.Database, containers)
		// 策略敏感字段（账号密码）由 environment-server 以 SM4 加密落库，task-server 用相同密钥解密
		c.Encrypt = config.EncryptConfig{
			Algorithm: "SM4",
			Key:       "0123456789abcdef",
		}
		return writeConfig(cfgDir, serviceName, c, int(c.Server.HTTP.Port))
	case *config.AuditServerConfig:
		applyBaseOverridesWithAlloc(&c.BaseConfig, containers, alloc)
		c.Service.Name = serviceNameMap[serviceName]
		c.Service.Version = "v1.0.0"
		applyDatabaseOverrides(&c.Database, containers)
		return writeConfig(cfgDir, serviceName, c, int(c.Server.HTTP.Port))
	case *config.PluginServerConfig:
		applyBaseOverridesWithAlloc(&c.BaseConfig, containers, alloc)
		c.Service.Name = serviceNameMap[serviceName]
		c.Service.Version = "v1.0.0"
		applyDatabaseOverrides(&c.Database, containers)
		applyBKSopsE2EConfig(c, bksopsURL)
		return writeConfig(cfgDir, serviceName, c, int(c.Server.HTTP.Port))
	default:
		return "", 0, fmt.Errorf("unsupported config type for %s", serviceName)
	}
}

func writeGatewayConfigWithPorts(
	cfgDir string,
	containers *Containers,
	alloc *portAllocator,
	loginHost string,
) (string, int, string, error) {
	cfg, err := config.LoadGatewayConfig(filepath.Join(projectRoot(), "configs/gateway.yaml"))
	if err != nil {
		return "", 0, "", fmt.Errorf("load gateway config: %w", err)
	}

	applyBaseOverridesWithAlloc(&cfg.BaseConfig, containers, alloc)
	cfg.Service.Name = "bk-env-governance.gateway"
	cfg.Service.Version = "v1.0.0"
	cfg.Login.Enabled = true
	cfg.Login.Host = loginHost
	cfg.Login.InnerHost = loginHost
	cfg.JWT = config.JWTConfig{
		Enabled:       true,
		SecretKey:     "bk-env-governance-e2e-only-fixed-jwt-secret",
		Issuer:        "bk-env-governance-e2e",
		AccessExpiry:  2 * time.Hour,
		RefreshExpiry: 24 * time.Hour,
	}
	token, err := middleware.GenerateAccessToken(cfg.JWT, &bklogin.UserInfo{
		BkUID:       "e2e-user",
		Username:    "e2e-user",
		DisplayName: "E2E Admin",
	})
	if err != nil {
		return "", 0, "", fmt.Errorf("generate gateway probe token: %w", err)
	}
	cfgPath, port, err := writeConfig(cfgDir, "gateway", cfg, int(cfg.Server.HTTP.Port))
	if err != nil {
		return "", 0, "", err
	}
	return cfgPath, port, token, nil
}

func applyBaseOverridesWithAlloc(cfg *config.BaseConfig, containers *Containers, alloc *portAllocator) {
	cfg.Server.GRPC.Port = uint(alloc.pop())
	cfg.Server.HTTP.Port = uint(alloc.pop())
	cfg.Server.HTTP.MetricPort = uint(alloc.pop())
	// 本地 E2E 进程监听 0.0.0.0，但 grpc-gateway / registry 回环 dial 必须使用 127.0.0.1；
	// 否则 macOS/OrbStack 上 dial 0.0.0.0 或 hairpin 到 192.168.255.10 可能命中 HTTP 端口，触发 503 UNAVAILABLE。
	if cfg.Server.GRPC.Address == "0.0.0.0" {
		cfg.Server.GRPC.Address = "127.0.0.1"
	}
	cfg.Registry.Etcd.Endpoints = []string{containers.EtcdEndpoint}
}

func applyDatabaseOverrides(db *config.DatabaseConfig, containers *Containers) {
	// Use 127.0.0.1 instead of localhost to avoid DNS resolution issues with colima
	host := containers.MySQLHost
	if host == "localhost" {
		host = "127.0.0.1"
	}
	db.Host = host
	db.Port = containers.MySQLPort
	db.Username = containers.MySQLUser
	db.Password = containers.MySQLPassword
	db.Database = containers.MySQLDatabase
	if db.Charset == "" {
		db.Charset = "utf8mb4"
	}
}

func writeConfig(cfgDir, name string, cfg any, httpPort int) (string, int, error) {
	// Use viper to write config with correct field names
	v := viper.New()
	v.SetConfigType("yaml")

	// Convert struct to map using mapstructure-aware conversion
	cfgMap := structToMap(cfg)
	for k, val := range cfgMap {
		v.Set(k, val)
	}

	path := filepath.Join(cfgDir, fmt.Sprintf("%s.yaml", name))
	if err := v.WriteConfigAs(path); err != nil {
		return "", 0, fmt.Errorf("write %s config: %w", name, err)
	}

	// Re-read the config to verify the port was written correctly
	// This ensures the returned port matches what the service will actually use
	actualPort, err := readHTTPPortFromConfig(path)
	if err != nil {
		return "", 0, fmt.Errorf("verify %s config: %w", name, err)
	}
	if actualPort != httpPort {
		return "", 0, fmt.Errorf("%s config port mismatch: expected %d, got %d", name, httpPort, actualPort)
	}

	return path, actualPort, nil
}

// readHTTPPortFromConfig reads the HTTP port from a config file
func readHTTPPortFromConfig(path string) (int, error) {
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return 0, err
	}
	return v.GetInt("server.http.port"), nil
}

// readGRPCPortFromConfig reads the gRPC port from a config file
func readGRPCPortFromConfig(path string) (int, error) {
	v := viper.New()
	v.SetConfigFile(path)
	if err := v.ReadInConfig(); err != nil {
		return 0, err
	}
	return v.GetInt("server.grpc.port"), nil
}

// E2ESandboxClusterName E2E 平台插件配置中登记的默认沙箱集群名。
const E2ESandboxClusterName = "e2e-pvm"

// platformPluginMockURLs platform-plugin 外部依赖的 Mock 地址；字段非空时覆盖配置文件中的对应地址。
type platformPluginMockURLs struct {
	DBM     string // dbm.api_url
	BCS     string // bcs.api_url
	Rainbow string // rainbow.endpoint
	UDNS    string // udns.api_url
	GSLB    string // gslb.api_url
	// ExtAPIURLTmpl extapi.bk_apigw.url_tmpl（含作业平台 JOB）
	ExtAPIURLTmpl string
	// TxCMDB extapi.txcmdb.base_url（沙箱交付的内部 CMDB）
	TxCMDB string
	// E2B 默认沙箱集群的 e2b.api_url / e2b.sandbox_url
	E2B string
	// HCM hcm.api_url（非空时注册 CVM/CLB/COS/TargetGroup/Listener 插件）
	HCM string
}

// writePlatformPluginConfig writes the platform-plugin config file.
// pluginServerGRPCPort: plugin-server 的 gRPC 端口，用于插件自注册和心跳
// envServerGRPCPort: environment-server 的 gRPC 端口，用于组件模版自注册
func writePlatformPluginConfig(
	cfgDir string,
	pluginServerGRPCPort, envServerGRPCPort int,
	alloc *portAllocator,
	mocks platformPluginMockURLs,
) (string, error) {
	root := projectRoot()

	// E2E 环境中敏感字段为空（生产环境通过环境变量注入），
	// 临时设置 dummy 值使 validateConfig 通过。
	e2eDummyEnvs := map[string]string{
		"BCS_TOKEN":      "e2e-dummy-token",
		"UDNS_APP_TOKEN": "e2e-dummy-token",
	}
	for k, v := range e2eDummyEnvs {
		prev, had := os.LookupEnv(k)
		os.Setenv(k, v)
		defer func(key, old string, existed bool) {
			if existed {
				os.Setenv(key, old)
			} else {
				os.Unsetenv(key)
			}
		}(k, prev, had)
	}

	cfg, err := pluginconfig.LoadConfig(filepath.Join(root, "configs/platform-plugin.yaml"))
	if err != nil {
		return "", fmt.Errorf("load config for platform-plugin: %w", err)
	}

	// 分配动态端口（使用 portAllocator 持有，避免竞态）
	cfg.Server.GRPC.Port = uint(alloc.pop())
	cfg.Server.GRPC.Address = "127.0.0.1"
	cfg.Server.HTTP.MetricPort = uint(alloc.pop())

	// 指向 E2E 环境中的 plugin-server gRPC 地址
	cfg.PluginManager.Address = fmt.Sprintf("127.0.0.1:%d", pluginServerGRPCPort)
	cfg.PluginManager.RegisterOnStart = true
	cfg.PluginManager.HeartbeatInterval = 5 * time.Second

	// 指向 E2E 环境中的 environment-server gRPC 地址
	cfg.EnvironmentServer.Address = fmt.Sprintf("127.0.0.1:%d", envServerGRPCPort)
	cfg.ComponentService.RegisterOnStart = true

	// 使用 viper 写配置
	v := viper.New()
	v.SetConfigType("yaml")
	v.Set("service.name", serviceNameMap["platform-plugin"])
	v.Set("service.version", "v1.0.0")
	v.Set("server.grpc.address", cfg.Server.GRPC.Address)
	v.Set("server.grpc.port", cfg.Server.GRPC.Port)
	v.Set("server.grpc.client_dial_timeout", cfg.Server.GRPC.ClientDialTimeout.String())
	v.Set("server.grpc.client_timeout", cfg.Server.GRPC.ClientTimeout.String())
	v.Set("server.http.metric_port", cfg.Server.HTTP.MetricPort)
	v.Set("bcs.gateway_host", firstNonEmptyStr(mocks.BCS, "http://127.0.0.1:1"))
	// BCS API URL — E2E 使用 Mock BCS Server
	bcsAPIURL := firstNonEmptyStr(mocks.BCS, cfg.BCS.APIURL)
	v.Set("bcs.api_url", bcsAPIURL)
	v.Set("bcs.token", cfg.BCS.Token)
	v.Set("bcs.insecure_skip_verify", cfg.BCS.InsecureSkipVerify)
	v.Set("bcs.timeout", cfg.BCS.Timeout.String())
	v.Set("bcs.qps", cfg.BCS.QPS)
	v.Set("bcs.burst", cfg.BCS.Burst)
	v.Set("bcs.allow_shared_cluster_ids", cfg.BCS.AllowSharedClusterIDs)
	if mocks.ExtAPIURLTmpl != "" {
		v.Set("extapi.bk_apigw.url_tmpl", mocks.ExtAPIURLTmpl)
	} else {
		v.Set("extapi.bk_apigw.url_tmpl", "http://127.0.0.1:1/api/{{ apiName }}/{{ stage }}")
	}
	v.Set("extapi.bk_apigw.stage", "prod")
	v.Set("extapi.bk_apigw.app_code", "bk-env-governance")
	v.Set("extapi.bk_apigw.app_secret", "secret")
	v.Set("extapi.txcmdb.base_url", firstNonEmptyStr(mocks.TxCMDB, "http://127.0.0.1:1"))
	v.Set("extapi.txcmdb.app_id", "sandbox-e2e")
	v.Set("extapi.txcmdb.app_key", "sandbox-e2e-mock-key")
	v.Set("plugin_manager.address", cfg.PluginManager.Address)
	v.Set("plugin_manager.heartbeat_interval", cfg.PluginManager.HeartbeatInterval.String())
	v.Set("plugin_manager.register_on_start", cfg.PluginManager.RegisterOnStart)
	v.Set("environment_server.address", cfg.EnvironmentServer.Address)
	v.Set("component_service.system_space_id", cfg.ComponentService.SystemSpaceID)
	v.Set("component_service.register_on_start", cfg.ComponentService.RegisterOnStart)
	v.Set("component_service.timeout", cfg.ComponentService.Timeout.String())
	for provider, componentItems := range cfg.Components {
		for componentType, componentCfg := range componentItems {
			v.Set(fmt.Sprintf("components.%s.%s.enabled", provider, componentType), componentCfg.Enabled)
		}
	}
	v.Set("plugin.name", cfg.Plugin.Name)
	v.Set("plugin.display_name", cfg.Plugin.DisplayName)
	v.Set("plugin.description", cfg.Plugin.Description)
	v.Set("plugin.type", cfg.Plugin.Type)
	v.Set("plugin.version", cfg.Plugin.Version)
	// UDNS config — E2E 使用 Mock UDNS Server
	udnsAPIURL := firstNonEmptyStr(mocks.UDNS, cfg.UDNS.APIURL)
	v.Set("udns.api_url", udnsAPIURL)
	v.Set("udns.app_name", firstNonEmptyStr(cfg.UDNS.AppName, "e2e-udns-app"))
	v.Set("udns.app_token", firstNonEmptyStr(cfg.UDNS.AppToken, "e2e-udns-token"))
	v.Set("udns.insecure_skip_verify", true)
	v.Set("udns.timeout", cfg.UDNS.Timeout.String())
	if len(cfg.UDNS.BaseDomains) > 0 {
		v.Set("udns.base_domains", cfg.UDNS.BaseDomains)
	} else {
		v.Set("udns.base_domains", []string{"*.bk-env-governance.example.com"})
	}

	// GSLB config — E2E 使用 Mock GSLB Server
	gslbAPIURL := firstNonEmptyStr(mocks.GSLB, cfg.GSLB.APIURL)
	v.Set("gslb.api_url", gslbAPIURL)
	sysID := cfg.GSLB.SysId
	if sysID <= 0 {
		sysID = 2026031873
	}
	v.Set("gslb.sys_id", sysID)
	v.Set("gslb.default_proposer", cfg.GSLB.DefaultProposer)
	v.Set("gslb.timeout", cfg.GSLB.Timeout.String())
	defaultIdcID := cfg.GSLB.DefaultIdcId
	if defaultIdcID <= 0 {
		defaultIdcID = 3215
	}
	v.Set("gslb.default_idc_id", defaultIdcID)
	zones := make([]map[string]any, len(cfg.GSLB.Zones))
	for i, z := range cfg.GSLB.Zones {
		zones[i] = map[string]any{"name": z.Name, "id": z.ID, "base_domain": z.BaseDomain}
	}
	if len(zones) == 0 {
		zones = []map[string]any{
			{"name": "example.com", "id": 447, "base_domain": "bk-env-governance.example.com"},
		}
	}
	v.Set("gslb.zones", zones)
	v.Set("gslb.enable_country_block", cfg.GSLB.EnableCountryBlock)
	v.Set("components.system.udns.enabled", true)
	v.Set("components.system.gslb.enabled", true)

	// 沙箱通过本地 HTTP 模拟执行完整交付链路；密码仅通过子进程环境注入；E2B 指向 Mock E2B。
	sandboxCluster := map[string]any{
		"name":       E2ESandboxClusterName,
		"cluster_id": sandboxE2EClusterID,
		"project_id": "e2e-bcs-project",
		"default":    true,
	}
	if mocks.E2B != "" {
		sandboxCluster["e2b"] = map[string]any{
			"api_url":     mocks.E2B,
			"sandbox_url": mocks.E2B,
			"api_key":     E2EE2BAPIKey,
		}
	}
	v.Set("sandbox.clusters", []map[string]any{sandboxCluster})
	v.Set("sandbox.webconsole", map[string]any{
		"enabled":                   true,
		"session_timeout_minutes":   5,
		"conn_idle_timeout_minutes": 30,
		"allowed_url_hosts":         []string{"bcs.example.com"},
	})
	v.Set("sandbox.delivery", map[string]any{
		"template_id":               "80337",
		"template_scope_id":         "5001454",
		"business_level3_id":        int64(307206041),
		"maintenance_department_id": 3,
		"initial_password":          SandboxE2EPassword,
		"os_name":                   "Ubuntu",
		"os_kernel_version":         "6.6",
	})
	v.Set("components.system.sandbox.enabled", true)

	// binary-app — JOB 复用 extapi.bk_apigw（Mock ExtAPI 上的 jobv3-cloud），E2B 经默认沙箱集群
	v.Set("binary_app.job.account", firstNonEmptyStr(cfg.BinaryApp.JOB.Account, "root"))
	v.Set("binary_app.job.poll_interval", "1s")
	v.Set("binary_app.e2b.concurrency", cfg.BinaryApp.E2B.Concurrency)
	v.Set("binary_app.e2b.poll_interval", "1s")
	v.Set("components.system.binary_app.enabled", true)
	v.Set("binary_app.job.user_token", true)

	// HCM — 本地进程模式使用 Mock HCM（Docker 模式由 hcm_mock_setup 重接线）
	if mocks.HCM != "" {
		v.Set("hcm.api_url", mocks.HCM)
		v.Set("hcm.app_code", firstNonEmptyStr(cfg.HCM.AppCode, "e2e-mock"))
		v.Set("hcm.app_secret", firstNonEmptyStr(cfg.HCM.AppSecret, "e2e-mock-secret"))
		v.Set("hcm.bk_username", firstNonEmptyStr(cfg.HCM.BkUsername, "e2e-user"))
		v.Set("hcm.account_id", firstNonEmptyStr(cfg.HCM.AccountID, "e2e-account"))
		v.Set("hcm.vendor", firstNonEmptyStr(cfg.HCM.Vendor, "tcloud-ziyan"))
		v.Set("hcm.timeout", cfg.HCM.Timeout.String())
	}

	rainbowEndpoint := firstNonEmptyStr(mocks.Rainbow, cfg.Rainbow.Endpoint)
	v.Set("rainbow.credential.user_id", firstNonEmptyStr(cfg.Rainbow.Credential.UserID, "e2e-rainbow-user"))
	v.Set("rainbow.credential.user_key", firstNonEmptyStr(cfg.Rainbow.Credential.UserKey, "e2e-rainbow-key"))
	v.Set("rainbow.endpoint", rainbowEndpoint)
	v.Set("components.system.rainbow.enabled", true)

	// DBM config — E2E 使用 Mock DBM Server，工单即时成功
	dbmAPIURL := firstNonEmptyStr(mocks.DBM, cfg.DBM.APIURL)
	v.Set("dbm.api_url", dbmAPIURL)
	v.Set("dbm.app_code", firstNonEmptyStr(cfg.DBM.AppCode, "e2e-mock"))
	v.Set("dbm.app_secret", firstNonEmptyStr(cfg.DBM.AppSecret, "e2e-mock-secret"))
	v.Set("dbm.bk_username", firstNonEmptyStr(cfg.DBM.BkUsername, "e2e-user"))
	v.Set("dbm.timeout", cfg.DBM.Timeout.String())
	v.Set("dbm.poll_interval", "1s")
	v.Set("dbm.poll_timeout", "15s")
	v.Set("dbm.ticket_host", cfg.DBM.TicketHost)
	for name, preset := range cfg.DBM.MySQL.SpecPresets {
		if preset.Single != nil {
			v.Set(fmt.Sprintf("dbm.mysql.spec_presets.%s.single", name), preset.Single)
		}
		if preset.HA != nil {
			v.Set(fmt.Sprintf("dbm.mysql.spec_presets.%s.ha", name), preset.HA)
		}
	}
	v.Set("dbm.mysql.defaults.cluster_count", cfg.DBM.MySQL.Defaults.ClusterCount)
	v.Set("dbm.mysql.defaults.inst_num", cfg.DBM.MySQL.Defaults.InstNum)
	v.Set("dbm.mysql.defaults.charset", cfg.DBM.MySQL.Defaults.Charset)
	v.Set("dbm.mysql.defaults.ip_source", cfg.DBM.MySQL.Defaults.IPSource)
	v.Set("dbm.mysql.defaults.ignore_duplication", cfg.DBM.MySQL.Defaults.IgnoreDuplication)
	v.Set("dbm.mysql.defaults.disaster_tolerance_level", cfg.DBM.MySQL.Defaults.DisasterToleranceLevel)
	v.Set("dbm.mysql.defaults.start_mysql_port_single", cfg.DBM.MySQL.Defaults.StartMySQLPortSingle)
	v.Set("dbm.mysql.defaults.start_mysql_port_ha", cfg.DBM.MySQL.Defaults.StartMySQLPortHA)
	v.Set("dbm.mysql.defaults.start_proxy_port", cfg.DBM.MySQL.Defaults.StartProxyPort)
	v.Set("dbm.kafka.defaults.port", cfg.DBM.Kafka.Defaults.Port)
	v.Set("dbm.kafka.defaults.ip_source", cfg.DBM.Kafka.Defaults.IPSource)
	v.Set("dbm.kafka.defaults.replication_num", cfg.DBM.Kafka.Defaults.ReplicationNum)
	v.Set("dbm.kafka.defaults.partition_num", cfg.DBM.Kafka.Defaults.PartitionNum)
	v.Set("dbm.kafka.defaults.retention_hours", cfg.DBM.Kafka.Defaults.RetentionHours)
	v.Set("dbm.kafka.defaults.retention_bytes", cfg.DBM.Kafka.Defaults.RetentionBytes)
	v.Set("dbm.kafka.defaults.no_security", cfg.DBM.Kafka.Defaults.NoSecurity)
	v.Set("dbm.kafka.defaults.ignore_duplication", cfg.DBM.Kafka.Defaults.IgnoreDuplication)
	zkCount := cfg.DBM.Kafka.Defaults.ZookeeperCount
	if zkCount <= 0 {
		zkCount = 3
	}
	v.Set("dbm.kafka.defaults.zookeeper_count", zkCount)

	for name, preset := range cfg.DBM.ES.SpecPresets {
		if preset.Name != "" {
			v.Set(fmt.Sprintf("dbm.es.spec_presets.%s.name", name), preset.Name)
		}
		if preset.Description != "" {
			v.Set(fmt.Sprintf("dbm.es.spec_presets.%s.description", name), preset.Description)
		}
		if preset.Master != nil {
			v.Set(fmt.Sprintf("dbm.es.spec_presets.%s.master", name), preset.Master)
		}
		if preset.Hot != nil {
			v.Set(fmt.Sprintf("dbm.es.spec_presets.%s.hot", name), preset.Hot)
		}
		if preset.Cold != nil {
			v.Set(fmt.Sprintf("dbm.es.spec_presets.%s.cold", name), preset.Cold)
		}
		if preset.Client != nil {
			v.Set(fmt.Sprintf("dbm.es.spec_presets.%s.client", name), preset.Client)
		}
	}
	v.Set("dbm.es.defaults.http_port", cfg.DBM.ES.Defaults.HTTPPort)
	v.Set("dbm.es.defaults.ip_source", cfg.DBM.ES.Defaults.IPSource)
	v.Set("dbm.es.defaults.ignore_duplication", cfg.DBM.ES.Defaults.IgnoreDuplication)

	for name, preset := range cfg.DBM.Redis.SpecPresets {
		ms := preset.MasterSlave
		if len(ms.BackendGroup) > 0 || len(ms.Proxy) > 0 || ms.Name != "" || ms.Description != "" {
			v.Set(fmt.Sprintf("dbm.redis.spec_presets.%s.master_slave", name), ms)
		}
		cs := preset.Cluster
		if len(cs.BackendGroup) > 0 || len(cs.Proxy) > 0 || cs.Name != "" || cs.Description != "" {
			v.Set(fmt.Sprintf("dbm.redis.spec_presets.%s.cluster", name), cs)
		}
	}
	v.Set("dbm.redis.defaults.db_version", cfg.DBM.Redis.Defaults.DBVersion)
	v.Set("dbm.redis.defaults.ip_source", cfg.DBM.Redis.Defaults.IPSource)
	v.Set("dbm.redis.defaults.disaster_tolerance_level", cfg.DBM.Redis.Defaults.DisasterToleranceLevel)
	v.Set("dbm.redis.defaults.proxy_port", cfg.DBM.Redis.Defaults.ProxyPort)
	v.Set("dbm.redis.defaults.ignore_duplication", cfg.DBM.Redis.Defaults.IgnoreDuplication)

	v.Set("log.level", "debug")
	v.Set("log.format", "json")
	v.Set("log.output", "stdout")
	v.Set("log.enable_caller", true)
	v.Set("log.enable_stacktrace", false)
	v.Set("trace.enabled", false)

	path := filepath.Join(cfgDir, "platform-plugin.yaml")
	if err := v.WriteConfigAs(path); err != nil {
		return "", fmt.Errorf("write platform-plugin config: %w", err)
	}

	return path, nil
}

// structToMap converts a struct to a map with snake_case keys
func structToMap(cfg any) map[string]any {
	result := make(map[string]any)

	switch c := cfg.(type) {
	case *config.EnvironmentServerConfig:
		addBaseConfig(result, &c.BaseConfig)
		result["database"] = databaseToMap(&c.Database)
		result["space_auth"] = map[string]any{
			"bypass_business_role_check": c.SpaceAuth.BypassBusinessRoleCheck,
		}
		result["edition"] = c.Edition
		result["encrypt"] = map[string]any{
			"algorithm": c.Encrypt.Algorithm,
			"key":       c.Encrypt.Key,
		}
		result["extapi"] = extAPIToMap(&c.ExtAPI)
		result["user_token"] = userTokenToMap(&c.UserToken)
	case *config.TaskServerConfig:
		addBaseConfig(result, &c.BaseConfig)
		result["database"] = databaseToMap(&c.Database)
		result["plugin_client"] = pluginClientToMap(&c.PluginClient)
		result["encrypt"] = map[string]any{
			"algorithm": c.Encrypt.Algorithm,
			"key":       c.Encrypt.Key,
		}
	case *config.AuditServerConfig:
		addBaseConfig(result, &c.BaseConfig)
		result["database"] = databaseToMap(&c.Database)
	case *config.PluginServerConfig:
		addBaseConfig(result, &c.BaseConfig)
		result["database"] = databaseToMap(&c.Database)
		result["bksops"] = bksopsToMap(&c.BKSops)
	case *config.GatewayConfig:
		addBaseConfig(result, &c.BaseConfig)
		if len(c.ServiceNames) > 0 {
			result["service_names"] = c.ServiceNames
		}
		result["login"] = loginToMap(&c.Login)
		result["jwt"] = jwtToMap(&c.JWT)
	}

	return result
}

func userTokenToMap(c *config.UserTokenConfig) map[string]any {
	return map[string]any{
		"enabled":              c.Enabled,
		"auth_api_url":         c.AuthAPIURL,
		"env_name":             c.EnvName,
		"observe_throttle":     c.ObserveThrottle.String(),
		"refresh_enabled":      c.RefreshEnabled,
		"refresh_interval":     c.RefreshInterval.String(),
		"refresh_before":       c.RefreshBefore.String(),
		"idle_ttl":             c.IdleTTL.String(),
		"max_refresh_failures": c.MaxRefreshFailures,
		"lease":                c.Lease.String(),
	}
}

func applyBKSopsE2EConfig(cfg *config.PluginServerConfig, endpoint string) {
	cfg.BKSops = config.BKSopsConfig{
		APIURL:    endpoint,
		AppCode:   "e2e-bksops",
		AppSecret: "e2e-bksops-secret",
		Timeout:   30 * time.Second,
		// E2E 不验证排队速率本身，放宽令牌桶避免拖慢用例。
		CreateTaskQPS: 50,
	}
}

func bksopsToMap(cfg *config.BKSopsConfig) map[string]any {
	return map[string]any{
		"api_url":         cfg.APIURL,
		"app_code":        cfg.AppCode,
		"app_secret":      cfg.AppSecret,
		"timeout":         cfg.Timeout.String(),
		"create_task_qps": cfg.CreateTaskQPS,
	}
}

// bksops mock 的行为按 template_id 分流，用例通过 Hook 的 inputConfig 选择场景。
const (
	// bksopsTemplateRateLimited 首次 create_task 返回资源策略限流，之后放行，
	// 用于验证平台侧退避重试能把发布救回来。
	bksopsTemplateRateLimited = "429"
	// bksopsTemplateResumeOnly 只允许建出一张单，重复 create_task 直接拒绝，
	// 用于验证 Hook 重跑走的是续跑而不是再开一单。
	bksopsTemplateResumeOnly = "778"
	// bksopsResumeTaskID bksopsTemplateResumeOnly 场景下建出的任务号。
	bksopsResumeTaskID = "7780001"
)

// pathSegment 取 URL 路径中第 idx 段（从 0 开始），越界返回空串。
func pathSegment(path string, idx int) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if idx >= len(parts) {
		return ""
	}
	return parts[idx]
}

func newMockBKSopsServer() *httptest.Server {
	var mu sync.Mutex
	createCalls := map[string]int{}
	statusCalls := map[string]int{}

	nthCall := func(counter map[string]int, key string) int {
		mu.Lock()
		defer mu.Unlock()
		counter[key]++
		return counter[key]
	}

	handleCreate := func(w http.ResponseWriter, path string) {
		templateID := pathSegment(path, 1)
		switch n := nthCall(createCalls, templateID); {
		case templateID == bksopsTemplateRateLimited && n == 1:
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w,
				`{"result":false,"message":"API rate limit exceeded by resource strategy"}`)
		case templateID == bksopsTemplateResumeOnly && n > 1:
			_, _ = io.WriteString(w,
				`{"result":false,"message":"duplicate task: hook should have resumed `+bksopsResumeTaskID+`"}`)
		case templateID == bksopsTemplateResumeOnly:
			_, _ = io.WriteString(w,
				`{"result":true,"data":{"task_id":`+bksopsResumeTaskID+
					`,"task_url":"http://bksops-e2e/task/`+bksopsResumeTaskID+`"}}`)
		default:
			_, _ = io.WriteString(w,
				`{"result":true,"data":{"task_id":1,"task_url":"http://bksops-e2e/task/1"}}`)
		}
	}

	handleStatus := func(w http.ResponseWriter, path string) {
		taskID := pathSegment(path, 1)
		// 续跑场景：首次查询仍在跑，促使第一次 Hook 等待超时；重入查询已完成。
		if taskID == bksopsResumeTaskID && nthCall(statusCalls, taskID) == 1 {
			_, _ = io.WriteString(w, `{"result":true,"data":{"state":"RUNNING"}}`)
			return
		}
		_, _ = io.WriteString(w, `{"result":true,"data":{"state":"FINISHED"}}`)
	}

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/create_task/"):
			handleCreate(w, r.URL.Path)
		case strings.HasPrefix(r.URL.Path, "/start_task/"):
			_, _ = io.WriteString(w, `{"result":true}`)
		case strings.HasPrefix(r.URL.Path, "/get_task_status/"):
			handleStatus(w, r.URL.Path)
		case strings.HasPrefix(r.URL.Path, "/get_template_list/"):
			_, _ = io.WriteString(w,
				`{"result":true,"data":[{"id":200,"name":"E2E BKSops Template","category":"e2e"}]}`)
		case strings.HasPrefix(r.URL.Path, "/get_template_info/"):
			_, _ = io.WriteString(w,
				`{"result":true,"data":{"pipeline_tree":{"constants":{}}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
}

func jwtToMap(jwt *config.JWTConfig) map[string]any {
	return map[string]any{
		"enabled":        jwt.Enabled,
		"secret_key":     jwt.SecretKey,
		"issuer":         jwt.Issuer,
		"access_expiry":  jwt.AccessExpiry.String(),
		"refresh_expiry": jwt.RefreshExpiry.String(),
	}
}

func loginToMap(login *config.LoginConfig) map[string]any {
	return map[string]any{
		"enabled":        login.Enabled,
		"host":           login.Host,
		"inner_host":     login.InnerHost,
		"user_info_path": login.UserInfoPath,
		"app_code":       login.AppCode,
		"app_secret":     login.AppSecret,
		"public_paths":   login.PublicPaths,
	}
}

func extAPIToMap(cfg *config.ExtAPIConfig) map[string]any {
	return map[string]any{
		"bk_apigw": map[string]any{
			"url_tmpl":   cfg.BkAPIGW.URLTmpl,
			"stage":      cfg.BkAPIGW.Stage,
			"app_code":   cfg.BkAPIGW.AppCode,
			"app_secret": cfg.BkAPIGW.AppSecret,
		},
		"tof": map[string]any{
			"endpoint": cfg.TOF.Endpoint,
		},
		"txcmdb": map[string]any{
			"base_url": cfg.TxCMDB.BaseURL,
			"app_id":   cfg.TxCMDB.AppID,
			"app_key":  cfg.TxCMDB.AppKey,
		},
		"iam": map[string]any{
			"system_id":     cfg.IAM.SystemID,
			"bcs_system_id": cfg.IAM.BCSSystemID,
			"provider_host": cfg.IAM.ProviderHost,
		},
	}
}

func addBaseConfig(m map[string]any, cfg *config.BaseConfig) {
	m["service"] = map[string]any{
		"name":    cfg.Service.Name,
		"version": cfg.Service.Version,
	}
	m["server"] = map[string]any{
		"http": map[string]any{
			"address":     cfg.Server.HTTP.Address,
			"port":        cfg.Server.HTTP.Port,
			"metric_port": cfg.Server.HTTP.MetricPort,
		},
		"grpc": map[string]any{
			"address":             cfg.Server.GRPC.Address,
			"port":                cfg.Server.GRPC.Port,
			"client_dial_timeout": cfg.Server.GRPC.ClientDialTimeout.String(),
			"client_timeout":      cfg.Server.GRPC.ClientTimeout.String(),
		},
	}
	m["registry"] = map[string]any{
		"type": cfg.Registry.Type,
		"etcd": map[string]any{
			"endpoints":    cfg.Registry.Etcd.Endpoints,
			"dial_timeout": cfg.Registry.Etcd.DialTimeout.String(),
		},
	}
	m["log"] = map[string]any{
		"level":             cfg.Log.Level,
		"format":            cfg.Log.Format,
		"output":            cfg.Log.Output,
		"enable_caller":     cfg.Log.EnableCaller,
		"enable_stacktrace": cfg.Log.EnableStacktrace,
	}
	m["trace"] = map[string]any{
		"enabled":  cfg.Trace.Enabled,
		"endpoint": cfg.Trace.Endpoint,
		"token":    cfg.Trace.Token,
	}
}

func databaseToMap(db *config.DatabaseConfig) map[string]any {
	return map[string]any{
		"driver":            db.Driver,
		"host":              db.Host,
		"port":              db.Port,
		"username":          db.Username,
		"password":          db.Password,
		"database":          db.Database,
		"charset":           db.Charset,
		"max_idle_conns":    db.MaxIdleConns,
		"max_open_conns":    db.MaxOpenConns,
		"conn_max_lifetime": db.ConnMaxLifetime.String(),
	}
}

func pluginClientToMap(pluginClient *config.PluginClientConfig) map[string]any {
	return map[string]any{
		"mode":    pluginClient.Mode,
		"target":  pluginClient.Target,
		"timeout": pluginClient.Timeout.String(),
	}
}

func freePort() int {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

// portAllocator 持有已分配但尚未绑定的端口 listener，
// 避免 freePort() 关闭到服务 bind 之间的 TOCTOU 竞态。
type portAllocator struct {
	listeners []net.Listener
	ports     []int
	idx       int
}

// allocatePorts 预先为所有服务分配足够数量的端口并持有监听器。
// environment/task/audit/plugin-server/gateway 各 3 个（gRPC、HTTP、Metric）
// platform-plugin 需要 2 个（gRPC、Metric），合计 17 个。
func allocatePorts() (*portAllocator, error) {
	const totalPorts = 17
	alloc := &portAllocator{}
	for i := 0; i < totalPorts; i++ {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			alloc.closeAll()
			return nil, fmt.Errorf("allocate port %d: %w", i, err)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		alloc.listeners = append(alloc.listeners, ln)
		alloc.ports = append(alloc.ports, port)
	}
	return alloc, nil
}

// pop 返回下一个预分配的端口号。listener 继续由 portAllocator 持有直到 closeAll()。
func (a *portAllocator) pop() int {
	if a.idx >= len(a.ports) {
		// 超出预分配数量时降级为临时分配
		return freePort()
	}
	port := a.ports[a.idx]
	a.idx++
	return port
}

// closeAll 释放所有持有的监听器，让服务进程可以绑定这些端口。
func (a *portAllocator) closeAll() {
	for _, ln := range a.listeners {
		_ = ln.Close()
	}
	a.listeners = nil
	a.ports = nil
	a.idx = 0
}

// firstNonEmptyStr 返回第一个非空字符串。
func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
