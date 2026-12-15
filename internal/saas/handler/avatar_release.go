package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/scene"
)

func (m *WorkbenchModule) handleReleaseEnvironment(w http.ResponseWriter, r *http.Request) {
	var sel scene.ReleaseSelection
	if err := json.NewDecoder(r.Body).Decode(&sel); err != nil || sel.Branch == "" || sel.Version == "" {
		WriteError(w, r, fmt.Errorf("%w: 请选择分支与构建版本", authz.ErrBadRequest))
		return
	}
	ctx := r.Context()
	space, env := r.PathValue("spaceId"), r.PathValue("envId")
	if err := m.ensureSpacePermission(ctx, space, "env:deploy"); err != nil {
		WriteError(w, r, err)
		return
	}
	cfg, err := m.artifactConfig(ctx, space)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	prior, err := m.prepareReleaseState(ctx, space, env, sel.Branch, sel.Version)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if prior != "" {
		WriteJSON(w, http.StatusOK, map[string]any{"taskId": prior})
		return
	}
	base := fmt.Sprintf("/api/v1/spaces/%s/environments/%s", url.PathEscape(space), url.PathEscape(env))
	plan, err := m.loadReleasePlan(ctx, space, base, cfg, sel)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	versions := make(map[string]int64, len(plan.Drafts))
	saved := make([]string, 0, len(plan.Drafts))
	for _, d := range plan.Drafts {
		version, saveErr := m.saveReleaseDraft(ctx, d)
		if saveErr != nil {
			writeReleaseFailure(w, r, d.Component.ID, saved, saveErr)
			return
		}
		versions[d.Component.ID] = version
		saved = append(saved, d.Component.ID)
	}
	steps, err := scene.BuildReleaseSteps(plan.GameID, plan.TcaplusID, scene.ReleaseOptions{
		StopBeforeUpdate: sel.StopBeforeUpdate, Truncate: sel.Truncate, SandboxID: plan.SandboxID, Versions: versions,
	})
	if err != nil {
		WriteError(w, r, fmt.Errorf("%w: %v", authz.ErrConflict, err))
		return
	}
	var result struct {
		TaskID string `json:"taskId"`
	}
	err = m.deps.Clients.Bkenv().PostJSON(ctx, base+"/deploy", map[string]any{"orderedSteps": steps}, &result)
	if err != nil {
		writeReleaseFailure(w, r, "提交发布任务", saved, err)
		return
	}
	if result.TaskID == "" {
		writeReleaseFailure(w, r, "提交发布任务", saved, fmt.Errorf("平台未返回任务 ID，请先核实任务中心的受理结果"))
		return
	}
	// 客户端关闭抽屉或断开连接后仍保存已受理的任务。
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := m.recordReleaseState(writeCtx, space, env, sel.Branch, sel.Version, result.TaskID); err != nil {
		WriteJSON(w, http.StatusAccepted, map[string]any{
			"taskId": result.TaskID, "warning": "任务已受理，工作台状态保存失败，请在任务中心跟踪，勿重复提交",
		})
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"taskId": result.TaskID, "orderedSteps": steps})
}

func (m *WorkbenchModule) loadReleasePlan(
	ctx context.Context, space, base string, cfg scene.SpaceSceneConfig, sel scene.ReleaseSelection,
) (*scene.ReleasePlan, error) {
	manifest, err := m.fetchAvatarManifest(ctx, space, cfg.BKRepo, sel.Branch, sel.Version)
	if err != nil {
		return nil, err
	}
	var components []scene.ReleaseComponent
	for page := 1; ; page++ {
		var res struct {
			Instances []scene.ReleaseComponent `json:"instances"`
			Total     int                      `json:"total"`
		}
		endpoint := fmt.Sprintf("%s/components?page=%d&pageSize=100", base, page)
		if err := m.deps.Clients.Bkenv().GetJSON(ctx, endpoint, &res); err != nil {
			return nil, err
		}
		for _, c := range res.Instances {
			if c.SpaceID != space {
				return nil, fmt.Errorf("平台返回的组件不属于目标空间")
			}
		}
		components = append(components, res.Instances...)
		if len(components) >= res.Total || len(res.Instances) == 0 {
			break
		}
	}
	p, err := scene.PlanRelease(cfg, *manifest, sel, components)
	if err != nil && !errors.Is(err, authz.ErrConflict) {
		return nil, fmt.Errorf("%w: %v", authz.ErrBadRequest, err)
	}
	return p, err
}

func (m *WorkbenchModule) saveReleaseDraft(ctx context.Context, d scene.ReleaseDraft) (int64, error) {
	c := d.Component
	input := maps.Clone(d.Input)
	delete(input, "hooks")
	body := map[string]any{"specVersion": c.Version, "inputConfig": input, "hooks": c.Hooks}
	var res struct {
		Instance scene.ReleaseComponent `json:"instance"`
	}
	err := m.deps.Clients.Bkenv().PutJSON(ctx, "/api/v1/components/"+url.PathEscape(c.ID), body, &res)
	if err != nil {
		return 0, err
	}
	v, err := res.Instance.Version.Int64()
	before, _ := c.Version.Int64()
	if err != nil || res.Instance.ID != c.ID || !res.Instance.Pending || v <= before {
		return 0, fmt.Errorf("平台保存结果缺少有效的新草稿版本，请核实组件草稿")
	}
	return v, nil
}

func writeReleaseFailure(w http.ResponseWriter, r *http.Request, target string, saved []string, err error) {
	status := http.StatusBadGateway
	code := "RELEASE_FAILED"
	detail := err.Error()
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		status = apiErr.StatusCode
		if status == http.StatusConflict {
			code = "CONFLICT"
		}
		if strings.TrimSpace(apiErr.Message) != "" {
			detail = strings.TrimSpace(apiErr.Message)
		}
	}
	msg := fmt.Sprintf("%s：%s。请刷新并核实草稿和任务状态后重试", target, detail)
	if len(saved) > 0 {
		msg += "。已保存的组件草稿：" + strings.Join(saved, "、")
	}
	WriteJSON(w, status, map[string]any{
		"code": code, "message": msg, "savedComponents": saved, "target": target, "request_id": r.Header.Get(headerRequestID),
	})
}
