package e2b

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

const (
	testAPIKey = "e2b_test_api_key"
	testToken  = "envd_test_token"
)

var bg = context.Background()

func newTestClient(t *testing.T, handler http.HandlerFunc, logger *zap.Logger) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c, err := New(Config{APIURL: srv.URL + "/", SandboxURL: srv.URL, APIKey: testAPIKey, Logger: logger})
	require.NoError(t, err)
	return c
}

func newTestSession(t *testing.T, envdVersion string, handler http.HandlerFunc) *Session {
	t.Helper()
	return &Session{client: newTestClient(t, handler, nil), sandboxID: "sbx-1", token: testToken, envdVersion: envdVersion}
}

func frame(t *testing.T, flags byte, msg any) []byte {
	t.Helper()
	payload := []byte{}
	if msg != nil {
		var err error
		payload, err = json.Marshal(msg)
		require.NoError(t, err)
	}
	buf := make([]byte, envelopeHeaderSize+len(payload))
	buf[0] = flags
	binary.BigEndian.PutUint32(buf[1:envelopeHeaderSize], uint32(len(payload)))
	copy(buf[envelopeHeaderSize:], payload)
	return buf
}

func dataEvent(stdout, stderr string) map[string]any {
	return map[string]any{"event": map[string]any{"data": map[string]any{"stdout": []byte(stdout), "stderr": []byte(stderr)}}}
}

func endEvent(exitCode int) map[string]any {
	return map[string]any{"event": map[string]any{"end": map[string]any{"exitCode": exitCode, "exited": true, "status": fmt.Sprintf("exit status %d", exitCode)}}}
}

func writeFrames(w http.ResponseWriter, frames ...[]byte) {
	w.Header().Set("Content-Type", contentTypeConnectRPC)
	for _, f := range frames {
		_, _ = w.Write(f)
	}
}

func TestNew_RequiresConfig(t *testing.T) {
	for _, cfg := range []Config{
		{SandboxURL: "http://s", APIKey: "k"},
		{APIURL: "http://a", APIKey: "k"},
		{APIURL: "http://a", SandboxURL: "http://s"},
	} {
		_, err := New(cfg)
		require.Error(t, err)
	}
}

