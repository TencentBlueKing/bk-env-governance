package mysqldbm

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/Tencent/bk-env-governance/internal/platformplugin/dbm"
	"github.com/Tencent/bk-env-governance/internal/platformplugin/types"
	pkgplugin "github.com/Tencent/bk-env-governance/pkg/plugin"
)

// accountExecContext 封装账号操作执行所需的集群与请求上下文。
type accountExecContext struct {
	BkBizID     int
	ClusterID   int
	Domain      string
	ClusterType string
	Creator     string
	ComponentID string
}

// accountSpec 是账号子资源配置（SubOp.Spec / Applied），已由 ExpandSubResources 校验并规范化。
type accountSpec struct {
	Name      string                  `json:"name"`
	Password  string                  `json:"password"`
	Grants    []AccountGrant          `json:"grants"`
	SourceIPs []dbm.AuthorizeSourceIP `json:"source_ips"`
}

// accountObserved 是账号子资源的观测状态，由平台在后续执行中经 SubOp.Observed 回传。
type accountObserved struct {
	AccountID int    `json:"account_id"`
	RuleIDs   []int  `json:"rule_ids"`
	Ticket    string `json:"ticket"`
	TicketURL string `json:"ticket_url"`
	Retained  bool   `json:"retained"`
	Message   string `json:"message"`
}

