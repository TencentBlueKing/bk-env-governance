// Package client provides HTTP helpers for E2E test APIs.
package client

import (
	"context"
	"fmt"
	"net/url"
)

// PluginClient handles plugin APIs.
type PluginClient struct {
	client *Client
}

// Register registers a new plugin.
func (p *PluginClient) Register(ctx context.Context, payload map[string]interface{}) (*Response, error) {
	return p.client.DoJSON(ctx, "POST", "/api/v1/plugins", payload)
}

// Get retrieves a plugin by ID.
func (p *PluginClient) Get(ctx context.Context, pluginID string) (*Response, error) {
	return p.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/plugins/%s", pluginID), nil)
}

// List lists plugins with pagination.
func (p *PluginClient) List(ctx context.Context) (*Response, error) {
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugins?page=1&pageSize=20", nil)
}

// Update updates a plugin by ID.
func (p *PluginClient) Update(ctx context.Context, pluginID string, payload map[string]interface{}) (*Response, error) {
	return p.client.DoJSON(ctx, "PUT", fmt.Sprintf("/api/v1/plugins/%s", pluginID), payload)
}

// Delete deregisters a plugin by ID.
func (p *PluginClient) Delete(ctx context.Context, pluginID string) (*Response, error) {
	return p.client.DoJSON(ctx, "DELETE", fmt.Sprintf("/api/v1/plugins/%s", pluginID), nil)
}

// Enable enables a plugin.
func (p *PluginClient) Enable(ctx context.Context, pluginID string) (*Response, error) {
	return p.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/plugins/%s/enable", pluginID), nil)
}

// Disable disables a plugin.
func (p *PluginClient) Disable(ctx context.Context, pluginID string) (*Response, error) {
	return p.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/plugins/%s/disable", pluginID), map[string]interface{}{})
}

// Deprecate deprecates a plugin.
func (p *PluginClient) Deprecate(
	ctx context.Context,
	pluginID string,
	payload map[string]interface{},
) (*Response, error) {
	return p.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/plugins/%s/deprecate", pluginID), payload)
}

// RegisterInstance registers a new plugin instance.
func (p *PluginClient) RegisterInstance(
	ctx context.Context,
	pluginID string,
	payload map[string]interface{},
) (*Response, error) {
	return p.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/plugins/%s/instances", pluginID), payload)
}

// ListInstances lists instances for a plugin.
func (p *PluginClient) ListInstances(ctx context.Context, pluginID string) (*Response, error) {
	return p.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/plugins/%s/instances", pluginID), nil)
}

// DeregisterInstance removes a plugin instance.
func (p *PluginClient) DeregisterInstance(ctx context.Context, pluginID, instanceID string) (*Response, error) {
	return p.client.DoJSON(ctx, "DELETE", fmt.Sprintf("/api/v1/plugins/%s/instances/%s", pluginID, instanceID), nil)
}

// Heartbeat sends a heartbeat for a plugin.
func (p *PluginClient) Heartbeat(
	ctx context.Context,
	pluginID string,
	payload map[string]interface{},
) (*Response, error) {
	return p.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/plugins/%s/heartbeat", pluginID), payload)
}

// CheckHealth checks the health of a plugin.
func (p *PluginClient) CheckHealth(ctx context.Context, pluginID string) (*Response, error) {
	return p.client.DoJSON(ctx, "POST", fmt.Sprintf("/api/v1/plugins/%s/health-check", pluginID), nil)
}

// GetCapabilities retrieves capabilities for a plugin.
func (p *PluginClient) GetCapabilities(ctx context.Context, pluginID string) (*Response, error) {
	return p.client.DoJSON(ctx, "GET", fmt.Sprintf("/api/v1/plugins/%s/capabilities", pluginID), nil)
}

// Execute executes an action on a plugin.
func (p *PluginClient) Execute(ctx context.Context, payload map[string]interface{}) (*Response, error) {
	return p.client.DoJSON(ctx, "POST", "/api/v1/plugins/execute", payload)
}

// ExecuteCustom executes a custom action on a plugin.
func (p *PluginClient) ExecuteCustom(ctx context.Context, payload map[string]interface{}) (*Response, error) {
	return p.client.DoJSON(ctx, "POST", "/api/v1/plugins/execute-custom", payload)
}

// ExecuteAction calls the plugin execute endpoint with full action parameters.
func (p *PluginClient) ExecuteAction(
	ctx context.Context,
	pluginName, action, componentType, componentID string,
	config map[string]interface{},
) (*Response, error) {
	payload := map[string]interface{}{
		"pluginService": pluginName,
		"action":        action,
		"componentType": componentType,
		"componentId":   componentID,
	}
	if config != nil {
		payload["config"] = config
	}
	return p.client.DoJSON(ctx, "POST", "/api/v1/plugins/execute", payload)
}

