package mysqldbm

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/dbm"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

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

func defaultAccountExecCtx() accountExecContext {
	return accountExecContext{
		BkBizID:     2001,
		ClusterID:   10086,
		Domain:      "gamedb.test.db",
		ClusterType: "tendbha",
		Creator:     "admin",
		ComponentID: "cmp-mysql-1",
	}
}

// sampleCreateSubOp 构造 ExpandSubResources 规范化后的账号创建操作（权限去重排序）。
func sampleCreateSubOp(name, password string) pkgplugin.SubOp {
	return pkgplugin.SubOp{
		Op:        pkgplugin.SubOpCreate,
		SubType:   "account",
		SlotKey:   "account/" + name,
		PolicyKey: "account/" + name,
		Spec: map[string]any{
			"name":     name,
			"password": password,
			"grants": []any{
				map[string]any{
					"access_db": "app_db",
					"dml":       []any{"insert", "select"},
					"ddl":       []any{"create"},
				},
			},
			"source_ips": []any{map[string]any{"ip": "10.0.0.1"}},
		},
	}
}

// 账号创建完成：用 Spec.password 建号，返回 done、Outputs{user,password} 与 Observed{account_id,rule_ids,ticket}
func TestAccountExec_Create_Done(t *testing.T) {
	ac := &stubAccountClient{
		createAccount: func(_ context.Context, params *dbm.CreateAccountParams, creator string) (int, error) {
			assert.Equal(t, 2001, params.BkBizID)
			assert.Equal(t, "app_user", params.User)
			assert.Equal(t, "Secr3t_Pwd!", params.Password)
			assert.Equal(t, "admin", creator)
			return 501, nil
		},
		addAccountRule: func(_ context.Context, params *dbm.AddAccountRuleParams, _ string) error {
			assert.Equal(t, 501, params.AccountID)
			assert.Equal(t, "app_db", params.AccessDB)
			assert.Equal(t, []string{"insert", "select"}, params.Privilege.DML)
			assert.Equal(t, []string{"create"}, params.Privilege.DDL)
			return nil
		},
		listAccountRules: func(_ context.Context, _ int, _, _ string) ([]dbm.AccountRule, error) {
			return []dbm.AccountRule{{AccountID: 501, RuleID: 9001, AccessDB: "app_db"}}, nil
		},
		authorizeRulesTicket: func(_ context.Context, params *dbm.AuthorizeRulesParams, _ string) (string, error) {
			assert.Equal(t, 501, params.AccountID)
			assert.Equal(t, []int{10086}, params.ClusterIDs)
			assert.Equal(t, []string{"gamedb.test.db"}, params.TargetInstances)
			assert.Equal(t, []dbm.AuthorizeSourceIP{{IP: "10.0.0.1"}}, params.SourceIPs)
			return "T-8001", nil
		},
		preCheckAuthorizeRules: func(_ context.Context, params *dbm.AuthorizePreCheckParams, _ string) (*dbm.AuthorizePreCheckResult, error) {
			assert.Equal(t, []dbm.AuthorizeSourceIP{{IP: "10.0.0.1"}}, params.SourceIPs)
			return &dbm.AuthorizePreCheckResult{PreCheck: true, AuthorizeUID: "uid-1"}, nil
		},
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			assert.Equal(t, "T-8001", ticketID)
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac), WithTicketHost("https://dbm.example.com"))
	res := p.executeAccountOp(context.Background(), sampleCreateSubOp("app_user", "Secr3t_Pwd!"), defaultAccountExecCtx())

	assert.Equal(t, pkgplugin.SubStateDone, res.State)
	assert.Equal(t, map[string]any{"user": "app_user", "password": "Secr3t_Pwd!"}, res.Outputs)
	assert.Equal(t, 501, res.Observed["account_id"])
	assert.Equal(t, []int{9001}, res.Observed["rule_ids"])
	assert.Equal(t, "T-8001", res.Observed["ticket"])
	assert.Equal(t, "https://dbm.example.com/ticket/T-8001", res.Observed["ticket_url"])
}

// 机器授权单据未完成时返回 pending、Ticket 与 Observed{account_id,rule_ids,ticket}
func TestAccountExec_Create_Pending(t *testing.T) {
	ac := &stubAccountClient{
		createAccount: func(context.Context, *dbm.CreateAccountParams, string) (int, error) {
			return 502, nil
		},
		addAccountRule: func(context.Context, *dbm.AddAccountRuleParams, string) error {
			return nil
		},
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			return []dbm.AccountRule{{AccountID: 502, RuleID: 9002, AccessDB: "app_db"}}, nil
		},
		authorizeRulesTicket: func(context.Context, *dbm.AuthorizeRulesParams, string) (string, error) {
			return "T-8002", nil
		},
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusRunning}, nil
		},
	}

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
	res := p.executeAccountOp(context.Background(), sampleCreateSubOp("app_user", "Secr3t_Pwd!"), defaultAccountExecCtx())

	assert.Equal(t, pkgplugin.SubStatePending, res.State)
	assert.Equal(t, "T-8002", res.Ticket)
	assert.Equal(t, 502, res.Observed["account_id"])
	assert.Equal(t, []int{9002}, res.Observed["rule_ids"])
	assert.Equal(t, "T-8002", res.Observed["ticket"])
}

