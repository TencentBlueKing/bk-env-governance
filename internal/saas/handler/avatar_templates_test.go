package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/saas/auth"
	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/model"
	"github.com/Tencent/bk-env-governance/internal/saas/scene"
)

const (
	avatarTemplatesURL  = "/saas-api/v1/spaces/space-game/workbench/templates"
	platformTemplates   = "/api/v1/spaces/space-game/environment-templates"
	avatarBlueprintJSON = `{"name":"game-template","displayName":"游戏沙箱","version":"v2","enabled":false}`
	avatarFormJSON      = `{
		"name":"game-template","displayName":"游戏沙箱","version":"v2","description":"初始描述","enabled":false,
		"sandbox":{"replicas":2,"cpu":4,"memory":8,"rootDiskSize":30,"image":"example.com/game:v1"},
		"binaryApp":{"packageSource":"image","scripts":{"start":"./start.sh","stop":"./stop.sh"},
			"configFiles":[{"targetPath":"/data/game/game.env","content":"PORT=2000\n"}]}
	}`
)

func TestAvatarTemplatePlatformPermissionsAndErrors(t *testing.T) {
	// 以现有权限检查器和登录上下文调用假平台；拒绝及预读错误不能触发模板写入。
	tests := []struct {
		name        string
		method      string
		path        string
		permission  string
		denied      bool
		platform    string
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{"GET 使用 env:read", http.MethodGet, "/tmpl-one", "env:read", false,
			`{"error":{"code":"TEMPLATE_NOT_FOUND","message":"模板不存在"}}`, 404, "TEMPLATE_NOT_FOUND", "模板不存在"},
		{"POST 使用 env:update", http.MethodPost, "", "env:update", true,
			"", 403, "PERMISSION_DENIED", ""},
		{"PUT 使用 env:update", http.MethodPut, "/tmpl-one", "env:update", true,
			"", 403, "PERMISSION_DENIED", ""},
		{"PUT 保留平台预读错误", http.MethodPut, "/tmpl-one", "env:update", false,
			`{"error":{"code":"TEMPLATE_NOT_FOUND","message":"模板不存在"}}`, 404, "TEMPLATE_NOT_FOUND", "模板不存在"},
		{"PUT 拒绝跨空间模板", http.MethodPut, "/tmpl-one", "env:update", false,
			`{"data":{"template":{"spaceId":"space-other","templateId":"tmpl-one"}}}`, 404, "NOT_FOUND", ""},
		{"GET 拒绝跨空间模板", http.MethodGet, "/tmpl-one", "env:read", false,
			`{"data":{"template":{"spaceId":"space-other","templateId":"tmpl-one"}}}`, 404, "NOT_FOUND", ""},
		{"PUT 拒绝平台返回非目标模板", http.MethodPut, "/tmpl-one", "env:update", false,
			`{"data":{"template":{"spaceId":"space-game","templateId":"tmpl-other"}}}`, 404, "NOT_FOUND", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var platformCalls atomic.Int32
			mod := newAvatarTemplateTestModule(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "Bearer incoming", r.Header.Get("Authorization"))
				assert.Equal(t, "bk_ticket=ticket", r.Header.Get("Cookie"))
				assert.Equal(t, "template-request", r.Header.Get(headerRequestID))
				switch r.URL.Path {
				case "/api/v1/spaces/space-game/permissions/check":
					assert.Equal(t, http.MethodPost, r.Method)
					var check authz.CheckRequest
					if assert.NoError(t, json.NewDecoder(r.Body).Decode(&check)) {
						assert.Equal(t, authz.CheckRequest{
							SpaceID: "space-game", UserID: "alice", Permission: tt.permission,
						}, check)
					}
					assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": authz.CheckResult{Allowed: !tt.denied}}))
				case platformTemplates + "/tmpl-one":
					platformCalls.Add(1)
					assert.Equal(t, http.MethodGet, r.Method, "预读失败后不应写入")
					if strings.HasPrefix(tt.platform, `{"error":`) {
						w.WriteHeader(http.StatusNotFound)
					}
					_, err := w.Write([]byte(tt.platform))
					assert.NoError(t, err)
				default:
					t.Errorf("意外平台调用：%s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusInternalServerError)
				}
			})

			rec := serveAvatarTemplate(t, mod, tt.method, avatarTemplatesURL+tt.path, avatarBlueprintJSON)
			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			var resp map[string]any
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
			assert.Equal(t, tt.wantCode, resp["code"])
			assert.Equal(t, "template-request", resp["request_id"])
			if tt.wantMessage != "" {
				assert.Equal(t, tt.wantMessage, resp["message"])
				assert.Equal(t, "bkenv", resp["service"])
			}
			wantCalls := 1
			if tt.denied {
				wantCalls = 0
			}
			assert.EqualValues(t, wantCalls, platformCalls.Load())
		})
	}
}

