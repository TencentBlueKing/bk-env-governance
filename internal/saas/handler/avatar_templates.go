package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"unicode"

	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/client"
	"github.com/Tencent/bk-env-governance/internal/saas/scene"
)

const maxAvatarBlueprintBytes = 8 << 20

type avatarTemplateInput struct {
	scene.AvatarTemplateBlueprint
	Description *string `json:"description"`
	Enabled     *bool   `json:"enabled"`
}

type platformTemplateResponse struct {
	Template json.RawMessage `json:"template"`
}

type platformAvatarTemplate struct {
	scene.StandardAvatarTemplate
	SpaceID    string `json:"spaceId"`
	TemplateID string `json:"templateId"`
}

type avatarTemplateData struct {
	Blueprint scene.AvatarTemplateBlueprint `json:"blueprint"`
	Template  json.RawMessage               `json:"template"`
}

func (m *WorkbenchModule) handleAvatarTemplate(w http.ResponseWriter, r *http.Request) {
	if err := m.serveAvatarTemplate(w, r); err != nil {
		WriteError(w, r, err)
	}
}

func (m *WorkbenchModule) serveAvatarTemplate(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	spaceID, templateID := r.PathValue("spaceId"), r.PathValue("templateId")
	if !validTemplatePathID(spaceID) || (r.Method != http.MethodPost && !validTemplatePathID(templateID)) {
		return fmt.Errorf("%w: 空间或模板 ID 不合法", authz.ErrBadRequest)
	}

	permission := "env:read"
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		permission = "env:update"
	}
	if err := m.ensureSpacePermission(ctx, spaceID, permission); err != nil {
		return err
	}
	if m.deps.Clients == nil || m.deps.Clients.Bkenv() == nil {
		return fmt.Errorf("平台网关未配置")
	}
	api := m.deps.Clients.Bkenv()
	path := "/api/v1/spaces/" + url.PathEscape(spaceID) + "/environment-templates"
	if templateID != "" {
		path += "/" + url.PathEscape(templateID)
	}

	switch r.Method {
	case http.MethodGet, http.MethodHead:
		var res platformTemplateResponse
		if err := api.GetJSON(ctx, path, &res); err != nil {
			return err
		}
		return writeAvatarTemplate(w, http.StatusOK, res, spaceID, templateID)
	case http.MethodPost, http.MethodPut:
		return m.saveAvatarTemplate(w, r, api, path, spaceID, templateID)
	default:
		return fmt.Errorf("%w: 不支持的模板请求方法", authz.ErrBadRequest)
	}
}

func (m *WorkbenchModule) saveAvatarTemplate(
	w http.ResponseWriter, r *http.Request, api *client.Client, path, spaceID, templateID string,
) error {
	input, err := decodeAvatarTemplateInput(w, r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	var previous *scene.StandardAvatarTemplate
	if r.Method == http.MethodPut {
		var res platformTemplateResponse
		if err := api.GetJSON(ctx, path, &res); err != nil {
			return err
		}
		current, err := res.scopedTemplate(spaceID, templateID)
		if err != nil {
			return err
		}
		previous = &current.StandardAvatarTemplate
	}
	cfg, err := m.templateSceneConfig(ctx, spaceID)
	if err != nil {
		return err
	}

	blueprint := input.blueprint(previous)
	standard, err := scene.BuildStandardTemplateFromAvatar(blueprint, cfg, previous)
	if err != nil {
		return fmt.Errorf("%w: %v", authz.ErrBadRequest, err)
	}

	var res platformTemplateResponse
	body := platformTemplateWriteBody(standard, previous)
	if r.Method == http.MethodPost {
		if err := api.PostJSON(ctx, path, body, &res); err != nil {
			return err
		}
		return writeAvatarTemplate(w, http.StatusCreated, res, spaceID, "")
	}
	if err := api.PutJSON(ctx, path, body, &res); err != nil {
		return err
	}
	return writeAvatarTemplate(w, http.StatusOK, res, spaceID, templateID)
}

func validTemplatePathID(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.ContainsAny(id, `/\%`) &&
		strings.IndexFunc(id, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) < 0
}

func decodeAvatarTemplateInput(w http.ResponseWriter, r *http.Request) (avatarTemplateInput, error) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAvatarBlueprintBytes))
	decoder.DisallowUnknownFields()
	var input avatarTemplateInput
	if err := decoder.Decode(&input); err != nil {
		return input, fmt.Errorf("%w: Avatar 模板蓝图 JSON 不合法或超过 8 MiB", authz.ErrBadRequest)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return input, fmt.Errorf("%w: 只接受一个 Avatar 模板蓝图", authz.ErrBadRequest)
	}
	if strings.TrimSpace(input.Name) == "" || strings.TrimSpace(input.DisplayName) == "" ||
		strings.TrimSpace(input.Version) == "" {
		return input, fmt.Errorf("%w: 模板名称、显示名称和版本不能为空", authz.ErrBadRequest)
	}
	return input, nil
}