// 业务下已存在非本子资源创建的同名账号时拒绝接管
func TestAccountExec_Create_ExistingAccountNotOwned_ShouldFail(t *testing.T) {
	ac := &stubAccountClient{
		createAccount: func(context.Context, *dbm.CreateAccountParams, string) (int, error) {
			return 0, dbm.ErrAccountExists
		},
	}

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac), WithTicketHost("https://dbm.example.com"))
	res := p.executeAccountOp(context.Background(), sampleCreateSubOp("legacy_user", "Secr3t_Pwd!"), defaultAccountExecCtx())

	assert.Equal(t, pkgplugin.SubStateFailed, res.State)
	assert.Contains(t, res.Error, "已存在同名账号")
	assert.Contains(t, res.Error, "https://dbm.example.com/bizs/2001/permission/account")
	assert.Nil(t, res.Outputs)
}

// 重试时复用 SubOp.Observed 中的 account_id，跳过 CreateAccount
func TestAccountExec_Create_RetrySkipsCreateAccountWhenObservedHasAccountID(t *testing.T) {
	ac := &stubAccountClient{
		createAccount: func(context.Context, *dbm.CreateAccountParams, string) (int, error) {
			t.Fatal("CreateAccount should not be called when account_id is in Observed")
			return 0, nil
		},
		addAccountRule: func(_ context.Context, params *dbm.AddAccountRuleParams, _ string) error {
			assert.Equal(t, 505, params.AccountID)
			return nil
		},
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			return []dbm.AccountRule{{AccountID: 505, RuleID: 9005, AccessDB: "app_db"}}, nil
		},
		authorizeRulesTicket: func(context.Context, *dbm.AuthorizeRulesParams, string) (string, error) {
			return "T-8005", nil
		},
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}

	op := sampleCreateSubOp("app_user", "Secr3t_Pwd!")
	op.Observed = map[string]any{"account_id": 505}

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
	res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())
	assert.Equal(t, pkgplugin.SubStateDone, res.State)
	assert.Equal(t, 505, res.Observed["account_id"])
}

// 授权单据续查：按 SubOp.Ticket 查询原单据状态，不重复提单
func TestAccountExec_ResumeTicket_SuccessAndFailure(t *testing.T) {
	t.Run("ticket succeeded", func(t *testing.T) {
		ac := &stubAccountClient{
			getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
				assert.Equal(t, "T-9000", ticketID)
				return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
			},
		}
		op := sampleCreateSubOp("app_user", "Secr3t_Pwd!")
		op.Ticket = "T-9000"
		op.Observed = map[string]any{"account_id": 601, "rule_ids": []int{9101}}

		p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac), WithTicketHost("https://dbm.example.com"))
		res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())
		assert.Equal(t, pkgplugin.SubStateDone, res.State)
		assert.Equal(t, map[string]any{"user": "app_user", "password": "Secr3t_Pwd!"}, res.Outputs)
		assert.Equal(t, 601, res.Observed["account_id"])
	})

	t.Run("ticket failed includes error and ticket url", func(t *testing.T) {
		ac := &stubAccountClient{
			getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
				return &dbm.TicketStatus{
					TicketID: ticketID,
					Status:   dbm.TicketStatusFailed,
					Message:  "permission denied on target instance",
				}, nil
			},
		}
		op := sampleCreateSubOp("app_user", "Secr3t_Pwd!")
		op.Ticket = "T-9001"
		op.Observed = map[string]any{"account_id": 601, "rule_ids": []int{9101}}

		p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac), WithTicketHost("https://dbm.example.com"))
		res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())
		assert.Equal(t, pkgplugin.SubStateFailed, res.State)
		assert.Contains(t, res.Error, "permission denied on target instance")
		assert.Contains(t, res.Error, "https://dbm.example.com/ticket/T-9001")
	})

	t.Run("ticket query error keeps pending", func(t *testing.T) {
		ac := &stubAccountClient{
			getTicketStatus: func(context.Context, string) (*dbm.TicketStatus, error) {
				return nil, errors.New("gateway timeout")
			},
		}
		op := sampleCreateSubOp("app_user", "Secr3t_Pwd!")
		op.Ticket = "T-9002"
		op.Observed = map[string]any{"account_id": 601}

		p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
		res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())
		assert.Equal(t, pkgplugin.SubStatePending, res.State)
		assert.Equal(t, "T-9002", res.Ticket)
		assert.Contains(t, res.Error, "gateway timeout")
	})
}

