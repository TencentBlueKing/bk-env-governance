// Package mysqlaccount 实现基于蓝鲸 DBM 的 MySQL 账号授权组件。
//
// 生命周期分三段：create_account（同步）→ add_account_rule（同步）→
// MYSQL_AUTHORIZE_RULES 机器授权（可选、异步工单）。工单查询/轮询/重入恢复
// 全面复用 mysqldbm 组件的成熟范式。
package mysqlaccount

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/dbm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/plugin"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

type dbmMySQLAccountPlugin struct {
	*plugin.BasePlugin
	client     dbm.AccountClient
	logger     *zap.Logger
	ticketHost string
}

// persistedOutput 对应框架回注的 output_values 命名空间（上次执行持久化的产物）。
type persistedOutput struct {
	AccountID   int    `json:"account_id,omitempty"`
	AccountUser string `json:"account_user,omitempty"`
	AccessDB    string `json:"access_db,omitempty"`
}

// managedRuntimeInput 承接 get/delete/health_check 的运行时输入（含持久化回传）。
//
// 说明：删除动作拿到的配置是组件的 InputConfig（嵌套结构 account/rule），
// 而持久化产物走 output_values 命名空间。
// 因此账号定位统一走 resolveAccountUser/resolveAccessDB：持久化 output 优先，回退嵌套 input。
type managedRuntimeInput struct {
	ComponentID       string          `json:"component_id"`
	Creator           string          `json:"creator,omitempty"`
	BkBizID           int             `json:"bk_biz_id"`
	RuleIDs           []int           `json:"rule_ids,omitempty"`
	AuthorizeTicketID string          `json:"authorize_ticket_id,omitempty"`
	OutputValues      persistedOutput `json:"output_values"`
	// AccountIDFlat/AccountUserFlat/AccessDBFlat 为框架轮询时 mergePollConfig 将
	// create 产物平铺回注的顶层字段（首次部署轮询走此路径，output_values 尚未持久化）。
	AccountIDFlat   int    `json:"account_id,omitempty"`
	AccountUserFlat string `json:"account_user,omitempty"`
	AccessDBFlat    string `json:"access_db,omitempty"`
	// Account/Rule 为 create InputConfig 的嵌套结构，删除时用于定位账号与访问 DB。
	Account types.DBMMySQLAccountSection `json:"account"`
	Rule    types.DBMMySQLRuleSection    `json:"rule"`
}

// resolveAccountID 解析已建账号 ID：持久化 output（命名空间）优先，其次轮询平铺顶层，无则 0。
func (in *managedRuntimeInput) resolveAccountID() int {
	if in.OutputValues.AccountID != 0 {
		return in.OutputValues.AccountID
	}
	return in.AccountIDFlat
}

// resolveAccountUser 解析账号名：持久化 output 优先，其次轮询平铺顶层，最后回退嵌套（create input）。
func (in *managedRuntimeInput) resolveAccountUser() string {
	if in.OutputValues.AccountUser != "" {
		return in.OutputValues.AccountUser
	}
	if in.AccountUserFlat != "" {
		return in.AccountUserFlat
	}
	return in.Account.AccountUser
}

// resolveAccessDB 解析访问 DB：持久化 output 优先，其次轮询平铺顶层，最后回退嵌套（create input）。
func (in *managedRuntimeInput) resolveAccessDB() string {
	if in.OutputValues.AccessDB != "" {
		return in.OutputValues.AccessDB
	}
	if in.AccessDBFlat != "" {
		return in.AccessDBFlat
	}
	return in.Rule.AccessDB
}

// Option 配置 dbmMySQLAccountPlugin。
type Option func(*dbmMySQLAccountPlugin)

// WithTicketHost 设置 DBM 单据详情链接前缀。
func WithTicketHost(host string) Option {
	return func(p *dbmMySQLAccountPlugin) { p.ticketHost = strings.TrimRight(host, "/") }
}