func (input avatarTemplateInput) blueprint(previous *scene.StandardAvatarTemplate) scene.AvatarTemplateBlueprint {
	blueprint := input.AvatarTemplateBlueprint
	blueprint.Enabled = true
	if previous != nil {
		blueprint.Description = previous.Description
		blueprint.Enabled = previous.Enabled
	}
	if input.Description != nil {
		blueprint.Description = *input.Description
	}
	if input.Enabled != nil {
		blueprint.Enabled = *input.Enabled
	}
	return blueprint
}

func (m *WorkbenchModule) templateSceneConfig(ctx context.Context, spaceID string) (scene.SpaceSceneConfig, error) {
	binding, err := m.repo.GetSpaceBinding(ctx, spaceID)
	if err != nil || binding == nil {
		return scene.SpaceSceneConfig{}, err
	}
	pack, err := m.repo.GetScenePack(ctx, binding.PackID)
	if err != nil || pack == nil || !pack.Enabled {
		return scene.SpaceSceneConfig{}, err
	}
	return scene.MergeEffectiveConfig(scene.ParsePackSpec(pack.SpecJSON), scene.ParseSpaceConfig(binding.ConfigJSON)), nil
}

func (res platformTemplateResponse) scopedTemplate(spaceID, templateID string) (platformAvatarTemplate, error) {
	var out platformAvatarTemplate
	if err := json.Unmarshal(res.Template, &out); err != nil || out.TemplateID == "" || out.SpaceID == "" {
		return out, fmt.Errorf("平台未返回有效的模板实体")
	}
	if out.SpaceID != spaceID || (templateID != "" && out.TemplateID != templateID) {
		return out, &client.APIError{Service: "bkenv", StatusCode: http.StatusNotFound, Code: "NOT_FOUND", Message: "模板不存在"}
	}
	return out, nil
}

func platformTemplateWriteBody(
	template scene.StandardAvatarTemplate, previous *scene.StandardAvatarTemplate,
) map[string]any {
	body := make(map[string]any)
	if previous == nil {
		body["name"] = template.Name
		body["displayName"] = template.DisplayName
		body["version"] = template.Version
		body["description"] = template.Description
		body["enabled"] = template.Enabled
		body["manifestYaml"] = template.ManifestYaml
		if len(template.Variables) > 0 {
			body["variables"] = template.Variables
		}
		return body
	}
	// 仅发送变更过的表单字段；审计信息等原实体字段不参与覆盖。
	if template.Name != previous.Name {
		body["name"] = template.Name
	}
	if template.DisplayName != previous.DisplayName {
		body["displayName"] = template.DisplayName
	}
	if template.Version != previous.Version {
		body["version"] = template.Version
	}
	if template.Description != previous.Description {
		body["description"] = template.Description
	}
	if template.Enabled != previous.Enabled {
		body["enabled"] = template.Enabled
	}
	if template.ManifestYaml != previous.ManifestYaml {
		body["manifestYaml"] = template.ManifestYaml
	}
	// 翻译层返回合并后的完整变量集合。删掉最后一个变量时必须显式替换为空列表。
	if len(template.Variables) != len(previous.Variables) ||
		(len(template.Variables) > 0 && !reflect.DeepEqual(template.Variables, previous.Variables)) {
		if template.Variables == nil {
			template.Variables = []map[string]any{}
		}
		body["variables"] = template.Variables
		body["replaceVariables"] = true
	}
	return body
}

func writeAvatarTemplate(
	w http.ResponseWriter, status int, res platformTemplateResponse, spaceID, templateID string,
) error {
	template, err := res.scopedTemplate(spaceID, templateID)
	if err != nil {
		return err
	}
	blueprint, err := scene.ParseStandardTemplateToAvatar(template.StandardAvatarTemplate)
	if err != nil {
		// 旧模板即使无法反向翻译，也要返回原实体与可读的兼容提示。
		blueprint = scene.AvatarTemplateBlueprint{
			Name: template.Name, DisplayName: template.DisplayName, Version: template.Version, Description: template.Description,
			Enabled: template.Enabled, UnmappedWarnings: []string{"模板无法完整映射到 Avatar 视图，请在默认视图中查看或编辑"},
		}
	}
	WriteJSON(w, status, struct {
		Data avatarTemplateData `json:"data"`
	}{Data: avatarTemplateData{Blueprint: blueprint, Template: res.Template}})
	return nil
}
