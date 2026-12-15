package httplog

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestTransport_ShouldLogURLRequestBodyAndResponseBody(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Bkapi-Request-Id", "req-9527")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":0,"data":{"id":2401323}}`))
	}))
	defer server.Close()

	core, logs := observer.New(zap.InfoLevel)
	client := WrapHTTPClient(&http.Client{}, "dbm", zap.New(core))

	req, err := http.NewRequestWithContext(
		WithAction(context.Background(), "create mysql ticket"),
		http.MethodPost,
		server.URL+"/tickets/?is_reviewed=0",
		strings.NewReader(`{"ticket_type":"MYSQL_HA_APPLY"}`),
	)
	require.NoError(t, err)

	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	// 日志读取过响应体后，调用方仍应拿到完整内容。
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.JSONEq(t, `{"code":0,"data":{"id":2401323}}`, string(respBody))

	reqLogs := logs.FilterMessage("http request").All()
	require.Len(t, reqLogs, 1)
	reqFields := reqLogs[0].ContextMap()
	assert.Equal(t, "dbm", reqFields["system"])
	assert.Equal(t, "create mysql ticket", reqFields["action"])
	assert.Equal(t, http.MethodPost, reqFields["method"])
	assert.Contains(t, reqFields["url"], "/tickets/?is_reviewed=0")
	assert.Equal(t, `{"ticket_type":"MYSQL_HA_APPLY"}`, reqFields["request_body"])

	respLogs := logs.FilterMessage("http response").All()
	require.Len(t, respLogs, 1)
	respFields := respLogs[0].ContextMap()
	assert.Equal(t, "dbm", respFields["system"])
	assert.Equal(t, "create mysql ticket", respFields["action"])
	assert.EqualValues(t, http.StatusOK, respFields["status_code"])
	assert.Equal(t, `{"code":0,"data":{"id":2401323}}`, respFields["response_body"])
	assert.Equal(t, "req-9527", respFields["request_id"])
	assert.Contains(t, respFields, "duration_ms")
}

func TestTransport_WithoutAction_ShouldStillLogURL(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()

	core, logs := observer.New(zap.InfoLevel)
	client := WrapHTTPClient(nil, "gslb", zap.New(core))

	resp, err := client.Get(server.URL + "/dbbase/filter_clusters/?bk_biz_id=2001")
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	reqLogs := logs.FilterMessage("http request").All()
	require.Len(t, reqLogs, 1)
	fields := reqLogs[0].ContextMap()
	assert.Equal(t, "gslb", fields["system"])
	assert.Contains(t, fields["url"], "bk_biz_id=2001")
	assert.Equal(t, "", fields["request_body"])
	assert.NotContains(t, fields, "action")
}

func TestTransport_ShouldTruncateOversizedBodies(t *testing.T) {
	t.Parallel()

	huge := strings.Repeat("x", maxLogBodyBytes+100)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(huge))
	}))
	defer server.Close()

	core, logs := observer.New(zap.InfoLevel)
	client := WrapHTTPClient(&http.Client{}, "hcm", zap.New(core))

	resp, err := client.Post(server.URL, "application/json", strings.NewReader(huge))
	require.NoError(t, err)
	defer resp.Body.Close()

	// 截断只作用于日志，调用方仍应读到完整响应体。
	respBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Len(t, respBody, len(huge))

	reqBody, _ := logs.FilterMessage("http request").All()[0].ContextMap()["request_body"].(string)
	assert.True(t, strings.HasSuffix(reqBody, truncationSuffix), "request body should be truncated")
	assert.Len(t, reqBody, maxLogBodyBytes+len(truncationSuffix))

	loggedResp, _ := logs.FilterMessage("http response").All()[0].ContextMap()["response_body"].(string)
	assert.True(t, strings.HasSuffix(loggedResp, truncationSuffix), "response body should be truncated")
}

func TestTransport_NonTextualResponse_ShouldNotBufferOrLogBody(t *testing.T) {
	t.Parallel()

	// 二进制下载（如 BKRepo 取表结构包）不能整体读进内存，也不该把内容打进日志。
	payload := bytes.Repeat([]byte{0x1f, 0x8b, 0x00}, 4096)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	core, logs := observer.New(zap.InfoLevel)
	client := WrapHTTPClient(&http.Client{}, "bkrepo", zap.New(core))

	resp, err := client.Get(server.URL + "/generic/pkg.tgz")
	require.NoError(t, err)
	defer resp.Body.Close()

	// 响应体未被日志层消费，调用方仍能完整流式读取。
	got, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, payload, got)

	respLogs := logs.FilterMessage("http response").All()
	require.Len(t, respLogs, 1)
	fields := respLogs[0].ContextMap()
	assert.EqualValues(t, http.StatusOK, fields["status_code"])
	assert.Equal(t, "application/octet-stream", fields["content_type"])
	assert.NotContains(t, fields, "response_body", "非文本响应体不应进入日志")
}

func TestTransport_TextualContentTypes_ShouldLogBody(t *testing.T) {
	t.Parallel()

	for _, contentType := range []string{
		"application/json",
		"application/json; charset=utf-8",
		"text/plain",
		"", // 未声明 Content-Type 时按可读处理，避免漏掉排障信息
	} {
		t.Run(contentType, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if contentType != "" {
					w.Header().Set("Content-Type", contentType)
				}
				_, _ = w.Write([]byte(`{"code":0}`))
			}))
			defer server.Close()

			core, logs := observer.New(zap.InfoLevel)
			client := WrapHTTPClient(&http.Client{}, "bksops", zap.New(core))

			resp, err := client.Get(server.URL)
			require.NoError(t, err)
			defer resp.Body.Close()

			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			assert.JSONEq(t, `{"code":0}`, string(body))

			fields := logs.FilterMessage("http response").All()[0].ContextMap()
			assert.Equal(t, `{"code":0}`, fields["response_body"])
		})
	}
}

func TestTransport_TransportError_ShouldLogWarn(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zap.InfoLevel)
	client := WrapHTTPClient(&http.Client{}, "udns", zap.New(core))

	_, err := client.Get("http://127.0.0.1:1/zones")
	require.Error(t, err)

	failLogs := logs.FilterMessage("http request failed").All()
	require.Len(t, failLogs, 1)
	fields := failLogs[0].ContextMap()
	assert.Equal(t, "udns", fields["system"])
	assert.Contains(t, fields["url"], "/zones")
	assert.Contains(t, fields, "error")
}

func TestTransport_NilLogger_ShouldNotPanic(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	client := WrapHTTPClient(&http.Client{}, "bcs", nil)

	resp, err := client.Get(server.URL)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
}

func TestWrapHTTPClient_ShouldPreserveExistingTransportAndTimeout(t *testing.T) {
	t.Parallel()

	base := &http.Transport{MaxIdleConns: 7}
	client := WrapHTTPClient(&http.Client{Timeout: 42, Transport: base}, "tcaplus", zap.NewNop())

	assert.EqualValues(t, 42, client.Timeout)
	wrapped, ok := client.Transport.(*Transport)
	require.True(t, ok)
	assert.Same(t, base, wrapped.base)
}

func TestWrapHTTPClient_RepeatedWrap_ShouldNotNestTransports(t *testing.T) {
	t.Parallel()

	base := &http.Transport{MaxIdleConns: 7}
	client := WrapHTTPClient(&http.Client{Transport: base}, "dbm", zap.NewNop())
	client = WrapHTTPClient(client, "dbm", zap.NewNop())

	wrapped, ok := client.Transport.(*Transport)
	require.True(t, ok)
	assert.Same(t, base, wrapped.base, "重复包装应替换而非嵌套，避免日志重复")
}

type sensitiveRoundTripFunc func(*http.Request) (*http.Response, error)

func (fn sensitiveRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestTransport_SensitiveRequestBody_RedactedInLogOnly(t *testing.T) {
	t.Parallel()

	secret := "password-only-on-wire"
	core, logs := observer.New(zap.InfoLevel)
	transport := NewTransport("bksops", sensitiveRoundTripFunc(func(req *http.Request) (*http.Response, error) {
		body, err := io.ReadAll(req.Body)
		assert.NoError(t, err)
		assert.Equal(t, secret, string(body))
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"result":true}`)),
		}, nil
	}), zap.New(core))
	ctx := WithSensitiveRequestBody(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://sops.invalid/tasks", strings.NewReader(secret))
	require.NoError(t, err)
	_, err = transport.RoundTrip(req)
	require.NoError(t, err)
	assert.Equal(t, "[REDACTED]", logs.FilterMessage("http request").All()[0].ContextMap()["request_body"])
	assert.Equal(t, `{"result":true}`, logs.FilterMessage("http response").All()[0].ContextMap()["response_body"])
}

func TestTransport_SensitiveResponseBody_RedactedInLogOnly(t *testing.T) {
	t.Parallel()

	rawResp := `{"code":0,"data":{"session_id":"secret-sid","web_console_url":"https://bcs.example.com/?session_id=secret-sid"}}`
	core, logs := observer.New(zap.InfoLevel)
	transport := NewTransport("bcs", sensitiveRoundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(rawResp)),
		}, nil
	}), zap.New(core))
	ctx := WithSensitiveResponseBody(WithSensitiveRequestBody(context.Background()))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://bcs.invalid/sessions", strings.NewReader(`{"app_secret":"top-secret"}`))
	require.NoError(t, err)
	resp, err := transport.RoundTrip(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	got, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, rawResp, string(got))
	assert.Equal(t, "[REDACTED]", logs.FilterMessage("http request").All()[0].ContextMap()["request_body"])
	assert.Equal(t, "[REDACTED]", logs.FilterMessage("http response").All()[0].ContextMap()["response_body"])
}
