package dbm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHTTPClient_CreateAccount_Success(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		assert.Contains(t, r.URL.Path, "/mysql/bizs/100148/permission/account/create_account/")
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"message":"OK","data":{"id":123}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	id, err := client.CreateAccount(context.Background(), &CreateAccountParams{
		BkBizID:     100148,
		User:        "app_rw",
		Password:    "secret",
		AccountType: AccountTypeMySQL,
	}, "tester")
	require.NoError(t, err)
	assert.Equal(t, 123, id)
	assert.Equal(t, "app_rw", captured["user"])
	assert.Equal(t, "secret", captured["password"])
	assert.Equal(t, "mysql", captured["account_type"])
}

func TestHTTPClient_CreateAccount_AlreadyExists(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":1,"message":"user app_rw already exists","data":null}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	_, err := client.CreateAccount(context.Background(), &CreateAccountParams{
		BkBizID: 100148,
		User:    "app_rw",
	}, "tester")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrAccountExists)
}

func TestHTTPClient_AddAccountRule_Success(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/mysql/bizs/100148/permission/account/add_account_rule/")
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"message":"OK","data":{}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	err := client.AddAccountRule(context.Background(), &AddAccountRuleParams{
		BkBizID:     100148,
		AccountID:   123,
		AccessDB:    "app_db",
		AccountType: AccountTypeMySQL,
		Privilege: AccountPrivilege{
			DDL:  []string{"create"},
			DML:  []string{"select", "insert"},
			Glob: []string{},
		},
	}, "tester")
	require.NoError(t, err)
	assert.Equal(t, float64(123), captured["account_id"])
	assert.Equal(t, "app_db", captured["access_db"])
	privilege, ok := captured["privilege"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, []any{"select", "insert"}, privilege["dml"])
	assert.Equal(t, []any{}, privilege["glob"])
}

func TestHTTPClient_AddAccountRule_RuleExists_ReturnsSentinel(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":10001,"message":"[DB权限管理]API请求异常：(帐号规则预检查失败:\n用户对数据库(%)授权的账号规则已存在\n) path => /priv/add_account_rule","data":null}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	err := client.AddAccountRule(context.Background(), &AddAccountRuleParams{
		BkBizID:     100148,
		AccountID:   123,
		AccessDB:    "%",
		AccountType: AccountTypeMySQL,
	}, "tester")
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrAccountRuleExists)
}

func TestHTTPClient_ListAccountRules_ParsesRules(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/mysql/bizs/100148/permission/account/list_account_rules/")
		assert.Equal(t, "mysql", r.URL.Query().Get("account_type"))
		assert.Equal(t, "app_rw", r.URL.Query().Get("user"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":0,
			"data":{
				"count":1,
				"results":[
					{
						"account":{"bk_biz_id":100148,"user":"app_rw","account_id":123,"creator":"admin","create_time":"2024-01-01 00:00:00"},
						"rules":[
							{"account_id":123,"bk_biz_id":100148,"rule_id":2863,"access_db":"app_db","privilege":"select,insert","priv_ticket":{}}
						]
					}
				]
			}
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	rules, err := client.ListAccountRules(context.Background(), 100148, AccountTypeMySQL, "app_rw")
	require.NoError(t, err)
	require.Len(t, rules, 1)
	assert.Equal(t, 2863, rules[0].RuleID)
	assert.Equal(t, 123, rules[0].AccountID)
	assert.Equal(t, "app_db", rules[0].AccessDB)
	assert.Equal(t, "select,insert", rules[0].Privilege)
	assert.Equal(t, "app_rw", rules[0].UserName)
}

func TestHTTPClient_DeleteAccountRuleTicket_Success(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/tickets/", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":555}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	ticketID, err := client.DeleteAccountRuleTicket(context.Background(), &DeleteAccountRuleParams{
		BkBizID:     100148,
		AccountID:   2174,
		AccountType: AccountTypeMySQL,
		RuleID:      2863,
		LastAccountRule: AccountRule{
			UserName:  "jfrog_storage",
			AccountID: 2174,
			BkBizID:   100148,
			RuleID:    2863,
			AccessDB:  "jfrog_storage",
			Privilege: "delete,insert,select,update",
		},
	}, "tester")
	require.NoError(t, err)
	assert.Equal(t, "555", ticketID)
	assert.Equal(t, "MYSQL_ACCOUNT_RULE_CHANGE", captured["ticket_type"])
	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "delete", details["action"])
	assert.Equal(t, float64(2863), details["rule_id"])
	last, ok := details["last_account_rules"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "jfrog_storage", last["userName"])
}

func TestHTTPClient_DeleteAccount_Success(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/mysql/bizs/100148/permission/account/delete_account/")
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"message":"OK","data":{}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	err := client.DeleteAccount(context.Background(), 100148, 2174, AccountTypeMySQL, "tester")
	require.NoError(t, err)
	assert.Equal(t, float64(2174), captured["account_id"])
	assert.Equal(t, "mysql", captured["account_type"])
}