// 已完成操作在 Observed 中残留的 ticket 不代表待续单：未携带 SubOp.Ticket 的 update 必须真正执行变更
func TestAccountExec_Update_StaleObservedTicket_ShouldExecute(t *testing.T) {
	added := false
	ac := &stubAccountClient{
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			return []dbm.AccountRule{{AccountID: 701, RuleID: 101, AccessDB: "app_db"}}, nil
		},
		addAccountRule: func(_ context.Context, params *dbm.AddAccountRuleParams, _ string) error {
			added = params.AccessDB == "new_db"
			return nil
		},
		authorizeRulesTicket: func(context.Context, *dbm.AuthorizeRulesParams, string) (string, error) {
			return "T-new", nil
		},
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			assert.Equal(t, "T-new", ticketID, "不得查询 Observed 中残留的旧工单")
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}
	op := pkgplugin.SubOp{
		Op:       pkgplugin.SubOpUpdate,
		SubType:  "account",
		SlotKey:  "account/app_user",
		Observed: map[string]any{"account_id": 701, "ticket": "T-old"},
		Applied: map[string]any{
			"name":   "app_user",
			"grants": []any{map[string]any{"access_db": "app_db", "dml": []any{"select"}}},
		},
		Spec: map[string]any{
			"name": "app_user",
			"grants": []any{
				map[string]any{"access_db": "app_db", "dml": []any{"select"}},
				map[string]any{"access_db": "new_db", "dml": []any{"select"}},
			},
		},
	}

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
	res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())
	assert.Equal(t, pkgplugin.SubStateDone, res.State)
	assert.True(t, added)
}

// 账号授权修改：对比 Applied.grants 与 Spec.grants 增删规则并补提授权，密码保持不变
func TestAccountExec_UpdateGrants_AddRemoveModify(t *testing.T) {
	var deletedRuleIDs []int
	var addedDBs []string
	var authorizedDBs []string

	ac := &stubAccountClient{
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			return []dbm.AccountRule{
				{AccountID: 701, RuleID: 101, AccessDB: "keep_db", Privilege: "select"},
				{AccountID: 701, RuleID: 102, AccessDB: "remove_db", Privilege: "select"},
				{AccountID: 701, RuleID: 103, AccessDB: "change_db", Privilege: "select,insert"},
				{AccountID: 701, RuleID: 104, AccessDB: "add_db", Privilege: "select"},
			}, nil
		},
		deleteAccountRuleTicket: func(_ context.Context, params *dbm.DeleteAccountRuleParams, _ string) (string, error) {
			deletedRuleIDs = append(deletedRuleIDs, params.RuleID)
			return "T-del", nil
		},
		addAccountRule: func(_ context.Context, params *dbm.AddAccountRuleParams, _ string) error {
			addedDBs = append(addedDBs, params.AccessDB)
			return nil
		},
		authorizeRulesTicket: func(_ context.Context, params *dbm.AuthorizeRulesParams, _ string) (string, error) {
			authorizedDBs = append(authorizedDBs, params.AccessDBs...)
			return "T-auth-update", nil
		},
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}

	op := pkgplugin.SubOp{
		Op:        pkgplugin.SubOpUpdate,
		SubType:   "account",
		SlotKey:   "account/app_user",
		PolicyKey: "account/app_user",
		Observed:  map[string]any{"account_id": 701, "rule_ids": []int{101, 102, 103}},
		Applied: map[string]any{
			"name":     "app_user",
			"password": "Secr3t_Pwd!",
			"grants": []any{
				map[string]any{"access_db": "keep_db", "dml": []any{"select"}},
				map[string]any{"access_db": "remove_db", "dml": []any{"select"}},
				map[string]any{"access_db": "change_db", "dml": []any{"select"}},
			},
			"source_ips": []any{map[string]any{"ip": "10.0.0.1"}},
		},
		Spec: map[string]any{
			"name":     "app_user",
			"password": "Secr3t_Pwd!",
			"grants": []any{
				map[string]any{"access_db": "keep_db", "dml": []any{"select"}},
				map[string]any{"access_db": "change_db", "dml": []any{"insert", "select"}},
				map[string]any{"access_db": "add_db", "dml": []any{"select"}},
			},
			"source_ips": []any{map[string]any{"ip": "10.0.0.1"}},
		},
	}

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
	res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())

	require.Equal(t, pkgplugin.SubStateDone, res.State)
	// remove_db(102) 与 change_db(103) 先删
	assert.ElementsMatch(t, []int{102, 103}, deletedRuleIDs)
	// add_db 与 change_db 重新添加并补授权
	assert.ElementsMatch(t, []string{"add_db", "change_db"}, addedDBs)
	assert.ElementsMatch(t, []string{"add_db", "change_db"}, authorizedDBs)
	// 返回最新 rule_ids（keep_db=101, change_db=103, add_db=104），密码不变
	assert.Equal(t, []int{101, 103, 104}, res.Observed["rule_ids"])
	assert.Equal(t, map[string]any{"user": "app_user", "password": "Secr3t_Pwd!"}, res.Outputs)
}

