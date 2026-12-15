package credential

import (
	"context"
	"net/http"

	"github.com/Tencent/bk-env-governance/tests/e2e"
	"github.com/Tencent/bk-env-governance/tests/e2e/client"
	"github.com/Tencent/bk-env-governance/tests/e2e/fixtures"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

type viewerFixture struct {
	ctx          context.Context
	admin        *client.Client
	viewer       *client.Client
	spaceID      string
	credentialID string
}

// setupViewerSpace 创建空间与一条凭证，并把 e2e 只读用户加为空间 viewer。
// 网关按 Bearer token 识别身份，须使用只读身份的 token，仅改 X-User-Id 不生效。
func setupViewerSpace(t testctx.T) viewerFixture {
	admin := e2e.NewClient()
	ctx, spaceID := setupSpace(t, admin)

	member := fixtures.NewMemberPayload("viewer", "space", nil)
	member["userId"] = e2e.E2EViewerUserID
	_, err := admin.Member.Add(ctx, spaceID, member)
	require.NoError(t, err)

	createResp, err := admin.Credential.Create(ctx, spaceID, fixtures.NewCredentialPayload())
	require.NoError(t, err)
	credentialID := fmtCredID(createResp.JSON["credential"].(map[string]interface{})["id"])
	require.NotEmpty(t, credentialID)
	return viewerFixture{
		ctx:          ctx,
		admin:        admin,
		viewer:       e2e.NewViewerClient(),
		spaceID:      spaceID,
		credentialID: credentialID,
	}
}

func requireStatus(t testctx.T, resp *client.Response, err error, statusCode int) {
	require.Error(t, err)
	require.NotNil(t, resp)
	require.Equal(t, statusCode, resp.StatusCode, "body=%s", string(resp.Body))
}

// TestCredential_Viewer_CanList 只读成员可以查看空间凭证列表与详情。
func TestCredential_Viewer_CanList(t testctx.T) {
	f := setupViewerSpace(t)

	listResp, err := f.viewer.Credential.List(f.ctx, f.spaceID, nil)
	require.NoError(t, err)
	require.Len(t, listResp.JSON["credentials"].([]interface{}), 1)

	_, err = f.viewer.Credential.Get(f.ctx, f.spaceID, f.credentialID)
	require.NoError(t, err)
}

// TestCredential_Viewer_CannotCreate 只读成员创建凭证时返回权限错误。
func TestCredential_Viewer_CannotCreate(t testctx.T) {
	f := setupViewerSpace(t)

	resp, err := f.viewer.Credential.Create(f.ctx, f.spaceID, fixtures.NewCredentialPayload())
	requireStatus(t, resp, err, http.StatusForbidden)
}

// TestCredential_Viewer_CannotDelete 只读成员删除凭证时返回权限错误，凭证仍然存在。
func TestCredential_Viewer_CannotDelete(t testctx.T) {
	f := setupViewerSpace(t)

	resp, err := f.viewer.Credential.Delete(f.ctx, f.spaceID, f.credentialID, true)
	requireStatus(t, resp, err, http.StatusForbidden)

	_, err = f.admin.Credential.Get(f.ctx, f.spaceID, f.credentialID)
	require.NoError(t, err)
}

// TestCredential_DataRoute_NotExposed 明文读取接口不对网关暴露，空间管理员也无法读回密钥。
func TestCredential_DataRoute_NotExposed(t testctx.T) {
	f := setupViewerSpace(t)

	resp, err := f.admin.Credential.GetData(f.ctx, f.spaceID, f.credentialID, map[string]interface{}{
		"purpose": "e2e-route-check",
	})
	requireStatus(t, resp, err, http.StatusNotFound)
}
