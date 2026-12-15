package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Tencent/bk-env-governance/internal/saas/auth"
	"github.com/Tencent/bk-env-governance/internal/saas/authz"
	"github.com/Tencent/bk-env-governance/internal/saas/model"
	"github.com/Tencent/bk-env-governance/internal/saas/scene"
)

const defaultReservationTTL = 7 * 24 * time.Hour

// WorkbenchModule 提供场景配置包、空间双视图配置、环境扩展元数据、版本线联动发布与保留区表接口。
type WorkbenchModule struct {
	deps Deps
	repo scene.Repository
}

// NewWorkbenchModule 创建场景工作台业务模块。
func NewWorkbenchModule(deps Deps, repo ...scene.Repository) *WorkbenchModule {
	var r scene.Repository
	if len(repo) > 0 && repo[0] != nil {
		r = repo[0]
	} else {
		r = scene.NewRepository(deps.Store)
	}
	return &WorkbenchModule{
		deps: deps,
		repo: r,
	}
}

// Register 注册 /saas-api/v1/* 场景工作台路由。
func (m *WorkbenchModule) Register(mux *http.ServeMux) {
	for _, kind := range []string{"branches", "versions", "manifest"} {
		mux.HandleFunc("GET /saas-api/v1/spaces/{spaceId}/workbench/artifacts/"+kind, m.handleArtifact(kind))
	}
	mux.HandleFunc("GET /saas-api/v1/scene-packs", m.handleListScenePacks)
	mux.HandleFunc("GET /saas-api/v1/spaces/{spaceId}/workbench/config", m.handleGetSpaceConfig)
	mux.HandleFunc("PUT /saas-api/v1/spaces/{spaceId}/workbench/config", m.handleUpdateSpaceConfig)
	const templates = "/saas-api/v1/spaces/{spaceId}/workbench/templates"
	mux.HandleFunc("GET "+templates+"/{templateId}", m.handleAvatarTemplate)
	mux.HandleFunc("POST "+templates, m.handleAvatarTemplate)
	mux.HandleFunc("PUT "+templates+"/{templateId}", m.handleAvatarTemplate)
	mux.HandleFunc("GET /saas-api/v1/spaces/{spaceId}/workbench/extensions", m.handleListEnvExtensions)
	mux.HandleFunc(
		"PUT /saas-api/v1/spaces/{spaceId}/workbench/environments/{envId}/extension",
		m.handleUpsertEnvExtension,
	)
	mux.HandleFunc(
		"POST /saas-api/v1/spaces/{spaceId}/workbench/environments/{envId}/release",
		m.handleReleaseEnvironment,
	)
	mux.HandleFunc(
		"POST /saas-api/v1/spaces/{spaceId}/workbench/environments/{envId}/actions",
		m.handleEnvironmentAction,
	)
	mux.HandleFunc("GET /saas-api/v1/spaces/{spaceId}/workbench/reservations", m.handleListReservations)
	mux.HandleFunc("POST /saas-api/v1/spaces/{spaceId}/workbench/reservations", m.handleCreateReservation)
	mux.HandleFunc(
		"DELETE /saas-api/v1/spaces/{spaceId}/workbench/reservations/{reservationId}",
		m.handleReleaseReservation,
	)
}

type scenePackView struct {
	PackID             string         `json:"packId"`
	Code               string         `json:"code"`
	Name               string         `json:"name"`
	Category           string         `json:"category"`
	DefaultView        string         `json:"defaultView"`
	SupportsAvatarView bool           `json:"supportsAvatarView"`
	Spec               scene.PackSpec `json:"spec"`
	Version            int            `json:"version"`
	Enabled            bool           `json:"enabled"`
}

func toScenePackView(p model.ScenePack) scenePackView {
	spec := scene.ParsePackSpec(p.SpecJSON)
	return scenePackView{
		PackID:             p.PackID,
		Code:               p.Code,
		Name:               p.Name,
		Category:           p.Category,
		DefaultView:        p.DefaultView,
		SupportsAvatarView: spec.SupportsAvatarView,
		Spec:               spec,
		Version:            p.Version,
		Enabled:            p.Enabled,
	}
}