// 账号回收：删规则后删账号、未创建直接成功、跨集群共用保留账号、删规则鉴权失败返回错误与控制台链接
func TestAccountExec_Delete_Scenarios(t *testing.T) {
	t.Run("delete rules and account success", func(t *testing.T) {
		deletedAccount := 0
		ac := &stubAccountClient{
			listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
				return []dbm.AccountRule{{AccountID: 801, RuleID: 201, AccessDB: "app_db"}}, nil
			},
			deleteAccountRuleTicket: func(_ context.Context, params *dbm.DeleteAccountRuleParams, _ string) (string, error) {
				assert.Equal(t, 201, params.RuleID)
				return "T-del-rule", nil
			},
			getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
				return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
			},
			deleteAccount: func(_ context.Context, _, accountID int, _, _ string) error {
				deletedAccount = accountID
				return nil
			},
		}

		op := pkgplugin.SubOp{
			Op:       pkgplugin.SubOpDelete,
			SubType:  "account",
			SlotKey:  "account/app_user",
			Observed: map[string]any{"account_id": 801, "rule_ids": []int{201}},
			Applied: map[string]any{
				"name":   "app_user",
				"grants": []any{map[string]any{"access_db": "app_db", "dml": []any{"select"}}},
			},
		}
		p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
		res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())
		assert.Equal(t, pkgplugin.SubStateDone, res.State)
		assert.Equal(t, 801, deletedAccount)
	})

	t.Run("never created by this sub resource is done without calling dbm", func(t *testing.T) {
		// stub 未设置任何 DBM 调用：Observed 无 account_id 时不得按账号名查询或删除他人账号
		ac := &stubAccountClient{}
		op := pkgplugin.SubOp{
			Op:      pkgplugin.SubOpDelete,
			SubType: "account",
			SlotKey: "account/missing_user",
		}
		p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
		res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())
		assert.Equal(t, pkgplugin.SubStateDone, res.State)
	})

	t.Run("shared by other clusters retains account and explains", func(t *testing.T) {
		deleteAccountCalled := false
		ac := &stubAccountClient{
			listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
				return []dbm.AccountRule{
					{AccountID: 802, RuleID: 201, AccessDB: "cluster_a_db"},
					{AccountID: 802, RuleID: 202, AccessDB: "cluster_b_db"},
				}, nil
			},
			deleteAccountRuleTicket: func(_ context.Context, params *dbm.DeleteAccountRuleParams, _ string) (string, error) {
				assert.Equal(t, 201, params.RuleID, "only current cluster rule should be deleted")
				return "T-del-201", nil
			},
			getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
				return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
			},
			deleteAccount: func(context.Context, int, int, string, string) error {
				deleteAccountCalled = true
				return nil
			},
		}

		op := pkgplugin.SubOp{
			Op:       pkgplugin.SubOpDelete,
			SubType:  "account",
			SlotKey:  "account/shared_user",
			Observed: map[string]any{"account_id": 802, "rule_ids": []int{201}},
			Applied: map[string]any{
				"name":   "shared_user",
				"grants": []any{map[string]any{"access_db": "cluster_a_db", "dml": []any{"select"}}},
			},
		}
		p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
		res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())
		assert.Equal(t, pkgplugin.SubStateDone, res.State)
		assert.False(t, deleteAccountCalled, "DeleteAccount must not be called when other rules remain")
		assert.Equal(t, true, res.Observed["retained"])
		assert.Contains(t, res.Observed["message"], "其他集群")
	})

	t.Run("gateway auth failure returns failed with console link", func(t *testing.T) {
		ac := &stubAccountClient{
			listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
				return []dbm.AccountRule{{AccountID: 803, RuleID: 301, AccessDB: "app_db"}}, nil
			},
			deleteAccountRuleTicket: func(context.Context, *dbm.DeleteAccountRuleParams, string) (string, error) {
				return "", errors.New("20101 user authentication failed via gateway")
			},
		}

		op := pkgplugin.SubOp{
			Op:       pkgplugin.SubOpDelete,
			SubType:  "account",
			SlotKey:  "account/app_user",
			Observed: map[string]any{"account_id": 803, "rule_ids": []int{301}},
		}
		p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac), WithTicketHost("https://dbm.example.com"))
		res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())
		assert.Equal(t, pkgplugin.SubStateFailed, res.State)
		assert.Contains(t, res.Error, "20101")
		assert.Contains(t, res.Error, "https://dbm.example.com/bizs/2001/permission/account")
	})
}

