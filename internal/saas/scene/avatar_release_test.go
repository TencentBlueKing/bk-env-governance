package scene

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAvatarReleaseCarriers(t *testing.T) {
	binding := SpaceSceneConfig{BKRepo: &RepositoryBinding{BkBizID: 6}, ImagePullCredentialID: "space-default"}
	m := AvatarManifest{BkBizID: 6, Branch: "main", Version: "v2", Image: &ImageInfo{URL: "repo.example/game:v2"}, Package: &PackageInfo{CFSPath: "/ci/nfs/main/v2", Artifacts: []PackageArtifact{{Name: "game", BkRepoPath: "/packages/6/main/v2/game"}, {Name: "tools", BkRepoPath: "/packages/6/main/v2/tools"}}}}
	sel := ReleaseSelection{Branch: "main", Version: "v2"}
	game := ReleaseComponent{ID: "game", Type: "binary-app", Version: "4", Input: map[string]any{"package": map[string]any{"source": "bkrepo", "version": "v1", "target": "/data/game", "bkrepo": map[string]any{"file_source_code": "job"}}}}
	_, err := PlanRelease(binding, m, sel, []ReleaseComponent{game})
	require.ErrorContains(t, err, "多个业务包")
	sel.ArtifactName = "game"
	p, err := PlanRelease(binding, m, sel, []ReleaseComponent{game})
	require.NoError(t, err)
	require.Len(t, p.Drafts, 1)
	pkg := object(p.Drafts[0].Input, "package")
	require.Equal(t, "v2", pkg["version"])
	require.Equal(t, "job", object(pkg, "bkrepo")["file_source_code"])
	require.Equal(t, "/packages/6/main/v2/game", object(pkg, "bkrepo")["path"])
	game.Input["package"] = map[string]any{"source": "cfs", "target": "/data/run", "cfs": map[string]any{"ip": "10.0.0.8", "sub_folder": "/games/main"}}
	p, err = PlanRelease(binding, m, sel, []ReleaseComponent{game})
	require.NoError(t, err)
	require.Equal(t, "/data/run", object(p.Drafts[0].Input, "package")["target"])
	game.Input["package"] = map[string]any{"source": "image", "version": "v1"}
	game.Input["carrier"] = map[string]any{"name": "box"}
	sb := ReleaseComponent{ID: "s", Name: "box", Type: "sandbox", Version: "11", Input: map[string]any{"image": "old", "image_update_policy": "reset", "image_pull_credential_id": "component"}}
	_, err = PlanRelease(binding, m, sel, []ReleaseComponent{game, sb})
	require.ErrorContains(t, err, "确认")
	sel.ConfirmRootReset = true
	p, err = PlanRelease(binding, m, sel, []ReleaseComponent{game, sb})
	require.NoError(t, err)
	require.Len(t, p.Drafts, 2)
	require.Equal(t, "component", p.Drafts[0].Input["image_pull_credential_id"])
	// 组件未配置拉取凭证时回填空间默认镜像凭证。
	sbDefault := ReleaseComponent{ID: "s", Name: "box", Type: "sandbox", Version: "11", Input: map[string]any{"image": "old", "image_update_policy": "reset"}}
	pDefault, err := PlanRelease(binding, m, sel, []ReleaseComponent{game, sbDefault})
	require.NoError(t, err)
	require.Equal(t, "space-default", pDefault.Drafts[0].Input["image_pull_credential_id"])
	sb.Pending = true
	_, err = PlanRelease(binding, m, sel, []ReleaseComponent{game, sb})
	require.ErrorContains(t, err, "未发布草稿")
}

func TestPlanReleaseTcaplusLargeBizIDAndSchemaType(t *testing.T) {
	const largeBizID = 2005000194
	binding := SpaceSceneConfig{BKRepo: &RepositoryBinding{
		BkBizID: largeBizID, Project: "proj", Repo: "repo", CredentialID: "cred-1",
	}}
	m := AvatarManifest{
		BkBizID: largeBizID, Branch: "main", Version: "v2",
		Tcaplus: &TcaplusInfo{Artifact: "schema.tgz", BkRepoPath: "/tcaplus/2005000194/main/v2/schema.tgz"},
	}
	sel := ReleaseSelection{Branch: "main", Version: "v2"}

	// JSON 反序列化后整数为 float64，必须与 int 类型的 BkBizID 精确匹配，且缺失 create_tables 时拒绝发布。
	tcMissingCreate := ReleaseComponent{
		ID: "tc", Type: "tcaplus", Version: "3",
		Input: map[string]any{"bk_biz_id": float64(largeBizID)},
	}
	_, err := PlanRelease(binding, m, sel, []ReleaseComponent{tcMissingCreate})
	require.ErrorContains(t, err, "业务或建表配置不匹配")

	tc := ReleaseComponent{
		ID: "tc", Type: "tcaplus", Version: "3",
		Input: map[string]any{
			"bk_biz_id":     float64(largeBizID),
			"create_tables": true,
			"keep_data":     true,
			"schema_source": map[string]any{
				"type": "bkrepo", "branch": "main", "version": "v1", "artifact": "schema.tgz",
				"project": "proj", "repo": "repo", "credential_id": "cred-1",
			},
		},
	}
	plan, err := PlanRelease(binding, m, sel, []ReleaseComponent{tc})
	require.NoError(t, err)
	require.Len(t, plan.Drafts, 1)
	src := object(plan.Drafts[0].Input, "schema_source")
	require.Equal(t, "bkrepo", src["type"])
	require.Equal(t, "v2", src["version"])

	// 已生效配置与目标完全一致（含 type=bkrepo）时，不应产生多余草稿。
	tc.Input["schema_source"] = src
	samePlan, err := PlanRelease(binding, m, sel, []ReleaseComponent{tc})
	require.NoError(t, err)
	require.Empty(t, samePlan.Drafts)
}
