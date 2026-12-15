// Package spaces provides CLI commands for spaces.
package spaces

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
)

func jwtWithUsername(username string) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"username":"` + username + `"}`))
	return header + "." + payload + ".sig"
}

// TestGetCmd_ListSpaces_RendersTableAndEncodesQuery verifies list requests
// encode filters and render tables.
func TestGetCmd_ListSpaces_RendersTableAndEncodesQuery(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string
	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"spaces":[{"spaceId":"space-123","name":"sp-a",` +
				`"displayName":"Space A","status":"active",` +
				`"createdAt":"2026-03-25T00:00:00Z",` +
				`"statistics":{"environmentCount":3}}],` +
				`"page":2,"pageSize":50,"total":1}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("status", "active"))
	require.NoError(t, cmd.Flags().Set("page", "2"))
	require.NoError(t, cmd.Flags().Set("page-size", "50"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces", gotPath)
	assert.Equal(t, "active", first(gotQuery["status"]))
	assert.Equal(t, "2", first(gotQuery["page"]))
	assert.Equal(t, "50", first(gotQuery["pageSize"]))
	assert.Contains(t, stdout, "SPACE ID")
	assert.Contains(t, stdout, "space-123")
	assert.Contains(t, stdout, "NAME")
	assert.Contains(t, stdout, "sp-a")
	assert.Contains(t, stdout, "Space A")
	assert.Contains(t, stdout, "ENVS")
	assert.Contains(t, stdout, "3")
}

// TestGetCmd_GetSingleSpace_RendersTableWithSpaceID verifies get output includes space IDs.
func TestGetCmd_GetSingleSpace_RendersTableWithSpaceID(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"space":{"spaceId":"space-abc123","name":"demo-space",` +
				`"displayName":"Space A","status":"active",` +
				`"createdAt":"2026-03-25T00:00:00Z",` +
				`"statistics":{"environmentCount":5}}}}`,
		))
	}))
	defer srv.Close()

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"space-abc123"}, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/space-abc123", gotPath)
	assert.Contains(t, stdout, "SPACE ID")
	assert.Contains(t, stdout, "space-abc123")
	assert.Contains(t, stdout, "demo-space")
	assert.Contains(t, stdout, "ENVS")
	assert.Contains(t, stdout, "5")
}

// TestDescribeCmd_ShowsSpaceIDInBasicInfo verifies describe output shows space IDs.
func TestDescribeCmd_ShowsSpaceIDInBasicInfo(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"space":{"spaceId":"space-abc123","name":"demo-space",` +
				`"displayName":"Space A","status":"active",` +
				`"createdAt":"2026-03-25T00:00:00Z"}}}`,
		))
	}))
	defer srv.Close()

	cmd := newDescribeCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"space-abc123"}, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/space-abc123", gotPath)
	assert.Contains(t, stdout, "Basic Info:")
	assert.Contains(t, stdout, "Space ID")
	assert.Contains(t, stdout, "space-abc123")
}

// TestCreateCmd_CreateSpace_PostsJSONAndPrintsJSON verifies create posts JSON
// and prints JSON output.
func TestCreateCmd_CreateSpace_PostsJSONAndPrintsJSON(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string
	var gotBody map[string]interface{}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &gotBody))

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"space":{"name":"sp-a","displayName":"Space A"}}}`))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("token", jwtWithUsername("alice")))
	require.NoError(t, cmd.Flags().Set("output", "json"))
	require.NoError(t, cmd.Flags().Set("name", "sp-a"))
	require.NoError(t, cmd.Flags().Set("display-name", "Space A"))
	require.NoError(t, cmd.Flags().Set("description", "space desc"))
	require.NoError(t, cmd.Flags().Set("bk-biz-id", "2001"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/spaces", gotPath)
	assert.Equal(t, "sp-a", gotBody["name"])
	assert.Equal(t, "Space A", gotBody["displayName"])
	assert.Equal(t, "space desc", gotBody["description"])
	assert.EqualValues(t, 2001, gotBody["bkBizId"])
	assert.Equal(t, []interface{}{"alice"}, gotBody["managers"])
	assert.Contains(t, stdout, `"space"`)
	assert.Contains(t, stdout, `"name": "sp-a"`)
}

func TestCreateCmd_CreateSpace_YAMLWithoutManagersDefaultsCreator(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"space":{"name":"from-yaml"}}}`))
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "space.yaml")
	require.NoError(t, os.WriteFile(path, []byte("name: from-yaml\ndisplayName: From YAML\nbkBizId: 2001\n"), 0o600))

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("token", jwtWithUsername("alice")))
	require.NoError(t, cmd.Flags().Set("file", path))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)
	assert.Equal(t, []interface{}{"alice"}, gotBody["managers"])
}

func TestCreateCmd_CreateSpace_YAMLKeepsExplicitManagers(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"space":{"name":"from-yaml"}}}`))
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "space.yaml")
	require.NoError(t, os.WriteFile(path, []byte("name: from-yaml\nbkBizId: 2001\nmanagers:\n  - bob\n"), 0o600))

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("token", jwtWithUsername("alice")))
	require.NoError(t, cmd.Flags().Set("file", path))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)
	assert.Equal(t, []interface{}{"bob"}, gotBody["managers"])
}

