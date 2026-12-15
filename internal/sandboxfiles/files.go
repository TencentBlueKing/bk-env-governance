// Package sandboxfiles 经 E2B/envd 数据面在沙箱实例内执行受限的文件操作。
package sandboxfiles

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// 文件传输、文本预览的字节上限和实例内允许访问的根目录。
const (
	MaxFileSize    = 32 << 20
	MaxPreviewSize = 256 << 10
	Root           = "/data/home/user00"

	opList     = "list"
	opPreview  = "preview"
	opDownload = "download"
	opUpload   = "upload"
	opChecksum = "checksum"
)

// 文件错误供网关映射用户可见的 HTTP 状态。
var (
	ErrInvalid     = errors.New("文件请求参数无效")
	ErrForbidden   = errors.New("无法访问此文件或目录")
	ErrNotFound    = errors.New("文件或目录不存在")
	ErrConflict    = errors.New("同名文件已存在")
	ErrTooLarge    = errors.New("文件或目录超过大小限制")
	ErrUnavailable = errors.New("实例文件服务不可用")
)

// Request 的 Path 为根目录内的相对路径，Size 为上传文件的完整字节数。
type Request struct {
	Operation, Path, Search, Algorithm string
	Page, PageSize                     int
	Overwrite                          bool
	Size                               int64
}

// Validate 校验请求路径与操作参数。
func Validate(req Request) error {
	if len(req.Path) > 4096 || !utf8.ValidString(req.Path) || strings.ContainsAny(req.Path, "\x00\\") {
		return ErrInvalid
	}
	if req.Path == "" && req.Operation != opList {
		return ErrInvalid
	}
	if req.Path != "" {
		for _, part := range strings.Split(req.Path, "/") {
			if part == "" || part == "." || part == ".." || len(part) > 255 {
				return ErrInvalid
			}
		}
	}
	switch req.Operation {
	case opList:
		if req.Page < 0 || req.Page > 1_000_000 || req.PageSize < 0 || req.PageSize > 100 {
			return ErrInvalid
		}
		if len(req.Search) > 255 || strings.ContainsRune(req.Search, 0) || !utf8.ValidString(req.Search) {
			return ErrInvalid
		}
	case opUpload:
		if req.Size < 0 {
			return ErrInvalid
		}
		if req.Size > MaxFileSize {
			return ErrTooLarge
		}
	case opChecksum:
		if req.Algorithm != "md5" && req.Algorithm != "sha256" {
			return ErrInvalid
		}
	case opDownload, opPreview:
	default:
		return ErrInvalid
	}
	return nil
}