// New 创建 DBM MySQL 账号授权插件实例。
func New(client dbm.AccountClient, logger *zap.Logger, opts ...Option) plugin.Plugin {
	if logger == nil {
		logger = zap.NewNop()
	}

	tmpl := dbmMySQLAccountTemplate()
	p := &dbmMySQLAccountPlugin{
		BasePlugin: plugin.NewBasePlugin(types.ProviderDBM, types.ComponentTypeMySQLAccount, tmpl),
		client:     client,
		logger:     logger,
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

func (p *dbmMySQLAccountPlugin) EnrichConfig(
	action types.ActionType,
	config map[string]interface{},
	actx plugin.ActionContext,
) {
	plugin.EnrichDBMCreator(action, config, actx)
}

// Create 拒绝新建独立 mysql_account 组件，提示改用 MySQL 组件的 policies.accounts[]。
func (p *dbmMySQLAccountPlugin) Create(_ context.Context, _ map[string]interface{}) (interface{}, error) {
	return nil, types.ErrValidation(
		"component_type",
		"mysql_account 组件已停止新建，请改用 MySQL 组件的 policies.accounts[]",
	)
}

// Delete 仅删除环境治理侧的组件实例，不回收任何 DBM 侧资源。
//
// 说明：DBM 删除授权规则须走 MYSQL_ACCOUNT_RULE_CHANGE 单据，建单时 DBM 会同步调用
// 蓝鲸用户管理 usermanage/list_users 校验操作人；经 API 网关（app 鉴权、无登录态）
// 该校验无法通过（20101 用户认证失败）。且 DBM 未提供机器授权的撤销 API。
// 因此组件删除时不清理账号、授权规则与机器授权，全部保留，需要时到 DBM 控制台手动处理。
func (p *dbmMySQLAccountPlugin) Delete(_ context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var input managedRuntimeInput
	if err := types.ParseConfig(rawConfig, &input); err != nil {
		return nil, err
	}

	accountUser := input.resolveAccountUser()
	p.logger.Info("mysql account component deleted; DBM account/rules/authorization retained by design",
		zap.String("component_id", input.ComponentID),
		zap.String("account_user", accountUser))

	return &types.DBMMySQLAccountOutput{
		AccountID:   input.resolveAccountID(),
		AccountUser: accountUser,
		AccessDB:    input.resolveAccessDB(),
		Status: types.UnifiedStatus{
			Ready:   true,
			Phase:   "deleted",
			Message: "组件已删除；DBM 账号、授权规则与机器授权均予以保留，如需清理请到 DBM 控制台手动处理",
		},
	}, nil
}

// Get 返回账号授权状态；有机器授权工单时以工单状态为准。
func (p *dbmMySQLAccountPlugin) Get(ctx context.Context, rawConfig map[string]interface{}) (interface{}, error) {
	var input managedRuntimeInput
	if err := types.ParseConfig(rawConfig, &input); err != nil {
		return nil, err
	}
	accountID := input.resolveAccountID()
	if accountID == 0 {
		return nil, types.ErrResourceNotFound("DBMMySQLAccount", input.ComponentID, "")
	}
	accountUser := input.resolveAccountUser()

	output := &types.DBMMySQLAccountOutput{
		AccountID:   accountID,
		AccountUser: accountUser,
		AccessDB:    input.resolveAccessDB(),
		RuleIDs:     input.RuleIDs,
	}

	ticketID := p.resolveAuthorizeTicketID(ctx, &input)
	if ticketID == "" {
		output.Status = types.UnifiedStatus{
			Ready:   true,
			Phase:   "ready",
			Message: fmt.Sprintf("账号 %s 已就绪", accountUser),
		}
		return output, nil
	}

	output.AuthorizeTicketID = ticketID
	output.AuthorizeTicketURL = p.ticketURL(ticketID)

	status, err := p.client.GetTicketStatus(ctx, ticketID)
	if err != nil {
		if errors.Is(err, dbm.ErrTicketNotFound) {
			output.Status = types.UnifiedStatus{Ready: true, Phase: "ready", Message: "账号已就绪"}
			return output, nil
		}
		return nil, types.ErrInternal(fmt.Errorf("failed to get authorize ticket status %s: %w", ticketID, err))
	}

	switch status.Status {
	case dbm.TicketStatusSucceeded:
		output.Status = types.UnifiedStatus{
			Ready:   true,
			Phase:   "ready",
			Message: fmt.Sprintf("账号 %s 已授权就绪", accountUser),
		}
		return output, nil
	case dbm.TicketStatusFailed:
		// 返回失败态 output（而非 error），使部署轮询立即判定失败并停止，
		// 而不是把 error 当作可重试错误一直轮询到超时。
		output.Status = p.failedAuthorizeStatus(ticketID, "failed", "执行失败", status.Message)
		return output, nil
	case dbm.TicketStatusTerminated:
		output.Status = p.failedAuthorizeStatus(ticketID, "terminated", "已被终止", status.Message)
		return output, nil
	default:
		output.Status = p.pendingAuthorizeStatus(ticketID)
		return output, nil
	}
}

// HealthCheck 检查账号授权状态。
func (p *dbmMySQLAccountPlugin) HealthCheck(
	ctx context.Context, rawConfig map[string]interface{},
) (*types.HealthCheckResult, error) {
	result, err := p.Get(ctx, rawConfig)
	if err != nil {
		return nil, err
	}
	output, ok := result.(*types.DBMMySQLAccountOutput)
	if !ok || output == nil {
		return &types.HealthCheckResult{Healthy: false, Status: "error", Message: "unexpected output"}, nil
	}

	status := "unhealthy"
	if output.Status.Ready {
		status = "healthy"
	}
	return &types.HealthCheckResult{
		Healthy: output.Status.Ready,
		Status:  status,
		Message: output.Status.Message,
		Details: map[string]string{
			"account_user": output.AccountUser,
			"phase":        output.Status.Phase,
		},
	}, nil
}

// resolveAuthorizeTicketID 解析机器授权工单 ID：优先取持久化字段，否则按幂等键查询。
func (p *dbmMySQLAccountPlugin) resolveAuthorizeTicketID(ctx context.Context, input *managedRuntimeInput) string {
	if input.AuthorizeTicketID != "" {
		return input.AuthorizeTicketID
	}
	if input.ComponentID == "" {
		return ""
	}
	ticketID, err := p.client.GetCreateTicketIDByIdempotencyKey(ctx, input.ComponentID)
	if err != nil {
		return ""
	}
	return ticketID
}

func (p *dbmMySQLAccountPlugin) pendingAuthorizeStatus(ticketID string) types.UnifiedStatus {
	message := fmt.Sprintf("机器授权单据 %s 处理中", ticketID)
	if tURL := p.ticketURL(ticketID); tURL != "" {
		message = fmt.Sprintf("%s (ticket: %s)", message, tURL)
	}
	return types.UnifiedStatus{Ready: false, Phase: "authorizing", Message: message}
}

// failedAuthorizeStatus 构造机器授权失败/终止的统一状态。
// phase 需为部署轮询可识别的失败终态（如 failed / terminated），以便前端直接展示失败。
func (p *dbmMySQLAccountPlugin) failedAuthorizeStatus(ticketID, phase, action, reason string) types.UnifiedStatus {
	message := fmt.Sprintf("机器授权工单 %s %s", ticketID, action)
	if reason != "" {
		message = fmt.Sprintf("%s: %s", message, reason)
	}
	if tURL := p.ticketURL(ticketID); tURL != "" {
		message = fmt.Sprintf("%s (ticket: %s)", message, tURL)
	}
	return types.UnifiedStatus{Ready: false, Phase: phase, Message: message}
}

func (p *dbmMySQLAccountPlugin) ticketURL(ticketID string) string {
	if ticketID == "" || p.ticketHost == "" {
		return ""
	}
	return p.ticketHost + "/ticket/" + ticketID
}
