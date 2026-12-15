// Package binaryapp 提供二进制应用（binary-app）应用层插件实现。
//
// 应用的发布由任务层按实例配置动态展开的发布步骤驱动（prepare_package → push_config →
// sequences[action]，delete 为 sequences.delete → cleanup），插件在 ExecuteReleaseStep 中经
// HostExecutor 在载体全部主机执行：cvm 载体走蓝鲸 JOB，sandbox 载体按 binary_app.sandbox_executor
// 走 JOB（默认）或 E2B envd。
// 生命周期 Create / Update 不会被调用（宿主步骤由任务层合并步骤产物）。
package binaryapp

import (
	"context"
	"strings"
	"time"

	"go.uber.org/zap"

	pluginconfig "github.com/Tencent/bk-env-governance/internal/platformplugin/config"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/usertoken"
	"github.com/Tencent/bk-env-governance/pkg/extapi/job"
)

// EnrichConfig 注入的隐藏字段（仅本次调用有效）。
const (
	keyOperator      = "bkenv_operator"
	keySpaceID       = "bkenv_space_id"
	keyEnvironmentID = "bkenv_environment_id"
	keyComponentID   = "bkenv_component_id"
	keyComponentName = "bkenv_component_name"
)

type binaryAppPlugin struct {
	*plugin.BasePlugin
	job    job.Client
	tokens usertoken.Provider
	e2b    sandboxConnector
	cfg    pluginconfig.BinaryAppConfig
	logger *zap.Logger
	now    func() time.Time
	sleep  func(ctx context.Context, d time.Duration) error
	// executorFor 按载体类型选择执行通道（测试可替换）
	executorFor func(
		ctx context.Context, carrier carrierContext, taskID, operator string, scope externalJobScope,
	) (HostExecutor, error)
}

// Option 配置 binary-app 插件。
type Option func(*binaryAppPlugin)

// WithJOB 设置 JOB 客户端；未设置时经 JOB 执行的步骤返回明确错误。
func WithJOB(c job.Client) Option {
	return func(p *binaryAppPlugin) { p.job = c }
}

// WithE2B 设置 sandbox_executor=e2b 时使用的 E2B 客户端；未设置时 sandbox 载体的步骤返回明确错误。
func WithE2B(c E2BClient) Option {
	return func(p *binaryAppPlugin) {
		if c != nil {
			p.e2b = e2bConnector{client: c}
		}
	}
}

// New 创建 binary-app 插件。cfg 需已 Normalize。
func New(cfg pluginconfig.BinaryAppConfig, logger *zap.Logger, opts ...Option) plugin.Plugin {
	return newPlugin(cfg, logger, opts...)
}

func newPlugin(cfg pluginconfig.BinaryAppConfig, logger *zap.Logger, opts ...Option) *binaryAppPlugin {
	if logger == nil {
		logger = zap.NewNop()
	}
	p := &binaryAppPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderSystem, types.ComponentTypeBinaryApp, binaryAppTemplate()),
		cfg:        cfg,
		logger:     logger,
		now:        time.Now,
		sleep:      sleepContext,
	}
	p.executorFor = p.newExecutor
	for _, opt := range opts {
		opt(p)
	}
	return p
}

func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// EnrichConfig 注入操作人、空间、环境与组件信息（隐藏字段，仅本次调用有效）。
func (p *binaryAppPlugin) EnrichConfig(_ types.ActionType, config map[string]any, actx plugin.ActionContext) {
	if config == nil {
		return
	}
	config[keyOperator] = strings.TrimSpace(actx.Operator)
	config[keySpaceID] = strings.TrimSpace(actx.RequestContext["space_id"])
	config[keyEnvironmentID] = strings.TrimSpace(actx.RequestContext["environment_id"])
	config[keyComponentID] = strings.TrimSpace(actx.ComponentID)
	config[keyComponentName] = strings.TrimSpace(actx.RequestContext["component_name"])
}

// Create 应用宿主步骤由任务层合并发布步骤产物，不会调用本方法。
func (p *binaryAppPlugin) Create(context.Context, map[string]any) (any, error) {
	return nil, types.ErrValidation("action", "binary-app 通过发布步骤部署，不支持直接 create")
}

// Update 同 Create。
func (p *binaryAppPlugin) Update(context.Context, map[string]any) (any, error) {
	return nil, types.ErrValidation("action", "binary-app 通过发布步骤部署，不支持直接 update")
}

// Delete 主机侧清理在 delete 发布步骤中完成，此处直接成功。
func (p *binaryAppPlugin) Delete(context.Context, map[string]any) (any, error) {
	return map[string]any{}, nil
}

// Get 应用输出由发布步骤产生，此处返回空输出。
func (p *binaryAppPlugin) Get(context.Context, map[string]any) (any, error) {
	return map[string]any{}, nil
}
