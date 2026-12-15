package e2b

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.uber.org/zap"
)

var (
	// ErrSandboxNotFound 控制面找不到沙箱。
	ErrSandboxNotFound = errors.New("e2b: sandbox not found")
	// ErrUnauthorized 数据面返回 401 / 403，通常为 envd 令牌过期，重新 connect 后可重试。
	ErrUnauthorized = errors.New("e2b: unauthorized")
	// ErrFileTooLarge 下载或读取的文件内容超过调用方指定的字节上限。
	ErrFileTooLarge = errors.New("e2b: file exceeds size limit")
)

// RPCError Connect-RPC 协议返回的业务错误（含 unary 非 200 与 streaming end-stream）。
type RPCError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string {
	if e.Message == "" {
		return "e2b rpc: " + e.Code
	}
	return fmt.Sprintf("e2b rpc: %s: %s", e.Code, e.Message)
}

// FileInfo envd 文件系统返回的条目元数据。
type FileInfo struct {
	Name          string
	Type          string
	Path          string
	Size          int64
	Mode          uint32
	Permissions   string
	Owner         string
	Group         string
	ModifiedTime  time.Time
	SymlinkTarget string
}

// HTTPError 非预期的 HTTP 响应。
type HTTPError struct {
	StatusCode int
	Body       string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("e2b http: HTTP %d: %s", e.StatusCode, e.Body)
}

// Config 单个沙箱集群的 E2B 接入配置。
type Config struct {
	// APIURL 控制面地址（E2B_API_URL）
	APIURL string
	// SandboxURL 数据面地址（E2B_SANDBOX_URL）
	SandboxURL string
	// APIKey 平台级 API Key
	APIKey string
	// HTTPClient 为空时使用默认客户端；超时由调用方 ctx 控制
	HTTPClient *http.Client
	// Logger 为空时不输出日志
	Logger *zap.Logger
}

// RunResult 短命令执行结果：stdout / stderr 各保留末尾 outputLimit 字节。
type RunResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

const (
	envdPort            = "49983"
	defaultUser         = "root"
	outputLimit         = 64 << 10
	keepalivePingSecond = "50"
	controlPlaneTimeout = 30 * time.Second
)

// octetStreamUploadVersion 自此版本起 envd 支持 octet-stream 上传。
var octetStreamUploadVersion = [3]int{0, 5, 7}
