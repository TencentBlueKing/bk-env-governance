package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/scene"
)

func validBinding(b *scene.RepositoryBinding) bool {
	return b != nil && b.BkBizID > 0 && strings.TrimSpace(b.CredentialID) != "" &&
		strings.TrimSpace(b.Project) != "" && strings.TrimSpace(b.Repo) != ""
}

func (m *WorkbenchModule) artifactConfig(ctx context.Context, space string) (scene.SpaceSceneConfig, error) {
	var cfg scene.SpaceSceneConfig
	binding, err := m.repo.GetSpaceBinding(ctx, space)
	if err != nil {
		return cfg, err
	}
	if binding != nil {
		pack, err := m.repo.GetScenePack(ctx, binding.PackID)
		if err != nil {
			return cfg, err
		}
		if pack != nil && pack.Enabled {
			cfg = scene.MergeEffectiveConfig(scene.ParsePackSpec(pack.SpecJSON), scene.ParseSpaceConfig(binding.ConfigJSON))
		}
	}
	if !cfg.AvatarView || !validBinding(cfg.BKRepo) {
		return cfg, fmt.Errorf("%w: 请在「空间设置 → Avatar 制品仓库」中绑定 BKRepo 仓库与凭证", authz.ErrBadRequest)
	}
	if m.deps.Clients == nil || m.deps.Clients.Bkenv() == nil {
		return cfg, fmt.Errorf("平台网关未配置")
	}
	return cfg, nil
}

func bkrepoReadOnlyPath(space, action string, b *scene.RepositoryBinding, repoPath string, extra url.Values) string {
	q := url.Values{
		"credentialId": {b.CredentialID},
		"project":      {b.Project},
		"repo":         {b.Repo},
		"path":         {repoPath},
	}
	for k, vals := range extra {
		if len(vals) > 0 && vals[0] != "" {
			q.Set(k, vals[0])
		}
	}
	return "/api/v1/spaces/" + url.PathEscape(space) + "/bkrepo/" + action + "?" + q.Encode()
}

func (m *WorkbenchModule) fetchAvatarManifest(
	ctx context.Context, space string, b *scene.RepositoryBinding, branch, version string,
) (*scene.AvatarManifest, error) {
	if err := scene.ValidateAvatarSegment("branch", branch); err != nil {
		return nil, fmt.Errorf("%w: %v", authz.ErrBadRequest, err)
	}
	if err := scene.ValidateAvatarSegment("version", version); err != nil {
		return nil, fmt.Errorf("%w: %v", authz.ErrBadRequest, err)
	}
	manifestPath := "/" + path.Join("packages", strconv.Itoa(b.BkBizID), branch, version, "manifest.json")
	var file struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	fileURL := bkrepoReadOnlyPath(space, "file", b, manifestPath, nil)
	if err := m.deps.Clients.Bkenv().GetJSON(ctx, fileURL, &file); err != nil {
		return nil, err
	}
	manifest, err := scene.ParseAndValidateAvatarManifest([]byte(file.Content), b.BkBizID, branch, version)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", authz.ErrBadRequest, err)
	}
	return manifest, nil
}

func (m *WorkbenchModule) handleArtifact(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		space := r.PathValue("spaceId")
		cfg, err := m.artifactConfig(r.Context(), space)
		if err != nil {
			WriteError(w, r, err)
			return
		}
		q := r.URL.Query()
		if kind == "manifest" {
			manifest, err := m.fetchAvatarManifest(r.Context(), space, cfg.BKRepo, q.Get("branch"), q.Get("version"))
			if err != nil {
				WriteError(w, r, err)
				return
			}
			WriteJSON(w, http.StatusOK, manifest)
			return
		}

		dirPath := "/" + path.Join("packages", strconv.Itoa(cfg.BKRepo.BkBizID))
		if kind == "versions" {
			branch := q.Get("branch")
			if err := scene.ValidateAvatarSegment("branch", branch); err != nil {
				WriteError(w, r, fmt.Errorf("%w: %v", authz.ErrBadRequest, err))
				return
			}
			dirPath = "/" + path.Join("packages", strconv.Itoa(cfg.BKRepo.BkBizID), branch)
		}
		extra := url.Values{"folderOnly": {"true"}}
		for _, key := range []string{"pageNumber", "pageSize"} {
			if v := q.Get(key); v != "" {
				extra.Set(key, v)
			}
		}
		var response json.RawMessage
		err = m.deps.Clients.Bkenv().GetJSON(
			r.Context(), bkrepoReadOnlyPath(space, "nodes", cfg.BKRepo, dirPath, extra), &response,
		)
		if err != nil {
			WriteError(w, r, err)
			return
		}
		WriteJSON(w, http.StatusOK, response)
	}
}