func (m *WorkbenchModule) handleListScenePacks(w http.ResponseWriter, r *http.Request) {
	packs, err := m.repo.ListScenePacks(r.Context())
	if err != nil {
		WriteError(w, r, err)
		return
	}
	views := make([]scenePackView, 0, len(packs))
	for _, p := range packs {
		views = append(views, toScenePackView(p))
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"scenePacks": views,
	})
}

type spaceWorkbenchConfigResponse struct {
	BKRepo                 *scene.RepositoryBinding     `json:"bkrepo,omitempty"`
	ImagePullCredentialID  string                       `json:"imagePullCredentialId,omitempty"`
	SpaceID                string                       `json:"spaceId"`
	PackID                 string                       `json:"packId"`
	PackName               string                       `json:"packName"`
	Category               string                       `json:"category"`
	SupportsAvatarView     bool                         `json:"supportsAvatarView"`
	AvatarView             bool                         `json:"avatarView"`
	DefaultView            string                       `json:"defaultView"`
	IsSpaceAdmin           bool                         `json:"isSpaceAdmin"`
	DestroyKeepZoneDefault bool                         `json:"destroyKeepZoneDefault"`
	VersionCatalog         []scene.VersionEntry         `json:"versionCatalog"`
	OpsScripts             []scene.ScriptEntry          `json:"opsScripts"`
	TcaplusTemplate        *scene.TcaplusTemplateConfig `json:"tcaplusTemplate,omitempty"`
	AvailablePacks         []scenePackView              `json:"availablePacks"`
}

func (m *WorkbenchModule) handleGetSpaceConfig(w http.ResponseWriter, r *http.Request) {
	spaceID := strings.TrimSpace(r.PathValue("spaceId"))
	if spaceID == "" {
		WriteError(w, r, fmt.Errorf("%w: spaceId is required", authz.ErrBadRequest))
		return
	}

	resp, err := m.buildSpaceConfig(r.Context(), spaceID)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, resp)
}

func (m *WorkbenchModule) buildSpaceConfig(
	ctx context.Context,
	spaceID string,
) (*spaceWorkbenchConfigResponse, error) {
	packs, err := m.repo.ListScenePacks(ctx)
	if err != nil {
		return nil, err
	}
	packMap := make(map[string]model.ScenePack, len(packs))
	available := make([]scenePackView, 0, len(packs))
	for _, p := range packs {
		packMap[p.PackID] = p
		available = append(available, toScenePackView(p))
	}

	binding, err := m.repo.GetSpaceBinding(ctx, spaceID)
	if err != nil {
		return nil, err
	}

	selectedPack := packMap[scene.PackIDStandard]
	if selectedPack.PackID == "" && len(packs) > 0 {
		selectedPack = packs[0]
	}
	var spaceCfg scene.SpaceSceneConfig
	if binding != nil {
		if p, ok := packMap[binding.PackID]; ok {
			selectedPack = p
		}
		spaceCfg = scene.ParseSpaceConfig(binding.ConfigJSON)
	}

	spec := scene.ParsePackSpec(selectedPack.SpecJSON)
	effective := scene.MergeEffectiveConfig(spec, spaceCfg)

	defaultView := scene.ViewModeDefault
	if effective.AvatarView {
		defaultView = scene.ViewModeAvatar
	}

	isAdmin := m.checkSpaceAdmin(ctx, spaceID)

	versions := effective.VersionCatalog
	if versions == nil {
		versions = []scene.VersionEntry{}
	}
	scripts := effective.OpsScripts
	if scripts == nil {
		scripts = []scene.ScriptEntry{}
	}

	return &spaceWorkbenchConfigResponse{
		BKRepo:                 effective.BKRepo,
		ImagePullCredentialID:  effective.ImagePullCredentialID,
		SpaceID:                spaceID,
		PackID:                 selectedPack.PackID,
		PackName:               selectedPack.Name,
		Category:               selectedPack.Category,
		SupportsAvatarView:     spec.SupportsAvatarView,
		AvatarView:             effective.AvatarView,
		DefaultView:            defaultView,
		IsSpaceAdmin:           isAdmin,
		DestroyKeepZoneDefault: effective.DestroyKeepZoneDefault,
		VersionCatalog:         versions,
		OpsScripts:             scripts,
		TcaplusTemplate:        effective.TcaplusTemplate,
		AvailablePacks:         available,
	}, nil
}

