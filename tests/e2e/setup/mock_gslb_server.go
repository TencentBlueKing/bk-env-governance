// Package setup 提供 E2E 用 Mock GSLB HTTP 服务：get/add/mod/delete_domain + autorun_idc_by_ip。
package setup

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	currentMockGSLBServerMu sync.RWMutex
	currentMockGSLBServer   *MockGSLBServer
)

const (
	mockGSLBResultOK       = 0
	mockGSLBResultNotFound = 16
	mockGSLBPathPrefix     = "/cgi-bin/gslb4"
)

// MockGSLBDomain 表示 mock 侧一条 GSLB 域名配置。
type MockGSLBDomain struct {
	UDomainID   int           `json:"uDomainID"`
	SDomainName string        `json:"sDomainName"`
	UZoneID     int           `json:"uZoneID"`
	SZoneName   string        `json:"sZoneName"`
	UTTL        int           `json:"uTTL"`
	SCountry    string        `json:"sCountry"`
	SISP        string        `json:"sISP"`
	SComment    string        `json:"sComment"`
	Idc         []MockGSLBIdc `json:"Idc"`
	RR          []MockGSLBRR  `json:"RR"`
}

// MockGSLBIdc IDC 配置。
type MockGSLBIdc struct {
	UIdcId   int    `json:"uIdcId"`
	UIdcFlag int    `json:"uIdcFlag"`
	SIPList  string `json:"sIPList"`
}

// MockGSLBRR RR 记录。
type MockGSLBRR struct {
	UCountry     int    `json:"uCountry"`
	UISP         int    `json:"uISP"`
	UProvince    int    `json:"uProvince"`
	UTTL         int    `json:"uTTL"`
	UType        int    `json:"uType"`
	SLocalDns    string `json:"sLocalDns"`
	SMasterIDCID string `json:"sMasterIDCID"`
	SMasterList  string `json:"sMasterList"`
	SSlaveIDCID  string `json:"sSlaveIDCID"`
	SSlaveList   string `json:"sSlaveList"`
	UFlag        int    `json:"uFlag"`
}

// MockGSLBServer mocks the GSLB HTTP API used by E2E tests.
type MockGSLBServer struct {
	Server *httptest.Server

	mu                sync.RWMutex
	domains           map[string]*MockGSLBDomain
	nextDomainID      atomic.Int64
	deleteDomainCalls atomic.Int64
	dockerReachable   bool
}

// NewMockGSLBServer 创建监听 0.0.0.0:0 的 Mock GSLB 服务。
func NewMockGSLBServer() *MockGSLBServer {
	return newMockGSLBServer(false)
}

// NewCurrentMockGSLBServer 创建并注册为当前 E2E 工作流的 Mock GSLB。
func NewCurrentMockGSLBServer() *MockGSLBServer {
	return newMockGSLBServer(true)
}

func newMockGSLBServer(registerAsCurrent bool) *MockGSLBServer {
	m := &MockGSLBServer{
		domains: make(map[string]*MockGSLBDomain),
	}
	m.nextDomainID.Store(2000)

	mux := http.NewServeMux()
	mux.HandleFunc("POST "+mockGSLBPathPrefix+"/get_domain_conf", m.withNSysID(m.handleGetDomainConf))
	mux.HandleFunc("POST "+mockGSLBPathPrefix+"/add_domain", m.withNSysID(m.handleAddDomain))
	mux.HandleFunc("POST "+mockGSLBPathPrefix+"/mod_domain", m.withNSysID(m.handleModDomain))
	mux.HandleFunc("POST "+mockGSLBPathPrefix+"/delete_domain", m.withNSysID(m.handleDeleteDomain))
	// autorun_idc_by_ip：禁止断言 nSysId（AC-T04）
	mux.HandleFunc("POST "+mockGSLBPathPrefix+"/autorun_idc_by_ip", m.handleAutorunIdcByIP)

	ln, err := listenAllInterfaces()
	if err != nil {
		m.Server = httptest.NewServer(mux)
		if registerAsCurrent {
			currentMockGSLBServerMu.Lock()
			currentMockGSLBServer = m
			currentMockGSLBServerMu.Unlock()
		}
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
		currentMockGSLBServerMu.Lock()
		currentMockGSLBServer = m
		currentMockGSLBServerMu.Unlock()
	}
	return m
}

