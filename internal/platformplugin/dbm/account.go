package dbm

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/samber/lo"

	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

// AccountType 账号类型。
const (
	// AccountTypeMySQL MySQL 账号类型。
	AccountTypeMySQL = "mysql"
	// TicketTypeMySQLAccountRuleChange MySQL 授权规则变更单据（含删除规则）。
	TicketTypeMySQLAccountRuleChange TicketType = "MYSQL_ACCOUNT_RULE_CHANGE"
	// TicketTypeMySQLAuthorizeRules MySQL 机器授权单据。
	TicketTypeMySQLAuthorizeRules TicketType = "MYSQL_AUTHORIZE_RULES"
)

// ErrAccountExists 表示账号已存在，可通过 errors.Is 判断。
var ErrAccountExists = fmt.Errorf("dbm: account already exists")

// ErrAccountRuleExists 表示授权规则已存在（add_account_rule 预检报"规则已存在"），
// 可通过 errors.Is 判断，用于重试时按幂等成功处理。
var ErrAccountRuleExists = fmt.Errorf("dbm: account rule already exists")

// ErrAccountNotFound 表示账号或授权规则不存在，可通过 errors.Is 判断，用于删除时按已回收处理。
var ErrAccountNotFound = fmt.Errorf("dbm: account not found")

var _ AccountClient = (*HTTPClient)(nil)

// CreateAccountParams create_account 请求参数。
type CreateAccountParams struct {
	BkBizID     int    `json:"-"`
	User        string `json:"user"`
	Password    string `json:"password"`
	AccountType string `json:"account_type"`
}

// AccountPrivilege 授权规则权限集合。
type AccountPrivilege struct {
	DDL  []string `json:"ddl"`
	DML  []string `json:"dml"`
	Glob []string `json:"glob"`
}

// AddAccountRuleParams add_account_rule 请求参数。
type AddAccountRuleParams struct {
	BkBizID     int              `json:"-"`
	AccountID   int              `json:"account_id"`
	AccessDB    string           `json:"access_db"`
	AccountType string           `json:"account_type"`
	Privilege   AccountPrivilege `json:"privilege"`
}

// AccountRule 账号授权规则（list_account_rules 返回项 / 删除单据的 last_account_rules）。
type AccountRule struct {
	UserName   string `json:"userName,omitempty"`
	AccountID  int    `json:"account_id"`
	BkBizID    int    `json:"bk_biz_id,omitempty"`
	Creator    string `json:"creator,omitempty"`
	CreateTime string `json:"create_time,omitempty"`
	RuleID     int    `json:"rule_id"`
	AccessDB   string `json:"access_db,omitempty"`
	Privilege  string `json:"privilege,omitempty"`
}

// DeleteAccountRuleParams MYSQL_ACCOUNT_RULE_CHANGE（删除规则）请求参数。
type DeleteAccountRuleParams struct {
	BkBizID         int
	AccountID       int
	AccountType     string
	RuleID          int
	LastAccountRule AccountRule
}

// AuthorizeSourceIP 机器授权来源机器。
type AuthorizeSourceIP struct {
	IP       string `json:"ip"`
	BkHostID int    `json:"bk_host_id,omitempty"`
}

// AuthorizePrivilege 机器授权中单条 access_db 的权限。
type AuthorizePrivilege struct {
	User     string `json:"user"`
	AccessDB string `json:"access_db"`
	Priv     string `json:"priv"`
}

// AuthorizeRulesParams MYSQL_AUTHORIZE_RULES 机器授权请求参数。
type AuthorizeRulesParams struct {
	BkBizID         int
	AccountID       int
	User            string
	AccessDBs       []string
	Privileges      []AuthorizePrivilege
	SourceIPs       []AuthorizeSourceIP
	TargetInstances []string
	ClusterIDs      []int
	ClusterType     string
	// AuthorizeUID 由 pre_check_rules 预检返回；为空时回退为本地生成。
	AuthorizeUID string
	// IgnoreDuplication 忽略 DBM"已提交过包含相同集群的同类单据"重复校验。
	// 组件自身已做工单幂等，重试/重复提交时需置 true 以放行。
	IgnoreDuplication bool
	IdempotencyKey    string
}

// AuthorizePreCheckParams pre_check_rules 权限前置检查请求参数。
type AuthorizePreCheckParams struct {
	BkBizID         int                 `json:"-"`
	User            string              `json:"user"`
	AccessDBs       []string            `json:"access_dbs"`
	SourceIPs       []AuthorizeSourceIP `json:"source_ips"`
	TargetInstances []string            `json:"target_instances"`
	ClusterType     string              `json:"cluster_type"`
}

