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
	"sync"
	"time"

	"go.uber.org/zap"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

// Client BCS API 客户端接口
type Client interface {
	// CreateCluster 创建 BCS 托管集群
	CreateCluster(ctx context.Context, req *CreateClusterRequest) (*CreateClusterResponse, error)
	// GetClusterKubeconfig 获取集群的 kubeconfig
	GetClusterKubeconfig(ctx context.Context, clusterID string) ([]byte, error)
	// GetClusterInfo 获取集群信息
	GetClusterInfo(ctx context.Context, clusterID string) (*ClusterInfo, error)
	// K8sClient 获取 kubernetes clientset
	K8sClient(clusterID string) (*kubernetes.Clientset, error)
	// DynamicClient 获取 dynamic client
	DynamicClient(clusterID string) (dynamic.Interface, error)
	// RuntimeClient 获取 controller-runtime client
	RuntimeClient(clusterID string) (client.Client, error)
}

// ClusterInfo 集群信息
type ClusterInfo struct {
	ClusterID   string `json:"clusterID"`
	ClusterName string `json:"clusterName"`
	Status      string `json:"status"`
	Provider    string `json:"provider"`
	Region      string `json:"region"`
	VpcId       string `json:"vpcID"`
}

// CreateClusterRequest BCS 托管集群创建请求。
type CreateClusterRequest struct {
	ProjectID               string                        `json:"projectID"`
	BusinessID              string                        `json:"businessID"`
	EngineType              string                        `json:"engineType"`
	IsExclusive             bool                          `json:"isExclusive"`
	ClusterType             string                        `json:"clusterType"`
	Creator                 string                        `json:"creator"`
	ManageType              string                        `json:"manageType"`
	ClusterName             string                        `json:"clusterName"`
	Environment             string                        `json:"environment"`
	Provider                string                        `json:"provider"`
	ClusterBasicSettings    CreateClusterBasicSettings    `json:"clusterBasicSettings"`
	ClusterAdvancedSettings CreateClusterAdvancedSettings `json:"clusterAdvancedSettings"`
	Description             string                        `json:"description"`
	Region                  string                        `json:"region"`
	NetworkType             string                        `json:"networkType"`
	VpcID                   string                        `json:"vpcID"`
	NetworkSettings         CreateClusterNetworkSettings  `json:"networkSettings"`
	Master                  []string                      `json:"master"`
	Nodes                   []string                      `json:"nodes"`
	NodeTemplateID          string                        `json:"nodeTemplateID"`
}

// CreateClusterBasicSettings BCS 托管集群基础配置。
type CreateClusterBasicSettings struct {
	OS                        string `json:"OS"`
	Version                   string `json:"version"`
	IsAutoUpgradeClusterLevel bool   `json:"isAutoUpgradeClusterLevel"`
}

// CreateClusterAdvancedSettings BCS 托管集群高级配置。
type CreateClusterAdvancedSettings struct{}

// CreateClusterNetworkSettings BCS 托管集群网络配置。
type CreateClusterNetworkSettings struct {
	CidrStep            int                       `json:"cidrStep"`
	MaxNodePodNum       int                       `json:"maxNodePodNum"`
	MaxServiceNum       int                       `json:"maxServiceNum"`
	EnableVPCCni        bool                      `json:"enableVPCCni"`
	IsStaticIPMode      bool                      `json:"isStaticIpMode"`
	ClaimExpiredSeconds int                       `json:"claimExpiredSeconds"`
	SubnetSource        CreateClusterSubnetSource `json:"subnetSource"`
	NetworkMode         string                    `json:"networkMode"`
}

// CreateClusterSubnetSource BCS 托管集群子网来源配置。
type CreateClusterSubnetSource struct {
	New []string `json:"new"`
}

// CreateClusterResponse BCS 托管集群创建响应。
type CreateClusterResponse struct {
	Data CreateClusterData `json:"data"`
	Task CreateClusterTask `json:"task"`
}