func TestConnectSandbox(t *testing.T) {
	var gotMethod, gotPath, gotKey, gotBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotKey = r.Method, r.URL.Path, r.Header.Get("X-API-Key")
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"sandboxID":"sbx-1","envdVersion":"0.5.8","envdAccessToken":"` + testToken + `"}`))
	}, nil)

	sess, err := c.ConnectSandbox(bg, "sbx-1")
	require.NoError(t, err)
	assert.Equal(t, http.MethodGet, gotMethod)
	assert.Equal(t, "/sandboxes/sbx-1", gotPath)
	assert.Equal(t, testAPIKey, gotKey)
	assert.Empty(t, gotBody)
	assert.Equal(t, "sbx-1", sess.SandboxID())
	assert.Equal(t, "0.5.8", sess.EnvdVersion())
	assert.Equal(t, testToken, sess.token)
}

func TestConnectSandbox_Errors(t *testing.T) {
	t.Run("404", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) }, nil)
		_, err := c.ConnectSandbox(bg, "sbx-x")
		require.ErrorIs(t, err, ErrSandboxNotFound)
	})
	t.Run("500", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(strings.Repeat("x", 4096)))
		}, nil)
		_, err := c.ConnectSandbox(bg, "sbx-1")
		var he *HTTPError
		require.ErrorAs(t, err, &he)
		assert.Equal(t, http.StatusInternalServerError, he.StatusCode)
		assert.Len(t, he.Body, maxErrorBody)
		assert.Contains(t, he.Error(), "HTTP 500")
	})
	t.Run("bad json", func(t *testing.T) {
		c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("not-json")) }, nil)
		_, err := c.ConnectSandbox(bg, "sbx-1")
		require.ErrorContains(t, err, "decode connect response")
	})
	t.Run("unreachable", func(t *testing.T) {
		c, err := New(Config{APIURL: "http://127.0.0.1:1", SandboxURL: "http://127.0.0.1:1", APIKey: "k"})
		require.NoError(t, err)
		_, err = c.ConnectSandbox(bg, "sbx-1")
		require.ErrorContains(t, err, "e2b http")
	})
}

func TestSession_RunHeadersAndStream(t *testing.T) {
	sess := newTestSession(t, "0.5.8", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, pathProcessStart, r.URL.Path)
		assert.Equal(t, "sbx-1", r.Header.Get("E2b-Sandbox-Id"))
		assert.Equal(t, "49983", r.Header.Get("E2b-Sandbox-Port"))
		assert.Equal(t, testToken, r.Header.Get("X-Access-Token"))
		assert.Equal(t, "Basic cm9vdDo=", r.Header.Get("Authorization"))
		assert.Equal(t, contentTypeConnectRPC, r.Header.Get("Content-Type"))
		assert.Equal(t, "1", r.Header.Get("Connect-Protocol-Version"))
		assert.Equal(t, "5000", r.Header.Get("Connect-Timeout-Ms"))
		assert.Equal(t, keepalivePingSecond, r.Header.Get("Keepalive-Ping-Interval"))

		env, err := readEnvelope(r.Body)
		require.NoError(t, err)
		var req struct {
			Process struct {
				Cmd  string   `json:"cmd"`
				Args []string `json:"args"`
				Cwd  string   `json:"cwd"`
			} `json:"process"`
			Stdin bool `json:"stdin"`
		}
		require.NoError(t, json.Unmarshal(env.payload, &req))
		assert.Equal(t, "/bin/bash", req.Process.Cmd)
		assert.Equal(t, []string{"-c", "echo hi"}, req.Process.Args)
		assert.Equal(t, "/", req.Process.Cwd)
		assert.False(t, req.Stdin)

		writeFrames(w,
			frame(t, 0, map[string]any{"event": map[string]any{"start": map[string]any{"pid": 42}}}),
			frame(t, 0, dataEvent("hel", "")),
			frame(t, 0, dataEvent("lo\n", "warn\n")),
			frame(t, 0, endEvent(3)),
			frame(t, flagEndStream, map[string]any{}),
		)
	})

	res, err := sess.Run(bg, "echo hi", 5*time.Second)
	require.NoError(t, err)
	assert.Equal(t, &RunResult{Stdout: "hello\n", Stderr: "warn\n", ExitCode: 3}, res)
}

func TestSession_RunStreamErrors(t *testing.T) {
	cases := map[string]struct {
		frames func(t *testing.T) [][]byte
		want   string
	}{
		"end-stream error": {
			frames: func(t *testing.T) [][]byte {
				return [][]byte{frame(t, flagEndStream, map[string]any{"error": map[string]any{"code": "not_found", "message": "no such process"}})}
			},
			want: "e2b rpc: not_found: no such process",
		},
		"end-stream error without message": {
			frames: func(t *testing.T) [][]byte {
				return [][]byte{frame(t, flagEndStream, map[string]any{"error": map[string]any{"code": "internal"}})}
			},
			want: "e2b rpc: internal",
		},
		"no end event": {
			frames: func(t *testing.T) [][]byte {
				return [][]byte{frame(t, 0, dataEvent("x", "")), frame(t, flagEndStream, nil)}
			},
			want: "without end event",
		},
		"process failed": {
			frames: func(t *testing.T) [][]byte {
				return [][]byte{frame(t, 0, map[string]any{"event": map[string]any{"end": map[string]any{"exited": false, "error": "exec failed"}}})}
			},
			want: "process failed: exec failed",
		},
		"bad event": {
			frames: func(t *testing.T) [][]byte { return [][]byte{append([]byte{0, 0, 0, 0, 3}, []byte("bad")...)} },
			want:   "decode process event",
		},
		"bad end-stream": {
			frames: func(t *testing.T) [][]byte {
				return [][]byte{append([]byte{flagEndStream, 0, 0, 0, 3}, []byte("bad")...)}
			},
			want: "decode end-stream",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			frames := tc.frames(t)
			sess := newTestSession(t, "0.5.8", func(w http.ResponseWriter, _ *http.Request) { writeFrames(w, frames...) })
			_, err := sess.Run(bg, "true", time.Second)
			require.ErrorContains(t, err, tc.want)
		})
	}
}

func TestSession_RunTimeout(t *testing.T) {
	sess := newTestSession(t, "0.5.8", func(w http.ResponseWriter, r *http.Request) {
		writeFrames(w, frame(t, 0, dataEvent("partial", "")))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	_, err := sess.Run(bg, "sleep 100", 100*time.Millisecond)
	require.ErrorContains(t, err, "timed out")
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestSession_Unauthorized(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		sess := newTestSession(t, "0.5.8", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) })
		_, err := sess.Run(bg, "true", time.Second)
		require.ErrorIs(t, err, ErrUnauthorized, "run %d", code)
		require.ErrorIs(t, sess.WriteFile(bg, "/tmp/a", []byte("x")), ErrUnauthorized, "write %d", code)
	}

	sess := newTestSession(t, "0.5.8", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) })
	_, err := sess.Run(bg, "true", time.Second)
	var he *HTTPError
	require.ErrorAs(t, err, &he)
	assert.Equal(t, http.StatusBadGateway, he.StatusCode)
	assert.NotErrorIs(t, err, ErrUnauthorized)
}

func TestSession_WriteFile(t *testing.T) {
	content := []byte("line1\nline2\n")
	cases := []struct {
		version   string
		multipart bool
	}{
		{"0.5.7", false},
		{"0.6.0", false},
		{"v1.0.0-rc1", false},
		{"0.5.6", true},
		{"", true},
		{"unknown", true},
	}
	for _, tc := range cases {
		t.Run("version="+tc.version, func(t *testing.T) {
			var got []byte
			sess := newTestSession(t, tc.version, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, http.MethodPost, r.Method)
				assert.Equal(t, pathFiles, r.URL.Path)
				assert.Equal(t, "/var/tmp/bkenv/t1/s/script.sh", r.URL.Query().Get("path"))
				assert.Equal(t, "root", r.URL.Query().Get("username"))
				assert.Equal(t, testToken, r.Header.Get("X-Access-Token"))
				assert.Equal(t, "sbx-1", r.Header.Get("E2b-Sandbox-Id"))
				assert.Equal(t, envdPort, r.Header.Get("E2b-Sandbox-Port"))
				assert.Equal(t, basicAuthRoot, r.Header.Get("Authorization"))
				mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				require.NoError(t, err)
				if tc.multipart {
					assert.Equal(t, "multipart/form-data", mediaType)
					part, err := multipart.NewReader(r.Body, params["boundary"]).NextPart()
					require.NoError(t, err)
					assert.Equal(t, "file", part.FormName())
					got, _ = io.ReadAll(part)
				} else {
					assert.Equal(t, "application/octet-stream", mediaType)
					got, _ = io.ReadAll(r.Body)
				}
			})
			require.NoError(t, sess.WriteFile(bg, "/var/tmp/bkenv/t1/s/script.sh", content))
			assert.Equal(t, content, got)
		})
	}
}

func TestEnvelope(t *testing.T) {
	t.Run("round trip", func(t *testing.T) {
		buf, err := encodeEnvelope(map[string]string{"a": "b"})
		require.NoError(t, err)
		r := bytes.NewReader(buf)
		env, err := readEnvelope(r)
		require.NoError(t, err)
		assert.False(t, env.endStream())
		assert.JSONEq(t, `{"a":"b"}`, string(env.payload))
		_, err = readEnvelope(r)
		require.ErrorIs(t, err, io.EOF)
	})
	t.Run("encode error", func(t *testing.T) {
		_, err := encodeEnvelope(make(chan int))
		require.Error(t, err)
	})
	t.Run("end stream flag", func(t *testing.T) {
		env, err := readEnvelope(bytes.NewReader(frame(t, flagEndStream, nil)))
		require.NoError(t, err)
		assert.True(t, env.endStream())
		require.NoError(t, endStreamError(env.payload))
		require.NoError(t, endStreamError([]byte(`{}`)))
	})
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"compressed":       {data: []byte{flagCompressed, 0, 0, 0, 0}, want: "compressed"},
		"too large":        {data: []byte{0, 0xff, 0xff, 0xff, 0xff}, want: "too large"},
		"truncated header": {data: []byte{0, 0}, want: "truncated envelope header"},
		"truncated body":   {data: []byte{0, 0, 0, 0, 4, 'a'}, want: "truncated envelope"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readEnvelope(bytes.NewReader(tc.data))
			require.ErrorContains(t, err, tc.want)
			assert.False(t, errors.Is(err, io.EOF))
		})
	}
}

func TestTailBuffer(t *testing.T) {
	var b tailBuffer
	b.write(bytes.Repeat([]byte("a"), outputLimit))
	b.write([]byte("tail"))
	assert.Len(t, b.String(), outputLimit)
	assert.True(t, strings.HasSuffix(b.String(), "tail"))
}

func TestVersionAtLeast(t *testing.T) {
	cases := map[string]bool{
		"0.5.7":        true,
		"0.5.8":        true,
		"0.6.0":        true,
		"1.0.0":        true,
		" v0.5.7+meta": true,
		"0.5.6":        false,
		"0.4.9":        false,
		"0.5":          false,
		"0.x.7":        false,
		"":             false,
	}
	for v, want := range cases {
		assert.Equal(t, want, versionAtLeast(v, octetStreamUploadVersion), v)
	}
}

func TestLogsExcludeSecrets(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/sandboxes/sbx-1":
			_, _ = w.Write([]byte(`{"sandboxID":"sbx-1","envdVersion":"0.5.8","envdAccessToken":"` + testToken + `"}`))
		case pathProcessStart:
			writeFrames(w, frame(t, 0, endEvent(0)), frame(t, flagEndStream, nil))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}, zap.New(core))

	sess, err := c.ConnectSandbox(bg, "sbx-1")
	require.NoError(t, err)
	_, err = sess.Run(bg, "echo secret-cmd", time.Second)
	require.NoError(t, err)
	require.NoError(t, sess.WriteFile(bg, "/etc/app.conf", []byte("password=secret-content")))

	require.Equal(t, 3, logs.Len())
	for _, entry := range logs.All() {
		dump := entry.Message + fmt.Sprint(entry.ContextMap())
		for _, secret := range []string{testAPIKey, testToken, "secret-cmd", "secret-content"} {
			assert.NotContains(t, dump, secret)
		}
		assert.Equal(t, "sbx-1", entry.ContextMap()["sandbox_id"])
	}
}

func TestConnectSandboxInNamespace(t *testing.T) {
	var gotNS string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotNS = r.Header.Get("X-Sandbox-Namespace")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"sandboxID":"sbx-1","envdVersion":"0.5.13","envdAccessToken":"` + testToken + `"}`))
	}, nil)

	sess, err := c.ConnectSandboxInNamespace(bg, "bkenv-sbx-space1", "sbx-1")
	require.NoError(t, err)
	assert.Equal(t, "bkenv-sbx-space1", gotNS)
	assert.Equal(t, "bkenv-sbx-space1", sess.Namespace())
	assert.Equal(t, "0.5.13", sess.EnvdVersion())

	// 空命名空间不发送 X-Sandbox-Namespace 头
	_, err = c.ConnectSandbox(bg, "sbx-1")
	require.NoError(t, err)
	assert.Empty(t, gotNS)
}

