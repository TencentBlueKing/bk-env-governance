// Package tasks provides CLI commands for tasks.
package tasks

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
)

// TestGetCmd_ListTasks_UsesGlobalEndpoint verifies task listings use the
// global endpoint.
func TestGetCmd_ListTasks_UsesGlobalEndpoint(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"tasks":[{"taskId":"t1","name":"job","type":"deploy",` +
				`"status":"running","spaceId":"cfg-space",` +
				`"createdAt":"2026-03-25T00:00:00Z"}],` +
				`"page":1,"pageSize":20,"total":1}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/tasks", gotPath)
	assert.Contains(t, stdout, "TASK ID")
	assert.Contains(t, stdout, "t1")
	assert.Contains(t, stdout, "deploy")
}

// TestGetCmd_ListTasks_DoesNotRequireSpace verifies task listings do not
// require a space.
func TestGetCmd_ListTasks_DoesNotRequireSpace(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"tasks":[],"page":1,"pageSize":20,"total":0}}`))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/tasks", gotPath)
}

// TestGetCmd_ListTasks_AllowsSpaceFlagWithoutChangingEndpoint verifies the
// space flag does not change the endpoint.
func TestGetCmd_ListTasks_AllowsSpaceFlagWithoutChangingEndpoint(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"tasks":[],"page":1,"pageSize":20,"total":0}}`))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "sp-1"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/tasks", gotPath)
}

// TestGetCmd_ListTasks_EncodesQueryParams verifies task listing query params are encoded.
func TestGetCmd_ListTasks_EncodesQueryParams(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string
	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"tasks":[],"page":2,"pageSize":50,"total":0}}`))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("status", "running"))
	require.NoError(t, cmd.Flags().Set("type", "deploy"))
	require.NoError(t, cmd.Flags().Set("page", "2"))
	require.NoError(t, cmd.Flags().Set("page-size", "50"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/tasks", gotPath)
	assert.Equal(t, "running", first(gotQuery["status"]))
	assert.Equal(t, "deploy", first(gotQuery["type"]))
	assert.Equal(t, "2", first(gotQuery["page"]))
	assert.Equal(t, "50", first(gotQuery["pageSize"]))
}

// TestCancelCmd_PostsCancelWithJSONBody verifies cancel posts an empty JSON body.
func TestCancelCmd_PostsCancelWithJSONBody(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string
	var gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		b, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		gotBody = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cmd := newCancelCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"task-xyz"}, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/tasks/task-xyz/cancel", gotPath)
	assert.Equal(t, "{}", gotBody)
	assert.Contains(t, stdout, `task "task-xyz" cancel successful`)
}

// TestPauseCmd_PostsPauseWithJSONBody verifies pause posts an empty JSON body.
func TestPauseCmd_PostsPauseWithJSONBody(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string
	var gotBody string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		b, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		gotBody = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cmd := newPauseCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"task-pause-1"}, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/tasks/task-pause-1/pause", gotPath)
	assert.Equal(t, "{}", gotBody)
	assert.Contains(t, stdout, `task "task-pause-1" pause successful`)
}

// TestTaskCommands_UseTaskIDsInCommandMetadata verifies command metadata uses task IDs.
func TestTaskCommands_UseTaskIDsInCommandMetadata(t *testing.T) {
	getCmd := newGetCmd()
	describeCmd := newDescribeCmd()
	cancelCmd := newCancelCmd()
	pauseCmd := newPauseCmd()
	resumeCmd := newResumeCmd()
	retryCmd := newRetryCmd()

	assert.Equal(t, "tasks [id]", getCmd.Use)
	assert.Contains(t, getCmd.Long, "by ID")
	assert.Contains(t, getCmd.Example, "bkenv get tasks task-abc123")

	assert.Equal(t, "task <id>", describeCmd.Use)
	assert.Contains(t, describeCmd.Example, "bkenv describe task task-abc123")

	assert.Equal(t, "cancel <id>", cancelCmd.Use)
	assert.Contains(t, cancelCmd.Example, "bkenv task cancel task-abc123")

	assert.Equal(t, "pause <id>", pauseCmd.Use)
	assert.Contains(t, pauseCmd.Example, "bkenv task pause task-abc123")

	assert.Equal(t, "resume <id>", resumeCmd.Use)
	assert.Contains(t, resumeCmd.Example, "bkenv task resume task-abc123")

	assert.Equal(t, "retry <id>", retryCmd.Use)
	assert.Contains(t, retryCmd.Example, "bkenv task retry task-abc123")
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
