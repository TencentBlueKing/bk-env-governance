// Package helmrelease contains E2E coverage for Helm release workflows.
package helmrelease

import (
	"context"

	"github.com/Tencent/bk-env-governance/tests/e2e/specs/internal/testctx"

	"github.com/Tencent/bk-env-governance/tests/e2e"
)

const pluginName = "platform-plugin"

// actionResult 统一的操作结果
type actionResult struct {
	Success        bool
	Output         map[string]interface{}
	ErrorCode      string
	ErrorMessage   string
	ComponentReady bool
	ComponentPhase string
}

// executeAction 通过 gateway → plugin-server → platform-plugin 链路执行操作
func executeAction(
	ctx context.Context,
	t testctx.T,
	action, compType, compID string,
	config map[string]interface{},
) (*actionResult, error) {
	t.Helper()
	client := e2e.NewClient()
	resp, err := client.Plugin.ExecuteAction(ctx, pluginName, action, compType, compID, config)
	if err != nil {
		return nil, err
	}

	result := &actionResult{}
	if v, ok := resp.JSON["success"]; ok {
		result.Success, _ = v.(bool)
	}
	if v, ok := resp.JSON["output"]; ok {
		result.Output, _ = v.(map[string]interface{})
	}
	if v, ok := resp.JSON["errorCode"]; ok {
		result.ErrorCode, _ = v.(string)
	}
	if v, ok := resp.JSON["errorMessage"]; ok {
		result.ErrorMessage, _ = v.(string)
	}
	// protojson 默认使用 camelCase 序列化 protobuf 字段名
	if v, ok := resp.JSON["componentReady"]; ok {
		result.ComponentReady, _ = v.(bool)
	}
	if v, ok := resp.JSON["componentPhase"]; ok {
		result.ComponentPhase, _ = v.(string)
	}
	return result, nil
}
