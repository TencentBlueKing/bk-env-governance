// Package setup provides environment bootstrap helpers for E2E tests.
package setup

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	currentMockDBMServerMu sync.RWMutex
	currentMockDBMServer   *MockDBMServer
)

type mockDBMResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Result  bool        `json:"result"`
	Data    interface{} `json:"data,omitempty"`
}

// MockDBMServer mocks the DBM HTTP API used by E2E tests.
type MockDBMServer struct {
	Server *httptest.Server

	mu            sync.RWMutex
	nextTicketID  atomic.Int64
	nextClusterID atomic.Int64
	nextAccountID atomic.Int64
	nextRuleID    atomic.Int64
	tickets       map[string]*mockDBMTicket
	clusters      map[string]*mockDBMCluster
	accountsByID  map[int]*mockDBMAccount
	accountsByKey map[string]*mockDBMAccount

	ticketStatusOverride map[string]string
	ticketDelay          map[string]time.Duration
	getTicketCallCount   map[string]int
	// authorizeRunningPolls 让每张机器授权单据的前 N 次状态查询返回 RUNNING，模拟真实 DBM 的异步处理
	authorizeRunningPolls int
	// authorizeSourceIPs 按账号记录每张机器授权单据携带的来源 IP，用于断言提单内容
	authorizeSourceIPs map[string][][]string
	dockerReachable    bool
}

type mockDBMTicket struct {
	ticketID   int
	bkBizID    int
	ticketType string
	domainKey  string
	clusterID  int
	createdAt  time.Time
}

type mockDBMCluster struct {
	id          int
	domainKey   string
	domain      string
	port        int
	bkBizID     int
	dbModuleID  int
	status      string
	clusterType string
}

type mockDBMAccount struct {
	id       int
	bkBizID  int
	user     string
	password string
	rules    []mockDBMAccountRule
}

type mockDBMAccountRule struct {
	ruleID   int
	accessDB string
	priv     string
}

// NewMockDBMServer creates a mock DBM server for tests that need direct control.
func NewMockDBMServer() *MockDBMServer {
	return newMockDBMServer(false)
}

// NewCurrentMockDBMServer creates a mock DBM server and registers it for the current E2E workflow.
func NewCurrentMockDBMServer() *MockDBMServer {
	return newMockDBMServer(true)
}

func newMockDBMServer(registerAsCurrent bool) *MockDBMServer {
	m := &MockDBMServer{
		tickets:              make(map[string]*mockDBMTicket),
		clusters:             make(map[string]*mockDBMCluster),
		accountsByID:         make(map[int]*mockDBMAccount),
		accountsByKey:        make(map[string]*mockDBMAccount),
		ticketStatusOverride: make(map[string]string),
		ticketDelay:          make(map[string]time.Duration),
		getTicketCallCount:   make(map[string]int),
		authorizeSourceIPs:   make(map[string][][]string),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /tickets/", m.handleCreateTicket)
	mux.HandleFunc("GET /tickets/", m.handleGetTicket)
	mux.HandleFunc("GET /dbbase/filter_clusters/", m.handleFilterClusters)
	mux.HandleFunc("POST /mysql/bizs/{bk_biz_id}/permission/account/create_account/", m.handleCreateAccount)
	mux.HandleFunc("POST /mysql/bizs/{bk_biz_id}/permission/account/add_account_rule/", m.handleAddAccountRule)
	mux.HandleFunc("GET /mysql/bizs/{bk_biz_id}/permission/account/list_account_rules/", m.handleListAccountRules)
	mux.HandleFunc("POST /mysql/bizs/{bk_biz_id}/permission/account/delete_account/", m.handleDeleteAccount)
	mux.HandleFunc("POST /mysql/bizs/{bk_biz_id}/permission/authorize/pre_check_rules/", m.handlePreCheckAuthorizeRules)

	ln, err := listenAllInterfaces()
	if err != nil {
		m.Server = httptest.NewServer(mux)
		return m
	}

	srv := &httptest.Server{
		Listener: ln,
		Config:   &http.Server{Handler: mux},
	}
	srv.Start()
	m.Server = srv
	m.dockerReachable = true

	if registerAsCurrent {
		currentMockDBMServerMu.Lock()
		currentMockDBMServer = m
		currentMockDBMServerMu.Unlock()
	}

	return m
}

// URL returns a loopback base URL for HTTP clients.
func (m *MockDBMServer) URL() string {
	return loopbackURL(m.Server.URL)
}

// DockerReachable reports whether the server successfully bound to 0.0.0.0 for docker access.
func (m *MockDBMServer) DockerReachable() bool {
	return m.dockerReachable
}

// CurrentMockDBMServer returns the currently active E2E mock DBM server, if any.
func CurrentMockDBMServer() *MockDBMServer {
	currentMockDBMServerMu.RLock()
	defer currentMockDBMServerMu.RUnlock()
	return currentMockDBMServer
}

// Close shuts down the mock server.
func (m *MockDBMServer) Close() {
	if m.Server != nil {
		m.Server.Close()
	}

	currentMockDBMServerMu.Lock()
	if currentMockDBMServer == m {
		currentMockDBMServer = nil
	}
	currentMockDBMServerMu.Unlock()
}

// SetTicketStatus overrides the status returned by GET /tickets/{id}/.
func (m *MockDBMServer) SetTicketStatus(ticketID, status string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if status == "" {
		delete(m.ticketStatusOverride, ticketID)
		return
	}
	m.ticketStatusOverride[ticketID] = strings.ToUpper(strings.TrimSpace(status))
}

// SetTicketDelay keeps a ticket in RUNNING state for the provided duration.
func (m *MockDBMServer) SetTicketDelay(ticketID string, delay time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if delay <= 0 {
		delete(m.ticketDelay, ticketID)
		return
	}
	m.ticketDelay[ticketID] = delay
}

// SetAuthorizeRunningPolls keeps every MYSQL_AUTHORIZE_RULES ticket RUNNING for its first n status queries.
func (m *MockDBMServer) SetAuthorizeRunningPolls(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.authorizeRunningPolls = n
}

// AuthorizeTicketSourceIPs 返回某账号每张机器授权单据携带的来源 IP，按提单顺序排列；未提单时为空。
func (m *MockDBMServer) AuthorizeTicketSourceIPs(user string) [][]string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return append([][]string(nil), m.authorizeSourceIPs[user]...)
}

