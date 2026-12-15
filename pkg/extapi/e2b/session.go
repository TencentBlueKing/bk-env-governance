package e2b

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	pathProcessStart      = "/process.Process/Start"
	pathFilesystemStat    = "/filesystem.Filesystem/Stat"
	pathFilesystemListDir = "/filesystem.Filesystem/ListDir"
	pathFiles             = "/files"
	// basicAuthRoot 为 base64("root:")，指定 envd 以 root 执行。
	basicAuthRoot = "Basic cm9vdDo="
)

// Session 单个沙箱的数据面会话，持有一次 connect 获取的 envd 令牌。
type Session struct {
	client      *Client
	sandboxID   string
	namespace   string
	token       string
	envdVersion string
}

// SandboxID 返回会话对应的沙箱 ID。
func (s *Session) SandboxID() string { return s.sandboxID }

// Namespace 返回 connect 时指定的沙箱命名空间。
func (s *Session) Namespace() string { return s.namespace }

// EnvdVersion 返回 connect 时上报的 envd 版本。
func (s *Session) EnvdVersion() string { return s.envdVersion }

// Run 以 root 执行 /bin/bash -c cmd，读流至进程结束，聚合 stdout / stderr 与退出码。
// 仅用于短命令；timeout 到期时取消请求并返回错误。
func (s *Session) Run(ctx context.Context, cmd string, timeout time.Duration) (*RunResult, error) {
	return s.RunAs(ctx, defaultUser, "/bin/bash", []string{"-c", cmd}, timeout)
}

// RunAs 以指定用户直接执行可执行文件与参数数组（不经 shell 拼接，避免命令注入）。
func (s *Session) RunAs(
	ctx context.Context, user, cmd string, args []string, timeout time.Duration,
) (*RunResult, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	if args == nil {
		args = []string{}
	}
	body, err := encodeEnvelope(map[string]any{
		"process": map[string]any{"cmd": cmd, "args": args, "cwd": "/"},
		"stdin":   false,
	})
	if err != nil {
		return nil, err
	}
	req, err := s.newRequestWithMethod(ctx, http.MethodPost, pathProcessStart, nil, user, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentTypeConnectRPC)
	req.Header.Set("Connect-Protocol-Version", "1")
	if timeout > 0 {
		req.Header.Set("Connect-Timeout-Ms", strconv.FormatInt(timeout.Milliseconds(), 10))
	}
	req.Header.Set("Keepalive-Ping-Interval", keepalivePingSecond)
	resp, err := s.client.do(req, s.sandboxID)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := checkDataPlaneStatus(resp); err != nil {
		return nil, err
	}
	result, err := readProcessStream(resp.Body)
	if err != nil && ctx.Err() != nil {
		return nil, fmt.Errorf("e2b: command timed out after %s: %w", timeout, ctx.Err())
	}
	return result, err
}

// Stat 查询沙箱内指定路径的元数据。
func (s *Session) Stat(ctx context.Context, path, user string) (*FileInfo, error) {
	var resp struct {
		Entry *rawEntryInfo `json:"entry"`
	}
	if err := s.doFilesystemRPC(ctx, pathFilesystemStat, user, map[string]any{"path": path}, &resp); err != nil {
		return nil, err
	}
	if resp.Entry == nil {
		return nil, fmt.Errorf("e2b: empty stat entry")
	}
	info := resp.Entry.toFileInfo()
	return &info, nil
}

// ListDir 列举沙箱内指定目录的直接子项（depth=1）。
func (s *Session) ListDir(ctx context.Context, path, user string) ([]FileInfo, error) {
	var resp struct {
		Entries []rawEntryInfo `json:"entries"`
	}
	err := s.doFilesystemRPC(ctx, pathFilesystemListDir, user, map[string]any{"path": path, "depth": 1}, &resp)
	if err != nil {
		return nil, err
	}
	items := make([]FileInfo, 0, len(resp.Entries))
	for i := range resp.Entries {
		items = append(items, resp.Entries[i].toFileInfo())
	}
	return items, nil
}

