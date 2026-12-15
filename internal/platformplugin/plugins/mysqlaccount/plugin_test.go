package mysqlaccount

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/dbm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
)

func TestNew_ReturnsDBMMySQLAccountPlugin(t *testing.T) {
	p := New(&stubAccountClient{}, newTestLogger())

	require.NotNil(t, p)
	assert.Equal(t, types.ProviderDBM, p.Provider())
	assert.Equal(t, types.ComponentTypeMySQLAccount, p.ComponentType())
	require.NotNil(t, p.Template())
	assert.Equal(t, "mysql-account", p.Template().Name)
	assert.Equal(t, "component", p.Template().Layer)
	assert.Equal(t, "v1.2.2", p.Template().Version)
	assert.Contains(t, p.Template().Description, "policies.accounts[]")
	assert.Contains(t, p.Capabilities().SupportedInstanceTypes, string(types.InstanceTypeManaged))
}

func TestCreate_Managed_RejectedWithMigrationHint(t *testing.T) {
	ctx := context.Background()
	p := New(&stubAccountClient{}, newTestLogger())

	result, err := p.Create(ctx, createConfig())
	assert.Nil(t, result)
	pluginErr := requirePluginErrorCode(t, err, types.ErrCodeValidationError)
	assert.Contains(t, pluginErr.Message, "policies.accounts[]")
}

// TestDelete_NoDBMCleanup 验证删除组件为空操作：不回收 DBM 账号、授权规则与机器授权，
// 仅返回 deleted 状态并保留账号信息。DBM 删除授权规则须走 MYSQL_ACCOUNT_RULE_CHANGE 单据，
// 建单时经 API 网关会因用户校验失败（20101），故按需求彻底移除该调用。
func TestDelete_NoDBMCleanup(t *testing.T) {
	ctx := context.Background()
	client := &stubAccountClient{
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			t.Fatal("ListAccountRules should not be called on delete")
			return nil, nil
		},
		deleteAccountRuleTicket: func(context.Context, *dbm.DeleteAccountRuleParams, string) (string, error) {
			t.Fatal("DeleteAccountRuleTicket should not be called on delete")
			return "", nil
		},
		deleteAccount: func(context.Context, int, int, string, string) error {
			t.Fatal("DeleteAccount should not be called on delete")
			return nil
		},
	}

	p := New(client, newTestLogger())
	result, err := p.Delete(ctx, runtimeConfig(123))
	require.NoError(t, err)
	output := requireOutput(t, result)
	assert.Equal(t, "deleted", output.Status.Phase)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, 123, output.AccountID)
	assert.Equal(t, "app_rw", output.AccountUser)
}

// TestDelete_NestedInputConfig_NoDBMCleanup 即便传入的是嵌套 InputConfig（account/rule），
// 删除也不触发任何 DBM 清理，直接返回 deleted 并从嵌套配置解析账号名。
func TestDelete_NestedInputConfig_NoDBMCleanup(t *testing.T) {
	ctx := context.Background()
	client := &stubAccountClient{
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			t.Fatal("ListAccountRules should not be called on delete")
			return nil, nil
		},
		deleteAccountRuleTicket: func(context.Context, *dbm.DeleteAccountRuleParams, string) (string, error) {
			t.Fatal("DeleteAccountRuleTicket should not be called on delete")
			return "", nil
		},
	}

	p := New(client, newTestLogger())
	cfg := map[string]interface{}{
		"component_id": "cmp-account-1",
		"bk_biz_id":    100148,
		"account": map[string]interface{}{
			"account_user":     "app_rw",
			"account_password": "secret",
		},
		"rule": map[string]interface{}{
			"access_db": "app_db",
		},
	}
	result, err := p.Delete(ctx, cfg)
	require.NoError(t, err)
	output := requireOutput(t, result)
	assert.Equal(t, "app_rw", output.AccountUser)
	assert.Equal(t, "deleted", output.Status.Phase)
}

func TestGet_AuthorizeSucceeded_Ready(t *testing.T) {
	ctx := context.Background()
	client := &stubAccountClient{
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}

	p := New(client, newTestLogger())
	cfg := runtimeConfig(123)
	cfg["authorize_ticket_id"] = "777"

	result, err := p.Get(ctx, cfg)
	require.NoError(t, err)
	output := requireOutput(t, result)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "ready", output.Status.Phase)
}

