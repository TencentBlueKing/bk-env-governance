package client

import (
	"context"
	"net/http"
	"net/url"
)

// ReadSandboxFile 读取文件浏览器的 JSON 或原始字节响应。
func (c *ComponentClient) ReadSandboxFile(
	ctx context.Context, base, operation string, query url.Values,
) (*Response, error) {
	return c.client.DoJSON(ctx, http.MethodGet, base+operation+"?"+query.Encode(), nil)
}
