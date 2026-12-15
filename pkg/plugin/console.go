package plugin

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/protobuf/types/known/structpb"

	"github.com/Tencent/bk-env-governance/pkg/auth"
)

// CustomActionOpenConsole 沙箱插件申请 WebConsole 会话的内部自定义动作名。
const CustomActionOpenConsole = "open_console"

// ConsoleSessionRequest 经插件申请组件实例 WebConsole 会话的同步请求。
// 所有业务归属字段与操作人均由上游服务在鉴权后注入，不信任外部输入。
type ConsoleSessionRequest struct {
	PluginService string
	Provider      string
	ComponentType string
	ComponentID   string
	InstanceType  string
	SpaceID       string
	EnvironmentID string
	Operator      string
	InstanceName  string
	Timeout       int32
}

// ConsoleSessionResult 插件返回的临时终端会话信息（不含集群/命名空间/Pod/session_id）。
type ConsoleSessionResult struct {
	ConsoleURL       string
	ExpiresInSeconds int64
	BCSRequestID     string
	InstanceName     string
}

// ConsolePluginError 插件执行 open_console 返回的业务错误，保留错误码供调用方映射 HTTP/gRPC 状态码。
type ConsolePluginError struct {
	Code    string
	Message string
}

func (e *ConsolePluginError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("plugin open_console failed (%s)", e.Code)
}

// ClientConsole 经 Plugin Manager 的 ExecuteAction 同步调用插件的 open_console 动作。
type ClientConsole struct {
	Client Client
}

// OpenConsoleSession 申请目标沙箱实例的一次性 WebConsole 会话链接。
func (c ClientConsole) OpenConsoleSession(
	ctx context.Context,
	req *ConsoleSessionRequest,
) (*ConsoleSessionResult, error) {
	if c.Client == nil {
		return nil, fmt.Errorf("plugin client is not configured")
	}
	if req == nil {
		return nil, fmt.Errorf("console session request is required")
	}
	actionPayload := map[string]any{
		"name": CustomActionOpenConsole,
		"params": map[string]any{
			"instance_name": strings.TrimSpace(req.InstanceName),
		},
	}
	cfgStruct, err := structpb.NewStruct(map[string]any{
		"provider":            req.Provider,
		"component_type":      req.ComponentType,
		"instance_type":       req.InstanceType,
		ConfigKeyCustomAction: actionPayload,
	})
	if err != nil {
		return nil, fmt.Errorf("encode console action request: %w", err)
	}
	reqCtx := map[string]string{
		"space_id":                        req.SpaceID,
		auth.ExecutionContextLastEditedBy: req.Operator,
	}
	if req.EnvironmentID != "" {
		reqCtx["environment_id"] = req.EnvironmentID
	}

	resp, err := c.Client.ExecuteComponent(ctx, &ExecuteComponentRequest{
		Action:        ActionCustomAction,
		PluginService: req.PluginService,
		ProviderType:  req.Provider,
		ComponentID:   req.ComponentID,
		ComponentType: req.ComponentType,
		InstanceType:  req.InstanceType,
		Config:        cfgStruct,
		Context:       reqCtx,
		Timeout:       req.Timeout,
	})
	if err != nil {
		return nil, fmt.Errorf("调用插件 open_console 失败: %w", err)
	}
	if !resp.Success {
		return nil, &ConsolePluginError{
			Code:    resp.ErrorCode,
			Message: resp.ErrorMessage,
		}
	}
	if resp.Output == nil {
		return nil, fmt.Errorf("插件 open_console 返回空输出")
	}
	fields := resp.Output.AsMap()
	consoleURL, _ := fields["console_url"].(string)
	consoleURL = strings.TrimSpace(consoleURL)
	if consoleURL == "" {
		return nil, fmt.Errorf("插件 open_console 未返回终端链接")
	}
	expiresIn, _ := fields["expires_in_seconds"].(float64)
	bcsRequestID, _ := fields["bcs_request_id"].(string)
	instName, _ := fields["instance_name"].(string)
	if instName == "" {
		instName = req.InstanceName
	}
	return &ConsoleSessionResult{
		ConsoleURL:       consoleURL,
		ExpiresInSeconds: int64(expiresIn),
		BCSRequestID:     strings.TrimSpace(bcsRequestID),
		InstanceName:     strings.TrimSpace(instName),
	}, nil
}