// DownloadFile 流式下载沙箱内文件到 dst；maxBytes > 0 且响应超出该上限时提前中止并返回 ErrFileTooLarge。
func (s *Session) DownloadFile(ctx context.Context, path, user string, dst io.Writer, maxBytes int64) error {
	if user == "" {
		user = defaultUser
	}
	if dst == nil {
		dst = io.Discard
	}
	query := url.Values{"path": {path}, "username": {user}}
	req, err := s.newRequestWithMethod(ctx, http.MethodGet, pathFiles, query, user, nil)
	if err != nil {
		return err
	}
	resp, err := s.client.do(req, s.sandboxID)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := checkDataPlaneStatus(resp); err != nil {
		return err
	}
	if maxBytes > 0 {
		n, err := io.Copy(dst, io.LimitReader(resp.Body, maxBytes))
		if err != nil {
			return err
		}
		if n == maxBytes {
			var probe [1]byte
			m, readErr := resp.Body.Read(probe[:])
			if m > 0 {
				return ErrFileTooLarge
			}
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return readErr
			}
		}
		return nil
	}
	_, err = io.Copy(dst, resp.Body)
	return err
}

// WriteFile 以 root 身份写入文件（父目录由 envd 自动创建）。
// envd ≥ 0.5.7 使用 octet-stream，否则使用 multipart 字段 file。
func (s *Session) WriteFile(ctx context.Context, path string, data []byte) error {
	return s.UploadFile(ctx, path, defaultUser, bytes.NewReader(data), int64(len(data)))
}

// UploadFile 以指定用户流式上传文件；envd ≥ 0.5.7 直接走 application/octet-stream，旧版本流式回退 multipart/form-data。
func (s *Session) UploadFile(ctx context.Context, path, user string, src io.Reader, size int64) error {
	if user == "" {
		user = defaultUser
	}
	if src == nil {
		src = bytes.NewReader(nil)
	}
	query := url.Values{"path": {path}, "username": {user}}
	if versionAtLeast(s.envdVersion, octetStreamUploadVersion) {
		req, err := s.newRequestWithMethod(ctx, http.MethodPost, pathFiles, query, user, src)
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/octet-stream")
		if size >= 0 {
			req.ContentLength = size
		}
		resp, err := s.client.do(req, s.sandboxID)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		return checkDataPlaneStatus(resp)
	}

	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		part, err := mw.CreateFormFile("file", path)
		if err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		if _, err := io.Copy(part, src); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = pw.CloseWithError(mw.Close())
	}()
	req, err := s.newRequestWithMethod(ctx, http.MethodPost, pathFiles, query, user, pr)
	if err != nil {
		_ = pr.Close()
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := s.client.do(req, s.sandboxID)
	if err != nil {
		_ = pr.Close()
		return err
	}
	defer resp.Body.Close()
	return checkDataPlaneStatus(resp)
}

func (s *Session) doFilesystemRPC(
	ctx context.Context, rpcPath, user string, payload any, out any,
) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := s.newRequestWithMethod(ctx, http.MethodPost, rpcPath, nil, user, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	resp, err := s.client.do(req, s.sandboxID)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return decodeUnaryError(resp)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("e2b: decode %s response: %w", rpcPath, err)
	}
	return nil
}

func (s *Session) newRequestWithMethod(
	ctx context.Context, method, path string, query url.Values, user string, body io.Reader,
) (*http.Request, error) {
	target := s.client.sandboxURL + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("E2b-Sandbox-Id", s.sandboxID)
	req.Header.Set("E2b-Sandbox-Port", envdPort)
	req.Header.Set("X-Access-Token", s.token)
	req.Header.Set("Authorization", basicAuth(user))
	return req, nil
}

func basicAuth(user string) string {
	if user == "" || user == defaultUser {
		return basicAuthRoot
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"))
}

func decodeUnaryError(resp *http.Response) error {
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("%w: %w", ErrUnauthorized, readHTTPError(resp))
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	var rpcErr RPCError
	if json.Unmarshal(body, &rpcErr) == nil && rpcErr.Code != "" {
		return &rpcErr
	}
	httpErr := &HTTPError{StatusCode: resp.StatusCode, Body: string(body)}
	if resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%w: %w", ErrUnauthorized, httpErr)
	}
	return httpErr
}

