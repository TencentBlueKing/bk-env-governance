package sandboxfiles

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/Tencent/bk-env-governance/pkg/extapi/e2b"
)

const (
	sandboxUser      = "user00"
	tempUploadPrefix = ".bkenv-upload-"
	maxListEntries   = 100000
	checksumTimeout  = 60 * time.Second
)

// E2BSession 抽象 envd 数据面会话接口，*e2b.Session 直接满足，便于单测注入 mock。
type E2BSession interface {
	Stat(ctx context.Context, path, user string) (*e2b.FileInfo, error)
	ListDir(ctx context.Context, path, user string) ([]e2b.FileInfo, error)
	DownloadFile(ctx context.Context, path, user string, dst io.Writer, maxBytes int64) error
	UploadFile(ctx context.Context, path, user string, src io.Reader, size int64) error
	RunAs(ctx context.Context, user, cmd string, args []string, timeout time.Duration) (*e2b.RunResult, error)
}

type listItem struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Size  int64  `json:"size"`
	Mode  string `json:"mode"`
	Mtime int64  `json:"mtime"`
}

type listResponse struct {
	Items    []listItem `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"pageSize"`
}

type checksumResponse struct {
	Algorithm string `json:"algorithm"`
	Digest    string `json:"digest"`
}

// RunViaE2B 通过 envd 数据面以 user00 身份执行受限的沙箱文件操作。
func RunViaE2B(ctx context.Context, session E2BSession, req Request, input io.Reader, output io.Writer) error {
	if err := Validate(req); err != nil {
		return err
	}
	if session == nil {
		return ErrUnavailable
	}
	absPath, err := resolveRootPath(req.Path)
	if err != nil {
		return err
	}
	if output == nil {
		output = io.Discard
	}
	switch req.Operation {
	case opList:
		return runE2BList(ctx, session, absPath, req, output)
	case opPreview:
		return runE2BPreview(ctx, session, absPath, output)
	case opDownload:
		return runE2BDownload(ctx, session, absPath, output)
	case opUpload:
		return runE2BUpload(ctx, session, absPath, req, input)
	case opChecksum:
		return runE2BChecksum(ctx, session, absPath, req.Algorithm, output)
	default:
		return ErrInvalid
	}
}

func resolveRootPath(rel string) (string, error) {
	if rel != "" {
		for _, part := range strings.Split(rel, "/") {
			if strings.HasPrefix(part, tempUploadPrefix) {
				return "", ErrForbidden
			}
		}
	}
	absPath := Root
	if rel != "" {
		absPath = Root + "/" + rel
	}
	cleaned := path.Clean(absPath)
	if cleaned != Root && !strings.HasPrefix(cleaned, Root+"/") {
		return "", ErrInvalid
	}
	return cleaned, nil
}

func runE2BList(ctx context.Context, session E2BSession, absPath string, req Request, output io.Writer) error {
	entries, err := session.ListDir(ctx, absPath, sandboxUser)
	if err != nil {
		return mapE2BError(err)
	}
	if len(entries) > maxListEntries {
		return ErrTooLarge
	}
	searchLower := strings.ToLower(req.Search)
	filtered := make([]e2b.FileInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.Path == absPath {
			continue
		}
		name := entry.Name
		if name == "" {
			name = path.Base(entry.Path)
		}
		if name == "" || name == "." || name == "/" || strings.HasPrefix(name, tempUploadPrefix) {
			continue
		}
		if searchLower != "" && !strings.Contains(strings.ToLower(name), searchLower) {
			continue
		}
		entry.Name = name
		filtered = append(filtered, entry)
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].Name < filtered[j].Name })

	page := req.Page
	if page <= 0 {
		page = 1
	}
	pageSize := req.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	items := make([]listItem, 0)
	if offset < len(filtered) {
		end := offset + pageSize
		if end > len(filtered) {
			end = len(filtered)
		}
		items = make([]listItem, 0, end-offset)
		for _, entry := range filtered[offset:end] {
			var mtime int64
			if !entry.ModifiedTime.IsZero() {
				mtime = entry.ModifiedTime.Unix()
			}
			items = append(items, listItem{
				Name:  entry.Name,
				Type:  mapFileType(entry),
				Size:  entry.Size,
				Mode:  fmt.Sprintf("%04o", entry.Mode&0o7777),
				Mtime: mtime,
			})
		}
	}
	return json.NewEncoder(output).Encode(listResponse{
		Items:    items,
		Total:    len(filtered),
		Page:     page,
		PageSize: pageSize,
	})
}

func runE2BPreview(ctx context.Context, session E2BSession, absPath string, output io.Writer) error {
	info, err := session.Stat(ctx, absPath, sandboxUser)
	if err != nil {
		return mapE2BError(err)
	}
	if !isRegularFile(info) {
		return ErrForbidden
	}
	err = session.DownloadFile(ctx, absPath, sandboxUser, output, MaxPreviewSize)
	if errors.Is(err, e2b.ErrFileTooLarge) {
		// 预览允许在 MaxPreviewSize 处截断，正常返回已读取的前缀内容。
		return nil
	}
	return mapE2BError(err)
}