// Create：集群未就绪时不执行账号；集群就绪时执行 SubPlan，单项失败不中断其他项且保留集群输出
func TestLifecycle_Create_WithSubPlan(t *testing.T) {
	ctx := context.Background()

	t.Run("managed cluster pending does not execute accounts yet", func(t *testing.T) {
		clusterClient := &stubDBMClient{
			getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
				return "", dbm.ErrTicketNotFound
			},
			findClusterByName: func(context.Context, int, string, dbm.ClusterType) (*dbm.ClusterInfo, error) {
				return nil, dbm.ErrClusterNotFound
			},
			createMySQL: func(context.Context, *dbm.CreateMySQLParams, string) (string, error) {
				return "T-cluster-1", nil
			},
		}
		ac := &stubAccountClient{
			createAccount: func(context.Context, *dbm.CreateAccountParams, string) (int, error) {
				t.Fatal("CreateAccount must not be called while cluster is still creating")
				return 0, nil
			},
		}

		p := newTestPlugin(clusterClient, WithAccountClient(ac))
		cfg := managedCreateConfig("cmp-1")
		cfg[pkgplugin.ConfigKeyPlatform] = map[string]any{
			"base_op":  pkgplugin.BaseOpCreate,
			"sub_plan": []pkgplugin.SubOp{sampleCreateSubOp("app_user", "Secr3t_Pwd!")},
		}

		res, err := p.Create(ctx, cfg)
		require.NoError(t, err)
		out := requireDBMMySQLOutput(t, res)
		assert.False(t, out.Status.Ready)
		assert.Empty(t, out.SubResults)
	})

	t.Run("cluster ready executes sub_plan and partial failure does not interrupt or drop cluster output", func(t *testing.T) {
		clusterClient := &stubDBMClient{
			getClusterInfo: func(_ context.Context, clusterID string) (*dbm.ClusterInfo, error) {
				return newTestClusterInfo(clusterID, "available"), nil
			},
		}
		ac := &stubAccountClient{
			createAccount: func(_ context.Context, params *dbm.CreateAccountParams, _ string) (int, error) {
				if params.User == "bad_user" {
					return 0, errors.New("dbm internal failure")
				}
				return 601, nil
			},
			addAccountRule: func(context.Context, *dbm.AddAccountRuleParams, string) error {
				return nil
			},
			listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
				return []dbm.AccountRule{{AccountID: 601, RuleID: 9601, AccessDB: "app_db"}}, nil
			},
			authorizeRulesTicket: func(context.Context, *dbm.AuthorizeRulesParams, string) (string, error) {
				return "T-auth-601", nil
			},
			getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
				return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
			},
		}

		p := newTestPlugin(clusterClient, WithAccountClient(ac))
		cfg := importedRuntimeConfig("10086")
		cfg[pkgplugin.ConfigKeyPlatform] = map[string]any{
			"base_op": pkgplugin.BaseOpCreate,
			"sub_plan": []pkgplugin.SubOp{
				sampleCreateSubOp("bad_user", "Secr3t_Pwd!"),
				sampleCreateSubOp("good_user", "Secr3t_Pwd!"),
			},
		}

		res, err := p.Create(ctx, cfg)
		require.NoError(t, err)
		out := requireDBMMySQLOutput(t, res)
		assert.Equal(t, "10086", out.ClusterID)
		assert.True(t, out.Status.Ready)
		require.Len(t, out.SubResults, 2)
		assert.Equal(t, pkgplugin.SubStateFailed, out.SubResults[0].State)
		assert.Equal(t, pkgplugin.SubStateDone, out.SubResults[1].State)
		assert.Equal(t, "good_user", out.SubResults[1].Outputs["user"])
	})
}

// Get：集群就绪后恢复 pending 的账号操作
func TestLifecycle_Get_ResumesPendingAccount(t *testing.T) {
	ctx := context.Background()
	clusterClient := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "T-cluster-ok", nil
		},
		getTicketStatus: func(_ context.Context, id string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: id, Status: dbm.TicketStatusSucceeded}, nil
		},
		getClusterInfo: func(_ context.Context, clusterID string) (*dbm.ClusterInfo, error) {
			return newTestClusterInfo(clusterID, "available"), nil
		},
	}
	ac := &stubAccountClient{
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			assert.Equal(t, "T-pending-auth", ticketID)
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}

	p := newTestPlugin(clusterClient, WithAccountClient(ac))
	op := sampleCreateSubOp("app_user", "Secr3t_Pwd!")
	op.Ticket = "T-pending-auth"
	op.Observed = map[string]any{"account_id": 601, "rule_ids": []int{9601}}

	cfg := managedRuntimeConfigWithClusterID("cmp-get-resume", "10086")
	cfg[pkgplugin.ConfigKeyPlatform] = map[string]any{
		"base_op":  pkgplugin.BaseOpCreate,
		"sub_plan": []pkgplugin.SubOp{op},
	}

	res, err := p.Get(ctx, cfg)
	require.NoError(t, err)
	out := requireDBMMySQLOutput(t, res)
	assert.True(t, out.Status.Ready)
	require.Len(t, out.SubResults, 1)
	assert.Equal(t, pkgplugin.SubStateDone, out.SubResults[0].State)
	assert.Equal(t, "app_user", out.SubResults[0].Outputs["user"])
}