func (o accountObserved) toMap() map[string]any {
	m := map[string]any{}
	if o.AccountID != 0 {
		m[fieldAccountID] = o.AccountID
	}
	if len(o.RuleIDs) > 0 {
		m[fieldRuleIDs] = o.RuleIDs
	}
	if o.Ticket != "" {
		m["ticket"] = o.Ticket
	}
	if o.TicketURL != "" {
		m["ticket_url"] = o.TicketURL
	}
	if o.Retained {
		m["retained"] = true
	}
	if o.Message != "" {
		m["message"] = o.Message
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

// accountOp 是单个账号子资源操作的执行上下文。
type accountOp struct {
	p       *dbmMySQLPlugin
	ac      dbm.AccountClient
	op      pkgplugin.SubOp
	env     accountExecContext
	name    string
	spec    accountSpec
	applied accountSpec
	obs     accountObserved
}

func (p *dbmMySQLPlugin) getAccountClient() (dbm.AccountClient, error) {
	if p.accountClient != nil {
		return p.accountClient, nil
	}
	if ac, ok := p.dbmClient.(dbm.AccountClient); ok && ac != nil {
		return ac, nil
	}
	return nil, fmt.Errorf("dbm account client is not configured")
}

func (p *dbmMySQLPlugin) consoleURL(bkBizID int) string {
	host := p.ticketHost
	if host == "" {
		host = "https://dbm-console"
	}
	if bkBizID > 0 {
		return fmt.Sprintf("%s/bizs/%d/permission/account", host, bkBizID)
	}
	return host
}

// executeAccountSubPlan 按 SubPlan 逐项执行账号子资源操作；单项失败不中断其他项。
// 携带 Ticket 的操作只续查该工单终态，不重复提单；pending 项由平台携带工单号继续轮询。
func (p *dbmMySQLPlugin) executeAccountSubPlan(
	ctx context.Context,
	rawConfig map[string]interface{},
	clusterOut *types.DBMMySQLOutput,
	subPlan []pkgplugin.SubOp,
) []pkgplugin.SubResult {
	execCtx := buildAccountExecContext(rawConfig, clusterOut)
	results := make([]pkgplugin.SubResult, 0, len(subPlan))
	for _, op := range subPlan {
		results = append(results, p.executeAccountOp(ctx, op, execCtx))
	}
	return results
}

func (p *dbmMySQLPlugin) executeAccountOp(
	ctx context.Context,
	op pkgplugin.SubOp,
	execCtx accountExecContext,
) pkgplugin.SubResult {
	x := &accountOp{p: p, op: op, env: execCtx}
	if err := decodeSubMap(op.Observed, &x.obs); err != nil {
		return x.failed(fmt.Sprintf("invalid observed: %v", err))
	}
	if op.SubType != subResourceTypeAccount {
		return x.failed(fmt.Sprintf("unsupported sub_type %q for mysql", op.SubType))
	}
	if err := decodeSubMap(op.Spec, &x.spec); err != nil {
		return x.failed(fmt.Sprintf("invalid spec: %v", err))
	}
	if err := decodeSubMap(op.Applied, &x.applied); err != nil {
		return x.failed(fmt.Sprintf("invalid applied: %v", err))
	}
	x.name = cmp.Or(x.spec.Name, x.applied.Name, strings.TrimPrefix(op.SlotKey, subResourceTypeAccount+"/"))

	ac, err := p.getAccountClient()
	if err != nil {
		return x.failed(err.Error())
	}
	x.ac = ac

	if op.Ticket != "" {
		return x.awaitTicket(ctx, op.Ticket)
	}
	// Observed 中残留的工单号属于已结束的上一次操作
	x.obs.Ticket, x.obs.TicketURL = "", ""
	switch op.Op {
	case pkgplugin.SubOpCreate:
		return x.create(ctx)
	case pkgplugin.SubOpUpdate:
		return x.update(ctx)
	case pkgplugin.SubOpDelete:
		return x.delete(ctx)
	default:
		return x.failed(fmt.Sprintf("unsupported sub-resource operation %q for account", op.Op))
	}
}

// create 创建账号、添加授权规则，配置了访问来源机器时再提交集群授权单据。
// 若业务下已存在非本子资源创建的同名账号，因密码未知拒绝接管。
func (x *accountOp) create(ctx context.Context) pkgplugin.SubResult {
	// 重试时复用 Observed.account_id
	if x.obs.AccountID == 0 {
		accountID, err := x.ac.CreateAccount(ctx, &dbm.CreateAccountParams{
			BkBizID:     x.env.BkBizID,
			User:        x.name,
			Password:    x.spec.Password,
			AccountType: dbm.AccountTypeMySQL,
		}, x.env.Creator)
		if errors.Is(err, dbm.ErrAccountExists) {
			return x.failed(fmt.Sprintf(
				"DBM 业务 %d 下已存在同名账号 %q（非本组件创建），请更换账号名或在 DBM 控制台处理 (%s)",
				x.env.BkBizID, x.name, x.p.consoleURL(x.env.BkBizID),
			))
		}
		if err != nil {
			return x.failed(fmt.Sprintf("failed to create dbm account %q: %v", x.name, err))
		}
		x.obs.AccountID = accountID
	}

	if err := x.addRules(ctx, x.spec.Grants); err != nil {
		return x.failed(err.Error())
	}
	x.refreshRuleIDs(ctx, x.spec.Grants)

	// DBM 不接受空访问源的授权单据：未配置访问来源机器时账号与规则建好即完成
	if len(x.spec.SourceIPs) == 0 {
		return x.done()
	}
	return x.authorize(ctx, x.spec.Grants, x.op.SlotKey)
}

// update 对比 Applied.grants 与 Spec.grants 增删授权规则，并按需补提集群授权单据。
func (x *accountOp) update(ctx context.Context) pkgplugin.SubResult {
	if x.obs.AccountID == 0 {
		return x.failed(fmt.Sprintf("account_id not found for account %q", x.name))
	}
	toDelete, toAdd := diffAccountGrants(x.applied.Grants, x.spec.Grants)

	// 先删除移除的库或权限变化的旧规则
	pendingTicket, err := x.deleteGrants(ctx, toDelete)
	if err != nil {
		return x.failed(err.Error())
	}
	if pendingTicket != "" && len(toAdd) == 0 {
		return x.pending(pendingTicket, "")
	}

	if err := x.addRules(ctx, toAdd); err != nil {
		return x.failed(err.Error())
	}
	x.refreshRuleIDs(ctx, x.spec.Grants)

	// 来源机器有变化时对全部规则重新授权，否则只授权新增/变更的规则；
	// 未配置来源机器时不提单（移除来源机器不会回收 DBM 上已生效的授权）
	grantsToAuthorize := toAdd
	if !slices.Equal(x.applied.SourceIPs, x.spec.SourceIPs) {
		grantsToAuthorize = x.spec.Grants
	}
	if len(x.spec.SourceIPs) == 0 || len(grantsToAuthorize) == 0 {
		return x.done()
	}
	return x.authorize(ctx, grantsToAuthorize, x.op.SlotKey+":update")
}

// delete 回收本子资源创建的账号（凭 Observed.account_id 认定）：
// 先删本集群授权规则再删账号；若仍被其他集群使用则仅回收本集群规则并保留账号。
func (x *accountOp) delete(ctx context.Context) pkgplugin.SubResult {
	if x.obs.AccountID == 0 {
		return x.done()
	}
	rules, err := x.ac.ListAccountRules(ctx, x.env.BkBizID, dbm.AccountTypeMySQL, x.name)
	if errors.Is(err, dbm.ErrAccountNotFound) {
		return x.done()
	}
	if err != nil {
		return x.failed(fmt.Sprintf("failed to list account rules for %q: %v", x.name, err))
	}

	clusterRules, otherRules := x.splitClusterRules(rules)
	for _, rule := range clusterRules {
		ticketID, err := x.deleteRule(ctx, rule)
		if err != nil {
			return x.failed(err.Error())
		}
		if ticketID != "" {
			return x.pending(ticketID, "")
		}
	}

	if len(otherRules) > 0 {
		x.obs.Retained = true
		x.obs.Message = fmt.Sprintf("账号 %s 仍被其他集群使用，仅回收本集群授权，保留账号", x.name)
		return x.done()
	}
	err = x.ac.DeleteAccount(ctx, x.env.BkBizID, x.obs.AccountID, dbm.AccountTypeMySQL, x.env.Creator)
	if err != nil && !errors.Is(err, dbm.ErrAccountNotFound) {
		return x.failed(fmt.Sprintf("删除 DBM 账号 %s 失败: %v；请前往 DBM 控制台处理 (%s)",
			x.name, err, x.p.consoleURL(x.env.BkBizID)))
	}
	return x.done()
}

// awaitTicket 查询单据状态：成功即完成（删除操作继续回收后续规则与账号），失败或终止即失败，其余保持 pending。
func (x *accountOp) awaitTicket(ctx context.Context, ticketID string) pkgplugin.SubResult {
	status, err := x.ac.GetTicketStatus(ctx, ticketID)
	if err != nil {
		// 查询失败不代表单据失败：保持 pending，由平台携带工单号继续轮询
		return x.pending(ticketID, fmt.Sprintf("failed to query dbm ticket %s: %v", ticketID, err))
	}
	switch status.Status {
	case dbm.TicketStatusSucceeded:
		if x.op.Op == pkgplugin.SubOpDelete {
			x.obs.Ticket, x.obs.TicketURL = "", ""
			return x.delete(ctx)
		}
		x.obs.Ticket, x.obs.TicketURL = ticketID, x.p.ticketURL(ticketID)
		return x.done()
	case dbm.TicketStatusFailed, dbm.TicketStatusTerminated:
		x.obs.Ticket, x.obs.TicketURL = ticketID, x.p.ticketURL(ticketID)
		return x.failed(x.p.formatTicketFailureMessage(ticketID, status.Status, status.Message))
	default:
		return x.pending(ticketID, "")
	}
}

// addRules 按 grants 添加授权规则；规则已存在（上次执行残留）按幂等成功处理。
func (x *accountOp) addRules(ctx context.Context, grants []AccountGrant) error {
	for _, g := range grants {
		err := x.ac.AddAccountRule(ctx, &dbm.AddAccountRuleParams{
			BkBizID:     x.env.BkBizID,
			AccountID:   x.obs.AccountID,
			AccessDB:    g.AccessDB,
			AccountType: dbm.AccountTypeMySQL,
			Privilege:   dbm.AccountPrivilege{DML: g.DML, DDL: g.DDL, Glob: g.Glob},
		}, x.env.Creator)
		if err != nil && !errors.Is(err, dbm.ErrAccountRuleExists) {
			return fmt.Errorf("failed to add account rule for %q on db %q: %w", x.name, g.AccessDB, err)
		}
	}
	return nil
}

// refreshRuleIDs 回查 grants 对应的最新 rule_ids；回查失败不阻断，沿用已记录的值。
func (x *accountOp) refreshRuleIDs(ctx context.Context, grants []AccountGrant) {
	rules, err := x.ac.ListAccountRules(ctx, x.env.BkBizID, dbm.AccountTypeMySQL, x.name)
	if err != nil {
		return
	}
	var ids []int
	for _, r := range rules {
		if grantsContainDB(grants, r.AccessDB) {
			ids = append(ids, r.RuleID)
		}
	}
	if len(ids) > 0 {
		x.obs.RuleIDs = ids
	}
}

// deleteGrants 删除 grants 对应库上的已有规则，返回仍在执行的删除单据号。
func (x *accountOp) deleteGrants(ctx context.Context, grants []AccountGrant) (string, error) {
	if len(grants) == 0 {
		return "", nil
	}
	rules, err := x.ac.ListAccountRules(ctx, x.env.BkBizID, dbm.AccountTypeMySQL, x.name)
	if err != nil {
		return "", fmt.Errorf("failed to list account rules for %q: %w", x.name, err)
	}
	var pendingTicket string
	for _, r := range rules {
		if !grantsContainDB(grants, r.AccessDB) {
			continue
		}
		ticketID, err := x.deleteRule(ctx, r)
		if err != nil {
			return "", err
		}
		pendingTicket = cmp.Or(pendingTicket, ticketID)
	}
	return pendingTicket, nil
}

// deleteRule 提交删除规则单据并查询一次状态；返回非空单据号表示单据仍在执行。
func (x *accountOp) deleteRule(ctx context.Context, rule dbm.AccountRule) (string, error) {
	ticketID, err := x.ac.DeleteAccountRuleTicket(ctx, &dbm.DeleteAccountRuleParams{
		BkBizID:         x.env.BkBizID,
		AccountID:       x.obs.AccountID,
		AccountType:     dbm.AccountTypeMySQL,
		RuleID:          rule.RuleID,
		LastAccountRule: rule,
	}, x.env.Creator)
	if errors.Is(err, dbm.ErrAccountNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("删除 DBM 账号 %s 授权规则(%s)失败: %v；请前往 DBM 控制台处理 (%s)",
			x.name, rule.AccessDB, err, x.p.consoleURL(x.env.BkBizID))
	}
	if ticketID == "" {
		return "", nil
	}
	status, err := x.ac.GetTicketStatus(ctx, ticketID)
	if err != nil {
		return ticketID, nil
	}
	switch status.Status {
	case dbm.TicketStatusSucceeded:
		return "", nil
	case dbm.TicketStatusFailed, dbm.TicketStatusTerminated:
		return "", errors.New(x.p.formatTicketFailureMessage(ticketID, status.Status, status.Message))
	default:
		return ticketID, nil
	}
}

// splitClusterRules 区分本集群的授权规则（命中 Observed.rule_ids 或 Applied.grants）与其他集群在用的规则；
// 两者均未记录时，本账号下的规则全部视为本集群规则。
func (x *accountOp) splitClusterRules(rules []dbm.AccountRule) (clusterRules, otherRules []dbm.AccountRule) {
	claimAll := len(x.obs.RuleIDs) == 0 && len(x.applied.Grants) == 0
	for _, r := range rules {
		switch {
		case r.AccountID != 0 && r.AccountID != x.obs.AccountID:
			continue
		case claimAll || slices.Contains(x.obs.RuleIDs, r.RuleID) || grantsContainDB(x.applied.Grants, r.AccessDB):
			clusterRules = append(clusterRules, r)
		default:
			otherRules = append(otherRules, r)
		}
	}
	return clusterRules, otherRules
}

// authorize 预检并提交本集群机器授权单据，随后查询一次单据状态。
func (x *accountOp) authorize(ctx context.Context, grants []AccountGrant, slotKey string) pkgplugin.SubResult {
	accessDBs := make([]string, 0, len(grants))
	privileges := make([]dbm.AuthorizePrivilege, 0, len(grants))
	for _, g := range grants {
		accessDBs = append(accessDBs, g.AccessDB)
		privileges = append(privileges, dbm.AuthorizePrivilege{
			User:     x.name,
			AccessDB: g.AccessDB,
			Priv:     joinGrantPrivileges(g),
		})
	}
	var targetInstances []string
	if x.env.Domain != "" {
		targetInstances = []string{x.env.Domain}
	}
	var clusterIDs []int
	if x.env.ClusterID > 0 {
		clusterIDs = []int{x.env.ClusterID}
	}

	preCheck, err := x.ac.PreCheckAuthorizeRules(ctx, &dbm.AuthorizePreCheckParams{
		BkBizID:         x.env.BkBizID,
		User:            x.name,
		AccessDBs:       accessDBs,
		SourceIPs:       x.spec.SourceIPs,
		TargetInstances: targetInstances,
		ClusterType:     x.env.ClusterType,
	}, x.env.Creator)
	if err != nil {
		return x.failed(fmt.Sprintf("failed to pre-check dbm authorize rules for %q: %v", x.name, err))
	}
	if !preCheck.PreCheck {
		return x.failed(fmt.Sprintf("dbm authorize pre-check rejected for %q: %s", x.name, preCheck.Message))
	}

	idempotencyKey := ""
	if x.env.ComponentID != "" {
		idempotencyKey = x.env.ComponentID + ":" + slotKey
	}
	ticketID, err := x.ac.AuthorizeRulesTicket(ctx, &dbm.AuthorizeRulesParams{
		BkBizID:           x.env.BkBizID,
		AccountID:         x.obs.AccountID,
		User:              x.name,
		AccessDBs:         accessDBs,
		Privileges:        privileges,
		SourceIPs:         x.spec.SourceIPs,
		TargetInstances:   targetInstances,
		ClusterIDs:        clusterIDs,
		ClusterType:       x.env.ClusterType,
		AuthorizeUID:      preCheck.AuthorizeUID,
		IgnoreDuplication: true,
		IdempotencyKey:    idempotencyKey,
	}, x.env.Creator)
	if err != nil {
		return x.failed(fmt.Sprintf("failed to submit dbm authorize ticket for %q: %v", x.name, err))
	}
	return x.awaitTicket(ctx, ticketID)
}

func (x *accountOp) result(state, errMsg string) pkgplugin.SubResult {
	r := pkgplugin.SubResult{
		SubType:  x.op.SubType,
		SlotKey:  x.op.SlotKey,
		Op:       x.op.Op,
		State:    state,
		Observed: x.obs.toMap(),
		Error:    errMsg,
	}
	if state != pkgplugin.SubStateDone {
		r.Ticket = x.obs.Ticket
	}
	return r
}

// done 返回完成结果；非删除操作同时发布 user/password 输出。
func (x *accountOp) done() pkgplugin.SubResult {
	r := x.result(pkgplugin.SubStateDone, "")
	if x.op.Op != pkgplugin.SubOpDelete {
		r.Outputs = map[string]any{fieldUser: x.name}
		if password := cmp.Or(x.spec.Password, x.applied.Password); password != "" {
			r.Outputs[fieldPassword] = password
		}
	}
	return r
}

func (x *accountOp) pending(ticketID, errMsg string) pkgplugin.SubResult {
	x.obs.Ticket, x.obs.TicketURL = ticketID, x.p.ticketURL(ticketID)
	return x.result(pkgplugin.SubStatePending, errMsg)
}

func (x *accountOp) failed(errMsg string) pkgplugin.SubResult {
	return x.result(pkgplugin.SubStateFailed, errMsg)
}

func diffAccountGrants(applied, desired []AccountGrant) (toDelete, toAdd []AccountGrant) {
	appliedByDB := make(map[string]AccountGrant, len(applied))
	for _, g := range applied {
		appliedByDB[g.AccessDB] = g
	}
	desiredByDB := make(map[string]AccountGrant, len(desired))
	for _, g := range desired {
		desiredByDB[g.AccessDB] = g
	}

	for _, oldGrant := range applied {
		newGrant, exists := desiredByDB[oldGrant.AccessDB]
		if !exists || !grantsEqual(oldGrant, newGrant) {
			toDelete = append(toDelete, oldGrant)
		}
	}
	for _, newGrant := range desired {
		oldGrant, exists := appliedByDB[newGrant.AccessDB]
		if !exists || !grantsEqual(oldGrant, newGrant) {
			toAdd = append(toAdd, newGrant)
		}
	}
	return toDelete, toAdd
}

func grantsEqual(a, b AccountGrant) bool {
	return a.AccessDB == b.AccessDB &&
		slices.Equal(a.DML, b.DML) &&
		slices.Equal(a.DDL, b.DDL) &&
		slices.Equal(a.Glob, b.Glob)
}

func grantsContainDB(grants []AccountGrant, accessDB string) bool {
	return slices.ContainsFunc(grants, func(g AccountGrant) bool { return g.AccessDB == accessDB })
}

func (p *dbmMySQLPlugin) formatTicketFailureMessage(ticketID, status, reason string) string {
	msg := fmt.Sprintf("DBM 授权单据 %s 状态为 %s", ticketID, status)
	if strings.TrimSpace(reason) != "" {
		msg = fmt.Sprintf("%s: %s", msg, reason)
	}
	if tURL := p.ticketURL(ticketID); tURL != "" {
		msg = fmt.Sprintf("%s (ticket: %s)", msg, tURL)
	}
	return msg
}

func joinGrantPrivileges(g AccountGrant) string {
	var all []string
	all = append(all, g.DML...)
	all = append(all, g.DDL...)
	all = append(all, g.Glob...)
	return strings.Join(all, ",")
}

// decodeSubMap 将平台回传的子资源 map 解码为结构体；空 map 保持零值。
func decodeSubMap(m map[string]any, dst any) error {
	if len(m) == 0 {
		return nil
	}
	return types.ParseConfig(m, dst)
}

func anyToInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(n))
		return i
	default:
		return 0
	}
}

func buildAccountExecContext(rawConfig map[string]interface{}, clusterOut *types.DBMMySQLOutput) accountExecContext {
	execCtx := accountExecContext{
		BkBizID:     anyToInt(rawConfig["bk_biz_id"]),
		Creator:     extractCreator(rawConfig),
		ClusterType: string(dbm.ClusterTypeTenDBHA),
	}
	execCtx.ComponentID, _ = rawConfig["component_id"].(string)
	if clusterType, _ := rawConfig["cluster_type"].(string); clusterType != "" {
		execCtx.ClusterType = clusterType
	} else if mode, _ := rawConfig["deployment_mode"].(string); mode != "" {
		execCtx.ClusterType = string(mysqlClusterType(mode))
	}
	if clusterOut != nil {
		execCtx.BkBizID = cmp.Or(clusterOut.BkBizID, execCtx.BkBizID)
		execCtx.ClusterID = anyToInt(clusterOut.ClusterID)
		execCtx.Domain = clusterOut.Domain
	}
	return execCtx
}