type updateSpaceConfigRequest struct {
	BKRepo                 *scene.RepositoryBinding     `json:"bkrepo,omitempty"`
	ImagePullCredentialID  *string                      `json:"imagePullCredentialId,omitempty"`
	PackID                 string                       `json:"packId"`
	AvatarView             *bool                        `json:"avatarView,omitempty"`
	DestroyKeepZoneDefault *bool                        `json:"destroyKeepZoneDefault,omitempty"`
	VersionCatalog         []scene.VersionEntry         `json:"versionCatalog,omitempty"`
	OpsScripts             []scene.ScriptEntry          `json:"opsScripts,omitempty"`
	TcaplusTemplate        *scene.TcaplusTemplateConfig `json:"tcaplusTemplate,omitempty"`
}

func (m *WorkbenchModule) handleUpdateSpaceConfig(w http.ResponseWriter, r *http.Request) {
	spaceID := strings.TrimSpace(r.PathValue("spaceId"))
	if spaceID == "" {
		WriteError(w, r, fmt.Errorf("%w: spaceId is required", authz.ErrBadRequest))
		return
	}

	if err := m.ensureSpacePermission(r.Context(), spaceID, "space:update"); err != nil {
		WriteError(w, r, err)
		return
	}

	var req updateSpaceConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, r, fmt.Errorf("%w: invalid request body: %v", authz.ErrBadRequest, err))
		return
	}

	packID := strings.TrimSpace(req.PackID)
	if packID == "" {
		packID = scene.PackIDStandard
	}
	pack, err := m.repo.GetScenePack(r.Context(), packID)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if pack == nil {
		WriteError(w, r, fmt.Errorf("%w: scene pack %q not found", authz.ErrBadRequest, packID))
		return
	}

	spec := scene.ParsePackSpec(pack.SpecJSON)
	existingBinding, err := m.repo.GetSpaceBinding(r.Context(), spaceID)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	var existingCfg scene.SpaceSceneConfig
	if existingBinding != nil {
		existingCfg = scene.ParseSpaceConfig(existingBinding.ConfigJSON)
	}

	nextCfg := scene.SpaceSceneConfig{
		BKRepo:                 existingCfg.BKRepo,
		ImagePullCredentialID:  existingCfg.ImagePullCredentialID,
		AvatarView:             spec.SupportsAvatarView,
		DestroyKeepZoneDefault: existingCfg.DestroyKeepZoneDefault,
		VersionCatalog:         existingCfg.VersionCatalog,
		OpsScripts:             existingCfg.OpsScripts,
		TcaplusTemplate:        existingCfg.TcaplusTemplate,
	}
	if req.BKRepo != nil {
		if *req.BKRepo == (scene.RepositoryBinding{}) {
			nextCfg.BKRepo = nil
		} else if !validBinding(req.BKRepo) {
			WriteError(w, r, fmt.Errorf("%w: 请完整填写业务 ID、BKRepo 项目、仓库及凭证", authz.ErrBadRequest))
			return
		} else {
			nextCfg.BKRepo = req.BKRepo
		}
	}
	if req.ImagePullCredentialID != nil {
		nextCfg.ImagePullCredentialID = strings.TrimSpace(*req.ImagePullCredentialID)
	}
	if req.DestroyKeepZoneDefault != nil {
		nextCfg.DestroyKeepZoneDefault = *req.DestroyKeepZoneDefault
	}
	if req.VersionCatalog != nil {
		nextCfg.VersionCatalog = req.VersionCatalog
	}
	if req.OpsScripts != nil {
		nextCfg.OpsScripts = req.OpsScripts
	}
	if req.TcaplusTemplate != nil {
		nextCfg.TcaplusTemplate = req.TcaplusTemplate
	}

	cfgJSON, err := scene.MarshalSpaceConfig(nextCfg)
	if err != nil {
		WriteError(w, r, err)
		return
	}

	binding := &model.SpaceSceneBinding{
		SpaceID:    spaceID,
		PackID:     pack.PackID,
		IsDefault:  true,
		ConfigJSON: cfgJSON,
		UpdatedBy:  m.resolveUsername(r.Context()),
	}
	if err := m.repo.UpsertSpaceBinding(r.Context(), binding); err != nil {
		WriteError(w, r, err)
		return
	}

	resp, err := m.buildSpaceConfig(r.Context(), spaceID)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, resp)
}

