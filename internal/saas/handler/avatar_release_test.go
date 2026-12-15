package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/model"
	"github.com/stretchr/testify/require"
)

func TestReleasePartialDraftConflict(t *testing.T) {
	var writes []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/spaces/s/bkrepo/file":
			require.Equal(t, "bound", r.URL.Query().Get("credentialId"))
			require.Equal(t, "/packages/6/main/v2/manifest.json", r.URL.Query().Get("path"))
			manifestRaw := `{"bk_biz_id":6,"branch":"main","version":"v2","image":{"url":"r/game:v2"},"tcaplus":{"artifact":"s.tgz","bkrepo_path":"/tcaplus/6/main/v2/s.tgz"}}`
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"path":    "/packages/6/main/v2/manifest.json",
				"content": manifestRaw,
			}})
		case "/api/v1/spaces/s/environments/e/components":
			_, _ = w.Write([]byte(`{"instances":[{"spaceId":"s","componentId":"tc","componentType":"tcaplus","specVersion":"9","inputConfig":{"bk_biz_id":6,"create_tables":true,"hooks":[]},"hooks":[{"name":"test"}]},{"spaceId":"s","componentId":"sb","componentType":"sandbox","specVersion":"42","inputConfig":{"image_update_policy":"reset","image":"r/game:v1"}}],"total":2}`))
		case "/api/v1/components/tc":
			writes = append(writes, "tc")
			var body map[string]any
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.EqualValues(t, 9, body["specVersion"])
			require.Len(t, body["hooks"], 1)
			require.NotContains(t, body["inputConfig"], "hooks")
			_, _ = w.Write([]byte(`{"instance":{"componentId":"tc","specVersion":"10","hasPendingChanges":true}}`))
		case "/api/v1/components/sb":
			writes = append(writes, "sb")
			http.Error(w, `{"message":"草稿冲突"}`, http.StatusConflict)
		default:
			t.Errorf("意外平台调用 %s", r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	defer srv.Close()
	mgr, err := client.NewManager(config.UpstreamConfig{Bkenv: config.BkenvUpstreamConfig{Mode: config.UpstreamModeDirect, Endpoint: srv.URL}}, "test")
	require.NoError(t, err)
	m := NewWorkbenchModule(Deps{Clients: mgr})
	require.NoError(t, m.repo.UpsertSpaceBinding(t.Context(), &model.SpaceSceneBinding{SpaceID: "s", PackID: "scene-game-sandbox", ConfigJSON: `{"avatarView":true,"bkrepo":{"credentialId":"bound","bkBizId":6,"project":"p","repo":"r"}}`}))
	router := NewRouter(Deps{}, m)
	rec := httptest.NewRecorder()
	req := withUser(httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s/workbench/environments/e/release", bytes.NewBufferString(`{"branch":"main","version":"v2","confirmRootReset":true}`)), "alice")
	router.ServeHTTP(rec, req)
	require.Equal(t, 409, rec.Code, rec.Body.String())
	require.Equal(t, []string{"tc", "sb"}, writes)
	require.Contains(t, rec.Body.String(), `"savedComponents":["tc"]`)
	require.Contains(t, rec.Body.String(), "刷新")
	require.Contains(t, rec.Body.String(), "草稿冲突")
	require.NotContains(t, rec.Body.String(), "upstream bkenv error")
}
