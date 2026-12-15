package components

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
)

type recordedDelete struct {
	method string
	path   string
	query  map[string][]string
}

func newDeleteServer(t *testing.T, got *recordedDelete) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path, got.query = r.Method, r.URL.Path, r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runDelete(t *testing.T, serverURL string, flags map[string]string, args ...string) (string, error) {
	t.Helper()
	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", serverURL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("yes", "true"))
	for k, v := range flags {
		require.NoError(t, cmd.Flags().Set(k, v))
	}
	stdout, _, err := testutil.ExecuteCommand(t, cmd, args, "")
	return stdout, err
}

func TestDeleteCmd_SpaceScoped_UsesDedicatedPath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var got recordedDelete
	srv := newDeleteServer(t, &got)

	stdout, err := runDelete(t, srv.URL, map[string]string{"space-scoped": "true"}, "comp-clb")

	require.NoError(t, err)
	assert.Equal(t, http.MethodDelete, got.method)
	assert.Equal(t, "/api/v1/spaces/space-abc123/space-scoped-components/comp-clb", got.path)
	assert.Empty(t, got.query["skipCleanup"])
	assert.Empty(t, got.query["force"])
	assert.Contains(t, stdout, `space-scoped component "comp-clb" deletion accepted`)
}

func TestDeleteCmd_SpaceScoped_ForwardsSkipCleanupAndForce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var got recordedDelete
	srv := newDeleteServer(t, &got)

	_, err := runDelete(t, srv.URL, map[string]string{
		"space-scoped": "true", "skip-cleanup": "true", "force": "true",
	}, "comp-clb")

	require.NoError(t, err)
	assert.Equal(t, "/api/v1/spaces/space-abc123/space-scoped-components/comp-clb", got.path)
	assert.Equal(t, []string{"true"}, got.query["skipCleanup"])
	assert.Equal(t, []string{"true"}, got.query["force"])
}

func TestDeleteCmd_EnvironmentComponent_KeepsInstancePath(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var got recordedDelete
	srv := newDeleteServer(t, &got)

	stdout, err := runDelete(t, srv.URL, map[string]string{"skip-cleanup": "true"}, "comp-env")

	require.NoError(t, err)
	assert.Equal(t, "/api/v1/components/comp-env", got.path)
	assert.Equal(t, []string{"true"}, got.query["skipCleanup"])
	assert.Contains(t, stdout, `component "comp-env" deleted.`)
}

func TestDeleteCmd_ForceRequiresSpaceScoped(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var got recordedDelete
	srv := newDeleteServer(t, &got)

	_, err := runDelete(t, srv.URL, map[string]string{"force": "true"}, "comp-env")

	require.EqualError(t, err, "--force is only supported together with --space-scoped")
	assert.Empty(t, got.path)
}