func TestSession_StatAndErrors(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		sess := newTestSession(t, "0.5.13", func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, pathFilesystemStat, r.URL.Path)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
			assert.Equal(t, "1", r.Header.Get("Connect-Protocol-Version"))
			assert.Equal(t, basicAuth("user00"), r.Header.Get("Authorization"))
			var body map[string]string
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			assert.Equal(t, "/data/home/user00/app.log", body["path"])
			_, _ = w.Write([]byte(`{"entry":{"name":"app.log","type":"FILE_TYPE_FILE","path":"/data/home/user00/app.log","size":"2048","mode":420,"modifiedTime":"2026-12-08T10:00:00Z"}}`))
		})
		info, err := sess.Stat(bg, "/data/home/user00/app.log", "user00")
		require.NoError(t, err)
		assert.Equal(t, "app.log", info.Name)
		assert.Equal(t, "FILE_TYPE_FILE", info.Type)
		assert.Equal(t, int64(2048), info.Size)
		assert.Equal(t, uint32(0o644), info.Mode)
		assert.Equal(t, int64(1796724000), info.ModifiedTime.Unix())
	})

	for _, tc := range []struct {
		status int
		code   string
	}{
		{http.StatusNotFound, "not_found"},
		{http.StatusForbidden, "permission_denied"},
		{http.StatusBadRequest, "invalid_argument"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			sess := newTestSession(t, "0.5.13", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{"code":"` + tc.code + `","message":"detail"}`))
			})
			_, err := sess.Stat(bg, "/data/home/user00/x", "user00")
			var rpcErr *RPCError
			require.ErrorAs(t, err, &rpcErr)
			assert.Equal(t, tc.code, rpcErr.Code)
			assert.Equal(t, "detail", rpcErr.Message)
		})
	}

	t.Run("unauthorized 401", func(t *testing.T) {
		sess := newTestSession(t, "0.5.13", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		})
		_, err := sess.Stat(bg, "/data/home/user00/x", "user00")
		require.ErrorIs(t, err, ErrUnauthorized)
	})
}

func TestSession_ListDir(t *testing.T) {
	sess := newTestSession(t, "0.5.13", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, pathFilesystemListDir, r.URL.Path)
		assert.Equal(t, basicAuth("user00"), r.Header.Get("Authorization"))
		var body struct {
			Path  string `json:"path"`
			Depth int    `json:"depth"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "/data/home/user00", body.Path)
		assert.Equal(t, 1, body.Depth)
		_, _ = w.Write([]byte(`{"entries":[
			{"name":"dir1","type":"FILE_TYPE_DIRECTORY","path":"/data/home/user00/dir1","size":4096,"mode":493,"modifiedTime":"2026-12-08T10:00:00Z"},
			{"name":"a.txt","type":"FILE_TYPE_FILE","path":"/data/home/user00/a.txt","size":"12","mode":420,"modifiedTime":"2026-12-08T10:01:00Z"}
		]}`))
	})
	entries, err := sess.ListDir(bg, "/data/home/user00", "user00")
	require.NoError(t, err)
	require.Len(t, entries, 2)
	assert.Equal(t, "dir1", entries[0].Name)
	assert.Equal(t, int64(4096), entries[0].Size)
	assert.Equal(t, "a.txt", entries[1].Name)
	assert.Equal(t, int64(12), entries[1].Size)
}

