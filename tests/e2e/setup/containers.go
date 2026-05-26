// Package setup provides package functionality.
package setup

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql" // Register the MySQL driver for database/sql.
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	defaultMySQLImage = "mysql:8.0"
	defaultEtcdImage  = "quay.io/coreos/etcd:v3.5.13"

	// Fixed container names for reuse across test runs
	mysqlContainerName = "e2e-mysql"
	etcdContainerName  = "e2e-etcd"
)

var (
	dockerContextHostLookup = func() (string, error) {
		out, err := exec.Command("docker", "context", "inspect", "--format", "{{.Endpoints.docker.Host}}").Output()
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(out)), nil
	}
	dockerSocketExists = func(path string) bool {
		info, err := os.Stat(path)
		if err != nil {
			return false
		}
		return info.Mode()&os.ModeSocket != 0
	}
	currentUserHomeDir = os.UserHomeDir
)

// Containers holds test container instances and connection details.
type Containers struct {
	MySQLContainer testcontainers.Container
	EtcdContainer  testcontainers.Container

	MySQLHost     string
	MySQLPort     int
	MySQLUser     string
	MySQLPassword string
	MySQLDatabase string

	EtcdEndpoint string
}

// StartContainers starts MySQL and etcd containers for E2E tests.
// Containers are reused across test packages within a single test run.
func StartContainers(ctx context.Context) (*Containers, error) {
	dockerHost, err := ensureDockerHost()
	if err != nil {
		return nil, fmt.Errorf("detect docker host: %w", err)
	}
	ensureDockerSocketOverride(dockerHost)

	mysqlUser := "root"
	mysqlPassword := "e2e-password"
	mysqlDatabase := "bk_env_governance_e2e"

	mysqlReq := testcontainers.ContainerRequest{
		Name:         mysqlContainerName,
		Image:        defaultMySQLImage,
		ExposedPorts: []string{"3306/tcp"},
		Env: map[string]string{
			"MYSQL_ROOT_PASSWORD": mysqlPassword,
			"MYSQL_DATABASE":      mysqlDatabase,
		},
		Cmd:        []string{"--default-authentication-plugin=mysql_native_password", "--innodb_use_native_aio=0"},
		WaitingFor: wait.ForLog("ready for connections").WithOccurrence(2).WithStartupTimeout(2 * time.Minute),
	}

	mysqlContainer, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: mysqlReq,
		Started:          true,
		Reuse:            true,
	})
	if err != nil {
		return nil, fmt.Errorf("start mysql container: %w", err)
	}

	mysqlHost, err := mysqlContainer.Host(ctx)
	if err != nil {
		return nil, fmt.Errorf("get mysql host: %w", err)
	}

	mysqlPort, err := mysqlContainer.MappedPort(ctx, "3306/tcp")
	if err != nil {
		return nil, fmt.Errorf("get mysql port: %w", err)
	}

	etcdReq := testcontainers.ContainerRequest{
		Name:         etcdContainerName,
		Image:        defaultEtcdImage,
		ExposedPorts: []string{"2379/tcp"},
		Cmd: []string{
			"etcd",
			"--name=default",
			"--advertise-client-urls=http://0.0.0.0:2379",
			"--listen-client-urls=http://0.0.0.0:2379",
			"--listen-peer-urls=http://0.0.0.0:2380",
			"--initial-advertise-peer-urls=http://0.0.0.0:2380",
			"--initial-cluster=default=http://0.0.0.0:2380",
			"--initial-cluster-state=new",
		},
		WaitingFor: wait.ForLog("ready to serve client requests").WithStartupTimeout(2 * time.Minute),
	}

	etcdContainer, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: etcdReq,
		Started:          true,
		Reuse:            true,
	})
	if err != nil {
		return nil, fmt.Errorf("start etcd container: %w", err)
	}

	etcdHost, err := etcdContainer.Host(ctx)
	if err != nil {
		return nil, fmt.Errorf("get etcd host: %w", err)
	}

	etcdPort, err := etcdContainer.MappedPort(ctx, "2379/tcp")
	if err != nil {
		return nil, fmt.Errorf("get etcd port: %w", err)
	}

	// Verify MySQL is actually ready by attempting a connection
	if err := waitForMySQLReady(ctx, mysqlHost, mysqlPort.Int(), mysqlUser, mysqlPassword, mysqlDatabase); err != nil {
		return nil, fmt.Errorf("wait for mysql ready: %w", err)
	}

	return &Containers{
		MySQLContainer: mysqlContainer,
		EtcdContainer:  etcdContainer,
		MySQLHost:      mysqlHost,
		MySQLPort:      mysqlPort.Int(),
		MySQLUser:      mysqlUser,
		MySQLPassword:  mysqlPassword,
		MySQLDatabase:  mysqlDatabase,
		EtcdEndpoint:   fmt.Sprintf("%s:%s", etcdHost, etcdPort.Port()),
	}, nil
}

