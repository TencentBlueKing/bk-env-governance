package setup

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
)

func TestMockLoginServer_GetUserInfoUsesCookieUID(t *testing.T) {
	t.Parallel()

	srv := NewMockLoginServer()
	t.Cleanup(srv.Close)

	client, err := bklogin.NewClient(bklogin.LoginConfig{InnerHost: srv.URL})
	require.NoError(t, err)

	user, err := client.GetUserInfo(context.Background(), "e2e-user", "e2e-ticket")
	require.NoError(t, err)
	require.Equal(t, "e2e-user", user.BkUID)
	require.Equal(t, "e2e-user", user.Username)
}
