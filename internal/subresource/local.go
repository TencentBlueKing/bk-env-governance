package subresource

import (
	"context"

	"github.com/Tencent/bk-env-governance/pkg/plugin"
)

// LocalExpander 直接调用进程内的展开实现，用于测试与内置插件。
type LocalExpander struct {
	Impl plugin.SubResourceExpander
}

// Expand 实现 Expander。
func (e LocalExpander) Expand(
	ctx context.Context, _ plugin.ExpandTarget, req *plugin.ExpandRequest,
) (*plugin.ExpandResult, error) {
	return e.Impl.ExpandSubResources(ctx, req)
}
