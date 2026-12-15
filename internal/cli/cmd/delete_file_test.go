package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
)

func TestParseDeleteManifest(t *testing.T) {
	m, err := parseDeleteManifest(`version: "1"
kind: Environment
metadata:
  name: demo
components:
  - name: ignored
`)
	require.NoError(t, err)
	assert.Equal(t, "1", m.Version)
	assert.Equal(t, "Environment", m.Kind)
	assert.Equal(t, "demo", m.Metadata.Name)

	_, err = parseDeleteManifest(`version: "1"
kind: Space
metadata:
  name: demo
`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported kind")
}

func TestDeleteFile_ResolvesExactNameAndCallsDestroy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.Contains(r.URL.RawQuery, "keyword=demo") {
			_, _ = w.Write([]byte(
				`{"data":{"environments":[` +
					`{"environmentId":"env-1","name":"demo"},` +
					`{"environmentId":"env-2","name":"demo-extra"}` +
					`]}}`,
			))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/destroy") {
			_, _ = w.Write([]byte(`{"data":{"taskId":"task-x","deleted":false,"environmentName":"demo"}}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	file := filepath.Join(t.TempDir(), "env.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`version: "1"
kind: Environment
metadata:
  name: demo
components:
  - name: should-not-be-sent
`), 0o600))

	deleteCmd := newVerbCmd("delete", "Delete a resource")
	configureDeleteFileMode(deleteCmd)
	testutil.AddGlobalFlags(deleteCmd)
	require.NoError(t, deleteCmd.Flags().Set("server", srv.URL))
	require.NoError(t, deleteCmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, deleteCmd.Flags().Set("yes", "true"))
	require.NoError(t, deleteCmd.Flags().Set("file", file))

	stdout, _, err := testutil.ExecuteCommand(t, deleteCmd, nil, "")
	require.NoError(t, err)
	assert.Contains(t, stdout, `environment "demo" teardown started.`)
	assert.Contains(t, strings.Join(paths, "\n"), "POST /api/v1/spaces/space-abc123/environments/env-1/destroy")
}

func TestDeleteFile_NotFoundDoesNotCallDestroy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	destroyCalled := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/destroy") {
			destroyCalled = true
			return
		}
		_, _ = w.Write([]byte(`{"data":{"environments":[]}}`))
	}))
	defer srv.Close()

	file := filepath.Join(t.TempDir(), "env.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`version: "1"
kind: Environment
metadata:
  name: missing
`), 0o600))

	deleteCmd := newVerbCmd("delete", "Delete a resource")
	configureDeleteFileMode(deleteCmd)
	testutil.AddGlobalFlags(deleteCmd)
	require.NoError(t, deleteCmd.Flags().Set("server", srv.URL))
	require.NoError(t, deleteCmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, deleteCmd.Flags().Set("yes", "true"))
	require.NoError(t, deleteCmd.Flags().Set("file", file))

	_, _, err := testutil.ExecuteCommand(t, deleteCmd, nil, "")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
	assert.False(t, destroyCalled)
}

func TestDeleteFileFlagIsOnlyFile(t *testing.T) {
	deleteCmd := newVerbCmd("delete", "Delete a resource")
	configureDeleteFileMode(deleteCmd)
	f := deleteCmd.Flags().Lookup("file")
	require.NotNil(t, f)
	assert.Equal(t, "f", f.Shorthand)
	assert.Nil(t, deleteCmd.Flags().Lookup("force"))
}