func runE2BDownload(ctx context.Context, session E2BSession, absPath string, output io.Writer) error {
	info, err := session.Stat(ctx, absPath, sandboxUser)
	if err != nil {
		return mapE2BError(err)
	}
	if !isRegularFile(info) {
		return ErrForbidden
	}
	if info.Size > MaxFileSize {
		return ErrTooLarge
	}
	return mapE2BError(session.DownloadFile(ctx, absPath, sandboxUser, output, MaxFileSize))
}

func runE2BUpload(ctx context.Context, session E2BSession, absPath string, req Request, input io.Reader) error {
	if req.Size > MaxFileSize {
		return ErrTooLarge
	}
	if req.Size > 0 && input == nil {
		return ErrInvalid
	}
	info, err := session.Stat(ctx, absPath, sandboxUser)
	if err == nil {
		if !isRegularFile(info) {
			return ErrForbidden
		}
		if !req.Overwrite {
			return ErrConflict
		}
	} else if mapped := mapE2BError(err); !errors.Is(mapped, ErrNotFound) {
		return mapped
	}

	if req.Size == 0 {
		if input != nil {
			var probe [1]byte
			n, readErr := input.Read(probe[:])
			if n > 0 {
				return ErrInvalid
			}
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return ErrInvalid
			}
		}
		return mapE2BError(session.UploadFile(ctx, absPath, sandboxUser, bytes.NewReader(nil), 0))
	}

	reader := &exactSizeReader{
		r:        io.LimitReader(input, req.Size+1),
		expected: req.Size,
	}
	if err := session.UploadFile(ctx, absPath, sandboxUser, reader, req.Size); err != nil {
		if errors.Is(err, ErrInvalid) {
			return ErrInvalid
		}
		return mapE2BError(err)
	}
	if reader.read != req.Size {
		return ErrInvalid
	}
	return nil
}

func runE2BChecksum(ctx context.Context, session E2BSession, absPath, algorithm string, output io.Writer) error {
	info, err := session.Stat(ctx, absPath, sandboxUser)
	if err != nil {
		return mapE2BError(err)
	}
	if !isRegularFile(info) {
		return ErrForbidden
	}
	if info.Size > MaxFileSize {
		return ErrTooLarge
	}
	cmdPath, digestLen := "/usr/bin/md5sum", 32
	if algorithm == "sha256" {
		cmdPath, digestLen = "/usr/bin/sha256sum", 64
	}
	res, err := session.RunAs(ctx, sandboxUser, cmdPath, []string{"--", absPath}, checksumTimeout)
	if err != nil {
		return mapE2BError(err)
	}
	if res == nil || res.ExitCode != 0 {
		return ErrUnavailable
	}
	fields := strings.Fields(res.Stdout)
	if len(fields) == 0 {
		return ErrUnavailable
	}
	digest := strings.ToLower(fields[0])
	if len(digest) != digestLen {
		return ErrUnavailable
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return ErrUnavailable
	}
	return json.NewEncoder(output).Encode(checksumResponse{Algorithm: algorithm, Digest: digest})
}

func isRegularFile(info *e2b.FileInfo) bool {
	return info != nil && mapFileType(*info) == "file"
}

func mapFileType(info e2b.FileInfo) string {
	if info.SymlinkTarget != "" || info.Type == "FILE_TYPE_SYMLINK" {
		return "symlink"
	}
	switch info.Type {
	case "FILE_TYPE_FILE":
		return "file"
	case "FILE_TYPE_DIRECTORY":
		return "directory"
	default:
		return "other"
	}
}

func mapE2BError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, ErrInvalid),
		errors.Is(err, ErrForbidden),
		errors.Is(err, ErrNotFound),
		errors.Is(err, ErrConflict),
		errors.Is(err, ErrTooLarge),
		errors.Is(err, ErrUnavailable):
		return err
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, e2b.ErrFileTooLarge):
		return ErrTooLarge
	case errors.Is(err, e2b.ErrSandboxNotFound):
		return ErrNotFound
	}
	var rpcErr *e2b.RPCError
	if errors.As(err, &rpcErr) {
		switch rpcErr.Code {
		case "not_found":
			return ErrNotFound
		case "permission_denied":
			return ErrForbidden
		case "invalid_argument":
			return ErrInvalid
		case "already_exists":
			return ErrConflict
		default:
			return ErrUnavailable
		}
	}
	var httpErr *e2b.HTTPError
	if errors.As(err, &httpErr) {
		switch httpErr.StatusCode {
		case http.StatusNotFound:
			return ErrNotFound
		case http.StatusForbidden:
			return ErrForbidden
		case http.StatusBadRequest:
			return ErrInvalid
		case http.StatusConflict:
			return ErrConflict
		case http.StatusRequestEntityTooLarge:
			return ErrTooLarge
		default:
			return ErrUnavailable
		}
	}
	return ErrUnavailable
}

// exactSizeReader 在流式上传时校验实际读取字节数与声明 Size 一致。
type exactSizeReader struct {
	r        io.Reader
	expected int64
	read     int64
}

func (e *exactSizeReader) Read(p []byte) (int, error) {
	n, err := e.r.Read(p)
	e.read += int64(n)
	if e.read > e.expected {
		return 0, ErrInvalid
	}
	if errors.Is(err, io.EOF) && e.read < e.expected {
		return n, ErrInvalid
	}
	return n, err
}
