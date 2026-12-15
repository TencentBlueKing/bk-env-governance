// Package e2e provides shared setup and configuration for end-to-end tests.
package e2e

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/setup"
)

var (
	baseURL    string
	services   *setup.Services
	containers *setup.Containers
	startErr   error
	envMu      sync.Mutex
	envStarted bool
	envStopped bool
)

// RunWithEnv starts the E2E environment (unless E2E_BASE_URL is set).
func RunWithEnv(m interface{ Run() int }) int {
	if err := StartEnv(); err != nil {
		fmt.Fprintf(os.Stderr, "E2E setup failed: %v\n", err)
		return 1
	}
	defer func() {
		_ = StopEnv()
	}()
	if startErr != nil {
		return 1
	}
	return m.Run()
}

// StartEnv starts the shared E2E environment once.
func StartEnv() error {
	envMu.Lock()
	if envStarted {
		err := startErr
		envMu.Unlock()
		return err
	}
	envStarted = true
	envStopped = false
	envMu.Unlock()

	startErr = startEnv()
	return startErr
}

// StopEnv stops the shared E2E environment and releases test containers.
func StopEnv() error {
	envMu.Lock()
	if !envStarted || envStopped {
		envMu.Unlock()
		return nil
	}
	envStopped = true
	currentServices := services
	currentContainers := containers
	services = nil
	containers = nil
	envMu.Unlock()

	if currentServices != nil {
		currentServices.Stop()
	}
	if currentContainers != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		currentContainers.Terminate(ctx)
	}
	return nil
}

// BaseURL returns the gateway base URL for tests.
func BaseURL() string {
	if baseURL == "" {
		if err := StartEnv(); err != nil {
			panic(fmt.Sprintf("E2E environment not ready: %v", err))
		}
	}
	return baseURL
}

// NewClient returns an E2E API client.
// Panics if the E2E environment failed to start.
func NewClient() *client.Client {
	if startErr != nil {
		panic(fmt.Sprintf("E2E environment not ready: %v", startErr))
	}
	c := client.New(BaseURL())
	c.BearerToken = Config().Token
	return c
}

// NewViewerClient returns a client authenticated as the fixed E2E viewer identity.
func NewViewerClient() *client.Client {
	c := client.New(BaseURL()).WithUser(E2EViewerUserID)
	c.BearerToken = Config().ViewerToken
	return c
}

// NewCookieClient 用 Cookie 登录（bk_uid + bk_ticket），供需要用户态网关凭证的用例。
func NewCookieClient() *client.Client {
	if startErr != nil {
		panic(fmt.Sprintf("E2E environment not ready: %v", startErr))
	}
	c := client.New(BaseURL())
	c.UserID = E2EAdminUserID
	c.BkUID = E2EAdminUserID
	c.BkTicket = "e2e-ticket"
	return c
}

// AdminToken returns the automatic token or externally supplied E2E_TOKEN.
func AdminToken() string { return Config().Token }

// ViewerToken returns the automatic token or externally supplied E2E_VIEWER_TOKEN.
func ViewerToken() string { return Config().ViewerToken }

// WriteForbidden reports whether the current suite is in readonly-external zero-write mode.
func WriteForbidden() bool { return Config().ReadonlyExternal }

// CurrentContainers returns the currently running shared E2E containers, if any.
func CurrentContainers() *setup.Containers {
	return containers
}

func startEnv() error {
	if err := ConfigError(); err != nil {
		return err
	}
	// production-readonly / old-stack-readonly：外部网关 + frozen readonly DSN，禁止 StartContainers。
	if Config().ReadonlyExternal {
		baseURL = Config().BaseURL
		return nil
	}
	if cfgBase := Config().BaseURL; cfgBase != "" {
		baseURL = cfgBase
		return nil
	}
	if envBase := os.Getenv("E2E_BASE_URL"); envBase != "" {
		baseURL = envBase
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	var err error
	containers, err = setup.StartContainers(ctx)
	if err != nil {
		return fmt.Errorf("start containers: %w", err)
	}

	services, err = setup.StartServices(ctx, containers)
	if err != nil {
		cleanupContainers()
		return fmt.Errorf("start services: %w", err)
	}

	if err := services.WaitForReady(ctx); err != nil {
		if services != nil {
			services.Stop()
			services = nil
		}
		cleanupContainers()
		return fmt.Errorf("wait for services ready: %w", err)
	}

	baseURL = fmt.Sprintf("http://127.0.0.1:%d", services.GatewayHTTPPort)
	return nil
}

func cleanupContainers() {
	if containers == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	containers.Terminate(ctx)
	containers = nil
}

// StartError returns startup errors for TestMain.
func StartError() error {
	return startErr
}