// AuthorizePreCheckResult pre_check_rules 权限前置检查结果。
type AuthorizePreCheckResult struct {
	// PreCheck 预检是否通过。
	PreCheck bool
	// Message 预检消息。
	Message string
	// AuthorizeUID 预检返回的授权 UID，用于后续提交授权工单。
	AuthorizeUID string
}

// accountAPIResponse 账号相关同步接口的通用响应（无 result 字段，仅 code 生效）。
type accountAPIResponse struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// CreateAccount 调用 DBM create_account 创建账号，返回账号 ID。
// 账号已存在时返回 ErrAccountExists 包装错误。
func (c *HTTPClient) CreateAccount(ctx context.Context, params *CreateAccountParams, creator string) (int, error) {
	if params == nil {
		return 0, fmt.Errorf("create account params are required")
	}
	if params.BkBizID == 0 {
		return 0, fmt.Errorf("bk_biz_id is required")
	}
	if strings.TrimSpace(params.User) == "" {
		return 0, fmt.Errorf("user is required")
	}
	if err := c.requireAuth(); err != nil {
		return 0, err
	}

	accountType := lo.CoalesceOrEmpty(params.AccountType, AccountTypeMySQL)
	payload := map[string]any{
		"user":         params.User,
		"password":     params.Password,
		"account_type": accountType,
	}
	endpoint := c.accountURL(params.BkBizID, "create_account")
	respBody, status, err := c.doAccountPost(ctx, endpoint, payload, creator)
	if err != nil {
		return 0, err
	}

	var resp accountAPIResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return 0, fmt.Errorf("unmarshal create account response: %w", err)
	}
	if status < 200 || status >= 300 || resp.Code != 0 {
		if isAccountExistsMessage(resp.Message) || isAccountExistsMessage(string(respBody)) {
			return 0, fmt.Errorf("%w: %s", ErrAccountExists, params.User)
		}
		return 0, fmt.Errorf("dbm create account failed: %s",
			lo.CoalesceOrEmpty(resp.Message, fmt.Sprintf("status=%d body=%s", status, string(respBody))))
	}

	var data struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		return 0, fmt.Errorf("unmarshal create account data: %w", err)
	}
	if data.ID == 0 {
		return 0, fmt.Errorf("dbm create account response missing id")
	}
	return data.ID, nil
}

// AddAccountRule 调用 DBM add_account_rule 创建授权规则。
func (c *HTTPClient) AddAccountRule(ctx context.Context, params *AddAccountRuleParams, creator string) error {
	if params == nil {
		return fmt.Errorf("add account rule params are required")
	}
	if params.BkBizID == 0 {
		return fmt.Errorf("bk_biz_id is required")
	}
	if params.AccountID == 0 {
		return fmt.Errorf("account_id is required")
	}
	if strings.TrimSpace(params.AccessDB) == "" {
		return fmt.Errorf("access_db is required")
	}
	if err := c.requireAuth(); err != nil {
		return err
	}

	accountType := lo.CoalesceOrEmpty(params.AccountType, AccountTypeMySQL)
	payload := map[string]any{
		"account_id":   params.AccountID,
		"access_db":    params.AccessDB,
		"account_type": accountType,
		"privilege": map[string]any{
			"ddl":  nonNilStrings(params.Privilege.DDL),
			"dml":  nonNilStrings(params.Privilege.DML),
			"glob": nonNilStrings(params.Privilege.Glob),
		},
	}
	endpoint := c.accountURL(params.BkBizID, "add_account_rule")
	respBody, status, err := c.doAccountPost(ctx, endpoint, payload, creator)
	if err != nil {
		return err
	}

	var resp accountAPIResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("unmarshal add account rule response: %w", err)
	}
	if status < 200 || status >= 300 || resp.Code != 0 {
		msg := lo.CoalesceOrEmpty(resp.Message, fmt.Sprintf("status=%d body=%s", status, string(respBody)))
		// DBM 预检报"规则已存在"时返回哨兵错误，供上层按幂等成功处理。
		if isRuleAlreadyExistsMessage(msg) || isRuleAlreadyExistsMessage(string(respBody)) {
			return fmt.Errorf("%w: %s", ErrAccountRuleExists, msg)
		}
		return fmt.Errorf("dbm add account rule failed: %s", msg)
	}
	return nil
}