// CurrentMockGSLBServer 返回当前 E2E 活跃的 Mock GSLB（若有）。
func CurrentMockGSLBServer() *MockGSLBServer {
	currentMockGSLBServerMu.RLock()
	defer currentMockGSLBServerMu.RUnlock()
	return currentMockGSLBServer
}

// URL 返回主机侧可拨号的 loopback base URL。
func (m *MockGSLBServer) URL() string {
	return loopbackURL(m.Server.URL)
}

// DockerReachable 报告是否成功绑定 0.0.0.0。
func (m *MockGSLBServer) DockerReachable() bool {
	return m.dockerReachable
}

// Close 关闭 mock 服务。
func (m *MockGSLBServer) Close() {
	if m.Server != nil {
		m.Server.Close()
	}
	currentMockGSLBServerMu.Lock()
	if currentMockGSLBServer == m {
		currentMockGSLBServer = nil
	}
	currentMockGSLBServerMu.Unlock()
}

// SeedDomain 预置一条 GSLB 域名。
func (m *MockGSLBServer) SeedDomain(d MockGSLBDomain) {
	m.mu.Lock()
	defer m.mu.Unlock()

	name := ensureGSLBTrailingDot(d.SDomainName)
	d.SDomainName = name
	if d.UDomainID == 0 {
		d.UDomainID = int(m.nextDomainID.Add(1))
	}
	if d.SZoneName != "" {
		d.SZoneName = ensureGSLBTrailingDot(d.SZoneName)
	}
	if d.SCountry == "" {
		d.SCountry = "1"
	}
	if d.SISP == "" {
		d.SISP = "0-0"
	}
	if d.UTTL == 0 {
		d.UTTL = 600
	}
	m.domains[name] = &d
}

// SeedEmptyDomain 预置 RR/IDC 为空的域名（AC-008 空解析仍就绪）。
func (m *MockGSLBServer) SeedEmptyDomain(domainName string) {
	m.SeedDomain(MockGSLBDomain{
		SDomainName: domainName,
		UZoneID:     447,
		SZoneName:   "example.com.",
		UTTL:        600,
		Idc:         nil,
		RR:          nil,
	})
}

// DomainExists 判断域名是否仍存在。
func (m *MockGSLBServer) DomainExists(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.domains[ensureGSLBTrailingDot(name)]
	return ok
}

// Domain 返回域名当前配置快照（含 RR / IDC），用于断言插件实际写出的解析。
func (m *MockGSLBServer) Domain(name string) (MockGSLBDomain, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.domains[ensureGSLBTrailingDot(name)]
	if !ok {
		return MockGSLBDomain{}, false
	}
	snapshot := *d
	snapshot.Idc = append([]MockGSLBIdc(nil), d.Idc...)
	snapshot.RR = append([]MockGSLBRR(nil), d.RR...)
	return snapshot, true
}

// DeleteDomainCallCount 返回 delete_domain 调用次数。
func (m *MockGSLBServer) DeleteDomainCallCount() int {
	return int(m.deleteDomainCalls.Load())
}

// ResetDeleteDomainCallCount 清零删除计数。
func (m *MockGSLBServer) ResetDeleteDomainCallCount() {
	m.deleteDomainCalls.Store(0)
}

// withNSysID 仅对 get/add/mod/delete 断言 body 含 nSysId。
func (m *MockGSLBServer) withNSysID(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeGSLBBase(w, 1, "read body failed")
			return
		}
		var probe struct {
			NSysId *int `json:"nSysId"`
		}
		if err := json.Unmarshal(body, &probe); err != nil || probe.NSysId == nil {
			writeGSLBBase(w, 1, "nSysId is required")
			return
		}
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		next(w, r)
	}
}

