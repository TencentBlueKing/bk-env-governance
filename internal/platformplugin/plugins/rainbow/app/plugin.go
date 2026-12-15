package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/samber/lo"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/rainbow"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/pkg/auth"
	credgrpc "github.com/Tencent/bk-env-governance/pkg/credential"
)

// credResolver 按请求解析七彩石 Admin API 凭证（空间级优先，缺失时回退系统默认）。
type credResolver interface {
	Resolve(ctx context.Context, spaceID string, opts rainbow.ResolveOptions) (*credgrpc.RainbowCredential, error)
}

type rainbowAppPlugin struct {
	*plugin.BasePlugin
	adminClient  rainbow.AdminClient
	credResolver credResolver
	logger       *zap.Logger
}

// New creates the rainbow_app component plugin.
func New(adminClient rainbow.AdminClient, credResolver credResolver, logger *zap.Logger) plugin.Plugin {
	return &rainbowAppPlugin{
		BasePlugin:   plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeRainbowApp, rainbowAppTemplate()),
		adminClient:  adminClient,
		credResolver: credResolver,
		logger:       logger,
	}
}

func (p *rainbowAppPlugin) EnrichConfig(
	action types.ActionType,
	config map[string]interface{},
	actx plugin.ActionContext,
) {
	if action != types.ActionCreate {
		return
	}
	if spaceID := actx.RequestContext["space_id"]; spaceID != "" {
		config["space_id"] = spaceID
	}
	if actx.Operator != "" {
		config["created_by"] = actx.Operator
	}
}

func (p *rainbowAppPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.RainbowAppCreateConfig
	if err := types.ParseConfig(rawConfig, &config); err != nil {
		return nil, err
	}
	if err := types.ValidateStruct(&config); err != nil {
		return nil, err
	}

	cred, err := p.credResolver.Resolve(ctx, config.SpaceID, rainbow.ResolveOptions{Purpose: "create"})
	if err != nil {
		return nil, err
	}

	operator := config.CreatedBy
	if operator == "" {
		operator = auth.GetOperator(ctx)
	}

	projectManagers := strings.Join(
		mergeProjectManagers(operator, cred.UserID, splitProjectManagers(config.ProjectManagers)...),
		";",
	)
	if projectManagers == "" {
		return nil, types.ErrValidation("project_managers", "cannot be empty after merge")
	}

	pullSwitch := config.PullSwitch
	if pullSwitch == "" {
		pullSwitch = pullSwitchOpen
	}

	client := p.adminClient.WithCredential(cred)
	req := &rainbow.CreateAppRequest{
		AppName:         config.AppName,
		ProjectManagers: projectManagers,
		PullSwitch:      pullSwitch,
		Description:     config.Description,
		Dept:            p.resolveDept(ctx, client, operator),
	}

	p.logger.Info("creating rainbow app",
		zap.String("app_name", req.AppName),
		zap.String("space_id", config.SpaceID),
		zap.String("dept", req.Dept),
	)

	resp, err := client.CreateApp(ctx, req)
	if err != nil {
		return nil, err
	}
	if resp.RetCode != 0 {
		return nil, types.ErrOperationFailed("create", fmt.Errorf(
			"create rainbow app failed, app_name=%s, space_id=%s, reason: %s",
			config.AppName, config.SpaceID, resp.RetMsg))
	}

	appID := resp.AppID()
	if appID == "" {
		return nil, types.ErrInternal(fmt.Errorf("create app succeeded but app_id is empty"))
	}

	return &types.RainbowAppOutput{
		AppID:           appID,
		ConfigWriteback: map[string]string{"project_managers": projectManagers},
		Status: types.UnifiedStatus{
			Ready:   true,
			Phase:   "Ready",
			Message: "Rainbow app created",
		},
	}, nil
}

// resolveDept looks up the operator's department via QueryDeptList (best-effort).
func (p *rainbowAppPlugin) resolveDept(ctx context.Context, client rainbow.AdminClient, operator string) string {
	if operator == "" {
		return ""
	}

	resp, err := client.QueryDeptList(ctx, &rainbow.QueryDeptListRequest{User: operator})
	if err != nil {
		p.logger.Warn("query rainbow dept failed, create without dept",
			zap.String("operator", operator),
			zap.Error(err),
		)
		return ""
	}
	if resp.RetCode != 0 {
		p.logger.Warn("query rainbow dept returned non-zero ret_code, create without dept",
			zap.String("operator", operator),
			zap.Int("ret_code", resp.RetCode),
			zap.String("ret_msg", resp.RetMsg),
		)
		return ""
	}

	dept := resp.FirstDeptName()
	if dept == "" {
		p.logger.Warn("query rainbow dept returned empty dept_list, create without dept",
			zap.String("operator", operator),
		)
	}
	return dept
}

func (p *rainbowAppPlugin) Update(ctx context.Context, _ map[string]any) (any, error) {
	return nil, rainbow.ErrBackendNotSupported()
}

func (p *rainbowAppPlugin) Delete(ctx context.Context, _ map[string]any) (any, error) {
	return nil, rainbow.ErrBackendNotSupported()
}

func (p *rainbowAppPlugin) Get(ctx context.Context, _ map[string]any) (any, error) {
	return nil, rainbow.ErrBackendNotSupported()
}

func (p *rainbowAppPlugin) HealthCheck(
	ctx context.Context,
	_ map[string]any,
) (*types.HealthCheckResult, error) {
	return nil, rainbow.ErrBackendNotSupported()
}

func splitProjectManagers(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		return r == ';' || r == ','
	})
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if account := strings.TrimSpace(part); account != "" {
			out = append(out, account)
		}
	}
	return out
}

// mergeProjectManagers 合并去重管理员，确保最终顺序是 [operator, credUserID, ...]
func mergeProjectManagers(operator, credUserID string, userManagers ...string) []string {
	return lo.Uniq(lo.FilterMap(
		append([]string{operator, credUserID}, userManagers...),
		func(account string, _ int) (string, bool) {
			account = strings.TrimSpace(account)
			return account, account != ""
		},
	))
}