// Delete（托管）：先回收全部账号再提交集群销毁单据
func TestLifecycle_Delete_RecyclesAccountsBeforeDestroyCluster(t *testing.T) {
	ctx := context.Background()
	var callOrder []string
	clusterInfoCalls := 0

	clusterClient := &stubDBMClient{
		getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
			return "T-create", nil
		},
		getClusterInfo: func(_ context.Context, clusterID string) (*dbm.ClusterInfo, error) {
			clusterInfoCalls++
			if clusterInfoCalls == 1 {
				return newTestClusterInfo(clusterID, "available"), nil
			}
			return nil, dbm.ErrClusterNotFound
		},
		disableMySQL: func(context.Context, string, string) (string, error) {
			callOrder = append(callOrder, "disable_cluster")
			return "T-disable", nil
		},
		getDeleteTicketIDByClusterID: func(context.Context, string) (string, error) {
			return "", dbm.ErrTicketNotFound
		},
		deleteMySQL: func(context.Context, string, string) (string, error) {
			callOrder = append(callOrder, "delete_cluster")
			return "T-delete", nil
		},
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}

	ac := &stubAccountClient{
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			return []dbm.AccountRule{{AccountID: 801, RuleID: 201, AccessDB: "app_db"}}, nil
		},
		deleteAccountRuleTicket: func(context.Context, *dbm.DeleteAccountRuleParams, string) (string, error) {
			callOrder = append(callOrder, "delete_account_rule")
			return "T-del-rule", nil
		},
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
		deleteAccount: func(context.Context, int, int, string, string) error {
			callOrder = append(callOrder, "delete_account")
			return nil
		},
	}

	p := newTestPlugin(clusterClient, WithAccountClient(ac), WithPollInterval(0))
	cfg := managedRuntimeConfigWithClusterID("cmp-del", "10086")
	cfg[pkgplugin.ConfigKeyPlatform] = map[string]any{
		"base_op": pkgplugin.BaseOpDelete,
		"sub_plan": []pkgplugin.SubOp{
			{
				Op:       pkgplugin.SubOpDelete,
				SubType:  "account",
				SlotKey:  "account/app_user",
				Observed: map[string]any{"account_id": 801, "rule_ids": []int{201}},
			},
		},
	}

	res, err := p.Delete(ctx, cfg)
	require.NoError(t, err)
	out := requireDBMMySQLOutput(t, res)
	assert.Equal(t, []string{"delete_account_rule", "delete_account", "disable_cluster", "delete_cluster"}, callOrder)
	require.Len(t, out.SubResults, 1)
	assert.Equal(t, pkgplugin.SubStateDone, out.SubResults[0].State)
}

// Update：base_op=none 时查询集群后执行 SubPlan；base_op=update/recreate 返回校验错误
func TestLifecycle_Update_BaseOpNoneAndImported(t *testing.T) {
	ctx := context.Background()
	newAccountClient := func(accountID int) *stubAccountClient {
		return &stubAccountClient{
			createAccount: func(context.Context, *dbm.CreateAccountParams, string) (int, error) {
				return accountID, nil
			},
			addAccountRule: func(context.Context, *dbm.AddAccountRuleParams, string) error {
				return nil
			},
			listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
				return []dbm.AccountRule{{AccountID: accountID, RuleID: 9900 + accountID, AccessDB: "app_db"}}, nil
			},
			authorizeRulesTicket: func(context.Context, *dbm.AuthorizeRulesParams, string) (string, error) {
				return "T-auth", nil
			},
			getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
				return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
			},
		}
	}

	t.Run("managed base_op=none refreshes cluster and executes sub_plan", func(t *testing.T) {
		clusterClient := &stubDBMClient{
			getCreateTicketIDByIdempotencyKey: func(context.Context, string) (string, error) {
				return "T-cluster-ok", nil
			},
			getTicketStatus: func(_ context.Context, id string) (*dbm.TicketStatus, error) {
				return &dbm.TicketStatus{TicketID: id, Status: dbm.TicketStatusSucceeded}, nil
			},
			getClusterInfo: func(_ context.Context, clusterID string) (*dbm.ClusterInfo, error) {
				return newTestClusterInfo(clusterID, "available"), nil
			},
		}
		p := newTestPlugin(clusterClient, WithAccountClient(newAccountClient(901)))
		cfg := managedRuntimeConfigWithClusterID("cmp-update-1", "10086")
		cfg[pkgplugin.ConfigKeyPlatform] = map[string]any{
			"base_op":  pkgplugin.BaseOpNone,
			"sub_plan": []pkgplugin.SubOp{sampleCreateSubOp("app_user", "Secr3t_Pwd!")},
		}

		res, err := p.Update(ctx, cfg)
		require.NoError(t, err)
		out := requireDBMMySQLOutput(t, res)
		assert.Equal(t, "10086", out.ClusterID)
		assert.Equal(t, "10086.dbm.local", out.Domain)
		assert.Equal(t, int32(3306), out.Port)
		assert.True(t, out.Status.Ready)
		require.Len(t, out.SubResults, 1)
		assert.Equal(t, pkgplugin.SubStateDone, out.SubResults[0].State)
	})

	t.Run("imported instance update executes sub_plan and delete is noop", func(t *testing.T) {
		clusterClient := &stubDBMClient{
			getClusterInfo: func(_ context.Context, clusterID string) (*dbm.ClusterInfo, error) {
				return newTestClusterInfo(clusterID, "available"), nil
			},
		}
		p := newTestPlugin(clusterClient, WithAccountClient(newAccountClient(902)))
		cfg := importedRuntimeConfig("10086")
		cfg[pkgplugin.ConfigKeyPlatform] = map[string]any{
			"base_op":  pkgplugin.BaseOpNone,
			"sub_plan": []pkgplugin.SubOp{sampleCreateSubOp("imp_user", "Secr3t_Pwd!")},
		}

		res, err := p.Update(ctx, cfg)
		require.NoError(t, err)
		out := requireDBMMySQLOutput(t, res)
		assert.Equal(t, "10086", out.ClusterID)
		require.Len(t, out.SubResults, 1)
		assert.Equal(t, pkgplugin.SubStateDone, out.SubResults[0].State)

		// 纳管删除不调用 DBM
		delRes, delErr := p.Delete(ctx, cfg)
		require.NoError(t, delErr)
		assert.Nil(t, delRes)
	})

	t.Run("base_op=update or recreate returns validation error", func(t *testing.T) {
		p := newTestPlugin(&stubDBMClient{})
		for _, baseOp := range []string{pkgplugin.BaseOpUpdate, pkgplugin.BaseOpRecreate} {
			_, err := p.Update(ctx, map[string]any{
				pkgplugin.ConfigKeyPlatform: map[string]any{"base_op": baseOp},
			})
			requirePluginErrorCode(t, err, "VALIDATION_ERROR")
		}
	})
}