func (m *MockGSLBServer) handleGetDomainConf(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SDomain string `json:"sDomain"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeGSLBBase(w, 1, "invalid JSON")
		return
	}
	name := ensureGSLBTrailingDot(req.SDomain)

	m.mu.RLock()
	d, ok := m.domains[name]
	m.mu.RUnlock()
	if !ok {
		writeGSLBBase(w, mockGSLBResultNotFound,
			fmt.Sprintf("Domain [ %s ] is not exist in Tbl_Domain_IDCConfig", name))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"Result":      mockGSLBResultOK,
		"ErrMsg":      "success",
		"uDomainID":   d.UDomainID,
		"sDomainName": d.SDomainName,
		"uZoneID":     d.UZoneID,
		"sZoneName":   d.SZoneName,
		"uTTL":        d.UTTL,
		"sCountry":    d.SCountry,
		"sISP":        d.SISP,
		"sComment":    d.SComment,
		"uIDCCount":   len(d.Idc),
		"uRRCount":    len(d.RR),
		"Idc":         d.Idc,
		"RR":          d.RR,
	})
}

func (m *MockGSLBServer) handleAddDomain(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SDomainName string        `json:"sDomainName"`
		UZoneID     int           `json:"uZoneID"`
		SZoneName   string        `json:"sZoneName"`
		UTTL        int           `json:"uTTL"`
		SCountry    string        `json:"sCountry"`
		SISP        string        `json:"sISP"`
		SComment    string        `json:"sComment"`
		Idc         []MockGSLBIdc `json:"Idc"`
		RR          []MockGSLBRR  `json:"RR"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeGSLBBase(w, 1, "invalid JSON")
		return
	}

	name := ensureGSLBTrailingDot(req.SDomainName)
	m.mu.Lock()
	if _, exists := m.domains[name]; exists {
		m.mu.Unlock()
		writeGSLBBase(w, 1, "domain already exists")
		return
	}
	d := &MockGSLBDomain{
		UDomainID:   int(m.nextDomainID.Add(1)),
		SDomainName: name,
		UZoneID:     req.UZoneID,
		SZoneName:   ensureGSLBTrailingDot(req.SZoneName),
		UTTL:        req.UTTL,
		SCountry:    req.SCountry,
		SISP:        req.SISP,
		SComment:    req.SComment,
		Idc:         req.Idc,
		RR:          req.RR,
	}
	m.domains[name] = d
	m.mu.Unlock()

	writeGSLBBase(w, mockGSLBResultOK, "success")
}

func (m *MockGSLBServer) handleModDomain(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SDomainName string        `json:"sDomainName"`
		UZoneID     int           `json:"uZoneID"`
		SZoneName   string        `json:"sZoneName"`
		UTTL        int           `json:"uTTL"`
		SCountry    string        `json:"sCountry"`
		SISP        string        `json:"sISP"`
		SComment    string        `json:"sComment"`
		Idc         []MockGSLBIdc `json:"Idc"`
		RR          []MockGSLBRR  `json:"RR"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeGSLBBase(w, 1, "invalid JSON")
		return
	}

	name := ensureGSLBTrailingDot(req.SDomainName)
	m.mu.Lock()
	d, ok := m.domains[name]
	if !ok {
		m.mu.Unlock()
		writeGSLBBase(w, mockGSLBResultNotFound, "domain not found")
		return
	}
	d.UZoneID = req.UZoneID
	d.SZoneName = ensureGSLBTrailingDot(req.SZoneName)
	d.UTTL = req.UTTL
	d.SCountry = req.SCountry
	d.SISP = req.SISP
	d.SComment = req.SComment
	d.Idc = req.Idc
	d.RR = req.RR
	m.mu.Unlock()

	writeGSLBBase(w, mockGSLBResultOK, "success")
}

func (m *MockGSLBServer) handleDeleteDomain(w http.ResponseWriter, r *http.Request) {
	m.deleteDomainCalls.Add(1)

	var req struct {
		SDomain string `json:"sDomain"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeGSLBBase(w, 1, "invalid JSON")
		return
	}

	name := ensureGSLBTrailingDot(req.SDomain)
	m.mu.Lock()
	delete(m.domains, name)
	m.mu.Unlock()

	writeGSLBBase(w, mockGSLBResultOK, "success")
}

// handleAutorunIdcByIP 不检查 nSysId；按 IP 列表返回占位 IDC。
func (m *MockGSLBServer) handleAutorunIdcByIP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP string `json:"ip"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeGSLBBase(w, 1, "invalid JSON")
		return
	}

	ips := strings.Split(req.IP, ";")
	configs := make([]map[string]any, 0, len(ips))
	baseIDC := 2089
	for i, ip := range ips {
		ip = strings.TrimSpace(ip)
		if ip == "" {
			continue
		}
		configs = append(configs, map[string]any{
			"strIPlist": ip,
			"ulIDCID":   baseIDC + i,
			"ulIDCFlag": 0,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"Result":               mockGSLBResultOK,
		"ErrMsg":               "success",
		"Tbl_Domain_IDCConfig": configs,
	})
}

func writeGSLBBase(w http.ResponseWriter, result int, errMsg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"Result": result,
		"ErrMsg": errMsg,
	})
}

func ensureGSLBTrailingDot(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	if !strings.HasSuffix(s, ".") {
		return s + "."
	}
	return s
}