// CreateClusterData BCS 托管集群创建返回的集群信息。
type CreateClusterData struct {
	ClusterID   string `json:"clusterID"`
	ClusterName string `json:"clusterName"`
	Provider    string `json:"provider"`
	Region      string `json:"region"`
	VpcID       string `json:"vpcID"`
	ProjectID   string `json:"projectID"`
	BusinessID  string `json:"businessID"`
	Environment string `json:"environment"`
	EngineType  string `json:"engineType"`
	IsExclusive bool   `json:"isExclusive"`
	ClusterType string `json:"clusterType"`
	ManageType  string `json:"manageType"`
	Status      string `json:"status"`
	NetworkType string `json:"networkType"`
	Description string `json:"description"`
}

// CreateClusterTask BCS 托管集群创建返回的任务信息。
type CreateClusterTask struct {
	TaskID string `json:"taskID"`
	Status string `json:"status"`
}

type createClusterAPIResponse struct {
	Code    int               `json:"code"`
	Message string            `json:"message"`
	Result  bool              `json:"result"`
	Data    CreateClusterData `json:"data"`
	Task    CreateClusterTask `json:"task"`
}

// Config BCS 客户端配置
type Config struct {
	// GatewayHost BCS Gateway 地址，用于直连 K8s API
	GatewayHost string
	// APIURL BCS API 地址，用于获取集群信息等
	APIURL string
	// Token 认证 Token
	Token string
	// Timeout HTTP 请求超时时间
	Timeout time.Duration
	// QPS K8s 客户端 QPS 限制
	QPS float32
	// Burst K8s 客户端 Burst 限制
	Burst int
	// TLSConfig TLS 配置
	TLSConfig *tls.Config
}

// bcsClient BCS API 客户端实现
type bcsClient struct {
	config     *Config
	httpClient *http.Client
	logger     *zap.Logger
}

// 全局客户端实例（单例模式）
var (
	globalClient *bcsClient
	globalMu     sync.RWMutex
)

// SetGlobalClient 设置全局 BCS 客户端配置
func SetGlobalClient(cfg *Config, logger *zap.Logger) {
	globalMu.Lock()
	defer globalMu.Unlock()

	globalClient = newClient(cfg, logger)
}

// GetGlobalClient 获取全局 BCS 客户端
func GetGlobalClient() Client {
	globalMu.RLock()
	defer globalMu.RUnlock()

	return globalClient
}

// newClient 创建 BCS 客户端内部实现
func newClient(cfg *Config, logger *zap.Logger) *bcsClient {
	// 设置默认值
	if cfg.QPS == 0 {
		cfg.QPS = 100
	}
	if cfg.Burst == 0 {
		cfg.Burst = 100
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}

	transport := &http.Transport{
		TLSClientConfig: cfg.TLSConfig,
	}

	return &bcsClient{
		config: cfg,
		httpClient: httplog.WrapHTTPClient(&http.Client{
			Timeout:   cfg.Timeout,
			Transport: transport,
		}, "bcs", logger),
		logger: logger,
	}
}

// NewClient 创建 BCS 客户端
func NewClient(cfg *Config, logger *zap.Logger) Client {
	return newClient(cfg, logger)
}

// getRestConfig 构建 K8s REST 配置
func (c *bcsClient) getRestConfig(clusterID string) *rest.Config {
	insecure := true
	if c.config.TLSConfig != nil {
		insecure = c.config.TLSConfig.InsecureSkipVerify
	}

	return &rest.Config{
		Host:        c.config.GatewayHost + "/clusters/" + clusterID,
		BearerToken: c.config.Token,
		TLSClientConfig: rest.TLSClientConfig{
			Insecure: insecure,
		},
		QPS:   c.config.QPS,
		Burst: c.config.Burst,
	}
}

// K8sClient 获取 kubernetes clientset
func (c *bcsClient) K8sClient(clusterID string) (*kubernetes.Clientset, error) {
	restConfig := c.getRestConfig(clusterID)
	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		c.logger.Error("failed to create k8s clientset",
			zap.String("cluster_id", clusterID),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to create k8s clientset for cluster %s: %w", clusterID, err)
	}
	return clientset, nil
}