// isRuleAlreadyExistsMessage 判断 DBM 返回是否为"授权规则已存在"。
// DBM 文案示例：帐号规则预检查失败: 用户对数据库(%)授权的账号规则已存在。
// 以"规则已存在"为特征串，兼容"帐号/账号"两种写法。
func isRuleAlreadyExistsMessage(msg string) bool {
	return strings.Contains(msg, "规则已存在")
}

// ListAccountRules 调用 DBM list_account_rules 查询账号授权规则清单。
func (c *HTTPClient) ListAccountRules(
	ctx context.Context, bkBizID int, accountType, user string,
) ([]AccountRule, error) {
	if bkBizID == 0 {
		return nil, fmt.Errorf("bk_biz_id is required")
	}
	if err := c.requireAuth(); err != nil {
		return nil, err
	}

	accountType = lo.CoalesceOrEmpty(accountType, AccountTypeMySQL)
	query := url.Values{}
	query.Set("account_type", accountType)
	if user != "" {
		query.Set("user", user)
	}
	endpoint := fmt.Sprintf("%s?%s", c.accountURL(bkBizID, "list_account_rules"), query.Encode())

	resp, err := c.authedRequest("").SetContext(ctx).Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("execute list account rules request: %w", err)
	}

	respBody := resp.Body()
	if resp.StatusCode() < 200 || resp.StatusCode() >= 300 {
		return nil, wrapAccountNotFound(
			fmt.Errorf("dbm list account rules failed: status=%d body=%s", resp.StatusCode(), string(respBody)))
	}

	// 说明：DBM list_account_rules 真实响应外层用 "results"（部分环境/文档为 "items"），
	// 二者结构一致，此处同时兼容以避免解析为空导致规则漏查/漏删。
	type accountRuleItem struct {
		Account struct {
			AccountID  int    `json:"account_id"`
			User       string `json:"user"`
			BkBizID    int    `json:"bk_biz_id"`
			Creator    string `json:"creator"`
			CreateTime string `json:"create_time"`
		} `json:"account"`
		Rules []struct {
			ID         int    `json:"id"`
			RuleID     int    `json:"rule_id"`
			AccountID  int    `json:"account_id"`
			BkBizID    int    `json:"bk_biz_id"`
			Creator    string `json:"creator"`
			CreateTime string `json:"create_time"`
			DBName     string `json:"dbname"`
			AccessDB   string `json:"access_db"`
			Priv       string `json:"priv"`
			Privilege  string `json:"privilege"`
		} `json:"rules"`
	}
	var result struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Data    struct {
			Count   int               `json:"count"`
			Results []accountRuleItem `json:"results"`
			Items   []accountRuleItem `json:"items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("unmarshal list account rules response: %w", err)
	}
	if result.Code != 0 {
		return nil, wrapAccountNotFound(
			fmt.Errorf("dbm list account rules failed: %s", lo.CoalesceOrEmpty(result.Message, "unknown error")))
	}

	items := result.Data.Results
	if len(items) == 0 {
		items = result.Data.Items
	}

	var rules []AccountRule
	for _, item := range items {
		for _, r := range item.Rules {
			rules = append(rules, AccountRule{
				UserName:   item.Account.User,
				AccountID:  firstNonZeroInt(r.AccountID, item.Account.AccountID),
				BkBizID:    firstNonZeroInt(r.BkBizID, item.Account.BkBizID),
				Creator:    lo.CoalesceOrEmpty(r.Creator, item.Account.Creator),
				CreateTime: lo.CoalesceOrEmpty(r.CreateTime, item.Account.CreateTime),
				RuleID:     firstNonZeroInt(r.RuleID, r.ID),
				AccessDB:   lo.CoalesceOrEmpty(r.AccessDB, r.DBName),
				Privilege:  lo.CoalesceOrEmpty(r.Privilege, r.Priv),
			})
		}
	}
	return rules, nil
}

// DeleteAccountRuleTicket 提交 MYSQL_ACCOUNT_RULE_CHANGE（删除规则）单据，返回工单 ID。
func (c *HTTPClient) DeleteAccountRuleTicket(
	ctx context.Context, params *DeleteAccountRuleParams, creator string,
) (string, error) {
	if params == nil {
		return "", fmt.Errorf("delete account rule params are required")
	}
	if params.BkBizID == 0 {
		return "", fmt.Errorf("bk_biz_id is required")
	}
	if params.AccountID == 0 || params.RuleID == 0 {
		return "", fmt.Errorf("account_id and rule_id are required")
	}
	if err := c.requireAuth(); err != nil {
		return "", err
	}

	accountType := lo.CoalesceOrEmpty(params.AccountType, AccountTypeMySQL)
	payload := map[string]any{
		"bk_biz_id": params.BkBizID,
		"details": map[string]any{
			"account_id":         params.AccountID,
			"account_type":       accountType,
			"action":             "delete",
			"rule_id":            params.RuleID,
			"last_account_rules": lastAccountRulesPayload(params.LastAccountRule),
		},
		"remark":      "",
		"ticket_type": TicketTypeMySQLAccountRuleChange,
	}
	ticketID, err := c.submitTicket(ctx, payload, creator, "delete account rule")
	return ticketID, wrapAccountNotFound(err)
}

// DeleteAccount 调用 DBM delete_account 删除账号。
func (c *HTTPClient) DeleteAccount(ctx context.Context, bkBizID, accountID int, accountType, creator string) error {
	if bkBizID == 0 {
		return fmt.Errorf("bk_biz_id is required")
	}
	if accountID == 0 {
		return fmt.Errorf("account_id is required")
	}
	if err := c.requireAuth(); err != nil {
		return err
	}

	accountType = lo.CoalesceOrEmpty(accountType, AccountTypeMySQL)
	payload := map[string]any{
		"account_id":   accountID,
		"account_type": accountType,
	}
	endpoint := c.accountURL(bkBizID, "delete_account")
	respBody, status, err := c.doAccountPost(ctx, endpoint, payload, creator)
	if err != nil {
		return err
	}

	var resp accountAPIResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("unmarshal delete account response: %w", err)
	}
	if status < 200 || status >= 300 || resp.Code != 0 {
		return wrapAccountNotFound(fmt.Errorf("dbm delete account failed: %s",
			lo.CoalesceOrEmpty(resp.Message, fmt.Sprintf("status=%d body=%s", status, string(respBody)))))
	}
	return nil
}

// AuthorizeRulesTicket 提交 MYSQL_AUTHORIZE_RULES 机器授权单据，返回工单 ID。
func (c *HTTPClient) AuthorizeRulesTicket(
	ctx context.Context, params *AuthorizeRulesParams, creator string,
) (string, error) {
	if params == nil {
		return "", fmt.Errorf("authorize rules params are required")
	}
	if params.BkBizID == 0 {
		return "", fmt.Errorf("bk_biz_id is required")
	}
	if params.AccountID == 0 {
		return "", fmt.Errorf("account_id is required")
	}
	if len(params.ClusterIDs) == 0 && len(params.TargetInstances) == 0 {
		return "", fmt.Errorf("cluster_ids or target_instances is required for authorize")
	}
	if err := c.requireAuth(); err != nil {
		return "", err
	}

	authorizeData := map[string]any{
		"account_id":       params.AccountID,
		"privileges":       params.Privileges,
		"user":             params.User,
		"access_dbs":       nonNilStrings(params.AccessDBs),
		"source_ips":       nonNilSourceIPs(params.SourceIPs),
		"target_instances": nonNilStrings(params.TargetInstances),
		"cluster_ids":      params.ClusterIDs,
		"cluster_type":     params.ClusterType,
	}
	authorizeUID := params.AuthorizeUID
	if authorizeUID == "" {
		authorizeUID = newAuthorizeUID()
	}
	payload := map[string]any{
		"bk_biz_id": params.BkBizID,
		"details": map[string]any{
			"authorize_data": authorizeData,
			"authorize_uid":  authorizeUID,
		},
		"remark":             "",
		"ticket_type":        TicketTypeMySQLAuthorizeRules,
		"ignore_duplication": params.IgnoreDuplication,
	}

	ticketID, err := c.submitTicket(ctx, payload, creator, "authorize rules")
	if err != nil {
		return "", err
	}
	if params.IdempotencyKey != "" {
		c.cacheTicketByKey(ticketID, params.IdempotencyKey)
	}
	return ticketID, nil
}

// PreCheckAuthorizeRules 调用 DBM pre_check_rules 做权限前置检查，返回 authorize_uid。
func (c *HTTPClient) PreCheckAuthorizeRules(
	ctx context.Context, params *AuthorizePreCheckParams, creator string,
) (*AuthorizePreCheckResult, error) {
	if params == nil {
		return nil, fmt.Errorf("authorize pre-check params are required")
	}
	if params.BkBizID == 0 {
		return nil, fmt.Errorf("bk_biz_id is required")
	}
	if strings.TrimSpace(params.User) == "" {
		return nil, fmt.Errorf("user is required")
	}
	if err := c.requireAuth(); err != nil {
		return nil, err
	}

	payload := map[string]any{
		"user":             params.User,
		"access_dbs":       nonNilStrings(params.AccessDBs),
		"source_ips":       nonNilSourceIPs(params.SourceIPs),
		"target_instances": nonNilStrings(params.TargetInstances),
		"cluster_type":     params.ClusterType,
	}
	endpoint := c.authorizeURL(params.BkBizID, "pre_check_rules")
	respBody, status, err := c.doAccountPost(ctx, endpoint, payload, creator)
	if err != nil {
		return nil, err
	}

	var resp accountAPIResponse
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("unmarshal authorize pre-check response: %w", err)
	}
	if status < 200 || status >= 300 || resp.Code != 0 {
		return nil, fmt.Errorf("dbm authorize pre-check failed: %s",
			lo.CoalesceOrEmpty(resp.Message, fmt.Sprintf("status=%d body=%s", status, string(respBody))))
	}

	var data struct {
		PreCheck     bool   `json:"pre_check"`
		Message      string `json:"message"`
		AuthorizeUID string `json:"authorize_uid"`
	}
	if err := json.Unmarshal(resp.Data, &data); err != nil {
		return nil, fmt.Errorf("unmarshal authorize pre-check data: %w", err)
	}
	return &AuthorizePreCheckResult{
		PreCheck:     data.PreCheck,
		Message:      data.Message,
		AuthorizeUID: data.AuthorizeUID,
	}, nil
}

// doAccountPost 发送账号类 POST 请求，返回响应体与状态码。
func (c *HTTPClient) doAccountPost(
	ctx context.Context, endpoint string, payload map[string]any, creator string,
) ([]byte, int, error) {
	ctx = httplog.WithAction(ctx, "account")
	resp, err := c.authedRequest(creator).SetContext(ctx).SetBody(payload).Post(endpoint)
	if err != nil {
		return nil, 0, fmt.Errorf("execute account request: %w", err)
	}
	return resp.Body(), resp.StatusCode(), nil
}

// cacheTicketByKey 将工单 ID 按幂等键缓存，复用 GetCreateTicketIDByIdempotencyKey 的恢复能力。
func (c *HTTPClient) cacheTicketByKey(ticketID, idempotencyKey string) {
	if strings.TrimSpace(ticketID) == "" || idempotencyKey == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.createMeta[ticketID] = ticketLookupMeta{idempotencyKey: idempotencyKey}
	c.createByKey[idempotencyKey] = ticketID
}

func (c *HTTPClient) accountURL(bkBizID int, resource string) string {
	return fmt.Sprintf("%s/mysql/bizs/%d/permission/account/%s/", c.apiURL, bkBizID, resource)
}

func (c *HTTPClient) authorizeURL(bkBizID int, resource string) string {
	return fmt.Sprintf("%s/mysql/bizs/%d/permission/authorize/%s/", c.apiURL, bkBizID, resource)
}

func lastAccountRulesPayload(rule AccountRule) map[string]any {
	return map[string]any{
		"userName":    rule.UserName,
		"account_id":  rule.AccountID,
		"bk_biz_id":   rule.BkBizID,
		"creator":     rule.Creator,
		"create_time": rule.CreateTime,
		"rule_id":     rule.RuleID,
		"access_db":   rule.AccessDB,
		"privilege":   rule.Privilege,
		"priv_ticket": map[string]any{},
	}
}

func isAccountExistsMessage(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "already exist") ||
		strings.Contains(lower, "already exists") ||
		strings.Contains(lower, "has exist") ||
		strings.Contains(msg, "已存在") ||
		strings.Contains(msg, "已经存在")
}

// wrapAccountNotFound 将 DBM"账号或规则不存在"的报错包装为 ErrAccountNotFound。
// APIGW 未发布接口时也会返回 404 "API not found"，那是调用失败而不是资源已删除，必须排除。
func wrapAccountNotFound(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	if strings.Contains(lower, "api not found") || strings.Contains(lower, "api_not_found") {
		return err
	}
	if strings.Contains(lower, "not found") || strings.Contains(lower, "not exist") ||
		strings.Contains(msg, "不存在") || strings.Contains(msg, "未找到") {
		return fmt.Errorf("%w: %v", ErrAccountNotFound, err)
	}
	return err
}

func newAuthorizeUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return hex.EncodeToString([]byte(strconv.FormatInt(int64(len(b)), 10)))
	}
	return hex.EncodeToString(b)
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func nonNilSourceIPs(in []AuthorizeSourceIP) []AuthorizeSourceIP {
	if in == nil {
		return []AuthorizeSourceIP{}
	}
	return in
}

func firstNonZeroInt(values ...int) int {
	for _, v := range values {
		if v != 0 {
			return v
		}
	}
	return 0
}