// 未配置访问来源机器：只建账号与规则，不预检、不提授权单据，直接完成并发布输出
func TestAccountExec_Create_WithoutSourceIPs_SkipsAuthorizeTicket(t *testing.T) {
	ac := &stubAccountClient{
		createAccount: func(context.Context, *dbm.CreateAccountParams, string) (int, error) {
			return 511, nil
		},
		addAccountRule: func(context.Context, *dbm.AddAccountRuleParams, string) error {
			return nil
		},
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			return []dbm.AccountRule{{AccountID: 511, RuleID: 9011, AccessDB: "app_db"}}, nil
		},
		preCheckAuthorizeRules: func(context.Context, *dbm.AuthorizePreCheckParams, string) (*dbm.AuthorizePreCheckResult, error) {
			t.Fatal("PreCheckAuthorizeRules must not be called without source_ips")
			return nil, nil
		},
		authorizeRulesTicket: func(context.Context, *dbm.AuthorizeRulesParams, string) (string, error) {
			t.Fatal("AuthorizeRulesTicket must not be called without source_ips")
			return "", nil
		},
	}

	op := sampleCreateSubOp("app_user", "Secr3t_Pwd!")
	delete(op.Spec, "source_ips")

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
	res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())

	assert.Equal(t, pkgplugin.SubStateDone, res.State)
	assert.Empty(t, res.Ticket)
	assert.Equal(t, map[string]any{"user": "app_user", "password": "Secr3t_Pwd!"}, res.Outputs)
	assert.Equal(t, 511, res.Observed["account_id"])
	assert.Equal(t, []int{9011}, res.Observed["rule_ids"])
	assert.NotContains(t, res.Observed, "ticket")
}

// 上次授权单据失败后重试：复用已建账号，规则已存在按幂等处理，重新提交新单据而不是续查旧单据
func TestAccountExec_Create_RetryAfterFailedTicket_ResubmitsWithSourceIPs(t *testing.T) {
	var submitted []dbm.AuthorizeSourceIP
	ac := &stubAccountClient{
		createAccount: func(context.Context, *dbm.CreateAccountParams, string) (int, error) {
			t.Fatal("CreateAccount should not be called when account_id is in Observed")
			return 0, nil
		},
		addAccountRule: func(context.Context, *dbm.AddAccountRuleParams, string) error {
			return dbm.ErrAccountRuleExists
		},
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			return []dbm.AccountRule{{AccountID: 23, RuleID: 25, AccessDB: "app_db"}}, nil
		},
		authorizeRulesTicket: func(_ context.Context, params *dbm.AuthorizeRulesParams, _ string) (string, error) {
			submitted = params.SourceIPs
			return "T-new", nil
		},
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			assert.Equal(t, "T-new", ticketID, "不得续查已失败的旧单据")
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}

	op := sampleCreateSubOp("app_user", "Secr3t_Pwd!")
	op.Observed = map[string]any{"account_id": 23, "rule_ids": []int{25}, "ticket": "7253"}

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
	res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())

	require.Equal(t, pkgplugin.SubStateDone, res.State)
	assert.Equal(t, []dbm.AuthorizeSourceIP{{IP: "10.0.0.1"}}, submitted)
	assert.Equal(t, "T-new", res.Observed["ticket"])
}

