// Package cmdb provides clients and types for CMDB integrations.
package cmdb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const (
	pathBusinessGroups      = "cmdb-service-business-domain/queryBusinessGroupInfo"
	pathBusinessDepartments = "cmdb-service-business-domain/queryBusinessDepartmentInfo"
	pathProductInfo         = "cmdb-service-business-domain/queryProductInfo"
	pathBusinessLevel1      = "cmdb-service-business-domain/queryBusinessLevel1DetailInfo"
	pathBusinessLevel2      = "cmdb-service-business-domain/queryBusinessLevel2DetailInfo"
	// CMDB 分页：单页 size 不能大于 200
	defaultScrollSize = 200
	searchPageSize    = 500
	maxCMDBPageSize   = 200
)

// Client CMDB 查询客户端
type Client interface {
	QueryBusinessGroups(ctx context.Context) ([]BusinessGroup, error)
	QueryBusinessDepartments(
		ctx context.Context,
		businessDepartmentName string,
		businessDepartmentID string,
		limit int,
	) ([]BusinessDepartment, error)
	QueryOperationProducts(ctx context.Context, filter *OperationProductFilter) ([]OperationProduct, error)
	QueryBusinessLevel1(ctx context.Context, filter *BusinessLevel1Filter, limit int) ([]BusinessLevel1, error)
	QueryBusinessLevel2(ctx context.Context, filter *BusinessLevel2Filter, limit int) ([]BusinessLevel2, error)
}

type cmdbClient struct {
	cfg        *CMDBConfig
	httpClient *http.Client
	logger     *zap.Logger
}

// NewClient 创建 CMDB 客户端
func NewClient(cfg *CMDBConfig, logger *zap.Logger) Client {
	if logger == nil {
		logger = zap.NewNop()
	}
	timeout := 10 * time.Second
	if cfg != nil && cfg.Timeout > 0 {
		timeout = cfg.Timeout
	}
	return &cmdbClient{
		cfg: cfg,
		httpClient: httplog.WrapHTTPClient(&http.Client{
			Timeout: timeout,
		}, "cmdb", logger),
		logger: logger,
	}
}

// NewClientFromPluginConfig 从 plugin-server 配置创建
func NewClientFromPluginConfig(cfg config.CMDBConfig, logger *zap.Logger) Client {
	return NewClient(&CMDBConfig{
		APIURL:  cfg.APIURL,
		AppID:   cfg.AppID,
		AppKey:  cfg.AppKey,
		Timeout: cfg.Timeout,
	}, logger)
}

func (c *cmdbClient) sign() (timestamp, signature string) {
	ts := fmt.Sprintf("%d", time.Now().Unix())
	sum := sha256.Sum256([]byte(ts + c.cfg.AppKey))
	return ts, hex.EncodeToString(sum[:])
}

func (c *cmdbClient) doRequest(ctx context.Context, path string, body interface{}) ([]byte, error) {
	if c.cfg == nil || strings.TrimSpace(c.cfg.APIURL) == "" {
		return nil, fmt.Errorf("cmdb: api_url is required")
	}
	if c.cfg.AppID == "" || c.cfg.AppKey == "" {
		return nil, fmt.Errorf("cmdb: app_id and app_key are required")
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	base := strings.TrimRight(c.cfg.APIURL, "/")
	urlStr := base + "/" + strings.TrimLeft(path, "/")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, urlStr, strings.NewReader(string(payload)))
	if err != nil {
		return nil, err
	}
	ts, sig := c.sign()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-app-id", c.cfg.AppID)
	req.Header.Set("x-timestamp", ts)
	req.Header.Set("x-signature", sig)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cmdb request: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cmdb: HTTP %d: %s", resp.StatusCode, string(raw))
	}

	return decodeCMDBEnvelope(raw)
}