// TestGet_PollFlatConfig_ResolvesAccountAndReady 复现首次部署轮询卡死的回归场景：
// 框架 mergePollConfig 会把 create 产物平铺到 config 顶层（account_id/authorize_ticket_id，
// 而非 output_values 命名空间）。Get 必须能从平铺顶层解析出 account_id，否则会误判
// ErrResourceNotFound 被轮询器当作可重试错误，一直轮询到超时。
func TestGet_PollFlatConfig_ResolvesAccountAndReady(t *testing.T) {
	ctx := context.Background()
	client := &stubAccountClient{
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}

	p := New(client, newTestLogger())
	// 模拟 mergePollConfig 平铺回注：顶层字段，无 output_values 命名空间。
	cfg := map[string]interface{}{
		"component_id":        "cmp-account-1",
		"bk_biz_id":           100148,
		"account_id":          123,
		"account_user":        "app_rw",
		"access_db":           "app_db",
		"authorize_ticket_id": "2374645",
	}

	result, err := p.Get(ctx, cfg)
	require.NoError(t, err)
	output := requireOutput(t, result)
	assert.True(t, output.Status.Ready)
	assert.Equal(t, "ready", output.Status.Phase)
	assert.Equal(t, 123, output.AccountID)
	assert.Equal(t, "app_rw", output.AccountUser)
}

// TestGet_AuthorizeFailed_ReturnsFailedPhase 工单失败时应返回失败态 output（Ready=false, phase=failed），
// 而不是 Go error——否则部署轮询会把它当作可重试错误一直轮询到超时。
func TestGet_AuthorizeFailed_ReturnsFailedPhase(t *testing.T) {
	ctx := context.Background()
	client := &stubAccountClient{
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusFailed, Message: "已失败"}, nil
		},
	}

	p := New(client, newTestLogger())
	cfg := runtimeConfig(123)
	cfg["authorize_ticket_id"] = "2374437"

	result, err := p.Get(ctx, cfg)
	require.NoError(t, err)
	output := requireOutput(t, result)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "failed", output.Status.Phase)
	assert.Equal(t, "2374437", output.AuthorizeTicketID)
}

// TestGet_AuthorizeTerminated_ReturnsTerminatedPhase 工单被终止时返回 terminated 终态 output。
func TestGet_AuthorizeTerminated_ReturnsTerminatedPhase(t *testing.T) {
	ctx := context.Background()
	client := &stubAccountClient{
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusTerminated, Message: "已终止"}, nil
		},
	}

	p := New(client, newTestLogger())
	cfg := runtimeConfig(123)
	cfg["authorize_ticket_id"] = "2374437"

	result, err := p.Get(ctx, cfg)
	require.NoError(t, err)
	output := requireOutput(t, result)
	assert.False(t, output.Status.Ready)
	assert.Equal(t, "terminated", output.Status.Phase)
}

func TestGet_NoTicket_Ready(t *testing.T) {
	ctx := context.Background()
	client := &stubAccountClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
	}

	p := New(client, newTestLogger())
	result, err := p.Get(ctx, runtimeConfig(123))
	require.NoError(t, err)
	output := requireOutput(t, result)
	assert.True(t, output.Status.Ready)
}

func TestGet_NoAccount_NotFound(t *testing.T) {
	ctx := context.Background()
	p := New(&stubAccountClient{}, newTestLogger())
	result, err := p.Get(ctx, runtimeConfig(0))
	assert.Nil(t, result)
	requirePluginErrorCode(t, err, types.ErrCodeResourceNotFound)
}

func TestHealthCheck_Healthy(t *testing.T) {
	ctx := context.Background()
	client := &stubAccountClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
	}

	p := New(client, newTestLogger())
	result, err := p.HealthCheck(ctx, runtimeConfig(123))
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Healthy)
	assert.Equal(t, "healthy", result.Status)
}

// ── helpers ──

func newTestLogger() *zap.Logger { return zap.NewNop() }

func createConfig() map[string]interface{} {
	return map[string]interface{}{
		"component_id": "cmp-account-1",
		"bk_biz_id":    100148,
		"account": map[string]interface{}{
			"account_user":     "app_rw",
			"account_password": "secret",
		},
		"rule": map[string]interface{}{
			"access_db": "app_db",
			"priv_dml":  "select,insert",
		},
	}
}

func runtimeConfig(accountID int) map[string]interface{} {
	return map[string]interface{}{
		"component_id": "cmp-account-1",
		"bk_biz_id":    100148,
		// 持久化产物统一走框架回注的 output_values 命名空间。
		"output_values": map[string]interface{}{
			"account_id":   accountID,
			"account_user": "app_rw",
			"access_db":    "app_db",
		},
	}
}

func requireOutput(t *testing.T, result interface{}) *types.DBMMySQLAccountOutput {
	t.Helper()
	output, ok := result.(*types.DBMMySQLAccountOutput)
	require.True(t, ok)
	return output
}