// TestCreateCmd_CreateSpace_RequiresBkBizID verifies create requires a business ID.
func TestCreateCmd_CreateSpace_RequiresBkBizID(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", "http://example.invalid"))
	require.NoError(t, cmd.Flags().Set("name", "sp-a"))
	require.NoError(t, cmd.Flags().Set("display-name", "Space A"))

	_, stderr, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.Error(t, err)
	assert.Contains(t, stderr, "--bk-biz-id is required and must be greater than 0")
}

func TestCreateCmd_CreateSpace_SupportsTypeManagersAndBcsProjectFlags(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &gotBody))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"space":{"name":"sp-full"}}}`))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("token", jwtWithUsername("alice")))
	require.NoError(t, cmd.Flags().Set("name", "sp-full"))
	require.NoError(t, cmd.Flags().Set("display-name", "Full Space"))
	require.NoError(t, cmd.Flags().Set("bk-biz-id", "2001"))
	require.NoError(t, cmd.Flags().Set("type", "team"))
	require.NoError(t, cmd.Flags().Set("managers", "bob,charlie,bob"))
	require.NoError(t, cmd.Flags().Set("bcs-project-code", "bkenv-proj"))

	_, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"type": "team"}, gotBody["labels"])
	assert.Equal(t, []interface{}{"bob", "charlie"}, gotBody["managers"])
	assert.Equal(t, map[string]interface{}{
		"sourceType":  "bind",
		"projectCode": "bkenv-proj",
	}, gotBody["bcsProject"])
}

func TestCreateCmd_CreateSpace_ValidatesTypeAndBcsFlags(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", "http://example.invalid"))
	require.NoError(t, cmd.Flags().Set("name", "sp-a"))
	require.NoError(t, cmd.Flags().Set("bk-biz-id", "2001"))
	require.NoError(t, cmd.Flags().Set("type", "invalid"))

	_, stderr, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.Error(t, err)
	assert.Contains(t, stderr, "invalid --type")
}

// TestDeleteCmd_AbortWithoutForce_DoesNotCallServer verifies delete aborts
// before calling the server without force.
func TestDeleteCmd_AbortWithoutForce_DoesNotCallServer(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"space-abc123"}, "n\n")
	require.NoError(t, err)

	assert.False(t, hit)
	assert.Contains(t, stdout, `Are you sure you want to delete space "space-abc123"? [y/N]:`)
	assert.Contains(t, stdout, "Aborted.")
}

// TestEnableCmd_EnableSpace_UsesTypedClient verifies enable uses the typed client.
func TestEnableCmd_EnableSpace_UsesTypedClient(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"space":{"spaceId":"space-abc123","name":"demo-space","status":"active"}}}`))
	}))
	defer srv.Close()

	cmd := newEnableCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("output", "json"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"space-abc123"}, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/enable", gotPath)
	assert.Contains(t, stdout, `"status": "active"`)
}

// TestSpaceCommands_UseIDsInCommandMetadata verifies command metadata uses space IDs.
func TestSpaceCommands_UseIDsInCommandMetadata(t *testing.T) {
	getCmd := newGetCmd()
	describeCmd := newDescribeCmd()
	deleteCmd := newDeleteCmd()
	enableCmd := newEnableCmd()
	disableCmd := newDisableCmd()

	assert.Equal(t, "spaces [id]", getCmd.Use)
	assert.Contains(t, getCmd.Long, "by ID")
	assert.Contains(t, getCmd.Example, "bkenv get spaces space-abc123")

	assert.Equal(t, "space <id>", describeCmd.Use)
	assert.Contains(t, describeCmd.Example, "bkenv describe space space-abc123")

	assert.Equal(t, "space <id>", deleteCmd.Use)
	assert.Contains(t, deleteCmd.Example, "bkenv delete space space-abc123")

	assert.Equal(t, "enable <id>", enableCmd.Use)
	assert.Contains(t, enableCmd.Example, "bkenv space enable space-abc123")

	assert.Equal(t, "disable <id>", disableCmd.Use)
	assert.Contains(t, disableCmd.Example, "bkenv space disable space-abc123")
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
