package apiclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// Client / New
// ---------------------------------------------------------------------------

func TestNew_TrimTrailingSlash(t *testing.T) {
	c := New("https://example.com/", "tok")
	assert.Equal(t, "https://example.com", c.BaseURL())
}

func TestNew_NoTrailingSlash(t *testing.T) {
	c := New("https://example.com", "tok")
	assert.Equal(t, "https://example.com", c.BaseURL())
}

func TestClient_HTTPClient_NotNil(t *testing.T) {
	c := New("https://example.com", "")
	assert.NotNil(t, c.HTTPClient())
}

// ---------------------------------------------------------------------------
// AuthRequestEditor
// ---------------------------------------------------------------------------

func TestAuthRequestEditor_WithToken(t *testing.T) {
	c := New("https://example.com", "my-secret-token")
	req, _ := http.NewRequest(http.MethodGet, "https://example.com/api", nil)

	err := c.AuthRequestEditor(context.Background(), req)

	require.NoError(t, err)
	assert.Equal(t, "Bearer my-secret-token", req.Header.Get("Authorization"))
	assert.Equal(t, "application/json", req.Header.Get("Accept"))
}

func TestAuthRequestEditor_EmptyToken(t *testing.T) {
	c := New("https://example.com", "")
	req, _ := http.NewRequest(http.MethodGet, "https://example.com/api", nil)

	err := c.AuthRequestEditor(context.Background(), req)

	require.NoError(t, err)
	assert.Empty(t, req.Header.Get("Authorization"))
	assert.Equal(t, "application/json", req.Header.Get("Accept"))
}

// ---------------------------------------------------------------------------
// ParseResponse — success with data envelope
// ---------------------------------------------------------------------------

func TestParseResponse_DataEnvelope(t *testing.T) {
	body := `{"data": {"space": {"name": "test"}}}`
	resp := newMockResponse(200, body)

	data, err := ParseResponse(resp)

	require.NoError(t, err)
	assert.JSONEq(t, `{"space": {"name": "test"}}`, string(data))
}

func TestParseResponse_DataEnvelope_List(t *testing.T) {
	body := `{"data": {"spaces": [{"name": "a"}, {"name": "b"}], "total": 2}}`
	resp := newMockResponse(200, body)

	data, err := ParseResponse(resp)

	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(data, &result))
	assert.Len(t, result["spaces"], 2)
	assert.Equal(t, float64(2), result["total"])
}

func TestParseResponse_NoDataEnvelope(t *testing.T) {
	// Body without {"data": ...} wrapper — should return raw body
	body := `{"name": "raw"}`
	resp := newMockResponse(200, body)

	data, err := ParseResponse(resp)

	require.NoError(t, err)
	assert.JSONEq(t, `{"name": "raw"}`, string(data))
}

func TestParseResponse_204NoContent(t *testing.T) {
	resp := newMockResponse(204, "")

	data, err := ParseResponse(resp)

	require.NoError(t, err)
	assert.Nil(t, data)
}

func TestParseResponse_EmptyBody(t *testing.T) {
	resp := newMockResponse(200, "")

	data, err := ParseResponse(resp)

	require.NoError(t, err)
	assert.Nil(t, data)
}

func TestParseResponse_NilResponse(t *testing.T) {
	data, err := ParseResponse(nil)

	assert.Error(t, err)
	assert.Nil(t, data)
	assert.Contains(t, err.Error(), "nil response")
}

// ---------------------------------------------------------------------------
// ParseResponse — error responses
// ---------------------------------------------------------------------------

func TestParseResponse_ErrorStructured(t *testing.T) {
	body := `{"error": {"code": "NOT_FOUND", "message": "space not found", "system": "bk-env-governance"}}`
	resp := newMockResponse(404, body)

	data, err := ParseResponse(resp)

	assert.Nil(t, data)
	require.Error(t, err)

	var apiErr *APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, 404, apiErr.StatusCode)
	assert.Equal(t, "NOT_FOUND", apiErr.Code)
	assert.Equal(t, "space not found", apiErr.Message)
}

func TestParseResponse_ErrorWithDetails(t *testing.T) {
	body := `{
		"error": {
			"code": "INVALID_ARGUMENT",
			"message": "validation failed",
			"system": "bk-env-governance",
			"details": [
				{"code": "SPC-VAL-001", "message": "名称不能为空"},
				{"code": "SPC-VAL-002", "message": "名称长度不能超过64"}
			]
		}
	}`
	resp := newMockResponse(400, body)

	_, err := ParseResponse(resp)

	require.Error(t, err)
	var apiErr *APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, "INVALID_ARGUMENT", apiErr.Code)
	assert.Len(t, apiErr.Details, 2)
	assert.Equal(t, "SPC-VAL-001", apiErr.Details[0].Code)
	assert.Equal(t, "名称不能为空", apiErr.Details[0].Message)
}

func TestParseResponse_ErrorNonJSON(t *testing.T) {
	resp := newMockResponse(500, "Internal Server Error")

	_, err := ParseResponse(resp)

	require.Error(t, err)
	var apiErr *APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, 500, apiErr.StatusCode)
	assert.Equal(t, "UNKNOWN", apiErr.Code)
	assert.Contains(t, apiErr.Message, "Internal Server Error")
}

func TestParseResponse_ErrorLongBody_Truncated(t *testing.T) {
	longBody := strings.Repeat("x", 300)
	resp := newMockResponse(502, longBody)

	_, err := ParseResponse(resp)

	require.Error(t, err)
	var apiErr *APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, "UNKNOWN", apiErr.Code)
	assert.True(t, len(apiErr.Message) <= 203) // 200 + "..."
	assert.True(t, strings.HasSuffix(apiErr.Message, "..."))
}