// decodeCMDBEnvelope 解析 CMDB 统一响应；部分环境 code 为字符串 "0"，与数字 0 等价。
func decodeCMDBEnvelope(raw []byte) (json.RawMessage, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		return nil, fmt.Errorf("cmdb: decode envelope: %w", err)
	}
	codeRaw, ok := top["code"]
	if !ok {
		return nil, fmt.Errorf("cmdb: missing code in response")
	}
	var msg string
	if m, ok := top["message"]; ok {
		_ = json.Unmarshal(m, &msg)
	}
	var codeInt int
	var codeStr string
	switch {
	case json.Unmarshal(codeRaw, &codeInt) == nil:
		if codeInt != 0 {
			return nil, fmt.Errorf("cmdb: code=%d message=%s", codeInt, msg)
		}
	case json.Unmarshal(codeRaw, &codeStr) == nil:
		if codeStr != "" && codeStr != "0" {
			return nil, fmt.Errorf("cmdb: code=%s message=%s", codeStr, msg)
		}
	default:
		return nil, fmt.Errorf("cmdb: invalid code field in response")
	}
	data, ok := top["data"]
	if !ok {
		return nil, fmt.Errorf("cmdb: missing data in response")
	}
	return data, nil
}

func (c *cmdbClient) fetchAll(
	ctx context.Context,
	path string,
	condition interface{},
	columns []string,
) ([]json.RawMessage, error) {
	var all []json.RawMessage
	scrollID := "0"
	for {
		body := ScrollRequest{
			Condition:    condition,
			ResultColumn: columns,
			ScrollID:     scrollID,
			Size:         defaultScrollSize,
		}
		data, err := c.doRequest(ctx, path, body)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			List     []json.RawMessage `json:"list"`
			ScrollID string            `json:"scrollId"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			return nil, fmt.Errorf("cmdb: parse scroll data: %w", err)
		}
		all = append(all, parsed.List...)
		if parsed.ScrollID == "" || len(parsed.List) == 0 {
			break
		}
		scrollID = parsed.ScrollID
	}
	return all, nil
}

func (c *cmdbClient) fetchPage(
	ctx context.Context,
	path string,
	condition interface{},
	columns []string,
	size int,
) ([]json.RawMessage, error) {
	if size <= 0 {
		size = searchPageSize
	}
	if size > maxCMDBPageSize {
		size = maxCMDBPageSize
	}
	body := ScrollRequest{
		Condition:    condition,
		ResultColumn: columns,
		ScrollID:     "0",
		Size:         size,
	}
	data, err := c.doRequest(ctx, path, body)
	if err != nil {
		return nil, err
	}
	var parsed struct {
		List []json.RawMessage `json:"list"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("cmdb: parse page data: %w", err)
	}
	return parsed.List, nil
}

