// Package bcs provides BCS API client implementation.
package bcs

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

// HelmManagerClient BCS Helm Manager 客户端接口
type HelmManagerClient interface {
	// UpgradeRelease 升级或安装 Helm Release
	UpgradeRelease(ctx context.Context, req *UpgradeReleaseReq) error
	// UninstallRelease 卸载 Helm Release
	UninstallRelease(ctx context.Context, req *UninstallReleaseReq) error
	// GetReleaseDetail 获取 Helm Release 详情
	GetReleaseDetail(ctx context.Context, req *GetReleaseReq) (*ReleaseDetail, error)
	// GetReleaseStatus 获取 Helm Release 状态
	GetReleaseStatus(ctx context.Context, req *GetReleaseReq) (interface{}, error)
}

// UpgradeReleaseReq 升级 Release 请求参数
type UpgradeReleaseReq struct {
	ProjectCode string   // path param
	ClusterID   string   // path param
	Namespace   string   // path param
	Name        string   // path param
	Repository  string   `json:"repository"`
	Chart       string   `json:"chart"`
	Version     string   `json:"version,omitempty"`
	Values      []string `json:"values,omitempty"`
	Args        []string `json:"args,omitempty"`
	Operator    string   `json:"operator,omitempty"`
}

// UninstallReleaseReq 卸载 Release 请求参数
type UninstallReleaseReq struct {
	ProjectCode string
	ClusterID   string
	Namespace   string
	Name        string
}

// GetReleaseReq 获取 Release 请求参数
type GetReleaseReq struct {
	ProjectCode string
	ClusterID   string
	Namespace   string
	Name        string
}

// ReleaseDetail Helm Release 详情
type ReleaseDetail struct {
	Name         string   `json:"name"`
	Namespace    string   `json:"namespace"`
	Revision     int64    `json:"revision"`
	Status       string   `json:"status"`
	Chart        string   `json:"chart"`
	ChartVersion string   `json:"chartVersion"`
	AppVersion   string   `json:"appVersion"`
	UpdateTime   string   `json:"updateTime"`
	Values       []string `json:"values"`
	Description  string   `json:"description"`
	Notes        string   `json:"notes"`
	Message      string   `json:"message"`
	Repo         string   `json:"repo"`
}

// helmManagerBaseResp Helm Manager 写操作响应结构（无 data 字段）
type helmManagerBaseResp struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Result    bool   `json:"result"`
	RequestID string `json:"requestID"`
}

// helmManagerDataResp Helm Manager 读操作响应结构（含 data 字段）
type helmManagerDataResp[T any] struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	Result    bool   `json:"result"`
	Data      T      `json:"data"`
	RequestID string `json:"requestID"`
}

// helmManagerClient BCS Helm Manager 客户端实现
type helmManagerClient struct {
	apiURL     string
	token      string
	httpClient *http.Client
	logger     *zap.Logger
}

// NewHelmManagerClient 创建 Helm Manager 客户端
// tlsConfig 可为 nil，表示使用系统默认 TLS 配置；传入非 nil 值可继承 BCS 的 InsecureSkipVerify 等设置。
func NewHelmManagerClient(apiURL, token string, tlsConfig *tls.Config, logger *zap.Logger) HelmManagerClient {
	transport := &http.Transport{
		TLSClientConfig: tlsConfig,
	}
	return &helmManagerClient{
		apiURL: apiURL,
		token:  token,
		httpClient: httplog.WrapHTTPClient(&http.Client{
			Timeout:   600 * time.Second,
			Transport: transport,
		}, "bcs-helm-manager", logger),
		logger: logger,
	}
}

// buildReleasePath 构建 Release API 路径
func (c *helmManagerClient) buildReleasePath(projectCode, clusterID, namespace, name string) string {
	return fmt.Sprintf(
		"%s/bcsapi/v4/helmmanager/v1/projects/%s/clusters/%s/namespaces/%s/releases/%s",
		c.apiURL, projectCode, clusterID, namespace, name,
	)
}

// doRequest 执行 HTTP 请求的通用方法
func (c *helmManagerClient) doRequest(ctx context.Context, method, url string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.token))
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		c.logger.Error("Helm Manager API returned error",
			zap.String("url", url),
			zap.Int("status_code", resp.StatusCode),
			zap.String("body", string(respBody)),
		)
		return nil, fmt.Errorf("helm Manager API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// UpgradeRelease 升级或安装 Helm Release
func (c *helmManagerClient) UpgradeRelease(ctx context.Context, req *UpgradeReleaseReq) error {
	url := c.buildReleasePath(req.ProjectCode, req.ClusterID, req.Namespace, req.Name)

	c.logger.Debug("upgrading helm release",
		zap.String("project_code", req.ProjectCode),
		zap.String("cluster_id", req.ClusterID),
		zap.String("namespace", req.Namespace),
		zap.String("name", req.Name),
		zap.String("chart", req.Chart),
		zap.String("version", req.Version),
		zap.String("url", url),
	)

	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("failed to marshal upgrade request: %w", err)
	}

	respBody, err := c.doRequest(ctx, http.MethodPut, url, bytes.NewReader(bodyBytes))
	if err != nil {
		c.logger.Error("failed to upgrade helm release",
			zap.String("name", req.Name),
			zap.String("namespace", req.Namespace),
			zap.Error(err),
		)
		return fmt.Errorf("failed to upgrade release %s/%s: %w", req.Namespace, req.Name, err)
	}

	var resp helmManagerBaseResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal upgrade response: %w", err)
	}

	if resp.Code != 0 {
		c.logger.Error("helm manager upgrade returned error",
			zap.String("name", req.Name),
			zap.Int("code", resp.Code),
			zap.String("message", resp.Message),
			zap.String("request_id", resp.RequestID),
		)
		return fmt.Errorf("helm manager upgrade error (code=%d, requestID=%s): %s", resp.Code, resp.RequestID, resp.Message)
	}

	return nil
}