// AccountPassword returns the password DBM received when the account was created; empty when absent.
func (m *MockDBMServer) AccountPassword(bkBizID int, user string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if account, ok := m.accountsByKey[fmt.Sprintf("%d:%s", bkBizID, user)]; ok {
		return account.password
	}
	return ""
}

// GetTicketCallCount returns the number of times the ticket status endpoint has been polled.
func (m *MockDBMServer) GetTicketCallCount(ticketID string) int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.getTicketCallCount[ticketID]
}

// GetClusterByTicketID returns the cluster associated with the given ticket, if any.
func (m *MockDBMServer) GetClusterByTicketID(ticketID string) *mockDBMCluster {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ticket, ok := m.tickets[ticketID]
	if !ok || ticket.clusterID == 0 {
		return nil
	}

	cluster, ok := m.clusters[strconv.Itoa(ticket.clusterID)]
	if !ok || cluster == nil {
		return nil
	}

	clusterCopy := *cluster
	return &clusterCopy
}

// SeedImportedCluster creates a mock cluster owned by the given business and returns its
// cluster ID, for imported-scenario tests that reference the cluster by cluster_id.
func (m *MockDBMServer) SeedImportedCluster(bkBizID int, domainKey, clusterType string, port int) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	clusterID := int(m.nextClusterID.Add(1))
	cluster := &mockDBMCluster{
		id:          clusterID,
		domainKey:   domainKey,
		domain:      fmt.Sprintf("%s.db.mock.local", domainKey),
		port:        port,
		bkBizID:     bkBizID,
		dbModuleID:  16,
		status:      "running",
		clusterType: clusterType,
	}
	m.clusters[strconv.Itoa(clusterID)] = cluster
	if domainKey != "" {
		m.clusters["domain:"+domainKey] = cluster
	}
	return strconv.Itoa(clusterID)
}

