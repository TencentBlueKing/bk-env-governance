package environments

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
)

func TestDeleteCmd_WithoutForce_CallsDelete(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var gotPath string
	var gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotMethod = r.Method
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	defer srv.Close()

	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("yes", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.NoError(t, err)
	assert.Equal(t, http.MethodDelete, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/environments/env-abc123", gotPath)
	assert.Contains(t, stdout, `env "env-abc123" deleted.`)
}

func TestDeleteCmd_WithForce_CallsDestroy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var gotPath string
	var gotMethod string
	var body map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotMethod = r.Method
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"taskId":"task-del-1","deleted":false,"environmentName":"demo"}}`))
	}))
	defer srv.Close()

	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("yes", "true"))
	require.NoError(t, cmd.Flags().Set("force", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-abc123"}, "")
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/environments/env-abc123/destroy", gotPath)
	assert.Contains(t, stdout, `environment "demo" teardown started.`)
	assert.Contains(t, stdout, "deleteTaskId: task-del-1")
	assert.Contains(t, stdout, "bkenv describe task task-del-1")
}

func TestDeleteCmd_ForceNotShortF(t *testing.T) {
	cmd := newDeleteCmd()
	force := cmd.Flags().Lookup("force")
	require.NotNil(t, force)
	assert.Empty(t, force.Shorthand)
	yes := cmd.Flags().Lookup("yes")
	require.NotNil(t, yes)
	assert.Equal(t, "y", yes.Shorthand)
}

func TestDeleteCmd_DryRun_CallsDestroyDryRun(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var body map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"dryRun":true,"deleted":false,"environmentName":"demo","environmentId":"env-1",` +
				`"componentNames":["mysql","redis"]}}`,
		))
	}))
	defer srv.Close()

	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("dry-run", "true"))
	require.NoError(t, cmd.Flags().Set("wait", "true")) // ignored with dry-run

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-1"}, "")
	require.NoError(t, err)
	assert.Equal(t, true, body["dryRun"])
	assert.Contains(t, stdout, "Dry-run destroy")
	assert.Contains(t, stdout, "mysql")
	assert.Contains(t, stdout, "redis")
	assert.NotContains(t, stdout, "teardown started")
}

func TestDeleteCmd_EmptyEnvDeletedMessage(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"deleted":true,"environmentName":"empty","taskId":""}}`))
	}))
	defer srv.Close()

	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("yes", "true"))
	require.NoError(t, cmd.Flags().Set("force", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-empty"}, "")
	require.NoError(t, err)
	assert.Contains(t, stdout, `environment "empty" deleted.`)
	assert.NotContains(t, stdout, "deleteTaskId")
}

func TestDeleteCmd_WaitSuccessWhenEnvGone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	orig := destroyPollInterval
	destroyPollInterval = time.Millisecond
	defer func() { destroyPollInterval = orig }()

	getCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/destroy") {
			_, _ = w.Write([]byte(`{"data":{"taskId":"task-1","deleted":false,"environmentName":"demo"}}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") {
			_, _ = w.Write([]byte(`{"data":{"task":{"taskId":"task-1","status":"running"}}}`))
			return
		}
		getCalls++
		if getCalls >= 2 {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"missing"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"environment":{"environmentId":"env-1","name":"demo"}}}`))
	}))
	defer srv.Close()

	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("yes", "true"))
	require.NoError(t, cmd.Flags().Set("force", "true"))
	require.NoError(t, cmd.Flags().Set("wait", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-1"}, "")
	require.NoError(t, err)
	assert.Contains(t, stdout, `environment "demo" deleted.`)
}

func TestDeleteCmd_WaitDoesNotTreatServerErrorAsDeleted(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	orig := destroyPollInterval
	destroyPollInterval = time.Millisecond
	defer func() { destroyPollInterval = orig }()

	getCalls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/destroy") {
			_, _ = w.Write([]byte(`{"data":{"taskId":"task-1","deleted":false,"environmentName":"demo"}}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") {
			_, _ = w.Write([]byte(`{"data":{"task":{"taskId":"task-1","status":"running"}}}`))
			return
		}
		getCalls++
		switch getCalls {
		case 1:
			_, _ = w.Write([]byte(`{"data":{"environment":{"environmentId":"env-1","name":"demo"}}}`))
		case 2:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":{"code":"INTERNAL","message":"boom"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"NOT_FOUND","message":"missing"}}`))
		}
	}))
	defer srv.Close()

	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("yes", "true"))
	require.NoError(t, cmd.Flags().Set("force", "true"))
	require.NoError(t, cmd.Flags().Set("wait", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-1"}, "")
	require.NoError(t, err)
	assert.Contains(t, stdout, `environment "demo" deleted.`)
	assert.GreaterOrEqual(t, getCalls, 3, "should retry after 500 instead of treating it as deleted")
}

func TestDeleteCmd_WaitPermissionDeniedFails(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	orig := destroyPollInterval
	destroyPollInterval = time.Millisecond
	defer func() { destroyPollInterval = orig }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/destroy") {
			_, _ = w.Write([]byte(`{"data":{"taskId":"task-1","deleted":false,"environmentName":"demo"}}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") {
			_, _ = w.Write([]byte(`{"data":{"task":{"taskId":"task-1","status":"running"}}}`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":{"code":"PERMISSION_DENIED","message":"no access"}}`))
	}))
	defer srv.Close()

	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("yes", "true"))
	require.NoError(t, cmd.Flags().Set("force", "true"))
	require.NoError(t, cmd.Flags().Set("wait", "true"))

	_, stderr, err := testutil.ExecuteCommand(t, cmd, []string{"env-1"}, "")
	require.Error(t, err)
	assert.Contains(t, stderr+err.Error(), "PERMISSION_DENIED")
	assert.NotContains(t, stderr, `deleted.`)
}

func TestDeleteCmd_ConfirmAbortDoesNotCallDestroy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	destroyCalled := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/destroy") {
			destroyCalled = true
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(
			`{"data":{"environment":{"environmentId":"env-1","name":"demo","componentCount":2}}}`,
		))
	}))
	defer srv.Close()

	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("force", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"env-1"}, "n\n")
	require.NoError(t, err)
	assert.False(t, destroyCalled)
	assert.Contains(t, stdout, "Aborted.")
}
