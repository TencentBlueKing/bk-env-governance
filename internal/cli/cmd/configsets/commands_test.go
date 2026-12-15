package configsets

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/apiclient"
	"github.com/Tencent/bk-env-governance/internal/cli/cmd/testutil"
	"github.com/Tencent/bk-env-governance/internal/cli/config"
)

func TestParseManifest(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "scripts"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "scripts", "start.sh"), []byte("echo start"), 0o600))
	content := `kind: ConfigSet
metadata:
  name: kingswar-game
  displayName: 游戏服
memo: init
files:
  - name: start.sh
    file: scripts/start.sh
  - name: avatar.env
    content: |
      ip={{ .sbx.ips }}
`
	assert.Equal(t, KindConfigSet, ManifestKind(content))
	assert.Equal(t, "Environment", ManifestKind("kind: Environment\n"))
	assert.Empty(t, ManifestKind("::bad"))
	m, files, err := ParseManifest(content, dir)
	require.NoError(t, err)
	assert.Equal(t, "kingswar-game", m.Metadata.Name)
	require.Len(t, files, 2)
	assert.Equal(t, "echo start", files[0].Content)
	assert.Equal(t, "ip={{ .sbx.ips }}\n", files[1].Content)

	bad := []string{
		"kind: ConfigSet\nmetadata: {}\nfiles: [{name: a, content: b}]\n",
		"kind: ConfigSet\nmetadata: {name: a}\n",
		"kind: ConfigSet\nmetadata: {name: a}\nfiles: [{content: b}]\n",
		"kind: ConfigSet\nmetadata: {name: a}\nfiles: [{name: a}]\n",
		"kind: ConfigSet\nmetadata: {name: a}\nfiles: [{name: a, content: b, file: c}]\n",
		"kind: ConfigSet\nmetadata: {name: a}\nfiles: [{name: a, file: missing.sh}]\n",
		"kind: ConfigSet\nmetadata: {name: a}\nunknown: 1\nfiles: [{name: a, content: b}]\n",
		"kind: Environment\nmetadata: {name: a}\nfiles: [{name: a, content: b}]\n",
	}
	for i, c := range bad {
		_, _, err := ParseManifest(c, dir)
		assert.Error(t, err, "case %d", i)
	}
}

type recorded struct {
	method string
	path   string
	body   map[string]any
}

