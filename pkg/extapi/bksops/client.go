package bksops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.uber.org/zap"

	"github.com/Tencent/bk-env-governance/pkg/config"
	"github.com/Tencent/bk-env-governance/pkg/httplog"
)

const defaultTimeout = 60 * time.Second

// APIName 标准运维网关名称，用于共享 APIGW 装配。
const APIName = "bk-sops"

// ErrOperatorRequired 未提供操作人（bk_username）。bksops 网关鉴权要求必须携带真实操作人，
// 不再回退到任何配置的默认用户。
var ErrOperatorRequired = errors.New("bksops: operator (bk_username) is required")

// Client bksops(标准运维) 查询与任务驱动客户端。
type Client interface {
	// CreateTask 创建标准运维任务。
	CreateTask(ctx context.Context, paras *CreateTaskPathParas, req *CreateTaskRequest) (*CreateTaskResponse, error)
	// StartTask 启动标准运维任务。
	StartTask(ctx context.Context, paras *TaskPathParas, req *StartTaskRequest) (*StartTaskResponse, error)
	// OperateNode 操作任务中的节点（如 retry 重试失败节点）。
	OperateNode(ctx context.Context, paras *TaskPathParas, req *OperateNodeRequest) (*OperateNodeResponse, error)
	// GetTaskStatus 查询任务状态。
	GetTaskStatus(ctx context.Context, paras *TaskPathParas, req *StartTaskRequest) (*TaskStatusResponse, error)
	// GetBusinessTemplateList 查询业务下的模板列表。
	GetBusinessTemplateList(ctx context.Context, path *TemplateListPathPara, req *TemplateRequest) ([]*TemplateData, error)
	// GetBusinessTemplateInfo 查询模板详情中的自定义全局变量。
	GetBusinessTemplateInfo(
		ctx context.Context, path *TemplateDetailPathPara, req *TemplateRequest,
	) ([]ConstantValue, error)
}

type client struct {
	cfg        *Config
	httpClient *http.Client
	logger     *zap.Logger
	// createTask 对 CreateTask 排队限速并在被限流时退避重试。
	createTask *throttle
}

// NewClient 创建 bksops 客户端。cfg 为 nil 时按空配置处理（请求将因 APIURL 为空而失败）。
func NewClient(cfg *Config, logger *zap.Logger) Client {
	if cfg == nil {
		cfg = &Config{}
	}
	if logger == nil {
		logger = zap.NewNop()
	}
	timeout := defaultTimeout
	if cfg.Timeout > 0 {
		timeout = cfg.Timeout
	}
	return &client{
		cfg:        cfg,
		httpClient: httplog.WrapHTTPClient(&http.Client{Timeout: timeout}, "bksops", logger),
		logger:     logger,
		createTask: newThrottle(cfg.CreateTaskQPS),
	}
}

// NewClientFromConfig 从 plugin-server 配置创建 bksops 客户端。
func NewClientFromConfig(cfg config.BKSopsConfig, logger *zap.Logger) Client {
	return NewClient(&Config{
		APIURL:        cfg.APIURL,
		AppCode:       cfg.AppCode,
		AppSecret:     cfg.AppSecret,
		Timeout:       cfg.Timeout,
		CreateTaskQPS: cfg.CreateTaskQPS,
	}, logger)
}

func (c *client) generateGateWayAuth(user string) (string, error) {
	if strings.TrimSpace(user) == "" {
		return "", ErrOperatorRequired
	}
	auth := &AuthInfo{
		BkAppCode:   c.cfg.AppCode,
		BkAppSecret: c.cfg.AppSecret,
		BkUserName:  user,
	}
	b, err := json.Marshal(auth)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (c *client) baseURL() string {
	return strings.TrimRight(c.cfg.APIURL, "/")
}

// doJSON 发送请求并将响应体解析到 out。action 用于在请求日志中标注调用的 bksops 接口。
func (c *client) doJSON(
	ctx context.Context,
	action string,
	method, reqURL, operator string,
	body interface{},
	out interface{},
) error {
	ctx = httplog.WithAction(ctx, action)

	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, reqURL, reader)
	if err != nil {
		return err
	}

	userAuth, err := c.generateGateWayAuth(operator)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Bkapi-Authorization", userAuth)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return fmt.Errorf("%w: HTTP 429: %s", ErrRateLimited, truncate(string(raw), 256))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("bksops: HTTP %d: %s", resp.StatusCode, truncate(string(raw), 256))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("bksops: decode response: %w", err)
		}
	}
	return nil
}