// 修改授权：来源机器变化时，即使规则不变，也要对全部规则用新来源机器重新授权
func TestAccountExec_Update_SourceIPsChanged_ReauthorizesAllGrants(t *testing.T) {
	var authorized *dbm.AuthorizeRulesParams
	ac := &stubAccountClient{
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			return []dbm.AccountRule{
				{AccountID: 701, RuleID: 101, AccessDB: "a_db"},
				{AccountID: 701, RuleID: 102, AccessDB: "b_db"},
			}, nil
		},
		addAccountRule: func(context.Context, *dbm.AddAccountRuleParams, string) error {
			t.Fatal("AddAccountRule should not be called when grants are unchanged")
			return nil
		},
		authorizeRulesTicket: func(_ context.Context, params *dbm.AuthorizeRulesParams, _ string) (string, error) {
			authorized = params
			return "T-reauth", nil
		},
		getTicketStatus: func(_ context.Context, ticketID string) (*dbm.TicketStatus, error) {
			return &dbm.TicketStatus{TicketID: ticketID, Status: dbm.TicketStatusSucceeded}, nil
		},
	}
	grants := []any{
		map[string]any{"access_db": "a_db", "dml": []any{"select"}},
		map[string]any{"access_db": "b_db", "dml": []any{"select"}},
	}
	op := pkgplugin.SubOp{
		Op:       pkgplugin.SubOpUpdate,
		SubType:  "account",
		SlotKey:  "account/app_user",
		Observed: map[string]any{"account_id": 701, "rule_ids": []int{101, 102}},
		Applied: map[string]any{
			"name":       "app_user",
			"password":   "Secr3t_Pwd!",
			"grants":     grants,
			"source_ips": []any{map[string]any{"ip": "10.0.0.1"}},
		},
		Spec: map[string]any{
			"name":     "app_user",
			"password": "Secr3t_Pwd!",
			"grants":   grants,
			"source_ips": []any{
				map[string]any{"ip": "10.0.0.1"},
				map[string]any{"ip": "10.0.0.2", "bk_host_id": float64(88)},
			},
		},
	}

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
	res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())

	require.Equal(t, pkgplugin.SubStateDone, res.State)
	require.NotNil(t, authorized)
	assert.ElementsMatch(t, []string{"a_db", "b_db"}, authorized.AccessDBs)
	assert.Equal(t, []dbm.AuthorizeSourceIP{{IP: "10.0.0.1"}, {IP: "10.0.0.2", BkHostID: 88}}, authorized.SourceIPs)
}

// 修改授权：未配置来源机器时，新增规则只建规则不提单
func TestAccountExec_Update_WithoutSourceIPs_SkipsAuthorizeTicket(t *testing.T) {
	added := false
	ac := &stubAccountClient{
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			return []dbm.AccountRule{{AccountID: 701, RuleID: 101, AccessDB: "app_db"}}, nil
		},
		addAccountRule: func(_ context.Context, params *dbm.AddAccountRuleParams, _ string) error {
			added = params.AccessDB == "new_db"
			return nil
		},
		authorizeRulesTicket: func(context.Context, *dbm.AuthorizeRulesParams, string) (string, error) {
			t.Fatal("AuthorizeRulesTicket must not be called without source_ips")
			return "", nil
		},
	}
	op := pkgplugin.SubOp{
		Op:       pkgplugin.SubOpUpdate,
		SubType:  "account",
		SlotKey:  "account/app_user",
		Observed: map[string]any{"account_id": 701},
		Applied: map[string]any{
			"name":   "app_user",
			"grants": []any{map[string]any{"access_db": "app_db", "dml": []any{"select"}}},
		},
		Spec: map[string]any{
			"name": "app_user",
			"grants": []any{
				map[string]any{"access_db": "app_db", "dml": []any{"select"}},
				map[string]any{"access_db": "new_db", "dml": []any{"select"}},
			},
		},
	}

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
	res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())

	assert.Equal(t, pkgplugin.SubStateDone, res.State)
	assert.True(t, added)
}

// 网关未发布删除账号接口（404 API not found）时不能当成账号已删除
func TestAccountExec_Delete_GatewayAPINotFound_ShouldFail(t *testing.T) {
	ac := &stubAccountClient{
		listAccountRules: func(context.Context, int, string, string) ([]dbm.AccountRule, error) {
			return nil, nil
		},
		deleteAccount: func(context.Context, int, int, string, string) error {
			return errors.New(`dbm delete account failed: API not found [method="POST" path="/api/bkdbm/stag/mysql/bizs/2001/permission/account/delete_account/"]`)
		},
	}
	op := pkgplugin.SubOp{
		Op:       pkgplugin.SubOpDelete,
		SubType:  "account",
		SlotKey:  "account/app_user",
		Observed: map[string]any{"account_id": 901},
		Applied:  map[string]any{"name": "app_user"},
	}

	p := newTestPlugin(&stubDBMClient{}, WithAccountClient(ac))
	res := p.executeAccountOp(context.Background(), op, defaultAccountExecCtx())

	assert.Equal(t, pkgplugin.SubStateFailed, res.State)
	assert.Contains(t, res.Error, "API not found")
}
