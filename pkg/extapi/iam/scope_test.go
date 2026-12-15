package iam

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRenderBCSAdminScopes(t *testing.T) {
	t.Parallel()

	scopes, err := RenderBCSAdminScopes(BCSAdminScopeVars{
		BCSSystemID: "bk_bcs_app",
		ProjectID:   "proj-id",
		ProjectName: "proj-name",
	})
	require.NoError(t, err)
	require.NotEmpty(t, scopes)

	actions := make(map[string]struct{})
	for _, scope := range scopes {
		require.Equal(t, "bk_bcs_app", scope.System)
		for _, a := range scope.Actions {
			actions[a.ID] = struct{}{}
		}
		for _, res := range scope.Resources {
			if res.Type != "cluster" && res.Type != "namespace" {
				continue
			}
			for _, path := range res.Paths {
				require.Len(t, path, 1)
				require.Equal(t, "project", path[0].Type)
				require.Equal(t, "proj-id", path[0].ID)
				require.Equal(t, "proj-name", path[0].Name)
			}
		}
	}

	for _, id := range []string{
		"project_view", "project_edit",
		"cluster_create", "cluster_view", "cluster_manage", "cluster_delete",
		"cluster_scoped_create", "cluster_scoped_view", "cluster_scoped_update", "cluster_scoped_delete",
		"namespace_create", "namespace_list", "namespace_view", "namespace_update", "namespace_delete",
		"namespace_scoped_create", "namespace_scoped_view", "namespace_scoped_update", "namespace_scoped_delete",
	} {
		_, ok := actions[id]
		require.True(t, ok, "missing action %s", id)
	}
}

func TestRenderBCSAdminScopes_MissingProjectID(t *testing.T) {
	t.Parallel()
	_, err := RenderBCSAdminScopes(BCSAdminScopeVars{
		BCSSystemID: "bk_bcs_app",
		ProjectName: "proj-name",
	})
	require.Error(t, err)
}
