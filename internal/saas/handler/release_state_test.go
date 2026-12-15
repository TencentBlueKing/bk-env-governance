package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
)

func TestReleaseStateFollowsTask(t *testing.T) {
	status := "running"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/api/v1/tasks/task-1", r.URL.Path)
		_ = json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"taskId": "task-1", "status": status}})
	}))
	defer server.Close()
	mgr, err := client.NewManager(config.UpstreamConfig{Bkenv: config.BkenvUpstreamConfig{
		Mode: config.UpstreamModeDirect, Endpoint: server.URL,
	}}, "v1")
	require.NoError(t, err)
	m := NewWorkbenchModule(Deps{Clients: mgr})
	ctx := t.Context()
	require.NoError(t, m.recordReleaseState(ctx, "space", "env", "main", "v1", "task-1"))
	id, err := m.prepareReleaseState(ctx, "space", "env", "main", "v1")
	require.NoError(t, err)
	require.Equal(t, "task-1", id)
	_, err = m.prepareReleaseState(ctx, "space", "env", "main", "v2")
	require.ErrorIs(t, err, authz.ErrConflict)
	status = "failed"
	id, err = m.prepareReleaseState(ctx, "space", "env", "main", "v1")
	require.NoError(t, err)
	require.Empty(t, id)
	failed, err := m.repo.GetEnvExtension(ctx, "space", "env")
	require.NoError(t, err)
	require.Equal(t, "failed", failed.ReleaseStatus)
	require.Empty(t, failed.CurrentBuild)
	status = "running"
	id, err = m.prepareReleaseState(ctx, "space", "env", "main", "v1")
	require.NoError(t, err)
	require.Equal(t, "task-1", id)
	status = "success"
	id, err = m.prepareReleaseState(ctx, "space", "env", "main", "v1")
	require.NoError(t, err)
	require.Empty(t, id)
	rows, err := m.repo.ListEnvExtensions(ctx, "space")
	require.NoError(t, err)
	require.Equal(t, "main", rows[0].CurrentVerLine)
	require.Equal(t, "v1", rows[0].CurrentBuild)
	require.NoError(t, m.recordReleaseState(ctx, "space", "env", "main", "v2", "task-2"))
	current, err := m.reconcileReleaseState(ctx, failed)
	require.NoError(t, err)
	require.Equal(t, "task-2", current.ReleaseTaskID)
	require.Equal(t, "running", current.ReleaseStatus)
	require.Equal(t, "v1", current.CurrentBuild)

	// 校验平台终态 rolledBack 与 finished 均可正确对账。
	status = "rolledBack"
	require.NoError(t, m.recordReleaseState(ctx, "space", "env-2", "main", "v3", "task-1"))
	id, err = m.prepareReleaseState(ctx, "space", "env-2", "main", "v3")
	require.NoError(t, err)
	require.Empty(t, id)
	rolled, err := m.repo.GetEnvExtension(ctx, "space", "env-2")
	require.NoError(t, err)
	require.Equal(t, "failed", rolled.ReleaseStatus)

	status = "finished"
	id, err = m.prepareReleaseState(ctx, "space", "env-2", "main", "v3")
	require.NoError(t, err)
	require.Empty(t, id)
	done, err := m.repo.GetEnvExtension(ctx, "space", "env-2")
	require.NoError(t, err)
	require.Equal(t, "succeeded", done.ReleaseStatus)
	require.Equal(t, "v3", done.CurrentBuild)
}
