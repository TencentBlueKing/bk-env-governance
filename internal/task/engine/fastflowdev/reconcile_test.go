package fastflowdev

import (
	"context"
	"github.com/Tencent/bk-env-governance/pkg/store/model"
	"github.com/Tencent/bk-env-governance/pkg/store/taskengine"
	"github.com/Tencent/bk-env-governance/pkg/testutil"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestReconcileFailedTasksBeforeList(t *testing.T) {
	ctx := context.Background()
	db := testutil.SetupTestDB(t, &model.TaskEngineMetadata{})
	require.NoError(t, db.Exec("CREATE TABLE dag_instances (id TEXT PRIMARY KEY, status TEXT, cmd JSON)").Error)
	require.NoError(t, db.Exec("CREATE TABLE task_instances (dag_ins_id TEXT, status TEXT)").Error)
	store := taskengine.NewMySQLMetadataStore(db)
	for _, tc := range []struct{ id, space, env, cmd, step string }{
		{"done", "s", "e", "null", "init"},
		{"active", "s", "e", "null", "running"},
		{"retry", "s", "e", `{"Name":"retry"}`, "init"},
		{"other", "s", "other", "null", "init"},
		{"outside", "other", "e", "null", "init"},
	} {
		require.NoError(t, store.Create(ctx, &model.TaskEngineMetadata{ProjectID: "default", TaskID: tc.id, SpaceID: tc.space, EnvironmentID: tc.env, EngineDagInsID: &tc.id, Status: "running"}))
		require.NoError(t, db.Exec("INSERT INTO dag_instances VALUES (?, 'running', ?)", tc.id, tc.cmd).Error)
		require.NoError(t, db.Exec("INSERT INTO task_instances VALUES (?, 'failed'), (?, ?)", tc.id, tc.id, tc.step).Error)
	}
	a := &Adapter{metadataDB: db}
	for range 2 {
		require.NoError(t, a.ReconcileFailedTasks(ctx, "s", "e", ""))
	}
	rows, total, err := store.List(ctx, &taskengine.ListFilter{Status: "failed"})
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "done", rows[0].TaskID)
	require.NotNil(t, rows[0].FinishedAt)
}