func TestAvatarTemplateRegisterReadUpdate(t *testing.T) {
	// 新建并反解模板，验证预读后仅修改显示名称，保留平台审计及未知实体字段。
	var mu sync.Mutex
	var entity map[string]any
	var calls []string
	mod := newAvatarTemplateTestModule(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/permissions/check") {
			_, err := w.Write([]byte(`{"data":{"allowed":true}}`))
			assert.NoError(t, err)
			return
		}
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch r.Method {
		case http.MethodPost:
			if r.URL.Path != platformTemplates || !assert.NoError(t, json.NewDecoder(r.Body).Decode(&entity)) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			assert.Equal(t, "game-template", entity["name"])
			assert.Equal(t, false, entity["enabled"])
			assert.Contains(t, entity["manifestYaml"], "image_pull_credential_id: space-image-credential")
			assert.Contains(t, entity["manifestYaml"], "path: /data/game/game.env")
			assert.NotContains(t, entity, "spaceId")
			assert.NotContains(t, entity, "components")
			assert.NotContains(t, entity, "variables")
			entity["id"], entity["templateId"], entity["spaceId"] = "tmpl-one", "tmpl-one", "space-game"
			entity["createdBy"] = "alice"
			entity["metadata"] = map[string]any{"author": "legacy-owner"}
			entity["futureField"] = map[string]any{"preserve": "verbatim"}
		case http.MethodPut:
			if !assert.Equal(t, platformTemplates+"/tmpl-one", r.URL.Path) {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			var body map[string]any
			if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&body)) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			assert.Equal(t, map[string]any{"displayName": "改名"}, body)
			for key, value := range body {
				entity[key] = value
			}
		case http.MethodGet:
			assert.Equal(t, platformTemplates+"/tmpl-one", r.URL.Path)
		default:
			t.Errorf("意外平台调用：%s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"template": entity}}))
	})
	require.NoError(t, mod.repo.UpsertSpaceBinding(t.Context(), &model.SpaceSceneBinding{
		SpaceID: "space-game", PackID: scene.PackIDGameSandbox, ConfigJSON: `{"imagePullCredentialId":"space-image-credential"}`,
	}))

	created := serveAvatarTemplate(t, mod, http.MethodPost, avatarTemplatesURL, avatarFormJSON)
	require.Equal(t, http.StatusCreated, created.Code, created.Body.String())
	detail := serveAvatarTemplate(t, mod, http.MethodGet, avatarTemplatesURL+"/tmpl-one", "")
	require.Equal(t, http.StatusOK, detail.Code, detail.Body.String())
	var view struct {
		Data avatarTemplateData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(detail.Body.Bytes(), &view))
	require.Equal(t, "game-template", view.Data.Blueprint.Name)
	require.Equal(t, 4, view.Data.Blueprint.Sandbox.CPU)
	require.Contains(t, string(view.Data.Template), `"futureField":{"preserve":"verbatim"}`)

	input, err := json.Marshal(view.Data.Blueprint)
	require.NoError(t, err)
	var edit map[string]any
	require.NoError(t, json.Unmarshal(input, &edit))
	edit["displayName"] = "改名"
	delete(edit, "enabled")
	delete(edit, "description")
	input, err = json.Marshal(edit)
	require.NoError(t, err)
	updated := serveAvatarTemplate(t, mod, http.MethodPut, avatarTemplatesURL+"/tmpl-one", string(input))
	require.Equal(t, http.StatusOK, updated.Code, updated.Body.String())
	require.NoError(t, json.Unmarshal(updated.Body.Bytes(), &view))
	assert.Equal(t, "改名", view.Data.Blueprint.DisplayName)
	assert.Equal(t, "初始描述", view.Data.Blueprint.Description)
	assert.False(t, view.Data.Blueprint.Enabled)
	assert.Contains(t, string(view.Data.Template), `"metadata":{"author":"legacy-owner"}`)
	assert.Contains(t, string(view.Data.Template), `"createdBy":"alice"`)
	mu.Lock()
	defer mu.Unlock()
	assert.Equal(t, []string{
		"POST " + platformTemplates, "GET " + platformTemplates + "/tmpl-one",
		"GET " + platformTemplates + "/tmpl-one", "PUT " + platformTemplates + "/tmpl-one",
	}, calls)
}

