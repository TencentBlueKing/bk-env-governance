package support_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	component "github.com/Tencent/bk-env-governance/tests/e2e/specs/component"
	"github.com/stretchr/testify/require"
)

func TestCLIHelperBuildsAndRunsRealBkenv(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	result, err := component.RunCLI(ctx, component.CLIRequest{Args: []string{"version"}})

	require.NoError(t, err)
	require.Equal(t, 0, result.ExitCode)
	require.Contains(t, result.Stdout, "e2e-hook")
	require.Empty(t, result.Stderr)
	require.Positive(t, result.Duration)
}

func TestCLIHelperUsesIsolatedHomeSecureYAMLBearerAndCleanup(t *testing.T) {
	const token = "e2e-sensitive-token"
	var (
		gotAuthorization string
		gotBody          string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuthorization = r.Header.Get("Authorization")
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		gotBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"instance":{"name":"hook-e2e","componentId":"cmp-e2e"}}}`)
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	result, err := component.RunCLI(ctx, component.CLIRequest{
		Server: server.URL,
		Token:  token,
		Space:  "space-e2e",
		Args:   []string{"create", "component"},
		YAML: []byte(`templateId: tpl-e2e
name: hook-e2e
environmentId: env-e2e
hooks:
  - name: notify
    hookEvent: afterCreate
    templateRef: http-hook
`),
	})

	require.NoError(t, err)
	require.Equal(t, 0, result.ExitCode)
	require.Equal(t, "Bearer "+token, gotAuthorization)
	require.Contains(t, gotBody, `"name":"notify"`)
	require.Equal(t, os.FileMode(0o600), result.YAMLMode.Perm())
	require.NotEmpty(t, result.HomeDir)
	require.NotEqual(t, os.Getenv("HOME"), result.HomeDir)
	require.NotEmpty(t, result.BeforeSnapshot)
	require.Equal(t, result.BeforeSnapshot, result.AfterSnapshot,
		"CLI must not persist logs, caches, or configuration in isolated directories")
	for path, artifact := range result.AfterSnapshot {
		require.NotContains(t, artifact.Content, token, path)
		require.NotContains(t, artifact.Content, "Authorization: Bearer", path)
	}
	_, statErr := os.Stat(result.WorkDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
	require.NotContains(t, result.Stdout, token)
	require.NotContains(t, result.Stderr, token)
	require.Positive(t, result.Duration)
}

func TestCLIHelperReturnsSanitizedNonZeroResult(t *testing.T) {
	const token = "e2e-error-token"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, fmt.Sprintf("backend rejected token=%s", token), http.StatusBadRequest)
	}))
	defer server.Close()

	result, err := component.RunCLI(context.Background(), component.CLIRequest{
		Server: server.URL,
		Token:  token,
		Space:  "space-e2e",
		Args:   []string{"create", "component"},
		YAML: []byte(`templateId: tpl-e2e
name: hook-e2e
environmentId: env-e2e
`),
	})

	require.NoError(t, err)
	require.Equal(t, 1, result.ExitCode)
	require.True(t, strings.Contains(result.Stderr, "backend rejected") ||
		strings.Contains(result.Stderr, "HTTP 400"))
	require.NotContains(t, result.Stderr, token)
	require.NotContains(t, result.Stdout, token)
}
