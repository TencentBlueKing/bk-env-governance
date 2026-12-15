package env

import (
	"context"
	"fmt"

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

type rainbowEnvPlugin struct {
	*plugin.BasePlugin
	adminClient  rainbow.AdminClient
	credResolver credResolver
	logger       *zap.Logger
}

// New creates the rainbow_env component plugin.
func New(adminClient rainbow.AdminClient, credResolver credResolver, logger *zap.Logger) plugin.Plugin {
	return &rainbowEnvPlugin{
		BasePlugin:   plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeRainbowEnv, rainbowEnvTemplate()),
		adminClient:  adminClient,
		credResolver: credResolver,
		logger:       logger,
	}
}

func (p *rainbowEnvPlugin) EnrichConfig(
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

func (p *rainbowEnvPlugin) Create(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var config types.RainbowEnvCreateConfig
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

	envInfo := &rainbow.EnvInfo{
		EnvName: config.EnvName,
		EnvType: rainbow.EnvType(config.EnvType),
	}
	if config.EnvDesc != "" {
		envInfo.EnvDesc = config.EnvDesc
	}

	req := &rainbow.ChangeEnvInfoRequest{
		AppID:   config.AppID,
		OpType:  rainbow.OpTypeAdd,
		EnvInfo: envInfo,
		User:    operator,
	}

	p.logger.Info("creating rainbow env",
		zap.String("app_id", req.AppID),
		zap.String("env_name", config.EnvName),
		zap.String("space_id", config.SpaceID),
	)

	resp, err := p.adminClient.WithCredential(cred).ChangeEnvInfo(ctx, req)
	if err != nil {
		return nil, err
	}
	if resp.RetCode != 0 {
		if resp.RetCode == rainbow.RetCodeEnvNameExists {
			return nil, types.ErrResourceExists("rainbow_env", config.EnvName, config.AppID)
		}
		return nil, types.ErrOperationFailed("create", fmt.Errorf(
			"create rainbow env failed, app_id=%s, env_name=%s, reason: %s",
			config.AppID, config.EnvName, resp.RetMsg))
	}

	return &types.RainbowEnvOutput{
		AppID:   config.AppID,
		EnvName: config.EnvName,
		EnvType: config.EnvType,
		EnvDesc: config.EnvDesc,
		Status: types.UnifiedStatus{
			Ready:   true,
			Phase:   "Ready",
			Message: "Rainbow env created",
		},
	}, nil
}

func (p *rainbowEnvPlugin) Update(ctx context.Context, _ map[string]any) (any, error) {
	return nil, rainbow.ErrBackendNotSupported()
}

func (p *rainbowEnvPlugin) Delete(ctx context.Context, _ map[string]any) (any, error) {
	return nil, rainbow.ErrBackendNotSupported()
}

func (p *rainbowEnvPlugin) Get(ctx context.Context, _ map[string]any) (any, error) {
	return nil, rainbow.ErrBackendNotSupported()
}

func (p *rainbowEnvPlugin) HealthCheck(
	ctx context.Context,
	_ map[string]any,
) (*types.HealthCheckResult, error) {
	return nil, rainbow.ErrBackendNotSupported()
}