func newServer(t *testing.T, handler func(r *http.Request) (int, string)) (*httptest.Server, *[]recorded) {
	t.Helper()
	var calls []recorded
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := recorded{method: r.Method, path: r.URL.Path}
		if data, _ := io.ReadAll(r.Body); len(data) > 0 {
			_ = json.Unmarshal(data, &rec.body)
		}
		calls = append(calls, rec)
		code, body := handler(r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

const notFound = `{"error":{"code":"NOT_FOUND","message":"配置集 game 不存在"}}`

func TestApply_CreateThenUpdate(t *testing.T) {
	m := &Manifest{Kind: KindConfigSet, Metadata: ManifestMetadata{Name: "game"}, Memo: "m"}
	files := []ResolvedFile{{Name: "a.sh", Content: "echo"}}

	srv, calls := newServer(t, func(r *http.Request) (int, string) {
		if r.Method == http.MethodGet {
			return http.StatusNotFound, notFound
		}
		return http.StatusOK, `{"data":{"configSet":{"name":"game","latestVersion":1}}}`
	})
	res, err := Apply(context.Background(), apiclient.New(srv.URL, ""), "sp", m, files)
	require.NoError(t, err)
	assert.True(t, res.Created)
	require.Len(t, *calls, 2)
	assert.Equal(t, http.MethodPost, (*calls)[1].method)
	assert.Equal(t, "/api/v1/spaces/sp/configsets", (*calls)[1].path)
	var out bytes.Buffer
	require.NoError(t, RenderApplyResult(&out, res))
	assert.Equal(t, "configset \"game\" created.\n", out.String())

	srv2, calls2 := newServer(t, func(r *http.Request) (int, string) {
		if r.Method == http.MethodGet {
			return http.StatusOK, `{"data":{"configSet":{"name":"game","latestVersion":4}}}`
		}
		return http.StatusOK, `{"data":{"configSet":{"latestVersion":5},"versionCreated":true,` +
			`"changes":[{"op":"modified","name":"a.sh"}]}}`
	})
	res, err = Apply(context.Background(), apiclient.New(srv2.URL, ""), "sp", m, files)
	require.NoError(t, err)
	assert.Equal(t, 5, res.Version)
	assert.Equal(t, http.MethodPut, (*calls2)[1].method)
	assert.EqualValues(t, 4, (*calls2)[1].body["expectedVersion"], "以当前最新版本号作为期望版本号")
	out.Reset()
	require.NoError(t, RenderApplyResult(&out, res))
	assert.Contains(t, out.String(), `configset "game" updated.`)
	assert.NotContains(t, out.String(), "v5", "版本号不对用户展示")
	assert.Contains(t, out.String(), "modified")

	out.Reset()
	require.NoError(t, RenderApplyResult(&out, &ApplyResult{Name: "game", Version: 5}))
	assert.Contains(t, out.String(), "unchanged")

	srv3, _ := newServer(t, func(*http.Request) (int, string) {
		return http.StatusInternalServerError, `{"error":{"code":"INTERNAL","message":"boom"}}`
	})
	_, err = Apply(context.Background(), apiclient.New(srv3.URL, ""), "sp", m, files)
	assert.Error(t, err)
}

func TestCommands(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	srv, calls := newServer(t, func(r *http.Request) (int, string) {
		switch {
		case r.Method == http.MethodDelete:
			return http.StatusOK, `{}`
		case r.URL.Path == "/api/v1/spaces/sp/configsets":
			return http.StatusOK, `{"data":{"configSets":[{"name":"game","latestVersion":2,"fileCount":3,` +
				`"referenceCount":1}],"total":1,"page":1,"pageSize":20}}`
		case r.URL.Path == "/api/v1/spaces/sp/configsets/game/references":
			return http.StatusOK, `{"data":{"references":[{"environmentName":"dev","componentName":"app"},` +
				`{"componentName":"shared"}]}}`
		default:
			return http.StatusOK, `{"data":{"configSet":{"name":"game","latestVersion":2,` +
				`"files":[{"name":"a.sh","content":"echo"}]}}}`
		}
	})
	require.NoError(t, config.Save(&config.Config{Server: srv.URL, DefaultSpace: "sp"}))

	cmd := newGetCmd()
	testutil.AddGlobalFlags(cmd)
	stdout, _, err := testutil.ExecuteCommand(t, cmd, nil, "")
	require.NoError(t, err)
	assert.Contains(t, stdout, "game")
	assert.Contains(t, stdout, "REFS")
	assert.NotContains(t, stdout, "VERSION", "版本号仅作内部标识，列表不展示")
	assert.Nil(t, cmd.Flags().Lookup("version"))

	cmd = newGetCmd()
	testutil.AddGlobalFlags(cmd)
	stdout, _, err = testutil.ExecuteCommand(t, cmd, []string{"game", "-o", "json"}, "")
	require.NoError(t, err)
	assert.Contains(t, stdout, `"content": "echo"`)
	assert.Equal(t, "/api/v1/spaces/sp/configsets/game", (*calls)[len(*calls)-1].path)

	cmd = newDescribeCmd()
	testutil.AddGlobalFlags(cmd)
	stdout, _, err = testutil.ExecuteCommand(t, cmd, []string{"game"}, "")
	require.NoError(t, err)
	assert.Contains(t, stdout, "dev/app")
	assert.Contains(t, stdout, "shared")
	assert.NotContains(t, stdout, "effective")
	assert.Contains(t, stdout, "a.sh")
	assert.NotContains(t, stdout, "Version", "describe 不展示版本号")

	cmd = newDeleteCmd()
	testutil.AddGlobalFlags(cmd)
	stdout, _, err = testutil.ExecuteCommand(t, cmd, []string{"game", "-y"}, "")
	require.NoError(t, err)
	assert.Contains(t, stdout, `configset "game" deleted.`)
	assert.Equal(t, http.MethodDelete, (*calls)[len(*calls)-1].method)
}