type envExtensionView struct {
	SpaceID          string   `json:"spaceId"`
	EnvID            string   `json:"envId"`
	PackID           string   `json:"packId"`
	BizEnvKey        string   `json:"bizEnvKey"`
	CurrentVerLine   string   `json:"currentVerLine"`
	CurrentBuild     string   `json:"currentBuild,omitempty"`
	TargetBranch     string   `json:"targetBranch,omitempty"`
	TargetVersion    string   `json:"targetVersion,omitempty"`
	ReleaseTaskID    string   `json:"releaseTaskId,omitempty"`
	ReleaseStatus    string   `json:"releaseStatus,omitempty"`
	ReleaseSyncError string   `json:"releaseSyncError,omitempty"`
	LastTaskID       string   `json:"lastTaskId"`
	Tags             []string `json:"tags"`
	UpdatedBy        string   `json:"updatedBy"`
	UpdatedAt        string   `json:"updatedAt"`
}

func toEnvExtensionView(e model.EnvExtension) envExtensionView {
	var tags []string
	if e.TagsJSON != "" {
		_ = json.Unmarshal([]byte(e.TagsJSON), &tags)
	}
	if tags == nil {
		tags = []string{}
	}
	return envExtensionView{
		SpaceID:        e.SpaceID,
		EnvID:          e.EnvID,
		PackID:         e.PackID,
		BizEnvKey:      e.BizEnvKey,
		CurrentVerLine: e.CurrentVerLine,
		CurrentBuild:   e.CurrentBuild, TargetBranch: e.TargetBranch, TargetVersion: e.TargetVersion,
		ReleaseTaskID: e.ReleaseTaskID, ReleaseStatus: e.ReleaseStatus,
		LastTaskID: e.LastTaskID,
		Tags:       tags,
		UpdatedBy:  e.UpdatedBy,
		UpdatedAt:  e.UpdatedAt.Format(time.RFC3339),
	}
}

func (m *WorkbenchModule) handleListEnvExtensions(w http.ResponseWriter, r *http.Request) {
	spaceID := strings.TrimSpace(r.PathValue("spaceId"))
	if spaceID == "" {
		WriteError(w, r, fmt.Errorf("%w: spaceId is required", authz.ErrBadRequest))
		return
	}
	list, err := m.repo.ListEnvExtensions(r.Context(), spaceID)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	views := make([]envExtensionView, 0, len(list))
	for _, item := range list {
		updated, err := m.reconcileReleaseState(r.Context(), &item)
		if err != nil {
			view := toEnvExtensionView(item)
			view.ReleaseSyncError = "发布任务状态暂未同步，请刷新或查看任务详情"
			views = append(views, view)
			continue
		}
		views = append(views, toEnvExtensionView(*updated))
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"extensions": views,
	})
}

type upsertEnvExtensionRequest struct {
	PackID         string   `json:"packId"`
	BizEnvKey      string   `json:"bizEnvKey"`
	CurrentVerLine string   `json:"currentVerLine"`
	LastTaskID     string   `json:"lastTaskId"`
	Tags           []string `json:"tags"`
}

func (m *WorkbenchModule) handleUpsertEnvExtension(w http.ResponseWriter, r *http.Request) {
	spaceID := strings.TrimSpace(r.PathValue("spaceId"))
	envID := strings.TrimSpace(r.PathValue("envId"))
	if spaceID == "" || envID == "" {
		WriteError(w, r, fmt.Errorf("%w: spaceId and envId are required", authz.ErrBadRequest))
		return
	}

	var req upsertEnvExtensionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, r, fmt.Errorf("%w: invalid request body: %v", authz.ErrBadRequest, err))
		return
	}

	tagsJSON := ""
	if req.Tags != nil {
		b, err := json.Marshal(req.Tags)
		if err != nil {
			WriteError(w, r, err)
			return
		}
		tagsJSON = string(b)
	}

	ext := &model.EnvExtension{
		SpaceID:        spaceID,
		EnvID:          envID,
		PackID:         strings.TrimSpace(req.PackID),
		BizEnvKey:      strings.TrimSpace(req.BizEnvKey),
		CurrentVerLine: strings.TrimSpace(req.CurrentVerLine),
		LastTaskID:     strings.TrimSpace(req.LastTaskID),
		TagsJSON:       tagsJSON,
		UpdatedBy:      m.resolveUsername(r.Context()),
	}
	if err := m.repo.UpsertEnvExtension(r.Context(), ext); err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, toEnvExtensionView(*ext))
}