// SeedManagedTicket creates a mock managed DBM ticket for tests.
// When createCluster is false, the ticket exists but no cluster is published yet.
func (m *MockDBMServer) SeedManagedTicket(ticketType string, bkBizID int, domainKey string, createCluster bool) string {
	ticketID := int(m.nextTicketID.Add(1))

	var (
		clusterID   int
		clusterType string
		port        = 30000
	)

	switch ticketType {
	case "REDIS_CLUSTER_APPLY", "REDIS_INS_APPLY":
		port = 50000
	case "KAFKA_APPLY":
		port = 9200
		clusterType = "kafka"
	case "ES_APPLY":
		port = 9200
		clusterType = "es"
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if createCluster {
		clusterID = int(m.nextClusterID.Add(1))
		cluster := &mockDBMCluster{
			id:          clusterID,
			domainKey:   domainKey,
			domain:      fmt.Sprintf("%s.db.mock.local", domainKey),
			port:        port,
			bkBizID:     bkBizID,
			dbModuleID:  16,
			status:      "running",
			clusterType: clusterType,
		}
		m.clusters[strconv.Itoa(clusterID)] = cluster
		if domainKey != "" {
			m.clusters["domain:"+domainKey] = cluster
		}
	}

	m.tickets[strconv.Itoa(ticketID)] = &mockDBMTicket{
		ticketID:   ticketID,
		bkBizID:    bkBizID,
		ticketType: ticketType,
		domainKey:  domainKey,
		clusterID:  clusterID,
		createdAt:  time.Now(),
	}

	return strconv.Itoa(ticketID)
}

func (m *MockDBMServer) handleCreateTicket(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDBMError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	ticketType, _ := body["ticket_type"].(string)
	bkBizID := jsonInt(body, "bk_biz_id")
	ticketID := int(m.nextTicketID.Add(1))

	isMySQL := strings.HasPrefix(ticketType, "MYSQL_")
	isRedis := strings.HasPrefix(ticketType, "REDIS_")
	isKafka := strings.HasPrefix(ticketType, "KAFKA_")
	isES := strings.HasPrefix(ticketType, "ES_")
	isApply := strings.HasSuffix(ticketType, "_APPLY")

	if (isMySQL || isRedis || isKafka || isES) && isApply {
		details, _ := body["details"].(map[string]any)
		var domainKey string
		var clusterType string

		if isMySQL {
			if details != nil {
				if domains, ok := details["domains"].([]any); ok && len(domains) > 0 {
					if d, ok := domains[0].(map[string]any); ok {
						domainKey, _ = d["key"].(string)
					}
				}
			}
		} else if details != nil {
			domainKey, _ = details["cluster_name"].(string)
			if domainKey == "" {
				if infos, ok := details["infos"].([]any); ok && len(infos) > 0 {
					if info, ok := infos[0].(map[string]any); ok {
						domainKey, _ = info["cluster_name"].(string)
					}
				}
			}
			clusterType, _ = details["cluster_type"].(string)
		}

		port := 30000
		if strings.HasPrefix(ticketType, "REDIS_") {
			port = 50000
		} else if strings.HasPrefix(ticketType, "KAFKA_") {
			port = 9200
			clusterType = "kafka"
		} else if strings.HasPrefix(ticketType, "ES_") {
			port = 9200
			clusterType = "es"
		}

		clusterID := int(m.nextClusterID.Add(1))
		dbModuleID := jsonInt(details, "db_module_id")
		if dbModuleID == 0 {
			dbModuleID = 16
		}
		cluster := &mockDBMCluster{
			id:          clusterID,
			domainKey:   domainKey,
			domain:      fmt.Sprintf("%s.db.mock.local", domainKey),
			port:        port,
			bkBizID:     bkBizID,
			dbModuleID:  dbModuleID,
			status:      "running",
			clusterType: clusterType,
		}

		m.mu.Lock()
		m.tickets[strconv.Itoa(ticketID)] = &mockDBMTicket{
			ticketID:   ticketID,
			bkBizID:    bkBizID,
			ticketType: ticketType,
			domainKey:  domainKey,
			clusterID:  clusterID,
			createdAt:  time.Now(),
		}
		m.clusters[strconv.Itoa(clusterID)] = cluster
		if domainKey != "" {
			m.clusters["domain:"+domainKey] = cluster
		}
		m.mu.Unlock()
	} else {
		details, _ := body["details"].(map[string]any)
		clusterID := jsonInt(details, "cluster_id")
		if clusterID == 0 && details != nil {
			if ids, ok := details["cluster_ids"].([]any); ok && len(ids) > 0 {
				if f, ok := ids[0].(float64); ok {
					clusterID = int(f)
				}
			}
		}
		m.mu.Lock()
		m.tickets[strconv.Itoa(ticketID)] = &mockDBMTicket{
			ticketID:   ticketID,
			bkBizID:    bkBizID,
			ticketType: ticketType,
			createdAt:  time.Now(),
		}
		if ticketType == "MYSQL_AUTHORIZE_RULES" && details != nil {
			authorizeData, _ := details["authorize_data"].(map[string]any)
			user, _ := authorizeData["user"].(string)
			var ips []string
			if rawIPs, ok := authorizeData["source_ips"].([]any); ok {
				for _, raw := range rawIPs {
					if item, ok := raw.(map[string]any); ok {
						if ip, _ := item["ip"].(string); ip != "" {
							ips = append(ips, ip)
						}
					}
				}
			}
			m.authorizeSourceIPs[user] = append(m.authorizeSourceIPs[user], ips)
			// 真实 DBM 对空访问源的授权单据在执行阶段参数检查失败
			if len(ips) == 0 {
				m.ticketStatusOverride[strconv.Itoa(ticketID)] = "FAILED"
			}
		}
		if ticketType == "MYSQL_ACCOUNT_RULE_CHANGE" && details != nil {
			action, _ := details["action"].(string)
			accountID := jsonInt(details, "account_id")
			ruleID := jsonInt(details, "rule_id")
			if action == "delete" && accountID > 0 && ruleID > 0 {
				if acc, ok := m.accountsByID[accountID]; ok {
					filtered := acc.rules[:0]
					for _, r := range acc.rules {
						if r.ruleID != ruleID {
							filtered = append(filtered, r)
						}
					}
					acc.rules = filtered
				}
			}
		}
		if clusterID > 0 {
			clusterKey := strconv.Itoa(clusterID)
			if cluster, ok := m.clusters[clusterKey]; ok {
				switch {
				case strings.HasSuffix(ticketType, "_DISABLE"):
					cluster.status = "offline"
				case strings.HasSuffix(ticketType, "_DESTROY"):
					delete(m.clusters, clusterKey)
					if cluster.domainKey != "" {
						delete(m.clusters, "domain:"+cluster.domainKey)
					}
				}
			}
		}
		m.mu.Unlock()
	}

	writeDBMSuccess(w, map[string]any{"id": ticketID})
}

func (m *MockDBMServer) handleGetTicket(w http.ResponseWriter, r *http.Request) {
	parts := splitPath(r.URL.Path)
	if len(parts) < 2 {
		writeDBMError(w, http.StatusBadRequest, "missing ticket id")
		return
	}
	ticketIDStr := parts[1]

	m.mu.Lock()
	ticket, ok := m.tickets[ticketIDStr]
	if ok {
		m.getTicketCallCount[ticketIDStr]++
	}
	statusOverride := m.ticketStatusOverride[ticketIDStr]
	delay := m.ticketDelay[ticketIDStr]
	authorizeRunning := ok && ticket.ticketType == "MYSQL_AUTHORIZE_RULES" &&
		m.getTicketCallCount[ticketIDStr] <= m.authorizeRunningPolls
	m.mu.Unlock()

	if !ok {
		writeDBMError(w, http.StatusNotFound, "ticket not found")
		return
	}

	status := "SUCCEEDED"
	if statusOverride != "" {
		status = statusOverride
	} else if authorizeRunning || (delay > 0 && time.Since(ticket.createdAt) < delay) {
		status = "RUNNING"
	}

	writeDBMSuccess(w, map[string]any{
		"id":             ticket.ticketID,
		"status":         status,
		"status_display": mockTicketStatusDisplay(status),
	})
}

func (m *MockDBMServer) handleFilterClusters(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	clusterIDs := q.Get("cluster_ids")
	bkBizIDStr := q.Get("bk_biz_id")

	m.mu.RLock()
	defer m.mu.RUnlock()

	var results []map[string]any

	if clusterIDs != "" {
		if cluster, ok := m.clusters[clusterIDs]; ok {
			results = append(results, clusterToJSON(cluster))
		}
	} else if bkBizIDStr != "" {
		bkBizID, _ := strconv.Atoi(bkBizIDStr)
		for key, cluster := range m.clusters {
			if strings.HasPrefix(key, "domain:") {
				continue
			}
			if cluster.bkBizID == bkBizID {
				results = append(results, clusterToJSON(cluster))
			}
		}
	}

	writeDBMListSuccess(w, results)
}

func (m *MockDBMServer) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	bkBizID, _ := strconv.Atoi(r.PathValue("bk_biz_id"))
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDBMError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	user, _ := body["user"].(string)
	password, _ := body["password"].(string)
	key := fmt.Sprintf("%d:%s", bkBizID, user)

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.accountsByKey[key]; exists {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(mockDBMResponse{
			Code:    1,
			Message: fmt.Sprintf("account %s already exists", user),
			Result:  false,
		})
		return
	}

	accountID := int(m.nextAccountID.Add(1))
	account := &mockDBMAccount{id: accountID, bkBizID: bkBizID, user: user, password: password}
	m.accountsByKey[key] = account
	m.accountsByID[accountID] = account

	writeDBMSuccess(w, map[string]any{"id": accountID})
}