func TestSession_DownloadFile(t *testing.T) {
	payload := []byte("0123456789abcdef")
	sess := newTestSession(t, "0.5.13", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, pathFiles, r.URL.Path)
		assert.Equal(t, "/data/home/user00/a.bin", r.URL.Query().Get("path"))
		assert.Equal(t, "user00", r.URL.Query().Get("username"))
		assert.Equal(t, basicAuth("user00"), r.Header.Get("Authorization"))
		_, _ = w.Write(payload)
	})

	t.Run("full", func(t *testing.T) {
		var buf bytes.Buffer
		require.NoError(t, sess.DownloadFile(bg, "/data/home/user00/a.bin", "user00", &buf, int64(len(payload))))
		assert.Equal(t, payload, buf.Bytes())
	})
	t.Run("exceeds maxBytes", func(t *testing.T) {
		var buf bytes.Buffer
		err := sess.DownloadFile(bg, "/data/home/user00/a.bin", "user00", &buf, 8)
		require.ErrorIs(t, err, ErrFileTooLarge)
		assert.Equal(t, payload[:8], buf.Bytes())
	})
	t.Run("not found", func(t *testing.T) {
		s404 := newTestSession(t, "0.5.13", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		})
		err := s404.DownloadFile(bg, "/data/home/user00/missing", "user00", io.Discard, 1024)
		var he *HTTPError
		require.ErrorAs(t, err, &he)
		assert.Equal(t, http.StatusNotFound, he.StatusCode)
	})
}

