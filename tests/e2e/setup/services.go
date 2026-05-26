// Package setup provides package functionality.
package setup

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Tencent/bk-env-governance/internal/platformplugin"
	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/spf13/viper"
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

	// mockDBMServer E2E 测试使用的 Mock DBM HTTP Server
	mockDBMServer *MockDBMServer
	// mockBCSServer E2E 测试使用的 Mock BCS HTTP Server
	mockBCSServer *MockBCSServer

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

	envConfigPath, envHTTPPort, err := writeServerConfigWithPorts(cfgDir, "environment-server", containers, portAlloc)
	if err != nil {
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}
	taskConfigPath, taskHTTPPort, err := writeServerConfigWithPorts(cfgDir, "task-server", containers, portAlloc)
	if err != nil {
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}
	auditConfigPath, auditHTTPPort, err := writeServerConfigWithPorts(cfgDir, "audit-server", containers, portAlloc)
	if err != nil {
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}
	pluginConfigPath, pluginHTTPPort, err := writeServerConfigWithPorts(cfgDir, "plugin-server", containers, portAlloc)
	if err != nil {
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}

	gatewayConfigPath, gatewayHTTPPort, err := writeGatewayConfigWithPorts(cfgDir, containers, portAlloc)
	if err != nil {
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}

	// 读取 plugin-server 和 environment-server 的 gRPC 端口，供 platform-plugin 自注册使用
	pluginGRPCPort, err := readGRPCPortFromConfig(pluginConfigPath)
	if err != nil {
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, fmt.Errorf("read plugin-server grpc port: %w", err)
	}
	envGRPCPort, err := readGRPCPortFromConfig(envConfigPath)
	if err != nil {
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, fmt.Errorf("read environment-server grpc port: %w", err)
	}

	// 启动 Mock DBM HTTP Server（E2E 测试不依赖真实 DBM API）
	mockDBM := NewCurrentMockDBMServer()

	// 启动 Mock BCS HTTP Server（E2E 测试不依赖真实 BCS 集群）
	mockBCS := NewMockBCSServer()

	platformPluginConfigPath, err := writePlatformPluginConfig(
		cfgDir,
		pluginGRPCPort,
		envGRPCPort,
		portAlloc,
		mockDBM.URL(),
		mockBCS.URL(),
	)
	if err != nil {
		portAlloc.closeAll()
		cleanupLogDir(logDir)
		cleanupConfigDir(cfgDir)
		return nil, err
	}

	platformPluginGRPCPort, err := readGRPCPortFromConfig(platformPluginConfigPath)
	if err != nil {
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
		mockDBMServer:          mockDBM,
		mockBCSServer:          mockBCS,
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

	// 等待 plugin-server gRPC 端口就绪后再启动 platform-plugin，
	// 避免 platform-plugin 在注册时遇到 "connection refused"。
	pluginGRPCAddr := fmt.Sprintf("127.0.0.1:%d", pluginGRPCPort)
	if err := waitForTCPReady(ctx, pluginGRPCAddr, 30*time.Second); err != nil {
		services.Stop()
		cleanupConfigDir(cfgDir)
		return nil, fmt.Errorf("plugin-server gRPC not ready: %w", err)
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
				resp, err := client.Get(targetURL)
				if err != nil {
					lastErr = err
					ready = false
					break
				}
				fmt.Println("resp", resp)
				_ = resp.Body.Close()
				if resp.StatusCode >= 500 {
					lastErr = fmt.Errorf("http status %d for %s", resp.StatusCode, targetURL)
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
	if s.mockDBMServer != nil {
		s.mockDBMServer.Close()
	}
	if s.mockBCSServer != nil {
		s.mockBCSServer.Close()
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

	cmd.Stdout = file
	cmd.Stderr = file

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", name, err)
	}
	s.processes = append(s.processes, cmd)
	return nil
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
		return writeConfig(cfgDir, serviceName, c, int(c.Server.HTTP.Port))
	case *config.TaskServerConfig:
		applyBaseOverridesWithAlloc(&c.BaseConfig, containers, alloc)
		c.Service.Name = serviceNameMap[serviceName]
		c.Service.Version = "v1.0.0"
		applyDatabaseOverrides(&c.Database, containers)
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
		return writeConfig(cfgDir, serviceName, c, int(c.Server.HTTP.Port))
	default:
		return "", 0, fmt.Errorf("unsupported config type for %s", serviceName)
	}
}

func writeGatewayConfigWithPorts(cfgDir string, containers *Containers, alloc *portAllocator) (string, int, error) {
	cfg, err := config.LoadGatewayConfig(filepath.Join(projectRoot(), "configs/gateway.yaml"))
	if err != nil {
		return "", 0, fmt.Errorf("load gateway config: %w", err)
	}

	applyBaseOverridesWithAlloc(&cfg.BaseConfig, containers, alloc)
	cfg.Service.Name = "bk-env-governance.gateway"
	cfg.Service.Version = "v1.0.0"
	cfg.Login.Enabled = false
	cfgPath, port, err := writeConfig(cfgDir, "gateway", cfg, int(cfg.Server.HTTP.Port))
	if err != nil {
		return "", 0, err
	}
	return cfgPath, port, nil
}

func applyBaseOverridesWithAlloc(cfg *config.BaseConfig, containers *Containers, alloc *portAllocator) {
	cfg.Server.GRPC.Port = uint(alloc.pop())
	cfg.Server.HTTP.Port = uint(alloc.pop())
	cfg.Server.HTTP.MetricPort = uint(alloc.pop())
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

// writePlatformPluginConfig writes the platform-plugin config file.
// pluginServerGRPCPort: plugin-server 的 gRPC 端口，用于插件自注册和心跳
// envServerGRPCPort: environment-server 的 gRPC 端口，用于组件模版自注册
// mockDBMURL: Mock DBM HTTP Server 地址（非空时覆盖 dbm.api_url）
// mockBCSURL: Mock BCS HTTP Server 地址（非空时覆盖 bcs.api_url）
func writePlatformPluginConfig(
	cfgDir string,
	pluginServerGRPCPort, envServerGRPCPort int,
	alloc *portAllocator,
	mockDBMURL, mockBCSURL string,
) (string, error) {
	root := projectRoot()

	// E2E 环境中敏感字段为空（生产环境通过环境变量注入），
	// 临时设置 dummy 值使 validateConfig 通过；platform-plugin 不会实际调用外部 API。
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

	cfg, err := platformplugin.LoadConfig(filepath.Join(root, "configs/platform-plugin.yaml"))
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

	// 指向 E2E 环境中的 environment-server gRPC 地址（用于组件模版自注册）
	cfg.ComponentService.Address = fmt.Sprintf("127.0.0.1:%d", envServerGRPCPort)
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
	v.Set("bcs.gateway_host", cfg.BCS.GatewayHost)
	// BCS API URL — E2E 使用 Mock BCS Server
	bcsAPIURL := cfg.BCS.APIURL
	if mockBCSURL != "" {
		bcsAPIURL = mockBCSURL
	}
	v.Set("bcs.api_url", bcsAPIURL)
	v.Set("bcs.token", cfg.BCS.Token)
	v.Set("bcs.insecure_skip_verify", cfg.BCS.InsecureSkipVerify)
	v.Set("bcs.timeout", cfg.BCS.Timeout.String())
	v.Set("bcs.qps", cfg.BCS.QPS)
	v.Set("bcs.burst", cfg.BCS.Burst)
	v.Set("plugin_manager.address", cfg.PluginManager.Address)
	v.Set("plugin_manager.heartbeat_interval", cfg.PluginManager.HeartbeatInterval.String())
	v.Set("plugin_manager.register_on_start", cfg.PluginManager.RegisterOnStart)
	v.Set("component_service.address", cfg.ComponentService.Address)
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
	// UDNS config (E2E 不会实际调用，但 validateConfig 需要这些字段)
	v.Set("udns.api_url", cfg.UDNS.APIURL)
	v.Set("udns.app_name", cfg.UDNS.AppName)
	v.Set("udns.app_token", cfg.UDNS.AppToken)
	v.Set("udns.test_owner", cfg.UDNS.TestOwner)
	v.Set("udns.insecure_skip_verify", cfg.UDNS.InsecureSkipVerify)
	v.Set("udns.timeout", cfg.UDNS.Timeout.String())

	// GSLB config
	v.Set("gslb.api_url", cfg.GSLB.APIURL)
	v.Set("gslb.sys_id", cfg.GSLB.SysId)
	v.Set("gslb.default_proposer", cfg.GSLB.DefaultProposer)
	v.Set("gslb.timeout", cfg.GSLB.Timeout.String())
	zones := make([]map[string]any, len(cfg.GSLB.Zones))
	for i, z := range cfg.GSLB.Zones {
		zones[i] = map[string]any{"name": z.Name, "id": z.ID, "base_domain": z.BaseDomain}
	}
	v.Set("gslb.zones", zones)

	// DBM config — E2E 使用 Mock DBM Server，工单即时成功
	dbmAPIURL := cfg.DBM.APIURL
	if mockDBMURL != "" {
		dbmAPIURL = mockDBMURL
	}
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
	for name, preset := range cfg.DBM.Kafka.SpecPresets {
		if preset.Zookeeper != nil {
			v.Set(fmt.Sprintf("dbm.kafka.spec_presets.%s.zookeeper", name), preset.Zookeeper)
		}
		if preset.Broker != nil {
			v.Set(fmt.Sprintf("dbm.kafka.spec_presets.%s.broker", name), preset.Broker)
		}
	}
	v.Set("dbm.kafka.defaults.port", cfg.DBM.Kafka.Defaults.Port)
	v.Set("dbm.kafka.defaults.ip_source", cfg.DBM.Kafka.Defaults.IPSource)
	v.Set("dbm.kafka.defaults.replication_num", cfg.DBM.Kafka.Defaults.ReplicationNum)
	v.Set("dbm.kafka.defaults.partition_num", cfg.DBM.Kafka.Defaults.PartitionNum)
	v.Set("dbm.kafka.defaults.retention_hours", cfg.DBM.Kafka.Defaults.RetentionHours)
	v.Set("dbm.kafka.defaults.retention_bytes", cfg.DBM.Kafka.Defaults.RetentionBytes)
	v.Set("dbm.kafka.defaults.no_security", cfg.DBM.Kafka.Defaults.NoSecurity)
	v.Set("dbm.kafka.defaults.ignore_duplication", cfg.DBM.Kafka.Defaults.IgnoreDuplication)

	for name, preset := range cfg.DBM.Redis.SpecPresets {
		if preset.MasterSlave != nil {
			v.Set(fmt.Sprintf("dbm.redis.spec_presets.%s.master_slave", name), preset.MasterSlave)
		}
		if preset.Cluster != nil {
			v.Set(fmt.Sprintf("dbm.redis.spec_presets.%s.cluster", name), preset.Cluster)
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
	case *config.TaskServerConfig:
		addBaseConfig(result, &c.BaseConfig)
		result["database"] = databaseToMap(&c.Database)
		result["plugin_client"] = pluginClientToMap(&c.PluginClient)
	case *config.AuditServerConfig:
		addBaseConfig(result, &c.BaseConfig)
		result["database"] = databaseToMap(&c.Database)
	case *config.PluginServerConfig:
		addBaseConfig(result, &c.BaseConfig)
		result["database"] = databaseToMap(&c.Database)
	case *config.GatewayConfig:
		addBaseConfig(result, &c.BaseConfig)
		if len(c.ServiceNames) > 0 {
			result["service_names"] = c.ServiceNames
		}
		result["login"] = loginToMap(&c.Login)
	}

	return result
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