type envActionRequest struct {
	ActionType  string         `json:"actionType"` // clear | rebuild | process | script
	ComponentID string         `json:"componentId"`
	ActionName  string         `json:"actionName"`           // stop|start|restart|reload|run_script|truncate|rebuild
	PostAction  string         `json:"postAction,omitempty"` // script 执行完成后可选联动动作：reload | restart
	Params      map[string]any `json:"params,omitempty"`
}

func (m *WorkbenchModule) handleEnvironmentAction(w http.ResponseWriter, r *http.Request) {
	spaceID := strings.TrimSpace(r.PathValue("spaceId"))
	envID := strings.TrimSpace(r.PathValue("envId"))
	if spaceID == "" || envID == "" {
		WriteError(w, r, fmt.Errorf("%w: spaceId and envId are required", authz.ErrBadRequest))
		return
	}

	var req envActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, r, fmt.Errorf("%w: invalid request body: %v", authz.ErrBadRequest, err))
		return
	}
	compID := strings.TrimSpace(req.ComponentID)
	if compID == "" {
		WriteError(w, r, fmt.Errorf("%w: componentId is required", authz.ErrBadRequest))
		return
	}
	if m.deps.Clients == nil || m.deps.Clients.Bkenv() == nil {
		WriteError(w, r, fmt.Errorf("bkenv upstream client is not configured"))
		return
	}

	actionType := strings.ToLower(strings.TrimSpace(req.ActionType))
	switch actionType {
	case "clear", "truncate":
		m.invokeSingleComponentAction(w, r, spaceID, envID, compID, "truncate", req.Params)
	case "rebuild":
		m.invokeSingleComponentAction(w, r, spaceID, envID, compID, "rebuild", req.Params)
	case "script":
		if strings.TrimSpace(req.PostAction) == "" {
			m.invokeSingleComponentAction(w, r, spaceID, envID, compID, "run_script", req.Params)
			return
		}
		steps, err := scene.BuildScriptSteps(compID, req.Params, req.PostAction)
		if err != nil {
			WriteError(w, r, fmt.Errorf("%w: %v", authz.ErrBadRequest, err))
			return
		}
		if err := m.checkActionEnvironment(r.Context(), spaceID, envID, compID); err != nil {
			WriteError(w, r, err)
			return
		}
		m.invokeOrderedDeploySteps(w, r, spaceID, envID, steps)
	case "process":
		spec, err := scene.TranslateProcessAction(req.ActionName)
		if err != nil {
			WriteError(w, r, fmt.Errorf("%w: %v", authz.ErrBadRequest, err))
			return
		}
		if len(spec.ActionNames) == 1 {
			m.invokeSingleComponentAction(w, r, spaceID, envID, compID, spec.ActionNames[0], req.Params)
			return
		}
		steps := make([]scene.OrderedStep, 0, len(spec.ActionNames))
		for _, act := range spec.ActionNames {
			steps = append(steps, scene.OrderedStep{
				ComponentID:  compID,
				Operation:    act,
				ActionParams: req.Params,
			})
		}
		m.invokeOrderedDeploySteps(w, r, spaceID, envID, steps)
	default:
		WriteError(w, r, fmt.Errorf("%w: unsupported actionType %q", authz.ErrBadRequest, req.ActionType))
	}
}

func (m *WorkbenchModule) invokeOrderedDeploySteps(
	w http.ResponseWriter,
	r *http.Request,
	spaceID, envID string,
	steps []scene.OrderedStep,
) {
	deployPath := fmt.Sprintf("/api/v1/spaces/%s/environments/%s/deploy",
		url.PathEscape(spaceID), url.PathEscape(envID))
	var resp map[string]any
	if err := m.deps.Clients.Bkenv().PostJSON(r.Context(), deployPath, map[string]any{
		"orderedSteps": steps,
	}, &resp); err != nil {
		WriteError(w, r, err)
		return
	}
	taskID := extractTaskID(resp)
	m.recordLastTask(r.Context(), spaceID, envID, taskID)
	WriteJSON(w, http.StatusOK, map[string]any{"taskId": taskID, "result": resp})
}

