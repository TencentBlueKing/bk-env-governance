package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/saas/auth"
	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/config"
	"github.com/Tencent/bk-env-governance/internal/saas/scene"
)

type stubChecker struct {
	allowed bool
}

func (s *stubChecker) Check(_ context.Context, _ authz.CheckRequest) (*authz.CheckResult, error) {
	return &authz.CheckResult{Allowed: s.allowed, Role: "space_admin"}, nil
}

func (s *stubChecker) Ensure(_ context.Context, req authz.CheckRequest) error {
	if !s.allowed {
		return &authz.DeniedError{Permission: req.Permission, Reason: "forbidden"}
	}
	return nil
}

func withUser(r *http.Request, username string) *http.Request {
	return r.WithContext(auth.WithUser(r.Context(), &auth.User{Username: username}))
}

func TestWorkbenchSpaceConfigAndPermissions(t *testing.T) {
	mod := NewWorkbenchModule(Deps{
		Authz: &stubChecker{allowed: true},
	})
	router := NewRouter(Deps{}, mod)

	// 1. 查询内置场景包
	req := httptest.NewRequest(http.MethodGet, "/saas-api/v1/scene-packs", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var packsResp struct {
		ScenePacks []scenePackView `json:"scenePacks"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &packsResp))
	require.Len(t, packsResp.ScenePacks, 2)

	// 2. 空间管理员选择游戏沙箱场景包即自动开启 Avatar 视图（无需单独传 avatarView）
	body := `{"packId":"scene-game-sandbox","destroyKeepZoneDefault":true}`
	req = withUser(httptest.NewRequest(http.MethodPut, "/saas-api/v1/spaces/space-qz/workbench/config", bytes.NewBufferString(body)), "alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var cfgResp spaceWorkbenchConfigResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &cfgResp))
	assert.Equal(t, scene.PackIDGameSandbox, cfgResp.PackID)
	assert.True(t, cfgResp.SupportsAvatarView)
	assert.True(t, cfgResp.AvatarView)
	assert.Equal(t, scene.ViewModeAvatar, cfgResp.DefaultView)
	assert.True(t, cfgResp.IsSpaceAdmin)

	// 2.1 切回标准场景包自动关闭 Avatar 视图
	stdBody := `{"packId":"scene-standard"}`
	req = withUser(httptest.NewRequest(http.MethodPut, "/saas-api/v1/spaces/space-qz/workbench/config", bytes.NewBufferString(stdBody)), "alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &cfgResp))
	assert.Equal(t, scene.PackIDStandard, cfgResp.PackID)
	assert.False(t, cfgResp.SupportsAvatarView)
	assert.False(t, cfgResp.AvatarView)
	assert.Equal(t, scene.ViewModeDefault, cfgResp.DefaultView)

	// 3. 非管理员写配置应返回 403
	deniedMod := NewWorkbenchModule(Deps{Authz: &stubChecker{allowed: false}})
	deniedRouter := NewRouter(Deps{}, deniedMod)
	req = withUser(httptest.NewRequest(http.MethodPut, "/saas-api/v1/spaces/space-qz/workbench/config", bytes.NewBufferString(body)), "bob")
	rec = httptest.NewRecorder()
	deniedRouter.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestWorkbenchReleaseActionsAndReservations(t *testing.T) {
	var calledPaths []string
	upstreamSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calledPaths = append(calledPaths, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodGet {
			switch r.URL.Path {
			case "/api/v1/spaces/s1/environments/e1":
				_, _ = w.Write([]byte(`{"data":{"environment":{"id":"17","environmentId":"e1","spaceId":"s1"}}}`))
			case "/api/v1/components/c-tc":
				_, _ = w.Write([]byte(`{"data":{"instance":{"spaceId":"s1","environmentId":"17"}}}`))
			default:
				_, _ = w.Write([]byte(`{"data":{"instance":{"spaceId":"s1","environmentId":"18"}}}`))
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{"taskId": "task-999"},
		})
	}))
	defer upstreamSrv.Close()

	mgr, err := client.NewManager(config.UpstreamConfig{
		Bkenv: config.BkenvUpstreamConfig{
			Mode:     config.UpstreamModeDirect,
			Endpoint: upstreamSrv.URL,
		},
	}, "v1.0.0")
	require.NoError(t, err)

	mod := NewWorkbenchModule(Deps{
		Clients: mgr,
		Authz:   &stubChecker{allowed: true},
	})
	router := NewRouter(Deps{}, mod)

	// 1. 单独提交旧版自由文本不足以确定构建，须先动态选版。
	relBody := `{"versionLine":"release-6.6","gameComponentId":"c-game","tcaplusComponentId":"c-tc","stopBeforeUpdate":true,"truncate":true}`
	req := withUser(httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s1/workbench/environments/e1/release", bytes.NewBufferString(relBody)), "alice")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, calledPaths)

	// 2. 清档与进程重启操作
	actBody := `{"actionType":"clear","componentId":"c-tc"}`
	req = withUser(httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s1/workbench/environments/e1/actions", bytes.NewBufferString(actBody)), "alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, calledPaths, "POST /api/v1/components/c-tc/actions/truncate")

	other := httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s1/workbench/environments/e1/actions",
		bytes.NewBufferString(`{"actionType":"clear","componentId":"c-other"}`))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, withUser(other, "alice"))
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.NotContains(t, calledPaths, "POST /api/v1/components/c-other/actions/truncate")

	restartBody := `{"actionType":"process","componentId":"c-game","actionName":"restart"}`
	req = withUser(httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s1/workbench/environments/e1/actions", bytes.NewBufferString(restartBody)), "alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	// 3. 扩展元数据列表
	req = httptest.NewRequest(http.MethodGet, "/saas-api/v1/spaces/s1/workbench/extensions", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "task-999")

	// 4. 保留区表创建、查询与释放
	resBody := `{"bizEnvKey":"轻舟测试服A","sourceEnvId":"e1","appId":2001,"setId":3001,"zoneId":2017,"schemaMeta":"release-6.6"}`
	req = withUser(httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s1/workbench/reservations", bytes.NewBufferString(resBody)), "alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusCreated, rec.Code)

	var created struct {
		ReservationID string `json:"reservation_id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &created))
	require.NotEmpty(t, created.ReservationID)

	req = httptest.NewRequest(http.MethodDelete, "/saas-api/v1/spaces/s1/workbench/reservations/"+created.ReservationID, nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestWorkbenchScriptActionWithPostProcessLinkage(t *testing.T) {
	var lastMethod, lastPath string
	var lastBody map[string]any
	upstreamSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			switch r.URL.Path {
			case "/api/v1/spaces/s1/environments/e1":
				_, _ = w.Write([]byte(`{"data":{"environment":{"id":"17","environmentId":"e1","spaceId":"s1"}}}`))
			case "/api/v1/components/c-game":
				_, _ = w.Write([]byte(`{"data":{"instance":{"spaceId":"s1","environmentId":"17"}}}`))
			default:
				_, _ = w.Write([]byte(`{"data":{"instance":{"spaceId":"s1","environmentId":"99"}}}`))
			}
			return
		}
		lastMethod = r.Method
		lastPath = r.URL.Path
		lastBody = nil
		_ = json.NewDecoder(r.Body).Decode(&lastBody)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"taskId": "task-script-1"}})
	}))
	defer upstreamSrv.Close()

	mgr, err := client.NewManager(config.UpstreamConfig{
		Bkenv: config.BkenvUpstreamConfig{
			Mode:     config.UpstreamModeDirect,
			Endpoint: upstreamSrv.URL,
		},
	}, "v1.0.0")
	require.NoError(t, err)

	mod := NewWorkbenchModule(Deps{Clients: mgr, Authz: &stubChecker{allowed: true}})
	router := NewRouter(Deps{}, mod)

	// 1. 不联动：保持走单组件 run_script 接口
	body := `{"actionType":"script","componentId":"c-game","params":{"configset":"ops","file":"check.sh","target_ips":["10.0.0.1"]}}`
	req := withUser(httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s1/workbench/environments/e1/actions", bytes.NewBufferString(body)), "alice")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, http.MethodPost, lastMethod)
	assert.Equal(t, "/api/v1/components/c-game/actions/run_script", lastPath)

	// 2. 联动 restart：翻译为 [run_script, stop, start] 有序步骤，进程步骤剥离脚本参数仅保留 target_ips
	restartBody := `{"actionType":"script","componentId":"c-game","postAction":"restart","params":{"configset":"ops","file":"hotfix.sh","timeout_seconds":300,"target_ips":["10.0.0.1"]}}`
	req = withUser(httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s1/workbench/environments/e1/actions", bytes.NewBufferString(restartBody)), "alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/api/v1/spaces/s1/environments/e1/deploy", lastPath)
	steps, ok := lastBody["orderedSteps"].([]any)
	require.True(t, ok)
	require.Len(t, steps, 3)
	step0 := steps[0].(map[string]any)
	step1 := steps[1].(map[string]any)
	step2 := steps[2].(map[string]any)
	assert.Equal(t, "run_script", step0["operation"])
	assert.Equal(t, "stop", step1["operation"])
	assert.Equal(t, "start", step2["operation"])
	assert.Equal(t, map[string]any{"target_ips": []any{"10.0.0.1"}}, step1["actionParams"])
	assert.Equal(t, map[string]any{"target_ips": []any{"10.0.0.1"}}, step2["actionParams"])

	// 3. 联动 reload：翻译为 [run_script, start]
	reloadBody := `{"actionType":"script","componentId":"c-game","postAction":"reload","params":{"configset":"ops","file":"reload.sh"}}`
	req = withUser(httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s1/workbench/environments/e1/actions", bytes.NewBufferString(reloadBody)), "alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	steps = lastBody["orderedSteps"].([]any)
	require.Len(t, steps, 2)
	assert.Equal(t, "run_script", steps[0].(map[string]any)["operation"])
	assert.Equal(t, "start", steps[1].(map[string]any)["operation"])
	assert.Nil(t, steps[1].(map[string]any)["actionParams"])

	// 4. 非法 postAction 返回 400
	badBody := `{"actionType":"script","componentId":"c-game","postAction":"destroy","params":{"configset":"ops","file":"a.sh"}}`
	req = withUser(httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s1/workbench/environments/e1/actions", bytes.NewBufferString(badBody)), "alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	// 5. 跨环境组件返回 400，不调用 deploy
	lastPath = ""
	crossEnvBody := `{"actionType":"script","componentId":"c-other","postAction":"reload","params":{"configset":"ops","file":"a.sh"}}`
	req = withUser(httptest.NewRequest(http.MethodPost, "/saas-api/v1/spaces/s1/workbench/environments/e1/actions", bytes.NewBufferString(crossEnvBody)), "alice")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Empty(t, lastPath)
}
