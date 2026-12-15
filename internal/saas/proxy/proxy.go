// Package proxy 提供面向 bkenv 及外部服务的 HTTP 反向代理实现。
package proxy

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httputil"
	"time"

	"github.com/Tencent/bk-env-governance/internal/saas/upstream"
	"github.com/Tencent/bk-env-governance/pkg/log"
)

const (
	headerRequestID = "X-Request-Id"
	contentTypeJSON = "application/json; charset=utf-8"
)

// NewReverseProxy 创建带自定义传输参数、流式刷新和结构化错误处理的反向代理处理器。
func NewReverseProxy(
	rewriter upstream.RequestRewriter,
	timeout time.Duration,
	flushInterval time.Duration,
	logger log.Logger,
) http.Handler {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ResponseHeaderTimeout: timeout,
	}

	rp := &httputil.ReverseProxy{
		Rewrite:       rewriter.Rewrite,
		Transport:     transport,
		FlushInterval: flushInterval,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			reqID := r.Header.Get(headerRequestID)
			if logger != nil {
				logger.Error("upstream proxy error",
					log.String("request_id", reqID),
					log.String("method", r.Method),
					log.String("path", r.URL.Path),
					log.String("upstream_mode", rewriter.Mode()),
					log.String("upstream_target", rewriter.TargetURL().String()),
					log.Error(err),
				)
			}

			w.Header().Set("Content-Type", contentTypeJSON)
			w.WriteHeader(http.StatusBadGateway)
			payload := map[string]string{
				"code":       "UPSTREAM_UNAVAILABLE",
				"message":    "upstream service unavailable",
				"request_id": reqID,
			}
			_ = json.NewEncoder(w).Encode(payload)
		},
	}

	return rp
}