func (m *MockDBMServer) handleAddAccountRule(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDBMError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	accountID := jsonInt(body, "account_id")
	accessDB, _ := body["access_db"].(string)

	m.mu.Lock()
	defer m.mu.Unlock()

	account, ok := m.accountsByID[accountID]
	if !ok {
		writeDBMError(w, http.StatusNotFound, "account not found")
		return
	}
	ruleID := int(m.nextRuleID.Add(1))
	account.rules = append(account.rules, mockDBMAccountRule{
		ruleID:   ruleID,
		accessDB: accessDB,
		priv:     "select,insert,update,delete",
	})

	writeDBMSuccess(w, map[string]any{})
}

func (m *MockDBMServer) handleListAccountRules(w http.ResponseWriter, r *http.Request) {
	bkBizID, _ := strconv.Atoi(r.PathValue("bk_biz_id"))
	user := r.URL.Query().Get("user")
	key := fmt.Sprintf("%d:%s", bkBizID, user)

	m.mu.RLock()
	defer m.mu.RUnlock()

	account, ok := m.accountsByKey[key]
	if !ok {
		writeDBMSuccess(w, map[string]any{"count": 0, "items": []map[string]any{}})
		return
	}

	rules := make([]map[string]any, 0, len(account.rules))
	for _, rule := range account.rules {
		rules = append(rules, map[string]any{
			"account_id":  account.id,
			"bk_biz_id":   account.bkBizID,
			"rule_id":     rule.ruleID,
			"access_db":   rule.accessDB,
			"privilege":   rule.priv,
			"priv_ticket": map[string]any{},
		})
	}

	// 真实 DBM list_account_rules 外层字段为 "results"。
	writeDBMSuccess(w, map[string]any{
		"count": 1,
		"results": []map[string]any{
			{
				"account": map[string]any{
					"bk_biz_id":  account.bkBizID,
					"user":       account.user,
					"account_id": account.id,
				},
				"rules": rules,
			},
		},
	})
}