// DynamicClient 获取 dynamic client
func (c *bcsClient) DynamicClient(clusterID string) (dynamic.Interface, error) {
	restConfig := c.getRestConfig(clusterID)
	dynamicClient, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		c.logger.Error("failed to create dynamic client",
			zap.String("cluster_id", clusterID),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to create dynamic client for cluster %s: %w", clusterID, err)
	}
	return dynamicClient, nil
}

// RuntimeClient 获取 controller-runtime client
func (c *bcsClient) RuntimeClient(clusterID string) (client.Client, error) {
	restConfig := c.getRestConfig(clusterID)
	runtimeClient, err := client.New(restConfig, client.Options{})
	if err != nil {
		c.logger.Error("failed to create runtime client",
			zap.String("cluster_id", clusterID),
			zap.Error(err),
		)
		return nil, fmt.Errorf("failed to create runtime client for cluster %s: %w", clusterID, err)
	}
	return runtimeClient, nil
}

// doRequest 执行 HTTP 请求的通用方法
func (c *bcsClient) doRequest(ctx context.Context, method, url string, body io.Reader) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.config.Token))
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

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		c.logger.Error("BCS API returned error",
			zap.String("url", url),
			zap.Int("status_code", resp.StatusCode),
			zap.String("body", string(respBody)),
		)
		return nil, fmt.Errorf("BCS API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// apiResponse BCS API 通用响应结构
type apiResponse[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    T      `json:"data"`
}

// parseResponse 解析 BCS API 响应
func parseResponse[T any](body []byte) (T, error) {
	var resp apiResponse[T]
	var zero T

	if err := json.Unmarshal(body, &resp); err != nil {
		return zero, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if resp.Code != 0 {
		return zero, fmt.Errorf("BCS API error: %s", resp.Message)
	}

	return resp.Data, nil
}

func parseCreateClusterResponse(body []byte) (*CreateClusterResponse, error) {
	var resp createClusterAPIResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if resp.Code != 0 {
		return nil, fmt.Errorf("BCS API error: %s", resp.Message)
	}

	return &CreateClusterResponse{Data: resp.Data, Task: resp.Task}, nil
}

// CreateCluster 创建 BCS 托管集群。
func (c *bcsClient) CreateCluster(
	ctx context.Context,
	createReq *CreateClusterRequest,
) (*CreateClusterResponse, error) {
	payload, err := json.Marshal(createReq)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal create cluster request: %w", err)
	}

	url := fmt.Sprintf("%s/bcsapi/v4/clustermanager/v1/cluster", c.config.APIURL)

	c.logger.Debug("creating BCS cluster", zap.String("cluster_name", createReq.ClusterName), zap.String("url", url))

	body, err := c.doRequest(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("failed to create cluster: %w", err)
	}

	resp, err := parseCreateClusterResponse(body)
	if err != nil {
		return nil, err
	}

	return resp, nil
}

// GetClusterKubeconfig 获取集群的 kubeconfig
func (c *bcsClient) GetClusterKubeconfig(ctx context.Context, clusterID string) ([]byte, error) {
	url := fmt.Sprintf("%s/rest/clusters/%s/kubeconfig", c.config.APIURL, clusterID)

	c.logger.Debug("fetching kubeconfig from BCS",
		zap.String("cluster_id", clusterID),
		zap.String("url", url),
	)

	body, err := c.doRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch kubeconfig: %w", err)
	}

	type kubeconfigData struct {
		Kubeconfig string `json:"kubeconfig"`
	}

	data, err := parseResponse[kubeconfigData](body)
	if err != nil {
		return nil, err
	}

	return []byte(data.Kubeconfig), nil
}

// GetClusterInfo 获取集群信息
func (c *bcsClient) GetClusterInfo(ctx context.Context, clusterID string) (*ClusterInfo, error) {
	url := fmt.Sprintf("%s/bcsapi/v4/clustermanager/v1/cluster/%s", c.config.APIURL, clusterID)

	c.logger.Debug("fetching cluster info from BCS",
		zap.String("cluster_id", clusterID),
		zap.String("url", url),
	)

	body, err := c.doRequest(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch cluster info: %w", err)
	}

	data, err := parseResponse[ClusterInfo](body)
	if err != nil {
		return nil, err
	}

	return &data, nil
}