func TestSession_UploadFile(t *testing.T) {
	content := []byte("stream-upload-body")
	for _, tc := range []struct {
		version   string
		multipart bool
	}{
		{"0.5.13", false},
		{"0.5.6", true},
	} {
		t.Run("version="+tc.version, func(t *testing.T) {
			var got []byte
			var gotLen int64
			sess := newTestSession(t, tc.version, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "user00", r.URL.Query().Get("username"))
				assert.Equal(t, basicAuth("user00"), r.Header.Get("Authorization"))
				gotLen = r.ContentLength
				mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				require.NoError(t, err)
				if tc.multipart {
					assert.Equal(t, "multipart/form-data", mediaType)
					part, err := multipart.NewReader(r.Body, params["boundary"]).NextPart()
					require.NoError(t, err)
					got, _ = io.ReadAll(part)
				} else {
					assert.Equal(t, "application/octet-stream", mediaType)
					got, _ = io.ReadAll(r.Body)
				}
			})
			err := sess.UploadFile(bg, "/data/home/user00/up.bin", "user00", bytes.NewReader(content), int64(len(content)))
			require.NoError(t, err)
			assert.Equal(t, content, got)
			if !tc.multipart {
				assert.Equal(t, int64(len(content)), gotLen)
			}
		})
	}
}

func TestSession_RunAs(t *testing.T) {
	sess := newTestSession(t, "0.5.13", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, basicAuth("user00"), r.Header.Get("Authorization"))
		env, err := readEnvelope(r.Body)
		require.NoError(t, err)
		var req struct {
			Process struct {
				Cmd  string   `json:"cmd"`
				Args []string `json:"args"`
			} `json:"process"`
		}
		require.NoError(t, json.Unmarshal(env.payload, &req))
		assert.Equal(t, "/usr/bin/sha256sum", req.Process.Cmd)
		assert.Equal(t, []string{"--", "/data/home/user00/a.bin"}, req.Process.Args)
		writeFrames(w, frame(t, 0, dataEvent("abcd  /data/home/user00/a.bin\n", "")), frame(t, 0, endEvent(0)), frame(t, flagEndStream, nil))
	})
	res, err := sess.RunAs(bg, "user00", "/usr/bin/sha256sum", []string{"--", "/data/home/user00/a.bin"}, 5*time.Second)
	require.NoError(t, err)
	assert.Equal(t, 0, res.ExitCode)
	assert.Equal(t, "abcd  /data/home/user00/a.bin\n", res.Stdout)
}
