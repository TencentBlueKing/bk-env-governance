package scene

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/saas/model"
)

func TestReleaseMetadataIsolation(t *testing.T) {
	for label, repo := range map[string]Repository{"memory": NewRepository(nil), "sql": NewRepository(openTestStore(t))} {
		t.Run(label, func(t *testing.T) {
			ctx := t.Context()
			_, err := repo.ChangeEnvExtension(ctx, "space", "env", func(e *model.EnvExtension) error {
				e.ReleaseTaskID, e.ReleaseStatus, e.LastTaskID = "task", model.ReleaseRunning, "task"
				e.CurrentVerLine, e.CurrentBuild = "main", "v1"
				return nil
			})
			require.NoError(t, err)
			err = repo.UpsertEnvExtension(ctx, &model.EnvExtension{SpaceID: "space", EnvID: "env", LastTaskID: "operation", CurrentVerLine: "stale"})
			require.NoError(t, err)
			e, err := repo.GetEnvExtension(ctx, "space", "env")
			require.NoError(t, err)
			require.Equal(t, "task", e.ReleaseTaskID)
			require.Equal(t, "operation", e.LastTaskID)
			require.Equal(t, "main", e.CurrentVerLine)
			require.Error(t, repo.UpsertEnvExtension(ctx, &model.EnvExtension{SpaceID: "other", EnvID: "env"}))
		})
	}
}