func TestAvatarTemplateIncompatibleReadReturnsRawEntity(t *testing.T) {
	// 无法反解的旧模板仍保留原始详情，并提示用户切换视图。
	mod := newAvatarTemplateTestModule(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/permissions/check") {
			_, err := w.Write([]byte(`{"data":{"allowed":true}}`))
			assert.NoError(t, err)
			return
		}
		_, err := w.Write([]byte(`{"data":{"template":{"spaceId":"space-game","templateId":"tmpl-one","name":"standard-template","manifestYaml":"version: [","usageCount":15}}}`))
		assert.NoError(t, err)
	})
	rec := serveAvatarTemplate(t, mod, http.MethodGet, avatarTemplatesURL+"/tmpl-one", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var view struct {
		Data avatarTemplateData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &view))
	assert.Equal(t, "standard-template", view.Data.Blueprint.Name)
	assert.NotEmpty(t, view.Data.Blueprint.UnmappedWarnings)
	assert.Contains(t, string(view.Data.Template), `"usageCount":15`)
}

func TestAvatarTemplateWriteKeepsPlatformConflict(t *testing.T) {
	// 由平台处理重名，SaaS 保留写接口返回的 HTTP 状态、业务码和消息。
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			path := avatarTemplatesURL
			upstreamPath := platformTemplates
			if method == http.MethodPut {
				path += "/tmpl-one"
				upstreamPath += "/tmpl-one"
			}
			var blueprint scene.AvatarTemplateBlueprint
			require.NoError(t, json.Unmarshal([]byte(avatarFormJSON), &blueprint))
			previous, err := scene.BuildStandardTemplateFromAvatar(blueprint, scene.SpaceSceneConfig{}, nil)
			require.NoError(t, err)
			mod := newAvatarTemplateTestModule(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/permissions/check") {
					_, err := w.Write([]byte(`{"data":{"allowed":true}}`))
					assert.NoError(t, err)
					return
				}
				assert.Equal(t, upstreamPath, r.URL.Path)
				if r.Method == http.MethodGet && method == http.MethodPut {
					assert.NoError(t, json.NewEncoder(w).Encode(map[string]any{"template": map[string]any{
						"spaceId": "space-game", "templateId": "tmpl-one", "name": previous.Name,
						"displayName": previous.DisplayName, "description": previous.Description, "enabled": previous.Enabled,
						"version": previous.Version, "manifestYaml": previous.ManifestYaml, "variables": previous.Variables,
					}}))
					return
				}
				assert.Equal(t, method, r.Method)
				w.WriteHeader(http.StatusConflict)
				_, err := w.Write([]byte(`{"error":{"code":"ALREADY_EXISTS","message":"空间内已存在同名模板"}}`))
				assert.NoError(t, err)
			})
			rec := serveAvatarTemplate(t, mod, method, path, avatarFormJSON)
			require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
			assert.JSONEq(t, `{"code":"ALREADY_EXISTS","message":"空间内已存在同名模板","service":"bkenv","request_id":"template-request"}`,
				rec.Body.String())
		})
	}
}