// UninstallRelease 卸载 Helm Release
func (c *helmManagerClient) UninstallRelease(ctx context.Context, req *UninstallReleaseReq) error {
	url := c.buildReleasePath(req.ProjectCode, req.ClusterID, req.Namespace, req.Name)

	c.logger.Debug("uninstalling helm release",
		zap.String("project_code", req.ProjectCode),
		zap.String("cluster_id", req.ClusterID),
		zap.String("namespace", req.Namespace),
		zap.String("name", req.Name),
		zap.String("url", url),
	)

	respBody, err := c.doRequest(ctx, http.MethodDelete, url, nil)
	if err != nil {
		c.logger.Error("failed to uninstall helm release",
			zap.String("name", req.Name),
			zap.String("namespace", req.Namespace),
			zap.Error(err),
		)
		return fmt.Errorf("failed to uninstall release %s/%s: %w", req.Namespace, req.Name, err)
	}

	var resp helmManagerBaseResp
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return fmt.Errorf("failed to unmarshal uninstall response: %w", err)
	}

	if resp.Code != 0 {
		c.logger.Error("helm manager uninstall returned error",
			zap.String("name", req.Name),
			zap.Int("code", resp.Code),
			zap.String("message", resp.Message),
			zap.String("request_id", resp.RequestID),
		)
		return fmt.Errorf("helm manager uninstall error (code=%d, requestID=%s): %s", resp.Code, resp.RequestID, resp.Message)
	}

	return nil
}

// GetReleaseDetail 获取 Helm Release 详情
func (c *helmManagerClient) GetReleaseDetail(ctx context.Context, req *GetReleaseReq) (*ReleaseDetail, error) {
	url := c.buildReleasePath(req.ProjectCode, req.ClusterID, req.Namespace, req.Name)

	c.logger.Debug("getting helm release detail",
		zap.String("project_code", req.ProjectCode),
		zap.String("cluster_id", req.ClusterID),
		zap.String("namespace", req.Namespace),
		zap.String("name", req.Name),
		zap.String("url", url),
	)

	respBody, err := c.doRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		c.logger.Error("failed to get helm release detail",
			zap.String("name", req.Name),
			zap.String("namespace", req.Namespace),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to get release detail %s/%s: %w", req.Namespace, req.Name, err)
	}

	var resp helmManagerDataResp[ReleaseDetail]
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal release detail response: %w", err)
	}

	if resp.Code != 0 {
		c.logger.Error("helm manager get detail returned error",
			zap.String("name", req.Name),
			zap.Int("code", resp.Code),
			zap.String("message", resp.Message),
			zap.String("request_id", resp.RequestID),
		)
		return nil, fmt.Errorf(
			"helm manager get detail error (code=%d, requestID=%s): %s",
			resp.Code,
			resp.RequestID,
			resp.Message,
		)
	}

	return &resp.Data, nil
}

// GetReleaseStatus 获取 Helm Release 状态
func (c *helmManagerClient) GetReleaseStatus(ctx context.Context, req *GetReleaseReq) (interface{}, error) {
	url := c.buildReleasePath(req.ProjectCode, req.ClusterID, req.Namespace, req.Name) + "/status"

	c.logger.Debug("getting helm release status",
		zap.String("project_code", req.ProjectCode),
		zap.String("cluster_id", req.ClusterID),
		zap.String("namespace", req.Namespace),
		zap.String("name", req.Name),
		zap.String("url", url),
	)

	respBody, err := c.doRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		c.logger.Error("failed to get helm release status",
			zap.String("name", req.Name),
			zap.String("namespace", req.Namespace),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to get release status %s/%s: %w", req.Namespace, req.Name, err)
	}

	var resp helmManagerDataResp[interface{}]
	if err := json.Unmarshal(respBody, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal release status response: %w", err)
	}

	if resp.Code != 0 {
		c.logger.Error("helm manager get status returned error",
			zap.String("name", req.Name),
			zap.Int("code", resp.Code),
			zap.String("message", resp.Message),
			zap.String("request_id", resp.RequestID),
		)
		return nil, fmt.Errorf(
			"helm manager get status error (code=%d, requestID=%s): %s",
			resp.Code,
			resp.RequestID,
			resp.Message,
		)
	}

	return resp.Data, nil
}
