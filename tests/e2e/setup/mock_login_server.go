package setup

import (
	"net/http"
	"net/http/httptest"
)

// NewMockLoginServer 模拟蓝鲸登录，供 Cookie 登录分支解析身份与用户态凭证。
// 响应不带用户字段，bklogin 客户端用请求里的 bk_uid 作为用户名。
func NewMockLoginServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ret":0,"msg":"success"}`))
	}))
}
