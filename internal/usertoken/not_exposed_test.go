package usertoken

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestUserTokenServiceNotExposed 内部 UserTokenService 不得声明 HTTP 路由、不得生成 gateway 代码、不得被 gateway 注册。
func TestUserTokenServiceNotExposed(t *testing.T) {
	root := filepath.Join("..", "..")
	proto, err := os.ReadFile(filepath.Join(root, "api/proto/usertoken/usertoken.proto"))
	require.NoError(t, err)
	assert.NotContains(t, string(proto), "google/api/annotations.proto")
	assert.NotContains(t, string(proto), "option (google.api.http)")

	_, err = os.Stat(filepath.Join(root, "api/proto/usertoken/usertoken.pb.gw.go"))
	assert.True(t, os.IsNotExist(err), "不应生成 grpc-gateway 代码")

	require.NoError(t, filepath.WalkDir(filepath.Join(root, "cmd/gateway"), func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.NotContains(t, string(content), "usertoken", path)
		return nil
	}))
	for _, dir := range []string{"internal/apiclient/usertoken", "frontend/src/api/usertoken"} {
		_, err := os.Stat(filepath.Join(root, dir))
		assert.True(t, os.IsNotExist(err), dir)
	}
}
