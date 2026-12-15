package cloudresource

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/Tencent/bk-env-governance/internal/bkrepo"
	"github.com/Tencent/bk-env-governance/pkg/credential"
)

type spaceCredentialResolver interface {
	ResolveGeneric(context.Context, string, string, credential.ResolveOptions) (*credential.GenericCredential, error)
}

// RegisterBkRepoReadOnly 注册空间级通用只读 BKRepo 代理接口，返回平台标准 data 包装。
func (h *SelectHandlers) RegisterBkRepoReadOnly(
	mux *http.ServeMux, client *bkrepo.ReadOnlyClient, credentials spaceCredentialResolver,
) {
	const base = "GET /api/v1/spaces/{spaceId}/bkrepo/"
	for _, action := range []string{"nodes", "file"} {
		mux.HandleFunc(base+action, func(w http.ResponseWriter, r *http.Request) {
			ctx := withUserIdentity(r)
			spaceID := r.PathValue("spaceId")
			if !h.authorizeSpaceCredential(ctx, w, spaceID) {
				return
			}
			if client == nil || credentials == nil {
				writeJSONError(w, http.StatusServiceUnavailable, "平台未配置制品仓库服务")
				return
			}
			q := r.URL.Query()
			if q.Get("credentialId") == "" || q.Get("project") == "" || q.Get("repo") == "" {
				writeJSONError(w, http.StatusBadRequest, "请填写完整的空间 BKRepo 坐标与凭证")
				return
			}
			if action == "file" && q.Get("path") == "" {
				writeJSONError(w, http.StatusBadRequest, "缺少要读取的文件路径")
				return
			}
			cred, err := credentials.ResolveGeneric(ctx, spaceID, q.Get("credentialId"), credential.ResolveOptions{
				Purpose: "bkrepo_readonly", ResourceType: "space", ResourceID: spaceID,
			})
			if err != nil {
				if errors.Is(err, credential.ErrCredentialUnavailable) || errors.Is(err, credential.ErrCredentialDataInvalid) {
					writeJSONError(w, http.StatusBadRequest, "绑定的 BKRepo 凭证无效，请检查其空间、类型和状态")
				} else {
					writeJSONError(w, http.StatusBadGateway, "读取 BKRepo 凭证失败")
				}
				return
			}
			repo := &bkrepo.Repository{
				Username: cred.Username, Password: cred.Password, Project: q.Get("project"), Repo: q.Get("repo"),
			}
			result, err := queryBkRepoReadOnly(ctx, client, repo, action, q)
			switch {
			case err == nil:
				writeJSON(w, map[string]any{"data": result})
			case errors.Is(err, bkrepo.ErrInvalidPath), errors.Is(err, bkrepo.ErrFileTooLarge):
				writeJSONError(w, http.StatusBadRequest, err.Error())
			case errors.Is(err, bkrepo.ErrNotFound):
				writeJSONError(w, http.StatusNotFound, err.Error())
			default:
				writeJSONError(w, http.StatusBadGateway, "读取制品仓库失败，请检查仓库坐标和凭证权限")
			}
		})
	}
}

func queryBkRepoReadOnly(
	ctx context.Context, client *bkrepo.ReadOnlyClient, repo *bkrepo.Repository, action string, q url.Values,
) (any, error) {
	targetPath := q.Get("path")
	if action == "file" {
		content, err := client.ReadFile(ctx, repo, targetPath, bkrepo.DefaultMaxReadFileBytes)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"path":    targetPath,
			"content": string(content),
		}, nil
	}
	folderOnly := false
	if q.Has("folderOnly") {
		parsed, err := strconv.ParseBool(q.Get("folderOnly"))
		if err != nil {
			return nil, bkrepo.ErrInvalidPath
		}
		folderOnly = parsed
	}
	page, size := int64(1), int64(20)
	var err error
	if q.Has("pageNumber") {
		page, err = strconv.ParseInt(q.Get("pageNumber"), 10, 32)
		if err != nil {
			return nil, bkrepo.ErrInvalidPath
		}
	}
	if q.Has("pageSize") {
		size, err = strconv.ParseInt(q.Get("pageSize"), 10, 32)
		if err != nil {
			return nil, bkrepo.ErrInvalidPath
		}
	}
	return client.ListNodes(ctx, repo, targetPath, folderOnly, page, size)
}
