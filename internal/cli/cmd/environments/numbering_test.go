package environments

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
)

func TestEnvironmentCLI_CreateWithNumberCountAndDescribe(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var createdBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/spaces/space-1/environments":
			_ = json.NewDecoder(r.Body).Decode(&createdBody)
			_, _ = w.Write([]byte(`{"data":{"environment":{"environmentId":"env-1","name":"sgame-01","numbering":{"status":"PENDING","requested_count":4}}}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/spaces/space-1/environments/env-1":
			_, _ = w.Write([]byte(`{"data":{"environment":{"environmentId":"env-1","name":"sgame-01","displayName":"Sgame 01","status":"running","numbering":{"status":"BOUND","requested_count":4,"number":10000,"numbers":[10000,10001,10002,10003]}}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	t.Setenv("BKENV_SERVER", srv.URL)

	// create env --number-count 4
	createCmd := newCreateCmd()
	testutil.AddGlobalFlags(createCmd)
	_, _, err := testutil.ExecuteCommand(t, createCmd, []string{
		"--space", "space-1",
		"--name", "sgame-01",
		"--display-name", "Sgame 01",
		"--number-count", "4",
	}, "")
	require.NoError(t, err)
	numbering, ok := createdBody["numbering"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(4), numbering["count"])

	// describe env 展示 Numbering 分段
	descCmd := newDescribeCmd()
	testutil.AddGlobalFlags(descCmd)
	out, _, err := testutil.ExecuteCommand(t, descCmd, []string{"--space", "space-1", "env-1"}, "")
	require.NoError(t, err)
	assert.Contains(t, out, "Numbering")
	assert.Contains(t, out, "BOUND")
	assert.Contains(t, out, "10000")
}