func requirePluginErrorCode(t *testing.T, err error, code string) *types.PluginError {
	t.Helper()
	var pluginErr *types.PluginError
	require.Error(t, err)
	require.ErrorAs(t, err, &pluginErr)
	assert.Equal(t, code, pluginErr.Code)
	return pluginErr
}

type stubAccountClient struct {
	createAccount                     func(ctx context.Context, params *dbm.CreateAccountParams, creator string) (int, error)
	addAccountRule                    func(ctx context.Context, params *dbm.AddAccountRuleParams, creator string) error
	listAccountRules                  func(ctx context.Context, bkBizID int, accountType, user string) ([]dbm.AccountRule, error)
	deleteAccountRuleTicket           func(ctx context.Context, params *dbm.DeleteAccountRuleParams, creator string) (string, error)
	deleteAccount                     func(ctx context.Context, bkBizID, accountID int, accountType, creator string) error
	preCheckAuthorizeRules            func(ctx context.Context, params *dbm.AuthorizePreCheckParams, creator string) (*dbm.AuthorizePreCheckResult, error)
	authorizeRulesTicket              func(ctx context.Context, params *dbm.AuthorizeRulesParams, creator string) (string, error)
	getTicketStatus                   func(ctx context.Context, ticketID string) (*dbm.TicketStatus, error)
	getCreateTicketIDByIdempotencyKey func(ctx context.Context, idempotencyKey string) (string, error)
}

func (s *stubAccountClient) CreateAccount(
	ctx context.Context, params *dbm.CreateAccountParams, creator string,
) (int, error) {
	if s.createAccount != nil {
		return s.createAccount(ctx, params, creator)
	}
	return 0, errors.New("unexpected CreateAccount call")
}

func (s *stubAccountClient) AddAccountRule(
	ctx context.Context, params *dbm.AddAccountRuleParams, creator string,
) error {
	if s.addAccountRule != nil {
		return s.addAccountRule(ctx, params, creator)
	}
	return errors.New("unexpected AddAccountRule call")
}

func (s *stubAccountClient) ListAccountRules(
	ctx context.Context, bkBizID int, accountType, user string,
) ([]dbm.AccountRule, error) {
	if s.listAccountRules != nil {
		return s.listAccountRules(ctx, bkBizID, accountType, user)
	}
	return nil, errors.New("unexpected ListAccountRules call")
}

func (s *stubAccountClient) DeleteAccountRuleTicket(
	ctx context.Context, params *dbm.DeleteAccountRuleParams, creator string,
) (string, error) {
	if s.deleteAccountRuleTicket != nil {
		return s.deleteAccountRuleTicket(ctx, params, creator)
	}
	return "", errors.New("unexpected DeleteAccountRuleTicket call")
}

func (s *stubAccountClient) DeleteAccount(
	ctx context.Context, bkBizID, accountID int, accountType, creator string,
) error {
	if s.deleteAccount != nil {
		return s.deleteAccount(ctx, bkBizID, accountID, accountType, creator)
	}
	return errors.New("unexpected DeleteAccount call")
}

func (s *stubAccountClient) PreCheckAuthorizeRules(
	ctx context.Context, params *dbm.AuthorizePreCheckParams, creator string,
) (*dbm.AuthorizePreCheckResult, error) {
	if s.preCheckAuthorizeRules != nil {
		return s.preCheckAuthorizeRules(ctx, params, creator)
	}
	return &dbm.AuthorizePreCheckResult{PreCheck: true, AuthorizeUID: "uid-default"}, nil
}

func (s *stubAccountClient) AuthorizeRulesTicket(
	ctx context.Context, params *dbm.AuthorizeRulesParams, creator string,
) (string, error) {
	if s.authorizeRulesTicket != nil {
		return s.authorizeRulesTicket(ctx, params, creator)
	}
	return "", errors.New("unexpected AuthorizeRulesTicket call")
}

func (s *stubAccountClient) GetTicketStatus(ctx context.Context, ticketID string) (*dbm.TicketStatus, error) {
	if s.getTicketStatus != nil {
		return s.getTicketStatus(ctx, ticketID)
	}
	return nil, errors.New("unexpected GetTicketStatus call")
}

func (s *stubAccountClient) GetCreateTicketIDByIdempotencyKey(
	ctx context.Context, idempotencyKey string,
) (string, error) {
	if s.getCreateTicketIDByIdempotencyKey != nil {
		return s.getCreateTicketIDByIdempotencyKey(ctx, idempotencyKey)
	}
	return "", dbm.ErrTicketNotFound
}
