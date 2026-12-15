package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	auditpb "github.com/Tencent/bk-env-governance/api/proto/audit"
	componentpb "github.com/Tencent/bk-env-governance/api/proto/component"
	"github.com/Tencent/bk-env-governance/internal/sandboxfiles"
	"github.com/Tencent/bk-env-governance/pkg/extapi/bklogin"
	"github.com/Tencent/bk-env-governance/pkg/middleware"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type fileTargetStub struct {
	denied bool
	calls  int
	user   string
}

func (s *fileTargetStub) ResolveInstanceFileTarget(ctx context.Context, req *componentpb.ResolveInstanceFileTargetRequest, _ ...grpc.CallOption) (*componentpb.ResolveInstanceFileTargetResponse, error) {
	s.calls++
	md, _ := metadata.FromOutgoingContext(ctx)
	s.user = md.Get("x-user-id")[0]
	if s.denied {
		return nil, status.Error(codes.PermissionDenied, "该环境无操作权限")
	}
	return &componentpb.ResolveInstanceFileTargetResponse{SpaceId: req.SpaceId, EnvironmentId: req.EnvironmentId, ComponentId: req.ComponentId, InstanceName: req.InstanceId}, nil
}

type fileAuditStub struct {
	offline bool
	events  []*auditpb.RecordAuditLogRequest
}

func (s *fileAuditStub) RecordAuditLog(_ context.Context, event *auditpb.RecordAuditLogRequest, _ ...grpc.CallOption) (*auditpb.RecordAuditLogResponse, error) {
	if s.offline {
		return nil, errors.New("审计不可用")
	}
	s.events = append(s.events, proto.CloneOf(event))
	return &auditpb.RecordAuditLogResponse{}, nil
}

func TestInstanceFileHTTP(t *testing.T) {
	const base = "/api/v1/spaces/s/environments/e/components/c/instances/i/files/"
	payload := []byte{0, 1, 2, 128, 255}
	for _, tc := range []struct {
		name, method, endpoint  string
		unauth, denied, noAudit bool
		want                    int
		called                  bool
	}{
		{"忽略伪造身份头", "GET", "list", true, false, false, 401, false},
		{"拒绝无权限的上传", "PUT", "upload?path=log", false, true, false, 403, false},
		{"审计失败时拒绝上传", "PUT", "upload?path=log", false, false, true, 503, false},
		{"拒绝非法目录", "GET", "download?path=../log", false, false, false, 400, false},
		{"拒绝零页", "GET", "list?page=0", false, false, false, 400, false},
		{"保留下载字节", "GET", "download?path=sub/log", false, false, false, 200, true},
		{"上传成功", "PUT", "upload?path=sub/log&overwrite=true", false, false, false, 204, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := &fileTargetStub{denied: tc.denied}
			audit := &fileAuditStub{offline: tc.noAudit}
			called := false
			h := instanceFileHandler{targets: target, audit: audit, logger: zap.NewNop(), run: func(_ context.Context, got *componentpb.ResolveInstanceFileTargetResponse, req sandboxfiles.Request, input io.Reader, output io.Writer) error {
				called = true
				require.Equal(t, "i", got.InstanceName)
				require.Equal(t, "sub/log", req.Path)
				require.Len(t, audit.events, 1)
				require.Equal(t, "started", audit.events[0].Result)
				if req.Operation == "upload" {
					data, err := io.ReadAll(input)
					require.NoError(t, err)
					require.Equal(t, payload, data)
					require.True(t, req.Overwrite)
					return nil
				}
				_, err := output.Write(payload)
				return err
			}}
			mux := http.NewServeMux()
			h.register(mux)
			r := httptest.NewRequest(tc.method, base+tc.endpoint, bytes.NewReader(payload))
			r.Header.Set("X-User-Id", "forged")
			if !tc.unauth {
				r = r.WithContext(middleware.SetUserToContext(r.Context(), &bklogin.UserInfo{BkUID: "real", Username: "real-name"}))
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			require.Equal(t, tc.want, w.Code)
			require.Equal(t, tc.called, called)
			if tc.unauth {
				require.Zero(t, target.calls)
			} else {
				require.Equal(t, "real", target.user)
			}
			if !called {
				return
			}
			require.Len(t, audit.events, 2)
			require.Equal(t, "success", audit.events[1].Result)
			require.Equal(t, audit.events[0].TraceId, audit.events[1].TraceId)
			require.NotEqual(t, audit.events[0].RequestId, audit.events[1].RequestId)
			require.Equal(t, "real", audit.events[1].Operator.UserId)
			require.Equal(t, "e", audit.events[1].Labels["environment_id"])
			require.Equal(t, "sub/log", audit.events[1].Metadata.Fields["path"].GetStringValue())
			if tc.method == "GET" {
				require.Equal(t, payload, w.Body.Bytes())
				require.Contains(t, w.Header().Get("Content-Disposition"), "attachment")
			}
		})
	}
}

func TestFileUploadSize(t *testing.T) {
	for _, tc := range []struct {
		length int64
		query  string
		size   int64
		valid  bool
	}{
		{-1, "&size=9", 9, true}, {9, "&size=9", 9, true}, {9, "", 9, true},
		{-1, "", 0, false}, {8, "&size=9", 0, false}, {-1, "&size=33554433", 0, false},
	} {
		r := httptest.NewRequest(http.MethodPut, "/upload?path=file"+tc.query, nil)
		r.ContentLength = tc.length
		req, err := parseFileRequest(r, "upload")
		if tc.valid {
			require.NoError(t, err)
			require.Equal(t, tc.size, req.Size)
		} else {
			require.Error(t, err)
		}
	}
}

func TestPreviewRequiresAuditBeforeResponse(t *testing.T) {
	h := instanceFileHandler{targets: &fileTargetStub{}, audit: &fileAuditStub{offline: true}, logger: zap.NewNop(),
		run: func(ctx context.Context, _ *componentpb.ResolveInstanceFileTargetResponse, _ sandboxfiles.Request, _ io.Reader, out io.Writer) error {
			_, ok := ctx.Deadline()
			require.True(t, ok)
			_, err := io.WriteString(out, "private file body")
			return err
		},
	}
	mux := http.NewServeMux()
	h.register(mux)
	r := httptest.NewRequest(http.MethodGet, "/api/v1/spaces/s/environments/e/components/c/instances/i/files/preview?path=log", nil)
	r = r.WithContext(middleware.SetUserToContext(r.Context(), &bklogin.UserInfo{BkUID: "u", Username: "u"}))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.NotContains(t, w.Body.String(), "private file body")
}
