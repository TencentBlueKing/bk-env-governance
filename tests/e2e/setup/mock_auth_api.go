package setup

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

const mockAuthAPIExpiresIn = 15551999

// mockAuthAPI 内存版蓝鲸内部版 auth_api：bk_ticket 换取令牌、refresh_token 续期。
// 每个用户同一时刻只有一个有效 access_token（与真实 auth_api 一致），
// mock JOB 开启用户令牌校验后只接受这里签发且仍有效的令牌。
type mockAuthAPI struct {
	mu        sync.Mutex
	seq       int
	access    map[string]string // username → 当前有效 access_token
	refresh   map[string]string // refresh_token → username
	exchanges map[string]int
	refreshes map[string]int
}

func newMockAuthAPI() *mockAuthAPI {
	return &mockAuthAPI{
		access: map[string]string{}, refresh: map[string]string{},
		exchanges: map[string]int{}, refreshes: map[string]int{},
	}
}

func (m *MockExtAPIServer) registerAuthAPIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /auth_api/token/", m.handleAuthAPIToken)
	mux.HandleFunc("GET /auth_api/refresh_token/", m.handleAuthAPIRefresh)
}

// AuthAPIURL 返回写入 environment-server user_token.auth_api_url 的地址。
func (m *MockExtAPIServer) AuthAPIURL() string {
	return m.URL() + "/auth_api"
}

// AuthAPIToken 返回用户当前有效的 access_token，没有时为空。
func (m *MockExtAPIServer) AuthAPIToken(username string) string {
	a := m.authAPI
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.access[username]
}

// AuthAPIExchangeCount 返回用户经 bk_ticket 换取令牌的次数。
func (m *MockExtAPIServer) AuthAPIExchangeCount(username string) int {
	a := m.authAPI
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.exchanges[username]
}

// AuthAPIRevoke 作废用户当前令牌（模拟其他系统用同一 app_code 重新生成）。
func (m *MockExtAPIServer) AuthAPIRevoke(username string) {
	a := m.authAPI
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.access, username)
}

// owner 返回仍有效的 access_token 所属用户（与真实网关一致：令牌即可标识用户）。
func (a *mockAuthAPI) owner(token string) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if token == "" {
		return "", false
	}
	for user, current := range a.access {
		if current == token {
			return user, true
		}
	}
	return "", false
}

// issue 签发新令牌，旧令牌失效。调用方须持有锁。
func (a *mockAuthAPI) issue(username string) map[string]any {
	a.seq++
	access := fmt.Sprintf("e2e-at-%s-%d", username, a.seq)
	refresh := fmt.Sprintf("e2e-rt-%s-%d", username, a.seq)
	a.access[username] = access
	a.refresh[refresh] = username
	return map[string]any{
		"user_id": username, "access_token": access, "refresh_token": refresh,
		"expires_in": mockAuthAPIExpiresIn, "user_type": "rtx",
	}
}

func writeAuthAPIResult(w http.ResponseWriter, data map[string]any, errMsg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	body := map[string]any{"result": true, "code": "0", "message": "", "data": data}
	if errMsg != "" {
		body = map[string]any{"result": false, "code": 1308406, "code_name": "INVALID_ARGS", "message": errMsg}
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (m *MockExtAPIServer) handleAuthAPIToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeAuthAPIResult(w, nil, "Parameters error")
		return
	}
	f := r.PostForm
	username := f.Get("rtx")
	switch {
	case f.Get("app_code") == "" || f.Get("app_secret") == "":
		writeAuthAPIResult(w, nil, "Parameters error, app_code或者app_secret不正确")
		return
	case f.Get("grant_type") != "authorization_code" || username == "" || f.Get("bk_ticket") == "":
		writeAuthAPIResult(w, nil, "Parameters error, 用户登录态无效")
		return
	}
	a := m.authAPI
	a.mu.Lock()
	defer a.mu.Unlock()
	a.exchanges[username]++
	if current, ok := a.access[username]; ok && f.Get("need_new_token") == "0" {
		for rt, user := range a.refresh {
			if user == username {
				writeAuthAPIResult(w, map[string]any{
					"user_id": username, "access_token": current, "refresh_token": rt,
					"expires_in": mockAuthAPIExpiresIn, "user_type": "rtx",
				}, "")
				return
			}
		}
	}
	writeAuthAPIResult(w, a.issue(username), "")
}

func (m *MockExtAPIServer) handleAuthAPIRefresh(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	a := m.authAPI
	a.mu.Lock()
	defer a.mu.Unlock()
	username, ok := a.refresh[q.Get("refresh_token")]
	if !ok || q.Get("grant_type") != "refresh_token" || q.Get("app_code") == "" {
		writeAuthAPIResult(w, nil, "Parameters error, refresh_token 验证失败")
		return
	}
	delete(a.refresh, q.Get("refresh_token"))
	a.refreshes[username]++
	writeAuthAPIResult(w, a.issue(username), "")
}

// JOBRequireUserToken 开启后 mock JOB 只接受 auth_api mock 签发且仍有效的 access_token，
// 否则以 HTTP 400 返回与真实 JOB 网关一致的用户认证失败。
func (m *MockExtAPIServer) JOBRequireUserToken(on bool) {
	m.jobRequireUserToken.Store(on)
}

// requireJOBAuth JOB 接口鉴权：应用凭证 + 用户身份（bk_username 或 access_token）；开启用户令牌校验时须带有效 access_token，用户由令牌确定。
func (m *MockExtAPIServer) requireJOBAuth(w http.ResponseWriter, r *http.Request) bool {
	if !m.requireAuth(w, r, false) {
		return false
	}
	var payload map[string]string
	_ = json.Unmarshal([]byte(r.Header.Get("X-Bkapi-Authorization")), &payload)
	if !m.jobRequireUserToken.Load() {
		if payload["bk_username"] == "" && payload["access_token"] == "" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return false
		}
		return true
	}
	if user, ok := m.authAPI.owner(payload["access_token"]); ok &&
		(payload["bk_username"] == "" || payload["bk_username"] == user) {
		return true
	}
	reason := "user authentication failed, the user indicated by bk_username is not verified"
	if payload["access_token"] != "" {
		reason = "access_token is invalid"
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"code": 1640001, "code_name": "INVALID_ARGS", "result": false, "data": nil,
		"message": fmt.Sprintf("Parameters error [reason=%q]", reason),
	})
	return false
}