func (m *WorkbenchModule) invokeSingleComponentAction(
	w http.ResponseWriter,
	r *http.Request,
	spaceID, envID, compID, actionName string,
	params map[string]any,
) {
	if err := m.checkActionEnvironment(r.Context(), spaceID, envID, compID); err != nil {
		WriteError(w, r, err)
		return
	}
	actionPath := fmt.Sprintf("/api/v1/components/%s/actions/%s",
		url.PathEscape(compID), url.PathEscape(actionName))
	body := map[string]any{
		"spaceId": spaceID,
	}
	if len(params) > 0 {
		body["inputParams"] = params
	}
	var resp map[string]any
	if err := m.deps.Clients.Bkenv().PostJSON(r.Context(), actionPath, body, &resp); err != nil {
		WriteError(w, r, err)
		return
	}
	taskID := extractTaskID(resp)
	m.recordLastTask(r.Context(), spaceID, envID, taskID)
	WriteJSON(w, http.StatusOK, map[string]any{"taskId": taskID, "result": resp})
}

// 组件详情中的 environmentId 是存储主键，工作台路由使用环境业务 ID。
func (m *WorkbenchModule) checkActionEnvironment(ctx context.Context, spaceID, envID, compID string) error {
	upstream := m.deps.Clients.Bkenv()
	var env struct {
		Environment struct{ ID, SpaceID, EnvironmentID string }
	}
	path := fmt.Sprintf("/api/v1/spaces/%s/environments/%s", url.PathEscape(spaceID), url.PathEscape(envID))
	if err := upstream.GetJSON(ctx, path, &env); err != nil {
		return err
	}
	var component struct {
		Instance struct{ EnvironmentID, SpaceID string }
	}
	if err := upstream.GetJSON(ctx, "/api/v1/components/"+url.PathEscape(compID), &component); err != nil {
		return err
	}
	if env.Environment.ID == "" || env.Environment.SpaceID != spaceID || env.Environment.EnvironmentID != envID ||
		component.Instance.SpaceID != spaceID || component.Instance.EnvironmentID != env.Environment.ID {
		return fmt.Errorf("%w: 组件不属于当前环境", authz.ErrBadRequest)
	}
	return nil
}

func (m *WorkbenchModule) recordLastTask(ctx context.Context, spaceID, envID, taskID string) {
	if taskID == "" {
		return
	}
	_ = m.repo.UpsertEnvExtension(ctx, &model.EnvExtension{
		SpaceID:    spaceID,
		EnvID:      envID,
		LastTaskID: taskID,
		UpdatedBy:  m.resolveUsername(ctx),
	})
}

func (m *WorkbenchModule) handleListReservations(w http.ResponseWriter, r *http.Request) {
	spaceID := strings.TrimSpace(r.PathValue("spaceId"))
	if spaceID == "" {
		WriteError(w, r, fmt.Errorf("%w: spaceId is required", authz.ErrBadRequest))
		return
	}
	list, err := m.repo.ListZoneReservations(r.Context(), spaceID)
	if err != nil {
		WriteError(w, r, err)
		return
	}
	if list == nil {
		list = []model.TcaplusZoneReservation{}
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"reservations": list,
	})
}

type createReservationRequest struct {
	BizEnvKey   string `json:"bizEnvKey"`
	SourceEnvID string `json:"sourceEnvId"`
	AppID       int64  `json:"appId"`
	SetID       int64  `json:"setId"`
	ZoneID      int    `json:"zoneId"`
	SchemaMeta  string `json:"schemaMeta"`
}

