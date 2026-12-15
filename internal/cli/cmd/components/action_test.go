package components

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
	"github.com/Tencent/bk-env-governance/internal/cli/cmdutil"
)

type actionServer struct {
	*httptest.Server
	actionCalls int
	gotPath     string
	gotBody     map[string]any
	taskStatus  string
}

func newActionServer(t *testing.T, taskStatus string) *actionServer {
	t.Helper()
	s := &actionServer{taskStatus: taskStatus}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			s.actionCalls++
			s.gotPath = r.URL.Path
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &s.gotBody)
			_, _ = w.Write([]byte(`{"data":{"success":true,"taskId":"task-act-1"}}`))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") {
			_, _ = w.Write([]byte(`{"data":{"task":{"taskId":"task-act-1","status":"` + s.taskStatus + `",` +
				`"error":{"message":"清档事务失败"}}}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(s.Close)
	return s
}

func newTestActionCmd(t *testing.T, serverURL string, flags map[string]string) *actionCmdUnderTest {
	t.Helper()
	cmd := newActionCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", serverURL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	for k, v := range flags {
		require.NoError(t, cmd.Flags().Set(k, v))
	}
	return &actionCmdUnderTest{t: t, cmd: cmd}
}

func withStdinTerminal(t *testing.T, terminal bool) {
	t.Helper()
	orig := stdinIsTerminal
	stdinIsTerminal = func(io.Reader) bool { return terminal }
	t.Cleanup(func() { stdinIsTerminal = orig })
}

func TestActionCmd_YesSubmitsActionWithSpace(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	srv := newActionServer(t, "success")

	stdout, _, err := newTestActionCmd(t, srv.URL, map[string]string{"yes": "true"}).run("comp-abc123", "truncate", "")
	require.NoError(t, err)

	assert.Equal(t, 1, srv.actionCalls)
	assert.Equal(t, "/api/v1/components/comp-abc123/actions/truncate", srv.gotPath)
	assert.Equal(t, "space-abc123", srv.gotBody["spaceId"])
	assert.Contains(t, stdout, "task-act-1")
	assert.Contains(t, stdout, "bkenv describe task task-act-1")
}

func TestActionCmd_ConfirmedInteractively(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withStdinTerminal(t, true)
	srv := newActionServer(t, "success")

	stdout, _, err := newTestActionCmd(t, srv.URL, nil).run("comp-abc123", "truncate", "y\n")
	require.NoError(t, err)
	assert.Contains(t, stdout, "task-act-1")
	assert.Equal(t, 1, srv.actionCalls)
}

func TestActionCmd_DeclinedDoesNotCallAPI(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withStdinTerminal(t, true)
	srv := newActionServer(t, "success")

	stdout, _, err := newTestActionCmd(t, srv.URL, nil).run("comp-abc123", "truncate", "n\n")
	require.Error(t, err)
	assert.Contains(t, stdout, "comp-abc123", "确认提示应包含组件 ID")
	assert.Contains(t, stdout, "truncate", "确认提示应包含动作名")
	assert.Zero(t, srv.actionCalls)
}

func TestRegister_MountsComponentActionCommand(t *testing.T) {
	root := &cobra.Command{Use: "bkenv"}
	verbs := &cmdutil.VerbCommands{
		Get: &cobra.Command{Use: "get"}, Create: &cobra.Command{Use: "create"}, Delete: &cobra.Command{Use: "delete"},
		Update: &cobra.Command{Use: "update"}, Describe: &cobra.Command{Use: "describe"},
	}
	Register(verbs, root)

	cmd, _, err := root.Find([]string{"component", "action"})
	require.NoError(t, err)
	assert.Equal(t, "action", cmd.Name())
}

func TestActionCmd_NonInteractiveWithoutYesFails(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	withStdinTerminal(t, false)
	srv := newActionServer(t, "success")

	_, _, err := newTestActionCmd(t, srv.URL, nil).run("comp-abc123", "truncate", "y\n")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--yes")
	assert.Zero(t, srv.actionCalls)
}

func TestActionCmd_WaitSucceeds(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	shrinkDeployPollInterval(t)
	srv := newActionServer(t, "success")

	stdout, _, err := newTestActionCmd(t, srv.URL, map[string]string{"yes": "true", "wait": "true"}).
		run("comp-abc123", "rebuild", "")
	require.NoError(t, err)
	assert.Contains(t, stdout, "rebuild")
	assert.Contains(t, stdout, "succeeded")
}

func TestActionCmd_WaitJSONOutputHasNoTrailingText(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	shrinkDeployPollInterval(t)
	srv := newActionServer(t, "success")

	stdout, _, err := newTestActionCmd(t, srv.URL, map[string]string{"yes": "true", "wait": "true", "output": "json"}).
		run("comp-abc123", "truncate", "")
	require.NoError(t, err)
	var parsed map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &parsed), "stdout should be pure JSON: %s", stdout)
	assert.Equal(t, "task-act-1", parsed["taskId"])
}

func TestActionCmd_WaitFailedExitsNonZero(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	shrinkDeployPollInterval(t)
	srv := newActionServer(t, "failed")

	_, _, err := newTestActionCmd(t, srv.URL, map[string]string{"yes": "true", "wait": "true"}).
		run("comp-abc123", "truncate", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "truncate")
	assert.Contains(t, err.Error(), "清档事务失败")
}

func TestActionCmd_WithParamsJSON(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	srv := newActionServer(t, "success")

	_, _, err := newTestActionCmd(t, srv.URL, map[string]string{
		"yes":    "true",
		"params": `{"configset":"game-ops","file":"reload.sh","args":["--zone","1001"]}`,
	}).run("comp-app", "run_script", "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/components/comp-app/actions/run_script", srv.gotPath)
	params, ok := srv.gotBody["inputParams"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "game-ops", params["configset"])
	assert.Equal(t, "reload.sh", params["file"])
	assert.Equal(t, []any{"--zone", "1001"}, params["args"])
}

func TestActionCmd_WithParamsFileYAML(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	srv := newActionServer(t, "success")
	file := filepath.Join(t.TempDir(), "params.yaml")
	require.NoError(t, os.WriteFile(file, []byte("configset: game-ops\nfile: check.sh\ntimeout_seconds: 120\n"), 0o600))

	_, _, err := newTestActionCmd(t, srv.URL, map[string]string{
		"yes":         "true",
		"params-file": file,
	}).run("comp-app", "run_script", "")
	require.NoError(t, err)

	params, ok := srv.gotBody["inputParams"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "game-ops", params["configset"])
	assert.Equal(t, "check.sh", params["file"])
	assert.Equal(t, float64(120), params["timeout_seconds"])
}

func TestActionCmd_ParamsValidationErrors(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	srv := newActionServer(t, "success")
	file := filepath.Join(t.TempDir(), "params.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"configset":"g","file":"a.sh"}`), 0o600))

	_, _, err := newTestActionCmd(t, srv.URL, map[string]string{
		"yes":         "true",
		"params":      `{"configset":"g","file":"a.sh"}`,
		"params-file": file,
	}).run("comp-app", "run_script", "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be used together")
	assert.Zero(t, srv.actionCalls)

	_, _, err = newTestActionCmd(t, srv.URL, map[string]string{
		"yes":    "true",
		"params": `{not-json`,
	}).run("comp-app", "run_script", "")
	require.Error(t, err)
	assert.Zero(t, srv.actionCalls)
}

type actionCmdUnderTest struct {
	t   *testing.T
	cmd *cobra.Command
}

func (c *actionCmdUnderTest) run(componentID, action, stdin string) (string, string, error) {
	c.t.Helper()
	return testutil.ExecuteCommand(c.t, c.cmd, []string{componentID, action}, stdin)
}

func shrinkDeployPollInterval(t *testing.T) {
	t.Helper()
	orig := deployPollInterval
	deployPollInterval = time.Millisecond
	t.Cleanup(func() { deployPollInterval = orig })
}