// --- Plugin resource queries (gateway → plugin-server PluginResourceService) ---

// ListCommonCountries returns the static country code table (no external dependency).
func (p *PluginClient) ListCommonCountries(ctx context.Context) (*Response, error) {
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/common/countries", nil)
}

// ListCommonProvinces returns provinces for the given countryId (OpenAPI query: countryId).
func (p *PluginClient) ListCommonProvinces(ctx context.Context, countryID int32) (*Response, error) {
	path := fmt.Sprintf("/api/v1/plugin-resources/common/provinces?countryId=%d", countryID)
	return p.client.DoJSON(ctx, "GET", path, nil)
}

// ListCommonISPs returns the static ISP code table.
func (p *PluginClient) ListCommonISPs(ctx context.Context) (*Response, error) {
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/common/isps", nil)
}

// ListCmdbBusinessGroups calls CMDB business groups (requires cmdb in plugin-server config).
func (p *PluginClient) ListCmdbBusinessGroups(ctx context.Context) (*Response, error) {
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/cmdb/business-groups", nil)
}

// SearchCmdbBusinessDepartments searches CMDB business departments.
func (p *PluginClient) SearchCmdbBusinessDepartments(
	ctx context.Context,
	businessDepartmentName string,
) (*Response, error) {
	q := url.Values{}
	if businessDepartmentName != "" {
		q.Set("businessDepartmentName", businessDepartmentName)
	}
	q.Set("limit", "50")
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/cmdb/business-departments?"+q.Encode(), nil)
}

// SearchCmdbOperationProducts calls CMDB operation product query (filters optional).
func (p *PluginClient) SearchCmdbOperationProducts(ctx context.Context) (*Response, error) {
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/cmdb/operation-products", nil)
}

// SearchCmdbBusinessLevel1 calls CMDB level-1 business search（过滤条件可选，无过滤时默认分页）。
func (p *PluginClient) SearchCmdbBusinessLevel1(ctx context.Context, businessLevel1Name string) (*Response, error) {
	q := url.Values{}
	if businessLevel1Name != "" {
		q.Set("businessLevel1Name", businessLevel1Name)
	}
	q.Set("limit", "50")
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/cmdb/business-level1?"+q.Encode(), nil)
}

// SearchCmdbBusinessLevel2 calls CMDB level-2 business search（过滤条件可选，无过滤时默认分页）。
func (p *PluginClient) SearchCmdbBusinessLevel2(ctx context.Context, businessLevel2Name string) (*Response, error) {
	q := url.Values{}
	if businessLevel2Name != "" {
		q.Set("businessLevel2Name", businessLevel2Name)
	}
	q.Set("limit", "50")
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/cmdb/business-level2?"+q.Encode(), nil)
}

// SelectTcaplusSchemaBranches 调用表单下拉的 Tcaplus 表结构分支查询（gateway select 端点，返回 [{label, value}]）。
// params 可含 bk_biz_id / space_id / credential_id / project / repo。
func (p *PluginClient) SelectTcaplusSchemaBranches(ctx context.Context, params map[string]string) (*Response, error) {
	q := url.Values{}
	for key, value := range params {
		if value != "" {
			q.Set(key, value)
		}
	}
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/select/tcaplus-schema/branches?"+q.Encode(), nil)
}

// SelectTcaplusSets 调用表单下拉的 Tcaplus Set 查询（gateway select 端点，返回 [{label, value}]）。
// params 可含 app_id / space_id / credential_id。
func (p *PluginClient) SelectTcaplusSets(ctx context.Context, params map[string]string) (*Response, error) {
	q := url.Values{}
	for key, value := range params {
		if value != "" {
			q.Set(key, value)
		}
	}
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/select/tcaplus-sets?"+q.Encode(), nil)
}

// GetTcaplusSetsLegacyRoute 请求已下线的 grpc-gateway Tcaplus Set 路由，用于断言不可访问。
func (p *PluginClient) GetTcaplusSetsLegacyRoute(ctx context.Context, appID string) (*Response, error) {
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/tcaplus/sets?appId="+url.QueryEscape(appID), nil)
}

// GetTcaplusSchemaLegacyRoute 请求已下线的 grpc-gateway Tcaplus 表结构路由（suffix 如 "branches?bkBizId=1"），用于断言不可访问。
func (p *PluginClient) GetTcaplusSchemaLegacyRoute(ctx context.Context, suffix string) (*Response, error) {
	return p.client.DoJSON(ctx, "GET", "/api/v1/plugin-resources/tcaplus-schema/"+suffix, nil)
}