func (m *WorkbenchModule) handleCreateReservation(w http.ResponseWriter, r *http.Request) {
	spaceID := strings.TrimSpace(r.PathValue("spaceId"))
	if spaceID == "" {
		WriteError(w, r, fmt.Errorf("%w: spaceId is required", authz.ErrBadRequest))
		return
	}
	var req createReservationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		WriteError(w, r, fmt.Errorf("%w: invalid request body: %v", authz.ErrBadRequest, err))
		return
	}
	if req.AppID <= 0 || req.SetID <= 0 || req.ZoneID <= 0 {
		WriteError(w, r, fmt.Errorf("%w: appId, setId and zoneId must be positive", authz.ErrBadRequest))
		return
	}

	res := &model.TcaplusZoneReservation{
		ReservationID: "res-" + uuid.NewString()[:8],
		SpaceID:       spaceID,
		BizEnvKey:     strings.TrimSpace(req.BizEnvKey),
		SourceEnvID:   strings.TrimSpace(req.SourceEnvID),
		AppID:         req.AppID,
		SetID:         req.SetID,
		ZoneID:        req.ZoneID,
		SchemaMeta:    strings.TrimSpace(req.SchemaMeta),
		Status:        model.ReservationStatusReserved,
		ExpireAt:      time.Now().Add(defaultReservationTTL),
		CreatedBy:     m.resolveUsername(r.Context()),
	}
	if err := m.repo.CreateZoneReservation(r.Context(), res); err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

func (m *WorkbenchModule) handleReleaseReservation(w http.ResponseWriter, r *http.Request) {
	spaceID := strings.TrimSpace(r.PathValue("spaceId"))
	reservationID := strings.TrimSpace(r.PathValue("reservationId"))
	if spaceID == "" || reservationID == "" {
		WriteError(w, r, fmt.Errorf("%w: spaceId and reservationId are required", authz.ErrBadRequest))
		return
	}
	if err := m.repo.ReleaseZoneReservation(r.Context(), spaceID, reservationID); err != nil {
		WriteError(w, r, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"reservationId": reservationID,
		"status":        model.ReservationStatusReleased,
	})
}

func (m *WorkbenchModule) resolveUsername(ctx context.Context) string {
	if u, ok := auth.UserFromContext(ctx); ok && strings.TrimSpace(u.Username) != "" {
		return strings.TrimSpace(u.Username)
	}
	// direct 模式下 saas-server 可能未启用本地 bklogin，此时通过透传凭证向 bkenv 查询当前登录用户。
	if m.deps.Clients != nil && m.deps.Clients.Bkenv() != nil {
		var userInfo struct {
			Username string `json:"username"`
			User     *struct {
				Username string `json:"username"`
			} `json:"user"`
		}
		if err := m.deps.Clients.Bkenv().GetJSON(ctx, "/api/v1/auth/userinfo", &userInfo); err == nil {
			if strings.TrimSpace(userInfo.Username) != "" {
				return strings.TrimSpace(userInfo.Username)
			}
			if userInfo.User != nil && strings.TrimSpace(userInfo.User.Username) != "" {
				return strings.TrimSpace(userInfo.User.Username)
			}
		}
	}
	return ""
}

func (m *WorkbenchModule) checkSpaceAdmin(ctx context.Context, spaceID string) bool {
	if m.deps.Authz == nil {
		return false
	}
	username := m.resolveUsername(ctx)
	if username == "" {
		return false
	}
	res, err := m.deps.Authz.Check(ctx, authz.CheckRequest{
		SpaceID:    spaceID,
		UserID:     username,
		Permission: "space:update",
	})
	return err == nil && res != nil && res.Allowed
}

func (m *WorkbenchModule) ensureSpacePermission(ctx context.Context, spaceID, perm string) error {
	if m.deps.Authz == nil {
		return nil
	}
	username := m.resolveUsername(ctx)
	if username == "" {
		return &authz.DeniedError{Permission: perm, Reason: "unauthenticated user"}
	}
	return m.deps.Authz.Ensure(ctx, authz.CheckRequest{
		SpaceID:    spaceID,
		UserID:     username,
		Permission: perm,
	})
}

func extractTaskID(resp map[string]any) string {
	if resp == nil {
		return ""
	}
	for _, key := range []string{"taskId", "task_id"} {
		if v, ok := resp[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	if taskObj, ok := resp["task"].(map[string]any); ok {
		for _, key := range []string{"taskId", "task_id", "id"} {
			if v, ok := taskObj[key].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}