func TestAvatarTemplateWriteBodyExplicitlyClearsVariables(t *testing.T) {
	// 删除最后一个变量时必须发送空列表及替换标记，不能沿用平台旧变量。
	prev := scene.StandardAvatarTemplate{
		Enabled: true, Variables: []map[string]any{{"name": "config_file", "type": "string", "defaultValue": "value"}},
	}
	body := platformTemplateWriteBody(scene.StandardAvatarTemplate{}, &prev)
	actual, err := json.Marshal(body)
	require.NoError(t, err)
	assert.JSONEq(t, `{"enabled":false,"replaceVariables":true,"variables":[]}`, string(actual))
}

func TestAvatarTemplateInvalidRequestDoesNotReachPlatformTemplate(t *testing.T) {
	// 无效路径、缺必填字段和非蓝图 JSON 均在接触模板接口前拒绝。
	for _, tt := range []struct {
		name string
		path string
		body string
	}{
		{"格式错误", avatarTemplatesURL, `{`},
		{"缺少必填元信息", avatarTemplatesURL, `{"name":"game-template"}`},
		{"不接受外层包装", avatarTemplatesURL, `{"blueprint":` + avatarBlueprintJSON + `}`},
		{"不接受请求体空间 ID", avatarTemplatesURL, strings.TrimSuffix(avatarBlueprintJSON, "}") + `,"spaceId":"space-other"}`},
		{"不接受多个 JSON 值", avatarTemplatesURL, avatarBlueprintJSON + `{}`},
		{"拒绝编码斜杠", avatarTemplatesURL + "/tmpl%2Fother", avatarBlueprintJSON},
		{"拒绝路径折叠", avatarTemplatesURL + "/%2E%2E", avatarBlueprintJSON},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mod := newAvatarTemplateTestModule(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/permissions/check") {
					_, err := w.Write([]byte(`{"data":{"allowed":true}}`))
					assert.NoError(t, err)
					return
				}
				t.Errorf("无效请求不应进入模板接口：%s %s", r.Method, r.URL.Path)
				w.WriteHeader(http.StatusInternalServerError)
			})
			method := http.MethodPost
			if tt.path != avatarTemplatesURL {
				method = http.MethodPut
			}
			rec := serveAvatarTemplate(t, mod, method, tt.path, tt.body)
			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		})
	}
}

func newAvatarTemplateTestModule(t *testing.T, handler http.HandlerFunc) *WorkbenchModule {
	t.Helper()
	upstream := httptest.NewServer(handler)
	t.Cleanup(upstream.Close)
	clients, err := client.NewManager(config.UpstreamConfig{Bkenv: config.BkenvUpstreamConfig{
		Mode: config.UpstreamModeDirect, Endpoint: upstream.URL,
	}}, "test")
	require.NoError(t, err)
	checker, err := authz.NewBkenvChecker(clients.Bkenv())
	require.NoError(t, err)
	return NewWorkbenchModule(Deps{Clients: clients, Authz: checker})
}

func serveAvatarTemplate(t *testing.T, mod *WorkbenchModule, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer incoming")
	req.Header.Set("Cookie", "bk_ticket=ticket")
	req.Header.Set(headerRequestID, "template-request")
	req = req.WithContext(auth.WithRequestID(req.Context(), "template-request"))
	rec := httptest.NewRecorder()
	auth.CredentialMiddleware(NewRouter(Deps{}, mod)).ServeHTTP(rec, withUser(req, "alice"))
	return rec
}