func ensureDockerHost() (string, error) {
	if host := strings.TrimSpace(os.Getenv("DOCKER_HOST")); host != "" {
		return host, nil
	}

	host, err := detectDockerHost()
	if err != nil {
		return "", err
	}
	if err := os.Setenv("DOCKER_HOST", host); err != nil {
		return "", fmt.Errorf("set DOCKER_HOST: %w", err)
	}
	return host, nil
}

func ensureDockerSocketOverride(dockerHost string) string {
	if override := strings.TrimSpace(os.Getenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE")); override != "" {
		return override
	}

	override := detectDockerSocketOverride(dockerHost)
	if override != "" {
		_ = os.Setenv("TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE", override)
	}
	return override
}

func detectDockerHost() (string, error) {
	if host, err := dockerContextHostLookup(); err == nil {
		host = strings.TrimSpace(host)
		if host != "" {
			return host, nil
		}
	}

	candidates := []string{"/var/run/docker.sock"}
	if homeDir, err := currentUserHomeDir(); err == nil && homeDir != "" {
		candidates = append(candidates,
			filepath.Join(homeDir, ".colima", "default", "docker.sock"),
			filepath.Join(homeDir, ".docker", "run", "docker.sock"),
		)
	}

	for _, socketPath := range candidates {
		if dockerSocketExists(socketPath) {
			return "unix://" + socketPath, nil
		}
	}

	return "", fmt.Errorf("docker host not found. Is Docker running?")
}

func detectDockerSocketOverride(dockerHost string) string {
	host := strings.TrimSpace(dockerHost)
	if !strings.HasPrefix(host, "unix://") {
		return ""
	}

	socketPath := strings.TrimSpace(strings.TrimPrefix(host, "unix://"))
	if socketPath == "" || socketPath == "/var/run/docker.sock" {
		return ""
	}

	if strings.HasSuffix(socketPath, "/docker.sock") {
		return "/var/run/docker.sock"
	}

	return ""
}

// Terminate stops and removes all containers.
func (c *Containers) Terminate(ctx context.Context) {
	if c == nil {
		return
	}
	if c.MySQLContainer != nil {
		_ = c.MySQLContainer.Terminate(ctx)
	}
	if c.EtcdContainer != nil {
		_ = c.EtcdContainer.Terminate(ctx)
	}
}

// waitForMySQLReady polls MySQL until it accepts connections.
func waitForMySQLReady(ctx context.Context, host string, port int, user, password, database string) error {
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?timeout=2s", user, password, host, port, database)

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
			return fmt.Errorf("timeout waiting for mysql, last error: %v", lastErr)
		case <-ticker.C:
			db, err := sql.Open("mysql", dsn)
			if err != nil {
				lastErr = err
				continue
			}
			err = db.PingContext(ctx)
			_ = db.Close()
			if err != nil {
				lastErr = err
				continue
			}
			return nil
		}
	}
}