// fetchUpTo 循环翻页，直到积累到 limit 条记录或 CMDB 无更多数据。
// limit <= 0 时等价于 fetchAll（无上限）。
// 每次向 CMDB 请求 maxCMDBPageSize 条，内部自动拼接多页。
func (c *cmdbClient) fetchUpTo(
	ctx context.Context,
	path string,
	condition interface{},
	columns []string,
	limit int,
) ([]json.RawMessage, error) {
	var all []json.RawMessage
	scrollID := "0"
	for {
		pageSize := maxCMDBPageSize
		if limit > 0 {
			if remaining := limit - len(all); remaining <= 0 {
				break
			} else if remaining < pageSize {
				pageSize = remaining
			}
		}
		body := ScrollRequest{
			Condition:    condition,
			ResultColumn: columns,
			ScrollID:     scrollID,
			Size:         pageSize,
		}
		data, err := c.doRequest(ctx, path, body)
		if err != nil {
			return nil, err
		}
		var parsed struct {
			List     []json.RawMessage `json:"list"`
			ScrollID string            `json:"scrollId"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			return nil, fmt.Errorf("cmdb: parse scroll data: %w", err)
		}
		all = append(all, parsed.List...)
		if parsed.ScrollID == "" || len(parsed.List) == 0 {
			break
		}
		if limit > 0 && len(all) >= limit {
			break
		}
		scrollID = parsed.ScrollID
	}
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

// QueryBusinessGroups 全量 BG
func (c *cmdbClient) QueryBusinessGroups(ctx context.Context) ([]BusinessGroup, error) {
	cols := []string{"businessGroupId", "businessGroupName"}
	raws, err := c.fetchAll(ctx, pathBusinessGroups, map[string]interface{}{}, cols)
	if err != nil {
		return nil, err
	}
	out := make([]BusinessGroup, 0, len(raws))
	for _, r := range raws {
		var m map[string]interface{}
		if err := json.Unmarshal(r, &m); err != nil {
			continue
		}
		out = append(out, BusinessGroup{
			ID:   firstString(m, "businessGroupId", "id", "business_group_id"),
			Name: firstString(m, "businessGroupName", "name", "business_group_name"),
		})
	}
	return out, nil
}

// QueryBusinessDepartments 按名称或ID搜索业务部门；无过滤条件时按默认分页返回列表。
// businessDepartmentName 对应 CMDB 的 businessDepartmentName IN 条件（精确全名匹配）。
func (c *cmdbClient) QueryBusinessDepartments(
	ctx context.Context,
	businessDepartmentName string,
	businessDepartmentID string,
	limit int,
) ([]BusinessDepartment, error) {
	businessDepartmentName = strings.TrimSpace(businessDepartmentName)
	businessDepartmentID = strings.TrimSpace(businessDepartmentID)
	cond := map[string]interface{}{}
	if businessDepartmentName != "" {
		cond["businessDepartmentName"] = map[string]interface{}{
			"operator": "IN",
			"value":    []string{businessDepartmentName},
		}
	}
	if businessDepartmentID != "" {
		cond["businessDepartmentId"] = map[string]interface{}{
			"operator": "IN",
			"value":    []string{businessDepartmentID},
		}
	}
	cols := []string{"businessDepartmentId", "businessDepartmentName"}
	raws, err := c.fetchUpTo(ctx, pathBusinessDepartments, cond, cols, limit)
	if err != nil {
		return nil, err
	}
	out := make([]BusinessDepartment, 0, len(raws))
	for _, r := range raws {
		var m map[string]interface{}
		if err := json.Unmarshal(r, &m); err != nil {
			continue
		}
		out = append(out, BusinessDepartment{
			ID:   firstString(m, "businessDepartmentId", "id"),
			Name: firstString(m, "businessDepartmentName", "name"),
		})
	}
	return out, nil
}

// QueryOperationProducts 查询运营产品，覆盖 queryProductInfo 的全部查询范围和返回列。
func (c *cmdbClient) QueryOperationProducts(
	ctx context.Context,
	filter *OperationProductFilter,
) ([]OperationProduct, error) {
	cond := map[string]interface{}{}
	if filter != nil {
		if strings.TrimSpace(filter.OperationProductName) != "" {
			cond["operationProductName"] = map[string]interface{}{
				"operator": "IN",
				"value":    []string{filter.OperationProductName},
			}
		}
		if strings.TrimSpace(filter.BusinessGroupName) != "" {
			cond["businessGroupName"] = map[string]interface{}{
				"operator": "IN",
				"value":    []string{filter.BusinessGroupName},
			}
		}
		if strings.TrimSpace(filter.BusinessDepartmentName) != "" {
			cond["businessDepartmentName"] = map[string]interface{}{
				"operator": "IN",
				"value":    []string{filter.BusinessDepartmentName},
			}
		}
		if strings.TrimSpace(filter.BusinessGroupID) != "" {
			cond["businessGroupId"] = map[string]interface{}{
				"operator": "IN",
				"value":    []string{filter.BusinessGroupID},
			}
		}
		if strings.TrimSpace(filter.InitialOperationDepartmentID) != "" {
			cond["initialOperationDepartmentId"] = map[string]interface{}{
				"operator": "IN",
				"value":    []string{filter.InitialOperationDepartmentID},
			}
		}
	}
	cols := []string{
		"businessDepartmentId", "businessDepartmentName",
		"businessGroupId", "businessGroupName",
		"initialOperationDepartmentId", "initialOperationDepartmentName",
		"isVirtualDepartment",
		"operationProductId", "operationProductName",
		"planProductId", "planProductName",
		"virtualDepartmentId", "virtualDepartmentName",
		"virtualBusinessGroupId", "virtualBusinessGroupName",
		"isAbandon",
	}
	raws, err := c.fetchAll(ctx, pathProductInfo, cond, cols)
	if err != nil {
		return nil, err
	}
	out := make([]OperationProduct, 0, len(raws))
	for _, r := range raws {
		var m map[string]interface{}
		if err := json.Unmarshal(r, &m); err != nil {
			continue
		}
		out = append(out, OperationProduct{
			OperationProductID:             firstString(m, "operationProductId"),
			OperationProductName:           firstString(m, "operationProductName"),
			BusinessGroupID:                firstString(m, "businessGroupId"),
			BusinessGroupName:              firstString(m, "businessGroupName"),
			BusinessDepartmentID:           firstString(m, "businessDepartmentId"),
			BusinessDepartmentName:         firstString(m, "businessDepartmentName"),
			PlanProductID:                  firstString(m, "planProductId"),
			PlanProductName:                firstString(m, "planProductName"),
			InitialOperationDepartmentID:   firstString(m, "initialOperationDepartmentId"),
			InitialOperationDepartmentName: firstString(m, "initialOperationDepartmentName"),
			VirtualBusinessGroupID:         firstString(m, "virtualBusinessGroupId"),
			VirtualBusinessGroupName:       firstString(m, "virtualBusinessGroupName"),
			IsVirtualDepartment:            firstString(m, "isVirtualDepartment"),
			IsAbandon:                      firstString(m, "isAbandon"),
			VirtualDepartmentID:            firstString(m, "virtualDepartmentId"),
			VirtualDepartmentName:          firstString(m, "virtualDepartmentName"),
		})
	}
	return out, nil
}

// QueryBusinessLevel1 查询一级业务，返回 queryBusinessLevel1DetailInfo 的完整字段。
func (c *cmdbClient) QueryBusinessLevel1(
	ctx context.Context,
	filter *BusinessLevel1Filter,
	limit int,
) ([]BusinessLevel1, error) {
	if filter == nil {
		filter = &BusinessLevel1Filter{}
	}
	cond := map[string]interface{}{}
	appendINCond(cond, "businessDepartmentId", filter.BusinessDepartmentIDs)
	appendINCond(cond, "businessDepartmentName", filter.BusinessDepartmentNames)
	appendINCond(cond, "businessLevel1Id", filter.BusinessLevel1IDs)
	appendINCond(cond, "businessLevel1Name", filter.BusinessLevel1Names)
	appendINCond(cond, "initialOperationDepartmentId", filter.InitialOperationDepartmentIDs)
	cols := []string{
		"businessDepartmentId", "businessDepartmentName",
		"businessLevel1Id", "businessLevel1Name",
		"businessLevel1Operator",
		"businessLevel1Path", "businessLevel1PathKV",
		"initialOperationDepartmentId", "initialOperationDepartmentName",
		"operationProductId", "operationProductName",
		"planProductId", "planProductName",
		"virtualDepartmentId",
		"businessLevel1Uid",
	}
	raws, err := c.fetchUpTo(ctx, pathBusinessLevel1, cond, cols, limit)
	if err != nil {
		return nil, err
	}
	out := make([]BusinessLevel1, 0, len(raws))
	for _, r := range raws {
		var m map[string]interface{}
		if err := json.Unmarshal(r, &m); err != nil {
			continue
		}
		out = append(out, BusinessLevel1{
			ID:                             firstString(m, "businessLevel1Id", "id"),
			Name:                           firstString(m, "businessLevel1Name", "name"),
			UID:                            firstString(m, "businessLevel1Uid"),
			Operator:                       firstString(m, "businessLevel1Operator"),
			BusinessDepartmentID:           firstString(m, "businessDepartmentId"),
			BusinessDepartmentName:         firstString(m, "businessDepartmentName"),
			BusinessLevel1Path:             firstString(m, "businessLevel1Path"),
			BusinessLevel1PathKV:           firstString(m, "businessLevel1PathKV"),
			InitialOperationDepartmentID:   firstString(m, "initialOperationDepartmentId"),
			InitialOperationDepartmentName: firstString(m, "initialOperationDepartmentName"),
			OperationProductID:             firstString(m, "operationProductId"),
			OperationProductName:           firstString(m, "operationProductName"),
			PlanProductID:                  firstString(m, "planProductId"),
			PlanProductName:                firstString(m, "planProductName"),
			VirtualDepartmentID:            firstString(m, "virtualDepartmentId"),
		})
	}
	return out, nil
}

// QueryBusinessLevel2 查询二级业务，返回 queryBusinessLevel2DetailInfo 的完整字段。
func (c *cmdbClient) QueryBusinessLevel2(
	ctx context.Context,
	filter *BusinessLevel2Filter,
	limit int,
) ([]BusinessLevel2, error) {
	if filter == nil {
		filter = &BusinessLevel2Filter{}
	}
	cond := map[string]interface{}{}
	appendINCond(cond, "businessDepartmentId", filter.BusinessDepartmentIDs)
	appendINCond(cond, "businessLevel1Id", filter.BusinessLevel1IDs)
	appendINCond(cond, "businessLevel1Name", filter.BusinessLevel1Names)
	appendINCond(cond, "businessLevel2Id", filter.BusinessLevel2IDs)
	appendINCond(cond, "businessLevel2Name", filter.BusinessLevel2Names)
	appendINCond(cond, "initialOperationDepartmentId", filter.InitialOperationDepartmentIDs)
	cols := []string{
		"businessDepartmentId", "businessDepartmentName",
		"businessLevel1Id", "businessLevel1Name",
		"businessLevel1Operator",
		"businessLevel1Path", "businessLevel1PathKV",
		"businessLevel2Id", "businessLevel2Name",
		"businessLevel2Operator",
		"businessLevel2Path", "businessLevel2PathKV",
		"initialOperationDepartmentId", "initialOperationDepartmentName",
		"operationProductId", "operationProductName",
		"planProductId", "planProductName",
		"virtualDepartmentId", "virtualDepartmentName",
		"businessLevel1Uid", "businessLevel2Uid",
	}
	raws, err := c.fetchUpTo(ctx, pathBusinessLevel2, cond, cols, limit)
	if err != nil {
		return nil, err
	}
	out := make([]BusinessLevel2, 0, len(raws))
	for _, r := range raws {
		var m map[string]interface{}
		if err := json.Unmarshal(r, &m); err != nil {
			continue
		}
		out = append(out, BusinessLevel2{
			ID:                             firstString(m, "businessLevel2Id", "id"),
			Name:                           firstString(m, "businessLevel2Name", "name"),
			UID:                            firstString(m, "businessLevel2Uid"),
			Operator:                       firstString(m, "businessLevel2Operator"),
			BusinessLevel1ID:               firstString(m, "businessLevel1Id"),
			BusinessLevel1Name:             firstString(m, "businessLevel1Name"),
			BusinessLevel1Operator:         firstString(m, "businessLevel1Operator"),
			BusinessLevel1Path:             firstString(m, "businessLevel1Path"),
			BusinessLevel1PathKV:           firstString(m, "businessLevel1PathKV"),
			BusinessLevel2Path:             firstString(m, "businessLevel2Path"),
			BusinessLevel2PathKV:           firstString(m, "businessLevel2PathKV"),
			BusinessDepartmentID:           firstString(m, "businessDepartmentId"),
			BusinessDepartmentName:         firstString(m, "businessDepartmentName"),
			InitialOperationDepartmentID:   firstString(m, "initialOperationDepartmentId"),
			InitialOperationDepartmentName: firstString(m, "initialOperationDepartmentName"),
			OperationProductID:             firstString(m, "operationProductId"),
			OperationProductName:           firstString(m, "operationProductName"),
			PlanProductID:                  firstString(m, "planProductId"),
			PlanProductName:                firstString(m, "planProductName"),
			VirtualDepartmentID:            firstString(m, "virtualDepartmentId"),
			VirtualDepartmentName:          firstString(m, "virtualDepartmentName"),
			BusinessLevel1UID:              firstString(m, "businessLevel1Uid"),
		})
	}
	return out, nil
}

func appendINCond(cond map[string]interface{}, field string, values []string) {
	trimmed := trimNonEmptyStrings(values)
	if len(trimmed) == 0 {
		return
	}
	cond[field] = map[string]interface{}{
		"operator": "IN",
		"value":    trimmed,
	}
}

func trimNonEmptyStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func firstString(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			switch t := v.(type) {
			case string:
				return t
			case float64:
				return fmt.Sprintf("%.0f", t)
			}
		}
	}
	return ""
}
