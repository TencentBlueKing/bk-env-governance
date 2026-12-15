package saas

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/require"
	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"
)

const (
	avatarSpace = "/api/v1/spaces/space-release"
	avatarEnv   = avatarSpace + "/environments/test-env"
	avatarPkg   = "/packages/639/main/v2/game.tgz"
	avatarImage = "registry.example.test/kingswar:main-v2"
	avatarToken = "Bearer avatar-test-user"
)

type avatarPlatform struct {
	imageMode     bool
	mu            sync.Mutex
	writes        []string
	drafts        map[string]map[string]any
	steps         []map[string]any
	taskStatus    string
	manifestReads int
}

func (p *avatarPlatform) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if r.Header.Get("Authorization") != avatarToken {
		http.Error(w, "缺少用户身份", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	var data any
	switch {
	case r.URL.Path == "/api/v1/auth/userinfo":
		data = map[string]string{"username": "avatar-user"}
	case r.URL.Path == avatarSpace+"/permissions/check":
		data = map[string]any{"allowed": true, "role": "space_admin"}
	case strings.HasPrefix(r.URL.Path, avatarSpace+"/bkrepo/"):
		q := r.URL.Query()
		if q.Get("credentialId") != "31" || q.Get("project") != "demo" || q.Get("repo") != "dev" {
			http.Error(w, "仓库坐标不匹配", 400)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, avatarSpace+"/bkrepo/") {
		case "nodes":
			switch q.Get("path") {
			case "/packages/639":
				data = avatarNodes("main")
			case "/packages/639/main":
				data = avatarNodes("v2")
			default:
				http.Error(w, "目录不匹配", 400)
				return
			}
		case "file":
			if q.Get("path") != "/packages/639/main/v2/manifest.json" {
				http.Error(w, "文件路径不匹配", 400)
				return
			}
			p.manifestReads++
			manifest := map[string]any{
				"bk_biz_id": 639, "branch": "main", "version": "v2", "remark": "发布测试包", "git_commit": "6051203",
				"tcaplus": map[string]string{"artifact": "schema.tgz", "bkrepo_path": "/tcaplus/639/main/v2/schema.tgz"},
			}
			if p.imageMode {
				manifest["image"] = map[string]string{"url": avatarImage}
			} else {
				manifest["package"] = map[string]any{
					"artifacts": []map[string]string{{"name": "game.tgz", "bkrepo_path": avatarPkg}},
				}
			}
			raw, _ := json.Marshal(manifest)
			data = map[string]any{"path": q.Get("path"), "content": string(raw)}
		}
	case r.Method == http.MethodGet && r.URL.Path == avatarEnv+"/components":
		instances := p.components()
		data = map[string]any{"total": len(instances), "instances": instances}
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/v1/components/"):
		id := strings.TrimPrefix(r.URL.Path, "/api/v1/components/")
		var draft map[string]any
		if err := json.NewDecoder(r.Body).Decode(&draft); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		p.writes = append(p.writes, id)
		p.drafts[id] = draft
		nextVersion := map[string]string{"tc": "4", "app": "7", "sbx": "10"}[id]
		data = map[string]any{"instance": map[string]any{
			"componentId": id, "specVersion": nextVersion, "hasPendingChanges": true,
		}}
	case r.Method == http.MethodPost && r.URL.Path == avatarEnv+"/deploy":
		var req struct {
			Steps []map[string]any `json:"orderedSteps"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		p.writes = append(p.writes, "deploy")
		p.steps = req.Steps
		data = map[string]string{"taskId": "task-release"}
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/tasks/task-release":
		data = map[string]any{"task": map[string]string{"taskId": "task-release", "status": p.taskStatus}}
	default:
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func avatarNodes(name string) map[string]any {
	return map[string]any{
		"nodes": []map[string]any{{"name": name, "folder": true}}, "total": 1, "pageNumber": 1, "pageSize": 20,
	}
}

func (p *avatarPlatform) components() []map[string]any {
	appInput := map[string]any{"package": map[string]any{
		"version": "v1", "source": "bkrepo", "target": "/data/game.tgz",
		"bkrepo": map[string]string{"file_source_code": "game-job", "path": "/old-game.tgz"},
	}}
	result := []map[string]any{
		{"componentId": "tc", "name": "zone", "spaceId": "space-release", "componentType": "tcaplus", "specVersion": "3",
			"inputConfig": map[string]any{"bk_biz_id": 639, "create_tables": true}},
		{"componentId": "app", "name": "game", "spaceId": "space-release", "componentType": "binary_app", "specVersion": "6",
			"inputConfig": appInput},
	}
	if p.imageMode {
		appInput["package"] = map[string]string{"version": "v1", "source": "image"}
		appInput["carrier"] = map[string]string{"type": "sandbox", "name": "game-sandbox"}
		result = append(result, map[string]any{
			"componentId": "sbx", "name": "game-sandbox", "spaceId": "space-release",
			"componentType": "sandbox", "specVersion": "9",
			"inputConfig": map[string]string{"image_update_policy": "reset", "image": "registry.example.test/kingswar:main-v1"},
		})
	}
	return result
}

func avatarRequest(t testctx.T, method, url, payload string) map[string]any {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), method, url, strings.NewReader(payload))
	require.NoError(t, err)
	req.Header.Set("Authorization", avatarToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, "%s %s: %s", method, url, string(b))
	var data map[string]any
	require.NoError(t, json.Unmarshal(b, &data))
	return data
}

// TestAvatarRelease 通过 SaaS 读写入口验证选版、CAS 草稿、任务受理与终态对账。
func TestAvatarRelease(t testctx.T, imageMode bool) {
	platform := &avatarPlatform{drafts: map[string]map[string]any{}, taskStatus: "running", imageMode: imageMode}
	upstream := httptest.NewServer(platform)
	t.Cleanup(upstream.Close)
	cfg := newSaaSConfig(t)
	cfg.Upstream.Bkenv.Endpoint = upstream.URL
	base := startSaaSServer(t, cfg) + "/saas-api/v1/spaces/space-release/workbench"
	avatarRequest(t, http.MethodPut, base+"/config", `{
		"packId":"scene-game-sandbox","avatarView":true,"imagePullCredentialId":"42",
		"bkrepo":{"bkBizId":639,"credentialId":"31","project":"demo","repo":"dev"}
	}`)
	branches := avatarRequest(t, http.MethodGet, base+"/artifacts/branches", "")
	require.Equal(t, "main", branches["nodes"].([]any)[0].(map[string]any)["name"])
	versions := avatarRequest(t, http.MethodGet, base+"/artifacts/versions?branch=main", "")
	require.Equal(t, "v2", versions["nodes"].([]any)[0].(map[string]any)["name"])
	manifest := avatarRequest(t, http.MethodGet, base+"/artifacts/manifest?branch=main&version=v2", "")
	require.Equal(t, "6051203", manifest["git_commit"])
	res := avatarRequest(t, http.MethodPost, base+"/environments/test-env/release", `{
		"branch":"main","version":"v2","stopBeforeUpdate":true,"truncate":true,"confirmRootReset":true
	}`)
	require.Equal(t, "task-release", res["taskId"])
	verifyAvatarDrafts(t, platform)
	readExt := func() map[string]any {
		result := avatarRequest(t, http.MethodGet, base+"/extensions", "")
		return result["extensions"].([]any)[0].(map[string]any)
	}
	ext := readExt()
	require.Empty(t, ext["currentVerLine"])
	require.True(t, ext["currentBuild"] == "" || ext["currentBuild"] == nil)
	require.Equal(t, "running", ext["releaseStatus"])
	require.Equal(t, "main", ext["targetBranch"])
	require.Equal(t, "v2", ext["targetVersion"])
	require.Equal(t, "task-release", ext["releaseTaskId"])
	platform.mu.Lock()
	platform.taskStatus = "success"
	platform.mu.Unlock()
	ext = readExt()
	require.Equal(t, "succeeded", ext["releaseStatus"])
	require.Equal(t, "main", ext["currentVerLine"])
	require.Equal(t, "v2", ext["currentBuild"])
}

func verifyAvatarDrafts(t testctx.T, p *avatarPlatform) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	require.Equal(t, 2, p.manifestReads)
	writes := []string{"tc", "app", "deploy"}
	if p.imageMode {
		writes = []string{"tc", "sbx", "app", "deploy"}
	}
	require.Equal(t, writes, p.writes)
	require.Equal(t, "3", fmt.Sprint(p.drafts["tc"]["specVersion"]))
	require.Equal(t, "6", fmt.Sprint(p.drafts["app"]["specVersion"]))
	schema := p.drafts["tc"]["inputConfig"].(map[string]any)["schema_source"].(map[string]any)
	require.Equal(t, "v2", schema["version"])
	require.Equal(t, "31", schema["credential_id"])
	pkg := p.drafts["app"]["inputConfig"].(map[string]any)["package"].(map[string]any)
	require.Equal(t, "v2", pkg["version"])
	if p.imageMode {
		require.Equal(t, "image", pkg["source"])
		sbx := p.drafts["sbx"]["inputConfig"].(map[string]any)
		require.Equal(t, avatarImage, sbx["image"])
		require.Equal(t, "42", sbx["image_pull_credential_id"])
		require.Equal(t, "9", fmt.Sprint(p.drafts["sbx"]["specVersion"]))
		require.Len(t, p.steps, 5)
		require.Equal(t, "sbx", p.steps[3]["componentId"])
		require.Equal(t, "10", fmt.Sprint(p.steps[3]["deploy"].(map[string]any)["expectedSpecVersion"]))
	} else {
		require.Equal(t, avatarPkg, pkg["bkrepo"].(map[string]any)["path"])
		require.Len(t, p.steps, 4)
	}
	require.Equal(t, "stop", p.steps[0]["operation"])
	require.Equal(t, "tc", p.steps[1]["componentId"])
	require.Equal(t, "4", fmt.Sprint(p.steps[1]["deploy"].(map[string]any)["expectedSpecVersion"]))
	require.Equal(t, "truncate", p.steps[2]["operation"])
	game := p.steps[len(p.steps)-1]
	require.Equal(t, "app", game["componentId"])
	require.Equal(t, "7", fmt.Sprint(game["deploy"].(map[string]any)["expectedSpecVersion"]))
}
