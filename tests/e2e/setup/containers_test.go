// Package setup provides package functionality.
package setup

import (
	"errors"
	"testing"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/config"
)

func TestEnsureDockerHost_UsesExistingEnv(t *testing.T) {
	t.Setenv("DOCKER_HOST", "unix:///tmp/already-set.sock")

	origContext := dockerContextHostLookup
	origSocket := dockerSocketExists
	origHome := currentUserHomeDir
	defer func() {
		dockerContextHostLookup = origContext
		dockerSocketExists = origSocket
		currentUserHomeDir = origHome
	}()

	dockerContextHostLookup = func() (string, error) {
		t.Fatalf("docker context lookup should not be called when DOCKER_HOST is already set")
		return "", nil
	}

	host, err := ensureDockerHost()
	if err != nil {
		t.Fatalf("ensureDockerHost returned error: %v", err)
	}
	if host != "unix:///tmp/already-set.sock" {
		t.Fatalf("unexpected docker host: %q", host)
	}
}

func TestEnsureDockerHost_DetectsFromDockerContext(t *testing.T) {
	t.Setenv("DOCKER_HOST", "")

	origContext := dockerContextHostLookup
	origSocket := dockerSocketExists
	origHome := currentUserHomeDir
	defer func() {
		dockerContextHostLookup = origContext
		dockerSocketExists = origSocket
		currentUserHomeDir = origHome
	}()

	dockerContextHostLookup = func() (string, error) {
		return "unix:///Users/test/.colima/default/docker.sock", nil
	}
	dockerSocketExists = func(path string) bool { return false }
	currentUserHomeDir = func() (string, error) { return "/Users/test", nil }

	host, err := ensureDockerHost()
	if err != nil {
		t.Fatalf("ensureDockerHost returned error: %v", err)
	}
	if host != "unix:///Users/test/.colima/default/docker.sock" {
		t.Fatalf("unexpected docker host: %q", host)
	}
}

func TestEnsureDockerHost_FallsBackToKnownSockets(t *testing.T) {
	t.Setenv("DOCKER_HOST", "")

	origContext := dockerContextHostLookup
	origSocket := dockerSocketExists
	origHome := currentUserHomeDir
	defer func() {
		dockerContextHostLookup = origContext
		dockerSocketExists = origSocket
		currentUserHomeDir = origHome
	}()

	dockerContextHostLookup = func() (string, error) {
		return "", errors.New("context inspect failed")
	}
	dockerSocketExists = func(path string) bool {
		return path == "/Users/test/.colima/default/docker.sock"
	}
	currentUserHomeDir = func() (string, error) { return "/Users/test", nil }

	host, err := ensureDockerHost()
	if err != nil {
		t.Fatalf("ensureDockerHost returned error: %v", err)
	}
	if host != "unix:///Users/test/.colima/default/docker.sock" {
		t.Fatalf("unexpected fallback docker host: %q", host)
	}
}

func TestEnsureDockerHost_ReturnsErrorWhenNoSocketFound(t *testing.T) {
	t.Setenv("DOCKER_HOST", "")

	origContext := dockerContextHostLookup
	origSocket := dockerSocketExists
	origHome := currentUserHomeDir
	defer func() {
		dockerContextHostLookup = origContext
		dockerSocketExists = origSocket
		currentUserHomeDir = origHome
	}()

	dockerContextHostLookup = func() (string, error) {
		return "", errors.New("context inspect failed")
	}
	dockerSocketExists = func(path string) bool { return false }
	currentUserHomeDir = func() (string, error) { return "/Users/test", nil }

	_, err := ensureDockerHost()
	if err == nil {
		t.Fatal("expected ensureDockerHost to fail when no docker socket is available")
	}
}

func TestEnsureDockerSocketOverride_UsesExistingEnv(t *testing.T) {
	t.Setenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE", "/custom/docker.sock")

	override := ensureDockerSocketOverride("unix:///Users/test/.colima/default/docker.sock")
	if override != "/custom/docker.sock" {
		t.Fatalf("expected existing socket override to win, got %q", override)
	}
}

func TestEnsureDockerSocketOverride_AutoDetectsForColimaHost(t *testing.T) {
	t.Setenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE", "")

	override := ensureDockerSocketOverride("unix:///Users/test/.colima/default/docker.sock")
	if override != "/var/run/docker.sock" {
		t.Fatalf(
			"expected colima host to map to /var/run/docker.sock, got %q",
			override,
		)
	}
}

func TestEnsureDockerSocketOverride_LeavesStandardSocketUntouched(t *testing.T) {
	t.Setenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE", "")

	override := ensureDockerSocketOverride("unix:///var/run/docker.sock")
	if override != "" {
		t.Fatalf("expected standard docker socket to need no override, got %q", override)
	}
}

func TestStructToMap_TaskServerConfig_ShouldPreservePluginClientTimeout(t *testing.T) {
	// 测试场景：E2E task-server 配置序列化应保留 plugin_client.timeout
	// 前置条件：TaskServerConfig 中配置了长于默认 30s 的插件客户端超时
	// 输入数据：包含 PluginClient.Timeout 的 TaskServerConfig
	// 预期结果：生成的配置 map 包含 plugin_client.timeout，避免 E2E 长耗时组件轮询被默认 30s 截断

	cfg := &config.TaskServerConfig{
		PluginClient: config.PluginClientConfig{
			Mode:    "etcd",
			Target:  "bk-env-governance.plugin",
			Timeout: 16 * time.Minute,
		},
	}

	cfgMap := structToMap(cfg)
	pluginClient, ok := cfgMap["plugin_client"].(map[string]any)
	if !ok {
		t.Fatalf("expected plugin_client map to be serialized, got %#v", cfgMap["plugin_client"])
	}
	if got := pluginClient["timeout"]; got != "16m0s" {
		t.Fatalf(
			"expected plugin_client.timeout to be serialized as 16m0s, got %#v",
			got,
		)
	}
}