// CreateTask 创建标准运维任务。
//
// 调用会先经过进程内令牌桶排队；若 bksops 侧仍返回资源策略限流，则退避重试，
// 重试预算由 ctx 的截止时间界定。因此本方法可能阻塞数十秒到数分钟。
func (c *client) CreateTask(
	ctx context.Context,
	paras *CreateTaskPathParas,
	request *CreateTaskRequest,
) (*CreateTaskResponse, error) {
	var resp *CreateTaskResponse
	err := c.createTask.do(ctx, func() error {
		var attemptErr error
		resp, attemptErr = c.createTaskOnce(ctx, paras, request)
		return attemptErr
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// createTaskOnce 发起一次 create_task 调用，不含排队与重试。
func (c *client) createTaskOnce(
	ctx context.Context,
	paras *CreateTaskPathParas,
	request *CreateTaskRequest,
) (*CreateTaskResponse, error) {
	reqURL := c.baseURL() + fmt.Sprintf("/create_task/%s/%s/", paras.TemplateID, paras.BkBizID)

	request.FlowType = string(CommonFlow)
	if request.TemplateSource == "" {
		request.TemplateSource = string(BusinessTpl)
	}

	// 记录实际发往 bksops 的操作人(bk_username)与业务/模板，便于排查 IAM 鉴权问题。
	c.logger.Info("bksops CreateTask request",
		zap.String("operator", paras.Operator),
		zap.String("bk_biz_id", paras.BkBizID),
		zap.String("template_id", paras.TemplateID),
		zap.String("template_source", request.TemplateSource),
	)

	respData := &CreateTaskResponse{}
	// 全局变量可能包含初始密码，请求体不进日志。
	ctx = httplog.WithSensitiveRequestBody(ctx)
	if err := c.doJSON(ctx, "create task", http.MethodPost, reqURL, paras.Operator, request, respData); err != nil {
		c.logger.Error("bksops CreateTask failed",
			zap.String("operator", paras.Operator),
			zap.String("bk_biz_id", paras.BkBizID),
			zap.String("template_id", paras.TemplateID),
			zap.Error(err))
		return nil, fmt.Errorf("operator=%s: %w", paras.Operator, err)
	}
	if !respData.Result {
		failure := fmt.Errorf("bksops CreateTask (operator=%s, bk_biz_id=%s, template_id=%s): %s",
			paras.Operator, paras.BkBizID, paras.TemplateID, respData.Message)
		if isRateLimitMessage(respData.Message) {
			return nil, fmt.Errorf("%w: %w", ErrRateLimited, failure)
		}
		return nil, failure
	}
	if respData.Data == nil {
		return nil, fmt.Errorf("bksops CreateTask: 响应缺少 task_id")
	}
	return respData, nil
}

// StartTask 启动标准运维任务。
func (c *client) StartTask(
	ctx context.Context,
	paras *TaskPathParas,
	request *StartTaskRequest,
) (*StartTaskResponse, error) {
	reqURL := c.baseURL() + fmt.Sprintf("/start_task/%s/%s/", paras.TaskID, paras.BkBizID)
	if request.Scope == "" {
		request.Scope = string(CmdbBizScope)
	}

	respData := &StartTaskResponse{}
	if err := c.doJSON(ctx, "start task", http.MethodPost, reqURL, paras.Operator, request, respData); err != nil {
		c.logger.Error("bksops StartTask failed", zap.Error(err))
		return nil, err
	}
	if !respData.Result {
		return nil, fmt.Errorf("bksops StartTask: %s", respData.Message)
	}
	return respData, nil
}

// OperateNode 操作标准运维任务中的节点（如重试失败节点）。
// 注意：bk-sops APIGW 中 operate_node 的路径参数顺序为 /{bk_biz_id}/{task_id}/，与 start_task / get_task_status 相反。
func (c *client) OperateNode(
	ctx context.Context,
	paras *TaskPathParas,
	request *OperateNodeRequest,
) (*OperateNodeResponse, error) {
	if strings.TrimSpace(request.NodeID) == "" {
		return nil, fmt.Errorf("bksops OperateNode: node_id is required")
	}
	if strings.TrimSpace(string(request.Action)) == "" {
		return nil, fmt.Errorf("bksops OperateNode: action is required")
	}
	reqCopy := *request
	if reqCopy.Scope == "" {
		reqCopy.Scope = string(CmdbBizScope)
	}

	reqURL := c.baseURL() + fmt.Sprintf("/operate_node/%s/%s/", paras.BkBizID, paras.TaskID) +
		"?" + url.Values{"scope": {reqCopy.Scope}}.Encode()

	respData := &OperateNodeResponse{}
	if err := c.doJSON(ctx, "operate node", http.MethodPost, reqURL, paras.Operator, &reqCopy, respData); err != nil {
		c.logger.Error("bksops OperateNode failed",
			zap.String("task_id", paras.TaskID),
			zap.String("node_id", reqCopy.NodeID),
			zap.String("action", string(reqCopy.Action)),
			zap.Error(err))
		return nil, err
	}
	if !respData.Result {
		return nil, fmt.Errorf("bksops OperateNode (task_id=%s, node_id=%s, action=%s): %s",
			paras.TaskID, reqCopy.NodeID, reqCopy.Action, respData.Message)
	}
	return respData, nil
}

// GetTaskStatus 查询任务状态。
func (c *client) GetTaskStatus(
	ctx context.Context,
	paras *TaskPathParas,
	request *StartTaskRequest,
) (*TaskStatusResponse, error) {
	if request.Scope == "" {
		request.Scope = string(CmdbBizScope)
	}

	reqURL := c.baseURL() + fmt.Sprintf("/get_task_status/%s/%s/", paras.TaskID, paras.BkBizID) +
		"?" + url.Values{"scope": {request.Scope}}.Encode()

	respData := &TaskStatusResponse{}
	if err := c.doJSON(ctx, "get task status", http.MethodGet, reqURL, paras.Operator, nil, respData); err != nil {
		c.logger.Error("bksops GetTaskStatus failed", zap.Error(err))
		return nil, err
	}
	if !respData.Result {
		return nil, fmt.Errorf("bksops GetTaskStatus: %s", respData.Message)
	}
	return respData, nil
}

// GetBusinessTemplateList 查询业务下的模板列表。
func (c *client) GetBusinessTemplateList(
	ctx context.Context,
	path *TemplateListPathPara,
	templateReq *TemplateRequest,
) ([]*TemplateData, error) {
	templateReq.SetDefaultTemplateBody()

	reqURL := c.baseURL() + fmt.Sprintf("/get_template_list/%s/", path.BkBizID) +
		"?" + url.Values{
		"template_source": {templateReq.TemplateSource},
		"scope":           {string(templateReq.Scope)},
	}.Encode()

	resp := &TemplateListResponse{}
	if err := c.doJSON(ctx, "get template list", http.MethodGet, reqURL, path.Operator, nil, resp); err != nil {
		c.logger.Error("bksops GetBusinessTemplateList failed", zap.Error(err))
		return nil, err
	}
	if !resp.Result {
		return nil, fmt.Errorf("bksops GetBusinessTemplateList: %s", resp.Message)
	}
	return resp.Data, nil
}

// GetBusinessTemplateInfo 查询模板详情中的自定义全局变量。
func (c *client) GetBusinessTemplateInfo(
	ctx context.Context,
	path *TemplateDetailPathPara,
	templateReq *TemplateRequest,
) ([]ConstantValue, error) {
	templateReq.SetDefaultTemplateBody()

	reqURL := c.baseURL() + fmt.Sprintf("/get_template_info/%s/%s/", path.TemplateID, path.BkBizID) +
		"?" + url.Values{
		"template_source": {templateReq.TemplateSource},
		"scope":           {string(templateReq.Scope)},
	}.Encode()

	resp := &TemplateDetailResponse{}
	if err := c.doJSON(ctx, "get template info", http.MethodGet, reqURL, path.Operator, nil, resp); err != nil {
		c.logger.Error("bksops GetBusinessTemplateInfo failed", zap.Error(err))
		return nil, err
	}
	if !resp.Result {
		return nil, fmt.Errorf("bksops GetBusinessTemplateInfo: %s", resp.Message)
	}

	globalCustomVars := make([]ConstantValue, 0, len(resp.Data.PipeTree.Constants))
	for _, cv := range resp.Data.PipeTree.Constants {
		if cv.SourceType == SourceTypeCustom {
			globalCustomVars = append(globalCustomVars, cv)
		}
	}
	return globalCustomVars, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