// flexInt64 兼容 proto3 JSON 将 int64 编码为字符串或数字两种形态。
type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return err
	}
	*f = flexInt64(v)
	return nil
}

type rawEntryInfo struct {
	Name          string    `json:"name"`
	Type          string    `json:"type"`
	Path          string    `json:"path"`
	Size          flexInt64 `json:"size"`
	Mode          uint32    `json:"mode"`
	Permissions   string    `json:"permissions"`
	Owner         string    `json:"owner"`
	Group         string    `json:"group"`
	ModifiedTime  string    `json:"modifiedTime"`
	SymlinkTarget string    `json:"symlinkTarget"`
}

func (r *rawEntryInfo) toFileInfo() FileInfo {
	var modTime time.Time
	if r.ModifiedTime != "" {
		if t, err := time.Parse(time.RFC3339Nano, r.ModifiedTime); err == nil {
			modTime = t
		}
	}
	return FileInfo{
		Name:          r.Name,
		Type:          r.Type,
		Path:          r.Path,
		Size:          int64(r.Size),
		Mode:          r.Mode,
		Permissions:   r.Permissions,
		Owner:         r.Owner,
		Group:         r.Group,
		ModifiedTime:  modTime,
		SymlinkTarget: r.SymlinkTarget,
	}
}

func checkDataPlaneStatus(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fmt.Errorf("%w: %w", ErrUnauthorized, readHTTPError(resp))
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return readHTTPError(resp)
	}
	return nil
}

// processEvent envd StartResponse 的 JSON 形态（bytes 字段为 base64）。
type processEvent struct {
	Event struct {
		Data *struct {
			Stdout []byte `json:"stdout"`
			Stderr []byte `json:"stderr"`
		} `json:"data"`
		End *struct {
			ExitCode int    `json:"exitCode"`
			Exited   bool   `json:"exited"`
			Status   string `json:"status"`
			Error    string `json:"error"`
		} `json:"end"`
	} `json:"event"`
}

// readProcessStream 读取进程事件流直至 end 事件与 end-stream 信封。
func readProcessStream(r io.Reader) (*RunResult, error) {
	var stdout, stderr tailBuffer
	var result *RunResult
	for {
		env, err := readEnvelope(r)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if env.endStream() {
			if err := endStreamError(env.payload); err != nil {
				return nil, err
			}
			break
		}
		var ev processEvent
		if err := json.Unmarshal(env.payload, &ev); err != nil {
			return nil, fmt.Errorf("e2b: decode process event: %w", err)
		}
		if d := ev.Event.Data; d != nil {
			stdout.write(d.Stdout)
			stderr.write(d.Stderr)
		}
		if end := ev.Event.End; end != nil {
			if end.Error != "" && !end.Exited {
				return nil, fmt.Errorf("e2b: process failed: %s", end.Error)
			}
			result = &RunResult{ExitCode: end.ExitCode}
		}
	}
	if result == nil {
		return nil, fmt.Errorf("e2b: process stream ended without end event")
	}
	result.Stdout, result.Stderr = stdout.String(), stderr.String()
	return result, nil
}

// tailBuffer 只保留最后 outputLimit 字节。
type tailBuffer struct{ buf []byte }

func (b *tailBuffer) write(p []byte) {
	b.buf = append(b.buf, p...)
	if over := len(b.buf) - outputLimit; over > 0 {
		b.buf = append([]byte(nil), b.buf[over:]...)
	}
}

func (b *tailBuffer) String() string { return string(b.buf) }

// versionAtLeast 比较形如 0.5.7 / v0.5.7-rc1 的版本；无法解析时返回 false。
func versionAtLeast(version string, min [3]int) bool {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	if i := strings.IndexAny(version, "-+"); i >= 0 {
		version = version[:i]
	}
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return false
		}
		if n != min[i] {
			return n > min[i]
		}
	}
	return true
}