func TestHTTPClient_PreCheckAuthorizeRules_Success(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Contains(t, r.URL.Path, "/mysql/bizs/3/permission/authorize/pre_check_rules/")
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code":0,
			"data":{
				"pre_check":true,
				"message":"ok",
				"authorize_uid":"c0e80efa2f5711ed99e7c2afcf9e926b"
			}
		}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	result, err := client.PreCheckAuthorizeRules(context.Background(), &AuthorizePreCheckParams{
		BkBizID:         3,
		User:            "admin",
		AccessDBs:       []string{"user", "group"},
		SourceIPs:       []AuthorizeSourceIP{{IP: "1.1.1.1", BkHostID: 1}},
		TargetInstances: []string{"gamedb.privtest55.blueking.db"},
		ClusterType:     "tendbha",
	}, "tester")
	require.NoError(t, err)
	assert.True(t, result.PreCheck)
	assert.Equal(t, "c0e80efa2f5711ed99e7c2afcf9e926b", result.AuthorizeUID)
	assert.Equal(t, "admin", captured["user"])
	assert.Equal(t, "tendbha", captured["cluster_type"])
	assert.Equal(t, []any{"user", "group"}, captured["access_dbs"])
}

func TestHTTPClient_PreCheckAuthorizeRules_Rejected(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":0,"data":{"pre_check":false,"message":"source ip not allowed","authorize_uid":""}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	result, err := client.PreCheckAuthorizeRules(context.Background(), &AuthorizePreCheckParams{
		BkBizID: 3,
		User:    "admin",
	}, "tester")
	require.NoError(t, err)
	assert.False(t, result.PreCheck)
	assert.Equal(t, "source ip not allowed", result.Message)
	assert.Empty(t, result.AuthorizeUID)
}

func TestHTTPClient_AuthorizeRulesTicket_Success(t *testing.T) {
	t.Parallel()

	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/tickets/", r.URL.Path)
		require.NoError(t, json.NewDecoder(r.Body).Decode(&captured))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":0,"result":true,"data":{"id":777}}`))
	}))
	defer server.Close()

	client := NewHTTPClientWithAppAuth(server.URL, "app-code", "app-secret", "admin")
	ticketID, err := client.AuthorizeRulesTicket(context.Background(), &AuthorizeRulesParams{
		BkBizID:   100148,
		AccountID: 173275,
		User:      "test",
		AccessDBs: []string{"%a"},
		Privileges: []AuthorizePrivilege{
			{User: "test", AccessDB: "%a", Priv: "select,insert"},
		},
		SourceIPs:         []AuthorizeSourceIP{{IP: "198.51.100.26", BkHostID: 7332844}},
		TargetInstances:   []string{"defaultdb.test.db"},
		ClusterIDs:        []int{21065208},
		ClusterType:       "tendbha",
		IgnoreDuplication: true,
		IdempotencyKey:    "cmp-authorize-1",
	}, "tester")
	require.NoError(t, err)
	assert.Equal(t, "777", ticketID)
	assert.Equal(t, "MYSQL_AUTHORIZE_RULES", captured["ticket_type"])
	assert.Equal(t, true, captured["ignore_duplication"])

	details, ok := captured["details"].(map[string]any)
	require.True(t, ok)
	assert.NotEmpty(t, details["authorize_uid"])
	authorizeData, ok := details["authorize_data"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, float64(173275), authorizeData["account_id"])
	assert.Equal(t, "tendbha", authorizeData["cluster_type"])
	assert.Equal(t, []any{float64(21065208)}, authorizeData["cluster_ids"])

	// 幂等键已缓存，可通过 GetCreateTicketIDByIdempotencyKey 恢复。
	recovered, err := client.GetCreateTicketIDByIdempotencyKey(context.Background(), "cmp-authorize-1")
	require.NoError(t, err)
	assert.Equal(t, "777", recovered)
}

// 账号或规则不存在时包装为 ErrAccountNotFound；网关 404 "API not found" 是调用失败，不得包装
func TestWrapAccountNotFound(t *testing.T) {
	t.Parallel()

	for _, msg := range []string{"account not found", "账号不存在", "rule does not exist"} {
		assert.ErrorIs(t, wrapAccountNotFound(errors.New(msg)), ErrAccountNotFound, msg)
	}
	for _, msg := range []string{`API not found [method="POST"]`, `{"code_name":"API_NOT_FOUND"}`, "permission denied"} {
		assert.NotErrorIs(t, wrapAccountNotFound(errors.New(msg)), ErrAccountNotFound, msg)
	}
	assert.NoError(t, wrapAccountNotFound(nil))
}