// ---------------------------------------------------------------------------
// APIError.Error()
// ---------------------------------------------------------------------------

func TestAPIError_Error_Simple(t *testing.T) {
	e := &APIError{StatusCode: 404, Code: "NOT_FOUND", Message: "not found"}
	assert.Equal(t, "API error [404] NOT_FOUND: not found", e.Error())
}

func TestAPIError_Error_WithDetails(t *testing.T) {
	e := &APIError{
		StatusCode: 400,
		Code:       "INVALID_ARGUMENT",
		Message:    "bad request",
		Details: []ErrorDetail{
			{Code: "E001", Message: "field required"},
		},
	}
	result := e.Error()
	assert.Contains(t, result, "API error [400] INVALID_ARGUMENT: bad request")
	assert.Contains(t, result, "E001: field required")
}

// Gateway puts the full service error in message and also parses the same text
// into details. Error() must not repeat it, for either service code format.
func TestAPIError_Error_DetailsAlreadyInMessage(t *testing.T) {
	tests := []struct {
		name string
		err  *APIError
		want string
	}{
		{
			name: "colon format",
			err: &APIError{
				StatusCode: 409,
				Code:       "ALREADY_EXISTS",
				Message:    "CMP-CONF-008: 空间级组件名称已存在: 'rainbow_app_cli_demo'",
				Details: []ErrorDetail{
					{Code: "CMP-CONF-008", Message: "空间级组件名称已存在: 'rainbow_app_cli_demo'"},
				},
			},
			want: "API error [409] ALREADY_EXISTS: CMP-CONF-008: 空间级组件名称已存在: 'rainbow_app_cli_demo'",
		},
		{
			name: "bracket format",
			err: &APIError{
				StatusCode: 404,
				Code:       "NOT_FOUND",
				Message:    "[PLG-NF-001] 插件 'xxx' 不存在",
				Details: []ErrorDetail{
					{Code: "PLG-NF-001", Message: "插件 'xxx' 不存在"},
				},
			},
			want: "API error [404] NOT_FOUND: [PLG-NF-001] 插件 'xxx' 不存在",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.err.Error())
		})
	}
}

// ---------------------------------------------------------------------------
// ParseResponseInto
// ---------------------------------------------------------------------------

func TestParseResponseInto_Success(t *testing.T) {
	body := `{"data": {"space": {"name": "test", "spaceId": "sp-1"}}}`
	resp := newMockResponse(200, body)

	type SpaceResp struct {
		Space struct {
			Name    string `json:"name"`
			SpaceID string `json:"spaceId"`
		} `json:"space"`
	}

	var target SpaceResp
	err := ParseResponseInto(resp, &target)

	require.NoError(t, err)
	assert.Equal(t, "test", target.Space.Name)
	assert.Equal(t, "sp-1", target.Space.SpaceID)
}

func TestParseResponseInto_204(t *testing.T) {
	resp := newMockResponse(204, "")

	var target map[string]interface{}
	err := ParseResponseInto(resp, &target)

	require.NoError(t, err)
	assert.Nil(t, target)
}

func TestParseResponseInto_Error(t *testing.T) {
	body := `{"error": {"code": "NOT_FOUND", "message": "nope"}}`
	resp := newMockResponse(404, body)

	var target map[string]interface{}
	err := ParseResponseInto(resp, &target)

	require.Error(t, err)
	var apiErr *APIError
	assert.True(t, errors.As(err, &apiErr))
}

func TestParseResponseInto_NilTarget(t *testing.T) {
	body := `{"data": {"name": "test"}}`
	resp := newMockResponse(200, body)

	err := ParseResponseInto(resp, nil)
	require.NoError(t, err)
}

// ---------------------------------------------------------------------------
// ParseResponseRaw
// ---------------------------------------------------------------------------

func TestParseResponseRaw_Success(t *testing.T) {
	body := `{"data": {"spaces": [{"name": "a"}], "total": 1}}`
	resp := newMockResponse(200, body)

	result, err := ParseResponseRaw(resp)

	require.NoError(t, err)
	assert.Equal(t, float64(1), result["total"])
	spaces, ok := result["spaces"].([]interface{})
	require.True(t, ok)
	assert.Len(t, spaces, 1)
}

func TestParseResponseRaw_204(t *testing.T) {
	resp := newMockResponse(204, "")

	result, err := ParseResponseRaw(resp)

	require.NoError(t, err)
	assert.Nil(t, result)
}

func TestParseResponseRaw_Error(t *testing.T) {
	body := `{"error": {"code": "INTERNAL", "message": "boom"}}`
	resp := newMockResponse(500, body)

	result, err := ParseResponseRaw(resp)

	assert.Nil(t, result)
	require.Error(t, err)
}

// ---------------------------------------------------------------------------
// Integration: round-trip through httptest
// ---------------------------------------------------------------------------

func TestParseResponse_RealHTTPServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"data": {"space": {"name": "live"}}}`))
	}))
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	require.NoError(t, err)

	data, err := ParseResponse(resp)
	require.NoError(t, err)
	assert.Contains(t, string(data), `"name": "live"`)
}

func TestParseResponse_RealHTTPServer_Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"error": {"code": "PERMISSION_DENIED", "message": "no access"}}`))
	}))
	defer srv.Close()

	resp, err := http.Get(srv.URL)
	require.NoError(t, err)

	_, err = ParseResponse(resp)
	require.Error(t, err)
	var apiErr *APIError
	require.True(t, errors.As(err, &apiErr))
	assert.Equal(t, "PERMISSION_DENIED", apiErr.Code)
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func newMockResponse(statusCode int, body string) *http.Response {
	return &http.Response{
		StatusCode: statusCode,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}
}
