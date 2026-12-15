package scene

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseAndValidateAvatarManifest(t *testing.T) {
	valid := []byte(`{
		"bk_biz_id": 5,
		"branch": "main",
		"version": "v1",
		"tcaplus": {"artifact": "s.tgz", "bkrepo_path": "/tcaplus/5/main/v1/s.tgz"},
		"package": {"cfs_path": "/ci/mount/main/v1", "artifacts": [{"name": "srv.tgz", "bkrepo_path": "/packages/5/main/v1/srv.tgz"}]},
		"image": {"url": "mirrors.tencent.com/game/srv:v1"}
	}`)
	m, err := ParseAndValidateAvatarManifest(valid, 5, "main", "v1")
	require.NoError(t, err)
	require.Equal(t, "s.tgz", m.Tcaplus.Artifact)
	require.Equal(t, "srv.tgz", m.Package.Artifacts[0].Name)

	_, err = ParseAndValidateAvatarManifest(valid, 5, "main", "v2")
	require.ErrorIs(t, err, ErrInvalidAvatarManifest)

	badTcaplus := []byte(`{"bk_biz_id":5,"branch":"main","version":"v1","tcaplus":{"artifact":"s.tgz","bkrepo_path":"/tcaplus/5/other/v1/s.tgz"}}`)
	_, err = ParseAndValidateAvatarManifest(badTcaplus, 5, "main", "v1")
	require.ErrorIs(t, err, ErrInvalidAvatarManifest)

	badPkg := []byte(`{"bk_biz_id":5,"branch":"main","version":"v1","package":{"artifacts":[{"name":"srv.tgz","bkrepo_path":"/packages/5/other/v1/srv.tgz"}]}}`)
	_, err = ParseAndValidateAvatarManifest(badPkg, 5, "main", "v1")
	require.ErrorIs(t, err, ErrInvalidAvatarManifest)

	badCFS := []byte(`{"bk_biz_id":5,"branch":"main","version":"v1","package":{"cfs_path":"/ci/mount/other/v1"}}`)
	_, err = ParseAndValidateAvatarManifest(badCFS, 5, "main", "v1")
	require.ErrorIs(t, err, ErrInvalidAvatarManifest)

	_, err = ParseAndValidateAvatarManifest(valid, 5, "..", "v1")
	require.ErrorIs(t, err, ErrInvalidAvatarManifest)
}
