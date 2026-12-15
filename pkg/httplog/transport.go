// Package httplog 为 platform-plugin 各外部系统客户端提供统一的 HTTP 传输层日志。
//
// 各客户端的鉴权方式与响应信封差异较大，无法共用同一个业务客户端；
// 但它们最终都通过 *http.Client 发请求（resty 亦可 SetTransport），
// 因此把「请求 URL / 请求体 / 状态码 / 响应体」的记录下沉到 RoundTripper，
// 各客户端只需在构造时包一层即可获得一致的排障日志。
package httplog

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"
)

const (
	// maxLogBodyBytes 单条日志中请求/响应体的最大字节数，超出部分截断。
	maxLogBodyBytes = 4096
	// truncationSuffix 截断标记，便于排查时识别日志被裁剪。
	truncationSuffix = "...(truncated)"
	redactedBody     = "[REDACTED]"
)

// actionKey 用于在 context 中携带业务动作名（如 "filter clusters"），
// 使传输层日志仍能保留调用方的业务语义。
type actionKey struct{}

type sensitiveRequestKey struct{}

type sensitiveResponseKey struct{}

// WithSensitiveRequestBody 标记请求体含敏感内容，日志中脱敏，不改变实际传输。
func WithSensitiveRequestBody(ctx context.Context) context.Context {
	return context.WithValue(ctx, sensitiveRequestKey{}, true)
}

// WithSensitiveResponseBody 标记响应体含敏感内容（如临时登录票据），日志中脱敏，不改变实际传输。
func WithSensitiveResponseBody(ctx context.Context) context.Context {
	return context.WithValue(ctx, sensitiveResponseKey{}, true)
}

// WithAction 在 context 中标记本次请求的业务动作名。
func WithAction(ctx context.Context, action string) context.Context {
	if action == "" {
		return ctx
	}
	return context.WithValue(ctx, actionKey{}, action)
}

// ActionFromContext 读取 context 中的业务动作名，未设置时返回空字符串。
func ActionFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	action, _ := ctx.Value(actionKey{}).(string)
	return action
}

// Transport 包装任意 http.RoundTripper，记录请求与响应，敏感内容按 context 标记脱敏。
type Transport struct {
	base   http.RoundTripper
	system string
	logger *zap.Logger
}

// NewTransport 创建带日志的 RoundTripper。base 为 nil 时使用 http.DefaultTransport，
// system 用于标识外部系统（如 dbm / hcm / bcs），logger 为 nil 时不输出日志。
func NewTransport(system string, base http.RoundTripper, logger *zap.Logger) *Transport {
	if base == nil {
		base = http.DefaultTransport
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Transport{base: base, system: system, logger: logger}
}

// WrapHTTPClient 返回一个复用原有 Transport 与 Timeout、但带请求日志的客户端。
// client 为 nil 时创建新客户端；重复包装同一客户端不会嵌套，避免日志重复。
func WrapHTTPClient(client *http.Client, system string, logger *zap.Logger) *http.Client {
	if client == nil {
		client = &http.Client{}
	}
	base := client.Transport
	if wrapped, ok := base.(*Transport); ok {
		base = wrapped.base
	}
	client.Transport = NewTransport(system, base, logger)
	return client
}

// RoundTrip 记录请求与响应内容后再交由下层 RoundTripper 执行。
// 文本请求与响应会完整缓存，不适用于流式大对象；敏感请求体直接透传。
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	outReq := req
	requestBody := redactedBody
	if sensitive, _ := req.Context().Value(sensitiveRequestKey{}).(bool); !sensitive {
		var reqBody []byte
		var err error
		outReq, reqBody, err = cloneWithBufferedBody(req)
		if err != nil {
			return nil, err
		}
		requestBody = truncate(string(reqBody))
	}

	fields := []zap.Field{
		zap.String("system", t.system),
		zap.String("method", req.Method),
		zap.String("url", req.URL.String()),
	}
	if action := ActionFromContext(req.Context()); action != "" {
		fields = append(fields, zap.String("action", action))
	}

	t.logger.Info("http request", append(fields, zap.String("request_body", requestBody))...)

	start := time.Now()
	resp, err := t.base.RoundTrip(outReq)
	elapsed := time.Since(start)
	fields = append(fields, zap.Int64("duration_ms", elapsed.Milliseconds()))
	if err != nil {
		t.logger.Warn("http request failed", append(fields, zap.Error(err))...)
		return nil, err
	}

	fields = append(fields,
		zap.Int("status_code", resp.StatusCode),
	)
	// 蓝鲸网关会回传请求 ID，是与网关侧对账的关键线索。
	if requestID := resp.Header.Get("X-Bkapi-Request-Id"); requestID != "" {
		fields = append(fields, zap.String("request_id", requestID))
	}

	if sensitiveResp, _ := req.Context().Value(sensitiveResponseKey{}).(bool); sensitiveResp {
		fields = append(fields, zap.String("response_body", redactedBody))
		t.logger.Info("http response", fields...)
		return resp, nil
	}

	contentType := resp.Header.Get("Content-Type")
	// 非文本响应（如制品下载）既不缓存也不记录：整体读入内存有 OOM 风险，
	// 二进制内容进日志也没有排障价值。
	if !isTextualContentType(contentType) {
		fields = append(fields, zap.String("content_type", contentType))
		t.logger.Info("http response", fields...)
		return resp, nil
	}

	respBody, readErr := bufferResponseBody(resp)
	if readErr != nil {
		t.logger.Warn("http response body unreadable", append(fields, zap.Error(readErr))...)
		return resp, nil
	}

	fields = append(fields, zap.String("response_body", truncate(string(respBody))))
	t.logger.Info("http response", fields...)

	return resp, nil
}

// isTextualContentType 判断响应体是否值得记录。
// 未声明 Content-Type 时按可读处理，避免漏掉排障信息。
func isTextualContentType(contentType string) bool {
	mediaType := strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	switch {
	case mediaType == "":
		return true
	case strings.HasPrefix(mediaType, "text/"):
		return true
	case mediaType == "application/json", mediaType == "application/xml",
		mediaType == "application/x-www-form-urlencoded":
		return true
	case strings.HasSuffix(mediaType, "+json"), strings.HasSuffix(mediaType, "+xml"):
		return true
	default:
		return false
	}
}

// cloneWithBufferedBody 复制请求并缓存其请求体，避免消费掉调用方持有的 Body。
func cloneWithBufferedBody(req *http.Request) (*http.Request, []byte, error) {
	outReq := req.Clone(req.Context())
	if req.Body == nil || req.Body == http.NoBody {
		return outReq, nil, nil
	}

	body, err := io.ReadAll(req.Body)
	closeErr := req.Body.Close()
	if err != nil {
		return nil, nil, err
	}
	if closeErr != nil {
		return nil, nil, closeErr
	}

	outReq.Body = io.NopCloser(bytes.NewReader(body))
	outReq.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(body)), nil
	}
	return outReq, body, nil
}

// bufferResponseBody 读出响应体并回写，保证调用方仍能完整读取。
func bufferResponseBody(resp *http.Response) ([]byte, error) {
	if resp == nil || resp.Body == nil {
		return nil, nil
	}

	body, err := io.ReadAll(resp.Body)
	if closeErr := resp.Body.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}

	resp.Body = io.NopCloser(bytes.NewReader(body))
	return body, nil
}

func truncate(s string) string {
	if len(s) <= maxLogBodyBytes {
		return s
	}
	return s[:maxLogBodyBytes] + truncationSuffix
}
