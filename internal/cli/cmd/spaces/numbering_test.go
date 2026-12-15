package spaces

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
)

func TestSpaceNumberingCLI_GetSetAddAndToggle(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("BKENV_SERVER", "")

	var lastMethod, lastPath string
	var lastBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastMethod = r.Method
		lastPath = r.URL.Path
		lastBody = nil
		if r.Body != nil && r.Method != http.MethodGet {
			_ = json.NewDecoder(r.Body).Decode(&lastBody)
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/spaces/space-1/numbering":
			_, _ = w.Write([]byte(`{"data":{"config":{"space_id":"space-1","enabled":true,"max_count":32,"cooldown_seconds":600,"external_scope":"Tcaplus A"},"ranges":[{"range_id":"nrange-1","start_number":10000,"end_number":10499,"max_contiguous_available":496,"cooling_count":0,"enabled":true,"remaining_count":496,"total_count":500,"verification_note":"ok"}],"summary":{"total_count":500,"allocated_count":4,"cooling_count":0,"remaining_count":496,"max_contiguous_available":496}}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/spaces/space-1/numbering":
			_, _ = w.Write([]byte(`{"data":{"config":{"space_id":"space-1","enabled":true,"max_count":32}}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/spaces/space-1/numbering/ranges":
			_, _ = w.Write([]byte(`{"data":{"range":{"range_id":"nrange-2","start_number":10500,"end_number":10999,"enabled":true}}}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/spaces/space-1/numbering/ranges/nrange-1":
			_, _ = w.Write([]byte(`{"data":{"range":{"range_id":"nrange-1","enabled":false}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	t.Setenv("BKENV_SERVER", srv.URL)

	run := func(args ...string) (string, error) {
		cmd := newNumberingCmd()
		cmd.PersistentFlags().String("server", srv.URL, "")
		cmd.PersistentFlags().String("token", "", "")
		cmd.PersistentFlags().String("space", "", "")
		cmd.PersistentFlags().StringP("output", "o", "table", "")
		cmd.PersistentFlags().String("columns", "", "")
		out, _, err := testutil.ExecuteCommand(t, cmd, args, "")
		return out, err
	}

	// get
	out, err := run("get", "space-1")
	require.NoError(t, err)
	assert.Equal(t, http.MethodGet, lastMethod)
	assert.Contains(t, out, "nrange-1")
	assert.Contains(t, out, "10000~10499")

	// set（支持 --cooldown-seconds）
	_, err = run(
		"set", "space-1",
		"--enabled", "--max-count", "32", "--cooldown-seconds", "300", "--external-scope", "Tcaplus A",
	)
	require.NoError(t, err)
	assert.Equal(t, http.MethodPut, lastMethod)
	assert.Equal(t, true, lastBody["enabled"])
	assert.Equal(t, float64(32), lastBody["max_count"])
	assert.Equal(t, float64(300), lastBody["cooldown_seconds"])

	// add-range
	_, err = run("add-range", "space-1", "--start", "10500", "--end", "10999", "--note", "checked")
	require.NoError(t, err)
	assert.Equal(t, http.MethodPost, lastMethod)
	assert.Equal(t, float64(10500), lastBody["start_number"])

	// disable-range
	_, err = run("disable-range", "space-1", "nrange-1")
	require.NoError(t, err)
	assert.Equal(t, http.MethodPatch, lastMethod)
	assert.Equal(t, "/api/v1/spaces/space-1/numbering/ranges/nrange-1", lastPath)
	assert.Equal(t, false, lastBody["enabled"])
}