func (m *MockDBMServer) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDBMError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	accountID := jsonInt(body, "account_id")

	m.mu.Lock()
	defer m.mu.Unlock()

	if account, ok := m.accountsByID[accountID]; ok {
		delete(m.accountsByID, accountID)
		delete(m.accountsByKey, fmt.Sprintf("%d:%s", account.bkBizID, account.user))
	}

	writeDBMSuccess(w, map[string]any{})
}

func (m *MockDBMServer) handlePreCheckAuthorizeRules(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeDBMError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	writeDBMSuccess(w, map[string]any{
		"pre_check":     true,
		"message":       "ok",
		"authorize_uid": fmt.Sprintf("uid-%d", m.nextTicketID.Add(1)),
	})
}

func clusterToJSON(c *mockDBMCluster) map[string]any {
	ct := c.clusterType
	if ct == "" {
		ct = "tendbha"
	}
	dbModuleID := c.dbModuleID
	if dbModuleID == 0 {
		dbModuleID = 16
	}
	return map[string]any{
		"id":                  c.id,
		"status":              c.status,
		"phase":               "online",
		"cluster_name":        c.domainKey,
		"db_module_id":        dbModuleID,
		"cluster_access_port": c.port,
		"master_domain":       c.domain,
		"slave_domain":        "",
		"bk_biz_id":           c.bkBizID,
		"major_version":       "8.0",
		"create_at":           "2026-01-01T00:00:00Z",
		"cluster_type":        ct,
		"cluster_entry":       []map[string]any{{"entry": c.domain, "role": "master_entry"}},
	}
}

func mockTicketStatusDisplay(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "RUNNING":
		return "执行中"
	case "FAILED":
		return "执行失败"
	case "REVOKED", "TERMINATED":
		return "已终止"
	default:
		return "执行成功"
	}
}

func writeDBMSuccess(w http.ResponseWriter, data map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(mockDBMResponse{
		Code:    0,
		Message: "ok",
		Result:  true,
		Data:    data,
	})
}

func writeDBMListSuccess(w http.ResponseWriter, data []map[string]any) {
	if data == nil {
		data = []map[string]any{}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(mockDBMResponse{
		Code:    0,
		Message: "ok",
		Result:  true,
		Data:    data,
	})
}

func writeDBMError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(mockDBMResponse{
		Code:    status,
		Message: message,
		Result:  false,
	})
}

func jsonInt(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	}
	return 0
}

func splitPath(path string) []string {
	var parts []string
	for _, p := range split(path, '/') {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

func split(s string, sep byte) []string {
	var result []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == sep {
			if i > start {
				result = append(result, s[start:i])
			}
			start = i + 1
		}
	}
	if start < len(s) {
		result = append(result, s[start:])
	}
	return result
}
