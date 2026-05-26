// Package members provides CLI commands for space members.
package members

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
	"github.com/Tencent/bk-env-governance/internal/cli/config"
)

// TestGetCmd_ListMembers_UsesConfigDefaultSpaceAndEncodesQuery verifies member
// list requests use configured space and encoded filters.
func TestGetCmd_ListMembers_UsesConfigDefaultSpaceAndEncodesQuery(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	var gotPath string
	var gotQuery map[string][]string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(
			`{"data":{"members":[{"userId":"alice","displayName":"Alice",` +
				`"role":"developer","status":"active",` +
				`"joinedAt":"2026-03-25T00:00:00Z"}],` +
				`"page":2,"pageSize":30,"total":1}}`,
		))
	}))
	defer srv.Close()

	require.NoError(t, config.Save(&config.Config{
		Server:       srv.URL,
		DefaultSpace: "space-abc123",
	}))

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("role", "developer"))
	require.NoError(t, cmd.Flags().Set("status", "active"))
	require.NoError(t, cmd.Flags().Set("page", "2"))
	require.NoError(t, cmd.Flags().Set("page-size", "30"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, "/api/v1/spaces/space-abc123/members", gotPath)
	assert.Equal(t, "developer", first(gotQuery["role"]))
	assert.Equal(t, "active", first(gotQuery["status"]))
	assert.Equal(t, "2", first(gotQuery["page"]))
	assert.Equal(t, "30", first(gotQuery["pageSize"]))
	assert.Contains(t, stdout, "alice")
	assert.Contains(t, stdout, "USER ID")
}

// TestCreateCmd_AddMember_PostsJSON verifies add-member requests post JSON bodies.
func TestCreateCmd_AddMember_PostsJSON(t *testing.T) {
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
		_, _ = w.Write([]byte(`{"data":{"userId":"bob","role":"admin"}}`))
	}))
	defer srv.Close()

	cmd := newCreateCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("output", "json"))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("user-id", "bob"))
	require.NoError(t, cmd.Flags().Set("role", "admin"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodPost, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/members", gotPath)
	assert.Equal(t, "bob", gotBody["userId"])
	assert.Equal(t, "admin", gotBody["role"])
	assert.Contains(t, stdout, `"userId"`)
}

// TestDeleteCmd_WithForce_DeletesMember verifies forced deletion calls the delete API.
func TestDeleteCmd_WithForce_DeletesMember(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	var gotMethod string
	var gotPath string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	cmd := newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	require.NoError(t, cmd.Flags().Set("server", srv.URL))
	require.NoError(t, cmd.Flags().Set("space", "space-abc123"))
	require.NoError(t, cmd.Flags().Set("yes", "true"))

	stdout, _, err := testutil.ExecuteCommand(t, cmd, []string{"bob"}, "")
	require.NoError(t, err)

	assert.Equal(t, http.MethodDelete, gotMethod)
	assert.Equal(t, "/api/v1/spaces/space-abc123/members/bob", gotPath)
	assert.Contains(t, stdout, `member "bob" deleted`)
}

// TestMemberCommands_UseUserIDsInCommandMetadata verifies command metadata uses user IDs.
func TestMemberCommands_UseUserIDsInCommandMetadata(t *testing.T) {
	getCmd := newGetCmd()
	createCmd := newCreateCmd()
	describeCmd := newDescribeCmd()
	deleteCmd := newDeleteCmd()

	assert.Equal(t, "members [user-id]", getCmd.Use)
	assert.Contains(t, getCmd.Long, "by user ID")
	assert.Contains(t, getCmd.Example, "bkenv get members user-abc123 --space space-abc123")

	assert.Contains(
		t,
		createCmd.Example,
		"bkenv create member --space space-abc123 --user-id user-abc123 --role developer",
	)

	assert.Equal(t, "member <user-id>", describeCmd.Use)
	assert.Contains(t, describeCmd.Example, "bkenv describe member user-abc123 --space space-abc123")

	assert.Equal(t, "member <user-id>", deleteCmd.Use)
	assert.Contains(t, deleteCmd.Example, "bkenv delete member user-abc123 --space space-abc123")
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
